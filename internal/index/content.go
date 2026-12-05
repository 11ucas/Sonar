package index

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const defaultMaxContentBytes = 64 * 1024

// IsExtractableExt reports whether ext is supported by the pure-Go content-layer extractor.
func IsExtractableExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".txt", ".md", ".markdown", ".rst", ".csv", ".tsv", ".json", ".yaml", ".yml", ".toml", ".ini", ".conf", ".log",
		".go", ".rs", ".py", ".ts", ".tsx", ".js", ".jsx", ".java", ".kt", ".c", ".h", ".cpp", ".hpp", ".rb", ".sh", ".sql",
		".html", ".htm", ".xml", ".docx", ".pdf":
		return true
	}
	return false
}

// ExtractText reads up to maxBytes of searchable plain text from a local file without CGO or external binaries.
// Undownloaded iCloud files (.icloud stubs or SF_DATALESS) are strictly skipped to avoid triggering downloads.
func ExtractText(path string, maxBytes int64) (string, error) {
	if icloud.IsCloudOnlyPath(path) {
		return "", nil
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxContentBytes
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".docx":
		return extractDocxText(path, maxBytes)
	case ".html", ".htm", ".xml":
		raw, err := readTextHead(path, maxBytes*2)
		if err != nil {
			return "", err
		}
		return truncateString(stripMarkup(raw), int(maxBytes)), nil
	case ".pdf":
		return extractPDFText(path, maxBytes)
	default:
		return readTextHead(path, maxBytes)
	}
}

func readTextHead(path string, maxBytes int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", err
	}
	// Reject binary payloads containing NUL bytes.
	if bytes.IndexByte(data, 0) >= 0 {
		return "", nil
	}
	if !utf8.Valid(data) {
		data = bytes.ToValidUTF8(data, []byte(" "))
	}
	return strings.TrimSpace(string(data)), nil
}

func extractDocxText(path string, maxBytes int64) (string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer r.Close()

	for _, f := range r.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()

		dec := xml.NewDecoder(io.LimitReader(rc, maxBytes*4))
		var sb strings.Builder
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
			switch v := tok.(type) {
			case xml.CharData:
				s := strings.TrimSpace(string(v))
				if s != "" {
					if sb.Len() > 0 {
						sb.WriteByte(' ')
					}
					sb.WriteString(s)
				}
			case xml.EndElement:
				if v.Name.Local == "p" && sb.Len() > 0 {
					sb.WriteByte('\n')
				}
			}
			if int64(sb.Len()) >= maxBytes {
				break
			}
		}
		return strings.TrimSpace(truncateString(sb.String(), int(maxBytes))), nil
	}
	return "", nil
}

var (
	reTag      = regexp.MustCompile(`<[^>]+>`)
	reSpaces   = regexp.MustCompile(`[ \t]+`)
	rePDFParen = regexp.MustCompile(`\(([^()\\]{3,200})\)`)
)

func stripMarkup(s string) string {
	noTags := reTag.ReplaceAllString(s, " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(noTags, " "))
}

// extractPDFText performs lightweight pure-Go literal-string extraction from uncompressed PDF text objects.
// Encrypted or image-only PDFs gracefully return an empty string so classification falls back to filename/metadata.
func extractPDFText(path string, maxBytes int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, 512*1024))
	if err != nil {
		return "", err
	}
	matches := rePDFParen.FindAllSubmatch(raw, 400)
	var sb strings.Builder
	for _, m := range matches {
		s := strings.TrimSpace(string(m[1]))
		if len(s) < 3 || !isMostlyPrintable(s) {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(s)
		if int64(sb.Len()) >= maxBytes {
			break
		}
	}
	return strings.TrimSpace(truncateString(sb.String(), int(maxBytes))), nil
}

func isMostlyPrintable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	good := 0
	total := 0
	for _, r := range s {
		total++
		if r >= 0x20 && r != 0x7f {
			good++
		}
	}
	return total > 0 && float64(good)/float64(total) >= 0.85
}

func truncateString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}

// ContentScanStats reports how many files were indexed into FTS5 and enqueued for AI classification.
type ContentScanStats struct {
	Scanned   int
	Extracted int
	Skipped   int
	Enqueued  int
}

// ScanContentRoots incrementally extracts text for files under roots into FTS5 and optionally enqueues AI jobs.
func ScanContentRoots(ctx context.Context, st *store.Store, roots []string, maxBytes int64, enqueueAI bool) ContentScanStats {
	var stats ContentScanStats
	if maxBytes <= 0 {
		maxBytes = defaultMaxContentBytes
	}
	seen := make(map[int64]struct{})

	for _, root := range roots {
		if root == "" {
			continue
		}
		files, err := st.ListFilesUnderPrefix(ctx, string(provider.LocalHostID), root, 2000)
		if err != nil {
			continue
		}
		for _, rec := range files {
			if ctx.Err() != nil {
				return stats
			}
			if _, ok := seen[rec.ID]; ok {
				continue
			}
			seen[rec.ID] = struct{}{}
			stats.Scanned++

			// Strictly skip undownloaded iCloud files (both .icloud stubs and SF_DATALESS)
			// so background scanning never triggers cloud downloads or classifies placeholder stubs.
			if icloud.IsCloudOnlyPath(rec.Path) {
				stats.Skipped++
				continue
			}

			// Fast incremental fingerprint: skip unchanged files already extracted.
			fp := fmt.Sprintf("%d:%d", rec.Size, rec.ModTimeNs)
			if rec.ContentHash == fp {
				stats.Skipped++
				continue
			}

			var body string
			if IsExtractableExt(rec.Ext) && rec.Size > 0 && rec.Size <= 20*1024*1024 {
				if txt, err := ExtractText(rec.Path, maxBytes); err == nil {
					body = txt
				}
			}

			tagsJoined := strings.Join(rec.Tags, " ")
			if body != "" || rec.Summary != "" {
				combined := body
				if rec.Summary != "" {
					combined = rec.Summary + "\n" + body
				}
				_ = st.UpsertContentFTS(ctx, rec.HostID, rec.Path, rec.Name, combined, tagsJoined)
				stats.Extracted++
			}
			_ = st.UpdateFileContentHash(ctx, rec.ID, fp)

			if enqueueAI && !rec.IsLocked {
				if err := st.EnqueueAIJob(ctx, rec.ID); err == nil {
					stats.Enqueued++
				}
			}
		}
	}
	return stats
}

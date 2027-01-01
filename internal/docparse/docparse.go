// Package docparse implements a token-budgeted, pure-Go document and media
// reader for AI agents. It renders local and remote files into bounded text,
// Markdown tables, image payloads or structured metadata while never dumping
// raw binary content.
package docparse

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

const (
	defaultMaxLines = 400
	hardMaxLines    = 2000
	defaultMaxBytes = 32768
	hardMaxBytes    = 131072

	defaultMaxRows = 50
	hardMaxRows    = 200
	defaultMaxCols = 20
	hardMaxCols    = 50

	defaultPageSpan = 10
	hardPageSpan    = 20

	maxImageSourceBytes = 64 << 20
	maxPDFFileBytes     = 128 << 20
	maxTextFileBytes    = 16 << 20
	maxCSVFileBytes     = 20 << 20
)

// ErrUnsupportedFormat reports a file whose format this reader does not handle.
var ErrUnsupportedFormat = errors.New("docparse: unsupported format")

// ReadOptions configures one Read call. Zero values select the documented
// defaults; out-of-range values are clamped.
type ReadOptions struct {
	Format            string
	StartLine         int
	MaxLines          int
	MaxBytes          int
	Sheet             string
	RowOffset         int
	MaxRows           int
	MaxCols           int
	PageStart         int
	PageEnd           int
	ImageDetail       string
	MaterializeICloud bool
	ArchiveMember     string
}

// ReadResult carries the extracted content plus pagination and provenance
// metadata. Metadata always includes "untrusted_content": true along with the
// source host and path.
type ReadResult struct {
	Kind              string         `json:"kind"`
	Text              string         `json:"text,omitempty"`
	Encoding          string         `json:"encoding,omitempty"`
	MimeType          string         `json:"mimeType,omitempty"`
	Truncated         bool           `json:"truncated"`
	TotalBytes        int64          `json:"totalBytes"`
	TotalLines        int            `json:"totalLines,omitempty"`
	ReturnedStartLine int            `json:"returnedStartLine,omitempty"`
	ReturnedEndLine   int            `json:"returnedEndLine,omitempty"`
	NextStartLine     int            `json:"nextStartLine,omitempty"`
	ImageData         []byte         `json:"imageData,omitempty"`
	ImageMime         string         `json:"imageMime,omitempty"`
	Width             int            `json:"width,omitempty"`
	Height            int            `json:"height,omitempty"`
	OrigWidth         int            `json:"origWidth,omitempty"`
	OrigHeight        int            `json:"origHeight,omitempty"`
	Metadata          map[string]any `json:"metadata"`
}

// Reader reads documents through a provider registry, materializing remote
// random-access formats through the preview remote cache.
type Reader struct {
	reg         *provider.Registry
	remoteCache *preview.RemoteCache
	appOpts     appresources.Options

	ownsCache bool
}

// NewReader builds a Reader. remoteCache may be nil, in which case a private
// cache is created lazily for remote random-access formats and removed on
// Close.
func NewReader(reg *provider.Registry, remoteCache *preview.RemoteCache, appOpts appresources.Options) *Reader {
	return &Reader{reg: reg, remoteCache: remoteCache, appOpts: appOpts}
}

// Close releases any cache directory this Reader created itself.
func (r *Reader) Close() error {
	if r == nil || r.remoteCache == nil || !r.ownsCache {
		return nil
	}
	err := r.remoteCache.Close()
	r.remoteCache = nil
	r.ownsCache = false
	return err
}

func (r *Reader) ensureRemoteCache() (*preview.RemoteCache, error) {
	if r.remoteCache != nil {
		return r.remoteCache, nil
	}
	tag := make([]byte, 8)
	if _, err := rand.Read(tag); err != nil {
		return nil, err
	}
	rc, err := preview.NewRemoteCache("docparse-" + hex.EncodeToString(tag))
	if err != nil {
		return nil, err
	}
	r.remoteCache = rc
	r.ownsCache = true
	return rc, nil
}

func (o ReadOptions) normalized() ReadOptions {
	o.Format = strings.ToLower(strings.TrimSpace(o.Format))
	if o.Format == "auto" {
		o.Format = ""
	}
	if o.StartLine < 1 {
		o.StartLine = 1
	}
	if o.MaxLines <= 0 {
		o.MaxLines = defaultMaxLines
	}
	if o.MaxLines > hardMaxLines {
		o.MaxLines = hardMaxLines
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = defaultMaxBytes
	}
	if o.MaxBytes > hardMaxBytes {
		o.MaxBytes = hardMaxBytes
	}
	if o.RowOffset < 0 {
		o.RowOffset = 0
	}
	if o.MaxRows <= 0 {
		o.MaxRows = defaultMaxRows
	}
	if o.MaxRows > hardMaxRows {
		o.MaxRows = hardMaxRows
	}
	if o.MaxCols <= 0 {
		o.MaxCols = defaultMaxCols
	}
	if o.MaxCols > hardMaxCols {
		o.MaxCols = hardMaxCols
	}
	if o.PageStart < 1 {
		o.PageStart = 1
	}
	if o.PageEnd <= 0 {
		o.PageEnd = o.PageStart + defaultPageSpan - 1
	}
	if o.PageEnd < o.PageStart {
		o.PageEnd = o.PageStart
	}
	if o.PageEnd-o.PageStart+1 > hardPageSpan {
		o.PageEnd = o.PageStart + hardPageSpan - 1
	}
	switch strings.ToLower(strings.TrimSpace(o.ImageDetail)) {
	case "high":
		o.ImageDetail = "high"
	default:
		o.ImageDetail = "low"
	}
	o.ArchiveMember = strings.TrimSpace(o.ArchiveMember)
	o.Sheet = strings.TrimSpace(o.Sheet)
	return o
}

// Read extracts content from hostID:filePath according to opts.
func (r *Reader) Read(ctx context.Context, hostID provider.HostID, filePath string, opts ReadOptions) (ReadResult, error) {
	if r == nil || r.reg == nil {
		return ReadResult{}, errors.New("docparse: reader is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(filePath) == "" {
		return ReadResult{}, errors.New("docparse: file path is empty")
	}
	opts = opts.normalized()

	p, ok := r.reg.Get(hostID)
	if !ok {
		return ReadResult{}, fmt.Errorf("docparse: unknown host %q", hostID)
	}
	if err := provider.EnsureOnline(ctx, p); err != nil {
		return ReadResult{}, err
	}
	entry, err := p.Stat(ctx, filePath)
	if err != nil {
		return ReadResult{}, err
	}
	if entry.IsDir {
		return ReadResult{}, fmt.Errorf("docparse: %q is a directory", filePath)
	}
	if entry.HostID == "" {
		entry.HostID = hostID
	}
	if entry.Path == "" {
		entry.Path = filePath
	}

	meta := baseMetadata(hostID, filePath)
	if entry.ModTime.IsZero() {
		meta["modified"] = ""
	} else {
		meta["modified"] = entry.ModTime.UTC().Format(time.RFC3339)
	}

	// iCloud protection: never trigger a download for a cloud-only placeholder.
	if entry.IsCloudOnly() && !opts.MaterializeICloud {
		return ReadResult{
			Kind:       "cloud_only",
			MimeType:   entry.MimeType,
			TotalBytes: entry.Size,
			Metadata:   meta,
		}, nil
	}

	if opts.ArchiveMember != "" {
		return r.readArchiveMember(ctx, p, entry, opts, meta)
	}

	format := opts.Format
	if format == "" {
		format = detectFileFormat(entry)
	}

	switch format {
	case "text", "markdown":
		kind := "text"
		if format == "markdown" {
			kind = "markdown"
		}
		return r.readTextFile(ctx, p, entry, opts, meta, kind)
	case "csv":
		return r.readCSV(ctx, p, entry, opts, meta)
	case "excel":
		return r.readExcel(ctx, p, entry, opts, meta)
	case "word":
		return r.readWord(ctx, p, entry, opts, meta)
	case "pdf":
		return r.readPDF(ctx, p, entry, opts, meta)
	case "image":
		return r.readImage(ctx, p, entry, opts, meta)
	case "wechat":
		return r.readWeChatImage(ctx, p, entry, opts, meta)
	case "archive":
		return r.readArchiveSummary(ctx, p, entry, opts, meta)
	case "outline":
		if strings.EqualFold(entry.Ext, ".docx") || strings.EqualFold(entry.Ext, ".doc") {
			return r.readWord(ctx, p, entry, opts, meta)
		}
		return ReadResult{}, fmt.Errorf("%w: outline is only available for Word documents", ErrUnsupportedFormat)
	default:
		return ReadResult{}, fmt.Errorf("%w: %q", ErrUnsupportedFormat, entry.Ext)
	}
}

func baseMetadata(hostID provider.HostID, filePath string) map[string]any {
	return map[string]any{
		"untrusted_content": true,
		"source_host":       string(hostID),
		"source_path":       filePath,
	}
}

func detectFileFormat(entry provider.Entry) string {
	ext := strings.ToLower(entry.Ext)
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(entry.Name))
	}
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(entry.Path))
	}
	switch ext {
	case ".md", ".markdown", ".mdx":
		return "markdown"
	case ".csv", ".tsv":
		return "csv"
	case ".xlsx", ".xls", ".xlsm":
		return "excel"
	case ".docx", ".doc":
		return "word"
	case ".pdf":
		return "pdf"
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		return "image"
	case ".dat":
		return "wechat"
	}
	if preview.IsArchiveName(entry.Name) || preview.IsArchiveName(entry.Path) {
		return "archive"
	}
	return "text"
}

func mimeForEntry(entry provider.Entry) string {
	if entry.MimeType != "" {
		return entry.MimeType
	}
	ext := strings.ToLower(entry.Ext)
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(entry.Name))
	}
	if ext == "" {
		return "application/octet-stream"
	}
	if mt := mime.TypeByExtension(ext); mt != "" {
		return mt
	}
	return "application/octet-stream"
}

// ensureLocal returns a local filesystem path for entry, downloading remote
// random-access formats through the preview cache within the 50 MB auto-cache
// limit.
func (r *Reader) ensureLocal(ctx context.Context, p provider.FileProvider, entry provider.Entry) (string, error) {
	if entry.HostID == "" || entry.HostID == provider.LocalHostID {
		return entry.Path, nil
	}
	rc, err := r.ensureRemoteCache()
	if err != nil {
		return "", err
	}
	localPath, err := rc.EnsureLocal(ctx, r.reg, preview.ActiveTarget{
		HostID: entry.HostID,
		Path:   entry.Path,
		Entry:  entry,
	}, false)
	if err != nil {
		if errors.Is(err, preview.ErrRemoteConfirmRequired) {
			return "", fmt.Errorf("remote file exceeds the %d MB auto-cache limit: %w", preview.RemoteAutoCacheLimit/(1024*1024), err)
		}
		return "", err
	}
	return localPath, nil
}

// readRawCapped streams at most limit bytes from path.
func readRawCapped(ctx context.Context, p provider.FileProvider, path string, limit int64) ([]byte, bool, error) {
	if limit <= 0 {
		limit = maxTextFileBytes
	}
	rc, size, err := p.OpenRead(ctx, path, provider.ReadRange{})
	if err != nil {
		return nil, false, err
	}
	defer rc.Close()
	if size > 0 && size <= limit {
		limit = size
	}
	data, err := readLimited(rc, limit)
	if err != nil {
		return nil, false, err
	}
	truncated := size > int64(len(data))
	return data, truncated, nil
}

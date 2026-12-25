package search

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const (
	scanTimeout = 15 * time.Second
	scanEntries = 10_000
)

type directoryPager interface {
	ListPage(context.Context, string, string) ([]provider.Entry, string, error)
}

var liveScanSlots = make(chan struct{}, 4)

func (e *Engine) scanDirectory(ctx context.Context, req Request, pq ParsedQuery, emit func([]Hit)) Result {
	scanCtx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	select {
	case liveScanSlots <- struct{}{}:
	case <-scanCtx.Done():
		return Result{Status: scanInterruption(ctx)}
	}

	// Some file providers can block inside a read even after cancellation.
	// Keep their workers bounded and return the hits already found at the deadline.
	var mu sync.Mutex
	var partial []Hit
	report := func(batch []Hit) {
		mu.Lock()
		if scanCtx.Err() != nil {
			mu.Unlock()
			return
		}
		partial = append(partial, batch...)
		mu.Unlock()
		if emit != nil {
			emit(batch)
		}
	}
	done := make(chan Result, 1)
	go func() {
		defer func() { <-liveScanSlots }()
		done <- e.walkDirectory(scanCtx, req, pq, report)
	}()
	select {
	case result := <-done:
		if scanCtx.Err() != nil {
			result.Status = scanInterruption(ctx)
		}
		return result
	case <-scanCtx.Done():
		mu.Lock()
		defer mu.Unlock()
		return Result{Hits: topHits(partial, req.Limit), Status: scanInterruption(ctx)}
	}
}

func scanInterruption(ctx context.Context) Status {
	if ctx.Err() != nil {
		return Canceled
	}
	return Partial
}

func (e *Engine) walkDirectory(scanCtx context.Context, req Request, pq ParsedQuery, emit func([]Hit)) Result {
	if e.reg == nil || pq.Mode == ModeHost || pq.Mode == ModeTag {
		return Result{Status: Unavailable}
	}
	fs, ok := e.reg.Get(req.HostID)
	if !ok || !fs.Capabilities().Readable {
		return Result{Status: Unavailable}
	}
	if strings.TrimSpace(pq.Terms) == "" {
		return Result{Status: Complete}
	}
	if req.HostID == provider.LocalHostID && e.isExcludedPath(req.Directory) {
		return Result{Status: Unavailable}
	}
	dirs := []string{req.Directory}
	seen := map[string]bool{req.Directory: true}
	var records []store.FileRecord
	var hits []Hit
	result := Result{Status: Complete}
	checked, reads, emitted := 0, 0, 0
	var bytes int64
	maxReads, maxFile, maxBytes := 500, int64(4<<20), int64(64<<20)
	if fs.Kind() == "s3" {
		maxReads, maxFile, maxBytes = 100, 1<<20, 20<<20
	}
	root, err := fs.Stat(scanCtx, req.Directory)
	if err != nil || !root.IsDir || root.Symlink != "" || root.IsCloudOnly() {
		return Result{Status: Unavailable}
	}

scan:
	for len(dirs) > 0 {
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		for token := ""; ; {
			if scanCtx.Err() != nil {
				break scan
			}
			var entries []provider.Entry
			var next string
			var err error
			if pager, ok := fs.(directoryPager); ok {
				entries, next, err = pager.ListPage(scanCtx, dir, token)
			} else {
				entries, err = fs.ListDir(scanCtx, dir)
			}
			if err != nil {
				result.Status = Partial
				break
			}
			for _, entry := range entries {
				if scanCtx.Err() != nil {
					break scan
				}
				if checked == scanEntries {
					result.Status = Partial
					break scan
				}
				checked++
				if seen[entry.Path] || entry.Symlink != "" || entry.IsCloudOnly() {
					continue
				}
				if req.HostID == provider.LocalHostID && e.isExcludedPath(entry.Path) {
					continue
				}
				seen[entry.Path] = true
				if entry.IsDir {
					dirs = append(dirs, entry.Path)
				}

				record := store.FileRecord{HostID: string(req.HostID), Path: entry.Path, Name: entry.Name, IsDir: entry.IsDir, Size: entry.Size, ModTimeNs: entry.ModTime.UnixNano()}
				if pq.Mode != ModeContent {
					mem := e.buildMemEntry(record, 0)
					if hit, ok := matchEntry(&mem, pq); ok {
						records = append(records, record)
						if emit != nil && emitted < req.Limit {
							emit([]Hit{hit})
							emitted++
						}
					}
					continue
				}
				if entry.IsDir || entry.Size == 0 || !isSearchText(entry) {
					continue
				}
				if entry.Size > maxFile {
					result.Status = Partial
					continue
				}
				if reads == maxReads || bytes >= maxBytes {
					result.Status = Partial
					break scan
				}
				reads++
				readLimit := min(maxFile, maxBytes-bytes)
				hit, count, err := e.scanText(scanCtx, fs, record, pq.Terms, readLimit)
				bytes += count
				if err != nil {
					result.Status = Partial
				}
				if hit.Line > 0 {
					hits = append(hits, hit)
					if emit != nil && emitted < req.Limit {
						emit([]Hit{hit})
						emitted++
					}
				}
			}
			if next == "" {
				break
			}
			if next == token {
				result.Status = Partial
				break
			}
			token = next
		}
	}
	if scanCtx.Err() != nil {
		result.Status = Partial
	}
	if pq.Mode == ModeContent {
		if req.HostID == provider.LocalHostID {
			if sem, ok := e.semanticMatches(scanCtx, pq.Terms, req.Limit); ok && len(sem) > 0 {
				filtered := e.filterSemanticMatches(sem, nil, false, req.Directory)
				if len(filtered) > 0 {
					hits = e.hybridContentHits(hits, filtered, req.Limit)
				}
			}
		}
		result.Hits = topHits(hits, req.Limit)
	} else {
		result.Hits = e.rankRecords(scanCtx, pq, records, req.Limit)
	}
	return result
}

func isSearchText(entry provider.Entry) bool {
	switch strings.ToLower(entry.Ext) {
	case ".txt", ".md", ".markdown", ".rst", ".log", ".csv", ".tsv", ".json", ".jsonl",
		".yaml", ".yml", ".toml", ".ini", ".conf", ".xml", ".html", ".htm", ".css", ".svg",
		".go", ".rs", ".py", ".js", ".ts", ".jsx", ".tsx", ".java", ".kt", ".c", ".cc",
		".h", ".hpp", ".cpp", ".rb", ".sh", ".sql", ".ps1", ".bat", ".cmd", ".cs",
		".swift", ".vue", ".svelte", ".php", ".lua", ".tex", ".properties":
		return true
	}
	return strings.HasPrefix(strings.ToLower(entry.MimeType), "text/") || strings.EqualFold(entry.Name, "Dockerfile") || strings.EqualFold(entry.Name, "Makefile")
}

func (e *Engine) scanText(ctx context.Context, fs provider.FileProvider, record store.FileRecord, term string, maxBytes int64) (Hit, int64, error) {
	if fs.Kind() == "local" {
		info, err := os.Lstat(record.Path)
		if err != nil || !info.Mode().IsRegular() {
			return Hit{}, 0, err
		}
	}
	reader, _, err := fs.OpenRead(ctx, record.Path, provider.ReadRange{Length: maxBytes})
	if err != nil {
		return Hit{}, 0, err
	}
	defer reader.Close()
	limited := &io.LimitedReader{R: reader, N: maxBytes}
	lines := bufio.NewReader(limited)
	needle := strings.ToLower(term)
	var hit Hit
	for line := 1; ; line++ {
		if ctx.Err() != nil {
			return hit, maxBytes - limited.N, ctx.Err()
		}
		text, err := lines.ReadString('\n')
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return Hit{}, maxBytes - limited.N, nil
		}
		if hit.Line == 0 {
			if at := strings.Index(strings.ToLower(text), needle); at >= 0 {
				ent := e.buildMemEntry(record, 0)
				hit = hitFromEntry(&ent, ent.baseScore, nil)
				hit.Line = line
				hit.Snippet = textSnippet(text, at)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
				if record.Size > maxBytes {
					err = io.ErrUnexpectedEOF
				}
			}
			return hit, maxBytes - limited.N, err
		}
	}
}

func textSnippet(text string, at int) string {
	start := min(len(text), max(0, at-48))
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	end := min(len(text), start+220)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	return strings.TrimSpace(text[start:end])
}

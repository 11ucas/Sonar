package preview

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	zipParallelFilesPerWorker = 8
	zipParallelMaxWorkers     = 8
	zipParallelBufferSize     = 128 * 1024
)

var errExtractSizeLimit = errors.New("extraction aborted: exceeded safety size limit")

// Seams for tests to lower extraction limits without writing gigabytes.
var (
	zipExtractMaxFiles = maxExtractFileCount
	zipExtractMaxBytes = int64(maxExtractTotalBytes)
)

type zipPathItem struct {
	Path  string
	IsDir bool
}

// hasZipPathConflicts reports whether archive entries may alias on common
// filesystems (case-insensitive names, 8.3 short names, trailing dots/spaces,
// duplicate paths, or a file used as a parent directory).
func hasZipPathConflicts(items []zipPathItem) bool {
	keys := make(map[string]bool, len(items))
	parents := make(map[string]struct{}, len(items))
	for _, item := range items {
		key := canonicalZipPathKey(item.Path)
		if key == "" || key == "." || keys[key] {
			return true
		}
		keys[key] = true
		for _, seg := range strings.Split(key, "/") {
			if isShortNameSegment(seg) || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
				return true
			}
		}
		parts := strings.Split(key, "/")
		for i := 1; i < len(parts); i++ {
			parents[strings.Join(parts[:i], "/")] = struct{}{}
		}
	}
	for _, item := range items {
		if item.IsDir {
			continue
		}
		if _, ok := parents[canonicalZipPathKey(item.Path)]; ok {
			return true
		}
	}
	return false
}

func canonicalZipPathKey(p string) string {
	return strings.ToLower(path.Clean(strings.ReplaceAll(p, "\\", "/")))
}

// isShortNameSegment conservatively matches DOS 8.3 short name aliases such
// as LONGFI~1.TXT so archives containing them fall back to serial extraction.
func isShortNameSegment(seg string) bool {
	base := seg
	if dot := strings.IndexByte(seg, '.'); dot >= 0 {
		base = seg[:dot]
		if len(seg)-dot-1 > 3 {
			return false
		}
	}
	if len(base) < 3 || len(base) > 8 {
		return false
	}
	tilde := strings.LastIndexByte(base, '~')
	if tilde < 1 || tilde > 6 {
		return false
	}
	digits := base[tilde+1:]
	if len(digits) < 1 || len(digits) > 3 {
		return false
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

type zipExtractTask struct {
	zipIndex int
	path     string
	target   string
	isDir    bool
}

type zipExtractPlan struct {
	tasks   []zipExtractTask
	workers int
}

// planZipExtract validates the archive and decides whether it can be extracted
// with a bounded worker pool. It returns ok=false when the caller should use
// the serial extraction path.
func planZipExtract(files []*zip.File, absDest string, password *string, numCPU int) (zipExtractPlan, bool, error) {
	if password != nil {
		return zipExtractPlan{}, false, nil
	}
	var plan zipExtractPlan
	items := make([]zipPathItem, 0, len(files))
	fileCount := 0
	for i, f := range files {
		if f.Flags&1 != 0 {
			return zipExtractPlan{}, false, nil
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		norm := normalizeArchivePath(f.Name)
		if norm == "" {
			continue
		}
		target, err := safeExtractTarget(absDest, norm)
		if err != nil {
			return zipExtractPlan{}, true, err
		}
		isDir := f.FileInfo().IsDir()
		if !isDir {
			fileCount++
		}
		plan.tasks = append(plan.tasks, zipExtractTask{
			zipIndex: i,
			path:     norm,
			target:   target,
			isDir:    isDir,
		})
		items = append(items, zipPathItem{Path: norm, IsDir: isDir})
	}
	if fileCount > zipExtractMaxFiles {
		return zipExtractPlan{}, true, fmt.Errorf("extraction aborted: exceeded %d file limit", zipExtractMaxFiles)
	}
	if hasZipPathConflicts(items) {
		return zipExtractPlan{}, false, nil
	}
	if fileCount <= zipParallelFilesPerWorker {
		return zipExtractPlan{}, false, nil
	}
	workers := min(zipParallelMaxWorkers, numCPU, fileCount/zipParallelFilesPerWorker)
	if workers < 2 {
		return zipExtractPlan{}, false, nil
	}
	plan.workers = workers
	return plan, true, nil
}

type extractByteBudget struct {
	remaining atomic.Int64
}

func newExtractByteBudget(limit int64) *extractByteBudget {
	b := &extractByteBudget{}
	b.remaining.Store(limit)
	return b
}

func (b *extractByteBudget) take(n int64) bool {
	if n <= 0 {
		return true
	}
	for {
		cur := b.remaining.Load()
		if cur < n {
			return false
		}
		if b.remaining.CompareAndSwap(cur, cur-n) {
			return true
		}
	}
}

// extractZipParallel runs a bounded worker pool over a zip archive. It returns
// used=false when the archive is not eligible and the caller should fall back
// to the serial extraction path.
func extractZipParallel(zr *zip.ReadCloser, absDest string) (ArchiveExtractResult, bool, error) {
	res := ArchiveExtractResult{DestDir: absDest}
	plan, ok, err := planZipExtract(zr.File, absDest, nil, runtime.NumCPU())
	if !ok || err != nil {
		return res, ok, err
	}

	// The zip reader's File.Open reads through the shared *os.File ReaderAt
	// (pread), so each worker gets independent SectionReaders without reparsing
	// the central directory per worker.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	budget := newExtractByteBudget(zipExtractMaxBytes)
	errs := make([]error, len(plan.tasks))
	bytesOut := make([]int64, len(plan.tasks))
	done := make([]bool, len(plan.tasks))
	var next atomic.Int64
	var wg sync.WaitGroup

	for w := 0; w < plan.workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, zipParallelBufferSize)
			for {
				if ctx.Err() != nil {
					return
				}
				i := int(next.Add(1) - 1)
				if i >= len(plan.tasks) {
					return
				}
				n, err := extractZipTask(ctx, zr, plan.tasks[i], budget, buf)
				if err != nil {
					errs[i] = err
					cancel()
					return
				}
				bytesOut[i] = n
				done[i] = true
			}
		}()
	}
	wg.Wait()

	firstErr := firstNonCancelError(errs)
	if firstErr != nil {
		for i, task := range plan.tasks {
			if done[i] && !task.isDir {
				_ = os.Remove(task.target)
			}
		}
		return res, true, firstErr
	}

	for i, task := range plan.tasks {
		if task.isDir {
			continue
		}
		res.ExtractedFiles++
		res.TotalBytes += bytesOut[i]
	}
	return res, true, nil
}

func firstNonCancelError(errs []error) error {
	var canceled error
	for _, err := range errs {
		if err == nil {
			continue
		}
		if errors.Is(err, context.Canceled) {
			if canceled == nil {
				canceled = err
			}
			continue
		}
		return err
	}
	return canceled
}

func extractZipTask(ctx context.Context, reader *zip.ReadCloser, task zipExtractTask, budget *extractByteBudget, buf []byte) (int64, error) {
	if task.isDir {
		return 0, os.MkdirAll(task.target, 0o755)
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if task.zipIndex >= len(reader.File) {
		return 0, zip.ErrFormat
	}
	f := reader.File[task.zipIndex]
	if f.Flags&1 != 0 {
		return 0, ErrArchiveEncrypted
	}
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	if err := os.MkdirAll(filepath.Dir(task.target), 0o755); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(task.target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	n, copyErr := copyZipEntry(ctx, out, rc, buf, budget)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(task.target)
		return 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(task.target)
		return 0, closeErr
	}
	return n, nil
}

func copyZipEntry(ctx context.Context, out io.Writer, r io.Reader, buf []byte, budget *extractByteBudget) (int64, error) {
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, readErr := r.Read(buf)
		if n > 0 {
			if !budget.take(int64(n)) {
				return total, errExtractSizeLimit
			}
			written := 0
			for written < n {
				if err := ctx.Err(); err != nil {
					return total, err
				}
				wn, werr := out.Write(buf[written:n])
				written += wn
				total += int64(wn)
				if werr != nil {
					return total, werr
				}
				if wn == 0 {
					return total, io.ErrShortWrite
				}
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}

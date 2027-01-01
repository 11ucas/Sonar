package preview

import (
	"archive/zip"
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
	maxZipParallelWorkers        = 8
	zipParallelFilesPerWorker    = 8
	zipParallelCopyBufferBytes   = 256 * 1024
	zipParallelMinArchiveEntries = 16
	maxZip83BaseBytes            = 6
	maxZip83ExtBytes             = 3
)

var (
	errZipArchiveChanged    = errors.New("zip archive changed during extraction")
	errZipParallelSizeLimit = errors.New("extraction aborted: exceeded safety size limit")
	zipParallelBeforeJob    func(zipParallelJob)
)

type archiveExtractLimits struct {
	maxFiles      int
	maxTotalBytes int64
}

var defaultArchiveExtractLimits = archiveExtractLimits{
	maxFiles:      maxExtractFileCount,
	maxTotalBytes: maxExtractTotalBytes,
}

type zipParallelJob struct {
	index          int
	name           string
	target         string
	isDir          bool
	declaredSize   int64
	compressedSize uint64
	crc32          uint32
	method         uint16
	flags          uint16
}

type zipParallelPlan struct {
	jobs      []zipParallelJob
	fileCount int
}

type zipParallelResult struct {
	bytes int64
	err   error
}

type zipParallelArchive struct {
	filePath string
	reader   *zip.Reader
	baseInfo os.FileInfo
	files    []*os.File
	pool     chan *os.File
}

// tryExtractZipParallel extracts a conflict-free, unencrypted ZIP through a
// bounded worker pool. It returns handled=false when the caller must use the
// serial path: encrypted entries, path conflicts (case-insensitive, 8.3 short
// names, file/dir clashes), unsafe paths, limit violations, or too few files.
func tryExtractZipParallel(archive *zipParallelArchive, absDest string, limits archiveExtractLimits) (int, int64, bool, error) {
	cpus := runtime.NumCPU()
	if cpus < 2 || len(archive.reader.File) < zipParallelMinArchiveEntries {
		return 0, 0, false, nil
	}
	plan, ok := planZipParallelExtraction(archive.reader, absDest, limits)
	if !ok {
		return 0, 0, false, nil
	}
	workers := zipParallelWorkerCount(plan.fileCount, cpus)
	if workers < 2 {
		return 0, 0, false, nil
	}
	if err := archive.grow(workers); err != nil {
		return 0, 0, true, err
	}
	fileCount, totalBytes, err := runZipParallelWorkers(archive.reader, plan, workers, limits)
	return fileCount, totalBytes, true, err
}

func openZipParallelArchive(filePath string) (*zipParallelArchive, error) {
	base, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	info, err := base.Stat()
	if err != nil {
		_ = base.Close()
		return nil, err
	}
	archive := &zipParallelArchive{
		filePath: filePath,
		baseInfo: info,
		files:    []*os.File{base},
		pool:     make(chan *os.File, maxZipParallelWorkers),
	}
	archive.pool <- base
	archive.reader, err = zip.NewReader(archive, info.Size())
	if err != nil {
		archive.close()
		return nil, err
	}
	return archive, nil
}

func (a *zipParallelArchive) ReadAt(p []byte, off int64) (int, error) {
	if len(a.files) == 1 {
		return a.files[0].ReadAt(p, off)
	}
	f := <-a.pool
	defer func() {
		a.pool <- f
	}()
	return f.ReadAt(p, off)
}

func (a *zipParallelArchive) grow(workers int) error {
	for len(a.files) < workers {
		f, err := os.Open(a.filePath)
		if err != nil {
			return err
		}
		info, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return err
		}
		if info.Size() != a.baseInfo.Size() || !os.SameFile(a.baseInfo, info) {
			_ = f.Close()
			return errZipArchiveChanged
		}
		a.files = append(a.files, f)
		a.pool <- f
	}
	return nil
}

func (a *zipParallelArchive) close() {
	for _, f := range a.files {
		_ = f.Close()
	}
	a.files = nil
}

func zipParallelWorkerCount(fileCount, cpus int) int {
	if fileCount <= 0 || cpus <= 0 {
		return 1
	}
	workers := min(maxZipParallelWorkers, cpus, fileCount/zipParallelFilesPerWorker)
	if workers < 1 {
		return 1
	}
	return workers
}

func planZipParallelExtraction(zr *zip.Reader, absDest string, limits archiveExtractLimits) (zipParallelPlan, bool) {
	plan := zipParallelPlan{jobs: make([]zipParallelJob, 0, len(zr.File))}
	if limits.maxFiles <= 0 || limits.maxTotalBytes <= 0 {
		return zipParallelPlan{}, false
	}

	nodes := make(map[string]bool, len(zr.File))
	var declaredTotal int64
	hasLiteral83Alias := false
	for index, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.Flags&1 != 0 {
			return zipParallelPlan{}, false
		}
		norm := normalizeArchivePath(f.Name)
		if norm == "" {
			continue
		}
		isDir := f.FileInfo().IsDir()
		target, err := safeExtractTarget(absDest, norm)
		if err != nil {
			return zipParallelPlan{}, false
		}
		folded, literalAlias := foldArchiveRelativePath(path.Clean(norm))
		hasLiteral83Alias = hasLiteral83Alias || literalAlias
		if folded == "" {
			return zipParallelPlan{}, false
		}
		if _, exists := nodes[folded]; exists {
			return zipParallelPlan{}, false
		}
		nodes[folded] = isDir

		if isDir {
			plan.jobs = append(plan.jobs, zipParallelJob{
				index:  index,
				name:   f.Name,
				target: target,
				isDir:  true,
			})
			continue
		}

		if plan.fileCount >= limits.maxFiles {
			return zipParallelPlan{}, false
		}
		if f.UncompressedSize64 > uint64(limits.maxTotalBytes) {
			return zipParallelPlan{}, false
		}
		size := int64(f.UncompressedSize64)
		if declaredTotal > limits.maxTotalBytes-size {
			return zipParallelPlan{}, false
		}
		declaredTotal += size
		plan.fileCount++
		plan.jobs = append(plan.jobs, zipParallelJob{
			index:          index,
			name:           f.Name,
			target:         target,
			declaredSize:   size,
			compressedSize: f.CompressedSize64,
			crc32:          f.CRC32,
			method:         f.Method,
			flags:          f.Flags,
		})
	}

	if plan.fileCount == 0 || !zipParallelNodesSafe(nodes, hasLiteral83Alias) {
		return zipParallelPlan{}, false
	}
	return plan, true
}

func foldArchiveRelativePath(rel string) (string, bool) {
	var b strings.Builder
	b.Grow(len(rel))
	hasLiteralAlias := false
	for rel != "" {
		part := rel
		if slash := strings.IndexByte(rel, '/'); slash >= 0 {
			part = rel[:slash]
			rel = rel[slash+1:]
		} else {
			rel = ""
		}
		part = strings.TrimRight(part, " .")
		if part == "" || part == "." || part == ".." {
			return "", false
		}
		folded := strings.ToLower(part)
		if _, ok := zip83LiteralAliasKey(folded); ok {
			hasLiteralAlias = true
		}
		b.WriteString(folded)
		if rel != "" {
			b.WriteByte('/')
		}
	}
	return b.String(), hasLiteralAlias
}

func zipParallelNodesSafe(nodes map[string]bool, hasLiteral83Alias bool) bool {
	for name := range nodes {
		for parent := path.Dir(name); parent != "." && parent != "/"; parent = path.Dir(parent) {
			if isDir, exists := nodes[parent]; exists && !isDir {
				return false
			}
		}
	}
	if !hasLiteral83Alias {
		return true
	}

	childrenByParent := make(map[string]map[string]struct{}, len(nodes))
	for name := range nodes {
		for current := name; current != "." && current != "/"; current = path.Dir(current) {
			parent := path.Dir(current)
			base := path.Base(current)
			children := childrenByParent[parent]
			if children == nil {
				children = make(map[string]struct{})
				childrenByParent[parent] = children
			}
			children[base] = struct{}{}
			if parent == current {
				break
			}
		}
	}
	for _, children := range childrenByParent {
		if zip83NamesConflict(children) {
			return false
		}
	}
	return true
}

type zip83AliasKey struct {
	base  [maxZip83BaseBytes]byte
	ext   [maxZip83ExtBytes]byte
	baseN uint8
	extN  uint8
}

// zip83NamesConflict reports whether any literal 8.3 short name in the same
// directory could collide with the short name Windows generates for a long
// entry. Names are lowercased and have trailing dots/spaces removed.
func zip83NamesConflict(names map[string]struct{}) bool {
	if len(names) < 2 {
		return false
	}
	literals := make(map[zip83AliasKey]struct{})
	generated := make([]zip83AliasKey, 0, len(names))
	for name := range names {
		if key, ok := zip83LiteralAliasKey(name); ok {
			literals[key] = struct{}{}
			continue
		}
		if key, ok := zip83GeneratedAliasKey(name); ok {
			generated = append(generated, key)
		}
	}
	if len(literals) == 0 || len(generated) == 0 {
		return false
	}
	for _, key := range generated {
		if _, ok := literals[key]; ok {
			return true
		}
	}
	return false
}

func zip83LiteralAliasKey(name string) (zip83AliasKey, bool) {
	if !isExactZip83Name(name) {
		return zip83AliasKey{}, false
	}
	stem, ext := splitZip83Name(name)
	tilde := strings.LastIndexByte(stem, '~')
	if tilde <= 0 || tilde+1 >= len(stem) {
		return zip83AliasKey{}, false
	}
	for i := tilde + 1; i < len(stem); i++ {
		if stem[i] < '0' || stem[i] > '9' {
			return zip83AliasKey{}, false
		}
	}
	base := stem[:tilde]
	if len(base) > maxZip83BaseBytes || len(ext) > maxZip83ExtBytes {
		return zip83AliasKey{}, false
	}
	var key zip83AliasKey
	copy(key.base[:], base)
	copy(key.ext[:], ext)
	key.baseN = uint8(len(base))
	key.extN = uint8(len(ext))
	return key, true
}

func zip83GeneratedAliasKey(name string) (zip83AliasKey, bool) {
	if isExactZip83Name(name) {
		return zip83AliasKey{}, false
	}
	stem, ext := splitZip83Name(name)
	if stem == "" {
		stem, ext = ext, ""
	}
	var key zip83AliasKey
	for i := 0; i < len(stem) && int(key.baseN) < len(key.base); i++ {
		if isWindows83Byte(stem[i]) {
			key.base[key.baseN] = stem[i]
			key.baseN++
		}
	}
	for i := 0; i < len(ext) && int(key.extN) < len(key.ext); i++ {
		if isWindows83Byte(ext[i]) {
			key.ext[key.extN] = ext[i]
			key.extN++
		}
	}
	if key.baseN == 0 {
		return zip83AliasKey{}, false
	}
	return key, true
}

func splitZip83Name(name string) (string, string) {
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		return name[:dot], name[dot+1:]
	}
	return name, ""
}

func isExactZip83Name(name string) bool {
	stem, ext := splitZip83Name(name)
	if stem == "" || len(stem) > 8 || len(ext) > 3 {
		return false
	}
	for i := 0; i < len(stem); i++ {
		if !isWindows83Byte(stem[i]) {
			return false
		}
	}
	for i := 0; i < len(ext); i++ {
		if !isWindows83Byte(ext[i]) {
			return false
		}
	}
	return true
}

func isWindows83Byte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	}
	switch b {
	case '!', '#', '$', '%', '&', '\'', '(', ')', '-', '@', '^', '_', '`', '{', '}', '~':
		return true
	default:
		return false
	}
}

func runZipParallelWorkers(reader *zip.Reader, plan zipParallelPlan, workers int, limits archiveExtractLimits) (int, int64, error) {
	if plan.fileCount > limits.maxFiles {
		return 0, 0, fmt.Errorf("extraction aborted: exceeded %d file limit", limits.maxFiles)
	}
	if limits.maxTotalBytes <= 0 {
		return 0, 0, errZipParallelSizeLimit
	}
	if len(plan.jobs) == 0 {
		return 0, 0, nil
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(plan.jobs) {
		workers = len(plan.jobs)
	}

	results := make([]zipParallelResult, len(plan.jobs))
	var next atomic.Int64
	var failed atomic.Bool
	var dirs sync.Map
	var budget atomic.Int64
	budget.Store(limits.maxTotalBytes)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, zipParallelCopyBufferBytes)
			for {
				if failed.Load() {
					return
				}
				idx := int(next.Add(1) - 1)
				if idx >= len(plan.jobs) {
					return
				}
				job := plan.jobs[idx]
				if zipParallelBeforeJob != nil {
					zipParallelBeforeJob(job)
				}
				written, jobErr := extractZipParallelJob(reader, job, &dirs, &budget, limits, buf)
				results[idx] = zipParallelResult{bytes: written, err: jobErr}
				if jobErr != nil {
					failed.Store(true)
				}
			}
		}()
	}
	wg.Wait()

	var files int
	var totalBytes int64
	for i, result := range results {
		if result.err != nil {
			return files, totalBytes, result.err
		}
		totalBytes += result.bytes
		if !plan.jobs[i].isDir {
			files++
		}
	}
	return files, totalBytes, nil
}

func extractZipParallelJob(reader *zip.Reader, job zipParallelJob, dirs *sync.Map, budget *atomic.Int64, limits archiveExtractLimits, buf []byte) (int64, error) {
	if job.index < 0 || job.index >= len(reader.File) {
		return 0, errZipArchiveChanged
	}
	f := reader.File[job.index]
	if f.Name != job.name {
		return 0, errZipArchiveChanged
	}

	if job.isDir {
		if !f.FileInfo().IsDir() || f.Mode()&os.ModeSymlink != 0 {
			return 0, errZipArchiveChanged
		}
		return 0, ensureZipParallelDir(job.target, dirs)
	}

	if f.UncompressedSize64 != uint64(job.declaredSize) ||
		f.CompressedSize64 != job.compressedSize ||
		f.CRC32 != job.crc32 ||
		f.Method != job.method ||
		f.Flags != job.flags ||
		f.FileInfo().IsDir() ||
		f.Mode()&os.ModeSymlink != 0 {
		return 0, errZipArchiveChanged
	}
	if f.Flags&1 != 0 {
		return 0, ErrArchiveEncrypted
	}

	if err := ensureZipParallelDir(filepath.Dir(job.target), dirs); err != nil {
		return 0, err
	}

	if job.declaredSize < 0 || job.declaredSize > limits.maxTotalBytes {
		return 0, errZipParallelSizeLimit
	}
	if job.declaredSize > 0 {
		if remaining := budget.Add(-job.declaredSize); remaining < 0 {
			budget.Add(job.declaredSize)
			return 0, errZipParallelSizeLimit
		}
	}
	releaseBudget := func(written int64) {
		if unused := job.declaredSize - written; unused > 0 {
			budget.Add(unused)
		}
	}

	rc, err := f.Open()
	if err != nil {
		releaseBudget(0)
		return 0, err
	}
	out, err := os.OpenFile(job.target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		_ = rc.Close()
		releaseBudget(0)
		return 0, err
	}

	written, copyErr := io.CopyBuffer(archiveWriterOnly{out}, io.LimitReader(rc, job.declaredSize+1), buf)
	rcCloseErr := rc.Close()
	outCloseErr := out.Close()
	if copyErr == nil && rcCloseErr != nil {
		copyErr = rcCloseErr
	}
	if copyErr == nil && outCloseErr != nil {
		copyErr = outCloseErr
	}
	if copyErr == nil && written > job.declaredSize {
		copyErr = zip.ErrFormat
	}
	if copyErr != nil {
		_ = os.Remove(job.target)
		releaseBudget(0)
		return 0, copyErr
	}
	releaseBudget(written)
	return written, nil
}

func ensureZipParallelDir(dir string, cache *sync.Map) error {
	if _, ok := cache.Load(dir); ok {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cache.Store(dir, struct{}{})
	return nil
}

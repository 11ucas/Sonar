package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/11ucas/sonar/internal/provider"
)

// Seams allow tests to simulate EXDEV / platform rename failures without
// requiring a second mounted volume.
var (
	renameExclusiveFn = renameExclusive
	renameReplaceFn   = renameReplace
	copyWorkerLimitFn = defaultCopyWorkerLimit
	copyFileWorkerFn  = defaultCopyFileWorker
)

const (
	copyBufferSize = 256 << 10
	minCopyWorkers = 4
	maxCopyWorkers = 12
	maxCopyErrors  = 8
)

type copyEntryKind uint8

const (
	copyEntryRegular copyEntryKind = iota
	copyEntryDir
	copyEntrySymlink
	copyEntryOther
)

type copyNode struct {
	kind       copyEntryKind
	name       string
	info       os.FileInfo
	children   []copyNode
	hasSpecial bool
}

type copyJob struct {
	src  string
	dst  string
	info os.FileInfo
	wg   *sync.WaitGroup
}

type copyState struct {
	ctx         context.Context
	cancel      context.CancelFunc
	progress    provider.OperationProgress
	total       int64
	copied      atomic.Int64
	progressMu  sync.Mutex
	workerLimit int
	fileCount   int
	startOnce   sync.Once
	jobs        chan copyJob
	workers     sync.WaitGroup
	bufferPool  chan []byte
	errMu       sync.Mutex
	errs        []error
}

func newCopyState(ctx context.Context, cancel context.CancelFunc, progress provider.OperationProgress, total int64, fileCount int) *copyState {
	return &copyState{
		ctx:         ctx,
		cancel:      cancel,
		progress:    progress,
		total:       total,
		workerLimit: copyWorkerLimitFn(),
		fileCount:   fileCount,
		bufferPool:  make(chan []byte, maxCopyWorkers),
	}
}

func defaultCopyWorkerLimit() int {
	n := runtime.GOMAXPROCS(0)
	if n < minCopyWorkers {
		n = minCopyWorkers
	}
	if n > maxCopyWorkers {
		n = maxCopyWorkers
	}
	return n
}

func defaultCopyFileWorker(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) error {
	return copyRegularFile(ctx, src, dst, info, st, false)
}

func (s *copyState) reportCurrent() {
	if s.progress == nil {
		return
	}
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	copied := s.copied.Load()
	if s.total > 0 && copied > s.total {
		copied = s.total
	}
	s.progress(copied, s.total)
}

func (s *copyState) add(n int64) {
	if n <= 0 {
		return
	}
	s.copied.Add(n)
	if s.progress == nil {
		return
	}
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	copied := s.copied.Load()
	if copied > s.total && s.total > 0 {
		copied = s.total
		s.copied.Store(copied)
	}
	s.progress(copied, s.total)
}

func (s *copyState) finish() {
	s.copied.Store(s.total)
	s.reportCurrent()
}

func (s *copyState) acquireBuffer(size int64) []byte {
	n := size
	if n <= 0 {
		n = 1
	}
	if n > copyBufferSize {
		n = copyBufferSize
	}
	for {
		select {
		case buf := <-s.bufferPool:
			if int64(cap(buf)) >= n {
				return buf[:int(n)]
			}
		default:
			return make([]byte, int(n))
		}
	}
}

func (s *copyState) releaseBuffer(buf []byte) {
	if cap(buf) == 0 || cap(buf) > copyBufferSize {
		return
	}
	select {
	case s.bufferPool <- buf[:0]:
	default:
	}
}

func (s *copyState) startWorkers() {
	n := s.workerLimit
	if n <= 0 {
		n = minCopyWorkers
	}
	if s.fileCount > 0 && s.fileCount < n {
		n = s.fileCount
	}
	if n <= 0 {
		n = 1
	}
	s.jobs = make(chan copyJob, n*2)
	for i := 0; i < n; i++ {
		s.workers.Add(1)
		go func() {
			defer s.workers.Done()
			for job := range s.jobs {
				if err := copyFileWorkerFn(s.ctx, job.src, job.dst, job.info, s); err != nil {
					s.recordError(err)
				}
				job.wg.Done()
			}
		}()
	}
}

func (s *copyState) enqueueFile(src, dst string, info os.FileInfo, wg *sync.WaitGroup) bool {
	if err := s.ctx.Err(); err != nil {
		s.recordError(err)
		return false
	}
	s.startOnce.Do(s.startWorkers)
	wg.Add(1)
	select {
	case s.jobs <- copyJob{src: src, dst: dst, info: info, wg: wg}:
		return true
	case <-s.ctx.Done():
		wg.Done()
		if err := s.ctx.Err(); err != nil {
			s.recordError(err)
		}
		return false
	}
}

func (s *copyState) close() {
	if s.jobs != nil {
		close(s.jobs)
		s.workers.Wait()
	}
}

func (s *copyState) recordError(err error) {
	if err == nil {
		return
	}
	canceled := errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
	s.errMu.Lock()
	if !(canceled && len(s.errs) > 0) && len(s.errs) < maxCopyErrors {
		s.errs = append(s.errs, err)
	}
	cancel := s.cancel
	s.errMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *copyState) error() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	switch len(s.errs) {
	case 0:
		return nil
	case 1:
		return s.errs[0]
	default:
		return errors.Join(s.errs...)
	}
}

func (s *copyState) errorOr(fallback error) error {
	if err := s.error(); err != nil {
		return err
	}
	return fallback
}

// scanCopyTree captures entry metadata once so copying does not repeat the
// directory walk and lstat calls used to calculate progress totals.
func scanCopyTree(path string, info os.FileInfo) (*copyNode, int64, int, error) {
	node := &copyNode{info: info}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		node.kind = copyEntrySymlink
		node.info = nil
		return node, 0, 0, nil
	case info.IsDir():
		node.kind = copyEntryDir
		total, files, err := scanCopyDir(path, node)
		return node, total, files, err
	case info.Mode().IsRegular():
		node.kind = copyEntryRegular
		return node, info.Size(), 1, nil
	default:
		node.kind = copyEntryOther
		return node, 0, 0, nil
	}
}

func scanCopyDir(src string, node *copyNode) (int64, int, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return 0, 0, err
	}
	children := make([]copyNode, len(entries))
	var total int64
	var files int
	for i, entry := range entries {
		child := &children[i]
		child.name = entry.Name()
		childSrc := filepath.Join(src, child.name)
		if entry.Type()&os.ModeSymlink != 0 {
			child.kind = copyEntrySymlink
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return 0, 0, err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			child.kind = copyEntrySymlink
			child.info = nil
		case info.IsDir():
			child.kind = copyEntryDir
			child.info = info
			subTotal, subFiles, err := scanCopyDir(childSrc, child)
			if err != nil {
				return 0, 0, err
			}
			total += subTotal
			files += subFiles
			if child.hasSpecial {
				node.hasSpecial = true
			}
		case info.Mode().IsRegular():
			child.kind = copyEntryRegular
			child.info = info
			total += info.Size()
			files++
		default:
			child.kind = copyEntryOther
			child.info = info
			node.hasSpecial = true
		}
	}
	node.children = children
	return total, files, nil
}

// Copy copies srcPath to dstPath preserving timestamps, permissions, symlinks
// and platform metadata. Files are written to a temporary sibling and
// published atomically; directories are staged and published together.
func (p *Provider) Copy(ctx context.Context, srcPath, dstPath string) error {
	return p.CopyWithProgress(ctx, srcPath, dstPath, nil)
}

func (p *Provider) CopyWithProgress(ctx context.Context, srcPath, dstPath string, progress provider.OperationProgress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	srcClean := filepath.Clean(srcPath)
	dstClean := filepath.Clean(dstPath)
	if srcClean == dstClean {
		return fmt.Errorf("source and destination are the same path: %s", srcClean)
	}
	if isPathInside(dstClean, srcClean) {
		return fmt.Errorf("cannot copy %q into itself", srcClean)
	}
	info, err := os.Lstat(srcClean)
	if err != nil {
		return err
	}
	tree, total, files, err := scanCopyTree(srcClean, info)
	if err != nil {
		return err
	}
	copyCtx, cancel := context.WithCancel(ctx)
	st := newCopyState(copyCtx, cancel, progress, total, files)
	defer st.close()
	defer cancel()
	st.reportCurrent()
	var copyErr error
	switch tree.kind {
	case copyEntryDir:
		copyErr = copyDirTop(copyCtx, srcClean, dstClean, tree, st)
	case copyEntrySymlink:
		if err := copyCtx.Err(); err != nil {
			copyErr = err
		} else {
			copyErr = copySymlinkAtomic(srcClean, dstClean, st)
		}
	case copyEntryRegular:
		if err := copyCtx.Err(); err != nil {
			copyErr = err
		} else {
			copyErr = copyRegularAtomic(copyCtx, srcClean, dstClean, info, st)
		}
	default:
		copyErr = fmt.Errorf("unsupported file type: %s", srcClean)
	}
	if copyErr != nil {
		if st.error() == nil {
			st.recordError(copyErr)
		}
		return st.errorOr(copyErr)
	}
	if err := st.error(); err != nil {
		return err
	}
	st.finish()
	return nil
}

// Rename moves oldPath to newPath without overwriting an existing target. When
// source and destination are on different filesystems/volumes the move falls
// back to copy, verify, then delete source.
func (p *Provider) Rename(ctx context.Context, oldPath, newPath string) error {
	return p.MoveWithProgress(ctx, oldPath, newPath, nil)
}

func (p *Provider) MoveWithProgress(ctx context.Context, oldPath, newPath string, progress provider.OperationProgress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	oldClean := filepath.Clean(oldPath)
	newClean := filepath.Clean(newPath)
	if oldClean == newClean {
		_, err := os.Lstat(oldClean)
		return err
	}
	if isPathInside(newClean, oldClean) {
		return fmt.Errorf("cannot move %q into itself", oldClean)
	}
	err := renameExclusiveFn(oldClean, newClean)
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrExist) || errors.Is(err, provider.ErrConflict) {
		return provider.ErrConflict
	}
	if errors.Is(err, provider.ErrUnsupported) {
		if _, lerr := os.Lstat(newClean); lerr == nil {
			return provider.ErrConflict
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return lerr
		}
		err = os.Rename(oldClean, newClean)
		if err == nil {
			return nil
		}
	}
	if !isCrossDeviceError(err) {
		return err
	}
	return moveCrossDevice(ctx, oldClean, newClean, progress)
}

func moveCrossDevice(ctx context.Context, oldPath, newPath string, progress provider.OperationProgress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(newPath); err == nil {
		return provider.ErrConflict
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(newPath)
	if _, err := os.Lstat(parent); err != nil {
		return err
	}
	container, err := os.MkdirTemp(parent, ".sonar-move-*")
	if err != nil {
		return err
	}
	defer removeAllWritable(container)
	inner := filepath.Join(container, "item")

	info, err := os.Lstat(oldPath)
	if err != nil {
		return err
	}
	tree, total, files, err := scanCopyTree(oldPath, info)
	if err != nil {
		return err
	}
	copyCtx, cancel := context.WithCancel(ctx)
	st := newCopyState(copyCtx, cancel, progress, total, files)
	defer st.close()
	defer cancel()
	st.reportCurrent()
	if err := copyCtx.Err(); err != nil {
		return err
	}
	if err := copyEntryToNew(copyCtx, oldPath, inner, tree, st); err != nil {
		if st.error() == nil {
			st.recordError(err)
		}
		return st.errorOr(err)
	}
	if err := st.error(); err != nil {
		return err
	}
	if err := copyCtx.Err(); err != nil {
		return err
	}
	if err := verifyCopiedTree(oldPath, inner); err != nil {
		return fmt.Errorf("verify cross-volume move: %w", err)
	}
	if err := renameExclusiveFn(inner, newPath); err != nil {
		if errors.Is(err, os.ErrExist) || errors.Is(err, provider.ErrConflict) {
			return provider.ErrConflict
		}
		if errors.Is(err, provider.ErrUnsupported) {
			if _, lerr := os.Lstat(newPath); lerr == nil {
				return provider.ErrConflict
			}
			if rerr := os.Rename(inner, newPath); rerr != nil {
				return rerr
			}
		} else {
			return err
		}
	}
	// The verified copy is now at newPath. Only delete the source after the
	// atomic publish succeeded. If source deletion fails, clean up the copy so
	// the failed move does not leave a duplicate or half-finished destination.
	if err := os.RemoveAll(oldPath); err != nil {
		_ = os.RemoveAll(newPath)
		return fmt.Errorf("remove source after cross-volume move: %w", err)
	}
	st.finish()
	return nil
}

func isPathInside(candidate, ancestor string) bool {
	cand := filepath.Clean(candidate)
	anc := filepath.Clean(ancestor)
	if cand == anc {
		return true
	}
	if strings.HasSuffix(anc, string(os.PathSeparator)) {
		return strings.HasPrefix(cand, anc)
	}
	return strings.HasPrefix(cand, anc+string(os.PathSeparator))
}

func copyDirTop(ctx context.Context, src, dst string, tree *copyNode, st *copyState) error {
	if err := ctx.Err(); err != nil {
		st.recordError(err)
		return st.errorOr(err)
	}
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if existing, err := os.Lstat(dst); err == nil {
		if existing.Mode()&os.ModeSymlink != 0 || !existing.IsDir() {
			return fmt.Errorf("cannot replace non-directory %q with directory", dst)
		}
	}
	staging, err := os.MkdirTemp(parent, ".sonar-copy-*")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = removeAllWritable(staging)
		}
	}()
	cloned := false
	if cloneTreeFn != nil && !tree.hasSpecial {
		if err := os.Remove(staging); err != nil {
			return err
		}
		ok, _ := cloneTreeFn(src, staging)
		if ok {
			cloned = true
		} else {
			if err := removeAllWritable(staging); err != nil {
				return err
			}
			if err := os.Mkdir(staging, 0o700); err != nil {
				return err
			}
		}
	}
	if cloned {
		st.add(st.total)
		if err := ctx.Err(); err != nil {
			st.recordError(err)
			return st.errorOr(err)
		}
	} else if err := st.copyDirInto(src, staging, tree); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		st.recordError(err)
		return st.errorOr(err)
	}
	if _, err := os.Lstat(dst); errors.Is(err, os.ErrNotExist) {
		if err := renameExclusive(staging, dst); err == nil {
			cleanup = false
			return nil
		} else if errors.Is(err, os.ErrExist) || errors.Is(err, provider.ErrConflict) {
			// Destination appeared concurrently; fall through to merge.
		} else if errors.Is(err, provider.ErrUnsupported) {
			if err := os.Rename(staging, dst); err == nil {
				cleanup = false
				return nil
			} else if !errors.Is(err, os.ErrExist) {
				return err
			}
		} else {
			return err
		}
	}
	if info, err := os.Lstat(dst); err != nil {
		return err
	} else if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("cannot merge directory into non-directory %q", dst)
	}
	// Staging root may carry read-only permissions from the source; restore
	// owner write access before moving children out of it.
	_ = os.Chmod(staging, 0o700)
	if err := mergeDir(staging, dst); err != nil {
		return err
	}
	return applyEntryMetadata(src, dst, tree.info)
}

// copyDirInto copies the scanned children of src into an existing directory
// dst and then applies source directory metadata to dst.
func (s *copyState) copyDirInto(src, dst string, node *copyNode) error {
	if err := s.ctx.Err(); err != nil {
		s.recordError(err)
		return s.errorOr(err)
	}
	var files sync.WaitGroup
	defer files.Wait()
	for i := range node.children {
		child := &node.children[i]
		if child.kind != copyEntryRegular {
			continue
		}
		childSrc := filepath.Join(src, child.name)
		childDst := filepath.Join(dst, child.name)
		if !s.enqueueFile(childSrc, childDst, child.info, &files) {
			if err := s.ctx.Err(); err != nil {
				return s.errorOr(err)
			}
			if err := s.error(); err != nil {
				return err
			}
			return fmt.Errorf("failed to schedule copy of %s", childSrc)
		}
	}
	if err := s.ctx.Err(); err != nil {
		s.recordError(err)
		return s.errorOr(err)
	}
	for i := range node.children {
		child := &node.children[i]
		if child.kind == copyEntryRegular {
			continue
		}
		childSrc := filepath.Join(src, child.name)
		childDst := filepath.Join(dst, child.name)
		if err := copyEntryToNew(s.ctx, childSrc, childDst, child, s); err != nil {
			if s.error() == nil {
				s.recordError(err)
			}
			return s.errorOr(err)
		}
	}
	files.Wait()
	if err := s.error(); err != nil {
		return err
	}
	if err := applyEntryMetadata(src, dst, node.info); err != nil {
		if s.error() == nil {
			s.recordError(err)
		}
		return s.errorOr(err)
	}
	return nil
}

// copyEntryToNew copies one entry to a path that must not already exist.
func copyEntryToNew(ctx context.Context, src, dst string, node *copyNode, st *copyState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch node.kind {
	case copyEntrySymlink:
		return copySymlink(src, dst)
	case copyEntryDir:
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		return st.copyDirInto(src, dst, node)
	case copyEntryRegular:
		return copyRegularFile(ctx, src, dst, node.info, st, false)
	default:
		return fmt.Errorf("unsupported file type: %s", src)
	}
}

func copySymlink(src, dst string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	return os.Symlink(target, dst)
}

func copySymlinkAtomic(src, dst string, st *copyState) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmp, err := reserveTempPath(parent, ".sonar-copy-*")
	if err != nil {
		return err
	}
	defer func() {
		if tmp != "" {
			_ = os.Remove(tmp)
		}
	}()
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := renameReplaceFn(tmp, dst); err != nil {
		return err
	}
	tmp = ""
	st.add(0)
	return nil
}

func copyRegularAtomic(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	tmpPath, err := reserveTempPath(parent, ".sonar-copy-*")
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := copyRegularFile(ctx, src, tmpPath, info, st, true); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := renameReplaceFn(tmpPath, dst); err != nil {
		// On platforms where replace rename fails because destination is
		// read-only/occupied, report the original error instead of leaving temp.
		return err
	}
	published = true
	return nil
}

func copyRegularFile(ctx context.Context, src, dst string, info os.FileInfo, st *copyState, syncData bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	handled, err := platformCopyFileToNew(ctx, src, dst, info, st, syncData)
	if err != nil {
		return err
	}
	if handled {
		if syncData {
			f, err := os.OpenFile(dst, os.O_RDWR, 0)
			if err != nil {
				return err
			}
			syncErr := f.Sync()
			closeErr := f.Close()
			if err := errors.Join(syncErr, closeErr); err != nil {
				return err
			}
		}
	} else {
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		copyErr := copyFileContent(ctx, src, out, info.Size(), st)
		var syncErr error
		if copyErr == nil && syncData {
			syncErr = out.Sync()
		}
		closeErr := out.Close()
		if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
			_ = os.Remove(dst)
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return applyEntryMetadata(src, dst, info)
}

func copyFileContent(ctx context.Context, src string, out *os.File, size int64, st *copyState) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	handled, copied, err := copyFileContentPlatform(ctx, in, out, size, st)
	if err != nil || handled {
		return err
	}
	return copyFileContentBuffered(ctx, in, out, size-copied, st)
}

func copyFileContentBuffered(ctx context.Context, in, out *os.File, size int64, st *copyState) error {
	if size <= 0 {
		size = 4 << 10
	}
	buf := st.acquireBuffer(size)
	defer st.releaseBuffer(buf)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		nr, er := in.Read(buf)
		if nr > 0 {
			nw, ew := out.Write(buf[:nr])
			if nw > 0 {
				st.add(int64(nw))
			}
			if ew != nil {
				return ew
			}
			if nr != nw {
				return io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				return nil
			}
			return er
		}
		if nr == 0 {
			return io.ErrNoProgress
		}
	}
}

func applyEntryMetadata(src, dst string, info os.FileInfo) error {
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if err := copyNativeMetadata(src, dst); err != nil {
		return err
	}
	if err := applyEntryMode(dst, info); err != nil {
		return err
	}
	if err := os.Chtimes(dst, info.ModTime(), info.ModTime()); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	if err := copyPlatformMetadata(src, dst, info); err != nil {
		return err
	}
	return nil
}

func reserveTempPath(dir, pattern string) (string, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if err := os.Remove(name); err != nil {
		return "", err
	}
	return name, nil
}

// removeAllWritable restores owner access to directories before removal so
// partially cloned or staged read-only trees can always be cleaned up.
func removeAllWritable(path string) error {
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		return os.RemoveAll(path)
	}
	_ = os.Chmod(path, 0o700)
	entries, err := os.ReadDir(path)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				_ = removeAllWritable(filepath.Join(path, entry.Name()))
			}
		}
	}
	return os.RemoveAll(path)
}

// mergeDir moves entries from staging into an existing destination directory,
// replacing same-named files and recursively merging same-named directories.
func mergeDir(staging, dst string) error {
	entries, err := os.ReadDir(staging)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(staging, entry.Name())
		to := filepath.Join(dst, entry.Name())
		fromInfo, err := os.Lstat(from)
		if err != nil {
			return err
		}
		toInfo, err := os.Lstat(to)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if err := os.Rename(from, to); err != nil {
					return err
				}
				continue
			}
			return err
		}
		if fromInfo.IsDir() && toInfo.IsDir() && fromInfo.Mode()&os.ModeSymlink == 0 && toInfo.Mode()&os.ModeSymlink == 0 {
			if err := mergeDir(from, to); err != nil {
				return err
			}
			_ = os.Remove(from)
			continue
		}
		if toInfo.IsDir() && toInfo.Mode()&os.ModeSymlink == 0 {
			if err := os.RemoveAll(to); err != nil {
				return err
			}
		} else if err := os.Remove(to); err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	return nil
}

// verifyCopiedTree checks that copyPath contains the same tree shape, symlink
// targets and file contents as originalPath.
func verifyCopiedTree(originalPath, copyPath string) error {
	var bufA, bufB []byte
	return verifyCopiedTreeRecursive(originalPath, copyPath, &bufA, &bufB)
}

func verifyCopiedTreeRecursive(originalPath, copyPath string, bufA, bufB *[]byte) error {
	a, err := os.Lstat(originalPath)
	if err != nil {
		return err
	}
	b, err := os.Lstat(copyPath)
	if err != nil {
		return err
	}
	if a.Mode()&os.ModeSymlink != 0 || b.Mode()&os.ModeSymlink != 0 {
		if a.Mode()&os.ModeSymlink == 0 || b.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("type mismatch at %s", originalPath)
		}
		ta, err := os.Readlink(originalPath)
		if err != nil {
			return err
		}
		tb, err := os.Readlink(copyPath)
		if err != nil {
			return err
		}
		if ta != tb {
			return fmt.Errorf("symlink target mismatch at %s", originalPath)
		}
		return nil
	}
	if a.IsDir() != b.IsDir() {
		return fmt.Errorf("type mismatch at %s", originalPath)
	}
	if a.IsDir() {
		ea, err := os.ReadDir(originalPath)
		if err != nil {
			return err
		}
		eb, err := os.ReadDir(copyPath)
		if err != nil {
			return err
		}
		if len(ea) != len(eb) {
			return fmt.Errorf("directory entry count mismatch at %s", originalPath)
		}
		for i := range ea {
			if ea[i].Name() != eb[i].Name() {
				return fmt.Errorf("directory entry mismatch at %s (%s vs %s)", originalPath, ea[i].Name(), eb[i].Name())
			}
			if err := verifyCopiedTreeRecursive(filepath.Join(originalPath, ea[i].Name()), filepath.Join(copyPath, eb[i].Name()), bufA, bufB); err != nil {
				return err
			}
		}
		return nil
	}
	if a.Size() != b.Size() {
		return fmt.Errorf("size mismatch at %s", originalPath)
	}
	if a.Size() == 0 {
		return nil
	}
	if *bufA == nil {
		*bufA = make([]byte, copyBufferSize)
		*bufB = make([]byte, copyBufferSize)
	}
	fa, err := os.Open(originalPath)
	if err != nil {
		return err
	}
	defer fa.Close()
	fb, err := os.Open(copyPath)
	if err != nil {
		return err
	}
	defer fb.Close()
	remaining := a.Size()
	for remaining > 0 {
		n := int64(len(*bufA))
		if remaining < n {
			n = remaining
		}
		na, ea := io.ReadFull(fa, (*bufA)[:n])
		nb, eb := io.ReadFull(fb, (*bufB)[:n])
		if na != int(n) || nb != int(n) || !bytes.Equal((*bufA)[:na], (*bufB)[:nb]) {
			return fmt.Errorf("content mismatch at %s", originalPath)
		}
		if ea != nil {
			return ea
		}
		if eb != nil {
			return eb
		}
		remaining -= n
	}
	return nil
}

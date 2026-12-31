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
)

// Seams for the platform copy fast paths. A fast path reports handled=false
// (and leaves no destination behind) so the caller can fall back to the
// portable read/write implementation.
var (
	cloneTreeFn        = cloneTree
	platformCopyFileFn = platformCopyFile
	// copyWorkerCountFn is a test seam to force or pin worker counts.
	copyWorkerCountFn = defaultCopyWorkerCount
)

const copyBufferSize = 256 * 1024

// copyMaxWorkers caps the worker pool used to copy regular files in parallel.
const copyMaxWorkers = 4

type copyState struct {
	ctx      context.Context
	progress provider.OperationProgress
	total    int64
	copied   int64
	// buf is reused across files copied sequentially by one goroutine. Each
	// parallel worker owns its own copyState so no synchronization is needed.
	buf []byte
	// shared coordinates progress between parallel workers. Standalone
	// copyState values used directly by tests leave it nil and operate on
	// copied/progress directly.
	shared *copyShared
}

type copyShared struct {
	progress   provider.OperationProgress
	total      int64
	copied     atomic.Int64
	progressMu sync.Mutex
}

func newCopyState(ctx context.Context, progress provider.OperationProgress, total int64) *copyState {
	return &copyState{
		ctx:      ctx,
		progress: progress,
		total:    total,
		shared:   &copyShared{progress: progress, total: total},
	}
}

// worker returns an independent copyState with its own reusable buffer but
// shared progress accounting. Callers construct worker states before starting
// goroutines.
func (s *copyState) worker(ctx context.Context) *copyState {
	shared := s.shared
	if shared == nil {
		shared = &copyShared{progress: s.progress, total: s.total}
		shared.copied.Store(s.copied)
		s.shared = shared
	}
	return &copyState{
		ctx:      ctx,
		progress: s.progress,
		total:    s.total,
		shared:   shared,
	}
}

// bufferFor returns a reusable copy buffer sized to min(size, 256 KiB).
func (s *copyState) bufferFor(size int64) []byte {
	need := int64(copyBufferSize)
	if size >= 0 && size < need {
		need = size
	}
	if need <= 0 {
		need = 1
	}
	if int64(cap(s.buf)) < need {
		s.buf = make([]byte, need)
	} else {
		s.buf = s.buf[:need]
	}
	return s.buf
}

func (s *copyState) current() int64 {
	if s.shared != nil {
		return s.shared.copied.Load()
	}
	return s.copied
}

func (s *copyState) reportCurrent() {
	if s.shared != nil {
		s.reportValue(s.shared.copied.Load())
		return
	}
	if s.progress != nil {
		s.progress(s.copied, s.total)
	}
}

func (s *copyState) reportValue(v int64) {
	if s.shared != nil {
		if s.shared.progress == nil {
			return
		}
		if s.shared.total > 0 && v > s.shared.total {
			v = s.shared.total
		}
		s.shared.progressMu.Lock()
		s.shared.progress(v, s.shared.total)
		s.shared.progressMu.Unlock()
		return
	}
	if s.progress != nil {
		s.progress(v, s.total)
	}
}

func (s *copyState) add(n int64) {
	if n <= 0 {
		return
	}
	if s.shared != nil {
		s.reportValue(s.shared.copied.Add(n))
		return
	}
	s.copied += n
	if s.copied > s.total && s.total > 0 {
		s.copied = s.total
	}
	s.reportValue(s.copied)
}

// rollback subtracts bytes previously added by a platform fast path that
// partially copied a file and then fell back to the portable implementation.
func (s *copyState) rollback(n int64) {
	if n <= 0 {
		return
	}
	if s.shared != nil {
		for {
			cur := s.shared.copied.Load()
			next := cur - n
			if next < 0 {
				next = 0
			}
			if s.shared.copied.CompareAndSwap(cur, next) {
				return
			}
		}
	}
	s.copied -= n
	if s.copied < 0 {
		s.copied = 0
	}
}

// complete reports the final total after a successful copy.
func (s *copyState) complete() {
	if s.shared != nil {
		s.shared.copied.Store(s.shared.total)
		s.copied = s.shared.total
		s.reportValue(s.shared.total)
		return
	}
	s.copied = s.total
	s.reportValue(s.total)
}

type copyPlanDir struct {
	rel  string
	info os.FileInfo
}

type copyPlanSymlink struct {
	rel string
}

type copyPlanFile struct {
	rel  string
	info os.FileInfo
}

// copyPlan records the directory tree beneath a source root during the size
// measurement walk so the copy phase does not need a second full-tree walk.
type copyPlan struct {
	dirs     []copyPlanDir
	symlinks []copyPlanSymlink
	files    []copyPlanFile
	total    int64
	err      error
}

// scanCopyPlan sums regular file sizes beneath path and collects the copy
// tasks without following symlinks.
func scanCopyPlan(path string, rootInfo os.FileInfo) *copyPlan {
	plan := &copyPlan{}
	if rootInfo == nil {
		info, err := os.Lstat(path)
		if err != nil {
			plan.err = err
			return plan
		}
		rootInfo = info
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 {
		return plan
	}
	if !rootInfo.IsDir() {
		if rootInfo.Mode().IsRegular() {
			plan.total = rootInfo.Size()
		}
		return plan
	}
	err := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if plan.err == nil {
				plan.err = err
			}
			return nil
		}
		if p == path {
			return nil
		}
		rel, rerr := filepath.Rel(path, p)
		if rerr != nil {
			if plan.err == nil {
				plan.err = rerr
			}
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			if plan.err == nil {
				plan.err = ierr
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			plan.symlinks = append(plan.symlinks, copyPlanSymlink{rel: rel})
		case info.IsDir():
			plan.dirs = append(plan.dirs, copyPlanDir{rel: rel, info: info})
		case info.Mode().IsRegular():
			plan.files = append(plan.files, copyPlanFile{rel: rel, info: info})
			plan.total += info.Size()
		default:
			// Let the copy phase report the unsupported type.
			plan.files = append(plan.files, copyPlanFile{rel: rel, info: info})
		}
		return nil
	})
	if err != nil && plan.err == nil {
		plan.err = err
	}
	return plan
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
	plan := scanCopyPlan(srcClean, info)
	st := newCopyState(ctx, progress, plan.total)
	st.reportCurrent()
	if info.IsDir() {
		if err := copyDirTop(ctx, srcClean, dstClean, info, plan, st); err != nil {
			return err
		}
	} else if info.Mode()&os.ModeSymlink != 0 {
		if err := copySymlinkAtomic(srcClean, dstClean, st); err != nil {
			return err
		}
	} else if info.Mode().IsRegular() {
		if err := copyRegularAtomic(ctx, srcClean, dstClean, info, st); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("unsupported file type: %s", srcClean)
	}
	st.complete()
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
	defer os.RemoveAll(container)
	inner := filepath.Join(container, "item")

	info, err := os.Lstat(oldPath)
	if err != nil {
		return err
	}
	plan := scanCopyPlan(oldPath, info)
	st := newCopyState(ctx, progress, plan.total)
	st.reportCurrent()
	if err := copyEntryToNew(ctx, oldPath, inner, info, plan, st); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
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
	st.complete()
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

func copyDirTop(ctx context.Context, src, dst string, rootInfo os.FileInfo, plan *copyPlan, st *copyState) error {
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if existing, err := os.Lstat(dst); err == nil {
		if existing.Mode()&os.ModeSymlink != 0 || !existing.IsDir() {
			return fmt.Errorf("cannot replace non-directory %q with directory", dst)
		}
	}
	var staging string
	cloned := false
	if fastPath, err := reserveTempPath(parent, ".sonar-copy-*"); err == nil {
		if cloneTreeFn(src, fastPath) {
			staging = fastPath
			cloned = true
		} else {
			_ = os.Remove(fastPath)
		}
	}
	if !cloned {
		var err error
		staging, err = os.MkdirTemp(parent, ".sonar-copy-*")
		if err != nil {
			return err
		}
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()
	if cloned {
		st.add(st.total - st.current())
		if err := ctx.Err(); err != nil {
			return err
		}
	} else if err := copyDirInto(ctx, src, staging, rootInfo, plan, st); err != nil {
		return err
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
	return applyEntryMetadata(src, dst, rootInfo)
}

// copyDirInto copies src's children into an existing directory dst and then
// applies source directory metadata to dst. dst is created by the caller.
// Directories are created parent-before-child, regular files are copied by a
// bounded worker pool, and directory metadata is applied child-before-parent
// after all files complete.
func copyDirInto(ctx context.Context, src, dst string, info os.FileInfo, plan *copyPlan, st *copyState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if plan == nil {
		plan = scanCopyPlan(src, info)
	}
	if plan.err != nil {
		return plan.err
	}
	for _, dir := range plan.dirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Mkdir(filepath.Join(dst, dir.rel), 0o700); err != nil {
			return err
		}
	}
	for _, link := range plan.symlinks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := copySymlink(filepath.Join(src, link.rel), filepath.Join(dst, link.rel)); err != nil {
			return err
		}
	}
	if err := copyPlanFiles(ctx, src, dst, plan.files, st); err != nil {
		return err
	}
	for i := len(plan.dirs) - 1; i >= 0; i-- {
		dir := plan.dirs[i]
		if err := applyEntryMetadata(filepath.Join(src, dir.rel), filepath.Join(dst, dir.rel), dir.info); err != nil {
			return err
		}
	}
	return applyEntryMetadata(src, dst, info)
}

func defaultCopyWorkerCount(tasks int) int {
	if tasks <= 1 {
		return 1
	}
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if workers > copyMaxWorkers {
		workers = copyMaxWorkers
	}
	if workers > tasks {
		workers = tasks
	}
	return workers
}

func copyPlanFiles(ctx context.Context, srcRoot, dstRoot string, tasks []copyPlanFile, st *copyState) error {
	if len(tasks) == 0 {
		return nil
	}
	if workers := copyWorkerCountFn(len(tasks)); workers > 1 {
		return copyPlanFilesParallel(ctx, srcRoot, dstRoot, tasks, st, workers)
	}
	for _, task := range tasks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := copyEntryToNew(ctx, filepath.Join(srcRoot, task.rel), filepath.Join(dstRoot, task.rel), task.info, nil, st); err != nil {
			return err
		}
	}
	return nil
}

func copyPlanFilesParallel(ctx context.Context, srcRoot, dstRoot string, tasks []copyPlanFile, st *copyState, workers int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if workers > len(tasks) {
		workers = len(tasks)
	}
	if workers <= 1 {
		for _, task := range tasks {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := copyEntryToNew(ctx, filepath.Join(srcRoot, task.rel), filepath.Join(dstRoot, task.rel), task.info, nil, st); err != nil {
				return err
			}
		}
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Build per-worker states before starting goroutines so they only read the
	// shared progress state concurrently.
	workerStates := make([]*copyState, workers)
	for i := range workerStates {
		workerStates[i] = st.worker(runCtx)
	}

	var next atomic.Int64
	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error
	runWorker := func(ws *copyState) {
		for {
			if runCtx.Err() != nil {
				return
			}
			i := int(next.Add(1)) - 1
			if i >= len(tasks) {
				return
			}
			task := tasks[i]
			err := copyEntryToNew(runCtx, filepath.Join(srcRoot, task.rel), filepath.Join(dstRoot, task.rel), task.info, nil, ws)
			if err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}
		}
	}
	wg.Add(workers - 1)
	for i := 0; i < workers-1; i++ {
		ws := workerStates[i]
		go func() {
			defer wg.Done()
			runWorker(ws)
		}()
	}
	runWorker(workerStates[workers-1])
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if err := runCtx.Err(); err != nil {
		return err
	}
	return nil
}

// copyEntryToNew copies one entry to a path that must not already exist.
func copyEntryToNew(ctx context.Context, src, dst string, info os.FileInfo, plan *copyPlan, st *copyState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return copySymlink(src, dst)
	case info.IsDir():
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		return copyDirInto(ctx, src, dst, info, plan, st)
	case info.Mode().IsRegular():
		handled, metadataPreserved, err := platformCopyFileFn(ctx, src, dst, info, st)
		if err != nil {
			return err
		}
		if handled {
			if metadataPreserved {
				return nil
			}
			if err := applyEntryMetadata(src, dst, info); err != nil {
				_ = os.Remove(dst)
				return err
			}
			return nil
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		copyErr := copyFileContent(ctx, src, out, st, info.Size())
		closeErr := out.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			_ = os.Remove(dst)
			return err
		}
		return applyEntryMetadata(src, dst, info)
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
	// Fast path: clone/CopyFileEx into a sibling temp path and publish
	// atomically. Any failure falls through to the portable implementation.
	if fastPath, err := reserveTempPath(parent, ".sonar-copy-*"); err == nil {
		handled, metadataPreserved, fastErr := platformCopyFileFn(ctx, src, fastPath, info, st)
		if fastErr != nil {
			_ = os.Remove(fastPath)
			return fastErr
		}
		if handled {
			if !metadataPreserved {
				if err := applyEntryMetadata(src, fastPath, info); err != nil {
					_ = os.Remove(fastPath)
					return err
				}
			}
			if err := renameReplaceFn(fastPath, dst); err != nil {
				_ = os.Remove(fastPath)
				return err
			}
			return nil
		}
		_ = os.Remove(fastPath)
	}
	out, err := os.CreateTemp(parent, ".sonar-copy-*")
	if err != nil {
		return err
	}
	tmpPath := out.Name()
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := out.Chmod(0o600); err != nil {
		_ = out.Close()
		return err
	}
	copyErr := copyFileContent(ctx, src, out, st, info.Size())
	syncErr := out.Sync()
	closeErr := out.Close()
	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return err
	}
	if err := applyEntryMetadata(src, tmpPath, info); err != nil {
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

func copyFileContent(ctx context.Context, src string, out *os.File, st *copyState, size int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	buf := st.bufferFor(size)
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
	}
}

func applyEntryMetadata(src, dst string, info os.FileInfo) error {
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if err := copyNativeMetadata(src, dst); err != nil {
		return err
	}
	perm := info.Mode().Perm()
	if info.Mode()&os.ModeSetuid != 0 {
		perm |= os.ModeSetuid
	}
	if info.Mode()&os.ModeSetgid != 0 {
		perm |= os.ModeSetgid
	}
	if info.Mode()&os.ModeSticky != 0 {
		perm |= os.ModeSticky
	}
	// Avoid chmod/chtimes when the destination already has the target values
	// (for example after a platform copy that preserves metadata, or when
	// merging into an existing directory).
	var cur os.FileInfo
	if fi, err := os.Lstat(dst); err == nil {
		cur = fi
	}
	needChmod := true
	needChtimes := true
	if cur != nil {
		curPerm := cur.Mode().Perm()
		if cur.Mode()&os.ModeSetuid != 0 {
			curPerm |= os.ModeSetuid
		}
		if cur.Mode()&os.ModeSetgid != 0 {
			curPerm |= os.ModeSetgid
		}
		if cur.Mode()&os.ModeSticky != 0 {
			curPerm |= os.ModeSticky
		}
		needChmod = curPerm != perm
		needChtimes = !cur.ModTime().Equal(info.ModTime())
	}
	if needChmod {
		if err := os.Chmod(dst, perm); err != nil && !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
	}
	if needChtimes {
		if err := os.Chtimes(dst, info.ModTime(), info.ModTime()); err != nil && !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
	}
	if err := copyPlatformMetadata(src, dst); err != nil {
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
		fromInfo, err := entry.Info()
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
			if err := verifyCopiedTree(filepath.Join(originalPath, ea[i].Name()), filepath.Join(copyPath, eb[i].Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if a.Size() != b.Size() {
		return fmt.Errorf("size mismatch at %s", originalPath)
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
	bufA := make([]byte, 256*1024)
	bufB := make([]byte, 256*1024)
	for {
		na, ea := io.ReadFull(fa, bufA)
		nb, eb := io.ReadFull(fb, bufB)
		if na != nb || !bytes.Equal(bufA[:na], bufB[:nb]) {
			return fmt.Errorf("content mismatch at %s", originalPath)
		}
		aDone := errors.Is(ea, io.EOF) || errors.Is(ea, io.ErrUnexpectedEOF)
		bDone := errors.Is(eb, io.EOF) || errors.Is(eb, io.ErrUnexpectedEOF)
		if aDone && bDone {
			return nil
		}
		if ea != nil && !aDone {
			return ea
		}
		if eb != nil && !bDone {
			return eb
		}
	}
}

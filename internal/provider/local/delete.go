package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

const (
	minDeleteWorkers         = 4
	maxDeleteWorkers         = 12
	defaultDeleteRetryBudget = 250 * time.Millisecond
	deleteChunkSize          = 32
)

var deleteRetryDelays = []time.Duration{
	5 * time.Millisecond,
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
}

type deleteItemKind uint8

const (
	deleteItemFile deleteItemKind = iota
	deleteItemDir
	deleteItemLink
)

type deleteItemMeta struct {
	kind     deleteItemKind
	readOnly bool
}

type deleteTask struct {
	path string
	meta deleteItemMeta
}

type deleteConfig struct {
	workers       int
	retryBudget   time.Duration
	retryDelays   []time.Duration
	remove        func(string) error
	lstat         func(string) (os.FileInfo, error)
	openDir       func(string) (*os.File, error)
	clearReadOnly func(string) error
}

func defaultDeleteConfig() deleteConfig {
	return deleteConfig{
		workers:       defaultDeleteWorkerLimit(),
		retryBudget:   defaultDeleteRetryBudget,
		retryDelays:   deleteRetryDelays,
		remove:        os.Remove,
		lstat:         os.Lstat,
		openDir:       os.Open,
		clearReadOnly: clearDeleteReadOnly,
	}
}

func defaultDeleteWorkerLimit() int {
	n := runtime.GOMAXPROCS(0)
	if n < minDeleteWorkers {
		n = minDeleteWorkers
	}
	if n > maxDeleteWorkers {
		n = maxDeleteWorkers
	}
	return n
}

func parallelPermanentDeleteSupported() bool {
	switch runtime.GOOS {
	case "windows", "darwin", "linux":
		return true
	default:
		return false
	}
}

func deletePermanent(ctx context.Context, clean string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !parallelPermanentDeleteSupported() || clean == "." {
		return os.RemoveAll(clean)
	}
	return deletePermanentParallel(ctx, clean, defaultDeleteConfig())
}

func deletePermanentParallel(ctx context.Context, root string, cfg deleteConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root = filepath.Clean(root)
	if root == "." {
		return os.RemoveAll(root)
	}
	if cfg.workers <= 0 {
		cfg.workers = defaultDeleteWorkerLimit()
	}
	if cfg.retryBudget < 0 {
		cfg.retryBudget = 0
	}
	if cfg.remove == nil {
		cfg.remove = os.Remove
	}
	if cfg.lstat == nil {
		cfg.lstat = os.Lstat
	}
	if cfg.openDir == nil {
		cfg.openDir = os.Open
	}
	if cfg.clearReadOnly == nil {
		cfg.clearReadOnly = clearDeleteReadOnly
	}

	info, err := cfg.lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return os.RemoveAll(root)
	}
	meta := classifyDeleteFileInfo(info)
	if meta.kind != deleteItemDir {
		runner := newDeleteRunner(ctx, root, cfg)
		if err := runner.deleteTask(deleteTask{path: root, meta: meta}); err != nil {
			if ctx.Err() == nil || !isDeleteContextError(err) {
				runner.recordFailure(root, err)
			}
		}
		if err := ctx.Err(); err != nil {
			runner.recordError(err)
		}
		return joinDeleteErrors(runner.snapshotErrors())
	}

	levels, err := scanDeleteTree(ctx, root, meta, cfg)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return os.RemoveAll(root)
	}

	runner := newDeleteRunner(ctx, root, cfg)
	runDeleteLevels(ctx, levels, cfg.workers, runner)
	if err := ctx.Err(); err != nil {
		runner.recordError(err)
	}
	return joinDeleteErrors(runner.snapshotErrors())
}

type deleteDirScan struct {
	path  string
	depth int
}

func scanDeleteTree(ctx context.Context, root string, rootMeta deleteItemMeta, cfg deleteConfig) ([][]deleteTask, error) {
	levels := [][]deleteTask{{{path: root, meta: rootMeta}}}
	stack := []deleteDirScan{{path: root}}
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		dir, err := cfg.openDir(current.path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		entries, readErr := dir.ReadDir(-1)
		closeErr := dir.Close()
		if readErr == nil {
			readErr = closeErr
		}
		if readErr != nil {
			if errors.Is(readErr, os.ErrNotExist) {
				continue
			}
			return nil, readErr
		}

		depth := current.depth + 1
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			meta, err := classifyDeleteDirEntry(entry)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return nil, err
			}
			for len(levels) <= depth {
				levels = append(levels, nil)
			}
			childPath := joinDeletePath(current.path, entry.Name())
			levels[depth] = append(levels[depth], deleteTask{path: childPath, meta: meta})
			if meta.kind == deleteItemDir {
				stack = append(stack, deleteDirScan{path: childPath, depth: depth})
			}
		}
	}
	return levels, nil
}

type deleteRunner struct {
	ctx         context.Context
	root        string
	cfg         deleteConfig
	retryBudget *deleteRetryBudget
	mu          sync.Mutex
	errs        []error
	blocked     map[string]struct{}
}

func newDeleteRunner(ctx context.Context, root string, cfg deleteConfig) *deleteRunner {
	return &deleteRunner{
		ctx:         ctx,
		root:        root,
		cfg:         cfg,
		retryBudget: newDeleteRetryBudget(cfg.retryBudget),
		blocked:     make(map[string]struct{}),
	}
}

func (r *deleteRunner) deleteTask(task deleteTask) error {
	if task.meta.kind == deleteItemDir && r.isBlocked(task.path) {
		return nil
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if task.meta.readOnly {
		if err := r.cfg.clearReadOnly(task.path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
		}
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	err := r.cfg.remove(task.path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return r.retry(task, err)
}

func (r *deleteRunner) retry(task deleteTask, err error) error {
	for _, delay := range r.cfg.retryDelays {
		if ctxErr := r.ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if !isRetryableDeleteError(err) {
			break
		}
		if !r.retryBudget.reserve(delay) {
			break
		}
		if err := sleepDeleteRetry(r.ctx, delay); err != nil {
			return err
		}
		if task.meta.kind != deleteItemLink {
			if clearErr := r.cfg.clearReadOnly(task.path); clearErr == nil {
			} else if errors.Is(clearErr, os.ErrNotExist) {
				return nil
			}
		}
		if err := r.ctx.Err(); err != nil {
			return err
		}
		err = r.cfg.remove(task.path)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	return withDeletePath(task.path, err)
}

func (r *deleteRunner) recordFailure(path string, err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	r.errs = append(r.errs, err)
	for current := path; current != r.root; {
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		r.blocked[parent] = struct{}{}
		current = parent
	}
	r.mu.Unlock()
}

func (r *deleteRunner) recordError(err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	r.errs = append(r.errs, err)
	r.mu.Unlock()
}

func (r *deleteRunner) isBlocked(path string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.blocked[path]
	return ok
}

func (r *deleteRunner) snapshotErrors() []error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]error(nil), r.errs...)
}

type deleteRetryBudget struct {
	remaining atomic.Int64
}

func newDeleteRetryBudget(total time.Duration) *deleteRetryBudget {
	b := &deleteRetryBudget{}
	if total > 0 {
		b.remaining.Store(int64(total))
	}
	return b
}

func (b *deleteRetryBudget) reserve(delay time.Duration) bool {
	if delay <= 0 {
		return b.remaining.Load() > 0
	}
	for {
		remaining := b.remaining.Load()
		if remaining < int64(delay) {
			return false
		}
		if b.remaining.CompareAndSwap(remaining, remaining-int64(delay)) {
			return true
		}
	}
}

func sleepDeleteRetry(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func runDeleteLevels(ctx context.Context, levels [][]deleteTask, workers int, runner *deleteRunner) {
	if workers < 1 {
		workers = 1
	}
	for depth := len(levels) - 1; depth >= 0; depth-- {
		if !runDeleteLevel(ctx, levels[depth], workers, runner) {
			return
		}
	}
}

func runDeleteLevel(ctx context.Context, tasks []deleteTask, workers int, runner *deleteRunner) bool {
	if len(tasks) == 0 {
		return ctx.Err() == nil
	}
	if workers > len(tasks) {
		workers = len(tasks)
	}
	if workers <= 1 {
		for _, task := range tasks {
			if !runDeleteTask(ctx, runner, task) {
				return false
			}
		}
		return true
	}

	chunkSize := len(tasks) / (workers * 4)
	if chunkSize < 1 {
		chunkSize = 1
	}
	if chunkSize > deleteChunkSize {
		chunkSize = deleteChunkSize
	}

	var next atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				start := int(next.Add(int64(chunkSize)) - int64(chunkSize))
				if start >= len(tasks) {
					return
				}
				end := start + chunkSize
				if end > len(tasks) {
					end = len(tasks)
				}
				for _, task := range tasks[start:end] {
					if !runDeleteTask(ctx, runner, task) {
						return
					}
				}
			}
		}()
	}
	wg.Wait()
	return ctx.Err() == nil
}

func runDeleteTask(ctx context.Context, runner *deleteRunner, task deleteTask) bool {
	if ctx.Err() != nil {
		return false
	}
	if err := runner.deleteTask(task); err != nil {
		if ctx.Err() == nil || !isDeleteContextError(err) {
			runner.recordFailure(task.path, err)
		}
	}
	return ctx.Err() == nil
}

func joinDeletePath(parent, name string) string {
	if len(parent) > 0 && parent[len(parent)-1] == os.PathSeparator {
		return parent + name
	}
	return parent + string(os.PathSeparator) + name
}

func withDeletePath(path string, err error) error {
	if err == nil {
		return nil
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return err
	}
	return &os.PathError{Op: "remove", Path: path, Err: err}
}

func isDeleteContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func joinDeleteErrors(errs []error) error {
	switch len(errs) {
	case 0:
		return nil
	case 1:
		return errs[0]
	default:
		return errors.Join(errs...)
	}
}

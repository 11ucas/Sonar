package local

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

const (
	// deleteMaxWorkers bounds the parallelism of permanent deletes.
	deleteMaxWorkers = 4
	// deleteParallelThreshold skips goroutine setup for small trees.
	deleteParallelThreshold = 32
	// deleteMaxRetries bounds transient OS delete retries (Windows sharing
	// violations); the total extra wait stays under 100ms per entry.
	deleteMaxRetries = 3
	deleteRetryDelay = 15 * time.Millisecond
)

type deleteItem struct {
	path string
	// mode is only populated for directories and links where permission
	// handling matters; regular files skip the extra stat for speed.
	mode os.FileMode
	link bool
}

// deleteTreeParallel removes root without following symlinks. It collects the
// directory tree first, removes files with a bounded worker pool, then removes
// directories bottom-up. Small trees and single files stay on a serial fast
// path. os.RemoveAll remains the fallback for unexpected structural errors.
func deleteTreeParallel(ctx context.Context, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fallbackRemoveAll(root, err)
	}
	// Single file, symlink or reparse point: delete the link itself, never
	// its target.
	if info.Mode()&os.ModeSymlink != 0 {
		return deleteEntry(ctx, deleteItem{path: root, link: true})
	}
	if !info.IsDir() {
		return deleteEntry(ctx, deleteItem{path: root, mode: info.Mode()})
	}

	var files []deleteItem
	var dirs []deleteItem
	if err := collectDeleteTree(ctx, root, info.Mode(), &files, &dirs); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return fallbackRemoveAll(root, err)
	}

	if err := deleteFiles(ctx, files); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if fallbackErr := os.RemoveAll(root); fallbackErr != nil {
			return errors.Join(err, fallbackErr)
		}
		return nil
	}

	// dirs is pre-order; reverse gives children before parents.
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := deleteEntry(ctx, dirs[i]); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if fallbackErr := os.RemoveAll(root); fallbackErr != nil {
				return errors.Join(err, fallbackErr)
			}
			return nil
		}
	}
	return nil
}

func fallbackRemoveAll(root string, cause error) error {
	if err := os.RemoveAll(root); err != nil {
		return errors.Join(cause, err)
	}
	return nil
}

func collectDeleteTree(ctx context.Context, dir string, mode os.FileMode, files, dirs *[]deleteItem) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Clear read-only directory bits up front so children can be unlinked.
	// chmod never applies to symlinks (handled by the caller).
	if mode.Perm()&0o200 == 0 {
		if err := os.Chmod(dir, mode.Perm()|0o700); err == nil {
			mode |= 0o700
		}
	}
	*dirs = append(*dirs, deleteItem{path: dir, mode: mode})

	f, err := os.Open(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	entries, readErr := f.ReadDir(-1)
	closeErr := f.Close()
	if readErr != nil {
		if errors.Is(readErr, fs.ErrNotExist) {
			return nil
		}
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := filepath.Join(dir, entry.Name())
		typ := entry.Type()
		if typ&os.ModeSymlink != 0 {
			*files = append(*files, deleteItem{path: p, link: true})
			continue
		}
		if entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				// Replaced by a link between ReadDir and Info.
				*files = append(*files, deleteItem{path: p, link: true})
				continue
			}
			if err := collectDeleteTree(ctx, p, info.Mode(), files, dirs); err != nil {
				return err
			}
			continue
		}
		*files = append(*files, deleteItem{path: p})
	}
	return nil
}

func deleteFiles(ctx context.Context, files []deleteItem) error {
	if len(files) == 0 {
		return nil
	}
	workers := min(deleteMaxWorkers, runtime.NumCPU())
	if workers < 1 {
		workers = 1
	}
	if workers == 1 || len(files) < deleteParallelThreshold {
		var errs []error
		for _, item := range files {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			if err := deleteEntry(ctx, item); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}

	ch := make(chan deleteItem)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range ch {
				if ctx.Err() != nil {
					continue // drain so the producer never blocks
				}
				if err := deleteEntry(ctx, item); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}
		}()
	}
sendLoop:
	for _, item := range files {
		select {
		case <-ctx.Done():
			break sendLoop
		case ch <- item:
		}
	}
	close(ch)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func deleteEntry(ctx context.Context, item deleteItem) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Clear read-only bits before deleting where possible (notably Windows).
	if !item.link && item.mode != 0 && item.mode.Perm()&0o200 == 0 {
		_ = os.Chmod(item.path, item.mode.Perm()|0o600)
	}
	err := os.Remove(item.path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	// Retry once after clearing read-only bits if we did not know the mode,
	// or in case the entry became read-only after collection.
	if !item.link {
		perm := item.mode.Perm() | 0o600
		if item.mode == 0 {
			perm = 0o666
		}
		_ = os.Chmod(item.path, perm)
		if err2 := os.Remove(item.path); err2 == nil || errors.Is(err2, fs.ErrNotExist) {
			return nil
		} else {
			err = err2
		}
	}

	// Bounded retries for transient OS errors (Windows sharing violations).
	for attempt := 1; attempt <= deleteMaxRetries && isRetryableDeleteError(err); attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(deleteRetryDelay):
		}
		if err2 := os.Remove(item.path); err2 == nil || errors.Is(err2, fs.ErrNotExist) {
			return nil
		} else {
			err = err2
		}
	}
	return err
}

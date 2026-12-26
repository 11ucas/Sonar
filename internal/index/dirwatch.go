//go:build !darwin

package index

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// DirWatcher watches a small set of active UI directories (at any depth, even outside $HOME)
// and triggers a debounced callback whenever files are created, modified, renamed, or deleted.
type DirWatcher struct {
	watcher  *fsnotify.Watcher
	onChange func(dirs []string)

	mu      sync.Mutex
	watched map[string]bool
	closed  bool
	doneCh  chan struct{}
}

func NewDirWatcher(onChange func(dirs []string)) (*DirWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	dw := &DirWatcher{
		watcher:  w,
		onChange: onChange,
		watched:  make(map[string]bool),
		doneCh:   make(chan struct{}),
	}
	go dw.loop()
	return dw, nil
}

// SetDirs updates the exact set of local directories being actively watched.
func (dw *DirWatcher) SetDirs(dirs ...string) {
	if dw == nil {
		return
	}
	want := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		want[filepath.Clean(d)] = true
	}

	dw.mu.Lock()
	defer dw.mu.Unlock()
	if dw.closed {
		return
	}
	for old := range dw.watched {
		if !want[old] {
			_ = dw.watcher.Remove(old)
			delete(dw.watched, old)
		}
	}
	for next := range want {
		if !dw.watched[next] {
			if err := dw.watcher.Add(next); err == nil {
				dw.watched[next] = true
			}
		}
	}
}

func (dw *DirWatcher) Close() error {
	if dw == nil {
		return nil
	}
	dw.mu.Lock()
	if dw.closed {
		dw.mu.Unlock()
		return nil
	}
	dw.closed = true
	dw.mu.Unlock()

	err := dw.watcher.Close()
	<-dw.doneCh
	return err
}

func (dw *DirWatcher) loop() {
	defer close(dw.doneCh)
	dirty := make(map[string]bool)
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case ev, ok := <-dw.watcher.Events:
			if !ok {
				return
			}
			if ev.Op&(fsnotify.Create|fsnotify.Remove|fsnotify.Rename|fsnotify.Write) != 0 {
				dirty[filepath.Clean(filepath.Dir(ev.Name))] = true
			}
		case _, ok := <-dw.watcher.Errors:
			if !ok {
				return
			}
		case <-ticker.C:
			if len(dirty) == 0 {
				continue
			}
			changed := make([]string, 0, len(dirty))
			for d := range dirty {
				changed = append(changed, d)
				delete(dirty, d)
			}
			if dw.onChange != nil {
				dw.onChange(changed)
			}
		}
	}
}

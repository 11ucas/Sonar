package sonarsync

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const syncWatcherMaxDirs = 4096

type configWatcher struct {
	ctx       context.Context
	cancel    context.CancelFunc
	w         *fsnotify.Watcher
	cfg       Config
	debounce  time.Duration
	triggerCh chan<- trigger
	done      chan struct{}
	watched   map[string]bool
	maxDirs   int
}

func startConfigWatcher(parent context.Context, cfg Config, debounce time.Duration, ch chan<- trigger) *configWatcher {
	if parent == nil || parent.Err() != nil {
		return nil
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	cw := &configWatcher{
		ctx: ctx, cancel: cancel, w: w, cfg: cfg, debounce: debounce,
		triggerCh: ch, done: make(chan struct{}), watched: map[string]bool{}, maxDirs: syncWatcherMaxDirs,
	}
	if err := cw.addTree(filepath.Clean(cfg.SourcePath), true); err != nil {
		_ = w.Close()
		cancel()
		close(cw.done)
		return nil
	}
	go cw.loop()
	return cw
}

func (cw *configWatcher) exited() bool {
	if cw == nil {
		return true
	}
	select {
	case <-cw.done:
		return true
	default:
		return false
	}
}

func (cw *configWatcher) send(t trigger) {
	select {
	case <-cw.ctx.Done():
		return
	case cw.triggerCh <- t:
	default:
		select {
		case cw.triggerCh <- trigger{full: true}:
		default:
		}
	}
}

func (cw *configWatcher) addTree(start string, initial bool) error {
	start = filepath.Clean(start)
	root := filepath.Clean(cw.cfg.SourcePath)
	added := 0
	failedAll := true
	err := filepath.WalkDir(start, func(p string, d fs.DirEntry, walkErr error) error {
		if cw.ctx.Err() != nil {
			return cw.ctx.Err()
		}
		if walkErr != nil {
			if p == start {
				return walkErr
			}
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return filepath.SkipDir
		}
		if p != start || start != root {
			if p != root {
				relOS, relErr := filepath.Rel(root, p)
				if relErr == nil && relOS != "." && !strings.HasPrefix(relOS, "..") {
					if cw.cfg.IgnoredDir(filepath.ToSlash(relOS), d.Name()) {
						return filepath.SkipDir
					}
				}
			}
		}
		clean := filepath.Clean(p)
		if cw.watched[clean] {
			failedAll = false
			return nil
		}
		if len(cw.watched) >= cw.maxDirs {
			return filepath.SkipDir
		}
		if err := cw.w.Add(clean); err != nil {
			if clean == start {
				return err
			}
			return nil
		}
		cw.watched[clean] = true
		added++
		failedAll = false
		return nil
	})
	if err != nil {
		if initial && added == 0 && failedAll {
			return err
		}
		return nil
	}
	return nil
}

func (cw *configWatcher) loop() {
	defer close(cw.done)
	defer cw.cancel()
	defer cw.w.Close()

	pending := map[string]struct{}{}
	var timer *time.Timer
	var timerC <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerC = nil
		}
	}
	flush := func() {
		if len(pending) == 0 {
			return
		}
		paths := make(map[string]struct{}, len(pending))
		for p := range pending {
			paths[p] = struct{}{}
		}
		pending = map[string]struct{}{}
		stopTimer()
		cw.send(trigger{paths: paths})
	}
	queue := func(p string) {
		p = filepath.Clean(p)
		if _, dup := pending[p]; dup {
			return
		}
		pending[p] = struct{}{}
		if len(pending) > 512 {
			// Too many individual changes: collapse into a full reconciliation.
			pending = map[string]struct{}{}
			stopTimer()
			cw.send(trigger{full: true})
			return
		}
		if timer == nil {
			timer = time.NewTimer(cw.debounce)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(cw.debounce)
		}
		timerC = timer.C
	}

	for {
		select {
		case <-cw.ctx.Done():
			stopTimer()
			return
		case <-timerC:
			flush()
		case ev, ok := <-cw.w.Events:
			if !ok {
				stopTimer()
				return
			}
			if ev.Op&fsnotify.Chmod != 0 && ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			if ev.Name == "" {
				continue
			}
			if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			if filepath.Clean(ev.Name) == filepath.Clean(cw.cfg.SourcePath) && ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
				// The watched source root disappeared; let the runner mark the config
				// unavailable and exit so recovery creates a fresh watcher.
				cw.send(trigger{full: true})
				stopTimer()
				return
			}
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Lstat(ev.Name); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
					_ = cw.addTree(ev.Name, false)
				}
			}
			queue(ev.Name)
		case _, ok := <-cw.w.Errors:
			if !ok {
				stopTimer()
				return
			}
			cw.send(trigger{full: true})
		}
	}
}

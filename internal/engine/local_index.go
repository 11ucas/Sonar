package engine

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
)

// LocalIndexOptions configures the lightweight path-only fallback index used
// on platforms without an OS system search backend (such as Linux desktops
// and headless Linux/NAS daemons).
type LocalIndexOptions struct {
	// InitialDelay defers the initial disk walk so GUI startup stays fast.
	InitialDelay time.Duration
	// RescanInterval optionally runs periodic incremental diff scans (e.g., on
	// headless daemons where deep directory trees can exceed fsnotify limits).
	RescanInterval time.Duration
	// Roots optionally overrides IndexRoots for both indexing and search scope.
	Roots []string
	// Force starts the path-only index even when SearchIndexMode is off.
	Force bool
}

// LocalSearchIndexSupported reports whether this host lacks an OS-native
// search backend (Spotlight / Windows Search) and therefore uses the
// lightweight path-only fallback index.
func (e *Engine) LocalSearchIndexSupported() bool {
	if e == nil || e.Search == nil {
		return false
	}
	return !e.Search.HasNativeSystemSearch()
}

// StartLocalSearchIndex activates the lightweight path-only fallback index on
// hosts without OS system search (Linux desktop and Linux/NAS daemons). It
// never runs heavy content extraction (FTS5) and returns false when native OS
// search is available or indexing is disabled.
func (e *Engine) StartLocalSearchIndex(opts LocalIndexOptions) bool {
	if e == nil || e.Search == nil || e.Indexer == nil {
		return false
	}
	if len(opts.Roots) > 0 {
		cleaned := make([]string, 0, len(opts.Roots))
		for _, r := range opts.Roots {
			if r = strings.TrimSpace(r); r != "" {
				cleaned = append(cleaned, filepath.Clean(r))
			}
		}
		if len(cleaned) > 0 {
			e.Indexer.SetRoots(cleaned)
			e.Search.SetSearchRoots(cleaned)
		}
	}
	if e.Search.HasNativeSystemSearch() {
		return false
	}
	if !opts.Force && e.Config != nil && config.NormalizeSearchIndexMode(e.Config.SearchIndexMode) == config.SearchIndexOff {
		e.stopLocalSearchIndex()
		return false
	}

	e.stopLocalSearchIndex()
	e.Search.SetPathIndexEnabled(true)

	ctx, cancel := context.WithCancel(context.Background())
	e.localIndexMu.Lock()
	e.localIndexCancel = cancel
	e.localIndexMu.Unlock()

	go e.runLocalSearchIndexWorker(ctx, opts)
	return true
}

func (e *Engine) runLocalSearchIndexWorker(ctx context.Context, opts LocalIndexOptions) {
	// Immediately warm the in-memory matcher from any persisted SQLite path rows
	// so Quick Jump and daemon federated search work before the background diff scan finishes.
	_ = e.Search.Reload(ctx)

	if opts.InitialDelay > 0 {
		timer := time.NewTimer(opts.InitialDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}

	scanOnce := func() {
		if ctx.Err() != nil {
			return
		}
		e.Indexer.ScanAll(ctx)
		if ctx.Err() != nil {
			return
		}
		e.Search.SetPathIndexTruncated(e.Indexer.Status().Truncated)
		_ = e.Search.Reload(ctx)
	}

	scanOnce()
	if ctx.Err() != nil {
		return
	}

	if !e.disableWatcher {
		go e.Indexer.Watch(ctx)
	}

	if opts.RescanInterval <= 0 {
		return
	}
	ticker := time.NewTicker(opts.RescanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			scanOnce()
		}
	}
}

// StopLocalSearchIndex stops the background path-only index worker and disables
// path-only fallback queries.
func (e *Engine) StopLocalSearchIndex() {
	e.stopLocalSearchIndex()
}

func (e *Engine) stopLocalSearchIndex() {
	if e == nil {
		return
	}
	e.localIndexMu.Lock()
	cancel := e.localIndexCancel
	e.localIndexCancel = nil
	e.localIndexMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if e.Search != nil {
		e.Search.SetPathIndexEnabled(false)
	}
}

// SetLocalSearchIndexEnabled updates SearchIndexMode and immediately starts or
// stops the lightweight path-only index worker on platforms without OS search.
func (e *Engine) SetLocalSearchIndexEnabled(enabled bool) {
	if e == nil {
		return
	}
	if e.Config != nil {
		if enabled {
			e.Config.SearchIndexMode = config.SearchIndexAuto
		} else {
			e.Config.SearchIndexMode = config.SearchIndexOff
		}
	}
	if !enabled {
		e.stopLocalSearchIndex()
		return
	}
	e.StartLocalSearchIndex(LocalIndexOptions{})
}

// EnableCachedLocalSearchIndex loads persisted path records from SQLite for
// short-lived CLI commands (such as `sonar search`) on hosts without OS search.
func (e *Engine) EnableCachedLocalSearchIndex(ctx context.Context) bool {
	if e == nil || e.Search == nil || e.Store == nil {
		return false
	}
	if e.Search.HasNativeSystemSearch() {
		return false
	}
	if e.Config != nil && config.NormalizeSearchIndexMode(e.Config.SearchIndexMode) == config.SearchIndexOff {
		return false
	}
	if e.Store.TotalFiles(ctx, string(provider.LocalHostID)) == 0 {
		return false
	}
	if err := e.Search.Reload(ctx); err != nil {
		return false
	}
	e.Search.SetPathIndexEnabled(true)
	return true
}

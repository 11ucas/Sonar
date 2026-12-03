package engine

import (
	"context"
	"os"
	"path/filepath"
	"sync"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
)

// Engine is the unified Sonar core used by both the desktop UI and the future headless daemon.
type Engine struct {
	Config   *config.Config
	Store    *store.Store
	Registry *provider.Registry
	Indexer  *index.Indexer
	Search   *search.Engine
	FileOps  *fileops.Manager
	Preview  *preview.Manager
	AI       *ai.Service

	mu          sync.RWMutex
	onIndexSync func()
	cancel      context.CancelFunc
}

type Options struct {
	DBPath         string
	UserPluginsDir string
	TrashFn        local.TrashFunc
	DisableWatcher bool
}

func New(cfg *config.Config, opts Options) (*Engine, error) {
	if cfg == nil {
		cfg = config.Default()
	}
	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = config.DBPath()
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(opts.TrashFn))

	searchEng := search.New(st)
	fops := fileops.New(reg)

	pluginsDir := opts.UserPluginsDir
	if pluginsDir == "" {
		pluginsDir = config.PluginsDir()
	}
	prevMgr, err := preview.NewManager(reg, pluginsDir, cfg.CLIAdapters, cfg.Theme)
	if err != nil {
		st.Close()
		return nil, err
	}

	e := &Engine{
		Config:   cfg,
		Store:    st,
		Registry: reg,
		Search:   searchEng,
		FileOps:  fops,
		Preview:  prevMgr,
	}

	notifySync := func() {
		_ = e.Search.Reload(context.Background())
		e.mu.RLock()
		cb := e.onIndexSync
		e.mu.RUnlock()
		if cb != nil {
			cb()
		}
	}

	e.AI = ai.NewService(st, cfg.AI, notifySync)
	e.Indexer = index.New(st, cfg.IndexRoots, cfg.IgnoreNames, notifySync)

	// Preload any existing SQLite index immediately for instant startup search.
	_ = e.Search.Reload(context.Background())

	if !opts.DisableWatcher {
		ctx, cancel := context.WithCancel(context.Background())
		e.cancel = cancel
		go func() {
			e.Indexer.ScanAll(ctx)
			// Kick off incremental content extraction after baseline scan finishes.
			if cfg.AI.Enabled && len(cfg.AI.ContentRoots) > 0 {
				go e.AI.ScanContentAndEnqueue(ctx, cfg.AI.ContentRoots)
			}
			e.Indexer.Run(ctx)
		}()
		go e.AI.Run(ctx)
	}

	return e, nil
}

func (e *Engine) SetOnIndexSync(fn func()) {
	e.mu.Lock()
	e.onIndexSync = fn
	e.mu.Unlock()
}

func (e *Engine) Close() error {
	if e.cancel != nil {
		e.cancel()
	}
	if e.Preview != nil {
		_ = e.Preview.Close()
	}
	if e.Store != nil {
		return e.Store.Close()
	}
	return nil
}

// DefaultStartDir returns the best initial directory (cwd if non-root, otherwise $HOME).
func DefaultStartDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Clean(home)
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "/"
}

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/provider/remote"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/updater"
)

// Engine is the unified Sonar core used by the desktop UI, headless daemon, and Android client.
type Engine struct {
	Config   *config.Config
	Identity *daemon.Identity
	Store    *store.Store
	Registry *provider.Registry
	Indexer  *index.Indexer
	Search   *search.Engine
	FileOps  *fileops.Manager
	Preview  *preview.Manager
	AI       *ai.Service
	Updater  *updater.Manager

	mu               sync.RWMutex
	onIndexSync      func()
	onTiming         func(stage string, dur time.Duration)
	nextListenerID   uint64
	indexSyncHooks   map[uint64]func()
	indexStatusHooks map[uint64]func()
	hostChangeHooks  map[uint64]func(HostChange)
	sessionS3Creds   map[string]s3prov.Credentials
	cancel           context.CancelFunc
	indexMu          sync.Mutex
	indexStarted     bool
	identityDir      string

	connectMu               sync.Mutex
	connectHost             *connectivity.Host
	connectStartErr         string
	connectHooks            map[uint64]func(connectivity.HostStatus)
	reloadFavoritesFromDisk bool
}

type Options struct {
	DBPath         string
	IdentityDir    string
	UserPluginsDir string
	TrashFn        local.TrashFunc
	DisableWatcher bool
	DeferIndexing  bool
	DisableConnect bool
	OnTiming       func(stage string, dur time.Duration)
}

func New(cfg *config.Config, opts Options) (*Engine, error) {
	if cfg == nil {
		cfg = config.Default()
	}
	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = config.DBPath()
	}
	recordTiming := func(stage string, start time.Time) {
		if opts.OnTiming != nil {
			opts.OnTiming(stage, time.Since(start))
		}
	}

	tStore := time.Now()
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	recordTiming("store.Open", tStore)

	idDir := opts.IdentityDir
	if idDir == "" {
		idDir = filepath.Join(config.ConfigDir(), "identity")
	}
	tID := time.Now()
	id, err := daemon.LoadOrCreateIdentity(idDir)
	if err != nil {
		st.Close()
		return nil, err
	}
	recordTiming("daemon.Identity", tID)

	reg := provider.NewRegistry()
	localProvider := local.New(opts.TrashFn)
	reg.Register(localProvider)

	searchEng := search.New(st)
	searchEng.SetRegistry(reg)
	fops := fileops.New(reg)

	pluginsDir := opts.UserPluginsDir
	if pluginsDir == "" {
		pluginsDir = config.PluginsDir()
	}
	tPrev := time.Now()
	prevMgr, err := preview.NewManager(reg, pluginsDir, cfg.CLIAdapters, cfg.Theme)
	if err != nil {
		st.Close()
		return nil, err
	}
	recordTiming("preview.NewManager", tPrev)

	e := &Engine{
		Config:      cfg,
		Identity:    id,
		Store:       st,
		Registry:    reg,
		Search:      searchEng,
		FileOps:     fops,
		Preview:     prevMgr,
		Updater:     updater.New(updater.Options{}),
		onTiming:    opts.OnTiming,
		identityDir: idDir,
	}

	fireSyncCallbacks := func() {
		e.mu.RLock()
		cbs := make([]func(), 0, 1+len(e.indexSyncHooks))
		if e.onIndexSync != nil {
			cbs = append(cbs, e.onIndexSync)
		}
		for _, fn := range e.indexSyncHooks {
			if fn != nil {
				cbs = append(cbs, fn)
			}
		}
		e.mu.RUnlock()
		for _, cb := range cbs {
			cb()
		}
	}

	fireStatusCallbacks := func() {
		e.mu.RLock()
		cbs := make([]func(), 0, len(e.indexStatusHooks))
		for _, fn := range e.indexStatusHooks {
			if fn != nil {
				cbs = append(cbs, fn)
			}
		}
		e.mu.RUnlock()
		for _, cb := range cbs {
			cb()
		}
	}

	notifySync := func() {
		_ = e.Search.Reload(context.Background())
		fireSyncCallbacks()
	}

	e.AI = ai.NewService(st, cfg.AI, notifySync)
	e.Indexer = index.New(st, cfg.IndexRoots, cfg.IgnoreNames, notifySync)
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			md := icloud.MobileDocsDir(home)
			e.Indexer.SetICloudMobileDocs(md)
			e.Search.SetICloudMobileDocs(md)
		}
	}
	if localProvider.Capabilities().NativeTags {
		tagProvider := provider.NativeTagProvider(localProvider)
		e.Indexer.SetNativeTagReader(func(path string) ([]provider.NativeTag, error) {
			return tagProvider.ReadNativeTags(context.Background(), path)
		})
	}
	e.Indexer.SetOnStatusChanged(fireStatusCallbacks)
	e.Indexer.SetOnDelta(func(upserts []store.FileRecord, deletedPaths []string) {
		e.Search.ApplyDelta(string(provider.LocalHostID), upserts, deletedPaths)
		fireSyncCallbacks()
	})
	if dbPath != ":memory:" {
		var ignorePrefs []string
		for _, cand := range []string{config.DataDir(), config.ConfigDir()} {
			cleanCand := filepath.Clean(cand)
			conflict := false
			for _, root := range cfg.IndexRoots {
				cleanRoot := filepath.Clean(root)
				if cleanCand == cleanRoot || strings.HasPrefix(cleanRoot, cleanCand+string(os.PathSeparator)) {
					conflict = true
					break
				}
			}
			if !conflict {
				ignorePrefs = append(ignorePrefs, cleanCand)
			}
		}
		e.Indexer.SetIgnorePrefixes(ignorePrefs...)
	}

	// Restore any previously paired remote daemons or SSH hosts.
	tHosts := time.Now()
	e.loadSavedRemoteHosts(context.Background())
	recordTiming("loadSavedRemoteHosts", tHosts)

	if opts.DisableWatcher {
		// Preload existing SQLite index synchronously for CLI tools and deterministic tests.
		_ = e.Search.Reload(context.Background())
	} else if !opts.DeferIndexing {
		e.StartIndexing(context.Background())
	}
	if cfg.Connect.Enabled && !opts.DisableConnect {
		if err := e.startAutoConnectHost(context.Background()); err != nil {
			e.connectMu.Lock()
			e.connectStartErr = err.Error()
			e.connectMu.Unlock()
		}
	}

	return e, nil
}

// StartIndexing starts the initial search preload, filesystem scan, content scan,
// and live watcher once. It is idempotent and safe to call from any goroutine.
// The returned bool reports whether this call started the indexing lifecycle.
func (e *Engine) StartIndexing(parent context.Context) bool {
	if parent == nil {
		parent = context.Background()
	}

	e.indexMu.Lock()
	if e.indexStarted {
		e.indexMu.Unlock()
		return false
	}
	e.indexStarted = true
	ctx, cancel := context.WithCancel(parent)
	e.cancel = cancel
	e.indexMu.Unlock()

	go func() {
		// Let the desktop window open and paint its first frame before running a full
		// SQLite index preload (which can scan hundreds of thousands of rows and compete
		// for disk I/O and CPU during launch).
		select {
		case <-ctx.Done():
			return
		case <-time.After(350 * time.Millisecond):
		}

		tReload := time.Now()
		_ = e.Search.Reload(ctx)
		if e.onTiming != nil {
			e.onTiming("search.Reload", time.Since(tReload))
		}
		e.fireIndexSyncCallbacks()

		// Let initial UI rendering settle before walking the filesystem.
		select {
		case <-ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}

		e.Indexer.ScanAll(ctx)
		if e.Config.AI.Enabled && len(e.Config.AI.ContentRoots) > 0 {
			go e.AI.ScanContentAndEnqueue(ctx, e.Config.AI.ContentRoots)
		}
		e.Indexer.Watch(ctx)
	}()
	go e.AI.Run(ctx)
	return true
}

// IndexingStarted reports whether the indexing lifecycle has been started.
func (e *Engine) IndexingStarted() bool {
	e.indexMu.Lock()
	defer e.indexMu.Unlock()
	return e.indexStarted
}

func (e *Engine) fireIndexSyncCallbacks() {
	e.mu.RLock()
	cbs := make([]func(), 0, 1+len(e.indexSyncHooks))
	if e.onIndexSync != nil {
		cbs = append(cbs, e.onIndexSync)
	}
	for _, fn := range e.indexSyncHooks {
		if fn != nil {
			cbs = append(cbs, fn)
		}
	}
	e.mu.RUnlock()
	for _, cb := range cbs {
		cb()
	}
}

func (e *Engine) loadSavedRemoteHosts(ctx context.Context) {
	hosts, err := e.Store.ListHosts(ctx)
	if err != nil {
		return
	}
	for _, h := range hosts {
		switch h.Kind {
		case "s3":
			e.restoreS3(ctx, h)
		case "daemon":
			var dc remote.DaemonConfig
			if err := json.Unmarshal([]byte(h.ConfigJSON), &dc); err == nil && dc.Endpoint != "" {
				dc.HostID = h.ID
				dc.Name = h.Name
				dc.Fingerprint = h.Fingerprint
				var dp *remote.DaemonProvider
				if dc.IsRelay() {
					token, err := connectivity.LoadClientToken(e.identityDir, dc.HostID)
					if err != nil || token.RoomID == "" {
						continue
					}
					dc.Endpoint = connectDisplayURL(dc.RelayURL, dc.RoomID)
					dp, err = remote.NewDaemonProviderWithToken(dc, e.Identity, token.Token)
					if err != nil {
						continue
					}
				} else {
					dp = remote.NewDaemonProvider(dc, e.Identity)
				}
				e.Registry.Register(dp)
				go func(hostID provider.HostID) {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					if err := e.RefreshHostCapabilities(ctx, hostID); err == nil {
						e.notifyHostChange(HostChangeUpdated, hostID)
					}
				}(dp.HostID())
			}
		case "ssh":
			var sc sshprov.Config
			if err := json.Unmarshal([]byte(h.ConfigJSON), &sc); err == nil && sc.Addr != "" {
				sc.HostID = h.ID
				sc.Name = h.Name
				sp := sshprov.New(sc)
				e.Registry.Register(sp)
			}
		}
	}
}

// PairAndAddDaemon pairs with a remote sonar daemon using a 6-digit code, persists it, and fetches an initial snapshot.
func (e *Engine) PairAndAddDaemon(ctx context.Context, displayName, endpoint, pairingCode string) (*remote.DaemonProvider, error) {
	localName, _ := os.Hostname()
	dc, err := remote.PairWithDaemon(ctx, endpoint, pairingCode, localName, e.Identity)
	if err != nil {
		return nil, err
	}
	if displayName != "" {
		dc.Name = displayName
	}
	dp := remote.NewDaemonProvider(dc, e.Identity)
	e.Registry.Register(dp)
	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	_, _ = dp.Ping(pingCtx)
	cancelPing()

	saved := dp.Config()
	saved.Name = dc.Name
	cfgBytes, _ := json.Marshal(saved)
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:          saved.HostID,
		Name:        saved.Name,
		Kind:        "daemon",
		Endpoint:    saved.Endpoint,
		Fingerprint: saved.Fingerprint,
		LastSeenAt:  time.Now().Unix(),
		ConfigJSON:  string(cfgBytes),
	}); err != nil {
		return nil, err
	}

	// Best-effort initial offline metadata snapshot.
	e.notifyHostChange(HostChangeAdded, dp.HostID())
	_, _ = e.SyncHostSnapshot(ctx, dp.HostID())
	return dp, nil
}

// AddSSHHost verifies connectivity to an SSH/SFTP server, registers it, and persists its configuration.
func (e *Engine) AddSSHHost(ctx context.Context, cfg sshprov.Config) (*sshprov.Provider, error) {
	sp := sshprov.New(cfg)
	if err := sp.Connect(ctx); err != nil {
		return nil, err
	}
	e.Registry.Register(sp)
	savedCfg := sp.Config()
	savedCfg.RootDir = sp.HomeDir()
	cfgBytes, _ := json.Marshal(savedCfg)
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:         string(sp.HostID()),
		Name:       sp.DisplayName(),
		Kind:       "ssh",
		Endpoint:   savedCfg.Addr,
		LastSeenAt: time.Now().Unix(),
		ConfigJSON: string(cfgBytes),
	}); err != nil {
		return nil, err
	}
	e.notifyHostChange(HostChangeAdded, sp.HostID())
	return sp, nil
}

// SyncHostSnapshot pulls the gzipped metadata snapshot from a paired remote daemon for offline search.
func (e *Engine) SyncHostSnapshot(ctx context.Context, hostID provider.HostID) (int, error) {
	p, ok := e.Registry.Get(hostID)
	if !ok {
		return 0, fmt.Errorf("unknown host %s", hostID)
	}
	dp, ok := p.(*remote.DaemonProvider)
	if !ok {
		return 0, fmt.Errorf("host %s does not support metadata snapshots", hostID)
	}
	recs, err := dp.FetchSnapshot(ctx)
	if err != nil {
		return 0, err
	}
	if err := e.Store.ReplaceHostSnapshot(ctx, string(hostID), recs); err != nil {
		return 0, err
	}
	_ = e.Search.Reload(ctx)
	_ = e.RefreshHostCapabilities(ctx, hostID)
	return len(recs), nil
}

// RemoveHost disconnects and removes a remote host and its cached offline snapshot.
func (e *Engine) RemoveHost(ctx context.Context, hostID provider.HostID) error {
	if hostID == provider.LocalHostID {
		return fmt.Errorf("cannot remove local host")
	}
	hosts, _ := e.Store.ListHosts(ctx)
	var record store.HostRecord
	for _, h := range hosts {
		if h.ID == string(hostID) {
			record = h
			break
		}
	}
	if p, ok := e.Registry.Get(hostID); ok {
		if sp, ok := p.(*s3prov.Provider); ok && sp.Config().Manual && !sp.SessionOnly {
			if err := deleteS3Credential(string(hostID)); err != nil {
				return err
			}
		}
	} else if record.Kind == "s3" {
		var cfg s3prov.Config
		if json.Unmarshal([]byte(record.ConfigJSON), &cfg) == nil && cfg.Manual {
			if err := deleteS3Credential(string(hostID)); err != nil {
				return err
			}
		}
	}
	if record.Kind == "daemon" {
		var dc remote.DaemonConfig
		if json.Unmarshal([]byte(record.ConfigJSON), &dc) == nil && dc.IsRelay() {
			_ = connectivity.RemoveClientToken(e.identityDir, record.ID)
		}
	}
	if err := e.Store.DeleteHost(ctx, string(hostID)); err != nil {
		return err
	}
	if p, ok := e.Registry.Get(hostID); ok {
		if sp, ok := p.(*sshprov.Provider); ok {
			_ = sp.Close()
		}
	}
	e.Registry.Unregister(hostID)
	e.clearSessionS3Credentials(string(hostID))
	_ = e.Search.Reload(ctx)
	e.notifyHostChange(HostChangeRemoved, hostID)
	return nil
}

func (e *Engine) SetOnIndexSync(fn func()) {
	e.mu.Lock()
	e.onIndexSync = fn
	e.mu.Unlock()
}

// AddOnIndexSync registers an index-sync callback for a window and returns an unsubscribe function.
func (e *Engine) AddOnIndexSync(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	e.mu.Lock()
	if e.indexSyncHooks == nil {
		e.indexSyncHooks = make(map[uint64]func())
	}
	e.nextListenerID++
	id := e.nextListenerID
	e.indexSyncHooks[id] = fn
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.indexSyncHooks, id)
		e.mu.Unlock()
	}
}

// AddOnIndexStatus registers a lightweight callback fired when the indexer's busy/idle status
// changes, without running any database or search reloads.
func (e *Engine) AddOnIndexStatus(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	e.mu.Lock()
	if e.indexStatusHooks == nil {
		e.indexStatusHooks = make(map[uint64]func())
	}
	e.nextListenerID++
	id := e.nextListenerID
	e.indexStatusHooks[id] = fn
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.indexStatusHooks, id)
		e.mu.Unlock()
	}
}

func (e *Engine) Close() error {
	e.StopConnectHost()
	if e.Updater != nil {
		e.Updater.Stop()
	}
	e.indexMu.Lock()
	cancel := e.cancel
	e.indexMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if e.Preview != nil {
		_ = e.Preview.Close()
	}
	if e.Store != nil {
		return e.Store.Close()
	}
	return nil
}

// DefaultStartDir returns the best initial directory ($HOME if available).
func DefaultStartDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Clean(home)
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "/"
}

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

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/execx"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/policy"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/provider/remote"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/semantic"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/store"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/systemclipboard"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/trash"
	"github.com/11ucas/sonar/internal/updater"
)

// SetConnectFileIcon overrides the host OS icon loader used by the Sonar Connect daemon.
func (e *Engine) SetConnectFileIcon(fn func(path string, size int) ([]byte, error)) {
	e.mu.Lock()
	e.fileIcon = fn
	e.mu.Unlock()
}

func (e *Engine) connectFileIcon() func(path string, size int) ([]byte, error) {
	e.mu.RLock()
	fn := e.fileIcon
	e.mu.RUnlock()
	return fn
}

// SetConnectLANAddresses installs a dynamic LAN candidate provider used by a
// running Sonar Connect host. Mobile embedders supply addresses discovered via
// platform APIs because Android restricts direct interface enumeration.
func (e *Engine) SetConnectLANAddresses(fn func() []string) {
	e.mu.Lock()
	e.connectLANAddresses = fn
	e.mu.Unlock()
}

// Engine is the unified Sonar core used by the desktop UI, headless daemon, and Android client.
type Engine struct {
	Config          *config.Config
	Identity        *daemon.Identity
	Store           *store.Store
	Registry        *provider.Registry
	PolicyGuard     *policy.Guard
	Exec            *execx.Service
	Indexer         *index.Indexer
	Search          *search.Engine
	Semantic        *semantic.Manager
	Recent          *recent.Service
	FileOps         *fileops.Manager
	Oplog           *oplog.Service
	Trash           *trash.Service
	Clipboard       *fileops.Clipboard
	SystemClipboard *systemclipboard.Bridge
	Space           *spacepkg.Service
	SpaceArchive    *spacepkg.ArchiveService
	SpaceOps        *spacepkg.Ops
	Preview         *preview.Manager
	Transfers       *transfer.Manager
	Sync            *sonarsync.Manager
	Updater         *updater.Manager

	mu                  sync.RWMutex
	onIndexSync         func()
	nextListenerID      uint64
	indexSyncHooks      map[uint64]func()
	indexStatusHooks    map[uint64]func()
	hostChangeHooks     map[uint64]func(HostChange)
	sessionS3Creds      map[string]s3prov.Credentials
	sshSecretStore      sshprov.SecretStore
	sessionSSHPassword  map[string]string
	sessionNetworkCreds map[string]config.NetworkCredentials
	sessionNetworkHosts map[string]bool
	identityDir         string
	oplogTempDir        string
	baseIgnorePrefixes  []string
	disableWatcher      bool
	fileIcon            func(path string, size int) ([]byte, error)
	connectLANAddresses func() []string

	icloudMu     sync.Mutex
	icloudCancel context.CancelFunc

	localIndexMu     sync.Mutex
	localIndexCancel context.CancelFunc

	connectLifecycleMu      sync.Mutex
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
	// DisableRemoteHosts skips restoring persisted outbound daemon, SSH, and S3
	// providers. Host-only embedders still need the local engine for sharing.
	DisableRemoteHosts bool
	// DisablePreviewServer skips creating the loopback HTTP preview manager so a
	// headless CLI/MCP run never opens a preview server or materializes a preview
	// cache directory next to a running Desktop Sonar instance.
	DisablePreviewServer bool
	// DisableSync skips creating the folder-sync manager and starting its runners.
	DisableSync bool
	// DisableTransferRestore skips constructing the transfer manager. This is
	// critical for headless runs: transfer.NewManager performs restoreFromStore,
	// which calls Store.PauseInterruptedTransfers and would otherwise mark a
	// Desktop Sonar instance's active transfers as paused.
	DisableTransferRestore bool
	OnTiming               func(stage string, dur time.Duration)
	// FileIcon optionally overrides the host OS icon loader used by the Sonar Connect daemon.
	FileIcon func(path string, size int) ([]byte, error)
	// ConnectLANAddresses optionally overrides the LAN candidate addresses advertised by the Connect host (primarily tests).
	ConnectLANAddresses func() []string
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
	searchEng.ConfigureSystemSearch(cfg.IndexRoots)
	trashSvc := trash.NewLocalService(st)
	fops := fileops.New(reg)
	fops.SetTrashRecorder(func(ctx context.Context, originalPath, trashedPath string) {
		trashSvc.RecordTrashed(ctx, originalPath, trashedPath)
	})
	fops.SetTrashForgetter(func(ctx context.Context, trashedPaths []string) {
		_ = st.DeleteTrashRecords(ctx, trashedPaths)
		for _, p := range trashedPaths {
			trash.DeleteTrashMetadata(p)
		}
	})
	oplogBackupDir := filepath.Join(config.DataDir(), "oplog-backups")
	var oplogTempDir string
	if dbPath == ":memory:" {
		if tmp, terr := os.MkdirTemp("", "sonar-oplog-"); terr == nil {
			oplogBackupDir = tmp
			oplogTempDir = tmp
		}
	}
	oplogSvc := oplog.New(oplog.Options{Store: st, Registry: reg, BackupDir: oplogBackupDir})
	_, _ = oplogSvc.Prune(context.Background())
	fops.SetOperationRecorder(oplogSvc)

	pluginsDir := opts.UserPluginsDir
	if pluginsDir == "" {
		pluginsDir = config.PluginsDir()
	}
	var prevMgr *preview.Manager
	if !opts.DisablePreviewServer {
		tPrev := time.Now()
		prevMgr, err = preview.NewManager(reg, pluginsDir, cfg.CLIAdapters, cfg.Theme)
		if err != nil {
			st.Close()
			return nil, err
		}
		recordTiming("preview.NewManager", tPrev)
	}

	homeDir, _ := os.UserHomeDir()
	policyGuard := policy.NewGuard(policy.GuardOptions{
		Config:    cfg.Policy,
		HomeDir:   homeDir,
		ConfigDir: config.ConfigDir(),
		DataDir:   config.DataDir(),
	})

	clipboard := &fileops.Clipboard{}
	e := &Engine{
		Config:              cfg,
		Identity:            id,
		Store:               st,
		Registry:            reg,
		PolicyGuard:         policyGuard,
		Exec:                execx.NewService(policyGuard, st, reg),
		Search:              searchEng,
		FileOps:             fops,
		Oplog:               oplogSvc,
		Trash:               trashSvc,
		Clipboard:           clipboard,
		SystemClipboard:     systemclipboard.NewBridge(systemclipboard.DefaultBackend(), clipboard),
		Preview:             prevMgr,
		Updater:             updater.New(updater.Options{}),
		identityDir:         idDir,
		oplogTempDir:        oplogTempDir,
		disableWatcher:      opts.DisableWatcher,
		fileIcon:            opts.FileIcon,
		connectLANAddresses: opts.ConnectLANAddresses,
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

	notifySync := e.fireIndexSyncCallbacks

	e.Indexer = index.New(st, cfg.IndexRoots, cfg.IgnoreNames, notifySync)
	e.Recent = recent.New(recent.Options{
		Store:       st,
		Local:       localProvider,
		IgnoreNames: cfg.IgnoreNames,
		RootsFn:     e.RecentRoots,
	})
	if localProvider.Capabilities().NativeTags {
		tagProvider := provider.NativeTagProvider(localProvider)
		e.Indexer.SetNativeTagReader(func(path string) ([]provider.NativeTag, error) {
			return tagProvider.ReadNativeTags(context.Background(), path)
		})
	}
	e.Indexer.SetOnStatusChanged(fireStatusCallbacks)
	e.Indexer.SetOnDelta(func(upserts []store.FileRecord, deletedPaths []string) {
		e.Search.ApplyDelta(string(provider.LocalHostID), upserts, deletedPaths)
		e.fireIndexSyncCallbacks()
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
		e.baseIgnorePrefixes = ignorePrefs
		e.Indexer.SetIgnorePrefixes(ignorePrefs...)
	}
	e.initSemantic(cfg)
	if runtime.GOOS == "darwin" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			e.applyICloudConfig(cfg.ICloudEnabled, icloud.MobileDocsDir(home))
		}
	}

	// Restore any previously paired remote daemons or SSH hosts.
	tHosts := time.Now()
	if !opts.DisableRemoteHosts {
		e.loadSavedRemoteHosts(context.Background())
	}
	recordTiming("loadSavedRemoteHosts", tHosts)

	if !opts.DisableTransferRestore {
		var transferCache string
		if dbPath != ":memory:" {
			transferCache = filepath.Join(config.DataDir(), "transfers")
		}
		e.Transfers = transfer.NewManager(reg, st, transfer.Options{
			CacheDir:                  transferCache,
			BandwidthLimitBytesPerSec: cfg.TransferBandwidthLimitBytesPerSec(),
			VerifyChecksum:            cfg.TransferVerifyChecksum,
		})
		e.Transfers.SetOperationRecorder(oplogSvc)
	}
	if !opts.DisableSync {
		e.Sync = sonarsync.NewManager(reg, st, sonarsync.Options{DisableWatchers: opts.DisableWatcher})
		_ = e.Sync.Start()
	}
	spaceArtifacts := filepath.Join(config.DataDir(), "space")
	if dbPath == ":memory:" {
		if tmp, terr := os.MkdirTemp("", "sonar-space-"); terr == nil {
			spaceArtifacts = tmp
		}
	}
	e.Space = spacepkg.New(st, spaceArtifacts)
	e.SpaceArchive = spacepkg.NewArchiveService(e.Space, reg)
	e.SpaceOps = spacepkg.NewOps(e.Space, reg, fops, e.Transfers)
	_, _ = e.Space.CleanupExpired(context.Background())
	_ = e.Space.CleanupOrphans(context.Background())
	e.Space.Start()

	if cfg.Connect.Enabled && !opts.DisableConnect {
		if err := e.startAutoConnectHost(context.Background()); err != nil {
			e.connectMu.Lock()
			e.connectStartErr = err.Error()
			e.connectMu.Unlock()
		}
	}

	return e, nil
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
					previousRelay, previousEndpoint := dc.RelayURL, dc.Endpoint
					dc.RelayURL = config.MigrateConnectRelayURL(dc.RelayURL)
					if dc.RelayURL == "" {
						dc.RelayURL = token.RelayURL
					}
					if dc.RelayURL == "" {
						dc.RelayURL = config.DefaultConnectRelayURL
					}
					dc.Endpoint = connectDisplayURL(dc.RelayURL, dc.RoomID)
					dc.IdentityDir = e.identityDir
					dp, err = remote.NewDaemonProviderWithToken(dc, e.Identity, token.Token)
					if err != nil {
						continue
					}
					e.registerDaemonPathHook(dp)
					if dc.RelayURL != previousRelay || dc.Endpoint != previousEndpoint {
						if migrated, err := json.Marshal(dc); err == nil {
							_ = e.Store.UpsertHost(ctx, store.HostRecord{
								ID:          h.ID,
								Name:        h.Name,
								Kind:        h.Kind,
								Endpoint:    dc.Endpoint,
								Fingerprint: h.Fingerprint,
								LastSeenAt:  h.LastSeenAt,
								ConfigJSON:  string(migrated),
							})
						}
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
				sc = e.sshConfigForConnection(ctx, sc)
				sp := sshprov.New(sc)
				e.Registry.Register(sp)
			}
		case "smb", "webdav":
			e.restoreNetworkHost(ctx, h)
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

	e.notifyHostChange(HostChangeAdded, dp.HostID())
	return dp, nil
}

// AddSSHHost verifies connectivity to an SSH/SFTP server, registers it, and persists its configuration.
func (e *Engine) AddSSHHost(ctx context.Context, cfg sshprov.Config) (*sshprov.Provider, error) {
	cfg = e.sshConfigForConnection(ctx, cfg)
	sp := sshprov.New(cfg)
	if err := sp.Connect(ctx); err != nil {
		return nil, err
	}
	e.Registry.Register(sp)
	savedCfg := sp.Config()
	savedCfg.RootDir = sp.HomeDir()
	var password *string
	if cfg.Password != "" {
		value := cfg.Password
		password = &value
	}
	if err := e.persistSSHConfig(ctx, store.HostRecord{
		ID:         string(sp.HostID()),
		LastSeenAt: time.Now().Unix(),
	}, savedCfg, password); err != nil {
		return nil, err
	}
	// A newly added SSH host starts fresh; ignore any orphaned favorites for a reused host ID.
	e.ClearHostFavorites(sp.HostID())
	e.notifyHostChange(HostChangeAdded, sp.HostID())
	return sp, nil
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
	_ = e.deleteSSHPassword(string(hostID))
	if record.Kind == "smb" || record.Kind == "webdav" {
		networkHost, _, parseErr := parseNetworkHostRecord(record)
		if parseErr != nil {
			if p, ok := e.Registry.Get(hostID); ok {
				if activeHost, ok := networkHostFromActiveProvider(p); ok {
					networkHost = activeHost
					parseErr = nil
				}
			}
		}
		if parseErr == nil {
			sessionOnly := e.NetworkCredentialsSessionOnly(hostID)
			if err := e.deleteNetworkCredentials(networkHost); err != nil && !sessionOnly {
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
	e.ClearHostFavorites(hostID)
	if p, ok := e.Registry.Get(hostID); ok {
		closeNetworkProvider(p)
	}
	e.Registry.Unregister(hostID)
	e.clearSessionS3Credentials(string(hostID))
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

func (e *Engine) applyICloudConfig(enabled bool, mobileDocsDir string) {
	md := strings.TrimSpace(mobileDocsDir)
	if md != "" {
		md = filepath.Clean(md)
	}
	if e.Registry != nil {
		if lp, ok := e.Registry.Local().(*local.Provider); ok {
			if enabled && md != "" {
				lp.SetICloudMobileDocs(md)
			} else {
				lp.SetICloudMobileDocs("")
			}
		}
	}
	if e.Indexer != nil {
		ignorePrefs := append([]string(nil), e.baseIgnorePrefixes...)
		if enabled && md != "" {
			e.Indexer.SetICloudMobileDocs(md)
		} else {
			e.Indexer.SetICloudMobileDocs("")
			if md != "" {
				ignorePrefs = append(ignorePrefs, md)
			}
		}
		e.Indexer.SetIgnorePrefixes(ignorePrefs...)
	}
	if e.Search != nil {
		if enabled && md != "" {
			e.Search.SetICloudMobileDocs(md)
			e.Search.SetExcludePrefixes()
		} else {
			e.Search.SetICloudMobileDocs("")
			if md != "" {
				e.Search.SetExcludePrefixes(md)
			} else {
				e.Search.SetExcludePrefixes()
			}
		}
	}
}

func (e *Engine) stopICloudWorker() {
	e.icloudMu.Lock()
	cancel := e.icloudCancel
	e.icloudCancel = nil
	e.icloudMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SetICloudEnabled enables or disables macOS iCloud Drive integration across the local provider,
// indexer, search engine, and SQLite store.
// When disabled, any running iCloud indexing/watch goroutine is cancelled and all indexed
// records under mobileDocsDir are purged from SQLite and in-memory search caches.
func (e *Engine) SetICloudEnabled(ctx context.Context, enabled bool, mobileDocsDir string) {
	if ctx == nil {
		ctx = context.Background()
	}
	md := strings.TrimSpace(mobileDocsDir)
	if md != "" {
		md = filepath.Clean(md)
	}
	if e.Config != nil {
		e.Config.ICloudEnabled = enabled
	}
	e.stopICloudWorker()
	e.applyICloudConfig(enabled, md)

	if !enabled {
		if md != "" {
			if e.Store != nil {
				_ = e.Store.DeletePath(ctx, string(provider.LocalHostID), md)
			}
			if e.Search != nil {
				e.Search.RemovePathPrefix(string(provider.LocalHostID), md)
			}
		}
		e.fireIndexSyncCallbacks()
		return
	}

	if md == "" || e.disableWatcher {
		return
	}
	e.icloudMu.Lock()
	icloudCtx, cancel := context.WithCancel(context.Background())
	e.icloudCancel = cancel
	e.icloudMu.Unlock()

	go func() {
		roots := icloud.IndexRoots(md)
		if len(roots) == 0 || icloudCtx.Err() != nil {
			return
		}
		if e.Indexer != nil {
			e.Indexer.ScanRoots(icloudCtx, roots)
		}
		if e.Indexer != nil && icloudCtx.Err() == nil {
			e.Indexer.WatchRoots(icloudCtx, roots)
		}
	}()
}

func (e *Engine) Close() error {
	if e.SystemClipboard != nil {
		e.SystemClipboard.Close()
	}
	if e.Space != nil {
		e.Space.Close()
	}
	e.stopLocalSearchIndex()
	e.stopICloudWorker()
	if e.Semantic != nil {
		e.Semantic.Close()
	}
	e.StopConnectHost()
	if e.Sync != nil {
		e.Sync.Close()
	}
	if e.Transfers != nil {
		e.Transfers.Close()
	}
	if e.Updater != nil {
		e.Updater.Stop()
	}
	if e.Preview != nil {
		_ = e.Preview.Close()
	}
	if e.Registry != nil {
		for _, host := range e.Registry.Hosts() {
			if p, ok := e.Registry.Get(host.ID); ok {
				if dp, ok := p.(*remote.DaemonProvider); ok {
					dp.Close()
				}
			}
		}
	}
	if e.oplogTempDir != "" {
		_ = os.RemoveAll(e.oplogTempDir)
	}
	if e.Store != nil {
		return e.Store.Close()
	}
	return nil
}

// RecentRoots returns the normalized local root directories searched by the
// Recent files view ($HOME / configured IndexRoots plus enabled macOS iCloud roots).
func (e *Engine) RecentRoots() []string {
	var roots []string
	if e != nil && e.Config != nil && len(e.Config.IndexRoots) > 0 {
		roots = append(roots, e.Config.IndexRoots...)
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		roots = append(roots, home)
	}
	if runtime.GOOS == "darwin" && e != nil && e.Config != nil && e.Config.ICloudEnabled {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if md := icloud.MobileDocsDir(home); md != "" {
				roots = append(roots, icloud.IndexRoots(md)...)
			}
		}
	}
	return recent.NormalizeRoots(roots)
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

package engine

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/store"
)

// SetReloadFavoritesFromDisk controls whether ResolveLocalFavorites reloads
// config.toml on demand (used by standalone headless daemons so desktop edits
// take effect without restarting the daemon).
func (e *Engine) SetReloadFavoritesFromDisk(enabled bool) {
	e.mu.Lock()
	e.reloadFavoritesFromDisk = enabled
	e.mu.Unlock()
}

// FavoritesSnapshot returns a thread-safe copy of the local favorites configuration.
func (e *Engine) FavoritesSnapshot() favorites.Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.Config == nil {
		return favorites.Snapshot{}
	}
	return favorites.Snapshot{
		Initialized: e.Config.FavoritesInitialized,
		Items:       slices.Clone(e.Config.Favorites),
	}
}

// SetFavorites updates the in-memory favorites configuration safely for concurrent
// readers such as an embedded Sonar Connect daemon.
func (e *Engine) SetFavorites(initialized bool, items []config.FavoriteConfig) {
	e.mu.Lock()
	if e.Config != nil {
		e.Config.FavoritesInitialized = initialized
		if items == nil {
			e.Config.Favorites = nil
		} else {
			e.Config.Favorites = slices.Clone(items)
		}
	}
	e.mu.Unlock()
}

// SnapshotConfig returns a deep-enough copy of the current configuration for
// asynchronous persistence without racing background config updates.
func (e *Engine) SnapshotConfig() config.Config {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.Config == nil {
		return *config.Default()
	}
	cfg := *e.Config
	cfg.Favorites = slices.Clone(e.Config.Favorites)
	if e.Config.HostFavorites != nil {
		cfg.HostFavorites = make([]config.HostFavoritesConfig, len(e.Config.HostFavorites))
		for i, hf := range e.Config.HostFavorites {
			cfg.HostFavorites[i] = hf
			cfg.HostFavorites[i].Items = slices.Clone(hf.Items)
		}
	}
	if e.Config.Shortcuts != nil {
		cfg.Shortcuts = make(map[string][]string, len(e.Config.Shortcuts))
		for k, v := range e.Config.Shortcuts {
			cfg.Shortcuts[k] = slices.Clone(v)
		}
	}
	if e.Config.DefaultApps != nil {
		cfg.DefaultApps = make(map[string]config.DefaultAppConfig, len(e.Config.DefaultApps))
		for k, v := range e.Config.DefaultApps {
			cfg.DefaultApps[k] = v
		}
	}
	if e.Config.Workspaces != nil {
		cfg.Workspaces = cloneWorkspaces(e.Config.Workspaces)
	}
	cfg.IndexRoots = slices.Clone(e.Config.IndexRoots)
	cfg.IgnoreNames = slices.Clone(e.Config.IgnoreNames)
	cfg.CLIAdapters = slices.Clone(e.Config.CLIAdapters)
	cfg.ToolActions = cloneToolActions(e.Config.ToolActions)
	cfg.Policy = clonePolicyConfig(e.Config.Policy)
	return cfg
}

// HostFavoritesSnapshot returns a thread-safe copy of the persisted favorite state for hostID.
func (e *Engine) HostFavoritesSnapshot(hostID provider.HostID) (bool, []config.FavoriteConfig) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.Config == nil {
		return false, nil
	}
	for _, hf := range e.Config.HostFavorites {
		if hf.HostID == string(hostID) {
			return hf.Initialized, slices.Clone(hf.Items)
		}
	}
	return false, nil
}

// SetHostFavorites updates the in-memory persisted favorite state for a remote host.
func (e *Engine) SetHostFavorites(hostID provider.HostID, initialized bool, items []config.FavoriteConfig) {
	if hostID == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Config == nil {
		return
	}
	entry := config.HostFavoritesConfig{
		HostID:      string(hostID),
		Initialized: initialized,
		Items:       slices.Clone(items),
	}
	for i := range e.Config.HostFavorites {
		if e.Config.HostFavorites[i].HostID == string(hostID) {
			e.Config.HostFavorites[i] = entry
			return
		}
	}
	e.Config.HostFavorites = append(e.Config.HostFavorites, entry)
}

// ClearHostFavorites removes the persisted favorite state for a remote host.
func (e *Engine) ClearHostFavorites(hostID provider.HostID) {
	if hostID == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Config == nil || len(e.Config.HostFavorites) == 0 {
		return
	}
	kept := make([]config.HostFavoritesConfig, 0, len(e.Config.HostFavorites))
	for _, hf := range e.Config.HostFavorites {
		if hf.HostID == string(hostID) {
			continue
		}
		kept = append(kept, hf)
	}
	e.Config.HostFavorites = kept
}

// ResolveLocalFavorites resolves the current machine's materialized sidebar favorites.
func (e *Engine) ResolveLocalFavorites(homeDir string) []provider.Favorite {
	e.mu.RLock()
	reloadDisk := e.reloadFavoritesFromDisk
	e.mu.RUnlock()

	var snap favorites.Snapshot
	if reloadDisk {
		if cfg, err := config.Load(); err == nil {
			snap = favorites.SnapshotFromConfig(cfg)
		} else {
			snap = e.FavoritesSnapshot()
		}
	} else {
		snap = e.FavoritesSnapshot()
	}
	return favorites.Resolve(homeDir, snap)
}

func daemonMetadataEqual(a, b remote.DaemonConfig) bool {
	if a.HomeDir != b.HomeDir || a.OS != b.OS {
		return false
	}
	if !favorites.OptionalEqual(a.Favorites, b.Favorites) {
		return false
	}
	if (a.AdvertisedCapabilities == nil) != (b.AdvertisedCapabilities == nil) {
		return false
	}
	if a.AdvertisedCapabilities != nil && *a.AdvertisedCapabilities != *b.AdvertisedCapabilities {
		return false
	}
	return true
}

func (e *Engine) persistDaemonMetadata(ctx context.Context, hostID provider.HostID, cfg remote.DaemonConfig) error {
	if e.Store == nil {
		return nil
	}
	record, found, err := e.findHostRecord(ctx, hostID)
	if err != nil || !found {
		return err
	}
	if strings.TrimSpace(cfg.HostID) == "" {
		cfg.HostID = record.ID
	}
	if strings.TrimSpace(cfg.Name) == "" {
		cfg.Name = record.Name
	}
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = record.Endpoint
	}
	if strings.TrimSpace(cfg.Fingerprint) == "" {
		cfg.Fingerprint = record.Fingerprint
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return e.Store.UpsertHost(ctx, store.HostRecord{
		ID:          record.ID,
		Name:        record.Name,
		Kind:        record.Kind,
		Endpoint:    record.Endpoint,
		Fingerprint: record.Fingerprint,
		LastSeenAt:  time.Now().Unix(),
		ConfigJSON:  string(raw),
	})
}

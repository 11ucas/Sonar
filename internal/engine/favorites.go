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

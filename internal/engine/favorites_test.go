package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
)

func TestDaemonFavoritesPersistOfflineAndRefreshOnChange(t *testing.T) {
	ctx := context.Background()

	remoteRoot := t.TempDir()
	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{remoteRoot}
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         filepath.Join(t.TempDir(), "remote.db"),
		IdentityDir:    filepath.Join(t.TempDir(), "remote-id"),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()

	var favMu sync.RWMutex
	remoteFavs := []provider.Favorite{
		{Kind: "home", Label: "Home", Path: "/Users/alice"},
		{Kind: "documents", Label: "Documents", Path: "/Users/alice/Documents"},
		{Kind: "custom", Label: "Design", Path: "/Users/alice/Design"},
	}

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(t.TempDir(), "daemon-id"),
		DisplayName: "Studio Mac",
		OS:          "darwin",
		LocalFS:     remoteEng.Registry.Local(),
		Store:       remoteEng.Store,
		Search:      remoteEng.Search,
		Favorites: func() ([]provider.Favorite, bool) {
			favMu.RLock()
			defer favMu.RUnlock()
			out := make([]provider.Favorite, len(remoteFavs))
			copy(out, remoteFavs)
			return out, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	clientDB := filepath.Join(t.TempDir(), "client.db")
	clientIDDir := filepath.Join(t.TempDir(), "client-id")
	clientCfg := config.Default()
	clientCfg.IndexRoots = []string{t.TempDir()}

	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         clientDB,
		IdentityDir:    clientIDDir,
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	dp, err := clientEng.PairAndAddDaemon(ctx, "Studio Mac", "https://"+srv.Addr(), code)
	if err != nil {
		t.Fatalf("PairAndAddDaemon: %v", err)
	}
	if dp.HostOS() != "darwin" {
		t.Fatalf("HostOS after pair = %q, want darwin", dp.HostOS())
	}
	got, known := dp.HostFavorites()
	if !known || len(got) != 3 || got[2].Label != "Design" {
		t.Fatalf("unexpected favorites after pair: known=%v favs=%+v", known, got)
	}

	// Update favorites on the remote daemon and verify RefreshHostCapabilities syncs + notifies + persists.
	favMu.Lock()
	remoteFavs = []provider.Favorite{
		{Kind: "home", Label: "Home", Path: "/Users/alice"},
		{Kind: "applications", Label: "Applications", Path: "/Applications"},
		{Kind: "custom", Label: "Notes", Path: "/Users/alice/Notes"},
	}
	favMu.Unlock()

	updatedCh := make(chan engine.HostChange, 4)
	unsub := clientEng.AddOnHostChange(func(ch engine.HostChange) {
		updatedCh <- ch
	})
	defer unsub()

	if err := clientEng.RefreshHostCapabilities(ctx, dp.HostID()); err != nil {
		t.Fatalf("RefreshHostCapabilities: %v", err)
	}
	select {
	case ch := <-updatedCh:
		if ch.Kind != engine.HostChangeUpdated || ch.HostID != dp.HostID() {
			t.Fatalf("unexpected host change event: %+v", ch)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected HostChangeUpdated after remote favorites changed")
	}

	got, known = dp.HostFavorites()
	if !known || len(got) != 3 || got[1].Kind != "applications" || got[2].Label != "Notes" {
		t.Fatalf("unexpected refreshed favorites: known=%v favs=%+v", known, got)
	}

	hostID := dp.HostID()
	clientEng.Close()
	_ = srv.Close() // Remote daemon is now offline.

	// Reopen a fresh Engine against the same SQLite DB while remote daemon is offline.
	offlineEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         clientDB,
		IdentityDir:    clientIDDir,
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer offlineEng.Close()

	restored, ok := offlineEng.Registry.Get(hostID)
	if !ok {
		t.Fatalf("expected host %q restored from SQLite", hostID)
	}
	fp, ok := restored.(provider.HostFavoritesProvider)
	if !ok {
		t.Fatalf("expected restored host to implement HostFavoritesProvider")
	}
	if fp.HostOS() != "darwin" {
		t.Fatalf("restored offline HostOS = %q, want darwin", fp.HostOS())
	}
	cached, known := fp.HostFavorites()
	if !known || len(cached) != 3 || cached[1].Kind != "applications" || cached[2].Label != "Notes" {
		t.Fatalf("restored offline cached favorites mismatch: known=%v favs=%+v", known, cached)
	}
}

func TestResolveLocalFavoritesReloadsFromDiskWhenEnabled(t *testing.T) {
	xdgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

	home := t.TempDir()
	customDir := filepath.Join(home, "CustomPinned")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{home}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.SetReloadFavoritesFromDisk(true)

	diskCfg := config.Default()
	diskCfg.FavoritesInitialized = true
	diskCfg.Favorites = []config.FavoriteConfig{
		{Path: customDir, Label: "PinnedOnDisk", Kind: "custom"},
	}
	if err := config.Save(diskCfg); err != nil {
		t.Fatal(err)
	}

	items := eng.ResolveLocalFavorites(home)
	if len(items) != 1 || items[0].Label != "PinnedOnDisk" || items[0].Path != customDir {
		t.Fatalf("expected ResolveLocalFavorites to reflect disk config.toml, got %+v", items)
	}
}

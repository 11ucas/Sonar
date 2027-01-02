//go:build e2e

package e2e_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

type e2eRemoteFavoritesProvider struct {
	id      provider.HostID
	homeDir string
	entries []provider.Entry
}

func (s *e2eRemoteFavoritesProvider) HostID() provider.HostID { return s.id }
func (s *e2eRemoteFavoritesProvider) DisplayName() string     { return "e2e-ssh" }
func (s *e2eRemoteFavoritesProvider) Kind() string            { return "ssh" }
func (s *e2eRemoteFavoritesProvider) HomeDir() string         { return s.homeDir }
func (s *e2eRemoteFavoritesProvider) Online() bool            { return true }
func (s *e2eRemoteFavoritesProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}
func (s *e2eRemoteFavoritesProvider) ListDir(_ context.Context, _ string) ([]provider.Entry, error) {
	return append([]provider.Entry(nil), s.entries...), nil
}
func (s *e2eRemoteFavoritesProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	return provider.Entry{HostID: s.id, Path: p, Name: filepath.Base(p), IsDir: true}, nil
}
func (s *e2eRemoteFavoritesProvider) OpenRead(context.Context, string, provider.ReadRange) (io.ReadCloser, int64, error) {
	return nil, 0, os.ErrNotExist
}
func (s *e2eRemoteFavoritesProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return nil
}
func (s *e2eRemoteFavoritesProvider) Mkdir(context.Context, string) error          { return nil }
func (s *e2eRemoteFavoritesProvider) Rename(context.Context, string, string) error { return nil }
func (s *e2eRemoteFavoritesProvider) Copy(context.Context, string, string) error   { return nil }
func (s *e2eRemoteFavoritesProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", nil
}
func (s *e2eRemoteFavoritesProvider) DeletePermanent(context.Context, string) error { return nil }

// TestE2ERemoteFavoritesPersistence verifies the SSH favorite add/remove workflow
// through the rendered UI and real config.toml persistence.
func TestE2ERemoteFavoritesPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
	hostID := provider.HostID("ssh-e2e")
	cfg.HostFavorites = []config.HostFavoritesConfig{{
		HostID:      string(hostID),
		Initialized: true,
		Items: []config.FavoriteConfig{
			{Path: "/home/ops", Kind: mainwin.FavKindHome},
			{Path: "/home/ops/Work", Kind: mainwin.FavKindCustom, Label: "Work"},
		},
	}}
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

	host := &e2eRemoteFavoritesProvider{
		id:      hostID,
		homeDir: "/home/ops",
		entries: []provider.Entry{
			{HostID: hostID, Path: "/home/ops/Extra", Name: "Extra", IsDir: true},
		},
	}
	eng.Registry.Register(host)

	app := mainwin.NewAppForHost(eng, hostID, host.homeDir)
	app.EnableConfigPersistence()
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Add a directory from the folder context menu; async Stat validation persists it.
	if err := tt.RightClick("Extra"); err != nil {
		t.Fatalf("right click Extra: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("More", "Add to Favorites"); err != nil {
		t.Fatalf("choose More -> Add to Favorites: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		_, items := eng.HostFavoritesSnapshot(hostID)
		found := false
		for _, item := range items {
			if item.Path == "/home/ops/Extra" && item.Label == "Extra" {
				found = true
			}
		}
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected Extra favorite after menu add, items=%+v", items)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Open the Onboarding tab to verify remote favorites and remove one via context menu.
	app.OpenNewTab()
	tt.Frame()
	if !tt.HasText("Home") || !tt.HasText("Work") || !tt.HasText("Extra") {
		t.Fatalf("expected seeded remote favorites on Onboarding, texts=%v", tt.Texts())
	}
	deadline = time.Now().Add(3 * time.Second)
	if err := tt.RightClick("Work"); err != nil {
		t.Fatalf("right click Work favorite: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Remove from Favorites"); err != nil {
		t.Fatalf("choose Remove from Favorites: %v", err)
	}
	tt.Frame()
	for {
		disk, err := config.Load()
		if err == nil {
			for _, hf := range disk.HostFavorites {
				if hf.HostID != string(hostID) {
					continue
				}
				hasExtra, hasWork := false, false
				for _, item := range hf.Items {
					if item.Path == "/home/ops/Extra" && item.Label == "Extra" {
						hasExtra = true
					}
					if item.Path == "/home/ops/Work" {
						hasWork = true
					}
				}
				if hasExtra && !hasWork {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			raw, _ := os.ReadFile(filepath.Join(config.ConfigDir(), "config.toml"))
			t.Fatalf("expected persisted host favorites without Work, config=\n%s", raw)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

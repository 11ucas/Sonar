package mainwin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestSidebarFollowsRemoteHostContext(t *testing.T) {
	localDir := t.TempDir()
	localFavorite := filepath.Join(localDir, "local-only")
	if err := os.Mkdir(localFavorite, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{{
		Path:  localFavorite,
		Label: "LOCAL-ONLY",
		Kind:  FavKindCustom,
	}}

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	sshHost := &stubRemoteProvider{
		id:      "ssh-linux",
		name:    "linux-box",
		kind:    "ssh",
		homeDir: "/home/ops",
		online:  true,
	}
	daemonHost := &stubRemoteProvider{
		id:      "daemon-nas",
		name:    "nas",
		kind:    "daemon",
		homeDir: "/srv/nas",
		online:  true,
		ai:      true,
	}
	eng.Registry.Register(sshHost)
	eng.Registry.Register(daemonHost)

	app := NewApp(eng, localDir)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("LOCAL-ONLY") || !tt.HasText("AI Categories") {
		t.Fatalf("expected local favorites and AI categories in local sidebar")
	}

	app.SelectDevice(sshHost.id, sshHost.homeDir)
	tt.Frame()
	if got := app.curTab().HostID; got != sshHost.id {
		t.Fatalf("expected SSH host after switch, got %q", got)
	}
	if !tt.HasText("Home") || tt.HasText("LOCAL-ONLY") {
		t.Fatalf("expected SSH sidebar to contain only its remote Home entry")
	}
	if tt.HasText("AI Categories") {
		t.Fatalf("expected AI categories to be hidden for SSH host")
	}
	if app.cats != nil || app.catsHostID != sshHost.id {
		t.Fatalf("expected SSH category state to be cleared for %q, got host=%q cats=%d", sshHost.id, app.catsHostID, len(app.cats))
	}

	if err := tt.Click("Home"); err != nil {
		t.Fatalf("expected remote Home entry to be clickable: %v", err)
	}
	tt.Frame()
	if got := app.curTab().HostID; got != sshHost.id {
		t.Fatalf("clicking remote Home changed host to %q", got)
	}
	if got := app.curTab().Dir; got != sshHost.homeDir {
		t.Fatalf("clicking remote Home navigated to %q, want %q", got, sshHost.homeDir)
	}

	app.navigateCategory(app.curTab(), store.Category{ID: "code", Name: "Code Projects"})
	if got := app.curTab().CategoryID; got != "" {
		t.Fatalf("expected category navigation to be rejected on SSH host, got %q", got)
	}

	app.SelectDevice(daemonHost.id, daemonHost.homeDir)
	tt.Frame()
	if !tt.HasText("AI Categories") || tt.HasText("LOCAL-ONLY") {
		t.Fatalf("expected daemon sidebar to show AI categories without local favorites")
	}
	if app.catsHostID != daemonHost.id {
		t.Fatalf("expected daemon category host %q, got %q", daemonHost.id, app.catsHostID)
	}

	app.SelectDevice(provider.LocalHostID, localDir)
	tt.Frame()
	if !tt.HasText("LOCAL-ONLY") || !tt.HasText("AI Categories") {
		t.Fatalf("expected local favorites and AI categories after switching back")
	}
	if app.catsHostID != provider.LocalHostID {
		t.Fatalf("expected local category state after switching back, got %q", app.catsHostID)
	}
}

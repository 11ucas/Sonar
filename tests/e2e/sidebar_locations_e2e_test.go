//go:build e2e

package e2e_test

import (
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

// TestE2ESidebarGlobalLocationsAcrossWorkspaceAndRemote covers the v1.0
// navigation model: remote devices live under Locations, clicking a remote
// workspace member opens a folder in place without swapping the sidebar, and
// local locations stay visible while browsing remote directories.
func TestE2ESidebarGlobalLocationsAcrossWorkspaceAndRemote(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := t.TempDir()
	localFavorite := filepath.Join(localDir, "local-only")
	if err := os.Mkdir(localFavorite, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localFavorite, "local-marker.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostID := provider.HostID("ssh-e2e")
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{{
		Path:  localFavorite,
		Label: "LOCAL-ONLY",
		Kind:  mainwin.FavKindCustom,
	}}
	cfg.Workspaces = []config.WorkspaceConfig{{
		ID: "ws-e2e", Name: "RemoteWS", Icon: "folder", Color: "blue",
		Members: []config.WorkspaceMemberConfig{{
			HostID: string(hostID), Path: "/home/ops/Work", Name: "Work", IsDir: true,
		}},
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
			{HostID: hostID, Path: "/home/ops/Work", Name: "Work", IsDir: true},
			{HostID: hostID, Path: "/home/ops/notes.txt", Name: "notes.txt"},
		},
	}
	eng.Registry.Register(host)

	app := mainwin.NewApp(eng, localDir)
	app.EnableConfigPersistence()
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if tt.HasText("This Machine") || tt.HasText("Switch device") {
		t.Fatal("top-left device selector should be removed")
	}

	// Sidebar content now lives on Onboarding; open a new tab to reach it.
	app.OpenNewTab()
	tt.Frame()
	for _, want := range []string{"LOCAL-ONLY", "e2e-ssh", "RemoteWS"} {
		if !tt.HasText(want) {
			t.Fatalf("Onboarding missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Open a remote workspace member: the Onboarding tab navigates in place.
	if err := tt.Click("RemoteWS"); err != nil {
		t.Fatalf("open workspace: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Work"); err != nil {
		t.Fatalf("select workspace member: %v", err)
	}
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	if err := tt.Click("Work"); err != nil {
		t.Fatalf("open workspace member: %v", err)
	}
	tt.Frame()
	if title := app.WindowTitle(); title != "Sonar — RemoteWS" {
		t.Fatalf("workspace member window title = %q, want workspace context", title)
	}

	// A fresh Onboarding tab still exposes global local favorites and devices.
	app.OpenNewTab()
	tt.Frame()
	for _, want := range []string{"LOCAL-ONLY", "e2e-ssh"} {
		if !tt.HasText(want) {
			t.Fatalf("Onboarding missing %q after entering remote workspace; texts=%v", want, tt.Texts())
		}
	}

	// Clicking the remote device opens its home in the current Onboarding tab.
	if err := tt.Click("e2e-ssh"); err != nil {
		t.Fatalf("open remote location row: %v", err)
	}
	tt.Frame()
	if !tt.HasText("notes.txt") {
		t.Fatalf("remote directory did not render; texts=%v", tt.Texts())
	}
	if title := app.WindowTitle(); title != "Sonar" {
		t.Fatalf("remote folder window title = %q, want neutral", title)
	}

	// Returning to a local favorite from another Onboarding tab works and keeps
	// both the remote directory and local directory tabs alive.
	app.OpenNewTab()
	tt.Frame()
	if err := tt.Click("LOCAL-ONLY"); err != nil {
		t.Fatalf("return to local favorite: %v", err)
	}
	tt.Frame()
	if !tt.HasText("local-marker.txt") {
		t.Fatalf("expected local directory listing; texts=%v", tt.Texts())
	}
}

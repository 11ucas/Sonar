//go:build e2e

package e2e_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

// TestE2ESidebarTabLifecycle exercises the new sidebar tab model: Cmd+T opens
// an Onboarding tab, closing the active tab returns to the directory tab, and
// closing the last remaining tab resets it to Onboarding instead of closing
// the window.
func TestE2ESidebarTabLifecycle(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        filepath.Join(root, "identity"),
		UserPluginsDir:     filepath.Join(root, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	waitFrames := func() {
		t.Helper()
		for step := 0; step < 4; step++ {
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
		}
		tt.Frame()
	}

	tt.Frame()
	waitFrames()
	if tt.HasText("Favorites") {
		t.Fatal("sidebar content should live on Onboarding, not the browsing tab")
	}
	addBtn, ok := tt.AccessByRole(ui.RoleButton, "New Tab")
	if !ok {
		t.Fatalf("sidebar new tab button missing: %v", tt.Texts())
	}
	tt.ClickAt(addBtn.Bounds.X+addBtn.Bounds.W/2, addBtn.Bounds.Y+addBtn.Bounds.H/2)
	waitFrames()
	if !tt.HasText("Favorites") || !tt.HasText("Locations & Devices") {
		t.Fatalf("expected Onboarding page after opening a new tab, texts=%v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "New Tab"); !ok {
		t.Fatal("new tab should be listed in sidebar")
	}

	// Cmd+W closes the Onboarding tab and reveals the directory tab again.
	tt.Key(ui.Cmd, ui.KeyW)
	waitFrames()
	if tt.HasText("Recently Added") {
		t.Fatal("expected Onboarding tab to close")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "New Tab"); !ok {
		t.Fatal("expected original directory tab to remain")
	}

	// Closing the last remaining tab resets it to Onboarding (window stays open).
	tt.Key(ui.Cmd, ui.KeyW)
	waitFrames()
	if !tt.HasText("Recently Added") || !tt.HasText("Favorites") {
		t.Fatalf("expected last tab close to fall back to Onboarding, texts=%v", tt.Texts())
	}
}

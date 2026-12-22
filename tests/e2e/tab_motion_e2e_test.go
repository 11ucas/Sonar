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

// TestE2ETabAddCloseCapsuleMotion exercises the real top-bar controls: a new
// tab unfolds from the plus button, schedules motion frames, and closing the
// active tab folds it away while leaving exactly one live tab behind.
func TestE2ETabAddCloseCapsuleMotion(t *testing.T) {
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
		for step := 0; step < 10; step++ {
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
		}
		tt.Frame()
	}
	countCloseButtons := func() int {
		n := 0
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == "Close Tab" {
				n++
			}
		}
		return n
	}

	tt.Frame()
	waitFrames()
	if got := countCloseButtons(); got != 0 {
		t.Fatalf("single initial tab should not expose close buttons, got %d", got)
	}

	addBtn, ok := tt.AccessByRole(ui.RoleButton, "New Tab (⌘T)")
	if !ok {
		t.Fatalf("new tab button missing: %v", tt.Texts())
	}
	plusX := addBtn.Bounds.X
	tt.ClickAt(addBtn.Bounds.X+addBtn.Bounds.W/2, addBtn.Bounds.Y+addBtn.Bounds.H/2)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("adding a tab did not schedule capsule motion frames")
	}
	if got := countCloseButtons(); got != 2 {
		t.Fatalf("new tab was not added logically on click, close buttons=%d", got)
	}
	if plusAfter, ok := tt.AccessByRole(ui.RoleButton, "New Tab (⌘T)"); !ok || plusAfter.Bounds.X != plusX {
		t.Fatalf("plus button jumped on the first unfold frame: %.2f -> %.2f", plusX, plusAfter.Bounds.X)
	}
	waitFrames()

	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("closing the active tab did not schedule capsule motion frames")
	}
	if got := countCloseButtons(); got != 0 {
		t.Fatalf("closed tab should be logically gone immediately, close buttons=%d", got)
	}
	waitFrames()
	if got := countCloseButtons(); got != 0 {
		t.Fatalf("last remaining tab should have no close button after settle, got %d", got)
	}
}

//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func TestE2EBrowserTabOnboardingSearchAndPathBar(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "alpha.go"), []byte("package alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "notes.md"), []byte("# notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	wait := func() {
		t.Helper()
		for i := 0; i < 4; i++ {
			tt.Frame()
			tt.Advance(40 * time.Millisecond)
		}
		tt.Frame()
	}
	tt.Frame()

	addBtn, ok := tt.AccessByRole(ui.RoleButton, "New Tab")
	if !ok {
		t.Fatalf("sidebar new tab button missing: %v", tt.Texts())
	}
	tt.ClickAt(addBtn.Bounds.X+addBtn.Bounds.W/2, addBtn.Bounds.Y+addBtn.Bounds.H/2)
	wait()
	for _, want := range []string{"Favorites", "Recently Added", "Locations & Devices", "Select a file to preview"} {
		if !tt.HasText(want) {
			t.Fatalf("Onboarding missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Inline Onboarding search finds files and Enter opens the hit in this tab.
	tt.Type("alpha")
	wait()
	if !tt.HasText("Folders") && !tt.HasText("Files") {
		t.Fatalf("expected Onboarding search result sections; texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	wait()
	if tt.HasText("Recently Added") {
		t.Fatal("expected search submit to leave Onboarding")
	}
	if !tt.HasText("alpha.go") {
		t.Fatalf("expected alpha.go in directory after search open; texts=%v", tt.Texts())
	}

	// Breadcrumb editing via Cmd+L navigates to a real path typed by the user.
	tt.Key(ui.Cmd, ui.KeyL)
	tt.Frame()
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("expected Cmd+L to focus the editable path input")
	}
	tt.Type(docs)
	tt.Key(0, ui.KeyEnter)
	wait()
	if !tt.HasText("notes.md") {
		t.Fatalf("expected path navigation to docs/notes.md; texts=%v", tt.Texts())
	}

	// Closing the last remaining tab resets it to Onboarding rather than closing.
	tt.Key(ui.Cmd, ui.KeyW)
	wait()
	tt.Key(ui.Cmd, ui.KeyW)
	wait()
	if !tt.HasText("Recently Added") || !tt.HasText("Favorites") {
		t.Fatalf("expected closing last tab to show Onboarding; texts=%v", tt.Texts())
	}
}

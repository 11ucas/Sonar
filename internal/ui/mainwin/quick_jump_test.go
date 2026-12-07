package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/search"
	"github.com/egoist/mygo/ui"
)

func TestQuickJumpScopeTabAndCopy(t *testing.T) {
	app, dir, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatal("expected Quick Jump to open")
	}

	tt.Type("a")
	tt.Frame()
	if app.quickScanDir != "" {
		t.Fatalf("expected global search by default, got %q", app.quickScanDir)
	}
	if !tt.HasText(app.t("quick.tab_scope_subdir")) {
		t.Fatal("expected the subdirectory Tab hint")
	}
	if !tt.HasText(app.tf("quick.hits", len(app.quickHits))) {
		t.Fatal("expected the result count to remain visible")
	}
	for _, old := range []string{
		"BEST MATCHES · FRECENCY",
		"Some results may be missing. Narrow the search to try again.",
		"Search this folder and subfolders",
	} {
		if tt.HasText(old) {
			t.Fatalf("retired Quick Jump copy is still visible: %q", old)
		}
	}

	app.quickStatus = search.Partial
	tt.Frame()
	if tt.HasText("Some results may be missing. Narrow the search to try again.") {
		t.Fatal("partial search status must not render warning copy")
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if app.quickScanDir != dir {
		t.Fatalf("expected Tab to search %q, got %q", dir, app.quickScanDir)
	}
	if !tt.HasText(app.t("quick.tab_scope_global")) {
		t.Fatal("expected the global Tab hint after switching scope")
	}

	tt.Type("b")
	tt.Frame()
	if app.quickScanDir != dir {
		t.Fatalf("typing reset the directory scope to %q", app.quickScanDir)
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if app.quickScanDir != "" {
		t.Fatalf("expected Tab to return to global search, got %q", app.quickScanDir)
	}
	if !tt.HasText(app.t("quick.tab_scope_subdir")) {
		t.Fatal("expected the subdirectory Tab hint after returning to global search")
	}
}

func TestQuickJumpScopeTabHiddenForNonDirectoryModes(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.quickOpen = true
	app.quickQuery = "#Work"
	app.quickPendingQ = "#Work"
	tt.Frame()

	if tt.HasText(app.t("quick.tab_scope_subdir")) || tt.HasText(app.t("quick.tab_scope_global")) {
		t.Fatal("tag searches must not show the directory scope Tab hint")
	}
	if app.quickScanDir != "" {
		t.Fatalf("tag searches must stay global, got scope %q", app.quickScanDir)
	}
}

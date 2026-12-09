package mainwin

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func waitGridCount(t *testing.T, app *App, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, ok := app.gridCounts.Lookup(path); ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("grid count for %q did not become available", path)
}

func TestGridBareIconMetadataAndSelection(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.MkdirAll(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(alpha, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	beta := filepath.Join(root, "beta.txt")
	if err := os.WriteFile(beta, make([]byte, 1536), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	app.SetViewMode(ViewGrid)
	app.syncDirSizeScopes()
	waitGridCount(t, app, alpha)

	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("2 items") {
		t.Fatalf("expected local folder count in grid, got %q", tt.Texts())
	}
	if !tt.HasText("1.5 KB") {
		t.Fatalf("expected file size in grid, got %q", tt.Texts())
	}

	tab := app.curTab()
	tab.clearSelection()
	tt.Frame()
	rest := cloneImage(tt.Image())
	app.selectPathInTab(tab, alpha)
	tt.Frame()
	if imagesEqual(rest, tt.Image()) {
		t.Fatal("expected selected grid tile to change appearance")
	}
	if !hasColorNear(tt.Image(), color.RGBA{R: 0x1e, G: 0x88, B: 0xff, A: 0xff}, 10) {
		t.Fatal("expected selected grid tile to use TechBlue filename highlight")
	}
}

func TestGridEntryMetaTextProviderScope(t *testing.T) {
	app := &App{}
	if got := app.gridEntryMetaText(provider.Entry{IsDir: true, HostID: "ssh", Path: "/remote/dir"}); got != "" {
		t.Fatalf("remote directory metadata = %q, want empty", got)
	}
	if got := app.gridEntryMetaText(provider.Entry{HostID: "ssh", Size: 1536}); got != "1.5 KB" {
		t.Fatalf("remote file metadata = %q, want 1.5 KB", got)
	}
}

func TestGridPermissionTagReplacesFolderCount(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(root, "secret")
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secret, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	tab := app.curTab()
	tab.ensureChildDirAccess()[cleanPathForHost(provider.LocalHostID, secret)] = &dirAccessIssue{Path: secret}
	app.SetViewMode(ViewGrid)
	app.syncDirSizeScopes()
	waitGridCount(t, app, secret)

	tt := ui.NewTester(app.View, 900, 600)
	tt.Frame()
	if !tt.HasText(app.t("dir_perm.tag_required")) {
		t.Fatalf("expected permission tag in grid metadata line, got %q", tt.Texts())
	}
	if tt.HasText("1 items") {
		t.Fatal("expected permission tag to replace the folder item count")
	}
}

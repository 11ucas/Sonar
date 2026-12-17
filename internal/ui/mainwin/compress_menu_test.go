package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/egoist/mygo/ui"
)

func TestContextMenuCompressFormatsSingleFolderMultiAndUndo(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "work")
	docsDir := filepath.Join(root, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	alphaPath := filepath.Join(root, "alpha.txt")
	betaPath := filepath.Join(docsDir, "beta.md")
	if err := os.WriteFile(alphaPath, []byte("alpha content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(betaPath, []byte("# beta"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _, _ := newTabMoveTestApp(t, root, i18n.LangZH)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Single file right-click -> "压缩至" -> "ZIP (.zip)"
	if err := tt.RightClick("alpha.txt"); err != nil {
		t.Fatalf("right click alpha.txt failed: %v", err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), "压缩至") {
		t.Fatalf("expected 压缩至 in context menu, got %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("压缩至", "ZIP (.zip)"); err != nil {
		t.Fatalf("choose 压缩至 -> ZIP (.zip) failed: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()

	zipOut := filepath.Join(root, "alpha.zip")
	if _, err := os.Stat(zipOut); err != nil {
		t.Fatalf("expected %q to be created: %v", zipOut, err)
	}
	if app.statusNote != app.tf("note.compressed", "alpha.zip") {
		t.Fatalf("unexpected statusNote %q, want %q", app.statusNote, app.tf("note.compressed", "alpha.zip"))
	}
	if listed, err := preview.InspectArchive(zipOut, "alpha.zip"); err != nil || listed.TotalFiles != 1 {
		t.Fatalf("unexpected zip inspect result: listed=%+v err=%v", listed, err)
	}

	// 2. Folder right-click in Tree View -> "压缩至" -> "TAR.GZ (.tar.gz)" puts docs.tar.gz in parent root, not inside docs/
	app.SetViewMode(ViewTree)
	tt.Frame()
	if err := tt.RightClick("docs"); err != nil {
		t.Fatalf("right click docs folder failed: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("压缩至", "TAR.GZ (.tar.gz)"); err != nil {
		t.Fatalf("choose 压缩至 -> TAR.GZ (.tar.gz) failed: %v", err)
	}
	tt.Frame()

	tarGzOut := filepath.Join(root, "docs.tar.gz")
	if _, err := os.Stat(tarGzOut); err != nil {
		t.Fatalf("expected %q in parent directory: %v", tarGzOut, err)
	}
	if _, err := os.Stat(filepath.Join(docsDir, "docs.tar.gz")); !os.IsNotExist(err) {
		t.Fatalf("archive must not be created inside target directory itself")
	}

	// 3. Multi-select right-click -> test TAR.ZST (.tar.zst)
	app.SetViewMode(ViewList)
	tt.Frame()
	tab := app.curTab()
	tab.SelectedIdx = 0
	tab.SelectedSet = map[string]bool{
		alphaPath: true,
		docsDir:   true,
	}
	tt.Frame()
	if err := tt.RightClick("alpha.txt"); err != nil {
		t.Fatalf("right click multi-select failed: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("压缩至", "TAR.ZST (.tar.zst)"); err != nil {
		t.Fatalf("choose multi-select 压缩至 -> TAR.ZST (.tar.zst) failed: %v", err)
	}
	tt.Frame()

	multiOut := filepath.Join(root, "归档.tar.zst")
	if _, err := os.Stat(multiOut); err != nil {
		t.Fatalf("expected multi-select archive %q: %v", multiOut, err)
	}
	listedMulti, err := preview.InspectArchive(multiOut, "归档.tar.zst")
	if err != nil || listedMulti.TotalFiles != 2 {
		t.Fatalf("expected 2 files in multi-select archive, got %+v err=%v", listedMulti, err)
	}

	// 4. Undo removes the last created archive
	if _, err := app.eng.FileOps.Undo(t.Context()); err != nil {
		t.Fatalf("Undo failed: %v", err)
	}
	app.reloadVisibleTabs()
	tt.Frame()
	if _, err := os.Stat(multiOut); !os.IsNotExist(err) {
		t.Fatalf("expected Undo to delete %q, err=%v", multiOut, err)
	}

	// 5. Verify all remaining supported formats are clickable from submenu
	for _, fmtInfo := range fileops.SupportedArchiveFormats() {
		if fmtInfo.Format == fileops.ArchiveFormatTar || fmtInfo.Format == fileops.ArchiveFormatTarXz {
			tab.SelectedIdx = 0
			tab.SelectedSet = map[string]bool{alphaPath: true}
			tt.Frame()
			if err := tt.RightClick("alpha.txt"); err != nil {
				t.Fatalf("right click for %s failed: %v", fmtInfo.Format, err)
			}
			tt.Frame()
			if err := tt.ChooseMenuItem("压缩至", fmtInfo.Label); err != nil {
				t.Fatalf("choose 压缩至 -> %s failed: %v", fmtInfo.Label, err)
			}
			tt.Frame()
			out := filepath.Join(root, "alpha"+fmtInfo.Ext)
			if _, err := os.Stat(out); err != nil {
				t.Fatalf("expected %q to be created: %v", out, err)
			}
		}
	}
}

func TestContextMenuCompressHiddenInReadOnlyAndTrashAndVisibleInEN(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "work")
	trashDir := filepath.Join(tmp, ".Trash")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	samplePath := filepath.Join(root, "sample.txt")
	trashedPath := filepath.Join(trashDir, "deleted.txt")
	if err := os.WriteFile(samplePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(trashedPath, []byte("gone"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, eng, _ := newTabMoveTestApp(t, root, i18n.LangEN)
	app.homeDir = tmp
	app.SetChromePlatform("darwin")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. English UI exposes "Compress to" -> "TAR.XZ (.tar.xz)"
	if err := tt.RightClick("sample.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), "Compress to") {
		t.Fatalf("expected 'Compress to' in EN context menu, got %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Compress to", "TAR.XZ (.tar.xz)"); err != nil {
		t.Fatalf("choose Compress to -> TAR.XZ (.tar.xz) failed: %v", err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(root, "sample.tar.xz")); err != nil {
		t.Fatalf("expected sample.tar.xz to exist: %v", err)
	}

	// 2. Read-only Recent view must NOT expose "Compress to"
	if eng.Recent != nil {
		_ = eng.Recent.RecordOpen(t.Context(), provider.LocalHostID, samplePath, time.Now().Add(-time.Minute))
	}
	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, true)
	tt.Frame()
	if err := tt.RightClick("sample.txt"); err != nil {
		t.Fatalf("right click recent item failed: %v", err)
	}
	tt.Frame()
	if menuHasLabel(tt.Menu(), "Compress to") {
		t.Fatalf("recent read-only menu must not expose Compress to, got %v", tt.Menu())
	}
	tt.CloseMenu()
	tt.Frame()

	// 3. Trash directory must NOT expose "Compress to"
	app.navigateTo(tab, provider.LocalHostID, trashDir, "")
	tt.Frame()
	if err := tt.RightClick("deleted.txt"); err != nil {
		t.Fatalf("right click trashed item failed: %v", err)
	}
	tt.Frame()
	if menuHasLabel(tt.Menu(), "Compress to") {
		t.Fatalf("trash menu must not expose Compress to, got %v", tt.Menu())
	}
	tt.CloseMenu()
	tt.Frame()
}

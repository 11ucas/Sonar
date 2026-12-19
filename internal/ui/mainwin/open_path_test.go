package mainwin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
)

func TestOpenLocalPathOpensFolderAndFileTabs(t *testing.T) {
	root := t.TempDir()
	start := filepath.Join(root, "start")
	folder := filepath.Join(root, "项目 文件夹")
	file := filepath.Join(folder, "说明 文档.txt")
	for _, dir := range []string{start, folder} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, []byte("hello sonar"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, start)
	defer app.Close()
	defer eng.Close()

	firstTab := app.curTab()
	app.OpenLocalPath(folder)
	folderTab := app.curTab()
	if folderTab == firstTab || folderTab.Dir != folder || len(folderTab.Filtered) == 0 {
		t.Fatalf("folder open tab = %p (first=%p) dir=%q entries=%d, want new tab in %s", folderTab, firstTab, folderTab.Dir, len(folderTab.Filtered), folder)
	}

	app.OpenLocalPath(file)
	fileTab := app.curTab()
	if fileTab == folderTab || fileTab.Dir != folder {
		t.Fatalf("file open tab = %p dir=%q, want new tab in %s", fileTab, fileTab.Dir, folder)
	}
	if !fileTab.ShowPreview {
		t.Fatal("expected external file open to open the preview pane")
	}
	if fileTab.SelectedIdx < 0 || fileTab.SelectedIdx >= len(fileTab.Filtered) {
		t.Fatalf("selected index %d out of range for %d entries", fileTab.SelectedIdx, len(fileTab.Filtered))
	}
	if got := fileTab.Filtered[fileTab.SelectedIdx].Path; got != file {
		t.Fatalf("selected path = %q, want %q", got, file)
	}
	if fileTab.PreviewRoot == nil || fileTab.PreviewRoot.totalTabCount() == 0 {
		t.Fatal("expected preview tab for externally opened file")
	}

	// Invalid paths are ignored and do not disturb the active tab.
	app.OpenLocalPath(filepath.Join(root, "missing", "nope.txt"))
	if app.curTab() != fileTab {
		t.Fatal("invalid path changed active tab")
	}
}

func TestFileWindowTargetInitialSelectionAndPreview(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "folder")
	file := filepath.Join(folder, "target file.txt")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("target"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := t.TempDir()
	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, start)
	defer app.Close()
	defer eng.Close()

	target := NewFileWindowTarget(provider.LocalHostID, file)
	if target.kind != windowTargetDirectory || target.dir != folder || target.selectFile != file || !target.previewFile {
		t.Fatalf("unexpected file window target: %+v", target)
	}

	win := NewAppForWindowTarget(eng, target)
	defer win.Close()
	tab := win.curTab()
	if tab.Dir != folder {
		t.Fatalf("sync file window dir = %q, want %q", tab.Dir, folder)
	}
	if tab.SelectedIdx < 0 || tab.SelectedIdx >= len(tab.Filtered) || tab.Filtered[tab.SelectedIdx].Path != file {
		t.Fatalf("sync file window selection = idx %d entries %d, want %s", tab.SelectedIdx, len(tab.Filtered), file)
	}
	if !tab.ShowPreview || tab.PreviewRoot == nil || tab.PreviewRoot.totalTabCount() == 0 {
		t.Fatal("sync file window should preview the target file")
	}

	deferred := NewAppForWindowTargetDeferred(eng, target)
	defer deferred.Close()
	dtab := deferred.curTab()
	if dtab.Dir != folder || !dtab.DirLoading {
		t.Fatalf("deferred file window dir = %q loading=%v", dtab.Dir, dtab.DirLoading)
	}
	if dtab.initialSelectFile != file || !dtab.ShowPreview {
		t.Fatalf("deferred file window initial selection = %q preview=%v", dtab.initialSelectFile, dtab.ShowPreview)
	}
}

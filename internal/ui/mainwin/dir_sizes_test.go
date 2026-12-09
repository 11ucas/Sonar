package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func waitForAppFolderSize(t *testing.T, app *App, path string) int64 {
	t.Helper()
	ent := provider.Entry{HostID: provider.LocalHostID, Path: path, IsDir: true}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if size, ok := app.entryDisplaySize(ent); ok {
			return size
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("folder size for %q did not become available", path)
	return 0
}

func TestFolderSizesRenderAndSort(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	small := filepath.Join(root, "a-small")
	large := filepath.Join(root, "z-large")
	if err := os.MkdirAll(small, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(large, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(small, "small.bin"), make([]byte, 1536), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(large, "large.bin"), make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())
	if got := waitForAppFolderSize(t, app, small); got != 1536 {
		t.Fatalf("small folder size = %d, want 1536", got)
	}
	if got := waitForAppFolderSize(t, app, large); got != 8192 {
		t.Fatalf("large folder size = %d, want 8192", got)
	}

	tab := app.curTab()
	tab.SortField = SortSize
	tab.SortDesc = true
	app.applyFilterAndSort(tab)
	smallIdx, largeIdx := -1, -1
	for i, ent := range tab.Filtered {
		switch ent.Path {
		case small:
			smallIdx = i
		case large:
			largeIdx = i
		}
	}
	if smallIdx < 0 || largeIdx < 0 || largeIdx > smallIdx {
		t.Fatalf("size sort did not place known folders by descending size: small=%d large=%d", smallIdx, largeIdx)
	}

	tt := ui.NewTester(app.View, 1320, 760)
	tt.Frame()
	if !tt.HasText("1.5 KB") || !tt.HasText("8.0 KB") {
		t.Fatalf("expected calculated folder sizes in the list; texts=%v", tt.Texts())
	}

	tab.SelectedSet = map[string]bool{large: true}
	tab.SelectedIdx = largeIdx
	tt.Frame()
	if !tt.HasText("· 8.0 KB") {
		t.Fatalf("expected selected folder size in the status bar; texts=%v", tt.Texts())
	}
}

func TestFolderSizeSortPlacesUnknownFoldersLast(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	known := filepath.Join(root, "folder1")
	waitForAppFolderSize(t, app, known)
	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Name: "unknown", Path: "/proc/self", IsDir: true},
		{HostID: provider.LocalHostID, Name: "known", Path: known, IsDir: true},
	}
	app.sortEntries(entries, SortSize, true)
	if entries[0].Path != known {
		t.Fatalf("unknown folder sorted before known folder: %+v", entries)
	}
}

func TestDisablingFolderSizesClearsValues(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	folder := filepath.Join(root, "folder1")
	waitForAppFolderSize(t, app, folder)
	app.SetAutoFolderSize(false)
	if app.AutoFolderSize() {
		t.Fatal("AutoFolderSize remained enabled")
	}
	if _, ok := app.entryDisplaySize(provider.Entry{HostID: provider.LocalHostID, Path: folder, IsDir: true}); ok {
		t.Fatal("folder size survived disabling the setting")
	}
}

func TestFolderSizeAppearsInPreviewMetadata(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	folder := filepath.Join(root, "folder1")
	if err := os.WriteFile(filepath.Join(folder, "payload.bin"), make([]byte, 1536), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())
	waitForAppFolderSize(t, app, folder)

	tab := app.curTab()
	for i, ent := range tab.Filtered {
		if ent.Path == folder {
			tab.SelectedIdx = i
			tab.SelectedSet = map[string]bool{folder: true}
			break
		}
	}
	app.setPreviewOpen(true)
	app.syncPreview()
	tt := ui.NewTester(app.View, 1320, 760)
	tt.Frame()
	count := 0
	for _, text := range tt.Texts() {
		if text == "1.5 KB" {
			count++
		}
	}
	if count < 2 {
		t.Fatalf("expected folder size in both list and preview metadata, found %d; texts=%v", count, tt.Texts())
	}
}

func TestRemoteDirectorySizeRemainsUnavailable(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	ent := provider.Entry{HostID: "ssh-prod", Path: "/srv/data", IsDir: true}
	if _, ok := app.entryDisplaySize(ent); ok {
		t.Fatal("remote directory unexpectedly exposed a local folder size")
	}
	if got := app.entryDisplaySizeText(ent); got != "--" {
		t.Fatalf("remote directory size text = %q, want --", got)
	}
}

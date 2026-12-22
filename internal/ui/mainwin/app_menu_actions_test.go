package mainwin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
)

func TestMenuStateAndActions(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, dir)
	t.Cleanup(app.Close)

	changed := 0
	app.SetOnMenuStateChanged(func() { changed++ })

	tab := app.curTab()
	tab.Dir = dir
	tab.Entries = []provider.Entry{
		{HostID: provider.LocalHostID, Path: sub, Name: "sub", IsDir: true},
		{HostID: provider.LocalHostID, Path: file, Name: "note.txt", IsDir: false},
	}
	tab.Filtered = append([]provider.Entry(nil), tab.Entries...)
	tab.deselectAll()
	tab.BackStack = nil
	tab.ForwardStack = nil

	s := app.MenuState()
	if !s.HasWindow || s.IsImageEditor {
		t.Fatalf("expected active file window state, got %+v", s)
	}
	if !s.CanCreateInDir || !s.CanGoParent || !s.CanFind {
		t.Fatalf("expected directory capabilities enabled, got %+v", s)
	}
	if s.CanGoBack || s.CanGoForward {
		t.Fatalf("expected empty history disabled, got back=%v forward=%v", s.CanGoBack, s.CanGoForward)
	}
	if s.HasSelection || s.CanRename || s.CanTrash || s.CanOpenNewTab || s.CanOpenNewWindow {
		t.Fatalf("expected selection actions disabled when nothing selected, got %+v", s)
	}

	// Select directory entry.
	tab.SelectedIdx = 0
	tab.SelectedSet = map[string]bool{sub: true}
	s = app.MenuState()
	if !s.HasSelection || !s.SelectedIsDir || !s.CanRename || !s.CanTrash || !s.CanOpenNewTab || !s.CanOpenNewWindow {
		t.Fatalf("expected directory selection actions enabled, got %+v", s)
	}

	// Change history & view & sort & sidebar & hidden files.
	tab.BackStack = []string{filepath.Dir(dir)}
	app.SetViewMode(ViewGrid)
	app.SetSortField(SortSize)
	app.SetSortDesc(true)
	app.ToggleSidebar()
	app.ToggleHiddenFiles()

	s = app.MenuState()
	if !s.CanGoBack {
		t.Fatalf("expected CanGoBack true")
	}
	if s.ViewMode != ViewGrid {
		t.Fatalf("expected ViewGrid, got %v", s.ViewMode)
	}
	if s.SortField != SortSize || !s.SortDesc {
		t.Fatalf("expected SortSize desc, got field=%v desc=%v", s.SortField, s.SortDesc)
	}
	if s.ShowSidebar {
		t.Fatalf("expected sidebar toggled off")
	}
	if !s.ShowHidden {
		t.Fatalf("expected hidden files toggled on")
	}
	if changed == 0 {
		t.Fatalf("expected menu state change callback to fire")
	}

	// Category view disables creation and Date Added sort.
	tab.CategoryID = "recent"
	s = app.MenuState()
	if !s.IsCategoryView || s.CanCreateInDir || s.CanGoParent {
		t.Fatalf("expected category view restrictions, got %+v", s)
	}

	// Image editor window disables file-management items cleanly.
	app.editorActive = true
	s = app.MenuState()
	if !s.IsImageEditor || s.CanCreateInDir || s.CanRename || s.CanTrash {
		t.Fatalf("expected image editor state, got %+v", s)
	}
}

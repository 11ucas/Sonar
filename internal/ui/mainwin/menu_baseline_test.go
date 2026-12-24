package mainwin

import (
	"reflect"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
)

func TestMenuStateKeyGoldenAndFieldSensitive(t *testing.T) {
	const wantZeroKey = "false|false|false|0|0|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false|false"
	if got := (MenuState{}).Key(); got != wantZeroKey {
		t.Fatalf("zero MenuState.Key() = %q, want %q", got, wantZeroKey)
	}

	base := MenuState{
		HasWindow:        true,
		IsImageEditor:    false,
		IsSpaceWindow:    false,
		ViewMode:         ViewTree,
		SortField:        SortSize,
		SortDesc:         true,
		ShowSidebar:      true,
		ShowPreview:      true,
		ShowHidden:       true,
		CanGoBack:        true,
		CanGoForward:     false,
		CanGoParent:      true,
		CanCreateInDir:   true,
		CanFind:          true,
		CanRename:        true,
		CanTrash:         true,
		CanOpenNewTab:    true,
		CanOpenNewWindow: true,
		CanSplitDir:      true,
		IsCategoryView:   false,
		IsGallery:        true,
		IsGitProject:     false,
		HasSelection:     true,
		SelectedIsDir:    true,
		SelectedInSpace:  false,
		InTrashView:      false,
		TrashHasItems:    true,
		HasPreviewTab:    true,
		HasDesktop:       true,
		HasDocuments:     true,
		HasDownloads:     true,
		HasApplications:  true,
	}
	const wantBaseKey = "true|false|false|2|1|true|true|true|true|true|false|true|true|true|true|true|true|true|true|false|true|false|true|true|false|false|true|true|true|true|true|true"
	if got := base.Key(); got != wantBaseKey {
		t.Fatalf("fixture MenuState.Key() = %q, want %q", got, wantBaseKey)
	}
	if base.Key() != base.Key() {
		t.Fatal("MenuState.Key() must be deterministic")
	}

	// Every exported MenuState field must participate in Key so native menu
	// rebuilds never miss a checkmark/disabled-state change.
	typ := reflect.TypeOf(base)
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		clone := base
		fv := reflect.ValueOf(&clone).Elem().Field(i)
		switch fv.Kind() {
		case reflect.Bool:
			fv.SetBool(!fv.Bool())
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			fv.SetInt(fv.Int() + 1)
		default:
			t.Fatalf("unsupported MenuState field %s kind %s; extend baseline mutation", field.Name, fv.Kind())
		}
		if clone.Key() == wantBaseKey {
			t.Errorf("MenuState field %s does not affect Key()", field.Name)
		}
	}
}

func findMenuEntry(t *testing.T, tab *Tab, name string) provider.Entry {
	t.Helper()
	for _, ent := range tab.Filtered {
		if ent.Name == name {
			return ent
		}
	}
	t.Fatalf("entry %q not found in filtered entries", name)
	return provider.Entry{}
}

func TestMenuStateSelectionTrashSpaceGalleryAndNotify(t *testing.T) {
	var nilApp *App
	if got := nilApp.MenuState(); got != (MenuState{}) {
		t.Fatalf("nil App MenuState = %+v, want zero", got)
	}
	nilApp.notifyMenuStateIfChanged()

	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	tab := app.curTab()

	s := app.MenuState()
	if !s.HasWindow || s.IsImageEditor || s.IsCategoryView || s.InTrashView ||
		s.HasSelection || s.CanRename || s.CanTrash ||
		!s.CanCreateInDir || !s.CanGoParent || !s.CanFind || !s.CanSplitDir ||
		s.IsGallery || s.IsGitProject || s.HasPreviewTab {
		t.Fatalf("unexpected initial MenuState: %+v", s)
	}

	// notifyMenuStateIfChanged deduplicates by canonical key.
	changed := 0
	app.SetOnMenuStateChanged(func() { changed++ })
	app.notifyMenuStateIfChanged()
	app.notifyMenuStateIfChanged()
	if changed != 1 {
		t.Fatalf("unchanged notify calls = %d, want 1", changed)
	}
	oldSidebar := app.showSidebar
	app.showSidebar = !oldSidebar
	app.notifyMenuStateIfChanged()
	if changed != 2 {
		t.Fatalf("sidebar change notify calls = %d, want 2", changed)
	}
	app.showSidebar = oldSidebar
	app.notifyMenuStateIfChanged()
	if changed != 3 {
		t.Fatalf("sidebar restore notify calls = %d, want 3", changed)
	}

	// Single file selection.
	fileEnt := findMenuEntry(t, tab, "a.go")
	fileIdx := -1
	dirIdx := -1
	for i, ent := range tab.Filtered {
		if ent.Name == "a.go" {
			fileIdx = i
		}
		if ent.IsDir {
			dirIdx = i
		}
	}
	if fileIdx < 0 || dirIdx < 0 {
		t.Fatalf("expected fixture file and directory, filtered=%+v", tab.Filtered)
	}
	tab.deselectAll()
	tab.SelectedSet = nil
	tab.SelectedIdx = fileIdx
	s = app.MenuState()
	if !s.HasSelection || s.SelectedIsDir || !s.CanRename || !s.CanTrash ||
		!s.CanOpenNewTab || s.CanOpenNewWindow {
		t.Fatalf("file selection state = %+v", s)
	}

	// Single directory selection enables Open in New Window.
	tab.SelectedIdx = dirIdx
	s = app.MenuState()
	if !s.HasSelection || !s.SelectedIsDir || !s.CanRename || !s.CanOpenNewWindow {
		t.Fatalf("directory selection state = %+v", s)
	}

	// Multi-selection allows trash but disables single-item actions.
	tab.SelectedSet = map[string]bool{
		fileEnt.Path:              true,
		tab.Filtered[dirIdx].Path: true,
	}
	s = app.MenuState()
	if !s.HasSelection || s.CanRename || !s.CanTrash || s.CanOpenNewTab || s.CanOpenNewWindow {
		t.Fatalf("multi-selection state = %+v", s)
	}
	tab.deselectAll()

	// Selected entry already present in Sonar Space flips the add/remove label state.
	spacePath := tab.Filtered[fileIdx].Path
	tab.SelectedIdx = fileIdx
	tab.spaceItemByEntry = map[string]spacepkg.Item{
		spaceEntryKey(tab.HostID, spacePath): {},
	}
	s = app.MenuState()
	if !s.HasSelection || !s.SelectedInSpace || !s.CanRename {
		t.Fatalf("staged directory selection state = %+v", s)
	}
	tab.spaceItemByEntry = nil

	// Sonar Space view disables rename/trash and always reports SelectedInSpace.
	origCat := tab.CategoryID
	tab.CategoryID = spaceCategoryID
	s = app.MenuState()
	if !s.IsCategoryView || !s.SelectedInSpace || s.CanRename || s.CanTrash ||
		s.CanCreateInDir || s.CanGoParent {
		t.Fatalf("space view state = %+v", s)
	}
	tab.CategoryID = origCat

	// Trash view disables rename/trash/create and exposes empty-trash capability.
	origDir := tab.Dir
	origTrash := tab.TrashView
	origMacHasItems := app.macTrashHasItems
	app.macTrashHasItems = false
	app.homeDir = tmp
	tab.TrashView = true
	tab.Dir = app.trashDir()
	if tab.Dir == "" {
		// Platforms without a filesystem Trash path still render the in-app
		// Recycle Bin view via Tab.TrashView.
		tab.Dir = tmp
	}
	s = app.MenuState()
	if !s.InTrashView || !s.TrashHasItems || s.CanRename || s.CanTrash ||
		s.CanCreateInDir || s.CanGoParent {
		t.Fatalf("trash view state = %+v", s)
	}
	origEntries := tab.Entries
	tab.Entries = nil
	s = app.MenuState()
	if s.TrashHasItems {
		t.Fatalf("empty trash view should report TrashHasItems=false: %+v", s)
	}
	app.macTrashHasItems = true
	s = app.MenuState()
	if !s.TrashHasItems {
		t.Fatalf("mac trash pending items should report TrashHasItems=true: %+v", s)
	}
	app.macTrashHasItems = origMacHasItems
	tab.Entries = origEntries
	tab.TrashView = origTrash
	tab.Dir = origDir

	// Gallery view mode is reflected only when the tab is eligible.
	origView := tab.ViewMode
	tab.SelectedIdx = fileIdx
	tab.ViewMode = ViewGallery
	s = app.MenuState()
	if !s.IsGallery || s.ViewMode != ViewGallery {
		t.Fatalf("gallery state = %+v", s)
	}
	tab.CategoryID = recentCategoryID
	s = app.MenuState()
	if s.IsGallery || s.ViewMode == ViewGallery {
		t.Fatalf("category view must not be gallery: %+v", s)
	}
	tab.CategoryID = ""
	tab.ViewMode = origView

	// Git Project mode forces tree mode and hides creation/parent actions.
	origGitAuto := app.eng.Config.GitAutoTree
	origRepo := tab.IsGitRepo
	app.eng.Config.GitAutoTree = true
	tab.IsGitRepo = true
	s = app.MenuState()
	if !s.IsGitProject || s.ViewMode != ViewTree || !s.ShowHidden || s.CanCreateInDir {
		t.Fatalf("git project state = %+v", s)
	}
	tab.IsGitRepo = origRepo
	app.eng.Config.GitAutoTree = origGitAuto
}

func TestMenuStateActionGuardsAndSortCanonicalization(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	tab := app.curTab()

	app.SetSortField(SortSize)
	if tab.SortField != SortSize || tab.SortDesc {
		t.Fatalf("SetSortField(SortSize) = %v/%v, want Size/asc", tab.SortField, tab.SortDesc)
	}
	app.SetSortDesc(true)
	if tab.SortField != SortSize || !tab.SortDesc {
		t.Fatalf("SetSortDesc(true) = %v/%v, want Size/desc", tab.SortField, tab.SortDesc)
	}

	// Category views never sort by Added; folderSortForTab reports canonical Name.
	tab.CategoryID = recentCategoryID
	tab.SortField = SortName
	tab.SortDesc = false
	app.SetSortField(SortAdded)
	if tab.SortField != SortName {
		t.Fatalf("category SetSortField(SortAdded) changed field to %v", tab.SortField)
	}
	tab.SortField = SortAdded
	tab.SortDesc = true
	if field, desc := app.folderSortForTab(tab); field != SortName || desc {
		t.Fatalf("folderSortForTab category Added = %v/%v, want Name/asc", field, desc)
	}
	app.SetSortDesc(false)
	if tab.SortField != SortAdded || !tab.SortDesc {
		t.Fatalf("category SetSortDesc should stay no-op, got %v/%v", tab.SortField, tab.SortDesc)
	}
	if field, desc := app.folderSort(true); field != SortName || desc {
		t.Fatalf("folderSort(true) category Added = %v/%v, want Name/asc", field, desc)
	}

	// Git Project mode blocks preview toggling.
	tab.CategoryID = ""
	tab.SortField = SortName
	tab.SortDesc = false
	origGitAuto := app.eng.Config.GitAutoTree
	origRepo := tab.IsGitRepo
	app.eng.Config.GitAutoTree = true
	tab.IsGitRepo = true
	previewBefore := tab.ShowPreview
	app.TogglePreview()
	if tab.ShowPreview != previewBefore {
		t.Fatalf("TogglePreview changed preview in git project mode")
	}
	tab.IsGitRepo = origRepo
	app.eng.Config.GitAutoTree = origGitAuto

	// Image-editor mode guards destructive/file-management menu actions.
	app.editorActive = true
	beforeField, beforeDesc, beforeHidden := tab.SortField, tab.SortDesc, tab.ShowHidden
	beforeBack, beforeForward := len(tab.BackStack), len(tab.ForwardStack)
	app.SetSortField(SortModified)
	app.SetSortDesc(!beforeDesc)
	app.ToggleHiddenFiles()
	app.GoBack()
	app.GoForward()
	if tab.SortField != beforeField || tab.SortDesc != beforeDesc || tab.ShowHidden != beforeHidden ||
		len(tab.BackStack) != beforeBack || len(tab.ForwardStack) != beforeForward {
		t.Fatalf("image editor guards mutated tab state: field=%v desc=%v hidden=%v",
			tab.SortField, tab.SortDesc, tab.ShowHidden)
	}
}

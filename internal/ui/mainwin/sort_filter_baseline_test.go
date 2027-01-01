package mainwin

import (
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func joinedEntryNames(entries []provider.Entry) string {
	names := make([]string, len(entries))
	for i, ent := range entries {
		names[i] = ent.Name
	}
	return strings.Join(names, ",")
}

func TestSortEntriesGoldenOrdering(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	base := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	entries := []provider.Entry{
		{Name: "Delta.txt", Path: "/d", Size: 50, ModTime: base.Add(3 * time.Hour), Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: base.Add(2 * time.Hour)})},
		{Name: "alpha.txt", Path: "/a", Size: 10, ModTime: base.Add(1 * time.Hour), Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: base.Add(3 * time.Hour)})},
		{Name: "Bravo.txt", Path: "/b", Size: 30, ModTime: base.Add(2 * time.Hour)},
		{Name: "charlie.txt", Path: "/c", Size: 20, ModTime: base.Add(1 * time.Hour), Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: base.Add(1 * time.Hour)})},
		{Name: "folder", Path: "/f", IsDir: true, Size: 999, ModTime: base.Add(9 * time.Hour), Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: base.Add(9 * time.Hour)})},
		{Name: "zeta.txt", Path: "/z", Size: 30, ModTime: base.Add(2 * time.Hour)},
	}

	cases := []struct {
		name  string
		field SortField
		desc  bool
		want  string
	}{
		{"name-asc", SortName, false, "folder,alpha.txt,Bravo.txt,charlie.txt,Delta.txt,zeta.txt"},
		{"name-desc", SortName, true, "folder,zeta.txt,Delta.txt,charlie.txt,Bravo.txt,alpha.txt"},
		{"size-asc", SortSize, false, "folder,alpha.txt,charlie.txt,Bravo.txt,zeta.txt,Delta.txt"},
		{"size-desc", SortSize, true, "folder,Delta.txt,zeta.txt,Bravo.txt,charlie.txt,alpha.txt"},
		{"modified-asc", SortModified, false, "folder,alpha.txt,charlie.txt,Bravo.txt,zeta.txt,Delta.txt"},
		{"modified-desc", SortModified, true, "folder,Delta.txt,zeta.txt,Bravo.txt,charlie.txt,alpha.txt"},
		{"added-asc", SortAdded, false, "folder,charlie.txt,Delta.txt,alpha.txt,Bravo.txt,zeta.txt"},
		{"added-desc", SortAdded, true, "folder,alpha.txt,Delta.txt,charlie.txt,Bravo.txt,zeta.txt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := append([]provider.Entry(nil), entries...)
			app.sortEntries(out, tc.field, tc.desc)
			if got := joinedEntryNames(out); got != tc.want {
				t.Fatalf("order = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestApplyFilterAndSortStateGolden(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	tab := app.curTab()
	tab.CategoryID = ""
	tab.ViewMode = ViewList
	tab.SortField = SortName
	tab.SortDesc = false
	tab.ShowHidden = false
	tab.ShowHiddenOverridden = false
	tab.FilterText = ""
	tab.deselectAll()
	tab.Entries = []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/b.txt", Name: "b.txt", Size: 2},
		{HostID: provider.LocalHostID, Path: tmp + "/Alpha", Name: "Alpha", IsDir: true},
		{HostID: provider.LocalHostID, Path: tmp + "/.secret", Name: ".secret", IsHidden: true},
		{HostID: provider.LocalHostID, Path: tmp + "/a.txt", Name: "a.txt", Size: 1},
		{HostID: provider.LocalHostID, Path: tmp + "/zeta.txt", Name: "zeta.txt", Size: 3,
			NativeTags: []provider.NativeTag{{Name: "Project"}}},
	}

	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "Alpha,a.txt,b.txt,zeta.txt"; got != want {
		t.Fatalf("default filtered order = %s, want %s", got, want)
	}

	tab.ShowHidden = true
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "Alpha,.secret,a.txt,b.txt,zeta.txt"; got != want {
		t.Fatalf("show-hidden order = %s, want %s", got, want)
	}

	// A non-empty query overrides hidden-file visibility for matching entries.
	tab.ShowHidden = false
	tab.FilterText = "SECRET"
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), ".secret"; got != want {
		t.Fatalf("query hidden match = %s, want %s", got, want)
	}

	tab.FilterText = "TXT"
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "a.txt,b.txt,zeta.txt"; got != want {
		t.Fatalf("case-insensitive filter = %s, want %s", got, want)
	}

	// Filter also matches native tags.
	tab.FilterText = "project"
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "zeta.txt"; got != want {
		t.Fatalf("tag filter = %s, want %s", got, want)
	}

	// Selection clamps on shrink and clears on empty results.
	tab.FilterText = ""
	app.applyFilterAndSort(tab)
	tab.SelectedIdx = len(tab.Filtered) - 1
	tab.AnchorIdx = tab.SelectedIdx
	tab.FilterText = "b.txt"
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "b.txt"; got != want {
		t.Fatalf("single-match filter = %s, want %s", got, want)
	}
	if tab.SelectedIdx != 0 {
		t.Fatalf("selection after filter shrink = %d, want 0", tab.SelectedIdx)
	}
	tab.FilterText = "no-such-entry"
	app.applyFilterAndSort(tab)
	if len(tab.Filtered) != 0 || tab.SelectedIdx != -1 || tab.AnchorIdx != -1 {
		t.Fatalf("empty filter state: len=%d idx=%d anchor=%d", len(tab.Filtered), tab.SelectedIdx, tab.AnchorIdx)
	}

	// Toggle sort transitions: first switch to Size defaults descending,
	// toggling again flips asc, switching to Name defaults ascending.
	tab.FilterText = ""
	tab.SortField = SortName
	tab.SortDesc = false
	app.toggleSortForTab(tab, SortSize)
	if tab.SortField != SortSize || !tab.SortDesc {
		t.Fatalf("toggle Size = %v/%v, want Size/desc", tab.SortField, tab.SortDesc)
	}
	app.toggleSortForTab(tab, SortSize)
	if tab.SortField != SortSize || tab.SortDesc {
		t.Fatalf("toggle Size again = %v/%v, want Size/asc", tab.SortField, tab.SortDesc)
	}
	app.toggleSortForTab(tab, SortName)
	if tab.SortField != SortName || tab.SortDesc {
		t.Fatalf("toggle Name = %v/%v, want Name/asc", tab.SortField, tab.SortDesc)
	}
}

func TestFolderSortAndViewModeConfigGolden(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	plain := &Tab{SortField: SortSize, SortDesc: true}
	if field, desc := app.folderSortForTab(plain); field != SortSize || !desc {
		t.Fatalf("folderSortForTab plain = %v/%v, want Size/desc", field, desc)
	}
	category := &Tab{CategoryID: recentCategoryID, SortField: SortAdded, SortDesc: true}
	if field, desc := app.folderSortForTab(category); field != SortName || desc {
		t.Fatalf("folderSortForTab category Added = %v/%v, want Name/asc", field, desc)
	}

	tab := app.curTab()
	origSort, origDesc, origCat := tab.SortField, tab.SortDesc, tab.CategoryID
	tab.SortField, tab.SortDesc, tab.CategoryID = SortAdded, true, "cat"
	if field, desc := app.folderSort(true); field != SortName || desc {
		t.Fatalf("folderSort(true) category Added = %v/%v, want Name/asc", field, desc)
	}
	if field, desc := app.folderSort(false); field != SortAdded || !desc {
		t.Fatalf("folderSort(false) category Added = %v/%v, want Added/desc", field, desc)
	}
	tab.SortField, tab.SortDesc, tab.CategoryID = origSort, origDesc, origCat

	modeCases := map[string]ViewMode{
		"":        ViewList,
		"list":    ViewList,
		" GRID ":  ViewGrid,
		"tree":    ViewTree,
		"gallery": ViewGallery,
		"unknown": ViewGrid,
		"Gallery": ViewGallery,
		"Tree	":   ViewTree,
	}
	for raw, want := range modeCases {
		fallback := ViewGrid
		switch raw {
		case "":
			continue
		}
		if got := viewModeFromConfig(raw, fallback); got != want {
			t.Errorf("viewModeFromConfig(%q) = %v, want %v", raw, got, want)
		}
	}
	for mode, want := range map[ViewMode]string{
		ViewList:    "list",
		ViewGrid:    "grid",
		ViewTree:    "tree",
		ViewGallery: "gallery",
	} {
		if got := viewModeToConfig(mode); got != want {
			t.Errorf("viewModeToConfig(%v) = %q, want %q", mode, got, want)
		}
	}
	if got := nonGalleryViewModeFromConfig("gallery", ViewTree); got != ViewList {
		t.Fatalf("nonGalleryViewModeFromConfig(gallery) = %v, want List", got)
	}
	if got := nonGalleryViewModeFromConfig("tree", ViewList); got != ViewTree {
		t.Fatalf("nonGalleryViewModeFromConfig(tree) = %v, want Tree", got)
	}

	// Category tabs cannot resolve to Tree; split panes and invalid contexts
	// demote Gallery to the remembered last non-gallery mode.
	if got := app.resolveViewModeForContext(&Tab{CategoryID: "cat"}, ViewTree); got != ViewList {
		t.Fatalf("category Tree resolution = %v, want List", got)
	}
	app.lastNonGalleryViewMode = ViewGrid
	if got := app.resolveViewModeForContext(&Tab{CategoryID: "cat"}, ViewGallery); got != ViewGrid {
		t.Fatalf("category Gallery fallback = %v, want Grid", got)
	}
	if app.galleryAllowedForTab(&Tab{CategoryID: recentCategoryID}) || app.galleryAllowedForTab(nil) {
		t.Fatal("virtual/category views must not allow gallery")
	}
	if !app.galleryAllowedForTab(&Tab{}) {
		t.Fatal("ordinary directory tab should allow gallery")
	}
}

func TestDirectorySearchPredicatesAndReset(t *testing.T) {
	supported := []*Tab{
		{},
		{CategoryID: recentCategoryID},
		{CategoryID: nativeTagCategoryID("work")},
		{CategoryID: appResourceCategoryID},
	}
	for _, tab := range supported {
		if !tab.supportsInlineSearch() {
			t.Errorf("tab %+v should support inline search", tab)
		}
	}
	for _, tab := range []*Tab{nil, {CategoryID: "other-category"}} {
		if tab.supportsInlineSearch() {
			t.Errorf("tab %+v should not support inline search", tab)
		}
	}

	tab := &Tab{SearchOpen: true, FilterText: "  "}
	if tab.inlineSearchActive() {
		t.Fatal("whitespace query must not count as active search")
	}
	tab.FilterText = "needle"
	if !tab.inlineSearchActive() || !tab.directorySearching() {
		t.Fatal("directory query should be active and searching")
	}
	recent := &Tab{CategoryID: recentCategoryID, SearchOpen: true, FilterText: "needle"}
	if !recent.inlineSearchActive() || recent.directorySearching() {
		t.Fatal("recent search active must not report directorySearching")
	}
	tab.SearchOpen = false
	if tab.inlineSearchActive() || tab.directorySearching() {
		t.Fatal("closed search must report inactive")
	}

	reset := &Tab{
		SearchOpen:     true,
		FilterText:     "needle",
		searchFocusReq: true,
		s3PageErr:      "page error",
		s3Next:         "token",
	}
	reset.resetDirectorySearch()
	if reset.SearchOpen || reset.FilterText != "" || reset.searchFocusReq || reset.s3PageErr != "" || reset.s3Next != "token" {
		t.Fatalf("resetDirectorySearch state = %+v", reset)
	}
}

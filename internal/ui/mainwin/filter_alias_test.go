package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func newFilterAliasTestTab(t *testing.T, app *App, entries []provider.Entry) *Tab {
	t.Helper()
	tab := app.curTab()
	tab.CategoryID = ""
	tab.ViewMode = ViewList
	tab.SortField = SortName
	tab.SortDesc = false
	tab.ShowHidden = true
	tab.ShowHiddenOverridden = false
	tab.FilterText = ""
	tab.galleryFilterActive = false
	tab.Entries = entries
	tab.Filtered = nil
	tab.SelectedIdx = -1
	tab.AnchorIdx = -1
	return tab
}

func TestApplyFilterAndSortDefaultAliasesEntries(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	sorted := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/alpha", Name: "alpha", IsDir: true},
		{HostID: provider.LocalHostID, Path: tmp + "/DirB", Name: "DirB", IsDir: true},
		{HostID: provider.LocalHostID, Path: tmp + "/a.txt", Name: "a.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/Bravo.txt", Name: "Bravo.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/Éclair.txt", Name: "Éclair.txt"},
	}
	tab := newFilterAliasTestTab(t, app, sorted)
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "alpha,DirB,a.txt,Bravo.txt,Éclair.txt"; got != want {
		t.Fatalf("default order = %s, want %s", got, want)
	}
	if len(tab.Filtered) == 0 || &tab.Filtered[0] != &tab.Entries[0] {
		t.Fatalf("default filter/sort should alias Entries backing array: entries=%p filtered=%p", &tab.Entries[0], &tab.Filtered[0])
	}
	if cap(tab.Filtered) != cap(tab.Entries) {
		t.Fatalf("alias capacity = %d, want %d", cap(tab.Filtered), cap(tab.Entries))
	}

	// Unsorted provider entries are sorted in place and shared, not copied.
	unsorted := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/zeta.txt", Name: "zeta.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/b.txt", Name: "b.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/Alpha", Name: "Alpha", IsDir: true},
		{HostID: provider.LocalHostID, Path: tmp + "/a.txt", Name: "a.txt"},
	}
	tab = newFilterAliasTestTab(t, app, unsorted)
	firstPtr := &tab.Entries[0]
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "Alpha,a.txt,b.txt,zeta.txt"; got != want {
		t.Fatalf("unsorted default order = %s, want %s", got, want)
	}
	if len(tab.Filtered) == 0 || &tab.Filtered[0] != &tab.Entries[0] {
		t.Fatalf("in-place default sort should keep Filtered aliased to Entries")
	}
	if &tab.Entries[0] != firstPtr {
		t.Fatalf("in-place default sort unexpectedly reallocated Entries")
	}
	if got, want := joinedEntryNames(tab.Entries), "Alpha,a.txt,b.txt,zeta.txt"; got != want {
		t.Fatalf("Entries order after in-place sort = %s, want %s", got, want)
	}
}

func TestApplyFilterAndSortFilteredPathsStayIndependent(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/b.txt", Name: "b.txt", Size: 2},
		{HostID: provider.LocalHostID, Path: tmp + "/Alpha", Name: "Alpha", IsDir: true, Size: 99},
		{HostID: provider.LocalHostID, Path: tmp + "/.secret", Name: ".secret", IsHidden: true, Size: 3},
		{HostID: provider.LocalHostID, Path: tmp + "/a.txt", Name: "a.txt", Size: 1},
	}

	// Hidden filtering needs a subset slice; showing hidden returns to the alias.
	tab := newFilterAliasTestTab(t, app, entries)
	tab.ShowHidden = false
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "Alpha,a.txt,b.txt"; got != want {
		t.Fatalf("hidden-filtered order = %s, want %s", got, want)
	}
	if &tab.Filtered[0] == &tab.Entries[0] {
		t.Fatalf("hidden-filtered view must not alias Entries")
	}
	if len(tab.Entries) != len(entries) {
		t.Fatalf("hidden filtering mutated Entries length = %d, want %d", len(tab.Entries), len(entries))
	}

	tab.ShowHidden = true
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "Alpha,.secret,a.txt,b.txt"; got != want {
		t.Fatalf("show-hidden order = %s, want %s", got, want)
	}
	if &tab.Filtered[0] != &tab.Entries[0] {
		t.Fatalf("show-hidden default view should alias Entries")
	}

	// Text filtering needs its own subset slice and never reorders Entries.
	tab.ShowHidden = false
	tab.FilterText = "TXT"
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "a.txt,b.txt"; got != want {
		t.Fatalf("query filter order = %s, want %s", got, want)
	}
	if &tab.Filtered[0] == &tab.Entries[0] {
		t.Fatalf("query filter must not alias Entries")
	}
	if got, want := joinedEntryNames(tab.Entries), "Alpha,.secret,a.txt,b.txt"; got != want {
		t.Fatalf("query filter reordered Entries: got %s, want %s", got, want)
	}

	// Non-default sorting keeps an independent filtered slice.
	tab.FilterText = ""
	tab.ShowHidden = true
	tab.SortField = SortSize
	tab.SortDesc = false
	app.applyFilterAndSort(tab)
	if got, want := joinedEntryNames(tab.Filtered), "Alpha,a.txt,b.txt,.secret"; got != want {
		t.Fatalf("size sort order = %s, want %s", got, want)
	}
	if &tab.Filtered[0] == &tab.Entries[0] {
		t.Fatalf("non-default sort must not alias Entries")
	}
	if got, want := joinedEntryNames(tab.Entries), "Alpha,.secret,a.txt,b.txt"; got != want {
		t.Fatalf("non-default sort reordered Entries: got %s, want %s", got, want)
	}
}

func TestApplyFilterAndSortAliasReflectsNativeTagUpdates(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/a.txt", Name: "a.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/b.txt", Name: "b.txt"},
	}
	tab := newFilterAliasTestTab(t, app, entries)
	app.applyFilterAndSort(tab)
	if &tab.Filtered[0] != &tab.Entries[0] {
		t.Fatalf("expected default view to alias Entries")
	}
	tab.Entries[0].NativeTags = []provider.NativeTag{{Name: "Work", Color: 2}}
	tab.Entries[0].NativeTagsKnown = true
	if got := tab.Filtered[0].NativeTags; len(got) != 1 || got[0].Name != "Work" {
		t.Fatalf("aliased Filtered did not reflect Entries NativeTags update: %+v", got)
	}

	// Async hydration updates Entries and re-applies filter/sort; the aliased
	// view sees the new tags immediately and the filtered view stays in sync.
	app.applyHydratedNativeTags(tab, provider.LocalHostID, map[string][]provider.NativeTag{
		tmp + "/b.txt": {{Name: "Hydrated", Color: 3}},
	})
	if got := tab.Filtered[1].NativeTags; len(got) != 1 || got[0].Name != "Hydrated" {
		t.Fatalf("hydrated tags missing from aliased Filtered: %+v", got)
	}

	tab.FilterText = "b.txt"
	app.applyFilterAndSort(tab)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "b.txt" {
		t.Fatalf("filtered view = %+v, want b.txt", tab.Filtered)
	}
	app.applyHydratedNativeTags(tab, provider.LocalHostID, map[string][]provider.NativeTag{
		tmp + "/b.txt": {{Name: "Second", Color: 4}},
	})
	if len(tab.Filtered) != 1 || len(tab.Filtered[0].NativeTags) != 1 || tab.Filtered[0].NativeTags[0].Name != "Second" {
		t.Fatalf("independent Filtered did not sync after hydration: %+v", tab.Filtered)
	}
}

func TestEntriesSortedDefaultNameZeroAlloc(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/alpha", Name: "alpha", IsDir: true},
		{HostID: provider.LocalHostID, Path: tmp + "/DirB", Name: "DirB", IsDir: true},
		{HostID: provider.LocalHostID, Path: tmp + "/a.txt", Name: "a.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/Bravo.txt", Name: "Bravo.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/Éclair.txt", Name: "Éclair.txt"},
	}
	if !app.entriesSortedDefaultName(entries) {
		t.Fatal("expected entries to be detected as sorted")
	}
	allocs := testing.AllocsPerRun(10, func() {
		if !app.entriesSortedDefaultName(entries) {
			t.Fatal("expected entries to stay sorted")
		}
	})
	if allocs != 0 {
		t.Fatalf("entriesSortedDefaultName allocs = %v, want 0", allocs)
	}

	unsorted := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/b.txt", Name: "b.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/Alpha", Name: "Alpha", IsDir: true},
	}
	if app.entriesSortedDefaultName(unsorted) {
		t.Fatal("unsorted entries (file before directory) reported as sorted")
	}
	caseUnsorted := []provider.Entry{
		{HostID: provider.LocalHostID, Path: tmp + "/Bravo.txt", Name: "Bravo.txt"},
		{HostID: provider.LocalHostID, Path: tmp + "/alpha.txt", Name: "alpha.txt"},
	}
	if app.entriesSortedDefaultName(caseUnsorted) {
		t.Fatal("case-insensitive unsorted entries reported as sorted")
	}
}

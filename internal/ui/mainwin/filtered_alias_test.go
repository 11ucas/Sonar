package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func newFilteredAliasApp() *App {
	return &App{
		chromePlatform: "darwin",
		tr:             i18n.New(i18n.LangEN),
		appNames:       newAppNameCache(defaultAppNameCacheCap, nil),
	}
}

func makeFilteredAliasEntries(n int) []provider.Entry {
	entries := make([]provider.Entry, 0, n)
	dirs := n / 20
	for i := 0; i < dirs; i++ {
		name := fmt.Sprintf("Dir_%05d", i)
		entries = append(entries, provider.Entry{
			HostID: provider.LocalHostID,
			Path:   "/bench/" + name,
			Name:   name,
			IsDir:  true,
			Size:   int64(4096 + i),
		})
	}
	for i := 0; i < n-dirs; i++ {
		name := fmt.Sprintf("File_%06d.txt", i)
		entries = append(entries, provider.Entry{
			HostID: provider.LocalHostID,
			Path:   "/bench/" + name,
			Name:   name,
			Size:   int64(i),
		})
	}
	return entries
}

func filteredAliasNames(entries []provider.Entry) []string {
	out := make([]string, len(entries))
	for i := range entries {
		out[i] = entries[i].Name
	}
	return out
}

func filteredAliasColumnNames(items []ColumnItem) []string {
	out := make([]string, len(items))
	for i := range items {
		out[i] = items[i].Name
	}
	return out
}

func treeRowEntryNames(rows []TreeRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Kind == TreeRowEntry {
			out = append(out, row.Entry.Name)
		}
	}
	return out
}

func sameEntryBacking(a, b []provider.Entry) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == 0 && len(b) == 0
	}
	return &a[0] == &b[0]
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestApplyFilterAndSortAliasesEntriesForDefaultUnfilteredView(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: "/root/Documents", Name: "Documents", IsDir: true},
		{HostID: provider.LocalHostID, Path: "/root/music", Name: "music", IsDir: true},
		{HostID: provider.LocalHostID, Path: "/root/Alpha.txt", Name: "Alpha.txt", Size: 10},
		{HostID: provider.LocalHostID, Path: "/root/beta.txt", Name: "beta.txt", Size: 20},
	}
	tab := &Tab{HostID: provider.LocalHostID, Entries: entries}
	app.applyFilterAndSort(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("default unfiltered view should alias Filtered to Entries")
	}
	want := []string{"Documents", "music", "Alpha.txt", "beta.txt"}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, want) {
		t.Fatalf("filtered order = %v, want %v", got, want)
	}
	if allocs := testing.AllocsPerRun(5, func() { app.applyFilterAndSort(tab) }); allocs != 0 {
		t.Fatalf("default apply allocated %.1f times, want 0", allocs)
	}

	unsorted := []provider.Entry{
		{HostID: provider.LocalHostID, Path: "/root/beta.txt", Name: "beta.txt"},
		{HostID: provider.LocalHostID, Path: "/root/Docs", Name: "Docs", IsDir: true},
		{HostID: provider.LocalHostID, Path: "/root/Alpha.txt", Name: "Alpha.txt"},
	}
	tab = &Tab{HostID: provider.LocalHostID, Entries: unsorted}
	app.applyFilterAndSort(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("sorting an unfiltered default view should keep Filtered aliased to Entries")
	}
	want = []string{"Docs", "Alpha.txt", "beta.txt"}
	if got := filteredAliasNames(tab.Entries); !equalStringSlices(got, want) {
		t.Fatalf("sorted entries = %v, want %v", got, want)
	}
}

func TestApplyFilterAndSort100kDefaultReusesEntriesAndSkipsSort(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	entries := makeFilteredAliasEntries(100_000)
	tab := &Tab{HostID: provider.LocalHostID, Entries: entries}
	app.applyFilterAndSort(tab)
	if len(tab.Filtered) != 100_000 || !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("100k default view should reuse Entries backing array: entries=%d filtered=%d alias=%v",
			len(tab.Entries), len(tab.Filtered), sameEntryBacking(tab.Entries, tab.Filtered))
	}
	if tab.Filtered[0].Name != "Dir_00000" || tab.Filtered[len(tab.Filtered)-1].Name != "File_094999.txt" {
		t.Fatalf("unexpected 100k order: first=%q last=%q", tab.Filtered[0].Name, tab.Filtered[len(tab.Filtered)-1].Name)
	}
	if allocs := testing.AllocsPerRun(3, func() { app.applyFilterAndSort(tab) }); allocs != 0 {
		t.Fatalf("already-sorted 100k default view allocated %.1f times, want 0", allocs)
	}
	entrySize := unsafe.Sizeof(provider.Entry{})
	t.Logf("provider.Entry=%d bytes; sharing one 100k backing array avoids %.2f MiB permanent storage",
		entrySize, float64(entrySize)*100_000/(1024*1024))
}

func TestApplyFilterAndSortAllocatesOnlyForActiveTransforms(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: "/root/Docs", Name: "Docs", IsDir: true, Size: 10},
		{HostID: provider.LocalHostID, Path: "/root/Music", Name: "Music", IsDir: true, Size: 20},
		{HostID: provider.LocalHostID, Path: "/root/.hidden.txt", Name: ".hidden.txt", IsHidden: true, Size: 5},
		{HostID: provider.LocalHostID, Path: "/root/Alpha.txt", Name: "Alpha.txt", Size: 100},
		{HostID: provider.LocalHostID, Path: "/root/beta.txt", Name: "beta.txt", Size: 50},
	}
	originalOrder := filteredAliasNames(entries)
	tab := &Tab{HostID: provider.LocalHostID, Entries: entries}

	// Hidden files are excluded by default, so a separate visible slice is required.
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("filtering hidden files must not alias Filtered to Entries")
	}
	if want := []string{"Docs", "Music", "Alpha.txt", "beta.txt"}; !equalStringSlices(filteredAliasNames(tab.Filtered), want) {
		t.Fatalf("hidden-filtered names = %v, want %v", filteredAliasNames(tab.Filtered), want)
	}
	if !equalStringSlices(filteredAliasNames(tab.Entries), originalOrder) {
		t.Fatalf("hidden filtering mutated Entries: %v", filteredAliasNames(tab.Entries))
	}

	// Text search always owns a filtered slice, and still matches hidden files.
	tab.FilterText = "hidden"
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("active search must not alias Filtered to Entries")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{".hidden.txt"}) {
		t.Fatalf("hidden search names = %v", got)
	}
	tab.FilterText = "ALPHA"
	app.applyFilterAndSort(tab)
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Alpha.txt"}) {
		t.Fatalf("case-insensitive search names = %v", got)
	}

	// Showing hidden files with the default sort restores the alias.
	tab.FilterText = ""
	tab.ShowHidden = true
	app.applyFilterAndSort(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("showing hidden files with default sort should alias Filtered to Entries")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Docs", "Music", ".hidden.txt", "Alpha.txt", "beta.txt"}) {
		t.Fatalf("shown hidden order = %v", got)
	}

	// Descending name sort needs its own slice and leaves Entries untouched.
	tab.SortField = SortName
	tab.SortDesc = true
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("non-default name-desc sort must not alias Filtered to Entries")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Music", "Docs", "beta.txt", "Alpha.txt", ".hidden.txt"}) {
		t.Fatalf("name-desc order = %v", got)
	}
	if got := filteredAliasNames(tab.Entries); !equalStringSlices(got, []string{"Docs", "Music", ".hidden.txt", "Alpha.txt", "beta.txt"}) {
		t.Fatalf("name-desc mutated Entries: %v", got)
	}

	// Size-desc sort is also independent; directories stay first.
	tab.SortField = SortSize
	tab.SortDesc = true
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("size sorts must not alias Filtered to Entries")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Music", "Docs", "Alpha.txt", "beta.txt", ".hidden.txt"}) {
		t.Fatalf("size-desc order = %v", got)
	}

	// Switching back to the default name-ascending sort restores the alias.
	tab.SortField = SortName
	tab.SortDesc = false
	app.applyFilterAndSort(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("returning to default sort should restore the alias")
	}

	// Hiding entries while sorted non-default keeps the filtered order independent.
	tab.SortDesc = true
	tab.ShowHidden = false
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("hidden filtering with non-default sort must not alias Filtered to Entries")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Music", "Docs", "beta.txt", "Alpha.txt"}) {
		t.Fatalf("filtered name-desc order = %v", got)
	}
}

func TestApplyFilterAndSortSortsEntriesOnlyWhenNeededForHiddenToggle(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: "/root/b.txt", Name: "b.txt"},
		{HostID: provider.LocalHostID, Path: "/root/.secret", Name: ".secret", IsHidden: true},
		{HostID: provider.LocalHostID, Path: "/root/Docs", Name: "Docs", IsDir: true},
		{HostID: provider.LocalHostID, Path: "/root/A.txt", Name: "A.txt"},
	}
	tab := &Tab{HostID: provider.LocalHostID, Entries: entries}
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("hidden filtering must create a separate slice")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Docs", "A.txt", "b.txt"}) {
		t.Fatalf("hidden-filtered order = %v", got)
	}
	if got := filteredAliasNames(tab.Entries); !equalStringSlices(got, []string{"b.txt", ".secret", "Docs", "A.txt"}) {
		t.Fatalf("filtered view mutated Entries order: %v", got)
	}

	tab.ShowHidden = true
	app.applyFilterAndSort(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("showing hidden entries with default sort should alias Entries")
	}
	if got := filteredAliasNames(tab.Entries); !equalStringSlices(got, []string{"Docs", ".secret", "A.txt", "b.txt"}) {
		t.Fatalf("default sort should normalize Entries order, got %v", got)
	}
}

func TestApplyFilterAndSortSkipsSortForProviderSortedHiddenSubset(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	entries := []provider.Entry{
		{HostID: provider.LocalHostID, Path: "/root/Docs", Name: "Docs", IsDir: true},
		{HostID: provider.LocalHostID, Path: "/root/.first", Name: ".first", IsHidden: true},
		{HostID: provider.LocalHostID, Path: "/root/Alpha.txt", Name: "Alpha.txt"},
		{HostID: provider.LocalHostID, Path: "/root/beta.txt", Name: "beta.txt"},
	}
	tab := &Tab{HostID: provider.LocalHostID, Entries: entries}
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("hidden subset must not alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"Docs", "Alpha.txt", "beta.txt"}) {
		t.Fatalf("filtered order = %v", got)
	}
	// Sorting an already ordered visible subset should skip the sort entirely.
	filtered := app.filteredEntriesForTab(tab, "")
	if got := filteredAliasNames(filtered); !equalStringSlices(got, []string{"Docs", "Alpha.txt", "beta.txt"}) {
		t.Fatalf("filtered helper order = %v", got)
	}
	if allocs := testing.AllocsPerRun(3, func() { app.sortEntries(filtered, SortName, false) }); allocs != 0 {
		t.Fatalf("already ordered hidden subset sort allocated %.1f times, want 0", allocs)
	}
}

func TestCompareLowerTextMatchesStringsToLower(t *testing.T) {
	samples := []string{
		"", "a", "A", "z", "Z", "alpha.TXT", "Alpha.txt", "é", "É", "ß", "İ", "i",
		"Kelvin\u212a", "k", "文件.TXT", "文件.txt", "α", "Α", "ω", "Ω",
		"\xff", "a\xff", "\xffa", "A\xff",
	}
	sign := func(v int) int {
		if v < 0 {
			return -1
		}
		if v > 0 {
			return 1
		}
		return 0
	}
	for _, x := range samples {
		for _, y := range samples {
			got := sign(compareLowerText(x, y))
			want := sign(strings.Compare(strings.ToLower(x), strings.ToLower(y)))
			if got != want {
				t.Fatalf("compareLowerText(%q, %q) = %d, want %d", x, y, got, want)
			}
		}
	}
}

func legacySortEntriesForTest(app *App, out []provider.Entry, sortField SortField, sortDesc bool) {
	if len(out) <= 1 {
		return
	}
	type sortItem struct {
		entry     provider.Entry
		dispLower string
		rawLower  string
		size      int64
		sizeKnown bool
	}
	items := make([]sortItem, len(out))
	for i, e := range out {
		rawLower := strings.ToLower(e.Name)
		disp := app.entryDisplayName(e)
		dispLower := rawLower
		if disp != e.Name {
			dispLower = strings.ToLower(disp)
		}
		size := e.Size
		sizeKnown := true
		if sortField == SortSize && e.IsDir {
			size, sizeKnown = app.entryDisplaySize(e)
		}
		items[i] = sortItem{
			entry:     e,
			dispLower: dispLower,
			rawLower:  rawLower,
			size:      size,
			sizeKnown: sizeKnown,
		}
	}
	compareName := func(x, y sortItem) bool {
		if x.dispLower != y.dispLower {
			return x.dispLower < y.dispLower
		}
		return x.rawLower < y.rawLower
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].entry.IsDir != items[j].entry.IsDir {
			return items[i].entry.IsDir
		}
		var less bool
		switch sortField {
		case SortSize:
			if items[i].entry.IsDir && items[j].entry.IsDir && items[i].sizeKnown != items[j].sizeKnown {
				return items[i].sizeKnown
			}
			if items[i].size != items[j].size {
				less = items[i].size < items[j].size
			} else {
				less = compareName(items[i], items[j])
			}
		case SortAdded:
			x, y := items[i].entry.AddedTime(), items[j].entry.AddedTime()
			if x.IsZero() != y.IsZero() {
				return !x.IsZero()
			}
			if x.Equal(y) {
				return compareName(items[i], items[j])
			}
			if sortDesc {
				return x.After(y)
			}
			return x.Before(y)
		case SortModified:
			if !items[i].entry.ModTime.Equal(items[j].entry.ModTime) {
				less = items[i].entry.ModTime.Before(items[j].entry.ModTime)
			} else {
				less = compareName(items[i], items[j])
			}
		default:
			less = compareName(items[i], items[j])
		}
		if sortDesc {
			return !less
		}
		return less
	})
	for i := range items {
		out[i] = items[i].entry
	}
}

func TestSortEntriesMatchesLegacyOrder(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	t1 := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	t3 := t2.Add(time.Hour)
	base := []provider.Entry{
		{HostID: provider.LocalHostID, Path: "/root/zeta", Name: "zeta", IsDir: true, ModTime: t1},
		{HostID: provider.LocalHostID, Path: "/root/Alpha.txt", Name: "Alpha.txt", Size: 300, ModTime: t3},
		{HostID: provider.LocalHostID, Path: "/root/beta.txt", Name: "beta.txt", Size: 100, ModTime: t2, Extras: &provider.EntryExtras{AddedTime: t3}},
		{HostID: provider.LocalHostID, Path: "/root/gamma", Name: "gamma", IsDir: true, Size: 50, ModTime: t2, Extras: &provider.EntryExtras{AddedTime: t2}},
		{HostID: provider.LocalHostID, Path: "/root/delta.txt", Name: "delta.txt", Size: 300, ModTime: t2, Extras: &provider.EntryExtras{AddedTime: t1}},
		{HostID: provider.LocalHostID, Path: "/root/Epsilon.txt", Name: "Epsilon.txt", Size: 0, ModTime: t3, Extras: &provider.EntryExtras{AddedTime: t2}},
	}
	fields := []SortField{SortName, SortSize, SortModified, SortAdded}
	for _, field := range fields {
		for _, desc := range []bool{false, true} {
			got := append([]provider.Entry(nil), base...)
			want := append([]provider.Entry(nil), base...)
			app.sortEntries(got, field, desc)
			legacySortEntriesForTest(app, want, field, desc)
			if !equalStringSlices(filteredAliasNames(got), filteredAliasNames(want)) {
				t.Fatalf("field=%v desc=%v: got %v, want %v", field, desc, filteredAliasNames(got), filteredAliasNames(want))
			}
		}
	}
}

func TestDefaultNameSortedChecks(t *testing.T) {
	app := newFilteredAliasApp()
	defer app.appNames.Close()

	cases := []struct {
		name    string
		entries []provider.Entry
		want    bool
	}{
		{name: "empty", want: true},
		{name: "single", entries: []provider.Entry{{Name: "a"}}, want: true},
		{
			name: "dirs-first-case-insensitive",
			entries: []provider.Entry{
				{Name: "Docs", IsDir: true},
				{Name: "music", IsDir: true},
				{Name: "Alpha.txt"},
				{Name: "beta.txt"},
			},
			want: true,
		},
		{
			name:    "file-before-dir",
			entries: []provider.Entry{{Name: "Alpha.txt"}, {Name: "Docs", IsDir: true}},
			want:    false,
		},
		{
			name:    "dirs-out-of-order",
			entries: []provider.Entry{{Name: "music", IsDir: true}, {Name: "Docs", IsDir: true}},
			want:    false,
		},
		{
			name:    "files-out-of-order",
			entries: []provider.Entry{{Name: "Beta.txt"}, {Name: "alpha.txt"}},
			want:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.isDefaultNameSorted(tc.entries); got != tc.want {
				t.Fatalf("isDefaultNameSorted() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNativeTagHydrationKeepsEntriesAndFilteredInSync(t *testing.T) {
	app, eng, root, _ := newNativeTagUIApp(t)
	tab := app.curTab()
	if tab == nil || len(tab.Entries) != 3 {
		t.Fatalf("loaded entries = %+v, want alpha/beta/gamma", tab)
	}
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("initial default view should alias Filtered to Entries")
	}

	entryByPath := func(entries []provider.Entry, path string) (provider.Entry, bool) {
		for _, ent := range entries {
			if ent.Path == path {
				return ent, true
			}
		}
		return provider.Entry{}, false
	}

	gammaPath := filepath.Join(root, "gamma.txt")
	if err := eng.WriteNativeTags(context.Background(), provider.LocalHostID, gammaPath, []provider.NativeTag{{Name: "Work", Color: 4}}); err != nil {
		t.Fatal(err)
	}
	app.updateVisibleNativeTags(provider.LocalHostID, []string{gammaPath})
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("native tag backfill should keep the default view aliased")
	}
	gammaEntry, ok := entryByPath(tab.Entries, gammaPath)
	if !ok || len(gammaEntry.NativeTags) != 1 || gammaEntry.NativeTags[0].Name != "Work" || !gammaEntry.NativeTagsKnown {
		t.Fatalf("Entries missed hydrated tag: %+v", gammaEntry)
	}
	gammaFiltered, ok := entryByPath(tab.Filtered, gammaPath)
	if !ok || len(gammaFiltered.NativeTags) != 1 || gammaFiltered.NativeTags[0].Name != "Work" {
		t.Fatalf("Filtered missed hydrated tag through alias: %+v", gammaFiltered)
	}

	tab.FilterText = "work"
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("active tag search must not alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"alpha.txt", "beta.txt", "gamma.txt"}) {
		t.Fatalf("initial tag search = %v", got)
	}

	if err := eng.WriteNativeTags(context.Background(), provider.LocalHostID, gammaPath, []provider.NativeTag{{Name: "Latest", Color: 3}}); err != nil {
		t.Fatal(err)
	}
	app.updateVisibleNativeTags(provider.LocalHostID, []string{gammaPath})
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("backfilling tags during search must keep the filtered slice independent")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"alpha.txt", "beta.txt"}) {
		t.Fatalf("tag search after retagging = %v", got)
	}
	gammaEntry, ok = entryByPath(tab.Entries, gammaPath)
	if !ok || len(gammaEntry.NativeTags) != 1 || gammaEntry.NativeTags[0].Name != "Latest" {
		t.Fatalf("Entries did not receive updated tag: %+v", gammaEntry)
	}
	tab.FilterText = "latest"
	app.applyFilterAndSort(tab)
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"gamma.txt"}) {
		t.Fatalf("updated tag search = %v", got)
	}

	tab.FilterText = ""
	tab.SortField = SortName
	tab.SortDesc = true
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("name-desc sort must keep Filtered independent")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"gamma.txt", "beta.txt", "alpha.txt"}) {
		t.Fatalf("name-desc order = %v", got)
	}
	alphaPath := filepath.Join(root, "alpha.txt")
	if err := eng.WriteNativeTags(context.Background(), provider.LocalHostID, alphaPath, []provider.NativeTag{{Name: "Pinned", Color: 5}}); err != nil {
		t.Fatal(err)
	}
	app.updateVisibleNativeTags(provider.LocalHostID, []string{alphaPath})
	alphaFiltered, ok := entryByPath(tab.Filtered, alphaPath)
	if !ok || len(alphaFiltered.NativeTags) != 1 || alphaFiltered.NativeTags[0].Name != "Pinned" {
		t.Fatalf("sorted independent Filtered missed updated tags: %+v", alphaFiltered)
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"gamma.txt", "beta.txt", "alpha.txt"}) {
		t.Fatalf("tag backfill changed sort order: %v", got)
	}

	tab.SortField = SortName
	tab.SortDesc = false
	app.applyFilterAndSort(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("returning to the default sort after tag backfill should restore the alias")
	}
	alphaEntry, ok := entryByPath(tab.Entries, alphaPath)
	if !ok || len(alphaEntry.NativeTags) != 1 || alphaEntry.NativeTags[0].Name != "Pinned" {
		t.Fatalf("default view missed backfilled tag: %+v", alphaEntry)
	}
}

func TestFilteredAliasInTreeView(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(root, "docs", "inside.txt"),
		filepath.Join(root, "alpha.txt"),
		filepath.Join(root, ".secret"),
	} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, _ := newTestAppForTree(t, root)
	defer app.Close()
	tab := app.curTab()
	app.SetViewModeForTab(tab, ViewTree)
	if app.effectiveViewMode(tab) != ViewTree {
		t.Fatalf("view mode = %v, want tree", app.effectiveViewMode(tab))
	}

	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("tree root with concealed hidden file should not alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"docs", "alpha.txt"}) {
		t.Fatalf("tree filtered names = %v", got)
	}
	if got := treeRowEntryNames(tab.TreeRows); !equalStringSlices(got, []string{"docs", "alpha.txt"}) {
		t.Fatalf("tree rows = %v", got)
	}

	app.toggleTabShowHidden(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("showing hidden files in tree view should restore alias")
	}
	if got := treeRowEntryNames(tab.TreeRows); !equalStringSlices(got, []string{"docs", ".secret", "alpha.txt"}) {
		t.Fatalf("tree rows with hidden = %v", got)
	}

	app.toggleSortForTab(tab, SortName)
	if !tab.SortDesc || sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("descending tree sort should use independent Filtered: desc=%v alias=%v", tab.SortDesc, sameEntryBacking(tab.Entries, tab.Filtered))
	}
	if got := filteredAliasNames(tab.Entries); !equalStringSlices(got, []string{"docs", ".secret", "alpha.txt"}) {
		t.Fatalf("tree sort mutated Entries: %v", got)
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"docs", "alpha.txt", ".secret"}) {
		t.Fatalf("tree descending Filtered = %v", got)
	}
	if got := treeRowEntryNames(tab.TreeRows); !equalStringSlices(got, []string{"docs", "alpha.txt", ".secret"}) {
		t.Fatalf("tree descending rows = %v", got)
	}

	app.toggleSortForTab(tab, SortName)
	if tab.SortDesc || !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("default tree sort should restore alias: desc=%v alias=%v", tab.SortDesc, sameEntryBacking(tab.Entries, tab.Filtered))
	}
	if got := treeRowEntryNames(tab.TreeRows); !equalStringSlices(got, []string{"docs", ".secret", "alpha.txt"}) {
		t.Fatalf("tree ascending rows = %v", got)
	}
}

func TestFilteredAliasInGalleryView(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"alpha.txt", "beta.txt", ".secret"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	if !app.isGalleryActive(tab) {
		t.Fatalf("gallery should be active, mode=%v", app.effectiveViewMode(tab))
	}
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("gallery with concealed hidden file should not alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"alpha.txt", "beta.txt"}) {
		t.Fatalf("gallery initial names = %v", got)
	}

	betaPath := filepath.Join(root, "beta.txt")
	app.selectPathInTab(tab, betaPath)
	tab.SearchOpen = true
	tab.FilterText = "alpha"
	app.applyFilterAndSort(tab)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("gallery search must not alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"alpha.txt"}) {
		t.Fatalf("gallery search names = %v", got)
	}
	app.closeDirectorySearch(tab)
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"alpha.txt", "beta.txt"}) {
		t.Fatalf("gallery after clearing search = %v", got)
	}
	if ent, ok := app.selectedEntry(tab); !ok || ent.Path != betaPath {
		t.Fatalf("gallery selection after clearing search = %+v ok=%v, want beta", ent, ok)
	}

	app.toggleTabShowHidden(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("gallery with hidden files shown and default sort should alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{".secret", "alpha.txt", "beta.txt"}) {
		t.Fatalf("gallery with hidden shown = %v", got)
	}
	app.selectPathInTab(tab, betaPath)
	app.setSortForTab(tab, SortName, true)
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("gallery non-default sort must not alias")
	}
	if got := filteredAliasNames(tab.Filtered); !equalStringSlices(got, []string{"beta.txt", "alpha.txt", ".secret"}) {
		t.Fatalf("gallery descending names = %v", got)
	}
	if ent, ok := app.selectedEntry(tab); !ok || ent.Path != betaPath {
		t.Fatalf("gallery selection after sort = %+v ok=%v, want beta", ent, ok)
	}

	app.setSortForTab(tab, SortName, false)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("gallery returning to default sort should restore alias")
	}
	if ent, ok := app.selectedEntry(tab); !ok || ent.Path != betaPath {
		t.Fatalf("gallery selection after restoring sort = %+v ok=%v, want beta", ent, ok)
	}
}

func TestFilteredAliasWithMultiColumnView(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(docs, "sub.txt"),
		filepath.Join(docs, ".inner.txt"),
		filepath.Join(root, "alpha.txt"),
		filepath.Join(root, ".root.txt"),
	} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, _ := newTestAppForTree(t, root)
	defer app.Close()
	tab := app.curTab()
	if app.effectiveViewMode(tab) != ViewList {
		app.SetViewModeForTab(tab, ViewList)
	}
	var docsEntry provider.Entry
	for _, ent := range tab.Entries {
		if ent.Name == "docs" {
			docsEntry = ent
			break
		}
	}
	if docsEntry.Path == "" {
		t.Fatal("docs entry not loaded")
	}
	app.openMultiColumnForEntry(tab, docsEntry)
	if !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 1 {
		t.Fatalf("multi-column state active=%v columns=%d", tab.MultiCol.Active, len(tab.MultiCol.Columns))
	}
	if sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("root list with concealed hidden file should not alias")
	}
	if got := filteredAliasColumnNames(tab.MultiCol.Columns[0].Items); !equalStringSlices(got, []string{"sub.txt"}) {
		t.Fatalf("hidden column items = %v", got)
	}

	app.toggleTabShowHidden(tab)
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("showing hidden files should restore root alias")
	}
	if got := filteredAliasColumnNames(tab.MultiCol.Columns[0].Items); !equalStringSlices(got, []string{".inner.txt", "sub.txt"}) {
		t.Fatalf("shown column items = %v", got)
	}

	app.toggleSortForTab(tab, SortName)
	if !tab.SortDesc || sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("descending multi-column sort should keep root independent: desc=%v alias=%v", tab.SortDesc, sameEntryBacking(tab.Entries, tab.Filtered))
	}
	if got := filteredAliasNames(tab.Entries); !equalStringSlices(got, []string{"docs", ".root.txt", "alpha.txt"}) {
		t.Fatalf("multi-column sort mutated root Entries: %v", got)
	}
	if got := filteredAliasColumnNames(tab.MultiCol.Columns[0].Items); !equalStringSlices(got, []string{"sub.txt", ".inner.txt"}) {
		t.Fatalf("descending column items = %v", got)
	}

	app.toggleSortForTab(tab, SortName)
	if tab.SortDesc || !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("default multi-column sort should restore alias: desc=%v alias=%v", tab.SortDesc, sameEntryBacking(tab.Entries, tab.Filtered))
	}
	if got := filteredAliasColumnNames(tab.MultiCol.Columns[0].Items); !equalStringSlices(got, []string{".inner.txt", "sub.txt"}) {
		t.Fatalf("ascending column items = %v", got)
	}
}

func TestCategoryPaginationKeepsFilteredAliasedToEntries(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{dir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Registry.Register(newFakeNativeProvider(nil))

	now := time.Now().Unix()
	batch := make([]store.FileRecord, 0, 120)
	for i := 0; i < 120; i++ {
		name := fmt.Sprintf("mod_%03d.go", i)
		batch = append(batch, store.FileRecord{
			HostID:          string(provider.LocalHostID),
			Path:            filepath.Join(dir, name),
			ParentPath:      dir,
			Name:            name,
			Ext:             ".go",
			Size:            int64((i + 1) * 100),
			ModTimeNs:       int64(1700000000000000000 + int64(i)*10000),
			IndexedAt:       now,
			NativeTagsKnown: true,
			NativeTags:      []provider.NativeTag{{Name: "code", Color: 4}},
		})
	}
	if err := eng.Store.UpsertFiles(context.Background(), batch); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, dir)
	defer app.Close()
	app.refreshNativeTagSummaries(provider.LocalHostID)
	var codeTag store.NativeTagSummary
	for _, tag := range app.nativeTags {
		if tag.Key == "code" {
			codeTag = tag
			break
		}
	}
	if codeTag.Key == "" {
		t.Fatal("native tag summary not loaded")
	}
	tab := app.curTab()
	app.navigateNativeTag(tab, codeTag)
	if len(tab.Filtered) != categoryPageSize || !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("first category page should alias: entries=%d filtered=%d alias=%v",
			len(tab.Entries), len(tab.Filtered), sameEntryBacking(tab.Entries, tab.Filtered))
	}

	app.loadMoreCategoryEntries(tab)
	if len(tab.Filtered) != 120 || len(tab.Entries) != 120 {
		t.Fatalf("appended category page lengths: entries=%d filtered=%d, want 120", len(tab.Entries), len(tab.Filtered))
	}
	if !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatal("appending a category page must keep Filtered aliased to Entries")
	}

	app.toggleSortForTab(tab, SortSize)
	if len(tab.Filtered) != categoryPageSize || !sameEntryBacking(tab.Entries, tab.Filtered) {
		t.Fatalf("sorted category page should alias: filtered=%d alias=%v",
			len(tab.Filtered), sameEntryBacking(tab.Entries, tab.Filtered))
	}
}

package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func BenchmarkApplyFilterAndSortDefaultSorted100k(b *testing.B) {
	app := newFilteredAliasApp()
	b.Cleanup(app.appNames.Close)
	entries := makeFilteredAliasEntries(100_000)
	tab := &Tab{HostID: provider.LocalHostID, Entries: entries}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tab.Filtered = nil
		app.applyFilterAndSort(tab)
	}
}

func BenchmarkApplyFilterAndSortSizeDesc100k(b *testing.B) {
	app := newFilteredAliasApp()
	b.Cleanup(app.appNames.Close)
	entries := makeFilteredAliasEntries(100_000)
	tab := &Tab{
		HostID:    provider.LocalHostID,
		Entries:   entries,
		SortField: SortSize,
		SortDesc:  true,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tab.Filtered = nil
		app.applyFilterAndSort(tab)
	}
}

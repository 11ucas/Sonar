package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func TestListDirSortDirectoriesFirstCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"banana.txt", "Apple.txt", "cherry.txt", "Éclair.txt", "日本語.txt", "zebra.txt", "delta.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"Zoo", "alpha", "Beta", "Équipe"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"alpha", "Beta", "Zoo", "Équipe",
		"Apple.txt", "banana.txt", "cherry.txt", "delta.txt", "zebra.txt", "Éclair.txt", "日本語.txt",
	}
	if len(entries) != len(want) {
		t.Fatalf("entries=%d want %d", len(entries), len(want))
	}
	for i, name := range want {
		if entries[i].Name != name {
			t.Fatalf("entries[%d]=%q want %q (all=%v)", i, entries[i].Name, name, entryNames(entries))
		}
		wantDir := i < 4
		if entries[i].IsDir != wantDir {
			t.Fatalf("entries[%d] %q IsDir=%v want %v", i, name, entries[i].IsDir, wantDir)
		}
	}
}

func entryNames(entries []provider.Entry) []string {
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name
	}
	return names
}

func TestSortEntriesByDirAndNameMatchesReference(t *testing.T) {
	prefixes := []string{"Alpha", "beta", "Gamma", "delta", "Éclair", "日本語"}
	entries := make([]provider.Entry, 0, 120)
	for i := 0; i < 120; i++ {
		entries = append(entries, provider.Entry{
			Name:  fmt.Sprintf("%s_%03d", prefixes[i%len(prefixes)], i),
			IsDir: i%4 == 0,
		})
	}

	got := append([]provider.Entry(nil), entries...)
	sortEntriesByDirAndName(got)

	want := append([]provider.Entry(nil), entries...)
	sort.Slice(want, func(i, j int) bool {
		if want[i].IsDir != want[j].IsDir {
			return want[i].IsDir
		}
		return strings.ToLower(want[i].Name) < strings.ToLower(want[j].Name)
	})

	if len(got) != len(want) {
		t.Fatalf("len=%d want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].IsDir != want[i].IsDir {
			t.Fatalf("entries[%d]=(%q,%v) want (%q,%v)", i, got[i].Name, got[i].IsDir, want[i].Name, want[i].IsDir)
		}
	}
}

func TestSortEntriesByDirAndNameAllocatesLinearly(t *testing.T) {
	entries := make([]provider.Entry, 0, 100)
	for i := 0; i < 100; i++ {
		entries = append(entries, provider.Entry{
			Name:  fmt.Sprintf("FILE_%03d.TXT", i),
			IsDir: i%5 == 0,
		})
	}
	allocs := testing.AllocsPerRun(5, func() {
		got := append([]provider.Entry(nil), entries...)
		sortEntriesByDirAndName(got)
	})
	// One copy + one lower slice + one ToLower allocation per uppercase name,
	// rather than ToLower on every comparator call (O(n log n) allocations).
	if max := float64(3*len(entries) + 20); allocs > max {
		t.Fatalf("allocs=%.0f want <= %.0f (lowercase names should be precomputed)", allocs, max)
	}
}

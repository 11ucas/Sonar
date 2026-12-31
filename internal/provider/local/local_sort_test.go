package local

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func TestListDirSortsDirectoriesFirstCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"banana.txt", "Apple.txt", "cherry.txt", "Delta.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"zeta-dir", "Alpha-Dir", "beta-dir"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	entries, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Alpha-Dir", "beta-dir", "zeta-dir",
		"Apple.txt", "banana.txt", "cherry.txt", "Delta.txt",
	}
	if len(entries) != len(want) {
		t.Fatalf("entries=%d want %d", len(entries), len(want))
	}
	for i, name := range want {
		if entries[i].Name != name {
			t.Fatalf("entries[%d]=%q want %q (all=%v)", i, entries[i].Name, name, entryNames(entries))
		}
		wantDir := i < 3
		if entries[i].IsDir != wantDir {
			t.Fatalf("entries[%d] %q IsDir=%v want %v", i, name, entries[i].IsDir, wantDir)
		}
	}
}

func entryNames(entries []provider.Entry) []string {
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name
	}
	return names
}

func TestSortEntriesByDirAndNamePreservesEqualKeyOrder(t *testing.T) {
	entries := []provider.Entry{
		{Name: "Beta", Path: "dir-Beta", IsDir: true},
		{Name: "alpha", Path: "dir-alpha", IsDir: true},
		{Name: "ALPHA", Path: "dir-ALPHA", IsDir: true},
		{Name: "file_b.txt", Path: "file_b.txt"},
		{Name: "File_A.txt", Path: "File_A.txt"},
		{Name: "file_a.txt", Path: "file_a.txt"},
		{Name: "FILE_A.TXT", Path: "FILE_A.TXT"},
		{Name: "Éclair.txt", Path: "upper-accent.txt"},
		{Name: "éclair.txt", Path: "lower-accent.txt"},
		{Name: "zebra.txt", Path: "zebra.txt"},
	}

	sortEntriesByDirAndName(entries)

	wantPaths := []string{
		"dir-alpha", "dir-ALPHA", "dir-Beta",
		"File_A.txt", "file_a.txt", "FILE_A.TXT", "file_b.txt",
		"zebra.txt", "upper-accent.txt", "lower-accent.txt",
	}
	if len(entries) != len(wantPaths) {
		t.Fatalf("entries=%d want %d", len(entries), len(wantPaths))
	}
	for i, want := range wantPaths {
		if entries[i].Path != want {
			t.Fatalf("entries[%d]=%q want %q (all=%v)", i, entries[i].Path, want, entryPaths(entries))
		}
	}
}

func entryPaths(entries []provider.Entry) []string {
	paths := make([]string, len(entries))
	for i, entry := range entries {
		paths[i] = entry.Path
	}
	return paths
}

func TestSortEntriesByDirAndNameMatchesStableReference(t *testing.T) {
	prefixes := []string{
		"Alpha", "alpha", "ALPHA", "beta", "Gamma", "delta",
		"Éclair", "éclair", "日本語", "Zebra", "README", "readme", "file-1", "File-1",
	}
	for _, n := range []int{0, 1, 2, 3, 5, 12, 13, 20, 21, 50, 100, 300} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			rng := rand.New(rand.NewSource(int64(583 + n)))
			base := make([]provider.Entry, n)
			for i := range base {
				base[i] = provider.Entry{
					Name:  fmt.Sprintf("%s_%03d", prefixes[rng.Intn(len(prefixes))], i%17),
					Path:  fmt.Sprintf("entry-%03d", i),
					IsDir: rng.Intn(4) == 0,
				}
			}

			got := append([]provider.Entry(nil), base...)
			sortEntriesByDirAndName(got)

			want := append([]provider.Entry(nil), base...)
			sort.SliceStable(want, func(i, j int) bool {
				if want[i].IsDir != want[j].IsDir {
					return want[i].IsDir
				}
				return strings.ToLower(want[i].Name) < strings.ToLower(want[j].Name)
			})

			for i := range want {
				if got[i].Path != want[i].Path || got[i].Name != want[i].Name || got[i].IsDir != want[i].IsDir {
					t.Fatalf("entries[%d]=(%q,%q,%v) want (%q,%q,%v)",
						i, got[i].Path, got[i].Name, got[i].IsDir,
						want[i].Path, want[i].Name, want[i].IsDir)
				}
			}
		})
	}
}

func TestSortEntriesByDirAndNameAvoidsPerEntryAllocations(t *testing.T) {
	const n = 500
	mixedCase := make([]provider.Entry, n)
	alreadyLower := make([]provider.Entry, n)
	for i := range mixedCase {
		mixedCase[i] = provider.Entry{
			Name:  fmt.Sprintf("File_%04d.TXT", n-i),
			IsDir: i%7 == 0,
		}
		alreadyLower[i] = provider.Entry{
			Name:  fmt.Sprintf("file_%04d.txt", n-i),
			IsDir: i%7 == 0,
		}
	}

	buf := make([]provider.Entry, n)
	mixedAllocs := testing.AllocsPerRun(5, func() {
		copy(buf, mixedCase)
		sortEntriesByDirAndName(buf)
	})
	// Sorting compares lowercased names without allocating per-entry strings;
	// only the index permutation slice (and its growth, if any) is allocated.
	if max := float64(4); mixedAllocs > max {
		t.Fatalf("mixed-case allocs=%.0f want <= %.0f", mixedAllocs, max)
	}

	lowerAllocs := testing.AllocsPerRun(5, func() {
		copy(buf, alreadyLower)
		sortEntriesByDirAndName(buf)
	})
	if lowerAllocs > 4 {
		t.Fatalf("already-lowercase allocs=%.0f want <= 4", lowerAllocs)
	}
}

func TestCompareLowerNameMatchesStringsToLower(t *testing.T) {
	names := []string{
		"",
		"a",
		"A",
		"abc",
		"ABC",
		"AbC",
		"abd",
		"Éclair",
		"éclair",
		"eclair",
		"İstanbul",
		"istanbul",
		"Straße",
		"STRASSE",
		"日本語",
		"日本語A",
		"日本語a",
		"README.MD",
		"readme.md",
		"file-\xff",
		"file-\xfe",
		"\xff",
		"Ωmega",
		"ωmega",
		"KELVIN",
		"\u212Aelvin",
	}
	for _, a := range names {
		for _, b := range names {
			want := strings.Compare(strings.ToLower(a), strings.ToLower(b))
			if got := compareLowerName(a, b); got != want {
				t.Fatalf("compareLowerName(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestSortEntriesMatchingOSReadDirMatchesReference(t *testing.T) {
	base := []provider.Entry{
		{Name: "beta", Path: "beta"},
		{Name: "Alpha", Path: "Alpha", IsDir: true},
		{Name: "alpha", Path: "alpha"},
		{Name: "ALPHA", Path: "ALPHA"},
		{Name: "File_001.txt", Path: "File_001.txt"},
		{Name: "FILE_001.TXT", Path: "FILE_001.TXT"},
		{Name: "file_002.txt", Path: "file_002.txt"},
		{Name: "Éclair", Path: "Éclair", IsDir: true},
		{Name: "éclair", Path: "éclair"},
	}
	got := append([]provider.Entry(nil), base...)
	sortEntriesMatchingOSReadDir(got)

	want := append([]provider.Entry(nil), base...)
	slices.SortFunc(want, func(a, b provider.Entry) int {
		return strings.Compare(a.Name, b.Name)
	})
	sort.SliceStable(want, func(i, j int) bool {
		if want[i].IsDir != want[j].IsDir {
			return want[i].IsDir
		}
		return strings.ToLower(want[i].Name) < strings.ToLower(want[j].Name)
	})

	for i := range want {
		if got[i].Path != want[i].Path {
			t.Fatalf("entries[%d]=%q want %q (got=%v want=%v)",
				i, got[i].Path, want[i].Path, entryPaths(got), entryPaths(want))
		}
	}
}

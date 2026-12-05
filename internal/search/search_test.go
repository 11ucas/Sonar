package search

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func TestParseQueryPrefixes(t *testing.T) {
	cases := []struct {
		raw      string
		mode     QueryMode
		category string
		host     string
		terms    string
	}{
		{"sf/int/pv", ModeAll, "", "", "sf/int/pv"},
		{"/projects", ModeDirsOnly, "", "", "projects"},
		{"#code bridge", ModeCategory, "code", "", "bridge"},
		{`#"客户 发票" invoice`, ModeCategory, "客户 发票", "", "invoice"},
		{"?architecture", ModeContent, "", "", "architecture"},
		{"@nas backup", ModeHost, "", "nas", "backup"},
	}
	for _, tc := range cases {
		pq := ParseQuery(tc.raw)
		if pq.Mode != tc.mode || pq.Category != tc.category || pq.Host != tc.host || pq.Terms != tc.terms {
			t.Fatalf("ParseQuery(%q) = %+v, want mode=%v cat=%q host=%q terms=%q",
				tc.raw, pq, tc.mode, tc.category, tc.host, tc.terms)
		}
	}
}

func TestNativeTagSearchExactPriorityQuotedAndAIFallback(t *testing.T) {
	eng := New(nil)
	now := time.Now().Unix()
	eng.ApplyDelta("local", []store.FileRecord{
		{HostID: "local", Path: "/docs/native_invoice.pdf", ParentPath: "/docs", Name: "native_invoice.pdf",
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "客户 发票", Color: 4}}, IndexedAt: now},
		{HostID: "local", Path: "/docs/native_old.pdf", ParentPath: "/docs", Name: "native_old.pdf",
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "客户 发票 old", Color: 2}}, IndexedAt: now},
		{HostID: "local", Path: "/docs/ai_invoice.pdf", ParentPath: "/docs", Name: "ai_invoice.pdf",
			Tags: []string{"客户 发票"}, NativeTagsKnown: true, IndexedAt: now},
		{HostID: "local", Path: "/docs/fallback.md", ParentPath: "/docs", Name: "fallback.md",
			Tags: []string{"docs"}, NativeTagsKnown: true, IndexedAt: now},
		{HostID: "local", Path: "/deep/a/b/native_invoice_archive.pdf", ParentPath: "/deep/a/b", Name: "native_invoice_archive.pdf",
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Priority", Color: 4}}, IndexedAt: now},
		{HostID: "local", Path: "/ai_invoice_archive.pdf", ParentPath: "/", Name: "ai_invoice_archive.pdf",
			Tags: []string{"Priority"}, NativeTagsKnown: true, IndexedAt: now},
	}, nil)

	pq := ParseQuery(`#"客户 发票"`)
	if !pq.CategoryExact || pq.Category != "客户 发票" {
		t.Fatalf("quoted parse = %+v", pq)
	}
	hits := eng.Search(context.Background(), `#"客户 发票"`, 10)
	if len(hits) != 2 {
		t.Fatalf("expected native exact + AI exact, got %+v", hits)
	}
	if hits[0].Name != "native_invoice.pdf" || hits[1].Name != "ai_invoice.pdf" {
		t.Fatalf("expected native exact ranked above AI exact, got %+v", hits)
	}
	follow := eng.Search(context.Background(), `#"客户 发票" native_invoice`, 10)
	if len(follow) != 1 || follow[0].Name != "native_invoice.pdf" {
		t.Fatalf("expected quoted tag plus filename condition, got %+v", follow)
	}
	priority := eng.Search(context.Background(), `#"Priority" invoice_archive`, 10)
	if len(priority) != 2 || priority[0].Name != "native_invoice_archive.pdf" {
		t.Fatalf("native exact tag must outrank an otherwise better AI-tag path, got %+v", priority)
	}
	fallback := eng.Search(context.Background(), "#docs fallback", 10)
	if len(fallback) != 1 || fallback[0].Name != "fallback.md" {
		t.Fatalf("expected AI tag fallback search, got %+v", fallback)
	}
}

func TestFuzzyPathSearchAndFrecency(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	records := []store.FileRecord{
		{HostID: "local", Path: "/home/u/projects/sonar/internal/preview", ParentPath: "/home/u/projects/sonar/internal", Name: "preview", IsDir: true, IndexedAt: now},
		{HostID: "local", Path: "/home/u/projects/sonar/internal/preview/manager.go", ParentPath: "/home/u/projects/sonar/internal/preview", Name: "manager.go", Ext: ".go", IsDir: false, Size: 1200, IndexedAt: now},
		{HostID: "local", Path: "/home/u/Documents/2026_invoice.pdf", ParentPath: "/home/u/Documents", Name: "2026_invoice.pdf", Ext: ".pdf", IsDir: false, Size: 4096, IndexedAt: now},
	}
	if err := st.UpsertFiles(context.Background(), records); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertContentFTS(context.Background(), "local", "/home/u/Documents/2026_invoice.pdf", "2026_invoice.pdf", "quarterly cloud hosting invoice total 420", "invoice"); err != nil {
		t.Fatal(err)
	}

	eng := New(st)
	if err := eng.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Fuzzy path segment match: "snr/int/pv" should hit preview directory first.
	hits := eng.Search(context.Background(), "snr/int/pv", 10)
	if len(hits) == 0 {
		t.Fatalf("expected hits for snr/int/pv, got 0")
	}
	if hits[0].Path != "/home/u/projects/sonar/internal/preview" {
		t.Fatalf("expected preview dir first, got %s", hits[0].Path)
	}

	// Prefix "/": dirs only.
	dirHits := eng.Search(context.Background(), "/manager", 10)
	if len(dirHits) != 0 {
		t.Fatalf("expected 0 dir hits for /manager, got %d", len(dirHits))
	}

	// Prefix "#": rule-classified category/tag match.
	catHits := eng.Search(context.Background(), "#invoice", 10)
	if len(catHits) != 1 || catHits[0].Name != "2026_invoice.pdf" {
		t.Fatalf("expected 2026_invoice.pdf for #invoice, got %+v", catHits)
	}

	// Prefix "?": FTS5 content match.
	ftsHits := eng.Search(context.Background(), "?hosting", 10)
	if len(ftsHits) != 1 || ftsHits[0].Path != "/home/u/Documents/2026_invoice.pdf" {
		t.Fatalf("expected FTS hit for ?hosting, got %+v", ftsHits)
	}

	// Frecency boost should elevate repeatedly visited file.
	for range 5 {
		eng.RecordVisit(context.Background(), provider.LocalHostID, "/home/u/projects/sonar/internal/preview/manager.go")
	}
	boosted := eng.Search(context.Background(), "preview", 10)
	if len(boosted) < 2 || boosted[0].Name != "manager.go" {
		t.Fatalf("expected frecency-boosted manager.go at top, got %+v", boosted)
	}
}

func TestSearchApplyDeltaIncrementalUpdates(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	eng := New(st)
	now := time.Now().Unix()
	eng.ApplyDelta("local", []store.FileRecord{
		{HostID: "local", Path: "/ws/proj", ParentPath: "/ws", Name: "proj", IsDir: true, IndexedAt: now},
		{HostID: "local", Path: "/ws/proj/server.go", ParentPath: "/ws/proj", Name: "server.go", Ext: ".go", Size: 200, IndexedAt: now},
		{HostID: "local", Path: "/ws/notes.md", ParentPath: "/ws", Name: "notes.md", Ext: ".md", Size: 100, CategoryID: "finance", Tags: []string{"manual"}, IndexedAt: now},
	}, nil)

	hits := eng.Search(context.Background(), "#code server", 10)
	if len(hits) != 1 || hits[0].Path != "/ws/proj/server.go" {
		t.Fatalf("expected rule-classified server.go via ApplyDelta, got %+v", hits)
	}

	// Updating notes.md without CategoryID must preserve existing AI/manual category.
	eng.ApplyDelta("local", []store.FileRecord{
		{HostID: "local", Path: "/ws/notes.md", ParentPath: "/ws", Name: "notes.md", Ext: ".md", Size: 250, IndexedAt: now},
	}, nil)
	finHits := eng.Search(context.Background(), "#finance notes", 10)
	if len(finHits) != 1 || finHits[0].Size != 250 {
		t.Fatalf("expected preserved finance category and updated size=250, got %+v", finHits)
	}

	// Deleting directory /ws/proj must remove both /ws/proj and descendant /ws/proj/server.go.
	eng.ApplyDelta("local", nil, []string{"/ws/proj"})
	if rem := eng.Search(context.Background(), "server.go", 10); len(rem) != 0 {
		t.Fatalf("expected deleted subtree to be removed from search index, got %+v", rem)
	}
	if keep := eng.Search(context.Background(), "notes.md", 10); len(keep) != 1 {
		t.Fatalf("expected unrelated notes.md to remain in search index, got %+v", keep)
	}
}

func TestFuzzyScoreASCIIMatchesRuneScorer(t *testing.T) {
	pairs := [][2]string{
		{"~/projects/sonar/internal/preview/manager.go", "snr/int/pv"},
		{"~/projects/sonar/internal/ui/mainwin/views.go", "views"},
		{"~/Codebases/MyCamelCaseFile.ts", "mccf"},
		{"~/Documents/2026_invoice.pdf", "inv"},
		{"~/short.txt", "zzzzz"},
		{"~/a/b/c", "abc"},
	}
	for _, pair := range pairs {
		orig := pair[0]
		lower := strings.ToLower(orig)
		pat := pair[1]
		wantScore, wantIdx, wantOK := fuzzyMatchPath(lower, orig, pat)
		gotScore, gotOK := fuzzyScoreASCII(lower, orig, strings.LastIndexByte(orig, '/'), pat)
		if gotOK != wantOK || math.Abs(gotScore-wantScore) > 1e-12 {
			t.Fatalf("fuzzyScoreASCII(%q, %q) = (%v, %v), want (%v, %v)", orig, pat, gotScore, gotOK, wantScore, wantOK)
		}
		if gotOK {
			gotIdx := appendASCIIIndices(nil, lower, pat)
			if len(gotIdx) != len(wantIdx) {
				t.Fatalf("indices len mismatch for %q/%q: got %v want %v", orig, pat, gotIdx, wantIdx)
			}
			for i := range wantIdx {
				if gotIdx[i] != wantIdx[i] {
					t.Fatalf("indices mismatch for %q/%q: got %v want %v", orig, pat, gotIdx, wantIdx)
				}
			}
		}
	}
}

func buildSyntheticEngine(n int) *Engine {
	eng := New(nil)
	entries := make([]memEntry, n)
	pathIdx := make(map[string]int, n)
	for i := 0; i < n; i++ {
		dirIdx := i / 20
		isDir := i%20 == 0
		var p, name string
		if isDir {
			p = fmt.Sprintf("/home/u/code/pkg_%04d", dirIdx)
			name = fmt.Sprintf("pkg_%04d", dirIdx)
		} else {
			p = fmt.Sprintf("/home/u/code/pkg_%04d/file_%06d.go", dirIdx, i)
			name = fmt.Sprintf("file_%06d.go", i)
		}
		r := store.FileRecord{
			HostID: "local",
			Path:   p,
			Name:   name,
			Ext:    ".go",
			IsDir:  isDir,
			Size:   1024,
		}
		key := "local\x00" + p
		entries[i] = eng.buildMemEntry(r, 0)
		pathIdx[key] = i
	}
	topAll, topDirs := buildDefaultTopCaches(entries, defaultTopCacheCap)
	eng.entries = entries
	eng.pathIndex = pathIdx
	eng.defaultTopAll = topAll
	eng.defaultTopDirs = topDirs
	eng.defaultTopValid = true
	return eng
}

func TestFastDefaultHitsAndTopKRanking(t *testing.T) {
	eng := buildSyntheticEngine(10_000)

	hits, ok := eng.FastDefaultHits("", 24)
	if !ok || len(hits) != 24 {
		t.Fatalf("expected 24 cached default hits, got ok=%v len=%d", ok, len(hits))
	}
	for i := 1; i < len(hits); i++ {
		if hits[i].Score > hits[i-1].Score {
			t.Fatalf("default hits not sorted descending at %d: %v > %v", i, hits[i].Score, hits[i-1].Score)
		}
	}

	dirHits, ok := eng.FastDefaultHits("/", 24)
	if !ok || len(dirHits) != 24 {
		t.Fatalf("expected 24 cached dir hits, got ok=%v len=%d", ok, len(dirHits))
	}
	for _, h := range dirHits {
		if !h.IsDir {
			t.Fatalf("expected dir-only hit, got file %s", h.Path)
		}
	}

	// Fuzzy query returns matching indices only for the top winners.
	qHits := eng.SearchLocalOnly(context.Background(), "pkg_0042/file_000845", 24)
	if len(qHits) == 0 || qHits[0].Name != "file_000845.go" || len(qHits[0].MatchIndices) == 0 {
		t.Fatalf("expected file_000845.go with MatchIndices, got %+v", qHits)
	}

	// Cancelled context aborts cleanly.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := eng.SearchLocalOnly(cctx, "file", 24); got != nil {
		t.Fatalf("expected nil hits on cancelled context, got %d", len(got))
	}
}

func BenchmarkSearchEmpty500K(b *testing.B) {
	eng := buildSyntheticEngine(500_000)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = eng.SearchLocalOnly(ctx, "", 24)
	}
}

func BenchmarkSearchEmptyCold500K(b *testing.B) {
	eng := buildSyntheticEngine(500_000)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		eng.mu.Lock()
		eng.defaultTopValid = false
		eng.mu.Unlock()
		_ = eng.SearchLocalOnly(ctx, "", 24)
	}
}

func BenchmarkSearchFuzzy500K(b *testing.B) {
	eng := buildSyntheticEngine(500_000)
	ctx := context.Background()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = eng.SearchLocalOnly(ctx, "pkg_0123/file", 24)
	}
}

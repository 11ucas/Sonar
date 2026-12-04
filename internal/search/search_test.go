package search

import (
	"context"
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

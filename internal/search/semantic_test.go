package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

func TestSemanticSearchDisabledFallbackMatchesLegacyContentBehavior(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	file := filepath.Join(root, "report.md")
	if err := st.UpsertContentFTS(ctx, "local", file, "report.md", "quarterly hosting invoice"); err != nil {
		t.Fatal(err)
	}
	e := New(st)
	legacy := e.SearchLocalOnly(ctx, "?hosting", 10)
	if len(legacy) != 1 || legacy[0].Path != file {
		t.Fatalf("legacy content hits = %+v", legacy)
	}
	e.SetSemanticMatcher(func(context.Context, string, int) ([]SemanticMatch, error) {
		return nil, errors.New("disabled")
	})
	disabled := e.SearchLocalOnly(ctx, "?hosting", 10)
	if len(disabled) != len(legacy) || disabled[0].Path != legacy[0].Path ||
		disabled[0].Score != legacy[0].Score || disabled[0].Snippet != legacy[0].Snippet {
		t.Fatalf("disabled semantic changed content results: %+v vs %+v", disabled, legacy)
	}

	// Path-only global content search stays Unavailable when semantic is off/unavailable.
	e.ConfigureSystemSearch([]string{root})
	e.DisableNativeSystemSearch()
	if res := e.QuerySystem(ctx, "?hosting", 10); res.Status != Unavailable || len(res.Hits) != 0 {
		t.Fatalf("path-only content fallback = %+v", res)
	}
}

func TestSemanticHybridRankingDedupeSnippetAndFallback(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	keywordFile := filepath.Join(root, "budget.md")
	semanticFile := filepath.Join(root, "forecast.txt")
	for _, p := range []string{keywordFile, semanticFile} {
		if err := os.WriteFile(p, []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.UpsertContentFTS(ctx, "local", keywordFile, "budget.md", "budget hosting keyword body"); err != nil {
		t.Fatal(err)
	}
	e := New(st)
	e.homeDir = root
	e.SetSemanticMatcher(func(_ context.Context, query string, limit int) ([]SemanticMatch, error) {
		if query != "budget" {
			t.Fatalf("semantic query = %q", query)
		}
		return []SemanticMatch{
			{HostID: "local", Path: keywordFile, Snippet: "semantic chunk for budget", Score: 0.9},
			{HostID: "local", Path: semanticFile, Snippet: "hybrid semantic forecast snippet", Score: 0.8},
			{HostID: "local", Path: semanticFile, Snippet: "duplicate ignored", Score: 0.5},
		}, nil
	})

	hits := e.SearchLocalOnly(ctx, "?budget", 10)
	if len(hits) != 2 {
		t.Fatalf("hybrid hits = %+v", hits)
	}
	if hits[0].Path != keywordFile || hits[1].Path != semanticFile {
		t.Fatalf("hybrid order = %+v", hits)
	}
	if hits[0].Snippet != "semantic chunk for budget" {
		t.Fatalf("expected semantic snippet on keyword duplicate, got %q", hits[0].Snippet)
	}
	if hits[1].Snippet != "hybrid semantic forecast snippet" || hits[1].DisplayPath != filepath.Join("~", "forecast.txt") || hits[1].Name != "forecast.txt" {
		t.Fatalf("semantic-only hit metadata = %+v", hits[1])
	}
	if hits[0].Score <= hits[1].Score {
		t.Fatalf("hybrid score did not boost keyword+semantic duplicate: %+v", hits)
	}

	// Provider failure falls back to keyword-only hits.
	e.SetSemanticMatcher(func(context.Context, string, int) ([]SemanticMatch, error) {
		return nil, errors.New("embedding service down")
	})
	fallback := e.SearchLocalOnly(ctx, "?hosting", 10)
	if len(fallback) != 1 || fallback[0].Path != keywordFile || !strings.Contains(fallback[0].Snippet, "hosting") {
		t.Fatalf("error fallback = %+v", fallback)
	}

	// Timeout/blocked provider is bounded by the search deadline and still falls back.
	e.SetSemanticMatcher(func(c context.Context, _ string, _ int) ([]SemanticMatch, error) {
		<-c.Done()
		return nil, c.Err()
	})
	timeoutCtx, cancel := context.WithTimeout(ctx, 25*time.Millisecond)
	defer cancel()
	start := time.Now()
	timed := e.SearchLocalOnly(timeoutCtx, "?hosting", 10)
	if elapsed := time.Since(start); elapsed > 700*time.Millisecond {
		t.Fatalf("semantic timeout not bounded: %v", elapsed)
	}
	if len(timed) != 1 || timed[0].Path != keywordFile {
		t.Fatalf("timeout fallback = %+v", timed)
	}

	// Semantic is only invoked for ? content queries.
	var calls atomic.Int32
	e.SetSemanticMatcher(func(context.Context, string, int) ([]SemanticMatch, error) {
		calls.Add(1)
		return nil, ErrSemanticTest
	})
	e.ApplyDelta("local", []store.FileRecord{{HostID: "local", Path: keywordFile, Name: "budget.md"}}, nil)
	_ = e.SearchLocalOnly(ctx, "budget", 10)
	if calls.Load() != 0 {
		t.Fatalf("normal path search invoked semantic matcher %d times", calls.Load())
	}
}

var ErrSemanticTest = errors.New("semantic test error")

func TestSemanticQuerySystemHybridScopeAndFallback(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	outsideRoot := t.TempDir()
	inside := writeSearchFixture(t, root, "inside.md", "alpha")
	outside := writeSearchFixture(t, outsideRoot, "outside.md", "alpha")
	second := writeSearchFixture(t, root, "second.md", "beta")

	e := New(nil)
	e.homeDir = root
	e.system = fixtureIndex{hits: []string{inside}}
	e.searchRoots = []string{root}
	e.SetSemanticMatcher(func(context.Context, string, int) ([]SemanticMatch, error) {
		return []SemanticMatch{
			{HostID: "local", Path: inside, Snippet: "inside semantic snippet", Score: 0.95},
			{HostID: "local", Path: outside, Snippet: "outside must be filtered", Score: 1.0},
			{HostID: "local", Path: second, Snippet: "second semantic snippet", Score: 0.7},
		}, nil
	})
	res := e.QuerySystem(ctx, "?alpha meaning", 10)
	if res.Status != Complete || len(res.Hits) != 2 {
		t.Fatalf("hybrid system result = %+v", res)
	}
	if res.Hits[0].Path != inside || res.Hits[0].Snippet != "inside semantic snippet" {
		t.Fatalf("hybrid system top = %+v", res.Hits)
	}
	for _, hit := range res.Hits {
		if hit.Path == outside {
			t.Fatalf("out-of-root semantic hit leaked: %+v", res.Hits)
		}
	}

	// Native search failure falls back gracefully to semantic recall.
	e.system = nil
	e.DisableNativeSystemSearch()
	pathRes := e.QuerySystem(ctx, "?alpha meaning", 10)
	if pathRes.Status != Complete || len(pathRes.Hits) != 2 || pathRes.Hits[0].Path != inside {
		t.Fatalf("path-only semantic result = %+v", pathRes)
	}
	e.SetSemanticMatcher(func(context.Context, string, int) ([]SemanticMatch, error) {
		return nil, errors.New("timeout")
	})
	if fallback := e.QuerySystem(ctx, "?alpha meaning", 10); fallback.Status != Unavailable || len(fallback.Hits) != 0 {
		t.Fatalf("semantic failure fallback = %+v", fallback)
	}
}

func TestSemanticDirectoryContentSearchScopesToDirectory(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	sub := filepath.Join(root, "reports")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := writeSearchFixture(t, sub, "inside.txt", "plain body")
	outside := writeSearchFixture(t, root, "outside.txt", "other body")

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	e := New(nil)
	e.SetRegistry(reg)
	e.homeDir = root
	var calls atomic.Int32
	e.SetSemanticMatcher(func(context.Context, string, int) ([]SemanticMatch, error) {
		calls.Add(1)
		return []SemanticMatch{
			{HostID: "local", Path: inside, Snippet: "semantic report snippet", Score: 0.9},
			{HostID: "local", Path: outside, Snippet: "outside snippet", Score: 0.8},
		}, nil
	})
	res := e.Query(ctx, Request{Directory: root, Query: "?budget concepts"}, nil)
	if res.Status != Complete || len(res.Hits) != 2 || res.Hits[0].Path != inside || res.Hits[0].Snippet != "semantic report snippet" {
		t.Fatalf("scoped directory semantic = %+v", res)
	}
	if res := e.Query(ctx, Request{Directory: sub, Query: "?budget concepts"}, nil); res.Status != Complete || len(res.Hits) != 1 || res.Hits[0].Path != inside {
		t.Fatalf("subdirectory semantic = %+v", res)
	}
	if calls.Load() != 2 {
		t.Fatalf("semantic calls = %d, want 2", calls.Load())
	}
}

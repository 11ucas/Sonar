package search

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

type fixtureIndex struct{ hits []string }

func (f fixtureIndex) paths(context.Context, []string, ParsedQuery, int) ([]string, error) {
	return f.hits, nil
}

func TestSystemQueryRejectsStaleAndOutOfScopeResults(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "预算-outside.txt")
	inside := writeSearchFixture(t, root, "预算.txt", "正文")
	writeSearchFixture(t, filepath.Dir(outside), filepath.Base(outside), "正文")
	e := New(nil)
	e.system = fixtureIndex{hits: []string{
		inside, outside, filepath.Join(root, "预算-removed.txt"), inside,
	}}
	e.searchRoots = []string{root}
	ctx := context.Background()
	res := e.QuerySystem(ctx, "预算", 20)
	if res.Status != Complete || len(res.Hits) != 1 || res.Hits[0].Path != inside || len(res.Hits[0].MatchIndices) == 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	res = e.QuerySystem(ctx, "/预算", 20)
	if len(res.Hits) != 0 {
		t.Fatalf("directory-only search returned files: %+v", res)
	}
}

func TestQueryReadsLiveDirectoryAndDoesNotUseLegacyFTS(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	sub := filepath.Join(root, "Reports")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	file := writeSearchFixture(t, sub, "Q4-budget.txt", "Header\n中文预算 and Revenue\n")
	if err := st.UpsertContentFTS(ctx, "local", file, "old", "legacy_token"); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	e := New(st)
	e.SetRegistry(reg)
	if res := e.Query(ctx, Request{Query: "?legacy_token"}, nil); len(res.Hits) != 0 {
		t.Fatalf("legacy FTS leaked into new search: %+v", res)
	}
	var emitted []Hit
	res := e.Query(ctx, Request{Directory: root, Query: "?中文预算 AND revenue"}, func(batch []Hit) {
		emitted = append(emitted, batch...)
	})
	if res.Status != Complete || len(res.Hits) != 1 || res.Hits[0].Line != 2 || len(emitted) != 1 ||
		!strings.Contains(res.Hits[0].Snippet, "中文预算") {
		t.Fatalf("result=%+v emitted=%+v", res, emitted)
	}
	if err := os.Rename(file, filepath.Join(sub, "new-name.txt")); err != nil {
		t.Fatal(err)
	}
	res = e.Query(ctx, Request{Directory: root, Query: "Q4-budget"}, nil)
	if res.Status != Complete || len(res.Hits) != 0 {
		t.Fatalf("direct search retained a moved entry: %+v", res)
	}
}

func writeSearchFixture(t *testing.T, root, name, content string) string {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return file
}

type scanFixture struct {
	provider.FileProvider
	entries []provider.Entry
	data    []byte
	reads   int
	bytes   int64
	pages   int
	fail    bool
}

func (f *scanFixture) HostID() provider.HostID { return "fixture-s3" }
func (f *scanFixture) Kind() string            { return "s3" }
func (f *scanFixture) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (f *scanFixture) Stat(context.Context, string) (provider.Entry, error) {
	return provider.Entry{Path: "/", IsDir: true}, nil
}
func (f *scanFixture) ListPage(_ context.Context, _, token string) ([]provider.Entry, string, error) {
	f.pages++
	if token == "" {
		return f.entries[:1], "next", nil
	}
	if f.fail {
		return nil, "", errors.New("fixture list error")
	}
	return f.entries[1:], "", nil
}
func (f *scanFixture) OpenRead(_ context.Context, _ string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	f.reads++
	f.bytes += min(int64(len(f.data)), r.Length)
	return io.NopCloser(bytes.NewReader(f.data)), int64(len(f.data)), nil
}

func TestS3SearchPaginationCancellationAndBudgets(t *testing.T) {
	data := []byte("needle\n")
	f := &scanFixture{data: data}
	for i := range 101 {
		f.entries = append(f.entries, provider.Entry{
			Path: fmt.Sprintf("/f-item-%d.txt", i), Name: fmt.Sprintf("item-%d.txt", i),
			Ext: ".txt", Size: int64(len(data)),
		})
	}
	e := New(nil)
	e.SetRegistry(provider.NewRegistry())
	e.reg.Register(f)
	q := Request{HostID: f.HostID(), Directory: "/", Query: "item-100"}
	if res := e.Query(context.Background(), q, nil); res.Status != Complete || len(res.Hits) != 1 || f.pages != 2 || f.reads != 0 {
		t.Fatalf("name search: %+v, pages %d, reads %d", res, f.pages, f.reads)
	}
	q.Query = "?needle"
	if res := e.Query(context.Background(), q, nil); res.Status != Partial || f.reads != 100 || len(res.Hits) == 0 {
		t.Fatalf("object limit: %+v, reads %d", res, f.reads)
	}
	f.data = bytes.Repeat([]byte("a"), 1<<20)
	for i := range f.entries {
		f.entries[i].Size = int64(len(f.data))
	}
	f.reads, f.bytes = 0, 0
	if res := e.Query(context.Background(), q, nil); res.Status != Partial || f.reads != 20 || f.bytes != 20<<20 {
		t.Fatalf("byte limit: %+v, reads %d, bytes %d", res, f.reads, f.bytes)
	}
	f.data, f.entries[0].Size = data, int64(len(data))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.reads = 0
	if res := e.Query(ctx, q, func([]Hit) { cancel() }); res.Status != Canceled || f.reads != 1 {
		t.Fatalf("canceled: %+v, reads %d", res, f.reads)
	}
	f.fail = true
	if res := e.Query(context.Background(), q, nil); res.Status != Partial || len(res.Hits) != 1 {
		t.Fatalf("failed second page: %+v", res)
	}
}

func TestKnownQueryKeepsNativeTagsAndVisits(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "existing.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	file := writeSearchFixture(t, t.TempDir(), "known.txt", "text")
	if err := st.UpsertFiles(ctx, []store.FileRecord{{
		HostID: "local", Path: file, ParentPath: filepath.Dir(file), Name: filepath.Base(file), IndexedAt: 1,
		NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 4}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordVisit(ctx, "local", file); err != nil {
		t.Fatal(err)
	}
	e := New(st)
	e.SetRegistry(provider.NewRegistry())
	e.reg.Register(local.New(nil))
	for _, query := range []string{"", "#work_docs"} {
		if res := e.Query(ctx, Request{Query: query}, nil); res.Status != Complete ||
			len(res.Hits) != 1 || res.Hits[0].Path != file {
			t.Fatalf("query %q: %+v", query, res)
		}
	}
	rec, found, err := st.GetFileByPath(ctx, "local", file)
	if err != nil || !found || len(rec.NativeTags) != 1 || rec.NativeTags[0].Name != "work_docs" {
		t.Fatalf("Finder tag lost: %+v found=%v error=%v", rec, found, err)
	}
}

type remoteSearchFixture struct {
	provider.FileProvider
	id                      provider.HostID
	indexed, online, called bool
}

func (r *remoteSearchFixture) HostID() provider.HostID { return r.id }
func (r *remoteSearchFixture) DisplayName() string     { return string(r.id) }
func (r *remoteSearchFixture) Kind() string            { return "daemon" }
func (r *remoteSearchFixture) HomeDir() string         { return "/" }
func (r *remoteSearchFixture) Online() bool            { return r.online }
func (r *remoteSearchFixture) Capabilities() provider.Capabilities {
	return provider.Capabilities{SystemSearch: r.indexed, Indexed: true}
}
func (r *remoteSearchFixture) RemoteSystemSearch(_ context.Context, _ string, _ int) (Result, error) {
	r.called = true
	return Result{Status: Complete, Hits: []Hit{{Name: "report.txt", Path: "/report.txt"}}}, nil
}

func TestFederatedSearchRequiresOnlineSystemSearchCapability(t *testing.T) {
	newPeer := &remoteSearchFixture{id: "new", indexed: true, online: true}
	oldPeer := &remoteSearchFixture{id: "old", online: true}
	offline := &remoteSearchFixture{id: "offline", indexed: true}
	e := New(nil)
	e.SetRegistry(provider.NewRegistry())
	for _, peer := range []*remoteSearchFixture{newPeer, oldPeer, offline} {
		e.reg.Register(peer)
	}
	result := e.Query(context.Background(), Request{Query: "@all report"}, nil)
	if result.Status != Complete || len(result.Hits) != 1 || result.Hits[0].HostID != newPeer.id ||
		!newPeer.called || oldPeer.called || offline.called {
		t.Fatalf("unexpected negotiated result: %+v", result)
	}
}

func TestSearchExcludePrefixesSkipsSystemKnownAndDirectoryScans(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	allowed := writeSearchFixture(t, root, "allowed.txt", "secret token")
	excludedDir := filepath.Join(root, "Library", "Mobile Documents")
	cloudDocs := filepath.Join(excludedDir, "com~apple~CloudDocs")
	if err := os.MkdirAll(cloudDocs, 0o755); err != nil {
		t.Fatal(err)
	}
	excludedFile := writeSearchFixture(t, cloudDocs, "cloud.txt", "secret token")

	if err := st.UpsertFiles(ctx, []store.FileRecord{
		{HostID: "local", Path: allowed, ParentPath: filepath.Dir(allowed), Name: filepath.Base(allowed), IndexedAt: 1,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 4}}},
		{HostID: "local", Path: excludedFile, ParentPath: filepath.Dir(excludedFile), Name: filepath.Base(excludedFile), IndexedAt: 1,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 4}}},
	}); err != nil {
		t.Fatal(err)
	}

	e := New(st)
	e.SetRegistry(provider.NewRegistry())
	e.reg.Register(local.New(nil))
	e.ConfigureSystemSearch([]string{root})
	e.system = fixtureIndex{hits: []string{allowed, excludedFile}}
	e.SetExcludePrefixes(excludedDir)

	// 1. System search (Spotlight / Windows Search) skips excluded prefix
	if res := e.Query(ctx, Request{Query: "txt"}, nil); res.Status != Complete || len(res.Hits) != 1 || res.Hits[0].Path != allowed {
		t.Fatalf("system search leaked excluded path: %+v", res)
	}
	// 2. Known-file Finder tag search skips excluded prefix
	if res := e.Query(ctx, Request{Query: "#work_docs"}, nil); res.Status != Complete || len(res.Hits) != 1 || res.Hits[0].Path != allowed {
		t.Fatalf("known search leaked excluded path: %+v", res)
	}
	// 3. Direct live directory scan inside excluded prefix is unavailable
	if res := e.Query(ctx, Request{Directory: excludedDir, Query: "cloud"}, nil); res.Status != Unavailable || len(res.Hits) != 0 {
		t.Fatalf("expected excluded directory scan to be unavailable, got %+v", res)
	}
	// 4. Parent live directory scan does not descend into excluded prefix
	if res := e.Query(ctx, Request{Directory: root, Query: "?secret"}, nil); res.Status != Complete || len(res.Hits) != 1 || res.Hits[0].Path != allowed {
		t.Fatalf("parent live scan descended into excluded prefix: %+v", res)
	}
}

func TestPathIndexFallbackSupportsGlobalPathsDirsMediaAndBlocksLegacyFTS(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	reportsDir := filepath.Join(root, "Reports")
	if err := os.MkdirAll(reportsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docFile := writeSearchFixture(t, reportsDir, "q4-qzbudget99.md", "secret content")
	photoFile := writeSearchFixture(t, reportsDir, "qzbudget99-chart.png", "fake-png")
	removedFile := filepath.Join(reportsDir, "qzbudget99-deleted.md")
	outsideFile := writeSearchFixture(t, t.TempDir(), "qzbudget99-outside.md", "outside")

	if err := st.UpsertFiles(ctx, []store.FileRecord{
		{HostID: "local", Path: reportsDir, ParentPath: root, Name: "Reports", IsDir: true, IndexedAt: 1},
		{HostID: "local", Path: docFile, ParentPath: reportsDir, Name: "q4-qzbudget99.md", Ext: ".md", Size: 14, IndexedAt: 1},
		{HostID: "local", Path: photoFile, ParentPath: reportsDir, Name: "qzbudget99-chart.png", Ext: ".png", Size: 8, IndexedAt: 1},
		{HostID: "local", Path: removedFile, ParentPath: reportsDir, Name: "qzbudget99-deleted.md", Ext: ".md", Size: 5, IndexedAt: 1},
		{HostID: "local", Path: outsideFile, ParentPath: filepath.Dir(outsideFile), Name: "qzbudget99-outside.md", Ext: ".md", Size: 7, IndexedAt: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertContentFTS(ctx, "local", docFile, "q4-qzbudget99.md", "legacy_fts_secret"); err != nil {
		t.Fatal(err)
	}

	e := New(st)
	e.SetRegistry(provider.NewRegistry())
	e.reg.Register(local.New(nil))
	e.ConfigureSystemSearch([]string{root})
	e.DisableNativeSystemSearch()
	if err := e.Reload(ctx); err != nil {
		t.Fatal(err)
	}

	// Disabled before SetPathIndexEnabled(true).
	if e.HasSystemSearch() || e.HasPathIndex() {
		t.Fatalf("expected path index disabled by default when native search is absent")
	}
	if res := e.QuerySystem(ctx, "qzbudget99", 20); res.Status != Unavailable {
		t.Fatalf("expected Unavailable when path index is off, got %+v", res)
	}

	e.SetPathIndexEnabled(true)
	if !e.HasPathIndex() || !e.HasSystemSearch() || e.HasNativeSystemSearch() {
		t.Fatalf("unexpected search capabilities: native=%v path=%v sys=%v", e.HasNativeSystemSearch(), e.HasPathIndex(), e.HasSystemSearch())
	}

	// Global path search finds live in-scope files and rejects stale/outside paths.
	res := e.QuerySystem(ctx, "qzbudget99", 20)
	if res.Status != Complete || len(res.Hits) != 2 {
		t.Fatalf("expected 2 live hits (doc + photo), got %+v", res)
	}
	for _, h := range res.Hits {
		if h.Path == removedFile || h.Path == outsideFile {
			t.Fatalf("path index leaked stale or out-of-scope hit: %+v", h)
		}
		if len(h.MatchIndices) == 0 {
			t.Fatalf("expected match indices for %+v", h)
		}
	}

	// Directory-only search (/ prefix).
	dirRes := e.QuerySystem(ctx, "/reports", 20)
	if dirRes.Status != Complete || len(dirRes.Hits) != 1 || dirRes.Hits[0].Path != reportsDir || !dirRes.Hits[0].IsDir {
		t.Fatalf("unexpected dir-only result: %+v", dirRes)
	}

	// Categorized query populates Media bucket for photos/videos on Linux.
	catRes := e.Query(ctx, Request{Query: "qzbudget99", Categorized: true, Platform: "linux"}, nil)
	if catRes.Status != Complete || len(catRes.Media) != 1 || catRes.Media[0].Path != photoFile {
		t.Fatalf("expected photo in Media bucket, got %+v", catRes)
	}
	if len(catRes.Others) != 1 || catRes.Others[0].Path != docFile {
		t.Fatalf("expected doc in Others bucket, got %+v", catRes)
	}

	// Content search (? prefix) must stay Unavailable and never leak legacy content_fts.
	if contentRes := e.QuerySystem(ctx, "?legacy_fts_secret", 20); contentRes.Status != Unavailable || len(contentRes.Hits) != 0 {
		t.Fatalf("expected ? content search to be Unavailable in path-only mode, got %+v", contentRes)
	}

	// Truncated flag surfaces Partial status.
	e.SetPathIndexTruncated(true)
	if partialRes := e.QuerySystem(ctx, "qzbudget99", 20); partialRes.Status != Partial || len(partialRes.Hits) != 2 {
		t.Fatalf("expected Partial status when truncated, got %+v", partialRes)
	}
}

package mainwin

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestNativeTagPaginationLoadMoreSortFilterAndAsyncGuard(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Language = "zh-CN"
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
	batch := make([]store.FileRecord, 0, 255)
	for i := 0; i < 240; i++ {
		name := fmt.Sprintf("mod_%03d.go", i)
		if i == 235 {
			name = "needle_deep_page.go"
		}
		batch = append(batch, store.FileRecord{
			HostID: "local", Path: fmt.Sprintf("%s/%s", dir, name), ParentPath: dir, Name: name, Ext: ".go",
			Size: int64((i + 1) * 100), ModTimeNs: int64(1700000000000000000 + int64(i)*10000), IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "code", Color: 4}},
		})
	}
	for i := 0; i < 15; i++ {
		name := fmt.Sprintf("doc_%02d.md", i)
		batch = append(batch, store.FileRecord{
			HostID: "local", Path: fmt.Sprintf("%s/%s", dir, name), ParentPath: dir, Name: name, Ext: ".md",
			Size: 50, ModTimeNs: int64(1700000000000000000 + int64(i)*10000), IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 2}},
		})
	}
	if err := eng.Store.UpsertFiles(context.Background(), batch); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, dir)
	defer app.Close()
	app.refreshNativeTagSummaries(provider.LocalHostID)

	var codeTag, docsTag store.NativeTagSummary
	for _, tag := range app.nativeTags {
		switch tag.Key {
		case "code":
			codeTag = tag
		case "work_docs":
			docsTag = tag
		}
	}
	if codeTag.Count != 240 || docsTag.Count != 15 {
		t.Fatalf("unexpected tag counts: code=%d docs=%d", codeTag.Count, docsTag.Count)
	}

	tab := app.curTab()
	app.navigateNativeTag(tab, codeTag)
	if len(tab.Filtered) != categoryPageSize {
		t.Fatalf("expected first page of %d items, got %d", categoryPageSize, len(tab.Filtered))
	}
	if !tab.CategoryHasMore || tab.CategoryTotal != 240 {
		t.Fatalf("expected hasMore=true total=240, got hasMore=%v total=%d", tab.CategoryHasMore, tab.CategoryTotal)
	}
	if tab.Filtered[0].Name != "mod_000.go" {
		t.Fatalf("expected default Name ASC first item mod_000.go, got %s", tab.Filtered[0].Name)
	}

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if tt.HasText(fmt.Sprintf("加载更多 (+%d)", categoryPageSize)) {
		t.Fatalf("expected no Load More button in tag footer")
	}

	if tab.ListState.EndReached == nil {
		t.Fatalf("expected ListState.EndReached callback to be wired for tag pagination")
	}
	tab.ListState.EndReached(len(tab.Filtered) - 1)
	tt.Frame()
	if len(tab.Filtered) != 200 || !tab.CategoryHasMore {
		t.Fatalf("after page 2: expected 200 items with hasMore=true, got len=%d hasMore=%v", len(tab.Filtered), tab.CategoryHasMore)
	}

	app.loadMoreCategoryEntries(tab)
	if len(tab.Filtered) != 240 || tab.CategoryHasMore {
		t.Fatalf("after page 3: expected 240 items with hasMore=false, got len=%d hasMore=%v", len(tab.Filtered), tab.CategoryHasMore)
	}

	app.toggleSort(SortSize)
	if len(tab.Filtered) != categoryPageSize || !tab.CategoryHasMore {
		t.Fatalf("after sort toggle: expected fresh page of %d, got %d", categoryPageSize, len(tab.Filtered))
	}
	if tab.Filtered[0].Name != "mod_239.go" || tab.Filtered[0].Size != 24000 {
		t.Fatalf("expected largest mod_239.go first after Size DESC sort, got %+v", tab.Filtered[0])
	}

	tab.FilterText = "needle_deep"
	app.scheduleCategoryFilter(tab)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "needle_deep_page.go" || tab.CategoryHasMore {
		t.Fatalf("expected global filter to find needle_deep_page.go, got len=%d hasMore=%v", len(tab.Filtered), tab.CategoryHasMore)
	}

	var queued []func()
	app.categoryLoadAsyncFn = func(fn func()) {
		queued = append(queued, fn)
	}
	reveals := captureSkeletonReveals(t, app)
	app.navigateNativeTag(tab, codeTag)
	if !tab.CategoryLoading || tab.browsingSkeletonVisible() || len(tab.Filtered) != 0 {
		t.Fatal("expected a blank first page before the reveal delay")
	}
	(*reveals)[0]()
	if !tab.browsingSkeletonVisible() {
		t.Fatal("expected a slow first page to show a skeleton")
	}
	queued[0]()
	app.loadMoreCategoryEntries(tab)
	if !tab.CategoryLoadingMore || tab.categorySkeleton.visible || len(tab.Filtered) != categoryPageSize {
		t.Fatal("pagination must keep the existing page without showing a skeleton immediately")
	}
	(*reveals)[1]()
	if !tab.categorySkeleton.visible || tab.browsingSkeletonVisible() {
		t.Fatal("slow pagination must show its own skeleton, leaving the first page visible")
	}
	app.navigateNativeTag(tab, docsTag)
	queued[2]()
	(*reveals)[2]()
	queued[1]()
	if tab.CategoryID != nativeTagCategoryID("work_docs") || len(tab.Filtered) != 15 || tab.CategoryHasMore || tab.categorySkeleton.visible {
		t.Fatalf("stale async load corrupted active tag: id=%s len=%d hasMore=%v", tab.CategoryID, len(tab.Filtered), tab.CategoryHasMore)
	}
}

func TestNativeTagViewShowsParentPathAndScopesByHost(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Language = "zh-CN"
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
	if err := eng.Store.UpsertFiles(context.Background(), []store.FileRecord{
		{
			HostID: "local", Path: filepath.Join(dir, "repo-alpha", "docs", "0002-runtime-soft-quota.md"), ParentPath: filepath.Join(dir, "repo-alpha", "docs"),
			Name: "0002-runtime-soft-quota.md", Ext: ".md", Size: 2800, ModTimeNs: 1700000000000000000, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 4}},
		},
		{
			HostID: "local", Path: filepath.Join(dir, "repo-beta", "docs", "0002-runtime-soft-quota.md"), ParentPath: filepath.Join(dir, "repo-beta", "docs"),
			Name: "0002-runtime-soft-quota.md", Ext: ".md", Size: 2800, ModTimeNs: 1700000100000000000, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 4}},
		},
		{
			HostID: "remote-daemon-1", Path: "/srv/remote-only/docs/0002-runtime-soft-quota.md", ParentPath: "/srv/remote-only/docs",
			Name: "0002-runtime-soft-quota.md", Ext: ".md", Size: 2800, ModTimeNs: 1700000200000000000, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "work_docs", Color: 4}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, dir)
	defer app.Close()
	app.refreshNativeTagSummaries(provider.LocalHostID)

	var docsTag store.NativeTagSummary
	for _, tag := range app.nativeTags {
		if tag.Key == "work_docs" {
			docsTag = tag
		}
	}
	if docsTag.Count != 2 {
		t.Fatalf("expected local host work_docs count=2 (excluding remote host), got %d", docsTag.Count)
	}

	tab := app.curTab()
	app.navigateNativeTag(tab, docsTag)
	if len(tab.Filtered) != 2 {
		t.Fatalf("expected 2 local tag entries, got %d", len(tab.Filtered))
	}

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if !tt.HasText(app.compactParentPath(provider.LocalHostID, filepath.Join(dir, "repo-alpha", "docs", "0002-runtime-soft-quota.md"))) {
		t.Fatalf("expected tag list row to render parent path for repo-alpha")
	}
	if !tt.HasText(app.compactParentPath(provider.LocalHostID, filepath.Join(dir, "repo-beta", "docs", "0002-runtime-soft-quota.md"))) {
		t.Fatalf("expected tag list row to render parent path for repo-beta")
	}
	if tt.HasText("/srv/remote-only/docs") {
		t.Fatalf("did not expect remote host entry in local host tag view")
	}
}

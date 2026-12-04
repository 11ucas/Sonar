package mainwin

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestCategoryPaginationLoadMoreSortFilterAndAsyncGuard(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Language = "zh-CN"
	cfg.IndexRoots = []string{dir}
	cfg.AI.Enabled = false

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

	// Seed 240 code files and 15 work_docs files in SQLite.
	now := time.Now().Unix()
	batch := make([]store.FileRecord, 0, 255)
	for i := 0; i < 240; i++ {
		name := fmt.Sprintf("mod_%03d.go", i)
		if i == 235 {
			name = "needle_deep_page.go"
		}
		batch = append(batch, store.FileRecord{
			HostID:     "local",
			Path:       fmt.Sprintf("%s/%s", dir, name),
			ParentPath: dir,
			Name:       name,
			Ext:        ".go",
			Size:       int64((i + 1) * 100),
			ModTimeNs:  int64(1700000000000000000 + int64(i)*10000),
			IndexedAt:  now,
		})
	}
	for i := 0; i < 15; i++ {
		name := fmt.Sprintf("doc_%02d.md", i)
		batch = append(batch, store.FileRecord{
			HostID:     "local",
			Path:       fmt.Sprintf("%s/%s", dir, name),
			ParentPath: dir,
			Name:       name,
			Ext:        ".md",
			Size:       50,
			ModTimeNs:  int64(1700000000000000000 + int64(i)*10000),
			IndexedAt:  now,
		})
	}
	if err := eng.Store.UpsertFiles(context.Background(), batch); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, dir)
	defer app.Close()

	var codeCat, docsCat store.Category
	for _, c := range app.cats {
		switch c.ID {
		case "code":
			codeCat = c
		case "work_docs":
			docsCat = c
		}
	}
	if codeCat.Count != 240 || docsCat.Count != 15 {
		t.Fatalf("unexpected category counts: code=%d docs=%d", codeCat.Count, docsCat.Count)
	}

	// Clicking "code" loads ONLY the first page (100 of 240), not all 240 at once.
	tab := app.curTab()
	app.navigateCategory(tab, codeCat)
	if len(tab.Filtered) != categoryPageSize {
		t.Fatalf("expected first page of %d items, got %d", categoryPageSize, len(tab.Filtered))
	}
	if !tab.CategoryHasMore || tab.CategoryTotal != 240 {
		t.Fatalf("expected hasMore=true total=240, got hasMore=%v total=%d", tab.CategoryHasMore, tab.CategoryTotal)
	}
	if tab.Filtered[0].Name != "mod_000.go" {
		t.Fatalf("expected default Name ASC first item mod_000.go, got %s", tab.Filtered[0].Name)
	}

	// Render frame in headless test harness: status bar shows loaded count, without an extra Load More button.
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	if !tt.HasText("已加载 100 / 240 项") {
		t.Fatalf("expected loaded count summary in status bar")
	}
	if tt.HasText(fmt.Sprintf("加载更多 (+%d)", categoryPageSize)) {
		t.Fatalf("expected no Load More button in category footer")
	}

	// Scrolling to end triggers automatic page 2 loading via EndReached.
	if tab.ListState.EndReached == nil {
		t.Fatalf("expected ListState.EndReached callback to be wired for category pagination")
	}
	tab.ListState.EndReached(len(tab.Filtered) - 1)
	tt.Frame()
	if len(tab.Filtered) != 200 || !tab.CategoryHasMore {
		t.Fatalf("after page 2: expected 200 items with hasMore=true, got len=%d hasMore=%v", len(tab.Filtered), tab.CategoryHasMore)
	}

	// Load final partial page (remaining 40 items -> 240 total, hasMore=false).
	app.loadMoreCategoryEntries(tab)
	if len(tab.Filtered) != 240 || tab.CategoryHasMore {
		t.Fatalf("after page 3: expected 240 items with hasMore=false, got len=%d hasMore=%v", len(tab.Filtered), tab.CategoryHasMore)
	}

	// Global sort by Size DESC reloads page 1 with the largest file across all 240 items at index 0.
	app.toggleSort(SortSize)
	if len(tab.Filtered) != categoryPageSize || !tab.CategoryHasMore {
		t.Fatalf("after sort toggle: expected fresh page of %d, got %d", categoryPageSize, len(tab.Filtered))
	}
	if tab.Filtered[0].Name != "mod_239.go" || tab.Filtered[0].Size != 24000 {
		t.Fatalf("expected largest mod_239.go first after Size DESC sort, got %+v", tab.Filtered[0])
	}

	// Global filter searches across all 240 rows in SQLite (including items beyond page 1).
	tab.FilterText = "needle_deep"
	app.scheduleCategoryFilter(tab)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "needle_deep_page.go" || tab.CategoryHasMore {
		t.Fatalf("expected global filter to find needle_deep_page.go, got len=%d hasMore=%v", len(tab.Filtered), tab.CategoryHasMore)
	}

	// Async generation guard: switching rapidly from code -> work_docs must discard late code results.
	var queued []func()
	app.categoryLoadAsyncFn = func(fn func()) {
		queued = append(queued, fn)
	}
	app.navigateCategory(tab, codeCat)
	if !tab.CategoryLoading || len(tab.Filtered) != 0 {
		t.Fatalf("expected CategoryLoading=true and cleared entries while async page 1 is pending")
	}
	app.navigateCategory(tab, docsCat)
	if len(queued) != 2 {
		t.Fatalf("expected 2 queued async loads, got %d", len(queued))
	}
	// Run docs first, then stale code callback arrives late.
	queued[1]()
	queued[0]()
	if tab.CategoryID != "work_docs" || len(tab.Filtered) != 15 || tab.CategoryHasMore {
		t.Fatalf("stale async load corrupted active category: id=%s len=%d hasMore=%v", tab.CategoryID, len(tab.Filtered), tab.CategoryHasMore)
	}
}

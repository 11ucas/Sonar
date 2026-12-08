package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/egoist/mygo/ui"
)

func newRecentTestApp(t *testing.T) (*App, string, time.Time) {
	t.Helper()
	home := t.TempDir()
	cfg := config.Default()
	cfg.Language = "zh-CN"
	cfg.IndexRoots = []string{home}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	eng.Recent = recent.New(recent.Options{
		Store:       eng.Store,
		Local:       mustLocalProvider(t, eng),
		IgnoreNames: cfg.IgnoreNames,
		RootsFn:     func() []string { return []string{home} },
		NowFn:       func() time.Time { return now },
	})

	app := NewApp(eng, home)
	app.recentNowFn = func() time.Time { return now }
	return app, home, now
}

func mustLocalProvider(t *testing.T, eng *engine.Engine) provider.FileProvider {
	t.Helper()
	p, ok := eng.Registry.Get(provider.LocalHostID)
	if !ok {
		t.Fatal("missing local provider")
	}
	return p
}

func TestRecentViewStartupSidebarSectionsSubTabsAndHistory(t *testing.T) {
	app, home, now := newRecentTestApp(t)

	// Startup defaults to Home directory, not Recent.
	tab := app.curTab()
	if tab.CategoryID != "" || tab.Dir != home {
		t.Fatalf("startup should land on home directory %q, got CategoryID=%q Dir=%q", home, tab.CategoryID, tab.Dir)
	}

	subDir := filepath.Join(home, "docs")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fJustNow := filepath.Join(subDir, "alpha.md")
	fToday := filepath.Join(subDir, "beta.txt")
	fWeek := filepath.Join(subDir, "gamma.pdf")
	fExpired := filepath.Join(subDir, "ancient.txt")

	for _, f := range []string{fJustNow, fToday, fWeek, fExpired} {
		if err := os.WriteFile(f, []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Set mtimes for Recently Modified verification.
	_ = os.Chtimes(fJustNow, now.Add(-2*time.Minute), now.Add(-2*time.Minute))
	_ = os.Chtimes(fToday, now.Add(-3*time.Hour), now.Add(-3*time.Hour))
	_ = os.Chtimes(fWeek, now.Add(-3*24*time.Hour), now.Add(-3*24*time.Hour))
	_ = os.Chtimes(fExpired, now.Add(-10*24*time.Hour), now.Add(-10*24*time.Hour))

	// Record explicit opens in Sonar store.
	ctx := context.Background()
	_ = app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, fJustNow, now.Add(-2*time.Minute))
	_ = app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, fToday, now.Add(-6*time.Hour))
	_ = app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, fWeek, now.Add(-4*24*time.Hour))
	_ = app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, fExpired, now.Add(-9*24*time.Hour))

	// Render sidebar: "最近使用" appears above "主目录" on Local host.
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	recentRect, okRecent := tt.Find("最近使用")
	homeRect, okHome := tt.Find("主目录")
	if !okRecent || !okHome {
		t.Fatalf("expected 最近使用 (%v) and 主目录 (%v) in sidebar", okRecent, okHome)
	}
	if recentRect.Y >= homeRect.Y {
		t.Fatalf("expected 最近使用 (Y=%v) above 主目录 (Y=%v)", recentRect.Y, homeRect.Y)
	}

	// Click into 最近使用 -> defaults to 最近打开 and pushes Home onto BackStack.
	app.navigateRecent(tab, recent.TabOpened, true)
	if !tab.recentView() || tab.RecentTab != recent.TabOpened {
		t.Fatalf("expected recent view on TabOpened, got cat=%q sub=%v", tab.CategoryID, tab.RecentTab)
	}
	if len(tab.RecentSections) != 3 {
		t.Fatalf("expected 3 time sections (JustNow/Today/ThisWeek), got %d", len(tab.RecentSections))
	}
	if len(tab.Filtered) != 3 {
		t.Fatalf("expected 3 files within 7 days (expired excluded), got %d", len(tab.Filtered))
	}
	if tab.Filtered[0].Name != "alpha.md" || tab.Filtered[1].Name != "beta.txt" || tab.Filtered[2].Name != "gamma.pdf" {
		t.Fatalf("unexpected section order: %+v", tab.Filtered)
	}

	// Render List view: verify sub-tabs, dynamic time column, and section headers with counts.
	tt.Frame()
	for _, want := range []string{"最近打开", "最近添加", "最近修改", "打开时间 ↓", "刚刚 · 1", "今天 · 1", "本周 · 1"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in recent list view", want)
		}
	}

	// Tree view falls back to List view inside Recent.
	app.SetViewModeForTab(tab, ViewTree)
	if app.effectiveViewMode(tab) != ViewList {
		t.Fatalf("expected ViewTree to fall back to ViewList in recent view, got %v", app.effectiveViewMode(tab))
	}

	// Sorting is locked in Recent view.
	origFirst := tab.Filtered[0].Path
	app.toggleSortForTab(tab, SortName)
	if tab.Filtered[0].Path != origFirst {
		t.Fatalf("sort should remain locked in recent view")
	}

	// Filtering keeps empty sections hidden and updates counts.
	tab.FilterText = "beta"
	app.scheduleCategoryFilter(tab)
	if len(tab.RecentSections) != 1 || tab.RecentSections[0].Kind != recent.SectionToday || len(tab.Filtered) != 1 {
		t.Fatalf("expected only Today section with beta.txt after filter, got sections=%+v filtered=%+v", tab.RecentSections, tab.Filtered)
	}

	// Switching sub-tab preserves FilterText and updates dynamic time column.
	app.setRecentSubTab(tab, recent.TabModified)
	if tab.RecentTab != recent.TabModified {
		t.Fatalf("expected TabModified, got %v", tab.RecentTab)
	}
	if tab.FilterText != "beta" {
		t.Fatalf("expected FilterText to be preserved across sub-tab switch, got %q", tab.FilterText)
	}
	tt.Frame()
	if !tt.HasText("修改时间 ↓") {
		t.Fatal("expected 修改时间 ↓ column header on 最近修改 tab")
	}

	// Grid view renders sectioned grid cleanly without panicking.
	tab.FilterText = ""
	app.scheduleCategoryFilter(tab)
	app.SetViewModeForTab(tab, ViewGrid)
	tt.Frame()
	if !tt.HasText("刚刚 · 1") || !tt.HasText("今天 · 1") || !tt.HasText("本周 · 1") {
		t.Fatal("expected all three section headers in grid view")
	}

	// Navigate away (Reveal in Folder) -> Back returns to Recent on TabModified -> Back returns to Home -> Forward returns to Recent.
	app.navigateTo(tab, provider.LocalHostID, subDir, "alpha.md")
	if tab.recentView() || tab.Dir != subDir {
		t.Fatalf("expected directory navigation to %q, got cat=%q dir=%q", subDir, tab.CategoryID, tab.Dir)
	}
	app.goBack(tab)
	if !tab.recentView() || tab.RecentTab != recent.TabModified {
		t.Fatalf("expected Back to restore recent view on TabModified, got cat=%q sub=%v", tab.CategoryID, tab.RecentTab)
	}
	app.goBack(tab)
	if tab.recentView() || tab.Dir != home {
		t.Fatalf("expected second Back to return to Home %q, got cat=%q dir=%q", home, tab.CategoryID, tab.Dir)
	}
	app.goForward(tab)
	if !tab.recentView() || tab.RecentTab != recent.TabModified {
		t.Fatalf("expected Forward to return to recent view on TabModified, got cat=%q sub=%v", tab.CategoryID, tab.RecentTab)
	}
}

func TestRecentOpenRecordingExplicitOnlyAndNoJumpInPlace(t *testing.T) {
	app, home, now := newRecentTestApp(t)
	openedPath := ""
	app.openPathFn = func(p string) error {
		openedPath = p
		return nil
	}

	fAuto := filepath.Join(home, "autopreview.txt")
	fExplicit := filepath.Join(home, "explicit.txt")
	fPreviewTab := filepath.Join(home, "previewtab.txt")
	for _, f := range []string{fAuto, fExplicit, fPreviewTab} {
		if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Passive AutoPreview on selection must NOT record an open.
	tab := app.curTab()
	app.loadDirInternal(tab, provider.LocalHostID, home, fAuto)
	tab.AutoPreview = true
	tab.ShowPreview = true
	app.syncPreviewForTab(tab)
	time.Sleep(50 * time.Millisecond)

	recs, err := app.eng.Store.ListRecentOpens(context.Background(), string(provider.LocalHostID), now.Add(-recent.WeekWindow), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 0 {
		t.Fatalf("passive AutoPreview must not record opens, got %+v", recs)
	}

	// Seed fAuto older (2h ago) and fExplicit older (1h ago) in store.
	_ = app.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, fAuto, now.Add(-2*time.Hour))
	_ = app.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, fExplicit, now.Add(-1*time.Hour))

	// Enter 最近使用 -> fExplicit is first (1h ago), fAuto is second (2h ago).
	app.navigateRecent(tab, recent.TabOpened, true)
	if len(tab.Filtered) != 2 || tab.Filtered[0].Path != fExplicit || tab.Filtered[1].Path != fAuto {
		t.Fatalf("unexpected initial order: %+v", tab.Filtered)
	}

	// Advance clock and explicitly open fAuto from inside 最近打开.
	// List must NOT jump immediately, while DB gets the new timestamp and manual refresh reorders it to the top.
	now = now.Add(10 * time.Minute)
	app.recentNowFn = func() time.Time { return now }
	app.eng.Recent = recent.New(recent.Options{
		Store:   app.eng.Store,
		Local:   mustLocalProvider(t, app.eng),
		RootsFn: func() []string { return []string{home} },
		NowFn:   func() time.Time { return now },
	})

	app.openEntry(tab, tab.Filtered[1])
	if openedPath != fAuto {
		t.Fatalf("expected OS open of %q, got %q", fAuto, openedPath)
	}
	// Still in original order before refresh (no mid-click row jump).
	if tab.Filtered[0].Path != fExplicit {
		t.Fatalf("row should not jump immediately on in-place open")
	}

	// Explicit preview tab also records open.
	app.openFileInNewPreviewTab(provider.Entry{
		HostID: provider.LocalHostID,
		Path:   fPreviewTab,
		Name:   filepath.Base(fPreviewTab),
	})

	// Wait briefly for RecordOpenAsync goroutines, then refresh.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		recs, _ = app.eng.Store.ListRecentOpens(context.Background(), string(provider.LocalHostID), now.Add(-recent.WeekWindow), 10)
		if len(recs) >= 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	app.loadRecentItems(tab, false)
	if len(tab.Filtered) != 3 {
		t.Fatalf("expected 3 opened files after refresh, got %d", len(tab.Filtered))
	}
	// Both fAuto and fPreviewTab were opened at `now` (JustNow), ahead of fExplicit (Today).
	if tab.RecentSections[0].Kind != recent.SectionJustNow || len(tab.RecentSections[0].Items) != 2 {
		t.Fatalf("expected 2 items in JustNow after refresh, got %+v", tab.RecentSections)
	}
}

func TestRecentSidebarHiddenOnRemoteHost(t *testing.T) {
	app, _, _ := newRecentTestApp(t)
	tab := app.curTab()
	tab.HostID = provider.HostID("ssh:remote-box")

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("最近使用") {
		t.Fatal("最近使用 should be hidden when viewing a remote host")
	}
}

func TestRecentOpenInNewTabAndSplit(t *testing.T) {
	app, _, _ := newRecentTestApp(t)
	initialPaneID := app.activeDirPaneID

	nt := app.openRecentInNewTab(initialPaneID, recent.TabOpened)
	if nt == nil || !nt.recentView() || nt.RecentTab != recent.TabOpened {
		t.Fatalf("expected new recent tab on TabOpened, got %+v", nt)
	}
	if nt.Title() != "最近使用" {
		t.Fatalf("expected tab title 最近使用, got %q", nt.Title())
	}

	newPane := app.splitDirWithRecent(initialPaneID, SplitHorizontal)
	if newPane == nil || newPane.activeTab() == nil || !newPane.activeTab().recentView() {
		t.Fatalf("expected split pane with recent tab")
	}

	// Verify keyboard Down / Up handling renders cleanly on empty recent view.
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
}

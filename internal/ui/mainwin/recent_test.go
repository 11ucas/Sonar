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
	"github.com/11ucas/sonar/internal/shortcut"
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

	// Onboarding shows Favorites and Recently Added sections on Local host.
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	onb := openOnboardingForTest(t, app, tt)
	if !tt.HasText("常用位置") || !tt.HasText("最近添加") {
		t.Fatalf("expected 常用位置 and 最近添加 sections on Onboarding; texts=%q", tt.Texts())
	}
	if !tt.HasText("主目录") {
		t.Fatalf("expected 主目录 favorite card on Onboarding; texts=%q", tt.Texts())
	}
	app.closeDirTab(app.activeDirPane().ID, onb.ID)
	tt.Frame()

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

	// Render List view: verify top-right sub-tab dropdown capsule, dynamic time column, and section headers with counts.
	tt.Frame()
	for _, want := range []string{"最近打开", "打开时间 ↓", "刚刚 · 1", "24 小时内 · 1", "7 天内 · 1"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in recent list view", want)
		}
	}
	if capsuleRect, ok := tt.Find("最近打开"); !ok || capsuleRect.Y >= dirPaneTabsHeaderHeight {
		t.Fatalf("expected top-right sub-tab dropdown capsule in topbar (< %v), got ok=%v rect=%+v", dirPaneTabsHeaderHeight, ok, capsuleRect)
	}
	if tt.HasText("最近添加") || tt.HasText("最近修改") {
		t.Fatalf("did not expect inactive recent sub-tab labels before opening dropdown, got %q", tt.Texts())
	}
	if err := tt.Click("最近打开"); err != nil {
		t.Fatalf("click recent sub-tab capsule: %v", err)
	}
	tt.Frame()
	if !tab.RecentMenuOpen {
		t.Fatalf("expected recent sub-tab dropdown menu to open")
	}
	for _, want := range []string{"最近打开", "最近添加", "最近修改"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q inside recent sub-tab dropdown menu", want)
		}
	}
	if err := tt.Click("最近添加"); err != nil {
		t.Fatalf("click 最近添加 in dropdown: %v", err)
	}
	tt.Frame()
	if tab.RecentTab != recent.TabAdded || tab.RecentMenuOpen {
		t.Fatalf("expected TabAdded and closed dropdown after selection, got tab=%v open=%v", tab.RecentTab, tab.RecentMenuOpen)
	}
	if err := tt.Click("最近添加"); err != nil {
		t.Fatalf("reopen recent sub-tab dropdown: %v", err)
	}
	tt.Frame()
	if err := tt.Click("最近打开"); err != nil {
		t.Fatalf("switch back to 最近打开 in dropdown: %v", err)
	}
	tt.Frame()
	if tab.RecentTab != recent.TabOpened {
		t.Fatalf("expected TabOpened after switching back, got %v", tab.RecentTab)
	}
	if !tt.HasText("今天 14:58") || !tt.HasText("2026-12-04 15:00") {
		t.Fatalf("expected calendar time labels in recent rows, got %q", tt.Texts())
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
	if !tt.HasText("今天 12:00") {
		t.Fatalf("expected modified time in recent rows, got %q", tt.Texts())
	}

	// Grid view renders sectioned grid cleanly without panicking.
	tab.FilterText = ""
	app.scheduleCategoryFilter(tab)
	app.SetViewModeForTab(tab, ViewGrid)
	tt.Frame()
	if !tt.HasText("刚刚 · 1") || !tt.HasText("24 小时内 · 1") || !tt.HasText("7 天内 · 1") {
		t.Fatal("expected all three section headers in grid view")
	}
	if !tt.HasText("7 B") {
		t.Fatalf("expected recent grid file metadata, got %q", tt.Texts())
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

func TestRecentSidebarStaysGlobalOnRemoteHost(t *testing.T) {
	app, _, _ := newRecentTestApp(t)
	tab := app.curTab()
	tab.HostID = provider.HostID("ssh:remote-box")

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("最近添加") {
		t.Fatal("最近添加 should stay visible in global Onboarding while viewing a remote host")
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

func TestRecentContextMenuReadOnlyAndCopy(t *testing.T) {
	app, home, now := newRecentTestApp(t)
	archiveDir := filepath.Join(home, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "recent-read-only.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = app.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, path, now.Add(-time.Minute))

	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, true)
	addDirectoryTab(app, provider.LocalHostID, archiveDir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.RightClick("recent-read-only.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("recent file context menu did not open")
	}
	for _, want := range []string{
		app.t("menu.open"),
		app.t("menu.open_to"),
		app.t("menu.copy"),
		app.t("menu.more"),
	} {
		if !menuHasLabel(menu, want) {
			t.Fatalf("expected read-only menu item %q, got %v", want, menu)
		}
	}
	for _, unwanted := range []string{
		app.t("menu.cut"),
		app.t("menu.move_to_tab"),
		app.t("menu.rename"),
		app.t("menu.trash"),
		app.t("menu.finder_tags"),
		app.t("icloud.menu_evict"),
	} {
		if menuHasLabel(menu, unwanted) {
			t.Fatalf("recent menu must not expose mutating item %q, got %v", unwanted, menu)
		}
	}
	if err := tt.ChooseMenuItem(app.t("menu.more"), app.t("menu.finder_tags")); err == nil {
		t.Fatalf("recent menu must not expose Finder tags inside More")
	}
	tt.CloseMenu()
	tt.Frame()

	// Preview tab action stays available in the Open In submenu.
	if err := tt.RightClick("recent-read-only.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.open_to"), app.t("menu.open_preview_tab")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.RightClick("recent-read-only.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.copy")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cb := app.clipboard; cb == nil || cb.IsCut || len(cb.Paths) != 1 || cb.Paths[0] != path {
		t.Fatalf("expected read-only copy to target %q, got %+v", path, cb)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("copy must not modify the source file: %v", err)
	}

	// Copy Full Path lives in the More submenu.
	if err := tt.RightClick("recent-read-only.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.more"), app.t("menu.copy_path")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != path {
		t.Fatalf("expected copied path %q, got %q", path, got)
	}

	// Show in Folder lives in the More submenu and leaves the read-only view.
	if err := tt.RightClick("recent-read-only.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.more"), app.t("menu.reveal_in_folder")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.Dir != home {
		t.Fatalf("expected reveal in folder to navigate to %q, got %q", home, tab.Dir)
	}
}

func TestRecentReadOnlyMutationShortcuts(t *testing.T) {
	app, home, now := newRecentTestApp(t)
	path := filepath.Join(home, "recent-shortcuts.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = app.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, path, now.Add(-time.Minute))

	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, true)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("recent-shortcuts.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyX)
	tt.Frame()
	if app.clipboard != nil {
		t.Fatalf("cut must be ignored in recent view, got %+v", app.clipboard)
	}

	tt.Key(0, ui.KeyF2)
	tt.Frame()
	if app.dialogOpen {
		t.Fatal("rename must be ignored in recent view")
	}

	tt.Key(0, ui.KeyDelete)
	tt.Frame()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("trash must be ignored in recent view: %v", err)
	}

	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if cb := app.clipboard; cb == nil || cb.IsCut || len(cb.Paths) != 1 || cb.Paths[0] != path {
		t.Fatalf("copy must remain available in recent view, got %+v", cb)
	}
}

func TestRecentReadOnlyDragDoesNotMoveFile(t *testing.T) {
	app, home, now := newRecentTestApp(t)
	archiveDir := filepath.Join(home, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "recent-drag.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = app.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, path, now.Add(-time.Minute))

	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, true)
	addDirectoryTab(app, provider.LocalHostID, archiveDir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	item, ok := tt.Find("recent-drag.txt")
	if !ok {
		t.Fatal("expected recent-drag.txt in recent view")
	}
	tabRect, ok := tt.Find("archive")
	if !ok {
		t.Fatal("expected archive tab")
	}

	tt.Press(item.X+10, item.Y+item.H/2)
	tt.Frame()
	tt.Move(item.X+25, item.Y+item.H/2)
	tt.Frame()
	tt.Move(tabRect.X+tabRect.W/2, tabRect.Y+tabRect.H/2)
	tt.Frame()
	tt.Release(tabRect.X+tabRect.W/2, tabRect.Y+tabRect.H/2)
	tt.Frame()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("recent drag must not remove the source file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(archiveDir, "recent-drag.txt")); !os.IsNotExist(err) {
		t.Fatalf("recent drag must not move the file into another tab, stat err=%v", err)
	}
}

func TestRegularDirectoryContextMenuRemainsWritable(t *testing.T) {
	app, home, _ := newRecentTestApp(t)
	archiveDir := filepath.Join(home, "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "regular.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	tab := app.curTab()
	app.loadDirInternal(tab, provider.LocalHostID, home, "regular.txt")
	addDirectoryTab(app, provider.LocalHostID, archiveDir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.RightClick("regular.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	for _, want := range []string{
		app.t("menu.cut"),
		app.t("menu.move_to_tab"),
		app.t("menu.rename"),
		app.t("menu.trash"),
	} {
		if !menuHasLabel(menu, want) {
			t.Fatalf("expected regular directory menu item %q, got %v", want, menu)
		}
	}
}

func TestRecentViewBlocksTagEditing(t *testing.T) {
	app, home, _ := newRecentTestApp(t)
	if !app.eng.NativeTagsSupported(provider.LocalHostID) {
		t.Skip("Finder tags are not supported on this host")
	}
	path := filepath.Join(home, "tagged.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, true)
	app.openNativeTagPicker(tab, provider.Entry{
		HostID:          provider.LocalHostID,
		Path:            path,
		Name:            "tagged.txt",
		NativeTagsKnown: true,
	})
	if app.nativeTagPickerOpen {
		t.Fatal("recent view must not open the Finder tag picker")
	}
}

func TestRecentTopbarInlineSearch(t *testing.T) {
	app, home, now := newRecentTestApp(t)
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)

	alphaPath := filepath.Join(home, "alpha.md")
	betaPath := filepath.Join(home, "beta.txt")
	for _, path := range []string{alphaPath, betaPath} {
		if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(alphaPath, now, now.Add(-1*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(betaPath, now, now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, alphaPath, now.Add(-1*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, betaPath, now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}

	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, true)

	tt := ui.NewTester(app.View, 800, 650)
	tt.Frame()

	// Standalone full-width filter bar below the topbar must not be rendered.
	if tt.HasText(app.t("recent.filter_placeholder")) {
		t.Fatal("recent view must not render the standalone filter bar below the topbar")
	}

	searchTip := app.tf("recent.find_tip", app.ShortcutDisplay(shortcut.ActionFind))
	searchBtn, ok := tt.AccessByRole(ui.RoleButton, searchTip)
	if !ok {
		t.Fatalf("expected topbar search button %q in recent view", searchTip)
	}
	if searchBtn.Bounds.Y >= dirPaneTabsHeaderHeight {
		t.Fatalf("recent search button should sit in the feature bar: %+v", searchBtn.Bounds)
	}
	if tab.SearchOpen {
		t.Fatal("recent inline search should start collapsed")
	}

	// Click search button to expand capsule and focus input.
	if err := tt.Click(searchTip); err != nil {
		t.Fatal(err)
	}
	if !tab.SearchOpen || !tt.Focused(app.t("recent.find")) {
		t.Fatal("clicking recent search button should open and focus the topbar search input")
	}

	// Typing filters recent items and sections in real time.
	tt.Type("beta")
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "beta.txt" {
		t.Fatalf("expected beta.txt after typing query, got %+v", tab.Filtered)
	}
	if len(tab.RecentSections) != 1 || tab.RecentSections[0].Kind != recent.SectionToday {
		t.Fatalf("expected only Today section after filter, got %+v", tab.RecentSections)
	}

	// Escape closes search, clears query, and restores all recent items.
	tt.Key(0, ui.KeyEscape)
	if tab.SearchOpen || tab.FilterText != "" || len(tab.Filtered) != 2 {
		t.Fatalf("Escape did not close and restore recent items: open=%v query=%q filtered=%d", tab.SearchOpen, tab.FilterText, len(tab.Filtered))
	}

	// Cmd+F opens search again, and close button closes and clears it.
	tt.Key(ui.Cmd, ui.KeyF)
	if !tab.SearchOpen || !tt.Focused(app.t("recent.find")) {
		t.Fatal("Cmd+F should open and focus recent search input")
	}
	tt.Type("beta")
	if len(tab.Filtered) != 1 {
		t.Fatalf("expected 1 filtered item after Cmd+F + Type, got %d", len(tab.Filtered))
	}
	if err := tt.Click(app.t("recent.close_search")); err != nil {
		t.Fatal(err)
	}
	if tab.SearchOpen || tab.FilterText != "" || len(tab.Filtered) != 2 {
		t.Fatalf("close button did not close and clear recent search: open=%v query=%q filtered=%d", tab.SearchOpen, tab.FilterText, len(tab.Filtered))
	}

	// Clicking outside while query is empty collapses the search capsule.
	tt.Key(ui.Cmd, ui.KeyF)
	if !tab.SearchOpen {
		t.Fatal("Cmd+F should open recent search")
	}
	tt.ClickAt(40, 200)
	tt.Frame()
	if tab.SearchOpen {
		t.Fatal("clicking outside empty recent search should collapse it")
	}
}

func menuHasLabel(menu []string, want string) bool {
	for _, label := range menu {
		if label == want {
			return true
		}
	}
	return false
}

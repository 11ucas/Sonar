package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/egoist/mygo/ui"
)

func captureWindowTargets(app *App) *[]WindowTarget {
	var opened []WindowTarget
	app.SetOpenWindowHandler(func(target WindowTarget) {
		opened = append(opened, target)
	})
	return &opened
}

func TestOpenInNewWindowFromFileDirectoryMenus(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangZH)
	opened := captureWindowTargets(app)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	label := app.t("menu.open_new_window")

	nestedDir := filepath.Join(dirA, "nested_dir")
	smallFile := filepath.Join(dirA, "a_small.txt")
	sourceTab := app.curTab()
	sourceTabs := app.totalTabCount()

	// 1. A single folder row opens that folder in a new window.
	if err := tt.RightClick("nested_dir"); err != nil {
		t.Fatalf("right click nested_dir: %v", err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.t("menu.open_to")) {
		t.Fatalf("folder menu missing %q submenu: %v", app.t("menu.open_to"), tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.open_to"), label); err != nil {
		t.Fatalf("choose %s -> %q on folder: %v", app.t("menu.open_to"), label, err)
	}
	tt.Frame()
	if len(*opened) != 1 {
		t.Fatalf("expected one new-window request, got %+v", *opened)
	}
	got := (*opened)[0]
	if got.kind != windowTargetDirectory || got.hostID != provider.LocalHostID || got.dir != nestedDir {
		t.Fatalf("folder target = %+v, want directory %s", got, nestedDir)
	}
	if app.totalTabCount() != sourceTabs || app.curTab() != sourceTab || app.curTab().Dir != dirA {
		t.Fatalf("folder action mutated source window: tabs=%d tab=%p dir=%s", app.totalTabCount(), app.curTab(), app.curTab().Dir)
	}

	// 2. A regular file does not expose the action, even inside Open In.
	if err := tt.RightClick("a_small.txt"); err != nil {
		t.Fatalf("right click a_small.txt: %v", err)
	}
	tt.Frame()
	if menuHasLabel(tt.Menu(), label) {
		t.Fatalf("file menu must not expose %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.open_to"), label); err == nil {
		t.Fatalf("file Open In submenu must not expose %q", label)
	}
	tt.CloseMenu()
	tt.Frame()

	// 3. Multi-selection does not expose the action, even when a folder is selected.
	tab := app.curTab()
	tab.SelectedSet = map[string]bool{nestedDir: true, smallFile: true}
	tab.SelectedIdx = 0
	tt.Frame()
	if err := tt.RightClick("nested_dir"); err != nil {
		t.Fatalf("right click multi-selection: %v", err)
	}
	tt.Frame()
	if menuHasLabel(tt.Menu(), label) {
		t.Fatalf("multi-selection menu must not expose %q: %v", label, tt.Menu())
	}
	if menuHasLabel(tt.Menu(), app.t("menu.open_to")) {
		t.Fatalf("multi-selection menu must not expose %q: %v", app.t("menu.open_to"), tt.Menu())
	}
	tt.CloseMenu()
	tab.SelectedSet = nil
	tab.SelectedIdx = -1
	tt.Frame()

	// 4. The directory blank area opens the current directory.
	tt.RightClickAt(700, 560)
	tt.Frame()
	if !menuHasLabel(tt.Menu(), label) {
		t.Fatalf("directory background menu missing %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %q on directory background: %v", label, err)
	}
	tt.Frame()
	if len(*opened) != 2 {
		t.Fatalf("expected two new-window requests, got %+v", *opened)
	}
	got = (*opened)[1]
	if got.kind != windowTargetDirectory || got.hostID != provider.LocalHostID || got.dir != dirA {
		t.Fatalf("background target = %+v, want directory %s", got, dirA)
	}
}

func TestOpenInNewWindowFromSubcolumnAndExcludesMacApp(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "folder1", "sub_dir")
	appDir := filepath.Join(root, "Demo.app")
	for _, dir := range []string{nested, appDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	app, _, _ := newTabMoveTestApp(t, root, i18n.LangZH)
	app.SetChromePlatform("darwin")
	opened := captureWindowTargets(app)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	label := app.t("menu.open_new_window")

	// App bundles keep their package actions and do not expose a directory window.
	if err := tt.RightClick("Demo"); err != nil {
		t.Fatalf("right click Demo app bundle: %v", err)
	}
	tt.Frame()
	if menuHasLabel(tt.Menu(), label) {
		t.Fatalf("app bundle menu must not expose %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.open_to"), label); err == nil {
		t.Fatalf("app bundle Open In submenu must not expose %q", label)
	}
	tt.CloseMenu()
	tt.Frame()

	// Expanding a folder into Miller columns exposes the same action for nested folders.
	if err := tt.Click("folder1"); err != nil {
		t.Fatalf("click folder1: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !app.curTab().MultiCol.Active {
		t.Fatal("expected multi-column browsing to be active")
	}
	if err := tt.RightClick("sub_dir"); err != nil {
		t.Fatalf("right click subcolumn folder sub_dir: %v", err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.t("menu.open_to")) {
		t.Fatalf("subcolumn folder menu missing %q submenu: %v", app.t("menu.open_to"), tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.open_to"), label); err != nil {
		t.Fatalf("choose %s -> %q on subcolumn folder: %v", app.t("menu.open_to"), label, err)
	}
	tt.Frame()
	if len(*opened) != 1 {
		t.Fatalf("expected one subcolumn window target, got %+v", *opened)
	}
	if got := (*opened)[0]; got.kind != windowTargetDirectory || got.hostID != provider.LocalHostID || got.dir != nested {
		t.Fatalf("subcolumn target = %+v, want %s", got, nested)
	}
}

func TestOpenInNewWindowFromDirectoryAndVirtualTabs(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangZH)
	opened := captureWindowTargets(app)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	label := app.t("menu.open_new_window")

	clickTabMenu := func(tab *Tab) []string {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(tab))
		if !ok {
			t.Fatalf("expected tab %q in feature bar", app.tabDisplayTitle(tab))
		}
		tt.RightClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		tt.Frame()
		menu := append([]string(nil), tt.Menu()...)
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("choose %q on tab %q: %v (menu=%v)", label, app.tabDisplayTitle(tab), err, menu)
		}
		tt.Frame()
		return menu
	}

	// 1. Top directory tab duplicates its directory target.
	rootTab := app.curTab()
	sourceTabs := app.totalTabCount()
	menu := clickTabMenu(rootTab)
	if !menuHasLabel(menu, label) {
		t.Fatalf("directory tab menu missing %q: %v", label, menu)
	}
	if len(*opened) != 1 {
		t.Fatalf("expected one new-window request, got %+v", *opened)
	}
	if got := (*opened)[0]; got.kind != windowTargetDirectory || got.hostID != provider.LocalHostID || got.dir != dirA {
		t.Fatalf("top tab target = %+v, want directory %s", got, dirA)
	}
	if app.totalTabCount() != sourceTabs || app.curTab() != rootTab || app.curTab().Dir != dirA {
		t.Fatalf("top tab action mutated source window: tabs=%d tab=%p", app.totalTabCount(), app.curTab())
	}

	// 2. A Recent tab preserves its selected sub-tab.
	recentTab := app.openRecentInNewTab(app.activeDirPaneID, recent.TabModified)
	if recentTab == nil {
		t.Fatal("failed to open Recent tab")
	}
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	beforeRecentTabs := app.totalTabCount()
	menu = clickTabMenu(recentTab)
	if !menuHasLabel(menu, label) {
		t.Fatalf("Recent tab menu missing %q: %v", label, menu)
	}
	got := (*opened)[1]
	if got.kind != windowTargetRecent || got.hostID != provider.LocalHostID || got.recentTab != recent.TabModified {
		t.Fatalf("Recent tab target = %+v, want Recent(modified)", got)
	}
	if app.totalTabCount() != beforeRecentTabs || !recentTab.recentView() || recentTab.RecentTab != recent.TabModified {
		t.Fatalf("Recent tab action mutated source: tabs=%d recent=%v subtab=%v", app.totalTabCount(), recentTab.recentView(), recentTab.RecentTab)
	}

	// 3. A directory tab inside a split pane uses the same action and keeps both panes intact.
	nestedDir := filepath.Join(dirA, "nested_dir")
	app.splitDirWithEntry(app.activeDirPaneID, provider.Entry{
		HostID: provider.LocalHostID, Path: nestedDir, Name: "nested_dir", IsDir: true,
	}, SplitHorizontal)
	tt.Frame()
	tt.Frame()
	if app.dirPaneCount() != 2 {
		t.Fatalf("expected split panes after split, got %d", app.dirPaneCount())
	}
	splitTab := app.curTab()
	beforeSplitTabs := app.totalTabCount()
	menu = clickTabMenu(splitTab)
	if !menuHasLabel(menu, label) {
		t.Fatalf("split pane tab menu missing %q: %v", label, menu)
	}
	if got := (*opened)[2]; got.kind != windowTargetDirectory || got.dir != nestedDir {
		t.Fatalf("split tab target = %+v, want %s", got, nestedDir)
	}
	if app.dirPaneCount() != 2 || app.totalTabCount() != beforeSplitTabs || app.curTab() != splitTab {
		t.Fatalf("split tab action mutated source panes: panes=%d tabs=%d", app.dirPaneCount(), app.totalTabCount())
	}
}

func TestOpenInNewWindowFromSidebarFavoritesAndRecent(t *testing.T) {
	app, dirA, dirB, _ := newDirSplitTestApp(t, i18n.LangZH)
	opened := captureWindowTargets(app)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	label := app.t("menu.open_new_window")
	sourceTab := app.curTab()

	// 1. Sidebar favorite opens its directory while the source tab stays put.
	if err := tt.RightClick("beta"); err != nil {
		t.Fatalf("right click favorite beta: %v", err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), label) {
		t.Fatalf("favorite menu missing %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %q on favorite: %v", label, err)
	}
	tt.Frame()
	if len(*opened) != 1 {
		t.Fatalf("expected favorite window target, got %+v", *opened)
	}
	if got := (*opened)[0]; got.kind != windowTargetDirectory || got.hostID != provider.LocalHostID || got.dir != dirB {
		t.Fatalf("favorite target = %+v, want %s", got, dirB)
	}
	if app.curTab() != sourceTab || sourceTab.Dir != dirA {
		t.Fatalf("favorite action mutated source tab")
	}

	// 2. Sidebar Recent opens the default Recent view in a new window.
	recentLabel := app.t("sidebar.recent")
	if err := tt.RightClick(recentLabel); err != nil {
		t.Fatalf("right click sidebar Recent: %v", err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), label) {
		t.Fatalf("sidebar Recent menu missing %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %q on sidebar Recent: %v", label, err)
	}
	tt.Frame()
	if len(*opened) != 2 {
		t.Fatalf("expected sidebar Recent window target, got %+v", *opened)
	}
	if got := (*opened)[1]; got.kind != windowTargetRecent || got.hostID != provider.LocalHostID || got.recentTab != recent.TabOpened {
		t.Fatalf("sidebar Recent target = %+v, want Recent(opened)", got)
	}
	if app.curTab() != sourceTab || sourceTab.recentView() || sourceTab.Dir != dirA {
		t.Fatalf("sidebar Recent action mutated source tab")
	}

	// 3. Sidebar trash, when shown on this platform, opens its directory.
	trashLabel := app.t("sidebar.trash")
	if _, ok := tt.Find(trashLabel); ok {
		if err := tt.RightClick(trashLabel); err != nil {
			t.Fatalf("right click sidebar trash: %v", err)
		}
		tt.Frame()
		if !menuHasLabel(tt.Menu(), label) {
			t.Fatalf("trash menu missing %q: %v", label, tt.Menu())
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("choose %q on trash: %v", label, err)
		}
		tt.Frame()
		if len(*opened) != 3 {
			t.Fatalf("expected trash window target, got %+v", *opened)
		}
		got := (*opened)[2]
		want := cleanPathForHost(provider.LocalHostID, app.trashDir())
		if got.kind != windowTargetDirectory || got.dir != want {
			t.Fatalf("trash target = %+v, want %s", got, want)
		}
	}
}

func TestOpenInNewWindowForNativeTagSidebarAndTab(t *testing.T) {
	app, _, _, _ := newNativeTagUIApp(t)
	opened := captureWindowTargets(app)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	label := app.t("menu.open_new_window")
	tag := app.nativeTags[0]

	// 1. Sidebar Finder tag opens the tag collection.
	if err := tt.RightClick("#" + tag.Name); err != nil {
		t.Fatalf("right click sidebar native tag: %v", err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), label) {
		t.Fatalf("native tag sidebar menu missing %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %q on native tag sidebar: %v", label, err)
	}
	tt.Frame()
	if len(*opened) != 1 {
		t.Fatalf("expected native tag window target, got %+v", *opened)
	}
	got := (*opened)[0]
	if got.kind != windowTargetNativeTag || got.hostID != provider.LocalHostID || got.tag.Key != tag.Key || got.tag.Name != tag.Name {
		t.Fatalf("sidebar native tag target = %+v, want %+v", got, tag)
	}
	if app.curTab().nativeTagView() {
		t.Fatalf("sidebar native tag action must not navigate source tab")
	}

	// 2. A Finder tag directory tab copies that tag instead of its fallback home directory.
	tab := app.curTab()
	app.navigateNativeTag(tab, tag)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(tab))
	if !ok {
		t.Fatalf("expected native tag tab %q in feature bar", app.tabDisplayTitle(tab))
	}
	tt.RightClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if !menuHasLabel(tt.Menu(), label) {
		t.Fatalf("native tag tab menu missing %q: %v", label, tt.Menu())
	}
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %q on native tag tab: %v", label, err)
	}
	tt.Frame()
	if len(*opened) != 2 {
		t.Fatalf("expected two native tag targets, got %+v", *opened)
	}
	got = (*opened)[1]
	if got.kind != windowTargetNativeTag || got.hostID != provider.LocalHostID || got.tag.Key != tag.Key {
		t.Fatalf("tab native tag target = %+v, want key %q", got, tag.Key)
	}
	if !tab.nativeTagView() || tab.NativeTagKey != tag.Key {
		t.Fatalf("native tag tab action mutated source tab: category=%q key=%q", tab.CategoryID, tab.NativeTagKey)
	}
}

func TestWindowTargetsInitializeIndependentWindows(t *testing.T) {
	// 1. Directory target: synchronous and deferred constructors seed the first tab directly.
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangZH)
	nestedDir := filepath.Join(dirA, "nested_dir")
	target := NewDirectoryWindowTarget(provider.LocalHostID, nestedDir)
	win := NewAppForWindowTarget(app.eng, target)
	defer win.Close()
	if tab := win.curTab(); tab.Dir != nestedDir || len(tab.Filtered) == 0 {
		t.Fatalf("directory window tab = dir %q entries %d, want %s with entries", tab.Dir, len(tab.Filtered), nestedDir)
	}
	deferred := NewAppForWindowTargetDeferred(app.eng, target)
	defer deferred.Close()
	if tab := deferred.curTab(); tab.Dir != nestedDir || !tab.DirLoading || len(tab.Entries) != 0 {
		t.Fatalf("deferred directory window tab = dir %q loading=%v entries=%d", tab.Dir, tab.DirLoading, len(tab.Entries))
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, nestedDir, "")
	if win.curTab().Dir != nestedDir || app.curTab().Dir != nestedDir {
		t.Fatal("directory window navigation should be independent from source window")
	}

	// 2. Recent target preserves the selected sub-tab and loads its items.
	recentApp, home, _ := newRecentTestApp(t)
	knownFile := filepath.Join(home, "known.txt")
	if err := os.WriteFile(knownFile, []byte("recent"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := recentApp.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, knownFile, time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("RecordOpen: %v", err)
	}
	recentWin := NewAppForWindowTarget(recentApp.eng, NewRecentWindowTarget(recent.TabOpened))
	defer recentWin.Close()
	recentTab := recentWin.curTab()
	if !recentTab.recentView() || recentTab.RecentTab != recent.TabOpened || recentTab.CategoryID != recentCategoryID {
		t.Fatalf("Recent window tab = category %q subtab %v", recentTab.CategoryID, recentTab.RecentTab)
	}
	if len(recentTab.Filtered) == 0 || recentTab.Filtered[0].Path != knownFile {
		t.Fatalf("Recent window entries = %+v, want %s", recentTab.Filtered, knownFile)
	}

	// Deferred virtual windows set their category state before the first frame, so
	// they never render the fallback home directory first.
	deferredRecent := NewAppForWindowTargetDeferred(recentApp.eng, NewRecentWindowTarget(recent.TabAdded))
	defer deferredRecent.Close()
	dtab := deferredRecent.curTab()
	if !dtab.recentView() || dtab.RecentTab != recent.TabAdded || !dtab.CategoryLoading || dtab.DirLoading || len(dtab.Entries) != 0 {
		t.Fatalf("deferred Recent tab = recent=%v subtab=%v categoryLoading=%v dirLoading=%v entries=%d", dtab.recentView(), dtab.RecentTab, dtab.CategoryLoading, dtab.DirLoading, len(dtab.Entries))
	}
	if got := deferredRecent.tabDisplayTitle(dtab); got != recentApp.t("sidebar.recent") {
		t.Fatalf("deferred Recent title = %q, want %q", got, recentApp.t("sidebar.recent"))
	}

	// 3. Finder tag target restores the tag view and its items.
	tagApp, tagEng, _, _ := newNativeTagUIApp(t)
	tagTT := ui.NewTester(tagApp.View, 1280, 800)
	tagTT.Frame()
	if len(tagApp.nativeTags) == 0 {
		t.Fatal("expected seeded native tag summary")
	}
	tag := tagApp.nativeTags[0]
	tagWin := NewAppForWindowTarget(tagEng, NewNativeTagWindowTarget(provider.LocalHostID, tag))
	defer tagWin.Close()
	ttab := tagWin.curTab()
	if !ttab.nativeTagView() || ttab.NativeTagKey != tag.Key || ttab.CategoryID != nativeTagCategoryID(tag.Key) || len(ttab.Filtered) != 2 {
		t.Fatalf("native tag window tab = category %q key %q entries %d", ttab.CategoryID, ttab.NativeTagKey, len(ttab.Filtered))
	}
	deferredTag := NewAppForWindowTargetDeferred(tagEng, NewNativeTagWindowTarget(provider.LocalHostID, tag))
	defer deferredTag.Close()
	dtag := deferredTag.curTab()
	if !dtag.nativeTagView() || dtag.NativeTagKey != tag.Key || !dtag.CategoryLoading || dtag.DirLoading {
		t.Fatalf("deferred tag tab = native=%v key=%q categoryLoading=%v dirLoading=%v", dtag.nativeTagView(), dtag.NativeTagKey, dtag.CategoryLoading, dtag.DirLoading)
	}

	// 4. The new window does not share live workspace state with the source window.
	if dtab == recentTab || dtag == ttab {
		t.Fatal("new window must allocate its own initial tab")
	}
}

func TestOpenInNewWindowLabelBilingual(t *testing.T) {
	zh := i18n.New(i18n.LangZH)
	en := i18n.New(i18n.LangEN)
	if got := zh.T("menu.open_new_window"); got != "在新窗口打开" {
		t.Fatalf("ZH menu.open_new_window = %q", got)
	}
	if got := en.T("menu.open_new_window"); got != "Open in New Window" {
		t.Fatalf("EN menu.open_new_window = %q", got)
	}
}

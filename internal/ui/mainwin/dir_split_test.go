package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func newDirSplitTestApp(t *testing.T, lang string) (*App, string, string, string) {
	t.Helper()
	tmp := t.TempDir()
	dirA := filepath.Join(tmp, "alpha")
	dirB := filepath.Join(tmp, "beta")
	dirC := filepath.Join(tmp, "gamma")
	subA := filepath.Join(dirA, "nested_dir")
	for _, d := range []string{dirA, dirB, dirC, subA} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(dirA, "a_small.txt"), []byte("hi"), 0o644)
	_ = os.WriteFile(filepath.Join(dirA, "z_big.txt"), []byte("this is much longer content for size sorting"), 0o644)
	_ = os.WriteFile(filepath.Join(dirB, "b_file.txt"), []byte("beta content"), 0o644)
	_ = os.WriteFile(filepath.Join(dirC, "c_file.txt"), []byte("gamma content"), 0o644)
	_ = os.WriteFile(filepath.Join(subA, "inside.txt"), []byte("inside"), 0o644)

	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{tmp}
	cfg.Favorites = []config.FavoriteConfig{
		{Path: dirA, Label: "alpha"},
		{Path: dirB, Label: "beta"},
		{Path: dirC, Label: "gamma"},
	}
	cfg.FavoritesInitialized = true

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, dirA)
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	app.categoryLoadAsyncFn = func(fn func()) { fn() }
	app.SetChromePlatform("darwin")
	t.Cleanup(func() { app.Close() })
	return app, dirA, dirB, dirC
}

func TestDirSplitContextMenusAndMaxCap(t *testing.T) {
	app, dirA, dirB, _ := newDirSplitTestApp(t, i18n.LangZH)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// Verify menu icons for vertical & horizontal split are created cleanly
	if menuIconSplitVertical() == nil || menuIconSplitHorizontal() == nil {
		t.Fatal("expected non-nil menu icons for vertical and horizontal split items")
	}

	// 1. Right-click the ACTUAL Top Tab -> verify Chinese menu items & split vertically without panic
	tabInfo, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(app.curTab()))
	if !ok {
		t.Fatal("expected active tab in feature bar")
	}
	tt.RightClickAt(tabInfo.Bounds.X+tabInfo.Bounds.W/2, tabInfo.Bounds.Y+tabInfo.Bounds.H/2)
	tt.Frame()
	if err := tt.ChooseMenuItem("垂直拆分视图"); err != nil {
		t.Fatalf("choose 垂直拆分视图 on actual top tab failed: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	tt.Frame()
	if app.dirPaneCount() != 2 || !app.dirRoot.hasAxis(SplitHorizontal) {
		t.Fatalf("expected 2 vertical-divider (left|right) panes, got count=%d", app.dirPaneCount())
	}
	if app.curTab().Dir != dirA {
		t.Fatalf("expected cloned tab in new split pane to open %q, got %q", dirA, app.curTab().Dir)
	}

	// Verify each split pane starts with preview collapsed, nothing selected, and independent Preview & ViewMode controls
	p1 := app.dirRoot.First.Pane
	p2 := app.dirRoot.Second.Pane
	t1, t2 := p1.activeTab(), p2.activeTab()
	if t1.ShowPreview || t2.ShowPreview {
		t.Fatalf("expected both split tabs to start with Preview collapsed, got t1=%v t2=%v", t1.ShowPreview, t2.ShowPreview)
	}
	if !t1.AutoPreview || !t2.AutoPreview {
		t.Fatalf("expected both split tabs to have AutoPreview enabled by default, got t1=%v t2=%v", t1.AutoPreview, t2.AutoPreview)
	}
	if t1.SelectedIdx != -1 || t2.SelectedIdx != -1 {
		t.Fatalf("expected both split tabs to start unselected, got t1=%d t2=%d", t1.SelectedIdx, t2.SelectedIdx)
	}
	if t1.PreviewRoot == nil || t2.PreviewRoot == nil || t1.PreviewRoot == t2.PreviewRoot {
		t.Fatalf("expected each split tab to own an independent PreviewRoot")
	}
	// Clicking a file in pane1 expands pane1 preview only; pane2 remains collapsed and independent
	app.handleRowClick(t1, 1, 0) // a_small.txt
	app.SetViewModeForTab(t2, ViewGrid)
	tt.Frame()
	if !t1.ShowPreview || t2.ShowPreview {
		t.Fatalf("expected clicking file in pane1 to open pane1 preview only, got t1=%v t2=%v", t1.ShowPreview, t2.ShowPreview)
	}
	if t1.ViewMode == ViewGrid || t2.ViewMode != ViewGrid {
		t.Fatalf("expected pane2 ViewGrid not to mutate pane1 view mode, got t1=%v t2=%v", t1.ViewMode, t2.ViewMode)
	}

	// 2. Right-click folder row nested_dir -> split horizontally (Top / Bottom)
	if err := tt.RightClick("nested_dir"); err != nil {
		t.Fatalf("right-click folder nested_dir failed: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("打开到", "水平拆分视图"); err != nil {
		t.Fatalf("choose 打开到 -> 水平拆分视图 on folder failed: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if app.dirPaneCount() != 3 || !app.dirRoot.hasAxis(SplitVertical) {
		t.Fatalf("expected 3 nested panes with horizontal divider (top/bottom), got count=%d", app.dirPaneCount())
	}
	if app.curTab().Dir != filepath.Join(dirA, "nested_dir") {
		t.Fatalf("expected new split pane to open nested_dir, got %q", app.curTab().Dir)
	}

	// 3. Right-click Sidebar Favorite (beta) -> split vertically -> hits 4-pane cap
	if err := tt.RightClick("beta"); err != nil {
		t.Fatalf("right-click sidebar favorite beta failed: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("垂直拆分视图"); err != nil {
		t.Fatalf("choose 垂直拆分视图 on sidebar favorite failed: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if app.dirPaneCount() != 4 {
		t.Fatalf("expected 4 panes after sidebar split, got %d", app.dirPaneCount())
	}
	if app.curTab().Dir != dirB {
		t.Fatalf("expected 4th pane to open beta %q, got %q", dirB, app.curTab().Dir)
	}

	// 4. Attempting a 5th split respects maxDirPanes=4 and sets statusNote
	if got := app.splitDirTab(app.activeDirPaneID, 0, SplitHorizontal); got != nil {
		t.Fatalf("expected 5th split to be rejected")
	}
	if app.dirPaneCount() != 4 || app.statusNote == "" {
		t.Fatalf("expected pane count capped at 4 with statusNote, got count=%d note=%q", app.dirPaneCount(), app.statusNote)
	}
}

func TestDirSplitSingleTabCloseAndCollapse(t *testing.T) {
	app, dirA, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	closedWindow := 0
	app.SetCloseWindowHandler(func() { closedWindow++ })

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Split vertically with dirB -> 2 panes, each having exactly 1 tab
	pane2 := app.splitDirWithEntry(app.activeDirPaneID, provider.Entry{
		HostID: provider.LocalHostID,
		Path:   dirB,
		Name:   "beta",
		IsDir:  true,
	}, SplitHorizontal)
	if pane2 == nil || app.dirPaneCount() != 2 {
		t.Fatalf("expected 2 split panes, got %d", app.dirPaneCount())
	}
	tt.Frame()

	// Even though both panes have only 1 tab, Close Tab button must be rendered and clicking the first × (pane1/alpha) collapses pane1, leaving pane2 (beta)
	if _, ok := tt.Find("Close Tab"); !ok {
		t.Fatalf("expected Close Tab button visible on single-tab split pane")
	}
	if err := tt.Click("Close Tab"); err != nil {
		t.Fatalf("clicking Close Tab on single-tab split pane failed: %v", err)
	}
	tt.Frame()
	if closedWindow != 0 || app.dirPaneCount() != 1 || app.totalTabCount() != 1 || app.curTab().Dir != dirB {
		t.Fatalf("expected clicking × on pane1 to collapse it leaving beta %q, got closed=%d panes=%d tabs=%d dir=%q",
			dirB, closedWindow, app.dirPaneCount(), app.totalTabCount(), app.curTab().Dir)
	}

	// Re-split with dirA and verify Cmd+W closes the focused single-tab split pane (dirA), leaving dirB
	pane2 = app.splitDirWithEntry(app.activeDirPaneID, provider.Entry{
		HostID: provider.LocalHostID,
		Path:   dirA,
		Name:   "alpha",
		IsDir:  true,
	}, SplitHorizontal)
	if pane2 == nil || app.dirPaneCount() != 2 {
		t.Fatalf("expected 2 split panes after re-split, got %d", app.dirPaneCount())
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()

	if closedWindow != 0 {
		t.Fatalf("expected closing single-tab split pane not to close window, got closed=%d", closedWindow)
	}
	if app.dirPaneCount() != 1 || app.totalTabCount() != 1 {
		t.Fatalf("expected collapsed back to 1 pane & 1 tab, got panes=%d tabs=%d", app.dirPaneCount(), app.totalTabCount())
	}
	if app.curTab().Dir != dirB {
		t.Fatalf("expected remaining pane to be %q, got %q", dirB, app.curTab().Dir)
	}

	// With only 1 pane + 1 tab left, Close Tab button is hidden and Cmd+W closes window
	if _, ok := tt.Find("Close Tab"); ok {
		t.Fatalf("expected Close Tab button hidden when only 1 pane and 1 tab remain")
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if closedWindow != 1 {
		t.Fatalf("expected Cmd+W on final remaining tab to close window once, got %d", closedWindow)
	}
}

func TestDirSplitSidebarClickFollowsFocus(t *testing.T) {
	app, dirA, dirB, dirC := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	pane1 := app.activeDirPane()
	pane2 := app.splitDirWithEntry(pane1.ID, provider.Entry{
		HostID: provider.LocalHostID,
		Path:   dirB,
		Name:   "beta",
		IsDir:  true,
	}, SplitHorizontal)
	if pane2 == nil {
		t.Fatal("failed to create second split pane")
	}
	tt.Frame()

	// Focus is currently on pane2 -> clicking sidebar favorite "gamma" replaces pane2, leaving pane1 on dirA
	if err := tt.Click("gamma"); err != nil {
		t.Fatalf("click sidebar favorite gamma failed: %v", err)
	}
	tt.Frame()
	if pane2.activeTab().Dir != dirC {
		t.Fatalf("expected focused pane2 to navigate to gamma %q, got %q", dirC, pane2.activeTab().Dir)
	}
	if pane1.activeTab().Dir != dirA {
		t.Fatalf("expected unfocused pane1 to stay on alpha %q, got %q", dirA, pane1.activeTab().Dir)
	}

	// Click inside pane1 (its file row a_small.txt) to move focus to pane1 -> click sidebar "beta" replaces pane1
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt in pane1 failed: %v", err)
	}
	tt.Frame()
	if app.activeDirPaneID != pane1.ID {
		t.Fatalf("expected clicking inside pane1 to focus pane1 (%d), got %d", pane1.ID, app.activeDirPaneID)
	}
	if err := tt.Click("beta"); err != nil {
		t.Fatalf("click sidebar favorite beta failed: %v", err)
	}
	tt.Frame()
	if pane1.activeTab().Dir != dirB {
		t.Fatalf("expected newly focused pane1 to navigate to beta %q, got %q", dirB, pane1.activeTab().Dir)
	}
	if pane2.activeTab().Dir != dirC {
		t.Fatalf("expected pane2 to stay on gamma %q, got %q", dirC, pane2.activeTab().Dir)
	}
}

func TestDirSplitDragSidebarTabAndFolderWithHoverDelay(t *testing.T) {
	app, dirA, dirB, dirC := newDirSplitTestApp(t, i18n.LangEN)
	app.setPreviewOpen(false) // give file directory area plenty of width for deterministic drag coordinates
	tt := ui.NewTester(app.View, 1200, 800)
	tt.Frame()

	// 1. Drag Sidebar Favorite "beta" to right edge of file directory area -> immediate split overlay -> splits vertically
	favRect, ok := tt.Find("beta")
	if !ok {
		t.Fatal("could not locate sidebar favorite beta")
	}
	tt.Press(favRect.X+favRect.W/2, favRect.Y+favRect.H/2)
	tt.Move(favRect.X+favRect.W/2+20, favRect.Y+favRect.H/2)
	tt.Move(1150, 400)
	tt.Frame()
	if !tt.HasText("→ Split Right") {
		t.Fatalf("expected immediate '→ Split Right' overlay when dragging sidebar item to right edge")
	}
	tt.Release(1150, 400)
	tt.Frame()
	if app.dirPaneCount() != 2 || app.curTab().Dir != dirB {
		t.Fatalf("expected sidebar drag-drop to split into 2 panes with beta active, got panes=%d dir=%q", app.dirPaneCount(), app.curTab().Dir)
	}

	// 2. Drag folder "nested_dir" in left pane to bottom edge -> NO split overlay before 300ms, YES after 300ms -> splits!
	folderRect, ok := tt.Find("nested_dir")
	if !ok {
		t.Fatal("could not locate folder nested_dir")
	}
	fx, fy := folderRect.X+folderRect.W/2, folderRect.Y+folderRect.H/2
	tt.Press(fx, fy)
	tt.Move(fx+20, fy)
	tt.Move(450, 760) // bottom edge of left pane
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if tt.HasText("↓ Split Down") {
		t.Fatalf("expected NO folder split overlay before 300ms hover delay")
	}
	tt.Advance(200 * time.Millisecond) // total 350ms >= 300ms
	tt.Frame()
	if !tt.HasText("↓ Split Down") {
		t.Fatalf("expected '↓ Split Down' overlay after hovering folder over bottom edge for 300ms")
	}
	tt.Release(450, 760)
	tt.Frame()
	if app.dirPaneCount() != 3 || app.curTab().Dir != filepath.Join(dirA, "nested_dir") {
		t.Fatalf("expected releasing hovered folder on bottom edge to split into 3 panes opening nested_dir, got panes=%d dir=%q", app.dirPaneCount(), app.curTab().Dir)
	}

	// 3. Add a second tab (gamma) in the right pane and verify dragging a tab onto top edge moves it to a 4th pane
	rightPane := app.dirRoot.Second.Pane
	if rightPane == nil {
		t.Fatal("expected right pane leaf")
	}
	app.openEntryInNewTabInPane(rightPane.ID, provider.Entry{
		HostID: provider.LocalHostID,
		Path:   dirC,
		Name:   "gamma",
		IsDir:  true,
	})
	if len(rightPane.Tabs) != 2 {
		t.Fatalf("expected 2 tabs in rightPane, got %d", len(rightPane.Tabs))
	}
	gammaTab := rightPane.Tabs[1]
	app.handleDropDirTab(DirTabDragPayload{PaneID: rightPane.ID, TabID: gammaTab.ID}, rightPane.ID, DropZoneTop, -1)
	if app.dirPaneCount() != 4 || len(rightPane.Tabs) != 1 || app.curTab().Dir != dirC {
		t.Fatalf("expected tab drop on top edge to move gamma into 4th pane, got panes=%d rightTabs=%d curDir=%q",
			app.dirPaneCount(), len(rightPane.Tabs), app.curTab().Dir)
	}

	// Self-edge drop of a single-tab pane's sole tab is a no-op
	solePane := app.activeDirPane()
	soleTab := solePane.activeTab()
	app.handleDropDirTab(DirTabDragPayload{PaneID: solePane.ID, TabID: soleTab.ID}, solePane.ID, DropZoneLeft, -1)
	if app.dirPaneCount() != 4 || len(solePane.Tabs) != 1 {
		t.Fatalf("expected single-tab self-edge drop to be a no-op")
	}
}

func TestDirTabOverflowArrowsMinWidthAndReorder(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tmp := filepath.Dir(dirA)
	pane := app.activeDirPane()

	// Create 14 extra tabs so total = 15 tabs -> guaranteed horizontal overflow at 1000px width
	for i := 1; i <= 14; i++ {
		d := filepath.Join(tmp, fmt.Sprintf("folder_%02d", i))
		_ = os.MkdirAll(d, 0o755)
		nt := app.newWorkspaceTab(provider.LocalHostID, d)
		pane.Tabs = append(pane.Tabs, nt)
		app.loadTab(nt)
	}
	pane.ActiveIdx = 0
	pane.tabScroll.X = 0

	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	tt.Frame() // second frame reads laid-out MaxX from ScrollState

	if pane.tabScroll.MaxX <= 0 {
		t.Fatalf("expected tab bar to overflow horizontally with 15 tabs, got MaxX=%v", pane.tabScroll.MaxX)
	}
	hasLeft, hasRight := dirTabOverflowState(pane.tabScroll)
	if hasLeft || !hasRight {
		t.Fatalf("expected initial overflow (left=false, right=true), got left=%v right=%v (X=%v MaxX=%v)",
			hasLeft, hasRight, pane.tabScroll.X, pane.tabScroll.MaxX)
	}
	if _, ok := tt.Find("Scroll Tabs Right"); !ok {
		t.Fatal("expected right scroll arrow button visible when tabs overflow right")
	}
	if arrow, ok := tt.AccessByRole(ui.RoleButton, "Scroll Tabs Right"); !ok {
		t.Fatal("expected accessible right scroll arrow")
	} else if arrow.Bounds.W != dirTabScrollButtonWidth || arrow.Bounds.H != topbarControlSize {
		t.Fatalf("right scroll arrow bounds = %v, want %vx%v", arrow.Bounds, dirTabScrollButtonWidth, topbarControlSize)
	}
	if _, ok := tt.Find("Scroll Tabs Left"); ok {
		t.Fatal("expected left scroll arrow button hidden at X=0")
	}
	initialMaxX := pane.tabScroll.MaxX
	initialPlus, ok := tt.Find(app.t("toolbar.new_tab"))
	if !ok || initialPlus.X+initialPlus.W > 1000 {
		t.Fatalf("expected New Tab (+) button pinned and visible within window, ok=%v rect=%+v", ok, initialPlus)
	}

	// Verify overflow tab pills respect min/max width (compare spacing between folder_01 and folder_02)
	// and New Tab (+) stays pinned and visible inside the window
	r1, ok1 := tt.Find("folder_01")
	r2, ok2 := tt.Find("folder_02")
	if !ok1 || !ok2 {
		t.Fatalf("expected folder_01 and folder_02 tabs visible, got ok1=%v ok2=%v", ok1, ok2)
	}
	step := r2.X - r1.X
	if step < dirTabMinWidth-1 || step > dirTabMaxWidth+12 {
		t.Fatalf("expected tab pill pitch in [%v, %v], got %v (r1=%+v r2=%+v)", dirTabMinWidth, dirTabMaxWidth+12, step, r1, r2)
	}
	if rPlus, ok := tt.Find(app.t("toolbar.new_tab")); !ok || rPlus.X+rPlus.W > 1000 {
		t.Fatalf("expected New Tab (+) button pinned and visible within window, ok=%v rect=%+v", ok, rPlus)
	}

	// Click right scroll arrow -> scrolls right and reveals left scroll arrow
	if err := tt.Click("Scroll Tabs Right"); err != nil {
		t.Fatalf("click Scroll Tabs Right failed: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if pane.tabScroll.X <= 0 {
		t.Fatalf("expected clicking right scroll arrow to increase scroll X, got %v", pane.tabScroll.X)
	}
	if _, ok := tt.Find("Scroll Tabs Left"); !ok {
		t.Fatal("expected left scroll arrow visible after scrolling right")
	}
	if arrow, ok := tt.AccessByRole(ui.RoleButton, "Scroll Tabs Left"); !ok {
		t.Fatal("expected accessible left scroll arrow")
	} else if arrow.Bounds.W != dirTabScrollButtonWidth || arrow.Bounds.H != topbarControlSize {
		t.Fatalf("left scroll arrow bounds = %v, want %vx%v", arrow.Bounds, dirTabScrollButtonWidth, topbarControlSize)
	}
	midPlus, _ := tt.Find(app.t("toolbar.new_tab"))
	if midPlus != initialPlus {
		t.Fatalf("New Tab (+) jumped when left scroll arrow appeared: %+v -> %+v", initialPlus, midPlus)
	}
	if diff := pane.tabScroll.MaxX - initialMaxX; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tabScroll.MaxX jumped when left scroll arrow appeared: %.2f -> %.2f", initialMaxX, pane.tabScroll.MaxX)
	}

	// Scroll to the far right edge -> right arrow hides with zero layout jump
	pane.tabScroll.X = pane.tabScroll.MaxX
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Scroll Tabs Right"); ok {
		t.Fatal("expected right scroll arrow hidden at far right edge")
	}
	endPlus, _ := tt.Find(app.t("toolbar.new_tab"))
	if endPlus != initialPlus {
		t.Fatalf("New Tab (+) jumped at far right edge: %+v -> %+v", initialPlus, endPlus)
	}
	if diff := pane.tabScroll.MaxX - initialMaxX; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tabScroll.MaxX jumped at far right edge: %.2f -> %.2f", initialMaxX, pane.tabScroll.MaxX)
	}

	// Scroll back to middle, then click left scroll arrow -> scrolls back toward 0
	pane.tabScroll.X = dirTabScrollStep
	tt.Frame()
	tt.Frame()
	prevX := pane.tabScroll.X
	if err := tt.Click("Scroll Tabs Left"); err != nil {
		t.Fatalf("click Scroll Tabs Left failed: %v", err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if pane.tabScroll.X >= prevX {
		t.Fatalf("expected clicking left scroll arrow to decrease scroll X from %v, got %v", prevX, pane.tabScroll.X)
	}
	if backPlus, _ := tt.Find(app.t("toolbar.new_tab")); backPlus != initialPlus {
		t.Fatalf("New Tab (+) jumped when returning to far left edge: %+v -> %+v", initialPlus, backPlus)
	}

	// Headless pointer drag reorder: drag folder_01 (idx 1) onto the right half of folder_02 (idx 2)
	tab1ID := pane.Tabs[1].ID
	tab2ID := pane.Tabs[2].ID
	drag1Info, ok := tt.AccessByRole(ui.RoleGroup, "folder_01")
	if !ok {
		t.Fatal("expected folder_01 visible for drag reorder")
	}
	drag2Info, ok := tt.AccessByRole(ui.RoleGroup, "folder_02")
	if !ok {
		t.Fatal("expected folder_02 visible for drag reorder")
	}
	rDrag1, rDrag2 := drag1Info.Bounds, drag2Info.Bounds
	tt.Press(rDrag1.X+rDrag1.W/2, rDrag1.Y+rDrag1.H/2)
	tt.Move(rDrag1.X+rDrag1.W/2+20, rDrag1.Y+rDrag1.H/2)
	tt.Move(rDrag2.X+rDrag2.W-2, rDrag2.Y+rDrag2.H/2)
	tt.Frame()
	tt.Release(rDrag2.X+rDrag2.W-2, rDrag2.Y+rDrag2.H/2)
	tt.Frame()
	if pane.Tabs[1].ID != tab2ID || pane.Tabs[2].ID != tab1ID {
		t.Fatalf("expected pointer drag reorder [tab2, tab1], got [%d, %d]", pane.Tabs[1].ID, pane.Tabs[2].ID)
	}
}

func TestDirSplitShortcutsPerTabSortAndNativeTagSplit(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Alt+Cmd+\ splits vertically (Left | Right)
	tt.Key(ui.Alt|ui.Cmd, ui.KeyBackslash)
	tt.Frame()
	if app.dirPaneCount() != 2 || !app.dirRoot.hasAxis(SplitHorizontal) {
		t.Fatalf("expected Alt+Cmd+\\ to create vertical-divider split, got panes=%d", app.dirPaneCount())
	}

	// Per-tab independent sorting: sort Pane 2 by Size desc while Pane 1 remains Name asc
	pane1 := app.dirRoot.First.Pane
	pane2 := app.dirRoot.Second.Pane
	app.toggleSortForTab(pane2.activeTab(), SortSize)
	if pane2.activeTab().SortField != SortSize || !pane2.activeTab().SortDesc {
		t.Fatalf("expected pane2 sorted by Size desc, got field=%v desc=%v", pane2.activeTab().SortField, pane2.activeTab().SortDesc)
	}
	if pane1.activeTab().SortField != SortName || pane1.activeTab().SortDesc {
		t.Fatalf("expected pane1 sort unaffected (Name asc), got field=%v desc=%v", pane1.activeTab().SortField, pane1.activeTab().SortDesc)
	}
	// Verify pane2 file order puts z_big.txt before a_small.txt (after nested_dir)
	var files2 []string
	for _, e := range pane2.activeTab().Filtered {
		if !e.IsDir {
			files2 = append(files2, e.Name)
		}
	}
	if len(files2) < 2 || files2[0] != "z_big.txt" || files2[1] != "a_small.txt" {
		t.Fatalf("expected pane2 files sorted by size desc [z_big.txt, a_small.txt], got %v", files2)
	}

	// Alt+Cmd+Shift+\ splits horizontally (Top / Bottom)
	tt.Key(ui.Alt|ui.Cmd|ui.Shift, ui.KeyBackslash)
	tt.Frame()
	if app.dirPaneCount() != 3 || !app.dirRoot.hasAxis(SplitVertical) {
		t.Fatalf("expected Alt+Cmd+Shift+\\ to create horizontal-divider split, got panes=%d", app.dirPaneCount())
	}

	// Close other tabs / tabs to right within a pane
	p := app.activeDirPane()
	app.openNewTabInPane(p.ID)
	app.openNewTabInPane(p.ID)
	if len(p.Tabs) != 3 {
		t.Fatalf("expected 3 tabs in focused pane, got %d", len(p.Tabs))
	}
	firstID := p.Tabs[0].ID
	app.closeDirTabsToRight(p.ID, firstID)
	if len(p.Tabs) != 1 || p.Tabs[0].ID != firstID {
		t.Fatalf("expected closeDirTabsToRight to leave only first tab, got len=%d", len(p.Tabs))
	}

	// Native tag split when supported
	ctx := context.Background()
	_ = app.eng.Store.UpsertFiles(ctx, []store.FileRecord{{
		HostID:     string(provider.LocalHostID),
		Path:       filepath.Join(dirA, "a_small.txt"),
		ParentPath: dirA,
		Name:       "a_small.txt",
		Ext:        ".txt",
		IndexedAt:  1,
	}})
	if app.eng.NativeTagIndexSupported(provider.LocalHostID) {
		tag := store.NativeTagSummary{Key: "work", Name: "Work", Color: 4, Count: 1}
		p4 := app.splitDirWithNativeTag(app.activeDirPaneID, provider.LocalHostID, tag, SplitHorizontal)
		if p4 == nil || app.dirPaneCount() != 4 || !p4.activeTab().nativeTagView() {
			t.Fatalf("expected native tag split to create 4th pane in tag view, got panes=%d", app.dirPaneCount())
		}
	}
}

func TestPreviewAutoExpandCollapseAndEyeButton(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangZH)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	tab := app.curTab()
	// 1. Fresh folder: nothing selected, preview collapsed, auto-preview enabled (open eye -> "关闭预览功能").
	if tab.SelectedIdx != -1 || tab.selectedCount() != 0 {
		t.Fatalf("expected initial folder to have no selection, got idx=%d count=%d", tab.SelectedIdx, tab.selectedCount())
	}
	if tab.ShowPreview || !tab.AutoPreview {
		t.Fatalf("expected preview collapsed and auto-preview enabled initially, got show=%v auto=%v", tab.ShowPreview, tab.AutoPreview)
	}
	openFeatureMoreMenu(t, tt, app)
	if menu := tt.Menu(); !menuHasItem(menu, "关闭预览功能") {
		t.Fatalf("expected '关闭预览功能' in the more menu when auto-preview is enabled: %v", menu)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Clicking a folder selects it and auto-expands multi-column preview without opening right-hand PreviewArea.
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("click nested_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tab.MultiCol.Active {
		t.Fatalf("expected clicking folder in List view to auto-expand multi-column preview")
	}
	if tab.ShowPreview {
		t.Fatalf("expected clicking folder not to open right-hand PreviewArea")
	}

	// Clicking a file collapses multi-column and opens ephemeral preview tab for that file.
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview || tab.MultiCol.Active {
		t.Fatalf("expected clicking file to collapse multi-column and open preview, show=%v multi=%v", tab.ShowPreview, tab.MultiCol.Active)
	}
	if pt := app.activePreviewTab(); pt == nil || pt.Title() != "a_small.txt" {
		t.Fatalf("expected preview tab for a_small.txt, got %+v", pt)
	}

	// Clicking blank area in file directory deselects and auto-collapses preview while keeping AutoPreview=true.
	rFile, ok := tt.Find("z_big.txt")
	if !ok {
		t.Fatalf("could not locate z_big.txt")
	}
	tt.ClickAt(rFile.X+20, rFile.Y+rFile.H+100)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if tab.SelectedIdx != -1 || tab.selectedCount() != 0 {
		t.Fatalf("expected blank click to clear selection, got idx=%d count=%d", tab.SelectedIdx, tab.selectedCount())
	}
	if tab.ShowPreview || !tab.AutoPreview {
		t.Fatalf("expected blank click to collapse preview while keeping AutoPreview=true, got show=%v auto=%v", tab.ShowPreview, tab.AutoPreview)
	}

	// Clicking file again auto-expands; closing the last preview tab auto-collapses preview.
	if err := tt.Click("z_big.txt"); err != nil {
		t.Fatalf("click z_big.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tab.ShowPreview {
		t.Fatalf("expected clicking z_big.txt to re-expand preview")
	}
	app.closeActivePreviewTab()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if tab.ShowPreview {
		t.Fatalf("expected closing last preview tab to auto-collapse preview")
	}
	if !tab.AutoPreview {
		t.Fatalf("expected AutoPreview to remain enabled after closing last preview tab")
	}

	// Clicking file again re-opens preview, then clicking eye button ("关闭预览功能") closes preview and switches to closed eye ("自动开启预览").
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt again: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tab.ShowPreview {
		t.Fatalf("expected preview to re-open on file click")
	}
	chooseFeatureMoreMenu(t, tt, app, "关闭预览功能")
	tt.Advance(300 * time.Millisecond)
	if tab.AutoPreview || tab.ShowPreview {
		t.Fatalf("expected clicking 关闭预览功能 to disable AutoPreview and collapse preview, got auto=%v show=%v", tab.AutoPreview, tab.ShowPreview)
	}
	openFeatureMoreMenu(t, tt, app)
	if menu := tt.Menu(); !menuHasItem(menu, "自动开启预览") {
		t.Fatalf("expected '自动开启预览' in the more menu after disabling auto-preview: %v", menu)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// While auto-preview is disabled (closed eye), clicking files or folders selects them without auto-expanding preview.
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("click nested_dir with auto-preview off: %v", err)
	}
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected preview to stay collapsed when clicking folder with auto-preview disabled")
	}
	if err := tt.Click("z_big.txt"); err != nil {
		t.Fatalf("click z_big.txt with auto-preview off: %v", err)
	}
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected preview to stay collapsed when auto-preview is disabled")
	}
	if ent, ok := app.selectedEntry(tab); !ok || ent.Name != "z_big.txt" {
		t.Fatalf("expected z_big.txt to still be selected, got %+v", ent)
	}

	// Clicking closed-eye button ("自动开启预览") re-enables auto-preview and immediately previews the selected file.
	chooseFeatureMoreMenu(t, tt, app, "自动开启预览")
	tt.Advance(300 * time.Millisecond)
	if !tab.AutoPreview || !tab.ShowPreview {
		t.Fatalf("expected clicking 自动开启预览 to enable AutoPreview and open preview for selected file, got auto=%v show=%v", tab.AutoPreview, tab.ShowPreview)
	}
	if pt := app.activePreviewTab(); pt == nil || pt.Title() != "z_big.txt" {
		t.Fatalf("expected preview tab for selected z_big.txt, got %+v", pt)
	}

	// Disabling auto-preview, selecting a folder, then clicking "自动开启预览" opens multi-column for the selected folder.
	chooseFeatureMoreMenu(t, tt, app, "关闭预览功能")
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("select nested_dir while auto-preview off: %v", err)
	}
	tt.Frame()
	chooseFeatureMoreMenu(t, tt, app, "自动开启预览")
	tt.Advance(300 * time.Millisecond)
	if !tab.AutoPreview || !tab.MultiCol.Active || tab.ShowPreview {
		t.Fatalf("expected clicking 自动开启预览 with folder selected to open multi-column only, got auto=%v multi=%v show=%v", tab.AutoPreview, tab.MultiCol.Active, tab.ShowPreview)
	}

	// Navigating into another folder resets selection to none and collapses ephemeral-only preview.
	app.navigateTo(tab, provider.LocalHostID, dirB, "")
	tt.Frame()
	if tab.SelectedIdx != -1 || tab.selectedCount() != 0 {
		t.Fatalf("expected navigating into dirB to leave nothing selected, got idx=%d count=%d", tab.SelectedIdx, tab.selectedCount())
	}
	if tab.ShowPreview {
		t.Fatalf("expected navigating into dirB with only ephemeral preview tab to collapse preview")
	}
}

func TestTopBarNonTabAreaWindowDrag(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tmp := filepath.Dir(dirA)
	tabDir1 := filepath.Join(tmp, "drag_tab_one")
	tabDir2 := filepath.Join(tmp, "drag_tab_two")
	_ = os.MkdirAll(tabDir1, 0o755)
	_ = os.MkdirAll(tabDir2, 0o755)
	app.navigateTo(app.curTab(), provider.LocalHostID, tabDir1, "")
	app.openNewTabInPane(app.activeDirPaneID)
	app.navigateTo(app.curTab(), provider.LocalHostID, tabDir2, "")

	var bgClicks int
	tt := ui.NewTester(func(c *ui.Context) {
		bg := ui.Box(c.Key("test-drag-backdrop")).Fill()
		if bg.Clicked() {
			bgClicks++
		}
		bg.Children(func() {
			app.View(c)
		})
	}, 1320, 820)
	tt.Frame()

	newTabRect, ok := tt.Find(app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("expected New Tab button in top bar")
	}
	rightControlRect, ok := tt.Find(app.t("toolbar.list_view"))
	if !ok {
		t.Fatal("expected view mode control in top bar")
	}
	tab1Info, ok := tt.AccessByRole(ui.RoleGroup, "drag_tab_one")
	if !ok {
		t.Fatal("expected drag_tab_one tab in top bar")
	}
	tab2Info, ok := tt.AccessByRole(ui.RoleGroup, "drag_tab_two")
	if !ok {
		t.Fatal("expected drag_tab_two tab in top bar")
	}
	tab1Rect, tab2Rect := tab1Info.Bounds, tab2Info.Bounds

	// In mygo/ui, a pure DragWindow handle intercepts button 0 (so it does not fall
	// through to the clickable backdrop) and calls startDrag() without setting rt.pressed.
	// When rt.pressed is nil, moving the held pointer onto a CursorPointer control still
	// updates hover/cursor to CursorPointer; any flagClickable/flagDraggable element sets
	// rt.pressed != nil and freezes hover/cursor instead.
	pointerProbeX := newTabRect.X + newTabRect.W/2
	pointerProbeY := newTabRect.Y + newTabRect.H/2
	defaultProbeX := (newTabRect.X + newTabRect.W + rightControlRect.X) / 2
	defaultProbeY := float32(21)
	isWindowDragRegion := func(x, y float32) bool {
		bgClicks = 0
		tt.Move(x, y)
		tt.ClickAt(x, y)
		tt.Frame()
		if bgClicks > 0 {
			return false
		}
		tt.Move(x, y)
		initialCur := tt.Cursor()
		probeX, probeY := pointerProbeX, pointerProbeY
		if initialCur == ui.CursorPointer {
			probeX, probeY = defaultProbeX, defaultProbeY
		}
		tt.Press(x, y)
		tt.Move(probeX, probeY)
		cur := tt.Cursor()
		tt.Release(x, y)
		tt.Frame()
		return cur != initialCur
	}

	// 1. Wide empty spacer area between '+' and right-side toolbar controls must drag window.
	spacerX := (newTabRect.X + newTabRect.W + rightControlRect.X) / 2
	if !isWindowDragRegion(spacerX, 21) {
		t.Fatalf("expected top bar spacer at (%.1f, 21) to be a pure DragWindow region", spacerX)
	}

	// 2. Vertical non-tab margin above tab pills inside top bar must also drag window.
	if !isWindowDragRegion(tab1Rect.X+tab1Rect.W/2, 3) {
		t.Fatalf("expected top bar area above tab pill at (%.1f, 3) to be a pure DragWindow region", tab1Rect.X+tab1Rect.W/2)
	}

	// 3. Sidebar top chrome empty area must drag window.
	if !isWindowDragRegion(120, 21) {
		t.Fatalf("expected sidebar top bar empty area at (120, 21) to be a pure DragWindow region")
	}

	// 4. Interactive tab pill itself must NOT be a window drag region (it handles click + tab drag).
	if isWindowDragRegion(tab1Rect.X+tab1Rect.W/2, tab1Rect.Y+tab1Rect.H/2) {
		t.Fatalf("expected tab pill itself not to be a window drag region")
	}
	// Clicking the active tab expands it; collapse it before testing tab drag.
	tt.ClickAt(tab1Rect.X+tab1Rect.W/2, 3)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	// 5. Tab drag-and-drop reorder still works when dragging a tab pill.
	pane := app.activeDirPane()
	if len(pane.Tabs) != 2 {
		t.Fatalf("expected 2 tabs, got %d", len(pane.Tabs))
	}
	firstID, secondID := pane.Tabs[0].ID, pane.Tabs[1].ID
	tt.Press(tab1Rect.X+tab1Rect.W/2, tab1Rect.Y+tab1Rect.H/2)
	tt.Move(tab2Rect.X+tab2Rect.W*0.6, tab2Rect.Y+tab2Rect.H/2)
	tt.Frame()
	tt.Release(tab2Rect.X+tab2Rect.W*0.6, tab2Rect.Y+tab2Rect.H/2)
	tt.Frame()
	if pane.Tabs[0].ID != secondID || pane.Tabs[1].ID != firstID {
		t.Fatalf("expected dragging tab 0 past tab 1 to still reorder tabs, got [%d, %d]", pane.Tabs[0].ID, pane.Tabs[1].ID)
	}

	// 6. In a Top / Bottom horizontal split, only the top pane's top bar drags the window;
	// clicking the bottom pane's tab bar spacer focuses the bottom pane instead.
	topPaneID := app.activeDirPaneID
	app.splitDirTab(topPaneID, pane.activeTab().ID, SplitVertical)
	tt.Frame()
	bottomPaneID := app.activeDirPaneID
	if bottomPaneID == topPaneID {
		t.Fatalf("expected splitDirPane to focus new bottom pane")
	}
	app.setActiveDirPane(topPaneID)
	tt.Frame()

	if !isWindowDragRegion(spacerX, 21) {
		t.Fatalf("expected top split pane top bar spacer to remain a pure DragWindow region")
	}
	// Bottom pane starts at half the 820px workspace (~410px); its top bar spacer
	// sits below the 2px focus bar and 14px top inset (around y=426..456).
	bottomBarY := float32(440)
	if isWindowDragRegion(spacerX, bottomBarY) {
		t.Fatalf("expected non-top-edge bottom split pane tab bar spacer not to drag window")
	}
	app.setActiveDirPane(topPaneID)
	tt.Frame()
	tt.ClickAt(spacerX, bottomBarY)
	tt.Frame()
	if app.activeDirPaneID != bottomPaneID {
		t.Fatalf("expected clicking bottom pane tab bar spacer to focus bottom pane %d, got %d", bottomPaneID, app.activeDirPaneID)
	}
}

func TestAutoExpandPreviewFromSidebarAndLeftTab(t *testing.T) {
	app, dirA, dirB, dirC := newDirSplitTestApp(t, i18n.LangZH)
	subB := filepath.Join(dirB, "beta_sub")
	if err := os.MkdirAll(subB, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(subB, "leaf.txt"), []byte("leaf"), 0o644)
	subC := filepath.Join(dirC, "gamma_sub")
	if err := os.MkdirAll(subC, 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate truly async directory loading like live GUI.
	var pendingLoads []func()
	app.dirLoadAsyncFn = func(fn func()) {
		pendingLoads = append(pendingLoads, fn)
	}
	flushLoads := func() {
		for len(pendingLoads) > 0 {
			q := pendingLoads
			pendingLoads = nil
			for _, fn := range q {
				fn()
			}
		}
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// 1. Click sidebar favorite "beta" to enter dirB, then click folder & file in List view.
	if err := tt.Click("beta"); err != nil {
		t.Fatalf("click sidebar beta: %v", err)
	}
	tt.Frame()
	flushLoads()
	tt.Frame()

	tab := app.curTab()
	if tab.Dir != dirB {
		t.Fatalf("expected dirB %q, got %q", dirB, tab.Dir)
	}
	if tab.ShowPreview {
		t.Fatalf("expected preview collapsed on entering dirB")
	}

	// Clicking a folder in dirB (List view) auto-expands multi-column without opening right-hand PreviewArea.
	if err := tt.Click("beta_sub"); err != nil {
		t.Fatalf("click folder beta_sub: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tab.MultiCol.Active || tab.ShowPreview {
		t.Errorf("FAIL[list-folder]: expected clicking folder beta_sub to auto-expand multi-column only, multi=%v show=%v", tab.MultiCol.Active, tab.ShowPreview)
	}

	// Collapse via blank click, then click a file in dirB.
	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("b_file.txt"); err != nil {
		t.Fatalf("click file b_file.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview {
		t.Errorf("FAIL[list-file]: expected clicking file b_file.txt to auto-expand preview")
	} else if pt := app.activePreviewTab(); pt == nil || pt.Title() != "b_file.txt" {
		t.Errorf("FAIL[list-file-tab]: expected preview tab b_file.txt, got %+v", pt)
	}

	// 2. Grid view: collapse preview, click folder & file.
	app.SetViewModeForTab(tab, ViewGrid)
	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("beta_sub"); err != nil {
		t.Fatalf("grid click folder beta_sub: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview || tab.MultiCol.Active {
		t.Errorf("FAIL[grid-folder]: expected clicking folder in Grid view to keep preview and multi-column collapsed, show=%v multi=%v", tab.ShowPreview, tab.MultiCol.Active)
	}
	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("b_file.txt"); err != nil {
		t.Fatalf("grid click file b_file.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview {
		t.Errorf("FAIL[grid-file]: expected clicking file in Grid view to auto-expand preview")
	}

	// 3. Tree view: collapse preview, click folder & file.
	app.SetViewModeForTab(tab, ViewTree)
	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("beta_sub"); err != nil {
		t.Fatalf("tree click folder beta_sub: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview || tab.MultiCol.Active {
		t.Errorf("FAIL[tree-folder]: expected clicking folder in Tree view to keep preview and multi-column collapsed, show=%v multi=%v", tab.ShowPreview, tab.MultiCol.Active)
	}
	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("b_file.txt"); err != nil {
		t.Fatalf("tree click file b_file.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview {
		t.Errorf("FAIL[tree-file]: expected clicking file in Tree view to auto-expand preview")
	}

	// 4. Split view (Left pane | Right pane): switch to List, navigate Left pane to alpha via sidebar,
	//    keep Right pane on gamma, then click file and folder in Left pane via real UI clicks.
	app.SetViewModeForTab(tab, ViewList)
	app.handleDirBlankClick(tab)
	tt.Frame()
	leftPane := app.activeDirPane()
	rightPane := app.splitDirWithEntry(leftPane.ID, provider.Entry{
		HostID: provider.LocalHostID,
		Path:   dirC,
		Name:   "gamma",
		IsDir:  true,
	}, SplitHorizontal)
	if rightPane == nil {
		t.Fatal("failed to split dir pane")
	}
	flushLoads()
	tt.Frame()

	// Focus left pane and navigate it to dirA via sidebar favorite "alpha".
	app.setActiveDirPane(leftPane.ID)
	tt.Frame()
	if err := tt.Click("alpha"); err != nil {
		t.Fatalf("click sidebar alpha for left pane: %v", err)
	}
	tt.Frame()
	flushLoads()
	tt.Frame()

	leftTab := leftPane.activeTab()
	rightTab := rightPane.activeTab()
	if leftTab.Dir != dirA || rightTab.Dir != dirC {
		t.Fatalf("expected left=%q right=%q, got left=%q right=%q", dirA, dirC, leftTab.Dir, rightTab.Dir)
	}
	if leftTab.ShowPreview || rightTab.ShowPreview {
		t.Fatalf("expected both panes collapsed, got left=%v right=%v", leftTab.ShowPreview, rightTab.ShowPreview)
	}

	// Click folder in left pane -> must auto-expand left pane multi-column only.
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("click nested_dir in left pane: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !leftTab.MultiCol.Active || rightTab.MultiCol.Active || leftTab.ShowPreview || rightTab.ShowPreview {
		t.Errorf("FAIL[split-left-folder]: expected left pane multi-column open only, got leftMulti=%v rightMulti=%v leftPrev=%v rightPrev=%v",
			leftTab.MultiCol.Active, rightTab.MultiCol.Active, leftTab.ShowPreview, rightTab.ShowPreview)
	}

	// Collapse left pane preview, focus right pane, then directly click file in left pane.
	app.handleDirBlankClick(leftTab)
	app.setActiveDirPane(rightPane.ID)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt in unfocused left pane: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !leftTab.ShowPreview || rightTab.ShowPreview {
		t.Errorf("FAIL[split-left-file]: expected clicking file in unfocused left pane to expand left preview only, got left=%v right=%v", leftTab.ShowPreview, rightTab.ShowPreview)
	}

	// 5. Multi-tab top bar: add a second tab in left pane, switch back to the left tab,
	//    enter dirB via sidebar, and verify clicking both folder and file auto-expands preview.
	app.openNewTabInPane(leftPane.ID)
	flushLoads()
	tt.Frame()
	app.switchDirTab(leftPane.ID, 0)
	tt.Frame()
	if err := tt.Click("beta"); err != nil {
		t.Fatalf("click sidebar beta for left tab: %v", err)
	}
	tt.Frame()
	flushLoads()
	tt.Frame()
	if leftPane.activeTab().ShowPreview {
		t.Fatalf("expected preview collapsed after navigating left tab to dirB")
	}
	if err := tt.Click("beta_sub"); err != nil {
		t.Fatalf("click beta_sub in left tab: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !leftPane.activeTab().MultiCol.Active || leftPane.activeTab().ShowPreview {
		t.Fatalf("expected clicking folder in left tab to auto-expand multi-column only, multi=%v show=%v",
			leftPane.activeTab().MultiCol.Active, leftPane.activeTab().ShowPreview)
	}
	app.handleDirBlankClick(leftPane.activeTab())
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("b_file.txt"); err != nil {
		t.Fatalf("click b_file.txt in left tab: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !leftPane.activeTab().ShowPreview {
		t.Fatalf("expected clicking file in left tab to auto-expand preview")
	}
}

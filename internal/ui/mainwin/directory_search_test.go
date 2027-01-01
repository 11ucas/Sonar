package mainwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

func TestDirectorySearchToolbarAndScope(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)
	long := strings.Repeat("long-parent-", 10)
	dir := filepath.Join(root, long, long, "current-directory")
	if err := os.MkdirAll(filepath.Join(dir, "folder1"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(filepath.Dir(dir), "match-parent.txt"),
		filepath.Join(dir, "Match-direct.txt"),
		filepath.Join(dir, "folder1", "match-child.txt"),
	} {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, dir, "")
	tt := ui.NewTester(app.View, 460, 650)
	tt.Frame()

	label := app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))
	search, searchOK := tt.Find(label)
	if !searchOK || search.X+search.W > 460 {
		t.Fatalf("search action should fit in the feature bar: %+v", search)
	}
	if _, ok := tt.Find(app.t("pane.new_folder_tip")); ok {
		t.Fatal("new folder action should be inside the more menu")
	}

	// Breadcrumbs are always visible in the shared browser top bar.
	crumb, crumbOK := tt.Find("current-directory")
	if !crumbOK {
		t.Fatal("expected current-directory breadcrumb in top bar")
	}
	if search.X <= crumb.X {
		t.Fatalf("search should sit to the right of the breadcrumb: search=%+v crumb=%+v", search, crumb)
	}
	const contentInset = 6 // 5px content panel padding + 1px border.
	if search.Y >= contentInset+dirPaneTabsHeaderHeight {
		t.Fatalf("search should sit in the top bar: %+v", search)
	}
	if tab.SearchOpen || tt.HasText(app.t("pane.find_directory")) && tt.Focused(app.t("pane.find_directory")) {
		t.Fatal("search should start collapsed")
	}

	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if !tab.SearchOpen || !tt.Focused(app.t("pane.find_directory")) {
		t.Fatal("search button should open and focus the directory input")
	}

	for _, mode := range []ViewMode{ViewList, ViewGrid, ViewTree} {
		app.SetViewMode(mode)
		tt.Frame()
		if mode == ViewTree {
			app.treeLoadAsyncFn = func(fn func()) { fn() }
			app.expandTreeDir(tab, filepath.Join(dir, "folder1"))
			tt.Frame()
		}
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Type("MATCH")
		if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "Match-direct.txt" {
			t.Fatalf("mode %v matched outside the current directory: %+v", mode, tab.Filtered)
		}
		if mode == ViewTree && (len(tab.TreeRows) != 1 || tab.TreeRows[0].Depth != 0) {
			t.Fatalf("tree should only contain a root-level match: %+v", tab.TreeRows)
		}
		tt.Key(0, ui.KeyEscape)
		if tab.SearchOpen || tab.FilterText != "" || len(tab.Filtered) != 2 {
			t.Fatalf("Escape did not restore the directory in mode %v", mode)
		}
		if mode == ViewTree && !tt.HasText("match-child.txt") {
			t.Fatal("tree expansion was not restored")
		}
	}

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("old query")
	if err := tt.Click(app.t("pane.close_directory_search")); err != nil {
		t.Fatal(err)
	}
	if tab.SearchOpen || tab.FilterText != "" {
		t.Fatal("search button did not close and clear the search")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("old query")
	app.goBack(tab)
	tt.Frame()
	if tab.SearchOpen || tab.FilterText != "" {
		t.Fatal("navigation did not reset directory search")
	}

	tt.Key(ui.Cmd, ui.KeyK)
	if !app.quickOpen {
		t.Fatal("Cmd+K should still open Quick Jump")
	}
}

func TestDirectorySearchKeepsEdgeInset(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, root, "")

	const winW, winH = 900, 600
	tt := ui.NewTester(app.View, winW, winH)
	tt.Frame()
	tt.Frame()

	rootLabel := filepath.Base(root)
	crumbBefore, ok := tt.Find(rootLabel)
	if !ok {
		t.Fatalf("breadcrumb %q missing", rootLabel)
	}
	listBtnBefore, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.list_view"))
	if !ok {
		t.Fatal("list view button missing before search")
	}
	searchBtnBefore, ok := tt.AccessByRole(ui.RoleButton, app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind)))
	if !ok {
		t.Fatal("search button missing before search")
	}
	const capsuleBorder = float32(1)
	viewGroupLeft := listBtnBefore.Bounds.X - 3 - capsuleBorder
	actionsRight := searchBtnBefore.Bounds.X + searchBtnBefore.Bounds.W + dirPaneFeatureGroupPad + capsuleBorder

	if err := tt.Click(app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))); err != nil {
		t.Fatal(err)
	}
	tt.Advance(650 * time.Millisecond)
	tt.Frame()

	field, ok := tt.AccessByRole(ui.RoleTextField, app.t("pane.find_directory"))
	if !ok {
		t.Fatal("directory search field missing")
	}
	closeBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("pane.close_directory_search"))
	if !ok {
		t.Fatal("directory search close button missing")
	}
	// The inline search capsule sits inside the topbar right controls area, aligned
	// with the feature bar's right edge inset and occupying the view-mode + more span
	// without intruding into or shifting the tabs.
	const contentInsetTop = 6 // 5px content panel padding + 1px border.
	if field.Bounds.Y >= contentInsetTop+dirPaneTabsHeaderHeight {
		t.Fatalf("search field should sit inside the %v DIP feature bar, got %+v", dirPaneTabsHeaderHeight, field.Bounds)
	}
	const closePadRight = float32(4)
	gotRight := closeBtn.Bounds.X + closeBtn.Bounds.W + closePadRight + capsuleBorder
	if app.isMacChrome() {
		const contentInset = 6 // 5px content panel padding + 1px border.
		wantRight := float32(winW-contentInset) - filePaneEdgeInset
		if gotRight < wantRight-1.5 || gotRight > wantRight+1.5 {
			t.Fatalf("search capsule right edge %.1f, want %.1f (pane edge minus %v DIP)", gotRight, wantRight, filePaneEdgeInset)
		}
	}
	if d := gotRight - actionsRight; d < -1.5 || d > 1.5 {
		t.Fatalf("search capsule right edge %.1f drifted from resting actions right %.1f", gotRight, actionsRight)
	}
	if field.Bounds.X < viewGroupLeft {
		t.Fatalf("search field left %.1f intruded past view-mode group left %.1f", field.Bounds.X, viewGroupLeft)
	}
	crumbAfter, ok := tt.Find(rootLabel)
	if !ok {
		t.Fatal("breadcrumb missing while search open")
	}
	if crumbAfter != crumbBefore {
		t.Fatalf("expanding right search moved breadcrumb: %+v -> %+v", crumbBefore, crumbAfter)
	}
	if field.Bounds.X <= crumbAfter.X+crumbAfter.W {
		t.Fatalf("search field %+v overlapped breadcrumb %+v", field.Bounds, crumbAfter)
	}

	// All buttons to the left of the search icon must be hidden while search is open.
	for _, hiddenLabel := range []string{
		app.t("toolbar.list_view"),
		app.t("toolbar.grid_view"),
		app.t("toolbar.tree_view"),
	} {
		if _, found := tt.AccessByRole(ui.RoleButton, hiddenLabel); found {
			t.Fatalf("button %q should be hidden while inline search is expanded", hiddenLabel)
		}
	}
	if _, found := tt.AccessByRole(ui.RoleMenuButton, app.t("pane.more_actions")); found {
		t.Fatalf("more actions button should be hidden while inline search is expanded")
	}

	// Closing restores the view-mode and more buttons cleanly.
	if err := tt.Click(app.t("pane.close_directory_search")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if _, found := tt.AccessByRole(ui.RoleButton, app.t("toolbar.list_view")); !found {
		t.Fatal("list view button was not restored after closing search")
	}
	if _, found := tt.AccessByRole(ui.RoleMenuButton, app.t("pane.more_actions")); !found {
		t.Fatal("more actions button was not restored after closing search")
	}
}

func TestDirectorySearchRightExpandCollapseSpringMotion(t *testing.T) {
	// Verify pure width curve: right-anchored expand overshoot and collapse rebound.
	const collapsedW, expandedW float32 = topbarControlSize, 174
	if got := featureSearchWidth(collapsedW, expandedW, 0); got != collapsedW {
		t.Fatalf("progress=0 width = %.2f, want %.2f", got, collapsedW)
	}
	if got := featureSearchWidth(collapsedW, expandedW, 1); got != expandedW {
		t.Fatalf("progress=1 width = %.2f, want %.2f", got, expandedW)
	}
	if got := featureSearchWidth(collapsedW, expandedW, 1.05); got <= expandedW || got > expandedW+dirPaneFeatureExpandOvershootMax {
		t.Fatalf("progress=1.05 overshoot width = %.2f, want in (%.2f, %.2f]", got, expandedW, expandedW+dirPaneFeatureExpandOvershootMax)
	}
	if got := featureSearchWidth(collapsedW, expandedW, -0.05); got >= collapsedW || got < dirPaneFeatureSearchMinWidth {
		t.Fatalf("progress=-0.05 undershoot width = %.2f, want in [%.2f, %.2f)", got, dirPaneFeatureSearchMinWidth, collapsedW)
	}

	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, root, "")

	tt := ui.NewTester(app.View, 900, 600)
	tt.Frame()
	tt.Frame()

	// Clicking search expands with spring frames and settles.
	searchTip := app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))
	if err := tt.Click(searchTip); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected inline search expand spring to schedule animation frames")
	}
	tt.Advance(650 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected inline search expand spring to settle within 650ms")
	}

	// Empty query collapses when clicking outside; non-empty query stays open when clicking a result.
	tt.ClickAt(450, 300)
	tt.Frame()
	if tab.SearchOpen {
		t.Fatal("clicking outside with empty search query should collapse inline search")
	}
	if !tt.FramePending() {
		t.Fatal("expected inline search collapse spring to schedule animation frames")
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected inline search collapse spring to settle within 600ms")
	}

	// With active text, clicking outside keeps the search capsule open.
	if err := tt.Click(searchTip); err != nil {
		t.Fatal(err)
	}
	tt.Type("a.go")
	tt.Advance(650 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(450, 300)
	tt.Frame()
	if !tab.SearchOpen || tab.FilterText != "a.go" {
		t.Fatalf("expected non-empty inline search to stay open on outside click, open=%v query=%q", tab.SearchOpen, tab.FilterText)
	}
}

func TestFindRoutesToFocusedSplitPreview(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()
	tab := app.curTab()
	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(root, "a.go"))
	if !ok {
		t.Fatal("stat preview file")
	}
	makePane := func() *PreviewPane {
		plan := app.eng.Preview.Resolve(ent)
		if err := app.eng.Preview.SetToolbar(plan.Token, preview.ToolbarSpec{
			Primary: []preview.ToolbarItem{{ID: "find", Kind: "search", Placeholder: "Find in preview"}},
		}); err != nil {
			t.Fatal(err)
		}
		return &PreviewPane{ID: app.allocPreviewID(), Tabs: []*PreviewTab{{ID: app.allocPreviewID(), Pinned: true, Plan: plan}}}
	}
	left, right := makePane(), makePane()
	tab.PreviewRoot = &PreviewSplitNode{
		ID:     app.allocPreviewID(),
		First:  &PreviewSplitNode{ID: app.allocPreviewID(), Pane: left},
		Second: &PreviewSplitNode{ID: app.allocPreviewID(), Pane: right},
	}
	tab.ActivePreviewPaneID = left.ID
	app.setTabPreviewOpen(tab, true)
	tt := ui.NewTester(app.View, 1500, 850)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	right.focusRegion.Focus()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	if !right.activeTab().ToolbarSearchOpen || left.activeTab().ToolbarSearchOpen || tab.SearchOpen {
		t.Fatal("Cmd+F did not route to the focused preview split")
	}
	tt.Key(0, ui.KeyEscape)
	if right.activeTab().ToolbarSearchOpen {
		t.Fatal("Escape did not close focused preview search")
	}
	if err := tt.Click(app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused(app.t("pane.find_directory")) || right.activeTab().ToolbarSearchOpen {
		t.Fatal("Cmd+F did not return focus to directory search")
	}
}

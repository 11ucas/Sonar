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

	tabTitle := app.tabDisplayTitle(tab)
	tabInfo, ok := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if !ok {
		t.Fatalf("expected %q tab in feature bar", tabTitle)
	}
	tt.ClickAt(tabInfo.Bounds.X+tabInfo.Bounds.W/2, tabInfo.Bounds.Y+tabInfo.Bounds.H/2)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	crumb, crumbOK := tt.Find("current-directory")
	if !crumbOK || search.X <= crumb.X {
		t.Fatalf("search should sit to the right of the expanded breadcrumb: search=%+v crumb=%+v", search, crumb)
	}
	if search.Y >= dirPaneTabsHeaderHeight {
		t.Fatalf("search should sit in the feature bar: %+v", search)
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
	if err := tt.Click(app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))); err != nil {
		t.Fatal(err)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, app.t("pane.find_directory"))
	if !ok {
		t.Fatal("directory search field missing")
	}
	// The field sits inside the row's 1 DIP border and 10 DIP horizontal padding.
	const padX, border = float32(10), float32(1)
	gotRight := field.Bounds.X + field.Bounds.W + padX + border
	wantRight := float32(winW) - filePaneEdgeInset
	if gotRight < wantRight-1 || gotRight > wantRight+1 {
		t.Fatalf("search box right edge %.1f, want %.1f (pane edge minus %v DIP)", gotRight, wantRight, filePaneEdgeInset)
	}
	if field.Bounds.X < filePaneEdgeInset {
		t.Fatalf("search field starts at %.1f, inside the %v DIP left inset", field.Bounds.X, filePaneEdgeInset)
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

package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
)

func newTestPane(id uint64, tabIDs ...uint64) *DirPane {
	pane := &DirPane{ID: id}
	for _, tabID := range tabIDs {
		dir := "/dir"
		if tabID%2 == 0 {
			dir = "/dir-even"
		}
		pane.Tabs = append(pane.Tabs, &Tab{
			ID:     tabID,
			HostID: "local",
			Dir:    dir,
		})
	}
	return pane
}

func TestDirSplitTreeModelTransitions(t *testing.T) {
	app := &App{}

	p1 := newTestPane(1, 101)
	root := &DirSplitNode{ID: 10, Pane: p1}
	if !root.isLeaf() || root.leafCount() != 1 || root.firstLeaf() != p1 {
		t.Fatalf("single leaf invariants failed: leaf=%v count=%d first=%p", root.isLeaf(), root.leafCount(), root.firstLeaf())
	}

	p2 := newTestPane(2, 102)
	root = app.insertDirSplitNode(root, 1, p2, SplitHorizontal, false)
	if root.isLeaf() || root.leafCount() != 2 || root.Axis != SplitHorizontal || root.Ratio != 50 {
		t.Fatalf("2-leaf split = %+v", root)
	}
	if root.First.Pane.ID != 1 || root.Second.Pane.ID != 2 {
		t.Fatalf("split order = %d,%d, want 1,2", root.First.Pane.ID, root.Second.Pane.ID)
	}
	if !root.hasAxis(SplitHorizontal) || root.hasAxis(SplitVertical) {
		t.Fatal("axis flags wrong after horizontal split")
	}
	if root.findPane(1) != p1 || root.findPane(2) != p2 || root.findPane(999) != nil {
		t.Fatal("findPane lookup failed")
	}
	if got := root.neighborPane(1); got != p2 {
		t.Fatalf("neighborPane(1) = %p, want p2", got)
	}
	if got := root.neighborPane(2); got != p1 {
		t.Fatalf("neighborPane(2) = %p, want p1", got)
	}
	if got := root.allTabs(); len(got) != 2 || got[0].ID != 101 || got[1].ID != 102 {
		t.Fatalf("allTabs = %+v", got)
	}

	// Insert before pane 1 creates a nested vertical split and order p3,p1,p2.
	p3 := newTestPane(3, 103)
	root = app.insertDirSplitNode(root, 1, p3, SplitVertical, true)
	if root.leafCount() != 3 || !root.hasAxis(SplitVertical) || !root.hasAxis(SplitHorizontal) {
		t.Fatalf("3-leaf tree count=%d axes v=%v h=%v", root.leafCount(), root.hasAxis(SplitVertical), root.hasAxis(SplitHorizontal))
	}
	if first := root.firstLeaf(); first != p3 {
		t.Fatalf("firstLeaf = %p, want p3 %p", first, p3)
	}
	if got := root.allTabs(); len(got) != 3 || got[0].ID != 103 || got[1].ID != 101 || got[2].ID != 102 {
		t.Fatalf("allTabs after insert-before = %v", tabIDs(got))
	}
	if pane, idx, tab := root.findTabByID(101); pane != p1 || idx != 0 || tab == nil || tab.ID != 101 {
		t.Fatalf("findTabByID(101) = pane %p idx %d tab %v", pane, idx, tab)
	}
	if pane, idx := root.findTabPtr(p1.Tabs[0]); pane != p1 || idx != 0 {
		t.Fatalf("findTabPtr = pane %p idx %d", pane, idx)
	}
	if ratio, ok := root.tabHorizontalRatio(101); !ok || ratio != 0.5 {
		t.Fatalf("tabHorizontalRatio(101) = %v/%v, want 0.5/true", ratio, ok)
	}
	if ratio, ok := root.tabHorizontalRatio(102); !ok || ratio != 0.5 {
		t.Fatalf("tabHorizontalRatio(102) = %v/%v, want 0.5/true", ratio, ok)
	}
	if ratio, ok := root.tabHorizontalRatio(999); ok || ratio != 0 {
		t.Fatalf("tabHorizontalRatio(999) = %v/%v, want 0/false", ratio, ok)
	}

	// Collapse removes just the targeted leaf and promotes its sibling.
	root = collapseEmptyDirPane(root, 2)
	if root.leafCount() != 2 || root.hasAxis(SplitHorizontal) || !root.hasAxis(SplitVertical) {
		t.Fatalf("collapse pane 2: count=%d v=%v h=%v", root.leafCount(), root.hasAxis(SplitVertical), root.hasAxis(SplitHorizontal))
	}
	root = collapseEmptyDirPane(root, 3)
	if !root.isLeaf() || root.Pane != p1 {
		t.Fatalf("collapse pane 3 should promote p1, got %+v", root)
	}
	if got := collapseEmptyDirPane(root, 999); !got.isLeaf() || got.Pane != p1 {
		t.Fatal("collapsing unknown pane must preserve tree")
	}
	if collapseEmptyDirPane(nil, 1) != nil {
		t.Fatal("collapse on nil tree must stay nil")
	}

	// Inserting into an unknown target is a no-op.
	before := app.insertDirSplitNode(root, 999, p2, SplitHorizontal, false)
	if before.leafCount() != 1 || before.Pane != p1 {
		t.Fatalf("insert into unknown target mutated tree: %+v", before)
	}
}

func tabIDs(tabs []*Tab) []uint64 {
	out := make([]uint64, len(tabs))
	for i, tab := range tabs {
		out[i] = tab.ID
	}
	return out
}

func TestDirSplitWorkspaceTransitionsAndCap(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	orig := app.curTab()
	if app.dirPaneCount() != 1 || app.dirRoot.leafCount() != 1 || orig == nil {
		t.Fatalf("initial tree count=%d leaf=%d tab=%v", app.dirPaneCount(), app.dirRoot.leafCount(), orig)
	}
	origRoot := app.dirRoot
	origPreview := orig.PreviewRoot
	origTabID := orig.ID

	// Split right (SplitHorizontal) clones the active tab into a new active pane.
	firstPane := app.activeDirPane()
	newPane := app.splitDirTab(firstPane.ID, 0, SplitHorizontal)
	if newPane == nil {
		t.Fatal("splitDirTab returned nil")
	}
	if app.dirPaneCount() != 2 || !app.dirRoot.hasAxis(SplitHorizontal) {
		t.Fatalf("after split count=%d axes h=%v", app.dirPaneCount(), app.dirRoot.hasAxis(SplitHorizontal))
	}
	if app.activeDirPaneID != newPane.ID {
		t.Fatalf("active pane = %d, want new pane %d", app.activeDirPaneID, newPane.ID)
	}
	if len(newPane.Tabs) != 1 || newPane.ActiveIdx != 0 {
		t.Fatalf("new pane tabs=%d active=%d", len(newPane.Tabs), newPane.ActiveIdx)
	}
	cloned := newPane.Tabs[0]
	if cloned == orig || cloned.ID == origTabID {
		t.Fatalf("split must clone tab identity: cloned=%p orig=%p id=%d origID=%d", cloned, orig, cloned.ID, origTabID)
	}
	if cloned.Dir != dirA || cloned.HostID != orig.HostID {
		t.Fatalf("cloned tab target = %s@%s, want %s", cloned.Dir, cloned.HostID, dirA)
	}
	if cloned.ShowPreview {
		t.Fatal("new split tab should start with preview collapsed")
	}
	if cloned.PreviewRoot == nil || cloned.PreviewRoot == origPreview {
		t.Fatal("split tab must own an independent preview tree")
	}
	if orig.PreviewRoot != origPreview || app.dirRoot == origRoot {
		t.Fatal("split must preserve original preview tree and install a new split root")
	}

	// Splits fill to maxDirPanes=4, then stop with a localized status note.
	for app.dirRoot.leafCount() < maxDirPanes {
		pane := app.activeDirPane()
		if got := splitDirTabWithAxis(app, pane.ID, SplitVertical); got == nil {
			t.Fatalf("split failed before cap at leafCount=%d", app.dirRoot.leafCount())
		}
	}
	if app.dirRoot.leafCount() != maxDirPanes || app.dirPaneCount() != maxDirPanes {
		t.Fatalf("expected cap %d, got leaf=%d count=%d", maxDirPanes, app.dirRoot.leafCount(), app.dirPaneCount())
	}
	app.statusNote = ""
	if got := app.splitDirTab(app.activeDirPaneID, 0, SplitHorizontal); got != nil {
		t.Fatal("split past maxDirPanes should return nil")
	}
	if app.dirRoot.leafCount() != maxDirPanes {
		t.Fatalf("split past cap changed leaf count to %d", app.dirRoot.leafCount())
	}
	if app.statusNote != app.t("note.dir_max_splits") {
		t.Fatalf("max split status = %q, want %q", app.statusNote, app.t("note.dir_max_splits"))
	}
}

func splitDirTabWithAxis(app *App, paneID uint64, axis SplitAxis) *DirPane {
	return app.splitDirTab(paneID, 0, axis)
}

func TestDirTabReorderMoveSwitchAndCollapse(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	rootTab := app.curTab()
	pane1 := app.activeDirPane()
	pane2 := app.splitDirTab(pane1.ID, 0, SplitHorizontal)
	if pane2 == nil {
		t.Fatal("setup split failed")
	}
	pane1 = app.dirRoot.findPane(pane1.ID)
	if pane1 == nil {
		t.Fatal("pane1 disappeared")
	}

	// Add a second tab to pane1 and switch between them.
	newTab := app.openNewTabInPane(pane1.ID)
	if newTab == nil || len(pane1.Tabs) != 2 {
		t.Fatalf("openNewTabInPane failed: tab=%v tabs=%d", newTab, len(pane1.Tabs))
	}
	if newTab.ID == rootTab.ID || newTab.Dir != dirA {
		t.Fatalf("new tab identity/target wrong: id=%d dir=%q", newTab.ID, newTab.Dir)
	}
	if pane1.ActiveIdx != 1 {
		t.Fatalf("new tab should become active: idx=%d", pane1.ActiveIdx)
	}
	app.switchDirTab(pane1.ID, 0)
	if pane1.ActiveIdx != 0 || app.activeDirPaneID != pane1.ID || app.curTab() != pane1.Tabs[0] {
		t.Fatalf("switchDirTab to 0 failed: active=%d pane=%d cur=%p", pane1.ActiveIdx, app.activeDirPaneID, app.curTab())
	}
	app.switchDirTab(pane1.ID, 99)
	if pane1.ActiveIdx != 0 {
		t.Fatal("out-of-range switchDirTab mutated active index")
	}

	// Reorder [rootTab, newTab] -> [newTab, rootTab] while keeping active tab.
	app.reorderDirTab(pane1.ID, 0, 2)
	if pane1.Tabs[0] != newTab || pane1.Tabs[1] != rootTab {
		t.Fatalf("reorder result = %v, want [newTab rootTab]", tabIDs(pane1.Tabs))
	}
	if pane1.ActiveIdx != 1 || pane1.activeTab() != rootTab {
		t.Fatalf("reorder active idx=%d want 1 (rootTab)", pane1.ActiveIdx)
	}
	app.reorderDirTab(pane1.ID, 0, 99) // clamped to end, moving newTab back to end
	if pane1.Tabs[1] != newTab {
		t.Fatalf("clamped reorder = %v, want newTab at end", tabIDs(pane1.Tabs))
	}

	// Move rootTab from pane1 to pane2 at index 0; pane1 still has newTab.
	pane2ActiveBefore := pane2.activeTab()
	app.moveDirTabToPane(pane1.ID, rootTab.ID, pane2.ID, 0)
	if len(pane1.Tabs) != 1 || pane1.Tabs[0] != newTab {
		t.Fatalf("pane1 after move = %v, want [newTab]", tabIDs(pane1.Tabs))
	}
	if len(pane2.Tabs) != 2 || pane2.Tabs[0] != rootTab || pane2.Tabs[1] != pane2ActiveBefore {
		t.Fatalf("pane2 after move = %v, want [rootTab old]", tabIDs(pane2.Tabs))
	}
	if pane2.ActiveIdx != 0 || app.activeDirPaneID != pane2.ID || app.curTab() != rootTab {
		t.Fatalf("move focus wrong: idx=%d activePane=%d cur=%p", pane2.ActiveIdx, app.activeDirPaneID, app.curTab())
	}

	// Moving pane1's last remaining tab collapses the now-empty pane.
	app.moveDirTabToPane(pane1.ID, newTab.ID, pane2.ID, 1)
	if app.dirRoot.leafCount() != 1 || app.dirPaneCount() != 1 {
		t.Fatalf("empty source pane should collapse: leaf=%d count=%d", app.dirRoot.leafCount(), app.dirPaneCount())
	}
	if got := app.dirRoot.firstLeaf(); got == nil || len(got.Tabs) != 3 || got.Tabs[0] != rootTab || got.Tabs[1] != newTab || got.Tabs[2] != pane2ActiveBefore {
		t.Fatalf("collapsed remaining pane tabs = %v, want [rootTab newTab clone]", tabIDs(got.Tabs))
	} else if app.activeDirPaneID != got.ID || app.curTab() != newTab {
		t.Fatalf("post-collapse focus activePane=%d cur=%p want pane=%d newTab", app.activeDirPaneID, app.curTab(), got.ID)
	}

	// Closing down to one tab works, then the last-tab close is a no-op.
	remaining := app.dirRoot.firstLeaf()
	app.closeDirTab(remaining.ID, newTab.ID)
	if len(remaining.Tabs) != 2 || app.totalTabCount() != 2 {
		t.Fatalf("close one of three tabs: len=%d total=%d", len(remaining.Tabs), app.totalTabCount())
	}
	app.closeDirTab(remaining.ID, rootTab.ID)
	if len(remaining.Tabs) != 1 || remaining.Tabs[0] != pane2ActiveBefore || app.totalTabCount() != 1 {
		t.Fatalf("close down to one tab: %v total=%d", tabIDs(remaining.Tabs), app.totalTabCount())
	}
	last := remaining.Tabs[0]
	app.closeDirTab(remaining.ID, last.ID)
	if len(remaining.Tabs) != 1 || remaining.Tabs[0] != last {
		t.Fatalf("closing last tab must be a no-op: %v", tabIDs(remaining.Tabs))
	}
}

func TestDropZoneMappingsAndGeometry(t *testing.T) {
	mapping := []struct {
		zone   PreviewDropZone
		axis   SplitAxis
		before bool
	}{
		{DropZoneLeft, SplitHorizontal, true},
		{DropZoneRight, SplitHorizontal, false},
		{DropZoneTop, SplitVertical, true},
		{DropZoneBottom, SplitVertical, false},
		{DropZoneCenter, SplitHorizontal, false},
		{PreviewDropZone(99), SplitHorizontal, false},
	}
	for _, tc := range mapping {
		axis, before := dropZoneToSplit(tc.zone)
		if axis != tc.axis || before != tc.before {
			t.Errorf("dropZoneToSplit(%v) = %v/%v, want %v/%v", tc.zone, axis, before, tc.axis, tc.before)
		}
	}

	type zoneFn func(x, y, w, h float32, allowSplit bool) PreviewDropZone
	check := func(name string, fn zoneFn) {
		t.Helper()
		cases := []struct {
			name       string
			x, y, w, h float32
			allowSplit bool
			want       PreviewDropZone
		}{
			{"left", 10, 250, 1000, 500, true, DropZoneLeft},
			{"right", 990, 250, 1000, 500, true, DropZoneRight},
			{"top", 500, 10, 1000, 500, true, DropZoneTop},
			{"bottom", 500, 490, 1000, 500, true, DropZoneBottom},
			{"center", 500, 250, 1000, 500, true, DropZoneCenter},
			{"disabled", 10, 250, 1000, 500, false, DropZoneCenter},
			{"zero-width", 10, 250, 0, 500, true, DropZoneCenter},
			{"zero-height", 10, 250, 1000, 0, true, DropZoneCenter},
			{"clamped-negative", -100, 250, 1000, 500, true, DropZoneLeft},
			{"clamped-over", 1200, 250, 1000, 500, true, DropZoneRight},
			{"corner-tie-left", 0, 0, 1000, 500, true, DropZoneLeft},
		}
		for _, tc := range cases {
			if got := fn(tc.x, tc.y, tc.w, tc.h, tc.allowSplit); got != tc.want {
				t.Errorf("%s %s = %v, want %v", name, tc.name, got, tc.want)
			}
		}
	}
	check("preview", computePreviewDropZone)
	check("dir", computeDirDropZone)
}

package mainwin

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newTestAppForPreview(t *testing.T) (*App, string, func()) {
	t.Helper()
	tmp := t.TempDir()
	files := map[string]string{
		"a.go":   "package main\nfunc a() {}\n",
		"b.md":   "# Hello\nworld\n",
		"c.txt":  "plain text c\n",
		"d.json": `{"ok": true}` + "\n",
		"e.yaml": "name: sonar\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(tmp, "folder1"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eng.Indexer.ScanAll(context.Background())
	_ = eng.Search.Reload(context.Background())

	app := NewApp(eng, tmp)
	cleanup := func() {
		app.Close()
		_ = eng.Close()
	}
	return app, tmp, cleanup
}

func TestComputePreviewDropZone(t *testing.T) {
	w, h := float32(400), float32(400)
	if z := computePreviewDropZone(40, 200, w, h, true); z != DropZoneLeft {
		t.Fatalf("expected DropZoneLeft, got %v", z)
	}
	if z := computePreviewDropZone(360, 200, w, h, true); z != DropZoneRight {
		t.Fatalf("expected DropZoneRight, got %v", z)
	}
	if z := computePreviewDropZone(200, 40, w, h, true); z != DropZoneTop {
		t.Fatalf("expected DropZoneTop, got %v", z)
	}
	if z := computePreviewDropZone(200, 360, w, h, true); z != DropZoneBottom {
		t.Fatalf("expected DropZoneBottom, got %v", z)
	}
	if z := computePreviewDropZone(200, 200, w, h, true); z != DropZoneCenter {
		t.Fatalf("expected DropZoneCenter, got %v", z)
	}
	// When allowSplit is false, edges fall back to Center.
	if z := computePreviewDropZone(10, 200, w, h, false); z != DropZoneCenter {
		t.Fatalf("expected DropZoneCenter when allowSplit=false, got %v", z)
	}
}

func TestPreviewTabsEphemeralPinDedupAndEmptyState(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// File directory split button should no longer exist in workspace toolbar.
	if tt.HasText("Split") {
		t.Fatalf("expected legacy directory 'Split' toolbar pill to be removed")
	}

	pane := app.activePreviewPane()
	tab := app.curTab()
	if tab.ShowPreview || tab.SelectedIdx != -1 || len(pane.Tabs) != 0 {
		t.Fatalf("expected preview collapsed and no selection initially, got showPreview=%v sel=%d tabs=%d", tab.ShowPreview, tab.SelectedIdx, len(pane.Tabs))
	}

	// Single-clicking through files auto-expands preview and reuses the single ephemeral tab (not accumulate tabs).
	// Filtered order: [0]=folder1, [1]=a.go, [2]=b.md, [3]=c.txt, [4]=d.json, [5]=e.yaml
	app.handleRowClick(tab, 1, 0) // a.go
	if !tab.ShowPreview || len(pane.Tabs) != 1 || pane.Tabs[0].Pinned {
		t.Fatalf("expected clicking a.go to auto-expand preview with 1 ephemeral tab, got show=%v len=%d", tab.ShowPreview, len(pane.Tabs))
	}
	app.handleRowClick(tab, 2, 0) // b.md
	tt.Frame()
	if len(pane.Tabs) != 1 || pane.Tabs[0].Title() != "b.md" || pane.Tabs[0].Pinned {
		t.Fatalf("expected single ephemeral tab updated to b.md, got count=%d title=%q pinned=%v", len(pane.Tabs), pane.Tabs[0].Title(), pane.Tabs[0].Pinned)
	}

	// Pinning b.md then clicking c.txt creates a new ephemeral tab alongside pinned b.md.
	app.pinPreviewTab(pane.ID, pane.Tabs[0].ID, true)
	app.handleRowClick(tab, 3, 0) // c.txt
	tt.Frame()
	if len(pane.Tabs) != 2 || !pane.Tabs[0].Pinned || pane.Tabs[1].Pinned || pane.Tabs[1].Title() != "c.txt" {
		t.Fatalf("expected [pinned b.md, ephemeral c.txt], got %+v", pane.Tabs)
	}

	// Clicking folder1 opens multi-column preview and clears ephemeral c.txt without disturbing pinned b.md.
	app.handleRowClick(tab, 0, 0) // folder1
	tt.Frame()
	if !tab.MultiCol.Active {
		t.Fatalf("expected clicking folder1 in List view to open multi-column")
	}
	if len(pane.Tabs) != 1 || pane.Tabs[0].Title() != "b.md" || !pane.Tabs[0].Pinned {
		t.Fatalf("expected folder selection to clear ephemeral tab while preserving pinned b.md, got %+v", pane.Tabs)
	}

	// Same-pane deduplication: clicking b.md collapses multi-column and activates existing pinned tab instead of creating duplicate.
	app.handleRowClick(tab, 2, 0) // b.md
	if tab.MultiCol.Active || len(pane.Tabs) != 1 || pane.ActiveIdx != 0 {
		t.Fatalf("expected same-pane dedup to activate index 0 and close multi-column, got multi=%v len=%d active=%d", tab.MultiCol.Active, len(pane.Tabs), pane.ActiveIdx)
	}

	// Editable content plugins enter edit mode and pin the ephemeral tab;
	// blocked runtime state still refuses edit mode.
	app.handleRowClick(tab, 1, 0) // a.go into ephemeral slot
	eph := pane.Tabs[1]
	if eph.Pinned {
		t.Fatalf("expected a.go tab to start ephemeral")
	}
	app.setPreviewTabEditMode(eph, true)
	if !eph.Pinned || !eph.EditMode {
		t.Fatalf("expected editable a.go tab to enter edit mode and pin, got pinned=%v edit=%v", eph.Pinned, eph.EditMode)
	}
	app.setPreviewTabEditMode(eph, false)
	if eph.EditMode {
		t.Fatalf("expected a.go tab to leave edit mode")
	}
	eph.EditBlockReason = "encoding"
	app.setPreviewTabEditMode(eph, true)
	if eph.EditMode {
		t.Fatalf("expected blocked a.go tab to refuse edit mode")
	}
	eph.EditBlockReason = ""

	// Multi-item drop (including folders) opens all dropped entries as pinned tabs.
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths: []string{
			filepath.Join(tmp, "folder1"),
			filepath.Join(tmp, "c.txt"),
			filepath.Join(tmp, "d.json"),
		},
	}, pane.ID, DropZoneCenter, -1)
	if len(pane.Tabs) != 5 || pane.activeTab().Title() != "d.json" {
		t.Fatalf("expected 5 pinned tabs with d.json active, got len=%d active=%q", len(pane.Tabs), pane.activeTab().Title())
	}

	// Dropping a folder onto a split edge creates a metadata-only preview split pane.
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{filepath.Join(tmp, "folder1")},
	}, pane.ID, DropZoneRight, -1)
	if app.curPreviewRoot().leafCount() != 2 {
		t.Fatalf("expected directory drop on right edge to create a split pane, got leafCount=%d", app.curPreviewRoot().leafCount())
	}
	if rightPane := app.activePreviewPane(); rightPane == nil || rightPane.activeTab() == nil || !app.previewTabIsMetadataOnly(rightPane.activeTab()) {
		t.Fatalf("expected split directory tab to be metadata-only")
	}
	app.closeAllPreviewTabsInPane(app.activePreviewPane().ID)

	// Closing all tabs auto-collapses the preview panel.
	app.closeAllPreviewTabsInPane(pane.ID)
	tt.Frame()
	if app.showPreview || tab.ShowPreview {
		t.Fatalf("expected preview to auto-collapse when last tab is closed")
	}
}

func TestPreviewRecursiveSplitsMaxLimitReorderCollapseAndShortcuts(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// Select a.go so preview has an active file tab.
	app.handleRowClick(app.curTab(), 1, 0) // a.go
	tt.Frame()
	initialPreviewW := app.curTab().PreviewWidth

	// Cmd+\ splits active preview tab right and auto-expands narrow preview width.
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 2 || !app.curPreviewRoot().hasAxis(SplitHorizontal) {
		t.Fatalf("expected 2 horizontal split panes after Cmd+\\, got %d", app.curPreviewRoot().leafCount())
	}
	if app.curTab().PreviewWidth <= initialPreviewW {
		t.Fatalf("expected previewWidth to auto-expand on first horizontal split: before=%v after=%v", initialPreviewW, app.curTab().PreviewWidth)
	}

	// Cmd+Shift+\ splits focused preview pane down -> 3 panes (nested horizontal + vertical).
	tt.Key(ui.Cmd|ui.Shift, ui.KeyBackslash)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 3 || !app.curPreviewRoot().hasAxis(SplitVertical) {
		t.Fatalf("expected 3 nested panes after Cmd+Shift+\\, got %d", app.curPreviewRoot().leafCount())
	}

	// Dragging a file to Top edge creates 4th pane.
	p3 := app.activePreviewPane()
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{filepath.Join(tmp, "b.md")},
	}, p3.ID, DropZoneTop, -1)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 4 {
		t.Fatalf("expected 4 panes, got %d", app.curPreviewRoot().leafCount())
	}

	// Attempting a 5th split respects maxPreviewPanes=4 and falls back to opening in target pane.
	p4 := app.activePreviewPane()
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{filepath.Join(tmp, "c.txt")},
	}, p4.ID, DropZoneLeft, -1)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 4 {
		t.Fatalf("expected pane count capped at 4, got %d", app.curPreviewRoot().leafCount())
	}
	if len(p4.Tabs) != 2 || p4.activeTab().Title() != "c.txt" {
		t.Fatalf("expected fallback to open c.txt in target pane, got len=%d", len(p4.Tabs))
	}

	// Reorder tabs within p4: drag c.txt (idx 1) before b.md (idx 0).
	cTab := p4.Tabs[1]
	app.handleDropPreviewTab(PreviewTabDragPayload{PaneID: p4.ID, TabID: cTab.ID}, p4.ID, DropZoneCenter, 0)
	if p4.Tabs[0].ID != cTab.ID || p4.ActiveIdx != 0 {
		t.Fatalf("expected c.txt reordered to index 0, got %q active=%d", p4.Tabs[0].Title(), p4.ActiveIdx)
	}

	// Cmd+Shift+W closes active preview tab (c.txt) without closing directory tab; closing last tab in p4 collapses pane back to 3.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyW)
	tt.Frame()
	if len(p4.Tabs) != 1 || p4.Tabs[0].Title() != "b.md" {
		t.Fatalf("expected Cmd+Shift+W to close c.txt, leaving b.md")
	}

	// Dragging single-tab pane's sole tab onto its own edge is a no-op.
	soleTab := p4.Tabs[0]
	app.handleDropPreviewTab(PreviewTabDragPayload{PaneID: p4.ID, TabID: soleTab.ID}, p4.ID, DropZoneRight, -1)
	if app.curPreviewRoot().leafCount() != 4 || len(p4.Tabs) != 1 {
		t.Fatalf("expected self-edge drop on single-tab pane to be a no-op")
	}

	// Closing b.md via Cmd+Shift+W empties p4 and automatically collapses it to 3 panes.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyW)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 3 {
		t.Fatalf("expected empty split pane to auto-collapse to 3 panes, got %d", app.curPreviewRoot().leafCount())
	}

	// Rename & Trash sync: open d.json, rename it, verify tab updates; then trash it, verify tab closes.
	curPane := app.activePreviewPane()
	dPath := filepath.Join(tmp, "d.json")
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{dPath},
	}, curPane.ID, DropZoneCenter, -1)
	renamedPath := filepath.Join(tmp, "d_renamed.json")
	if err := os.Rename(dPath, renamedPath); err != nil {
		t.Fatal(err)
	}
	app.syncPreviewTabsOnRename(provider.LocalHostID, dPath, renamedPath)
	if curPane.activeTab().Title() != "d_renamed.json" {
		t.Fatalf("expected preview tab title updated on rename, got %q", curPane.activeTab().Title())
	}
	app.syncPreviewTabsOnTrash(provider.LocalHostID, []string{renamedPath})
	if _, found := curPane.findTabByPath(provider.LocalHostID, renamedPath); found != nil {
		t.Fatalf("expected trashed file preview tab to be closed")
	}
}

func TestHeadlessPointerDragToPreviewEdgeSplits(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// Select a.go first so the preview pane expands and is non-empty.
	app.handleRowClick(app.curTab(), 1, 0) // a.go
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// 1. Drag b.md to the right edge of the preview pane -> Split Right
	bRect, ok := tt.Find("b.md")
	if !ok {
		t.Fatalf("could not locate b.md in rendered UI")
	}
	startX, startY := bRect.X+bRect.W/2, bRect.Y+bRect.H/2
	tt.Press(startX, startY)
	tt.Move(startX+20, startY)
	tt.Move(1280, 420)
	tt.Frame()

	if !tt.HasText("→ Split Right") {
		t.Fatalf("expected '→ Split Right' edge drop hint overlay while dragging over right edge")
	}

	tt.Release(1280, 420)
	tt.Frame()

	if app.curPreviewRoot().leafCount() != 2 || !app.curPreviewRoot().hasAxis(SplitHorizontal) {
		t.Fatalf("expected releasing on right edge to create 2 horizontal preview split panes, got %d", app.curPreviewRoot().leafCount())
	}
	if act := app.activePreviewTab(); act == nil || act.Title() != "b.md" {
		t.Fatalf("expected new right split pane to preview b.md, got %+v", act)
	}

	// 2. Drag c.txt to the bottom edge of the right preview pane -> Split Down (3 panes)
	cRect, ok := tt.Find("c.txt")
	if !ok {
		t.Fatalf("could not locate c.txt in rendered UI")
	}
	cx, cy := cRect.X+cRect.W/2, cRect.Y+cRect.H/2
	tt.Press(cx, cy)
	tt.Move(cx+20, cy)
	tt.Move(1150, 740)
	tt.Frame()

	if !tt.HasText("↓ Split Down") {
		t.Fatalf("expected '↓ Split Down' edge drop hint overlay while dragging over bottom edge")
	}

	tt.Release(1150, 740)
	tt.Frame()

	if app.curPreviewRoot().leafCount() != 3 || !app.curPreviewRoot().hasAxis(SplitVertical) {
		t.Fatalf("expected releasing on bottom edge to create 3 nested preview split panes, got %d", app.curPreviewRoot().leafCount())
	}
	if act := app.activePreviewTab(); act == nil || act.Title() != "c.txt" {
		t.Fatalf("expected new bottom split pane to preview c.txt, got %+v", act)
	}

	// 3. Drag d.json to the center of the bottom-right preview pane -> Open as New Tab (stays 3 panes, 2 tabs in that pane)
	dRect, ok := tt.Find("d.json")
	if !ok {
		t.Fatalf("could not locate d.json in rendered UI")
	}
	dx, dy := dRect.X+dRect.W/2, dRect.Y+dRect.H/2
	tt.Press(dx, dy)
	tt.Move(dx+20, dy)
	tt.Move(1150, 620)
	tt.Frame()

	if !tt.HasText("Open as New Tab") {
		t.Fatalf("expected 'Open as New Tab' center drop hint overlay while dragging over center")
	}

	tt.Release(1150, 620)
	tt.Frame()

	if app.curPreviewRoot().leafCount() != 3 {
		t.Fatalf("expected center drop to keep 3 panes, got %d", app.curPreviewRoot().leafCount())
	}
	activePane := app.activePreviewPane()
	if len(activePane.Tabs) != 2 || activePane.activeTab().Title() != "d.json" {
		t.Fatalf("expected center drop to add d.json as 2nd tab, got len=%d active=%q", len(activePane.Tabs), activePane.activeTab().Title())
	}
}

func TestPreviewIsolatedPerDirectoryTab(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// Tab 0: select a.go and split b.md to the right (2 preview panes)
	app.handleRowClick(app.curTab(), 1, 0) // a.go
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{filepath.Join(tmp, "b.md")},
	}, app.activePreviewPane().ID, DropZoneRight, -1)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 2 {
		t.Fatalf("expected Tab 0 to have 2 preview panes, got %d", app.curPreviewRoot().leafCount())
	}

	// Open Tab 1 via Cmd+T (Onboarding) -> starts with its own fresh single preview pane
	tt.Key(ui.Cmd, ui.KeyT)
	tt.Frame()
	pane := app.activeDirPane()
	if len(pane.Tabs) != 2 || pane.ActiveIdx != 1 {
		t.Fatalf("expected 2 directory tabs with Tab 1 active")
	}
	if !app.curTab().Onboarding {
		t.Fatalf("expected Cmd+T to open an Onboarding tab")
	}
	if app.curPreviewRoot().leafCount() != 1 {
		t.Fatalf("expected new Tab 1 to start with 1 preview pane, got %d", app.curPreviewRoot().leafCount())
	}
	// Navigate Tab 1 to the test directory, then open c.txt in its preview
	app.navigateSidebarLocation(app.curTab(), provider.LocalHostID, tmp)
	tt.Frame()
	if app.curTab().Onboarding || app.curTab().Dir != tmp {
		t.Fatalf("expected Tab 1 to navigate to %q, got onboarding=%v dir=%q", tmp, app.curTab().Onboarding, app.curTab().Dir)
	}
	app.handleRowClick(app.curTab(), 3, 0) // c.txt
	tt.Frame()
	if act := app.activePreviewTab(); act == nil || act.Title() != "c.txt" {
		t.Fatalf("expected Tab 1 active preview to be c.txt, got %+v", act)
	}

	// Switch back to Tab 0 -> Tab 0 still has its 2 preview panes with b.md active!
	app.switchWorkspaceTab(0)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 2 {
		t.Fatalf("expected Tab 0 to preserve its 2 preview panes, got %d", app.curPreviewRoot().leafCount())
	}
	if act := app.activePreviewTab(); act == nil || act.Title() != "b.md" {
		t.Fatalf("expected Tab 0 to preserve active preview b.md, got %+v", act)
	}

	// Switch back to Tab 1 -> still single pane showing c.txt!
	app.switchWorkspaceTab(1)
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 1 || app.activePreviewTab().Title() != "c.txt" {
		t.Fatalf("expected Tab 1 to preserve single pane c.txt")
	}

	// Close Tab 1 -> cleanly returns to Tab 0 with its 2 preview panes intact
	app.closeWorkspaceTab(1)
	tt.Frame()
	if app.totalTabCount() != 1 || app.curPreviewRoot().leafCount() != 2 {
		t.Fatalf("expected closing Tab 1 to return to Tab 0 with 2 preview panes")
	}
}

func TestRenderPreviewSplitSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_PREVIEW_SHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_PREVIEW_SHOT_DIR to render preview split screenshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rootDir, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	previewDir := filepath.Join(rootDir, "internal", "preview")

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{rootDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	_ = eng.Search.Reload(context.Background())

	app := NewApp(eng, previewDir)
	defer app.Close()
	// Add a second directory tab so the full-width top tab bar showcases tab-scoped preview hierarchy
	secondDirTab := app.newWorkspaceTab(provider.LocalHostID, filepath.Join(rootDir, "internal"))
	pane := app.activeDirPane()
	pane.Tabs = append(pane.Tabs, secondDirTab)
	app.loadTab(secondDirTab)
	pane.ActiveIdx = 0

	app.SetChromePlatform("darwin")
	tt := ui.NewTester(app.View, 1360, 840)
	tt.SetScale(2)
	tt.Frame()

	savePNG := func(name string) {
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Dragging manager.go over right edge of preview pane (showing "→ 向右分屏" overlay)
	mRect, ok := tt.Find("manager.go")
	if !ok {
		t.Fatalf("could not find manager.go")
	}
	sx, sy := mRect.X+mRect.W/2, mRect.Y+mRect.H/2
	tt.Press(sx, sy)
	tt.Move(sx+24, sy)
	tt.Move(1310, 440)
	tt.Frame()
	savePNG("01-drag-split-right-overlay.png")

	// Release to split right!
	tt.Release(1310, 440)
	tt.Frame()

	// 2. Open manager_test.go in a bottom split on the right pane, plus add README.md as a 2nd tab in top-right pane
	rightPane := app.activePreviewPane()
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{filepath.Join(rootDir, "README.md")},
	}, rightPane.ID, DropZoneCenter, -1)
	app.handleDropFilesToPreview(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{filepath.Join(previewDir, "manager_test.go")},
	}, rightPane.ID, DropZoneBottom, -1)
	tt.Frame()
	savePNG("02-nested-3pane-tabs-dark.png")

	// 3. Light mode of the same nested 3-pane split + tabs
	app.toggleTheme()
	tt.Frame()
	savePNG("03-nested-3pane-tabs-light.png")

	// 4. Empty state after closing all tabs (back to dark mode)
	app.toggleTheme()
	for app.curPreviewRoot().leafCount() > 1 {
		app.closeAllPreviewTabsInPane(app.activePreviewPane().ID)
	}
	app.closeAllPreviewTabsInPane(app.activePreviewPane().ID)
	tt.Frame()
	savePNG("04-preview-empty-state-dark.png")
}

func TestPreviewTabHoverCloseAndOverlayLayout(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Create a long-named file inside folder1 so its preview tab title is unique
	// when the directory pane is at tmp.
	longName := "very_long_preview_tab_filename_for_hover_test.txt"
	longPath := filepath.Join(tmp, "folder1", longName)
	if err := os.WriteFile(longPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent, ok := app.statEntryForPreview(provider.LocalHostID, longPath)
	if !ok {
		t.Fatalf("failed to stat %s", longPath)
	}
	app.openFileInNewPreviewTab(ent)

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	closeTip := app.t("preview.close_tab")
	if _, ok := tt.Find(closeTip); ok {
		t.Fatal("preview tab close button should be hidden by default when not hovered")
	}

	titleRectBefore, ok := tt.Find(longName)
	if !ok {
		t.Fatalf("expected preview tab title %q to be rendered", longName)
	}

	// Hover the preview tab pill: close button should appear overlaid on the right
	// without shrinking or shifting the title text bounds.
	tt.Move(titleRectBefore.X+titleRectBefore.W/2, titleRectBefore.Y+titleRectBefore.H/2)
	tt.Frame()

	closeRect, ok := tt.Find(closeTip)
	if !ok {
		t.Fatal("expected preview tab close button to appear on hover")
	}
	titleRectAfter, ok := tt.Find(longName)
	if !ok {
		t.Fatalf("expected preview tab title %q to remain rendered on hover", longName)
	}
	if titleRectAfter != titleRectBefore {
		t.Fatalf("hover close button should overlay without taking title space: before=%+v after=%+v", titleRectBefore, titleRectAfter)
	}
	if closeRect.X < titleRectBefore.X {
		t.Fatalf("expected close button on the right side of the tab: title=%+v close=%+v", titleRectBefore, closeRect)
	}

	// Clicking the close button closes the preview tab.
	if err := tt.Click(closeTip); err != nil {
		t.Fatalf("click close button: %v", err)
	}
	tt.Frame()

	if pane := app.activePreviewPane(); len(pane.Tabs) != 0 {
		t.Fatalf("expected preview tab to close on close button click, got %d tabs", len(pane.Tabs))
	}
}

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

func TestDelayedAutoPreviewListAndDoubleClick(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangZH)
	var openedPaths []string
	app.openPathFn = func(p string) error {
		openedPaths = append(openedPaths, p)
		return nil
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	tab := app.curTab()
	if tab.ShowPreview || !tab.AutoPreview {
		t.Fatalf("expected preview initially collapsed with AutoPreview=true, got show=%v auto=%v", tab.ShowPreview, tab.AutoPreview)
	}

	// 1. Single-click folder in List view: selects immediately, delays multi-column preview by 200ms
	// without opening the right-hand file preview pane.
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("click nested_dir: %v", err)
	}
	tt.Frame()
	if ent, ok := app.selectedEntry(tab); !ok || ent.Name != "nested_dir" {
		t.Fatalf("expected nested_dir selected immediately, got %+v (ok=%v)", ent, ok)
	}
	if tab.ShowPreview || tab.MultiCol.Active {
		t.Fatalf("expected preview and multi-column to stay collapsed immediately after single click")
	}

	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview || tab.MultiCol.Active {
		t.Fatalf("expected preview and multi-column to stay collapsed at 150ms before 200ms delay")
	}

	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 1 {
		t.Fatalf("expected multi-column preview to auto-expand at 200ms, active=%v cols=%d", tab.MultiCol.Active, len(tab.MultiCol.Columns))
	}
	if tab.ShowPreview {
		t.Fatalf("expected right-hand file preview pane to stay collapsed when only a folder is selected")
	}

	// 2. Clicking a regular file in Column 0 collapses multi-column and opens file preview after 200ms.
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt: %v", err)
	}
	tt.Frame()
	if tab.MultiCol.Active {
		t.Fatalf("expected clicking regular file in Column 0 to collapse multi-column")
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatalf("expected file preview to expand 200ms after clicking a_small.txt")
	}
	if pt := app.activePreviewTab(); pt == nil || pt.Title() != "a_small.txt" {
		t.Fatalf("expected preview tab for a_small.txt, got %+v", pt)
	}

	// Collapse preview via blank click.
	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected preview collapsed after blank click")
	}

	// 3. Double-clicking a folder within 200ms enters the folder without flashing preview open.
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("first click nested_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("second click nested_dir: %v", err)
	}
	tt.Frame()
	if tab.Dir != filepath.Join(dirA, "nested_dir") {
		t.Fatalf("expected double-click to enter nested_dir, got %q", tab.Dir)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected preview to remain collapsed after double-clicking folder")
	}

	// 4. Double-clicking a file within 200ms opens it externally without expanding preview.
	app.navigateTo(tab, provider.LocalHostID, dirA, "")
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("first click a_small.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("second click a_small.txt: %v", err)
	}
	tt.Frame()
	if len(openedPaths) != 1 || openedPaths[0] != filepath.Join(dirA, "a_small.txt") {
		t.Fatalf("expected double-click to open a_small.txt externally, got %v", openedPaths)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected preview to remain collapsed after double-clicking file")
	}

	// 5. A fresh single-click on the same file afterwards still auto-expands preview after 200ms.
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("subsequent click a_small.txt: %v", err)
	}
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected preview collapsed immediately on subsequent single click")
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatalf("expected preview to expand 200ms after subsequent single click")
	}
}

func TestDelayedAutoPreviewGridTreeAndRecent(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangZH)
	nestedDir := filepath.Join(dirA, "nested_dir")

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	// 1. Grid view: single-click delays 200ms; double-click enters folder without expanding preview.
	app.SetViewModeForTab(tab, ViewGrid)
	tt.Frame()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("grid click a_small.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("grid: expected preview collapsed before 200ms")
	}
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatalf("grid: expected preview expanded at 200ms")
	}

	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("grid first click nested_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("grid second click nested_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if tab.Dir != nestedDir || tab.ShowPreview {
		t.Fatalf("grid: expected double-click to enter %q with preview collapsed, got dir=%q show=%v", nestedDir, tab.Dir, tab.ShowPreview)
	}

	// 2. Tree view: single-click folder expands tree inline immediately while preview delays 200ms;
	// double-clicking folder enters without expanding preview.
	app.navigateTo(tab, provider.LocalHostID, dirA, "")
	app.SetViewModeForTab(tab, ViewTree)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)

	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("tree click nested_dir: %v", err)
	}
	tt.Frame()
	if !tab.TreeExpanded[nestedDir] {
		t.Fatalf("tree: expected single-click folder to expand tree rows immediately")
	}
	if tab.ShowPreview || tab.MultiCol.Active {
		t.Fatalf("tree: expected preview and multi-column collapsed immediately after single click")
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview || tab.MultiCol.Active {
		t.Fatalf("tree: expected clicking folder in Tree view to keep preview and multi-column collapsed")
	}

	app.handleDirBlankClick(tab)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("tree first click nested_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click("nested_dir"); err != nil {
		t.Fatalf("tree second click nested_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if tab.Dir != nestedDir || tab.ShowPreview {
		t.Fatalf("tree: expected double-click to enter %q with preview collapsed, got dir=%q show=%v", nestedDir, tab.Dir, tab.ShowPreview)
	}

	// 3. Recent view: single-click delays 200ms; double-click opens externally without expanding preview.
	rApp, home, now := newRecentTestApp(t)
	var recentOpened []string
	rApp.openPathFn = func(p string) error {
		recentOpened = append(recentOpened, p)
		return nil
	}
	rApp.SetChromePlatform("darwin")
	doc := filepath.Join(home, "recent-doc.txt")
	if err := os.WriteFile(doc, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := rApp.eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, doc, now.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	rTT := ui.NewTester(rApp.View, 1320, 820)
	rTT.Frame()
	rTab := rApp.curTab()
	rApp.navigateRecent(rTab, recent.TabOpened, true)
	rTT.Frame()

	if err := rTT.Click("recent-doc.txt"); err != nil {
		t.Fatalf("recent click: %v", err)
	}
	rTT.Frame()
	rTT.Advance(150 * time.Millisecond)
	rTT.Frame()
	if rTab.ShowPreview {
		t.Fatalf("recent: expected preview collapsed before 200ms")
	}
	rTT.Advance(50 * time.Millisecond)
	rTT.Frame()
	if !rTab.ShowPreview {
		t.Fatalf("recent: expected preview expanded at 200ms")
	}

	rApp.handleDirBlankClick(rTab)
	rTT.Frame()
	rTT.Advance(600 * time.Millisecond)
	if err := rTT.Click("recent-doc.txt"); err != nil {
		t.Fatalf("recent first click: %v", err)
	}
	rTT.Frame()
	rTT.Advance(100 * time.Millisecond)
	if err := rTT.Click("recent-doc.txt"); err != nil {
		t.Fatalf("recent second click: %v", err)
	}
	rTT.Frame()
	rTT.Advance(500 * time.Millisecond)
	rTT.Frame()
	if len(recentOpened) != 1 || recentOpened[0] != doc || rTab.ShowPreview {
		t.Fatalf("recent: expected double-click to open %q without expanding preview, opened=%v show=%v", doc, recentOpened, rTab.ShowPreview)
	}
}

func TestDelayedAutoPreviewResetAndCancelConditions(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangZH)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	// 1. Clicking another entry within 200ms resets the delay timer.
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("z_big.txt"); err != nil {
		t.Fatalf("click z_big.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(120 * time.Millisecond) // 240ms since first click, 120ms since second
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected timer reset when clicking another entry")
	}
	tt.Advance(80 * time.Millisecond) // 200ms since second click
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatalf("expected preview to expand 200ms after second click")
	}
	if pt := app.activePreviewTab(); pt == nil || pt.Title() != "z_big.txt" {
		t.Fatalf("expected preview for z_big.txt, got %+v", pt)
	}

	resetCollapsed := func() {
		app.handleDirBlankClick(tab)
		tt.Frame()
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
	}

	// 2. Clicking blank area cancels pending expand.
	resetCollapsed()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt before blank cancel: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	rFile, ok := tt.Find("z_big.txt")
	if !ok {
		t.Fatal("locate z_big.txt")
	}
	tt.ClickAt(rFile.X+20, rFile.Y+rFile.H+100)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected blank click to cancel pending auto-preview")
	}

	// 3. Modifier multi-select click cancels pending expand.
	resetCollapsed()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt before Cmd click: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if err := tt.ClickWith(ui.Cmd, "z_big.txt"); err != nil {
		t.Fatalf("Cmd-click z_big.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected Cmd-click multi-select to cancel pending auto-preview")
	}

	// 4. Right-click context menu cancels pending expand.
	resetCollapsed()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt before right-click: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	if err := tt.RightClick("z_big.txt"); err != nil {
		t.Fatalf("right-click z_big.txt: %v", err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected context menu to cancel pending auto-preview")
	}
	tt.CloseMenu()
	tt.Frame()

	// 5. Switching directory tabs cancels pending expand on previous tab.
	resetCollapsed()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt before tab switch: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	pane := app.activeDirPane()
	app.openNewTabInPane(pane.ID)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatalf("expected switching tab to cancel pending auto-preview on original tab")
	}
	app.switchDirTab(pane.ID, 0)
	tt.Frame()

	// 6. Keyboard navigation expands immediately without 200ms delay (folder -> multi-column, file -> preview).
	resetCollapsed()
	tt.Key(0, ui.KeyDown) // index 0 is nested_dir -> opens multi-column immediately
	tt.Frame()
	if !tab.MultiCol.Active {
		t.Fatalf("expected keyboard navigation to folder to expand multi-column immediately")
	}
	tt.Key(0, ui.KeyDown) // index 1 is a_small.txt -> collapses multi-column and opens preview immediately
	tt.Frame()
	if !tab.ShowPreview || tab.MultiCol.Active {
		t.Fatalf("expected keyboard navigation to file to expand preview immediately, show=%v multi=%v", tab.ShowPreview, tab.MultiCol.Active)
	}

	// 7. Spacebar toggle immediately overrides pending timer.
	resetCollapsed()
	if err := tt.Click("a_small.txt"); err != nil {
		t.Fatalf("click a_small.txt before space toggle: %v", err)
	}
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatalf("expected Space shortcut to expand preview immediately")
	}
}

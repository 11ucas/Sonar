package mainwin

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func createTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip %q: %v", zipPath, err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
}

func TestMultiColumnFolderDeepNestingKeyboardAndFilePreview(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	subA := filepath.Join(root, "folder1", "sub_dir")
	if err := os.MkdirAll(subA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subA, "deep.md"), []byte("# Deep Title\nhello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "folder1", ".secret.txt"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	// 1. Clicking folder1 in List view opens Column 1 after 200ms without opening right-hand PreviewArea.
	if err := tt.Click("folder1"); err != nil {
		t.Fatalf("click folder1: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 1 {
		t.Fatalf("expected multi-column active with 1 column, active=%v cols=%d", tab.MultiCol.Active, len(tab.MultiCol.Columns))
	}
	if tab.ShowPreview {
		t.Fatal("expected PreviewArea to stay collapsed until a concrete file is clicked")
	}
	// Hidden file should be filtered out initially.
	for _, it := range tab.MultiCol.Columns[0].Items {
		if it.Name == ".secret.txt" {
			t.Fatal("expected hidden file filtered out when ShowHidden=false")
		}
	}

	// Toggling ShowHidden reveals .secret.txt in Column 1.
	app.toggleTabShowHidden(tab)
	tt.Frame()
	foundSecret := false
	for _, it := range tab.MultiCol.Columns[0].Items {
		if it.Name == ".secret.txt" {
			foundSecret = true
		}
	}
	if !foundSecret {
		t.Fatal("expected toggling ShowHidden to reveal .secret.txt in open Column 1")
	}
	app.toggleTabShowHidden(tab)
	tt.Frame()

	// 2. Keyboard Right enters Column 1 (sub_dir) and expands Column 2; PreviewArea still stays collapsed.
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.MultiCol.FocusedCol != 1 || len(tab.MultiCol.Columns) != 2 {
		t.Fatalf("expected Right key to focus col 1 and open col 2, focus=%d cols=%d", tab.MultiCol.FocusedCol, len(tab.MultiCol.Columns))
	}
	if tab.ShowPreview {
		t.Fatal("expected PreviewArea to stay collapsed when selecting subfolder sub_dir")
	}

	// 3. Keyboard Right enters Column 2 and selects deep.md -> expands right-hand PreviewArea!
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.MultiCol.FocusedCol != 2 {
		t.Fatalf("expected focus on col 2, got %d", tab.MultiCol.FocusedCol)
	}
	if !tab.ShowPreview {
		t.Fatal("expected selecting leaf file deep.md in Column 2 to expand PreviewArea")
	}
	if pt := app.activePreviewTab(); pt == nil || pt.Title() != "deep.md" {
		t.Fatalf("expected active preview tab for deep.md, got %+v", pt)
	}

	// 4. Escape steps back one layer at a time:
	//    1st Esc: dismisses ephemeral file preview (keeps Col 1 & Col 2 open)
	//    2nd Esc: collapses Col 2 (keeps Col 1 open)
	//    3rd Esc: collapses Col 1 and exits multi-column back to List view.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tab.ShowPreview || !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 2 {
		t.Fatalf("expected 1st Escape to dismiss ephemeral preview only, show=%v active=%v cols=%d",
			tab.ShowPreview, tab.MultiCol.Active, len(tab.MultiCol.Columns))
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 1 || tab.MultiCol.FocusedCol != 1 {
		t.Fatalf("expected 2nd Escape to collapse Col 2 only, active=%v cols=%d focus=%d",
			tab.MultiCol.Active, len(tab.MultiCol.Columns), tab.MultiCol.FocusedCol)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tab.MultiCol.Active {
		t.Fatal("expected 3rd Escape to close final column and exit multi-column preview")
	}

	// Re-open to verify Left key steps back focus cleanly as well.
	app.openMultiColumnForEntry(tab, tab.Filtered[0])
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if tab.MultiCol.FocusedCol != 1 || tab.ShowPreview {
		t.Fatalf("expected Left key to return focus to col 1 and clear ephemeral preview, focus=%d show=%v",
			tab.MultiCol.FocusedCol, tab.ShowPreview)
	}
}

func TestMultiColumnArchiveBrowsingInnerPreviewAndExtract(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	zipPath := filepath.Join(root, "pack.zip")
	createTestZip(t, zipPath, map[string]string{
		"docs/readme.md":   "# Archive Doc\ncontent",
		"photos/note.txt":  "hello photo",
		"nested/inner.zip": "PK\x03\x04fake",
		".hidden_in_zip":   "secret",
	})
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	// 1. Clicking pack.zip opens Column 1 with archive root entries (no right-hand PreviewArea yet).
	if err := tt.Click("pack.zip"); err != nil {
		t.Fatalf("click pack.zip: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 1 {
		t.Fatalf("expected archive multi-column open with 1 column, active=%v cols=%d", tab.MultiCol.Active, len(tab.MultiCol.Columns))
	}
	if tab.ShowPreview {
		t.Fatal("expected PreviewArea to stay collapsed when clicking archive")
	}
	col1 := tab.MultiCol.Columns[0]
	if col1.Kind != ColumnArchive || len(col1.Items) != 3 {
		t.Fatalf("expected 3 visible root dirs in archive (docs, nested, photos), got kind=%v items=%+v", col1.Kind, col1.Items)
	}

	// 2. Click "docs" inside archive -> opens Column 2 with readme.md.
	if err := tt.Click("docs"); err != nil {
		t.Fatalf("click docs in archive column: %v", err)
	}
	tt.Frame()
	if len(tab.MultiCol.Columns) != 2 || tab.ShowPreview {
		t.Fatalf("expected 2 columns and collapsed preview when selecting inner archive dir, cols=%d show=%v", len(tab.MultiCol.Columns), tab.ShowPreview)
	}

	// 3. Click "readme.md" inside Column 2 -> materializes to temp cache & opens read-only PreviewArea!
	if err := tt.Click("readme.md"); err != nil {
		t.Fatalf("click readme.md in archive column: %v", err)
	}
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatal("expected clicking archive inner file readme.md to expand PreviewArea")
	}
	pt := app.activePreviewTab()
	if pt == nil || pt.Title() != "readme.md" || !pt.ReadOnly || pt.Plan.Editable {
		t.Fatalf("expected read-only preview tab for readme.md, got %+v", pt)
	}
	if pt.DisplayTooltip != "pack.zip/docs/readme.md" {
		t.Fatalf("expected archive inner tooltip 'pack.zip/docs/readme.md', got %q", pt.DisplayTooltip)
	}
	if pt.Plan.PluginID != "sonar.markdown" {
		t.Fatalf("expected full markdown plugin for archive inner .md file, got %q", pt.Plan.PluginID)
	}

	// 4. Nested archive (nested/inner.zip) is treated as a leaf (not recursively expanded).
	if err := tt.Click("nested"); err != nil {
		t.Fatalf("click nested dir in archive column: %v", err)
	}
	tt.Frame()
	col2 := tab.MultiCol.Columns[1]
	if len(col2.Items) != 1 || col2.Items[0].Name != "inner.zip" {
		t.Fatalf("expected inner.zip in nested dir, got %+v", col2.Items)
	}
	if app.colItemCanExpand(col2.Items[0]) {
		t.Fatal("nested archive inside an archive must not be expandable")
	}

	// 5. Extract archive to sibling directory works natively.
	ent, ok := app.statEntryForPreview(provider.LocalHostID, zipPath)
	if !ok {
		t.Fatal("stat pack.zip")
	}
	app.extractArchiveEntry(tab, ent, "", false)
	extractedDoc := filepath.Join(root, "pack", "docs", "readme.md")
	if data, err := os.ReadFile(extractedDoc); err != nil || string(data) != "# Archive Doc\ncontent" {
		t.Fatalf("expected extracted file at %q, err=%v data=%q", extractedDoc, err, string(data))
	}
}

func TestMultiColumnICloudArchiveNeverAutoDownloads(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tab := app.curTab()
	cloudZip := provider.Entry{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(root, "cloud_only.zip"),
		Name:   "cloud_only.zip",
		Ext:    ".zip",
		Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly}),
	}
	app.openMultiColumnForEntry(tab, cloudZip)
	if !tab.MultiCol.Active || len(tab.MultiCol.Columns) != 1 {
		t.Fatalf("expected multi-column open for cloud-only archive")
	}
	col := tab.MultiCol.Columns[0]
	if !col.ICloudOnly || col.Loading || len(col.Items) != 0 {
		t.Fatalf("expected cloud-only archive to show iCloud placeholder without loading, got %+v", col)
	}
}

func TestOpenInPreviewTabMetadataOnlyForFolderAndArchive(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	zipPath := filepath.Join(root, "meta.zip")
	createTestZip(t, zipPath, map[string]string{"a.txt": "hello"})
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	// Folder right-click menu keeps preview actions in the shared Open In submenu.
	if err := tt.RightClick("folder1"); err != nil {
		t.Fatalf("right-click folder1: %v", err)
	}
	tt.Frame()
	folderMenu := tt.Menu()
	if !menuHasItem(folderMenu, app.t("menu.open_to")) {
		t.Fatalf("expected folder context menu to include %q submenu, got %v", app.t("menu.open_to"), folderMenu)
	}
	tt.CloseMenu()
	tt.Frame()

	// Archive right-click menu exposes Open In and Extract submenus.
	if err := tt.RightClick("meta.zip"); err != nil {
		t.Fatalf("right-click meta.zip: %v", err)
	}
	tt.Frame()
	archMenu := tt.Menu()
	for _, want := range []string{
		app.t("menu.open_to"),
		app.t("menu.extract"),
	} {
		if !menuHasItem(archMenu, want) {
			t.Fatalf("expected archive context menu to contain %q submenu, got %v", want, archMenu)
		}
	}
	tt.CloseMenu()
	tt.Frame()

	// Open folder in Preview Tab -> metadata-only native inspector, no top toolbar, no floating actions.
	folderEnt, _ := app.statEntryForPreview(provider.LocalHostID, filepath.Join(root, "folder1"))
	app.openFileInNewPreviewTab(folderEnt)
	tt.Frame()
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNative || !app.previewTabIsMetadataOnly(pt) {
		t.Fatalf("expected folder metadata-only preview tab, got %+v", pt)
	}
	if app.previewUsesFloatingActions(pt) {
		t.Fatal("expected no floating actions on folder metadata-only tab")
	}
	if !tt.HasText(app.t("inspector.general")) || !tt.HasText(app.t("inspector.permissions")) {
		t.Fatal("expected General & Permissions sections in folder metadata-only preview tab")
	}

	// Open archive in Preview Tab -> metadata-only native inspector, no sonar.archive WebView, no floating actions.
	zipEnt, _ := app.statEntryForPreview(provider.LocalHostID, zipPath)
	app.openFileInNewPreviewTab(zipEnt)
	tt.Frame()
	pt = app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNative || pt.Plan.PluginID != "" || !app.previewTabIsMetadataOnly(pt) {
		t.Fatalf("expected archive metadata-only preview tab without WebView plugin, got %+v", pt)
	}
	if app.previewUsesFloatingActions(pt) {
		t.Fatal("expected no floating actions on archive metadata-only tab")
	}
	if !tt.HasText(app.t("inspector.general")) || !tt.HasText(app.t("inspector.permissions")) {
		t.Fatal("expected General & Permissions sections in archive metadata-only preview tab")
	}
}

func TestMultiColumnExpandCollapseAnimationsAndReduceMotion(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	// 1. Expanding multi-column schedules smooth animation frames and preserves row vertical alignment (no jump).
	findFolderRow := func() (ui.Rect, bool) {
		for _, a := range tt.AccessAll() {
			if a.Role == ui.RoleListItem && strings.HasPrefix(a.Name, "folder1") {
				return a.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	beforeBounds, ok := findFolderRow()
	if !ok {
		t.Fatal("could not find folder1 row before expand")
	}
	if err := tt.Click("folder1"); err != nil {
		t.Fatalf("click folder1: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !tab.MultiCol.Active {
		t.Fatal("expected multi-column active")
	}
	if !tt.FramePending() {
		t.Fatal("expected multi-column expand to schedule animation frames")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	afterBounds, ok := findFolderRow()
	if !ok {
		t.Fatal("could not find folder1 row after expand")
	}
	if dy := afterBounds.Y - beforeBounds.Y; dy < -0.5 || dy > 0.5 {
		t.Fatalf("expected zero vertical jump when hiding column header, beforeY=%.1f afterY=%.1f (dy=%.1f)", beforeBounds.Y, afterBounds.Y, dy)
	}

	// 2. Collapsing via Escape animates smoothly (Closing=true during collapse, cleared once settled).
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tab.MultiCol.Active || !tab.MultiCol.Closing {
		t.Fatalf("expected Escape to enter smooth Closing state, active=%v closing=%v", tab.MultiCol.Active, tab.MultiCol.Closing)
	}
	if !tt.FramePending() {
		t.Fatal("expected multi-column collapse to schedule animation frames")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if tab.MultiCol.Closing || len(tab.MultiCol.ClosingColumns) != 0 {
		t.Fatalf("expected Closing state to clear once animation settles, closing=%v cols=%d", tab.MultiCol.Closing, len(tab.MultiCol.ClosingColumns))
	}

	// 3. Under ReduceMotion, collapse settles immediately.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	app.openMultiColumnForEntry(tab, tab.Filtered[0])
	tt.Frame()
	app.closeMultiColumn(tab)
	tt.Frame()
	if tab.MultiCol.Closing {
		t.Fatal("expected multi-column collapse to settle immediately under ReduceMotion")
	}
}

func TestMultiColumnAutoScrollToLastColumnAndActivePreviewTabColumn(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Build a 5-level nested directory hierarchy so columns overflow a 1080px window.
	d1 := filepath.Join(root, "folder1")
	d2 := filepath.Join(d1, "lvl2")
	d3 := filepath.Join(d2, "lvl3")
	d4 := filepath.Join(d3, "lvl4")
	d5 := filepath.Join(d4, "lvl5")
	if err := os.MkdirAll(d5, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(d1, "col1_file.txt")
	f5 := filepath.Join(d5, "col5_file.txt")
	if err := os.WriteFile(f1, []byte("from col 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f5, []byte("from col 5"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1080, 760)
	tt.Frame()
	tab := app.curTab()

	// Expand folder1 -> lvl2 -> lvl3 -> lvl4 -> lvl5 (6 columns total: 0..5).
	folderEnt, _ := app.statEntryForPreview(provider.LocalHostID, d1)
	app.openMultiColumnForEntry(tab, folderEnt)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	for colIdx, wantName := range []string{"lvl2", "lvl3", "lvl4", "lvl5"} {
		col := tab.MultiCol.Columns[colIdx]
		itemIdx := -1
		for i, it := range col.Items {
			if it.Name == wantName {
				itemIdx = i
				break
			}
		}
		if itemIdx < 0 {
			t.Fatalf("expected %q in col %d, got %+v", wantName, colIdx+1, col.Items)
		}
		app.selectMultiColumnItem(tab, colIdx+1, itemIdx)
		for step := 0; step < 6; step++ {
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
		}
		tt.Frame()
	}

	if len(tab.MultiCol.Columns) != 5 {
		t.Fatalf("expected 5 child columns, got %d", len(tab.MultiCol.Columns))
	}
	// Expanding 6 columns (~1326px) in a 1080px window must auto-scroll right all the way so Column 5 is completely visible.
	if tab.MultiCol.ScrollState.MaxX <= 0 || tab.MultiCol.ScrollState.X < tab.MultiCol.ScrollState.MaxX-2 {
		t.Fatalf("expected auto-scroll to keep last column completely inside viewport, got X=%.1f MaxX=%.1f",
			tab.MultiCol.ScrollState.X, tab.MultiCol.ScrollState.MaxX)
	}

	// Pin col1_file.txt (belongs to Column 1) in PreviewArea, then click col5_file.txt (Column 5).
	f1Ent, _ := app.statEntryForPreview(provider.LocalHostID, f1)
	app.openFileInNewPreviewTab(f1Ent)
	for step := 0; step < 8; step++ {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	tt.Frame()
	// Switching to pinned tab from Column 1 must scroll left so Column 1 (x=[221, 442]) is in view!
	if tab.MultiCol.ScrollState.X > 222 {
		t.Fatalf("expected opening preview tab from Column 1 to scroll Column 1 into view (X <= 222), got X=%.1f", tab.MultiCol.ScrollState.X)
	}

	// Now select col5_file.txt in Column 5 -> PreviewArea shows col5_file.txt and scrolls Column 5 into view!
	app.selectMultiColumnItem(tab, 5, 0)
	for step := 0; step < 8; step++ {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	tt.Frame()
	if pt := app.activePreviewTab(); pt == nil || pt.Title() != "col5_file.txt" {
		t.Fatalf("expected col5_file.txt active in preview pane, got %+v", pt)
	}
	if tab.MultiCol.ScrollState.X < 600 {
		t.Fatalf("expected Column 5 to be scrolled into view alongside PreviewArea, got X=%.1f MaxX=%.1f",
			tab.MultiCol.ScrollState.X, tab.MultiCol.ScrollState.MaxX)
	}

	// Switch back to the pinned Column 1 tab in PreviewArea -> must scroll back left to Column 1!
	pane := app.activePreviewPaneFor(tab)
	pane.ActiveIdx = 0 // col1_file.txt
	for step := 0; step < 8; step++ {
		tt.Frame()
		tt.Advance(50 * time.Millisecond)
	}
	tt.Frame()
	if tab.MultiCol.ScrollState.X > 222 {
		t.Fatalf("expected switching back to Column 1 preview tab to scroll Column 1 into view (X <= 222), got X=%.1f", tab.MultiCol.ScrollState.X)
	}
}

func TestMultiColumnLayoutWidthsEqualSplitAndMinimum(t *testing.T) {
	// 3 columns (root + 2 child) share 1080px: each slot is 360px including its 1px divider.
	mc := &MultiColumnState{}
	cols := []*PreviewColumn{{}, {}}
	widths := mc.layoutWidths(cols, 1080)
	if len(widths) != 3 {
		t.Fatalf("expected 3 widths, got %d", len(widths))
	}
	for i, w := range widths {
		// Auto width is slot width minus the 1px divider -> 359.
		if w < 358.9 || w > 359.1 {
			t.Fatalf("width[%d]=%.2f, want 359 (equal split of 1080px across 3 slots)", i, w)
		}
	}
	if mc.RootWidth != widths[0] || cols[0].Width != widths[1] || cols[1].Width != widths[2] {
		t.Fatalf("layout widths not reflected in state: root=%.2f cols=(%.2f,%.2f)", mc.RootWidth, cols[0].Width, cols[1].Width)
	}

	// Too many columns for the shell: every column stays at the previous default width (220px),
	// producing horizontal overflow instead of shrinking below the minimum.
	mcMin := &MultiColumnState{}
	manyCols := []*PreviewColumn{{}, {}, {}, {}, {}}
	minWidths := mcMin.layoutWidths(manyCols, 600)
	if minMillerColWidth != 220 {
		t.Fatalf("minimum column width = %.2f, want existing default 220", minMillerColWidth)
	}
	for i, w := range minWidths {
		if w != minMillerColWidth {
			t.Fatalf("min width[%d]=%.2f, want 220", i, w)
		}
	}
	totalSlots := float32(0)
	for _, w := range minWidths {
		totalSlots += w + 1
	}
	if totalSlots != 1326 {
		t.Fatalf("expected 6 columns at min width to occupy 1326px, got %.2f", totalSlots)
	}
}

func TestMultiColumnLayoutWidthsRespectManualOverride(t *testing.T) {
	mc := &MultiColumnState{RootWidth: 400, RootWidthManual: true}
	cols := []*PreviewColumn{{}, {}}
	widths := mc.layoutWidths(cols, 1080)
	if widths[0] != 400 {
		t.Fatalf("manual root width=%.2f, want 400", widths[0])
	}
	wantAuto := (float32(1080)-(400+1))/2 - 1 // remaining slots split between 2 auto columns
	if widths[1] < wantAuto-0.1 || widths[1] > wantAuto+0.1 || widths[2] < wantAuto-0.1 || widths[2] > wantAuto+0.1 {
		t.Fatalf("remaining auto widths=(%.2f,%.2f), want %.2f each", widths[1], widths[2], wantAuto)
	}

	// Clearing the manual flag restores equal splitting.
	mc.RootWidthManual = false
	widths = mc.layoutWidths(cols, 1080)
	for i, w := range widths {
		if w < 358.9 || w > 359.1 {
			t.Fatalf("after reset width[%d]=%.2f, want 359", i, w)
		}
	}
}

func TestMultiColumnWidthsTrackShellResize(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	d1 := filepath.Join(root, "folder1")
	d2 := filepath.Join(d1, "sub_dir")
	if err := os.MkdirAll(d2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d2, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	assertEqualSplit := func(wantCols int) {
		t.Helper()
		if len(tab.MultiCol.Columns)+1 != wantCols {
			t.Fatalf("expected %d total columns, got %d", wantCols, len(tab.MultiCol.Columns)+1)
		}
		widths := make([]float32, 0, wantCols)
		widths = append(widths, tab.MultiCol.RootWidth)
		for _, col := range tab.MultiCol.Columns {
			widths = append(widths, col.Width)
		}
		for i, w := range widths {
			if w < minMillerColWidth {
				t.Fatalf("column %d width %.2f below minimum %.2f", i, w, minMillerColWidth)
			}
			if diff := w - widths[0]; diff < -0.75 || diff > 0.75 {
				t.Fatalf("expected equal column widths, got %v", widths)
			}
		}
		total := float32(0)
		for _, w := range widths {
			total += w + 1
		}
		if diff := total - tab.MultiCol.LastShellWidth; diff < -1.5 || diff > 1.5 {
			t.Fatalf("expected columns to fill shell width %.2f, got total %.2f (widths=%v)", tab.MultiCol.LastShellWidth, total, widths)
		}
	}

	folderEnt, _ := app.statEntryForPreview(provider.LocalHostID, d1)
	app.openMultiColumnForEntry(tab, folderEnt)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	assertEqualSplit(2)

	// Expand a nested folder so 3 columns share the shell equally.
	subIdx := -1
	for i, it := range tab.MultiCol.Columns[0].Items {
		if it.Name == "sub_dir" {
			subIdx = i
			break
		}
	}
	if subIdx < 0 {
		t.Fatalf("expected sub_dir in Column 1, got %+v", tab.MultiCol.Columns[0].Items)
	}
	app.openMultiColumnChild(tab, 1, tab.MultiCol.Columns[0].Items[subIdx])
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	assertEqualSplit(3)

	// Resizing the window re-splits the automatic columns.
	tt.SetSize(1700, 820)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	assertEqualSplit(3)
}

func TestMultiColumnTabAddressSyncsWithSelectedDirectory(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	d1 := filepath.Join(root, "folder1")
	d2 := filepath.Join(d1, "lvl2")
	d3 := filepath.Join(d2, "lvl3")
	if err := os.MkdirAll(d3, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d3, "deep.txt"), []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()
	rootTitle := app.tabDisplayTitle(tab)

	itemIndex := func(col *PreviewColumn, name string) int {
		t.Helper()
		for i, it := range col.Items {
			if it.Name == name {
				return i
			}
		}
		t.Fatalf("expected %q in column %q, got %+v", name, col.SourcePath, col.Items)
		return -1
	}
	assertAddress := func(wantDir, wantTitle string) {
		t.Helper()
		if got := app.tabDisplayDir(tab); got != wantDir {
			t.Fatalf("tabDisplayDir = %q, want %q", got, wantDir)
		}
		if got := app.tabDisplayTitle(tab); got != wantTitle {
			t.Fatalf("tabDisplayTitle = %q, want %q", got, wantTitle)
		}
		if got := app.dirTabTooltip(tab); got != app.compactDisplayPath(tab.HostID, wantDir) {
			t.Fatalf("dirTabTooltip = %q, want %q", got, app.compactDisplayPath(tab.HostID, wantDir))
		}
		crumbs := app.breadcrumbsForTab(tab)
		if len(crumbs) == 0 || crumbs[len(crumbs)-1].path != wantDir {
			t.Fatalf("breadcrumbs = %+v, want last path %q", crumbs, wantDir)
		}
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleButton, wantTitle); !ok {
			t.Fatalf("expected rendered sidebar tab titled %q", wantTitle)
		}
	}

	assertAddress(root, rootTitle)

	folderEnt, ok := app.statEntryForPreview(provider.LocalHostID, d1)
	if !ok {
		t.Fatalf("stat %q failed", d1)
	}
	app.openMultiColumnForEntry(tab, folderEnt)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	assertAddress(d1, "folder1")

	app.selectMultiColumnItem(tab, 1, itemIndex(tab.MultiCol.Columns[0], "lvl2"))
	tt.Frame()
	assertAddress(d2, "lvl2")

	app.selectMultiColumnItem(tab, 2, itemIndex(tab.MultiCol.Columns[1], "lvl3"))
	tt.Frame()
	assertAddress(d3, "lvl3")

	app.selectMultiColumnItem(tab, 3, itemIndex(tab.MultiCol.Columns[2], "deep.txt"))
	tt.Frame()
	assertAddress(d3, "lvl3")
	if !tab.ShowPreview {
		t.Fatal("expected selecting deep.txt to expand preview")
	}

	// Path editing starts from the synced multi-column address.
	app.startPathEdit(tab)
	if !tab.PathEditing || !strings.HasSuffix(tab.PathInput, filepath.Join("folder1", "lvl2", "lvl3")) {
		t.Fatalf("path edit input = %q (editing=%v), want suffix folder1/lvl2/lvl3", tab.PathInput, tab.PathEditing)
	}
	app.cancelPathEdit(tab)
	if pane, _ := app.dirRoot.findTabPtr(tab); pane != nil {
		app.collapseFeatureTab(pane)
	}
	tt.Frame()

	// Escape dismisses preview, then collapses deeper columns layer by layer back to root.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	assertAddress(d3, "lvl3")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	assertAddress(d2, "lvl2")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	assertAddress(d1, "folder1")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	assertAddress(root, rootTitle)
}

func TestMultiColumnArchiveKeepsFilesystemTabAddress(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()

	d1 := filepath.Join(root, "folder1")
	if err := os.MkdirAll(d1, 0o755); err != nil {
		t.Fatal(err)
	}
	createTestZip(t, filepath.Join(d1, "pack.zip"), map[string]string{
		"docs/readme.md": "# Archive Doc",
	})
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tab := app.curTab()

	folderEnt, ok := app.statEntryForPreview(provider.LocalHostID, d1)
	if !ok {
		t.Fatalf("stat %q failed", d1)
	}
	app.openMultiColumnForEntry(tab, folderEnt)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	findItem := func(col *PreviewColumn, name string) int {
		t.Helper()
		for i, it := range col.Items {
			if it.Name == name {
				return i
			}
		}
		t.Fatalf("expected %q in column %q, got %+v", name, col.SourcePath, col.Items)
		return -1
	}
	app.selectMultiColumnItem(tab, 1, findItem(tab.MultiCol.Columns[0], "pack.zip"))
	tt.Frame()
	if got := app.tabDisplayDir(tab); got != d1 {
		t.Fatalf("archive column changed tab dir to %q, want %q", got, d1)
	}
	if got := app.tabDisplayTitle(tab); got != "folder1" {
		t.Fatalf("archive column tab title = %q, want folder1", got)
	}

	app.selectMultiColumnItem(tab, 2, findItem(tab.MultiCol.Columns[1], "docs"))
	tt.Frame()
	app.selectMultiColumnItem(tab, 3, findItem(tab.MultiCol.Columns[2], "readme.md"))
	tt.Frame()
	if got := app.tabDisplayDir(tab); got != d1 {
		t.Fatalf("archive inner selection changed tab dir to %q, want %q", got, d1)
	}
	crumbs := app.breadcrumbsForTab(tab)
	if len(crumbs) == 0 || crumbs[len(crumbs)-1].path != d1 {
		t.Fatalf("archive inner selection breadcrumbs = %+v, want last %q", crumbs, d1)
	}

	// Closing multi-column restores the root directory address.
	app.closeMultiColumn(tab)
	tt.Frame()
	if got := app.tabDisplayDir(tab); got != root {
		t.Fatalf("closed multi-column tab dir = %q, want root %q", got, root)
	}
}

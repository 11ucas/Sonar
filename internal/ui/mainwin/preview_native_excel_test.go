package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
	"github.com/xuri/excelize/v2"
)

func writeNativeExcelFixture(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f := excelize.NewFile()
	defaultSheet := f.GetSheetName(0)
	_ = f.SetSheetName(defaultSheet, "Summary")
	_ = f.SetCellValue("Summary", "A1", "Title")
	_ = f.MergeCell("Summary", "A1", "C1")
	_ = f.SetCellValue("Summary", "A2", "Item")
	_ = f.SetCellValue("Summary", "B2", "Qty")
	_ = f.SetCellValue("Summary", "C2", "Price")
	_ = f.SetCellValue("Summary", "A3", "Banana")
	_ = f.SetCellValue("Summary", "B3", 5)
	_ = f.SetCellValue("Summary", "C3", 1.2)
	_ = f.SetCellValue("Summary", "A4", "Apple")
	_ = f.SetCellValue("Summary", "B4", 20)
	_ = f.SetCellValue("Summary", "C4", 3.5)
	_, _ = f.NewSheet("Details")
	_ = f.SetCellValue("Details", "A1", "Note")
	_ = f.SetCellValue("Details", "A2", "中文工作表内容")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return path
}

func TestNativeExcelGeometryMergeSelectionTSVAndFreeze(t *testing.T) {
	// Column prefix sums and visible ranges with/without overscan.
	prefix := nativeExcelColumnPrefix([]float32{100, 80, 120})
	if len(prefix) != 4 || prefix[0] != 0 || prefix[1] != 100 || prefix[2] != 180 || prefix[3] != 300 {
		t.Fatalf("unexpected column prefix: %v", prefix)
	}
	first, last := nativeExcelVisibleColumnRange(prefix, 100, 80, 0)
	if first != 1 || last != 2 {
		t.Fatalf("visible cols without overscan = [%d,%d), want [1,2)", first, last)
	}
	first, last = nativeExcelVisibleColumnRange(prefix, 100, 80, 1)
	if first != 0 || last != 3 {
		t.Fatalf("visible cols with overscan = [%d,%d), want [0,3)", first, last)
	}
	first, last = nativeExcelVisibleColumnRange(prefix, 1000, 100, 2)
	if first != 3 || last != 3 {
		t.Fatalf("visible cols past end = [%d,%d), want [3,3)", first, last)
	}

	first, last = nativeExcelVisibleRowRange(100, 260, 260, 26, 2)
	if first != 8 || last != 22 {
		t.Fatalf("visible rows = [%d,%d), want [8,22)", first, last)
	}
	first, last = nativeExcelVisibleRowRange(5, 1000, 100, 26, 2)
	if first != 5 || last != 5 {
		t.Fatalf("visible rows past end = [%d,%d), want [5,5)", first, last)
	}

	// Merge index: lookup, window occupancy and pinned-row clamping.
	merges := []preview.ExcelMergeSpan{
		{StartRow: 0, StartCol: 0, EndRow: 0, EndCol: 2},
		{StartRow: 2, StartCol: 1, EndRow: 3, EndCol: 2},
	}
	idx := newNativeExcelMergeIndex(merges, 10, 4)
	if got := idx.topLeftFor(2, 2); got != (nativeExcelCell{row: 2, col: 1}) {
		t.Fatalf("topLeftFor covered cell = %+v", got)
	}
	if got := idx.topLeftFor(3, 1); got != (nativeExcelCell{row: 2, col: 1}) {
		t.Fatalf("topLeftFor covered cell = %+v", got)
	}
	if got := idx.topLeftFor(4, 1); got != (nativeExcelCell{row: 4, col: 1}) {
		t.Fatalf("topLeftFor normal cell = %+v", got)
	}
	win := idx.window(1, 5, 0, 4)
	if len(win.Rects) != 1 || win.Rects[0].Display != (preview.ExcelMergeSpan{StartRow: 2, StartCol: 1, EndRow: 3, EndCol: 2}) {
		t.Fatalf("merge window rects = %+v", win.Rects)
	}
	if _, ok := win.Covered[nativeExcelCell{row: 3, col: 2}]; !ok {
		t.Fatal("expected covered cell (3,2) in merge window")
	}
	if _, ok := win.Covered[nativeExcelCell{row: 2, col: 1}]; ok {
		t.Fatal("merge top-left must not be marked covered")
	}
	// A window clipped in the middle of a merge maps visible cells back to
	// the original top-left even when it lies outside the window.
	clipped := idx.window(3, 4, 2, 3)
	if len(clipped.Rects) != 1 || clipped.Rects[0].Display != (preview.ExcelMergeSpan{StartRow: 3, StartCol: 2, EndRow: 3, EndCol: 2}) {
		t.Fatalf("clipped merge window rects = %+v", clipped.Rects)
	}
	if covered, ok := clipped.Covered[nativeExcelCell{row: 3, col: 2}]; !ok || covered != (nativeExcelCell{row: 2, col: 1}) {
		t.Fatalf("clipped covered cell = %+v ok=%v", covered, ok)
	}

	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := writeNativeExcelFixture(t, tmp, "sales.xlsx")
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeExcel
	if doc == nil || doc.view == nil {
		t.Fatalf("expected loaded native excel document, got %+v", doc)
	}
	view := doc.view
	if view.TotalRows != 4 || view.ColCount != 3 || len(view.Merges) != 1 {
		t.Fatalf("unexpected view: rows=%d cols=%d merges=%v", view.TotalRows, view.ColCount, view.Merges)
	}

	// Pinned row 0 merge clamps to the pinned strip.
	pinned := nativeExcelPinnedRowCells(view, doc.mergeIdx, 0, view.ColCount)
	if len(pinned) != 1 || !pinned[0].Merged || pinned[0].SpanCols != 3 || pinned[0].Value != "Title" || pinned[0].Logical != (nativeExcelCell{row: 0, col: 0}) {
		t.Fatalf("pinned row cells = %+v", pinned)
	}

	split := splitExcelFrozenRows(view)
	if !split.HasPinnedHeader || split.BodyStartViewRow != 1 || split.BodyRows != 3 {
		t.Fatalf("frozen split = %+v", split)
	}

	// Hit testing maps viewport points to logical top-left cells.
	hit, ok := nativeExcelHitBody(view, doc.colX, doc.mergeIdx, split.BodyStartViewRow, 0, 0, 10, 10)
	if !ok || hit != (nativeExcelCell{row: 1, col: 0}) {
		t.Fatalf("body hit = %+v ok=%v", hit, ok)
	}
	hit, ok = nativeExcelHitPinned(view, doc.colX, doc.mergeIdx, 0, doc.colX[2]+4)
	if !ok || hit != (nativeExcelCell{row: 0, col: 0}) {
		t.Fatalf("pinned hit = %+v ok=%v", hit, ok)
	}
	col, ok := nativeExcelHitHeader(doc.colX, doc.scroll.X, doc.colX[1]+2)
	if !ok || col != 1 {
		t.Fatalf("header hit col=%d ok=%v", col, ok)
	}

	// Selection normalization and TSV copy.
	sel := nativeExcelSelection{
		Active: true,
		Anchor: nativeExcelCell{row: 3, col: 2},
		Focus:  nativeExcelCell{row: 2, col: 0},
	}
	b := nativeExcelNormalizeSelection(sel)
	if !b.Valid || b.Row0 != 2 || b.Col0 != 0 || b.Row1 != 3 || b.Col1 != 2 {
		t.Fatalf("normalized selection = %+v", b)
	}
	tsv := nativeExcelSelectionTSV(view, doc.mergeIdx, sel)
	wantTSV := "Banana\t5\t1.2\nApple\t20\t3.5"
	if tsv != wantTSV {
		t.Fatalf("selection TSV = %q, want %q", tsv, wantTSV)
	}
	mergedSel := nativeExcelSelection{Active: true, Anchor: nativeExcelCell{row: 0, col: 0}, Focus: nativeExcelCell{row: 0, col: 2}}
	if got := nativeExcelSelectionTSV(view, doc.mergeIdx, mergedSel); got != "Title\tTitle\tTitle" {
		t.Fatalf("merged selection TSV = %q", got)
	}
	if got := nativeExcelCellReference(view, nativeExcelCell{row: 3, col: 0}); got != "R4 · A" {
		t.Fatalf("cell reference = %q, want R4 · A", got)
	}
	if got := nativeExcelSelectionTSV(view, doc.mergeIdx, nativeExcelSelection{}); got != "" {
		t.Fatalf("inactive selection TSV = %q", got)
	}

	// Filter/sort views keep row 0 pinned when freezeHeader is set and drop it otherwise.
	filtered, err := doc.workbook.SheetView("Summary", "Apple", -1, true, true)
	if err != nil {
		t.Fatal(err)
	}
	fsplit := splitExcelFrozenRows(filtered)
	if !fsplit.HasPinnedHeader || filtered.TotalRows != 2 || filtered.RowAt(0)[0] != "Title" || filtered.RowAt(1)[0] != "Apple" {
		t.Fatalf("filtered frozen view = rows %d row0=%v row1=%v", filtered.TotalRows, filtered.RowAt(0), filtered.RowAt(1))
	}
	unfrozen, err := doc.workbook.SheetView("Summary", "Apple", -1, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if splitExcelFrozenRows(unfrozen).HasPinnedHeader || unfrozen.TotalRows != 1 || unfrozen.RowAt(0)[0] != "Apple" {
		t.Fatalf("filtered unfrozen view = rows %d row0=%v", unfrozen.TotalRows, unfrozen.RowAt(0))
	}

	// Auto-fit and initial widths honor min/max bounds.
	if w := nativeExcelAutoFitColumnWidth(view, 0, 1, 4); w < nativeExcelMinColWidth || w > nativeExcelMaxColWidth {
		t.Fatalf("auto-fit width out of bounds: %v", w)
	}
	widths := nativeExcelInitialWidths(view)
	if len(widths) != 3 || widths[0] < nativeExcelInitialMinColWidth || widths[0] > nativeExcelInitialMaxColWidth {
		t.Fatalf("initial widths = %v", widths)
	}
}

func TestNativeExcelColumnResizeAndAutoFit(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := writeNativeExcelFixture(t, tmp, "resize.xlsx")
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeExcel
	if doc == nil || doc.view == nil || len(doc.colWidths) != 3 {
		t.Fatalf("expected loaded native excel columns, got %+v", doc)
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Frame()
	handle, ok := tt.Find(app.t("preview.excel_resize_column"))
	if !ok || handle.W <= 0 || handle.H <= 0 {
		t.Fatalf("resize handle not found: %+v ok=%v", handle, ok)
	}
	before := doc.colWidths[0]
	x, y := handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(x, y)
	tt.Move(x+40, y)
	tt.Frame()
	tt.Release(x+40, y)
	tt.Frame()
	if doc.colWidths[0] < before+30 || doc.colWidths[0] > before+50 {
		t.Fatalf("column width after drag = %v, want ~%v", doc.colWidths[0], before+40)
	}
	if doc.sortCol != -1 {
		t.Fatalf("resizing header must not sort, sortCol=%d", doc.sortCol)
	}
	target := nativeExcelAutoFitColumnWidth(doc.view, 0, splitExcelFrozenRows(doc.view).BodyStartViewRow, doc.view.TotalRows)
	handle, ok = tt.Find(app.t("preview.excel_resize_column"))
	if !ok {
		t.Fatal("resize handle missing after drag")
	}
	hx, hy := handle.X+handle.W/2, handle.Y+handle.H/2
	tt.ClickAtWith(0, hx, hy)
	tt.ClickAtWith(0, hx, hy)
	tt.Frame()
	if doc.colWidths[0] != target {
		t.Fatalf("auto-fit width = %v, want %v", doc.colWidths[0], target)
	}
	if doc.sortCol != -1 {
		t.Fatalf("double-clicking resize handle must not sort, sortCol=%d", doc.sortCol)
	}
}

func TestNativeExcelPreviewViewInteractions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := writeNativeExcelFixture(t, tmp, "sales.xlsx")
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativeExcel || pt.Plan.PluginID != "sonar.excel" || pt.Plan.Editable || pt.Plan.Token == "" {
		t.Fatalf("unexpected native excel plan: %+v", pt.Plan)
	}
	if pt.needsWebView() {
		t.Fatal("native excel must not need a WebView")
	}
	if !preview.IsReadonlyDataPlugin(pt.Plan.PluginID) {
		t.Fatal("sonar.excel must retain readonly data-plugin semantics")
	}
	doc := pt.nativeExcel
	if doc == nil || !doc.loaded || doc.view == nil || doc.viewLoading {
		t.Fatalf("expected loaded native excel document, got %+v", doc)
	}
	if len(doc.sheets) != 2 || doc.sheet != "Summary" || doc.view.TotalRows != 4 || doc.view.ColCount != 3 {
		t.Fatalf("unexpected workbook state: sheets=%v sheet=%q view=%+v", doc.sheets, doc.sheet, doc.view)
	}
	if !doc.freezeHeader || !splitExcelFrozenRows(doc.view).HasPinnedHeader {
		t.Fatal("expected freezeHeader enabled by default")
	}
	if app.previewTabWidthTier(app.curTab(), pt) != PreviewTierWide {
		t.Fatal("native excel must use the wide preview tier")
	}
	spec, ok := app.eng.Preview.Toolbar(pt.Plan.Token)
	if !ok || len(spec.Primary) == 0 || spec.Primary[0].ID != "filter" || spec.Primary[0].Kind != "search" {
		t.Fatalf("unexpected excel toolbar spec: %+v ok=%v", spec, ok)
	}
	if len(spec.Primary) < 2 || spec.Primary[1].ID != "freeze" || !spec.Primary[1].Active {
		t.Fatalf("unexpected freeze toolbar item: %+v", spec.Primary)
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"Title", "Banana", "Apple", "Details (2)", app.t("preview.excel_freeze")} {
		if !tt.HasText(want) {
			t.Fatalf("expected native excel view to show %q, texts=%v", want, tt.Texts())
		}
	}
	titleCount := 0
	for _, txt := range tt.Texts() {
		if txt == "Title" {
			titleCount++
		}
	}
	if titleCount != 1 {
		t.Fatalf("merged pinned title should render once, got %d (texts=%v)", titleCount, tt.Texts())
	}

	// Click a cell, inspect the detail bar, then copy the single value.
	if err := tt.Click("Apple"); err != nil {
		t.Fatalf("click Apple cell: %v", err)
	}
	tt.Frame()
	active, value, ok := nativeExcelActiveCell(doc)
	if !ok || value != "Apple" || active != (nativeExcelCell{row: 3, col: 0}) {
		t.Fatalf("selected cell = %+v value=%q ok=%v", active, value, ok)
	}
	if !tt.HasText("R4 · A") {
		t.Fatalf("expected detail bar position R4 · A, texts=%v", tt.Texts())
	}
	tt.Frame()
	if err := tt.Click(app.t("preview.excel_copy_cell")); err != nil {
		t.Fatalf("click copy cell: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "Apple" {
		t.Fatalf("single cell clipboard = %q, want Apple", got)
	}
	if !tt.HasText(app.t("preview.excel_copied")) {
		t.Fatalf("expected copied notice in detail bar, texts=%v", tt.Texts())
	}

	// Shift+Right and Shift+Up extend the rectangular selection; Cmd/Ctrl+C copies TSV.
	tt.Key(ui.Shift, ui.KeyRight)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyUp)
	tt.Frame()
	if b := nativeExcelNormalizeSelection(doc.selection); !b.Valid || b.Row0 != 2 || b.Col0 != 0 || b.Row1 != 3 || b.Col1 != 1 {
		t.Fatalf("extended selection = %+v", b)
	}
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "Banana\t5\nApple\t20" {
		t.Fatalf("selection clipboard = %q", got)
	}

	// Switch sheet resets scroll/selection and renders the second sheet.
	tt.Click("Details (2)")
	tt.Frame()
	if doc.sheet != "Details" || doc.view == nil || doc.view.TotalRows != 2 {
		t.Fatalf("sheet switch failed: sheet=%q view=%+v", doc.sheet, doc.view)
	}
	if doc.selection.Active || doc.scroll.X != 0 || doc.scroll.Y != 0 {
		t.Fatalf("sheet switch did not reset scroll/selection: sel=%+v scroll=%+v", doc.selection, doc.scroll)
	}
	if !tt.HasText("中文工作表内容") {
		t.Fatalf("expected Details sheet content, texts=%v", tt.Texts())
	}

	// Back to Summary and sort via the column header.
	tt.Click("Summary (4)")
	tt.Frame()
	if err := tt.Click("A"); err != nil {
		t.Fatalf("click column header A: %v", err)
	}
	tt.Frame()
	if doc.sortCol != 0 || !doc.sortAsc {
		t.Fatalf("sort state = col %d asc %v", doc.sortCol, doc.sortAsc)
	}
	if doc.view.RowAt(0)[0] != "Title" || doc.view.RowAt(1)[0] != "Apple" || doc.view.RowAt(2)[0] != "Banana" {
		t.Fatalf("ascending frozen sort order: %v / %v / %v", doc.view.RowAt(0), doc.view.RowAt(1), doc.view.RowAt(2))
	}
	if !tt.HasText("A ↑") {
		t.Fatalf("expected sort arrow in header, texts=%v", tt.Texts())
	}
	if err := tt.Click("A ↑"); err != nil {
		t.Fatalf("click sorted header: %v", err)
	}
	tt.Frame()
	if doc.sortAsc {
		t.Fatal("expected descending sort after second click")
	}
	if doc.view.RowAt(1)[0] != "Item" || doc.view.RowAt(2)[0] != "Banana" || doc.view.RowAt(3)[0] != "Apple" {
		t.Fatalf("descending frozen sort order: %v / %v / %v", doc.view.RowAt(1), doc.view.RowAt(2), doc.view.RowAt(3))
	}

	// Freeze toggle via toolbar.
	if err := tt.Click(app.t("preview.excel_freeze")); err != nil {
		t.Fatalf("click freeze toggle: %v", err)
	}
	tt.Frame()
	if doc.freezeHeader || doc.view.FreezeHeader || splitExcelFrozenRows(doc.view).HasPinnedHeader {
		t.Fatal("expected freeze toggle off")
	}
	if err := tt.Click(app.t("preview.excel_freeze")); err != nil {
		t.Fatalf("click freeze toggle again: %v", err)
	}
	tt.Frame()
	if !doc.freezeHeader || !doc.view.FreezeHeader || !splitExcelFrozenRows(doc.view).HasPinnedHeader {
		t.Fatal("expected freeze toggle back on")
	}

	// Filter query, next/prev match navigation and close.
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "query", "query": "Apple"})
	tt.Frame()
	if doc.query != "Apple" || doc.view.TotalRows != 2 || doc.view.RowAt(1)[0] != "Apple" {
		t.Fatalf("filtered view = query %q rows %d", doc.query, doc.view.TotalRows)
	}
	if tt.HasText("Banana") {
		t.Fatalf("filtered view should hide non-matching rows, texts=%v", tt.Texts())
	}
	spec, _ = app.eng.Preview.Toolbar(pt.Plan.Token)
	if spec.Primary[0].Total != 1 || spec.Primary[0].Value != 1 {
		t.Fatalf("filter toolbar counts = total %d value %d", spec.Primary[0].Total, spec.Primary[0].Value)
	}
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "next"})
	tt.Frame()
	if _, val, ok := nativeExcelActiveCell(doc); !ok || val != "Apple" {
		t.Fatalf("filter next should select Apple, got %q ok=%v", val, ok)
	}
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "prev"})
	tt.Frame()
	if _, val, ok := nativeExcelActiveCell(doc); !ok || val != "Apple" {
		t.Fatalf("filter prev should stay on Apple, got %q ok=%v", val, ok)
	}
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "close"})
	tt.Frame()
	if doc.query != "" || doc.view.TotalRows != 4 || !tt.HasText("Banana") {
		t.Fatalf("closing filter should restore all rows: query=%q rows=%d", doc.query, doc.view.TotalRows)
	}
}

type remoteExcelTestProvider struct {
	provider.FileProvider
	host provider.HostID
	size int64
}

func (p remoteExcelTestProvider) HostID() provider.HostID { return p.host }
func (p remoteExcelTestProvider) DisplayName() string     { return string(p.host) }
func (p remoteExcelTestProvider) Kind() string            { return "daemon" }
func (p remoteExcelTestProvider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	ent, err := p.FileProvider.Stat(ctx, path)
	if err != nil {
		return ent, err
	}
	ent.HostID = p.host
	ent.Size = p.size
	return ent, nil
}

func TestNativeExcelRemoteConfirmEmptyAndErrorStates(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Remote workbook above the auto-cache threshold asks for confirmation.
	remotePath := writeNativeExcelFixture(t, tmp, "remote.xlsx")
	remoteID := provider.HostID("daemon:excel-large")
	localProv, _ := app.eng.Registry.Get(provider.LocalHostID)
	app.eng.Registry.Register(remoteExcelTestProvider{FileProvider: localProv, host: remoteID, size: preview.RemoteAutoCacheLimit + 1024})
	ent, ok := app.eng.Registry.Get(remoteID)
	if !ok {
		t.Fatal("remote provider not registered")
	}
	remoteEnt, err := ent.Stat(context.Background(), remotePath)
	if err != nil {
		t.Fatal(err)
	}
	app.openFileInNewPreviewTab(remoteEnt)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNativeExcel {
		t.Fatalf("expected native excel plan for remote workbook, got %+v", pt)
	}
	doc := pt.nativeExcel
	if doc == nil || !doc.needsConfirm || doc.loaded {
		t.Fatalf("expected remote confirm state, got %+v", doc)
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !tt.HasText(app.t("archive.remote_confirm_title")) || !tt.HasText(app.t("archive.remote_download_btn")) {
		t.Fatalf("expected remote confirm card, texts=%v", tt.Texts())
	}
	if err := tt.Click(app.t("archive.remote_download_btn")); err != nil {
		t.Fatalf("click remote download: %v", err)
	}
	tt.Frame()
	if doc.needsConfirm || !doc.loaded || doc.view == nil || doc.view.TotalRows != 4 {
		t.Fatalf("confirmed remote workbook not loaded: %+v", doc)
	}
	if !tt.HasText("Title") || !tt.HasText("Apple") {
		t.Fatalf("expected confirmed remote grid content, texts=%v", tt.Texts())
	}

	// Empty sheet shows the native empty-sheet message.
	emptyPath := filepath.Join(tmp, "empty.xlsx")
	ef := excelize.NewFile()
	if err := ef.SaveAs(emptyPath); err != nil {
		t.Fatal(err)
	}
	_ = ef.Close()
	emptyPt := openPreviewForTestFile(t, app, emptyPath)
	if emptyPt.Plan.Kind != preview.KindNativeExcel || emptyPt.nativeExcel == nil || emptyPt.nativeExcel.view == nil {
		t.Fatalf("expected loaded empty workbook, got %+v", emptyPt.nativeExcel)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.excel_empty_sheet")) {
		t.Fatalf("expected empty sheet message, texts=%v", tt.Texts())
	}

	// Invalid workbook shows the native error card with retry.
	badPath := filepath.Join(tmp, "bad.xlsx")
	if err := os.WriteFile(badPath, []byte("not an xlsx"), 0o644); err != nil {
		t.Fatal(err)
	}
	badPt := openPreviewForTestFile(t, app, badPath)
	if badPt.Plan.Kind != preview.KindNativeExcel || badPt.nativeExcel == nil || badPt.nativeExcel.loadErr == "" {
		t.Fatalf("expected workbook load error, got %+v", badPt.nativeExcel)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.excel_error_title")) || !tt.HasText(app.t("preview.image_retry")) {
		t.Fatalf("expected error card with retry, texts=%v", tt.Texts())
	}
	if strings.TrimSpace(badPt.nativeExcel.loadErr) == "" {
		t.Fatal("expected error detail to be preserved")
	}
}

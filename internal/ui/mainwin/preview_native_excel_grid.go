package mainwin

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/egoist/mygo/ui"
)

const (
	nativeExcelRowHeight          = float32(26)
	nativeExcelHeaderHeight       = float32(26)
	nativeExcelGutterWidth        = float32(52)
	nativeExcelMinColWidth        = float32(56)
	nativeExcelMaxColWidth        = float32(320)
	nativeExcelInitialMinColWidth = float32(84)
	nativeExcelInitialMaxColWidth = float32(260)
	nativeExcelOverscanCells      = 2
	nativeExcelFallbackViewW      = float32(720)
	nativeExcelFallbackViewH      = float32(440)
	nativeExcelCellFontSize       = float32(12)
	nativeExcelHeaderFontSize     = float32(11.5)
)

// nativeExcelCell identifies a logical cell in the current sheet view (view
// coordinates; for untransformed views they equal original sheet coordinates).
type nativeExcelCell struct {
	row int
	col int
}

type nativeExcelMergeRect struct {
	Span    preview.ExcelMergeSpan // original merged range
	Display preview.ExcelMergeSpan // intersection with the rendered window
	TopLeft nativeExcelCell
}

type nativeExcelMergeWindow struct {
	Rects    []nativeExcelMergeRect
	Covered  map[nativeExcelCell]nativeExcelCell // covered cell -> top-left cell
	TopLefts map[nativeExcelCell]bool
}

// nativeExcelMergeIndex indexes a view's merges for hit testing, rendering
// window occupancy and copy mapping without mutating the workbook snapshot.
type nativeExcelMergeIndex struct {
	spans    []preview.ExcelMergeSpan
	rowCount int
	colCount int
}

func newNativeExcelMergeIndex(merges []preview.ExcelMergeSpan, rowCount, colCount int) nativeExcelMergeIndex {
	idx := nativeExcelMergeIndex{rowCount: rowCount, colCount: colCount}
	if rowCount <= 0 || colCount <= 0 || len(merges) == 0 {
		return idx
	}
	idx.spans = make([]preview.ExcelMergeSpan, 0, len(merges))
	for _, m := range merges {
		if m.StartRow < 0 || m.StartCol < 0 || m.EndRow < m.StartRow || m.EndCol < m.StartCol {
			continue
		}
		if m.StartRow >= rowCount || m.StartCol >= colCount {
			continue
		}
		if m.EndRow >= rowCount {
			m.EndRow = rowCount - 1
		}
		if m.EndCol >= colCount {
			m.EndCol = colCount - 1
		}
		idx.spans = append(idx.spans, m)
	}
	return idx
}

// topLeftFor maps a cell inside a merged range (or a normal cell) to the
// merge's top-left cell. Out-of-range/untracked cells map to themselves.
func (idx nativeExcelMergeIndex) topLeftFor(row, col int) nativeExcelCell {
	for _, m := range idx.spans {
		if row >= m.StartRow && row <= m.EndRow && col >= m.StartCol && col <= m.EndCol {
			return nativeExcelCell{row: m.StartRow, col: m.StartCol}
		}
	}
	return nativeExcelCell{row: row, col: col}
}

func (idx nativeExcelMergeIndex) spanAt(row, col int) (preview.ExcelMergeSpan, bool) {
	for _, m := range idx.spans {
		if m.StartRow == row && m.StartCol == col {
			return m, true
		}
	}
	return preview.ExcelMergeSpan{}, false
}

// window computes merge occupancy and display rectangles intersecting the
// half-open cell window [rowStart,rowEnd) x [colStart,colEnd). Display ranges
// are clipped to the window so oversized merges build one element clipped at
// the overscan boundary, outside the visible viewport.
func (idx nativeExcelMergeIndex) window(rowStart, rowEnd, colStart, colEnd int) nativeExcelMergeWindow {
	win := nativeExcelMergeWindow{
		Covered:  make(map[nativeExcelCell]nativeExcelCell),
		TopLefts: make(map[nativeExcelCell]bool),
	}
	if len(idx.spans) == 0 || rowStart >= rowEnd || colStart >= colEnd {
		return win
	}
	for _, m := range idx.spans {
		rs := maxInt(m.StartRow, rowStart)
		re := minInt(m.EndRow, rowEnd-1)
		cs := maxInt(m.StartCol, colStart)
		ce := minInt(m.EndCol, colEnd-1)
		if rs > re || cs > ce {
			continue
		}
		top := nativeExcelCell{row: m.StartRow, col: m.StartCol}
		win.Rects = append(win.Rects, nativeExcelMergeRect{
			Span:    m,
			Display: preview.ExcelMergeSpan{StartRow: rs, StartCol: cs, EndRow: re, EndCol: ce},
			TopLeft: top,
		})
		win.TopLefts[top] = true
		for r := rs; r <= re; r++ {
			for c := cs; c <= ce; c++ {
				if r == m.StartRow && c == m.StartCol {
					continue
				}
				win.Covered[nativeExcelCell{row: r, col: c}] = top
			}
		}
	}
	return win
}

type nativeExcelPinnedCell struct {
	Logical    nativeExcelCell // top-left logical cell (column may be clipped left)
	DisplayCol int             // first visible/rendered column
	SpanCols   int
	Value      string
	Merged     bool
}

// pinnedRowCells lists the cells of view row 0 clipped to [colStart,colEnd),
// clamping merges that start on row 0 to the pinned row's height.
func nativeExcelPinnedRowCells(view *preview.ExcelSheetView, idx nativeExcelMergeIndex, colStart, colEnd int) []nativeExcelPinnedCell {
	if view == nil || view.TotalRows <= 0 || view.ColCount <= 0 {
		return nil
	}
	colStart = maxInt(colStart, 0)
	colEnd = minInt(colEnd, view.ColCount)
	if colStart >= colEnd {
		return nil
	}
	row := view.RowAt(0)
	var out []nativeExcelPinnedCell
	for c := colStart; c < colEnd; {
		top := idx.topLeftFor(0, c)
		if span, ok := idx.spanAt(top.row, top.col); ok && span.StartRow == 0 {
			endCol := minInt(span.EndCol, view.ColCount-1)
			if c == colStart && top.col < colStart {
				spanCols := minInt(endCol, colEnd-1) - c + 1
				out = append(out, nativeExcelPinnedCell{
					Logical:    top,
					DisplayCol: c,
					SpanCols:   spanCols,
					Value:      nativeExcelRowCell(row, top.col),
					Merged:     true,
				})
				c += spanCols
				continue
			}
			if top.col == c {
				spanCols := minInt(endCol, colEnd-1) - c + 1
				out = append(out, nativeExcelPinnedCell{
					Logical:    top,
					DisplayCol: c,
					SpanCols:   spanCols,
					Value:      nativeExcelRowCell(row, c),
					Merged:     true,
				})
				c += spanCols
				continue
			}
		}
		out = append(out, nativeExcelPinnedCell{
			Logical:    nativeExcelCell{row: 0, col: c},
			DisplayCol: c,
			SpanCols:   1,
			Value:      nativeExcelRowCell(row, c),
		})
		c++
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// nativeExcelColumnPrefix returns prefix sums with len(widths)+1 entries.
func nativeExcelColumnPrefix(widths []float32) []float32 {
	prefix := make([]float32, len(widths)+1)
	for i, w := range widths {
		prefix[i+1] = prefix[i] + w
	}
	return prefix
}

// nativeExcelVisibleColumnRange returns the half-open visible column range
// expanded by overscan columns on both sides.
func nativeExcelVisibleColumnRange(prefix []float32, scrollX, viewW float32, overscan int) (int, int) {
	n := len(prefix) - 1
	if n <= 0 || viewW <= 0 {
		return 0, 0
	}
	right := scrollX + viewW
	first := sort.Search(n, func(i int) bool { return prefix[i+1] > scrollX })
	end := sort.Search(n, func(i int) bool { return prefix[i] >= right })
	if end < first {
		end = first
	}
	if first >= n {
		return n, n
	}
	if right <= 0 {
		return 0, 0
	}
	first -= overscan
	if first < 0 {
		first = 0
	}
	end += overscan
	if end > n {
		end = n
	}
	return first, end
}

// nativeExcelVisibleRowRange returns the half-open visible body-row range
// expanded by overscan rows on both sides.
func nativeExcelVisibleRowRange(totalRows int, scrollY, viewH, rowH float32, overscan int) (int, int) {
	if totalRows <= 0 || viewH <= 0 || rowH <= 0 {
		return 0, 0
	}
	first := int(math.Floor(float64(maxFloat32(scrollY, 0) / rowH)))
	last := int(math.Ceil(float64((maxFloat32(scrollY, 0) + viewH) / rowH)))
	if first >= totalRows {
		return totalRows, totalRows
	}
	first -= overscan
	if first < 0 {
		first = 0
	}
	last += overscan
	if last > totalRows {
		last = totalRows
	}
	if last < first {
		last = first
	}
	return first, last
}

func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// nativeExcelTextWidthUnits approximates display width in average Latin
// characters, counting East Asian wide runes as two units.
func nativeExcelTextWidthUnits(s string) float32 {
	var units float32
	for _, r := range s {
		switch r {
		case '\n', '\r', '\t':
			units += 2
		default:
			if r >= 0x2E80 {
				units += 2
			} else {
				units++
			}
		}
	}
	return units
}

func nativeExcelAutoFitWidthForValue(current, value float32) float32 {
	if w := value*7.2 + 20; w > current {
		current = w
	}
	return current
}

// nativeExcelInitialWidths computes default column widths from the first 25
// rows, matching the former WebView plugin's bounds.
func nativeExcelInitialWidths(view *preview.ExcelSheetView) []float32 {
	if view == nil || view.ColCount <= 0 {
		return nil
	}
	widths := make([]float32, view.ColCount)
	sampleEnd := minInt(view.TotalRows, 25)
	for c := 0; c < view.ColCount; c++ {
		w := nativeExcelInitialMinColWidth
		for r := 0; r < sampleEnd; r++ {
			row := view.RowAt(r)
			w = nativeExcelAutoFitWidthForValue(w, nativeExcelTextWidthUnits(nativeExcelRowCell(row, c)))
		}
		if w > nativeExcelInitialMaxColWidth {
			w = nativeExcelInitialMaxColWidth
		}
		if w < nativeExcelInitialMinColWidth {
			w = nativeExcelInitialMinColWidth
		}
		widths[c] = w
	}
	return widths
}

// nativeExcelAutoFitColumnWidth samples rows [rowStart,rowEnd) (falling back
// to the first 25 rows when empty) and clamps between min/max column widths.
func nativeExcelAutoFitColumnWidth(view *preview.ExcelSheetView, col, rowStart, rowEnd int) float32 {
	if view == nil || col < 0 || col >= view.ColCount {
		return nativeExcelMinColWidth
	}
	if rowStart < 0 {
		rowStart = 0
	}
	if rowEnd > view.TotalRows {
		rowEnd = view.TotalRows
	}
	if rowStart >= rowEnd {
		rowStart = 0
		rowEnd = minInt(view.TotalRows, 25)
	}
	w := nativeExcelMinColWidth
	for r := rowStart; r < rowEnd; r++ {
		w = nativeExcelAutoFitWidthForValue(w, nativeExcelTextWidthUnits(nativeExcelRowCell(view.RowAt(r), col)))
	}
	if w > nativeExcelMaxColWidth {
		w = nativeExcelMaxColWidth
	}
	if w < nativeExcelMinColWidth {
		w = nativeExcelMinColWidth
	}
	return w
}

func nativeExcelRowCell(row []string, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return row[col]
}

func nativeExcelColumnLabel(col int) string {
	if col < 0 {
		return ""
	}
	n := col + 1
	var b strings.Builder
	for n > 0 {
		n--
		b.WriteByte(byte('A' + n%26))
		n /= 26
	}
	runes := []rune(b.String())
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

// nativeExcelDisplayText flattens newlines/tabs for single-line grid cells.
func nativeExcelDisplayText(s string) string {
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\r', '\n', '\t':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// nativeExcelColumnAtX maps a content-space X coordinate to a column index.
func nativeExcelColumnAtX(prefix []float32, x float32) (int, bool) {
	n := len(prefix) - 1
	if n <= 0 || x < 0 || x >= prefix[n] {
		return 0, false
	}
	col := sort.Search(n, func(i int) bool { return prefix[i+1] > x })
	if col >= n {
		return 0, false
	}
	return col, true
}

// nativeExcelHitBody maps a body-viewport-local point (x,y) to the logical
// top-left cell (merges mapped back to their top-left), accounting for scroll.
func nativeExcelHitBody(view *preview.ExcelSheetView, prefix []float32, idx nativeExcelMergeIndex, bodyStart int, scrollX, scrollY, x, y float32) (nativeExcelCell, bool) {
	if view == nil || view.TotalRows <= 0 {
		return nativeExcelCell{}, false
	}
	col, ok := nativeExcelColumnAtX(prefix, x+scrollX)
	if !ok {
		return nativeExcelCell{}, false
	}
	contentY := y + scrollY
	if contentY < 0 {
		return nativeExcelCell{}, false
	}
	bodyRow := int(math.Floor(float64(contentY / nativeExcelRowHeight)))
	bodyRows := view.TotalRows - bodyStart
	if bodyRow < 0 || bodyRow >= bodyRows {
		return nativeExcelCell{}, false
	}
	viewRow := bodyStart + bodyRow
	return idx.topLeftFor(viewRow, col), true
}

// nativeExcelHitPinned maps a pinned-row viewport-local X coordinate to the
// logical top-left cell in view row 0.
func nativeExcelHitPinned(view *preview.ExcelSheetView, prefix []float32, idx nativeExcelMergeIndex, scrollX, x float32) (nativeExcelCell, bool) {
	if view == nil || view.TotalRows <= 0 {
		return nativeExcelCell{}, false
	}
	col, ok := nativeExcelColumnAtX(prefix, x+scrollX)
	if !ok {
		return nativeExcelCell{}, false
	}
	return idx.topLeftFor(0, col), true
}

// nativeExcelHitHeader maps a header-viewport-local X coordinate to a column.
func nativeExcelHitHeader(prefix []float32, scrollX, x float32) (int, bool) {
	return nativeExcelColumnAtX(prefix, x+scrollX)
}

type nativeExcelFrozenSplit struct {
	HasPinnedHeader  bool
	BodyStartViewRow int
	BodyRows         int
}

// splitExcelFrozenRows separates the optional pinned view row 0 from the
// scrolled body. When freezeHeader is active the typed view already places
// original row 0 at view row 0 and excludes it from filter/sort.
func splitExcelFrozenRows(view *preview.ExcelSheetView) nativeExcelFrozenSplit {
	if view == nil || view.TotalRows <= 0 {
		return nativeExcelFrozenSplit{}
	}
	if view.FreezeHeader && view.OriginalRow(0) == 0 {
		return nativeExcelFrozenSplit{
			HasPinnedHeader:  true,
			BodyStartViewRow: 1,
			BodyRows:         view.TotalRows - 1,
		}
	}
	return nativeExcelFrozenSplit{BodyRows: view.TotalRows}
}

type nativeExcelSelection struct {
	Active bool
	Anchor nativeExcelCell
	Focus  nativeExcelCell
}

type nativeExcelSelectionBounds struct {
	Valid      bool
	Row0, Col0 int
	Row1, Col1 int
}

func nativeExcelNormalizeSelection(sel nativeExcelSelection) nativeExcelSelectionBounds {
	if !sel.Active {
		return nativeExcelSelectionBounds{}
	}
	r0, r1 := sel.Anchor.row, sel.Focus.row
	if r0 > r1 {
		r0, r1 = r1, r0
	}
	c0, c1 := sel.Anchor.col, sel.Focus.col
	if c0 > c1 {
		c0, c1 = c1, c0
	}
	return nativeExcelSelectionBounds{Valid: true, Row0: r0, Col0: c0, Row1: r1, Col1: c1}
}

func nativeExcelCellInSelection(b nativeExcelSelectionBounds, cell nativeExcelCell) bool {
	return b.Valid && cell.row >= b.Row0 && cell.row <= b.Row1 && cell.col >= b.Col0 && cell.col <= b.Col1
}

// nativeExcelCellValue reads a cell's value, mapping cells covered by a merge
// back to the merge's top-left value.
func nativeExcelCellValue(view *preview.ExcelSheetView, idx nativeExcelMergeIndex, row, col int) string {
	if view == nil {
		return ""
	}
	top := idx.topLeftFor(row, col)
	return nativeExcelRowCell(view.RowAt(top.row), top.col)
}

// nativeExcelSelectionTSV serializes the normalized selection as TSV in view
// order, mapping merged covered cells to their top-left values.
func nativeExcelSelectionTSV(view *preview.ExcelSheetView, idx nativeExcelMergeIndex, sel nativeExcelSelection) string {
	b := nativeExcelNormalizeSelection(sel)
	if view == nil || !b.Valid {
		return ""
	}
	b.Row1 = minInt(b.Row1, view.TotalRows-1)
	b.Col1 = minInt(b.Col1, view.ColCount-1)
	if b.Row0 > b.Row1 || b.Col0 > b.Col1 {
		return ""
	}
	var sb strings.Builder
	for r := b.Row0; r <= b.Row1; r++ {
		if r > b.Row0 {
			sb.WriteByte('\n')
		}
		for c := b.Col0; c <= b.Col1; c++ {
			if c > b.Col0 {
				sb.WriteByte('\t')
			}
			sb.WriteString(nativeExcelCellValue(view, idx, r, c))
		}
	}
	return sb.String()
}

// nativeExcelFilterMatchCounts reports the number of filtered data rows and
// the 1-based position of the selected row within them, matching the search
// toolbar's total/value display.
func nativeExcelFilterMatchCounts(view *preview.ExcelSheetView, sel nativeExcelSelection, query string) (total, value int) {
	if view == nil || strings.TrimSpace(query) == "" {
		return 0, 0
	}
	split := splitExcelFrozenRows(view)
	total = view.TotalRows - split.BodyStartViewRow
	if total <= 0 {
		return 0, 0
	}
	if sel.Active && sel.Focus.row >= split.BodyStartViewRow && sel.Focus.row < view.TotalRows {
		return total, sel.Focus.row - split.BodyStartViewRow + 1
	}
	return total, 1
}

// nativeExcelCellReference formats the detail bar position, e.g. "R5 · B".
func nativeExcelCellReference(view *preview.ExcelSheetView, cell nativeExcelCell) string {
	if view == nil {
		return ""
	}
	row := view.OriginalRow(cell.row)
	if row < 0 {
		row = cell.row
	}
	return fmt.Sprintf("R%d · %s", row+1, nativeExcelColumnLabel(cell.col))
}

func (a *App) handleNativeExcelCellClick(pt *PreviewTab, doc *nativeExcelDoc, cell nativeExcelCell, mods ui.Modifiers) {
	if pt == nil || doc == nil || doc.view == nil {
		return
	}
	if cell.row < 0 || cell.row >= doc.view.TotalRows || cell.col < 0 || cell.col >= doc.view.ColCount {
		return
	}
	cell = doc.mergeIdx.topLeftFor(cell.row, cell.col)
	if mods&ui.Shift != 0 && doc.selection.Active {
		doc.selection.Focus = cell
	} else {
		doc.selection = nativeExcelSelection{Active: true, Anchor: cell, Focus: cell}
	}
	doc.copyNotice = ""
	doc.focusRequested = true
	a.syncNativeExcelToolbar(pt)
	a.invalidateNativeExcel()
}

func (a *App) setNativeExcelSelection(pt *PreviewTab, doc *nativeExcelDoc, anchor, focus nativeExcelCell, extend bool) {
	if doc == nil || doc.view == nil {
		return
	}
	if extend && doc.selection.Active {
		doc.selection.Focus = focus
	} else {
		doc.selection = nativeExcelSelection{Active: true, Anchor: anchor, Focus: focus}
	}
	doc.copyNotice = ""
	a.syncNativeExcelToolbar(pt)
	a.invalidateNativeExcel()
}

func (a *App) viewNativeExcelGrid(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	if pt == nil || doc == nil || doc.view == nil {
		return
	}
	if doc.copyRequested {
		doc.copyRequested = false
		if doc.selection.Active {
			text := nativeExcelSelectionTSV(doc.view, doc.mergeIdx, doc.selection)
			c.WriteClipboard(text)
			doc.copyNotice = a.t("preview.excel_copied")
			a.syncNativeExcelToolbar(pt)
		}
	}
	p := a.palette
	view := doc.view
	split := splitExcelFrozenRows(view)
	outer := ui.Box(c.Key(fmt.Sprintf("native-excel:%d", pt.ID))).Fill().Clip()
	outer.Children(func() {
		ui.Column(c).Fill().Children(func() {
			grid := ui.Column(c.Key(fmt.Sprintf("native-excel-grid:%d", pt.ID))).Grow(1).FillWidth().MinHeight(0).Clip().
				Focusable().Role(ui.RoleGrid).
				HandleInput(func(ev ui.InputEvent) bool { return a.nativeExcelInput(pt, doc, ev) })
			grid = a.nativeExcelGridShortcuts(grid, pt, doc)
			if doc.focusRequested {
				doc.focusRequested = false
				grid.Focus()
			}
			grid.Children(func() {
				a.viewNativeExcelHeaderRow(c, pt, doc)
				if split.HasPinnedHeader {
					a.viewNativeExcelPinnedRow(c, pt, doc)
				}
				a.viewNativeExcelBody(c, pt, doc, split)
			})
			if doc.selection.Active {
				a.viewNativeExcelDetailBar(c, pt, doc)
			}
			a.viewNativeExcelSheetBar(c, pt, doc)
			// Reserve the floating action group band so bottom chrome stays clickable.
			ui.Box(c.Key(fmt.Sprintf("excel-fab-clearance:%d", pt.ID))).FillWidth().Height(previewFABBottom + previewFABHeight).Shrink(0)
		})
		if doc.viewLoading && view != nil {
			overlay := ui.Box(c.Key(fmt.Sprintf("native-excel-loading:%d", pt.ID))).Absolute().Fill().
				AlignItems(ui.Center).Justify(ui.Center).Background(p.BgCanvas.Alpha(0.62)).PassThrough()
			overlay.Children(func() {
				ui.Box(c).Padding(6, 12).Radius(8).Background(p.BgElevated).Border(1, p.BorderDefault).Children(func() {
					ui.Text(c, a.t("preview.excel_loading")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
				})
			})
		}
	})
}

func (a *App) viewNativeExcelHeaderRow(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	p := a.palette
	view := doc.view
	row := ui.Row(c.Key(fmt.Sprintf("excel-header-row:%d", pt.ID))).FillWidth().Height(nativeExcelHeaderHeight).Shrink(0).Clip()
	row.Children(func() {
		ui.Box(c.Key(fmt.Sprintf("excel-corner:%d", pt.ID))).Width(nativeExcelGutterWidth).Height(nativeExcelHeaderHeight).Shrink(0).
			Background(p.BgSidebar).BorderWidth(0, 1, 1, 0).BorderColor(p.BorderSubtle)
		viewport := ui.Box(c.Key(fmt.Sprintf("excel-header-vp:%d", pt.ID))).Grow(1).MinWidth(0).Height(nativeExcelHeaderHeight).Clip()
		viewW := doc.viewW
		if viewW <= 0 {
			viewW = nativeExcelFallbackViewW
		}
		first, last := nativeExcelVisibleColumnRange(doc.colX, doc.scroll.X, viewW, nativeExcelOverscanCells)
		viewport.Children(func() {
			for col := first; col < last && col < view.ColCount; col++ {
				col := col
				x := doc.colX[col] - doc.scroll.X
				w := doc.colWidths[col]
				hdr := ui.Box(c.Key(fmt.Sprintf("excel-header:%d:%d", pt.ID, col))).
					Absolute().Left(x).Top(0).Width(w).Height(nativeExcelHeaderHeight).Clip().
					Cursor(ui.CursorPointer).Role(ui.RoleColumnHeader)
				hovered := hdr.Hovered()
				hdr.Draw(func(painter *ui.Painter, r ui.Rect) {
					if r.W <= 0 || r.H <= 0 {
						return
					}
					bg := p.BgSidebar
					if hovered {
						bg = p.BgHover
					}
					painter.Fill(r, bg, 0)
					painter.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, p.BorderSubtle, 0)
					painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.BorderDefault, 0)
				})
				label := nativeExcelColumnLabel(col)
				if doc.sortCol == col {
					if doc.sortAsc {
						label += " ↑"
					} else {
						label += " ↓"
					}
				}
				hdr.Children(func() {
					ui.Row(c).Fill().Padding(0, 8, 0, 8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, label).FontSize(nativeExcelHeaderFontSize).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
					})
					handle := ui.Box(c.Key(fmt.Sprintf("excel-header-resize:%d:%d", pt.ID, col))).
						Absolute().Right(0).Top(0).Width(6).Height(nativeExcelHeaderHeight).
						Cursor(ui.CursorResizeEW).Role(ui.RoleButton).Label(a.t("preview.excel_resize_column"))
					dx, _, held := handle.Dragged()
					resizingThis := false
					if held {
						if !doc.resizing || doc.resizeCol != col {
							doc.resizing = true
							doc.resizeCol = col
						}
						resizingThis = doc.resizing && doc.resizeCol == col
						// Dragged reports the per-frame delta; accumulate into the
						// current width so multi-pass frames don't revert the drag.
						newW := doc.colWidths[col] + dx
						if newW < nativeExcelMinColWidth {
							newW = nativeExcelMinColWidth
						}
						if newW > nativeExcelMaxColWidth {
							newW = nativeExcelMaxColWidth
						}
						if newW != doc.colWidths[col] {
							doc.colWidths[col] = newW
							doc.syncColWidthsToSheet()
							doc.rebuildColumnPrefix()
							doc.clampScrollToContent()
							a.invalidateNativeExcel()
						}
					} else if doc.resizing && doc.resizeCol == col {
						doc.resizing = false
					}
					if handle.DoubleClicked() {
						split := splitExcelFrozenRows(view)
						viewW := doc.viewW
						if viewW <= 0 {
							viewW = nativeExcelFallbackViewW
						}
						viewH := doc.viewH
						if viewH <= 0 {
							viewH = nativeExcelFallbackViewH
						}
						firstRow, lastRow := nativeExcelVisibleRowRange(split.BodyRows, doc.scroll.Y, viewH, nativeExcelRowHeight, 0)
						sampleStart := split.BodyStartViewRow + firstRow
						sampleEnd := split.BodyStartViewRow + lastRow
						doc.colWidths[col] = nativeExcelAutoFitColumnWidth(view, col, sampleStart, sampleEnd)
						doc.syncColWidthsToSheet()
						doc.rebuildColumnPrefix()
						doc.clampScrollToContent()
						a.invalidateNativeExcel()
					}
					handleHovered := handle.Hovered()
					handle.Draw(func(painter *ui.Painter, r ui.Rect) {
						if r.W <= 0 || r.H <= 0 {
							return
						}
						if resizingThis || handleHovered {
							painter.Fill(r, p.AccentInfo.Alpha(0.55), 0)
						}
					})
				})
				if hdr.Clicked() {
					a.sortNativeExcelColumn(pt, col)
				}
			}
		})
	})
}

func (a *App) viewNativeExcelPinnedRow(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	p := a.palette
	view := doc.view
	row := ui.Row(c.Key(fmt.Sprintf("excel-pinned-row:%d", pt.ID))).FillWidth().Height(nativeExcelRowHeight).Shrink(0).Clip()
	row.Children(func() {
		rowNumber := "1"
		gutter := ui.Box(c.Key(fmt.Sprintf("excel-pinned-gutter:%d", pt.ID))).Width(nativeExcelGutterWidth).Height(nativeExcelRowHeight).Shrink(0).
			Clip().Background(p.BgSidebar)
		gutter.Draw(func(painter *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			painter.Fill(r, p.BgSidebar, 0)
			painter.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, p.BorderSubtle, 0)
			painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.BorderDefault, 0)
		})
		gutter.Children(func() {
			ui.Row(c).Fill().Padding(0, 8, 0, 8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
				ui.Text(c, rowNumber).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted).SingleLine()
			})
		})
		viewport := ui.Box(c.Key(fmt.Sprintf("excel-pinned-vp:%d", pt.ID))).Grow(1).MinWidth(0).Height(nativeExcelRowHeight).Clip()
		viewW := doc.viewW
		if viewW <= 0 {
			viewW = nativeExcelFallbackViewW
		}
		first, last := nativeExcelVisibleColumnRange(doc.colX, doc.scroll.X, viewW, nativeExcelOverscanCells)
		cells := nativeExcelPinnedRowCells(view, doc.mergeIdx, first, last)
		selBounds := nativeExcelNormalizeSelection(doc.selection)
		viewport.Children(func() {
			for _, pc := range cells {
				x := doc.colX[pc.DisplayCol] - doc.scroll.X
				w := doc.colX[minInt(pc.DisplayCol+pc.SpanCols, len(doc.colX)-1)] - doc.colX[pc.DisplayCol]
				a.viewNativeExcelCell(c, pt, doc, fmt.Sprintf("excel-pinned-cell:%d:%d", pt.ID, pc.Logical.col), pc.Logical,
					x, 0, w, nativeExcelRowHeight, true, pc.Merged, pc.Value, selBounds)
			}
		})
	})
}

func (a *App) viewNativeExcelBody(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc, split nativeExcelFrozenSplit) {
	p := a.palette
	view := doc.view
	row := ui.Row(c.Key(fmt.Sprintf("excel-body-row:%d", pt.ID))).Grow(1).FillWidth().MinHeight(0).Clip()
	row.Children(func() {
		gutterViewH := doc.viewH
		if gutterViewH <= 0 {
			gutterViewH = nativeExcelFallbackViewH
		}
		gutterFirst, gutterLast := nativeExcelVisibleRowRange(split.BodyRows, doc.scroll.Y, gutterViewH, nativeExcelRowHeight, nativeExcelOverscanCells)
		a.viewNativeExcelBodyGutter(c, pt, doc, split, gutterFirst, gutterLast)

		body := ui.ScrollBoth(c.Key(fmt.Sprintf("excel-body:%d", pt.ID))).Grow(1).MinWidth(0).FillHeight().Clip().TrackScroll(&doc.scroll)
		if b := body.Bounds(); b.W > 0 && b.H > 0 {
			if b.W != doc.viewW || b.H != doc.viewH {
				doc.viewW = b.W
				doc.viewH = b.H
				a.invalidateNativeExcel()
			}
		}
		viewW := doc.viewW
		if viewW <= 0 {
			viewW = nativeExcelFallbackViewW
		}
		viewH := doc.viewH
		if viewH <= 0 {
			viewH = nativeExcelFallbackViewH
		}
		firstCol, lastCol := nativeExcelVisibleColumnRange(doc.colX, doc.scroll.X, viewW, nativeExcelOverscanCells)
		firstRow, lastRow := nativeExcelVisibleRowRange(split.BodyRows, doc.scroll.Y, viewH, nativeExcelRowHeight, nativeExcelOverscanCells)
		totalW := float32(0)
		if len(doc.colX) > 0 {
			totalW = doc.colX[len(doc.colX)-1]
		}
		totalH := float32(split.BodyRows) * nativeExcelRowHeight
		body.Children(func() {
			canvas := ui.Box(c.Key(fmt.Sprintf("excel-canvas:%d", pt.ID))).Width(totalW).Height(totalH).Shrink(0).
				Draw(func(painter *ui.Painter, r ui.Rect) {
					if r.W > 0 && r.H > 0 {
						painter.Fill(r, p.BgCanvas, 0)
					}
				})
			canvas.Children(func() {
				bodyViewRowStart := split.BodyStartViewRow + firstRow
				bodyViewRowEnd := split.BodyStartViewRow + lastRow
				win := doc.mergeIdx.window(bodyViewRowStart, bodyViewRowEnd, firstCol, lastCol)
				selBounds := nativeExcelNormalizeSelection(doc.selection)

				// Merged rectangles, including continuations of merges starting
				// outside the window. Merges pinned on row 0 are rendered by the
				// pinned strip and only mark body continuation cells covered.
				for _, mr := range win.Rects {
					if split.HasPinnedHeader && mr.Span.StartRow == 0 {
						continue
					}
					topRow := mr.Span.StartRow
					topCol := mr.Span.StartCol
					value := nativeExcelRowCell(view.RowAt(topRow), topCol)
					x := doc.colX[mr.Display.StartCol]
					y := float32(mr.Display.StartRow-split.BodyStartViewRow) * nativeExcelRowHeight
					w := doc.colX[mr.Display.EndCol+1] - doc.colX[mr.Display.StartCol]
					h := float32(mr.Display.EndRow-mr.Display.StartRow+1) * nativeExcelRowHeight
					a.viewNativeExcelCell(c, pt, doc, fmt.Sprintf("excel-merge:%d:%d:%d", pt.ID, topRow, topCol),
						nativeExcelCell{row: topRow, col: topCol}, x, y, w, h, false, true, value, selBounds)
				}

				for r := firstRow; r < lastRow; r++ {
					viewRow := split.BodyStartViewRow + r
					dataRow := view.RowAt(viewRow)
					for col := firstCol; col < lastCol && col < view.ColCount; col++ {
						keyCell := nativeExcelCell{row: viewRow, col: col}
						if _, covered := win.Covered[keyCell]; covered {
							continue
						}
						if win.TopLefts[keyCell] {
							continue
						}
						x := doc.colX[col]
						y := float32(r) * nativeExcelRowHeight
						w := doc.colWidths[col]
						value := nativeExcelRowCell(dataRow, col)
						a.viewNativeExcelCell(c, pt, doc, fmt.Sprintf("excel-cell:%d:%d:%d", pt.ID, viewRow, col),
							keyCell, x, y, w, nativeExcelRowHeight, false, false, value, selBounds)
					}
				}
			})
		})
	})
}

func (a *App) viewNativeExcelCell(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc, key string, logical nativeExcelCell,
	x, y, w, h float32, pinned, merged bool, value string, selBounds nativeExcelSelectionBounds) {
	p := a.palette
	display := nativeExcelDisplayText(value)
	box := ui.Box(c.Key(key)).Absolute().Left(x).Top(y).Width(w).Height(h).Clip().Role(ui.RoleCell).Cursor(ui.CursorCell)
	hovered := box.Hovered()
	selected := nativeExcelCellInSelection(selBounds, logical)
	active := doc.selection.Active && doc.selection.Focus.row == logical.row && doc.selection.Focus.col == logical.col
	box = box.Draw(func(painter *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		bg := p.BgCanvas
		if merged {
			bg = p.AccentInfo.Alpha(0.04)
		}
		if pinned {
			bg = p.BgElevated
		}
		if hovered && !selected {
			bg = p.BgHover
		}
		if selected {
			bg = p.AccentInfoBg
		}
		painter.Fill(r, bg, 0)
		lineCol := p.BorderSubtle
		if pinned {
			lineCol = p.BorderDefault
		}
		painter.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, lineCol, 0)
		painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, lineCol, 0)
		if selected {
			inset := float32(0.75)
			outer := ui.Rect{X: r.X + inset, Y: r.Y + inset, W: maxFloat32(r.W-2*inset, 0), H: maxFloat32(r.H-2*inset, 0)}
			width := float32(1.5)
			if active {
				width = 2
			}
			painter.Stroke(outer, p.AccentInfo, 0, width)
		}
	})
	if display != "" {
		box.Children(func() {
			ui.Row(c).Fill().Padding(0, 8, 0, 8).AlignItems(ui.Center).Children(func() {
				t := ui.Text(c, display).FontSize(nativeExcelCellFontSize).TextColor(p.TextPrimary).SingleLine().Grow(1).MinWidth(0)
				if pinned {
					t.FontWeight(600)
				}
			})
		})
	}
	if box.Clicked() {
		a.handleNativeExcelCellClick(pt, doc, logical, box.ClickModifiers())
	}
}

// viewNativeExcelBodyGutter renders the pinned row-number column beside the
// scrolled body.
func (a *App) viewNativeExcelBodyGutter(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc, split nativeExcelFrozenSplit, firstRow, lastRow int) {
	p := a.palette
	gutter := ui.Box(c.Key(fmt.Sprintf("excel-gutter:%d", pt.ID))).Width(nativeExcelGutterWidth).FillHeight().Shrink(0).Clip().Background(p.BgSidebar)
	gutter.Children(func() {
		for bodyRow := firstRow; bodyRow < lastRow; bodyRow++ {
			bodyRow := bodyRow
			viewRow := split.BodyStartViewRow + bodyRow
			y := float32(bodyRow)*nativeExcelRowHeight - doc.scroll.Y
			label := strconv.Itoa(doc.view.OriginalRow(viewRow) + 1)
			cell := ui.Box(c.Key(fmt.Sprintf("excel-row-header:%d:%d", pt.ID, viewRow))).
				Absolute().Left(0).Top(y).Width(nativeExcelGutterWidth).Height(nativeExcelRowHeight).Clip().
				Role(ui.RoleRowHeader)
			cell = cell.Draw(func(painter *ui.Painter, r ui.Rect) {
				if r.W <= 0 || r.H <= 0 {
					return
				}
				painter.Fill(r, p.BgSidebar, 0)
				painter.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, p.BorderSubtle, 0)
				painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.BorderSubtle, 0)
			})
			cell.Children(func() {
				ui.Row(c).Fill().Padding(0, 8, 0, 8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					ui.Text(c, label).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted).SingleLine()
				})
			})
		}
	})
}

func (doc *nativeExcelDoc) rebuildColumnPrefix() {
	doc.colX = nativeExcelColumnPrefix(doc.colWidths)
}

func (doc *nativeExcelDoc) syncColWidthsToSheet() {
	if doc == nil || doc.sheet == "" {
		return
	}
	if doc.widths == nil {
		doc.widths = map[string][]float32{}
	}
	doc.widths[doc.sheet] = doc.colWidths
}

func (doc *nativeExcelDoc) clampScrollToContent() {
	if doc == nil {
		return
	}
	viewW := doc.viewW
	if viewW <= 0 {
		viewW = nativeExcelFallbackViewW
	}
	totalW := float32(0)
	if len(doc.colX) > 0 {
		totalW = doc.colX[len(doc.colX)-1]
	}
	maxX := maxFloat32(totalW-viewW, 0)
	if doc.scroll.X < 0 {
		doc.scroll.X = 0
	}
	if doc.scroll.X > maxX {
		doc.scroll.X = maxX
	}
	viewH := doc.viewH
	if viewH <= 0 {
		viewH = nativeExcelFallbackViewH
	}
	split := splitExcelFrozenRows(doc.view)
	totalH := float32(split.BodyRows) * nativeExcelRowHeight
	maxY := maxFloat32(totalH-viewH, 0)
	if doc.scroll.Y < 0 {
		doc.scroll.Y = 0
	}
	if doc.scroll.Y > maxY {
		doc.scroll.Y = maxY
	}
}

func (a *App) revealNativeExcelCell(doc *nativeExcelDoc, cell nativeExcelCell) {
	if doc == nil || doc.view == nil {
		return
	}
	split := splitExcelFrozenRows(doc.view)
	viewW := doc.viewW
	if viewW <= 0 {
		viewW = nativeExcelFallbackViewW
	}
	if cell.col >= 0 && cell.col < len(doc.colWidths) {
		x := doc.colX[cell.col]
		w := doc.colWidths[cell.col]
		if x < doc.scroll.X {
			doc.scroll.X = x
		} else if x+w > doc.scroll.X+viewW {
			doc.scroll.X = x + w - viewW
		}
	}
	if !(split.HasPinnedHeader && cell.row == 0) && cell.row >= split.BodyStartViewRow {
		viewH := doc.viewH
		if viewH <= 0 {
			viewH = nativeExcelFallbackViewH
		}
		bodyRow := cell.row - split.BodyStartViewRow
		y := float32(bodyRow) * nativeExcelRowHeight
		if y < doc.scroll.Y {
			doc.scroll.Y = y
		} else if y+nativeExcelRowHeight > doc.scroll.Y+viewH {
			doc.scroll.Y = y + nativeExcelRowHeight - viewH
		}
	}
	doc.clampScrollToContent()
}

func (a *App) moveNativeExcelSelection(pt *PreviewTab, doc *nativeExcelDoc, dr, dc int, extend bool) bool {
	if doc == nil || doc.view == nil || doc.view.TotalRows <= 0 || doc.view.ColCount <= 0 {
		return false
	}
	split := splitExcelFrozenRows(doc.view)
	var cur nativeExcelCell
	if doc.selection.Active {
		cur = doc.selection.Focus
	} else {
		cur = nativeExcelCell{row: split.BodyStartViewRow, col: 0}
		if cur.row >= doc.view.TotalRows {
			cur.row = 0
		}
	}
	target := nativeExcelCell{row: cur.row + dr, col: cur.col + dc}
	if target.row < 0 {
		target.row = 0
	}
	if target.row >= doc.view.TotalRows {
		target.row = doc.view.TotalRows - 1
	}
	if target.col < 0 {
		target.col = 0
	}
	if target.col >= doc.view.ColCount {
		target.col = doc.view.ColCount - 1
	}
	target = doc.mergeIdx.topLeftFor(target.row, target.col)
	anchor := target
	if extend && doc.selection.Active {
		anchor = doc.selection.Anchor
	}
	a.setNativeExcelSelection(pt, doc, anchor, target, extend)
	a.revealNativeExcelCell(doc, target)
	return true
}

// nativeExcelGridShortcuts registers focused-grid shortcuts so window-level
// file-list navigation and clipboard shortcuts yield to the spreadsheet.
func (a *App) nativeExcelGridShortcuts(grid ui.Element, pt *PreviewTab, doc *nativeExcelDoc) ui.Element {
	copyFn := func() { doc.copyRequested = true }
	grid = grid.OnShortcut(ui.Cmd, ui.KeyC, copyFn)
	if ui.Ctrl != ui.Cmd {
		grid = grid.OnShortcut(ui.Ctrl, ui.KeyC, copyFn)
	}
	addMove := func(mods ui.Modifiers, key ui.Key, dr, dc int, extend bool) {
		grid = grid.OnShortcut(mods, key, func() {
			a.moveNativeExcelSelection(pt, doc, dr, dc, extend)
		})
	}
	for _, extend := range []bool{false, true} {
		mods := ui.Modifiers(0)
		if extend {
			mods = ui.Shift
		}
		addMove(mods, ui.KeyLeft, 0, -1, extend)
		addMove(mods, ui.KeyRight, 0, 1, extend)
		addMove(mods, ui.KeyUp, -1, 0, extend)
		addMove(mods, ui.KeyDown, 1, 0, extend)
		addMove(mods, ui.KeyHome, 0, -1<<20, extend)
		addMove(mods, ui.KeyEnd, 0, 1<<20, extend)
	}
	for _, extend := range []bool{false, true} {
		mods := ui.Modifiers(0)
		if extend {
			mods = ui.Shift
		}
		grid = grid.OnShortcut(mods, ui.KeyPageUp, func() {
			rows := int(doc.viewH / nativeExcelRowHeight)
			if rows < 1 {
				rows = 10
			}
			if doc.selection.Active {
				rows = maxInt(rows-1, 1)
			}
			a.moveNativeExcelSelection(pt, doc, -rows, 0, extend)
		})
		grid = grid.OnShortcut(mods, ui.KeyPageDown, func() {
			rows := int(doc.viewH / nativeExcelRowHeight)
			if rows < 1 {
				rows = 10
			}
			if doc.selection.Active {
				rows = maxInt(rows-1, 1)
			}
			a.moveNativeExcelSelection(pt, doc, rows, 0, extend)
		})
	}
	return grid
}

func (a *App) nativeExcelInput(pt *PreviewTab, doc *nativeExcelDoc, ev ui.InputEvent) bool {
	if doc == nil || doc.view == nil {
		return false
	}
	switch ev.Kind {
	case ui.InputCommand:
		if ev.Text == "copy" {
			doc.copyRequested = true
			return true
		}
	case ui.InputKeyDown:
		mods := ev.Mods
		if ev.Key == ui.KeyC && mods&(ui.Cmd|ui.Ctrl) != 0 {
			doc.copyRequested = true
			return true
		}
		if ev.Key == ui.KeyEscape {
			if doc.selection.Active {
				doc.selection = nativeExcelSelection{}
				doc.copyNotice = ""
				a.syncNativeExcelToolbar(pt)
				a.invalidateNativeExcel()
				return true
			}
			return false
		}
		extend := mods&ui.Shift != 0
		switch ev.Key {
		case ui.KeyLeft:
			return a.moveNativeExcelSelection(pt, doc, 0, -1, extend)
		case ui.KeyRight:
			return a.moveNativeExcelSelection(pt, doc, 0, 1, extend)
		case ui.KeyUp:
			return a.moveNativeExcelSelection(pt, doc, -1, 0, extend)
		case ui.KeyDown:
			return a.moveNativeExcelSelection(pt, doc, 1, 0, extend)
		case ui.KeyHome:
			return a.moveNativeExcelSelection(pt, doc, 0, -doc.view.ColCount, extend)
		case ui.KeyEnd:
			return a.moveNativeExcelSelection(pt, doc, 0, doc.view.ColCount, extend)
		case ui.KeyPageUp:
			rows := maxInt(int((doc.viewH / nativeExcelRowHeight)), 1)
			if rows <= 0 {
				rows = 10
			}
			return a.moveNativeExcelSelection(pt, doc, -rows, 0, extend)
		case ui.KeyPageDown:
			rows := maxInt(int((doc.viewH / nativeExcelRowHeight)), 1)
			if rows <= 0 {
				rows = 10
			}
			return a.moveNativeExcelSelection(pt, doc, rows, 0, extend)
		}
	}
	return false
}

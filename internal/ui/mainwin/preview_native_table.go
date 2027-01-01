package mainwin

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	nativeTableDefaultMaxBytes = int64(preview.DefaultCSVMaxBytes)
	nativeTableHardMaxBytes    = int64(preview.HardCSVMaxBytes)
	nativeTableMinColWidth     = float32(92)
	nativeTableMaxColWidth     = float32(280)
	nativeTableResizeMinWidth  = float32(56)
	nativeTableRowHeaderWidth  = float32(52)
	nativeTableRowHeight       = float32(28)
	nativeTableSampleRows      = 30
)

// nativeTableDoc is the in-memory state behind one native CSV/TSV preview tab.
type nativeTableDoc struct {
	hostID provider.HostID
	path   string

	loading bool
	loaded  bool
	err     string
	loadSeq uint64

	data      preview.CSVResponse
	colWidths []float32

	delimiterChoice string
	maxBytes        int64

	filterQuery string
	findIndex   int

	sortCol   int
	sortAsc   bool
	sortOrder ui.SortOrder

	list      ui.ListState
	selection ui.Selection[int]
	viewRows  []int

	detailOpen    bool
	detailSummary string
	detailRow     int
	detailColName string
	detailValue   string
	copied        bool
	copyRequested bool
}

// resetNativeTable drops all native table state, canceling in-flight work
// indirectly through the old document pointer checks on completion.
func (pt *PreviewTab) resetNativeTable() {
	if pt == nil {
		return
	}
	pt.nativeTable = nil
}

func nativeTableColumnID(idx int) string {
	return "c" + strconv.Itoa(idx)
}

func nativeTableColumnIndex(id string) (int, bool) {
	if len(id) < 2 || id[0] != 'c' {
		return -1, false
	}
	n, err := strconv.Atoi(id[1:])
	if err != nil || n < 0 {
		return -1, false
	}
	return n, true
}

func nativeTableCell(row []string, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return row[col]
}

func nativeTableRowMatches(row []string, needleLower string) bool {
	for _, cell := range row {
		if strings.Contains(strings.ToLower(cell), needleLower) {
			return true
		}
	}
	return false
}

func nativeTableEventString(event map[string]any, key string) string {
	if event == nil {
		return ""
	}
	if v, ok := event[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func computeNativeTableColumnWidths(headers []string, rows [][]string) []float32 {
	widths := make([]float32, len(headers))
	for ci, h := range headers {
		maxLen := utf8.RuneCountInString(h)
		if maxLen < 6 {
			maxLen = 6
		}
		limit := len(rows)
		if limit > nativeTableSampleRows {
			limit = nativeTableSampleRows
		}
		for i := 0; i < limit; i++ {
			if ci < len(rows[i]) {
				if n := utf8.RuneCountInString(rows[i][ci]); n > maxLen {
					maxLen = n
				}
			}
		}
		w := float32(maxLen*8 + 24)
		if w < nativeTableMinColWidth {
			w = nativeTableMinColWidth
		}
		if w > nativeTableMaxColWidth {
			w = nativeTableMaxColWidth
		}
		widths[ci] = w
	}
	return widths
}

// compareSmartCell matches the numeric-aware Excel/CSV sort semantics.
func compareSmartCell(a, b string) int {
	fa, ea := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(a), ",", ""), 64)
	fb, eb := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(b), ",", ""), 64)
	if ea == nil && eb == nil {
		if fa < fb {
			return -1
		}
		if fa > fb {
			return 1
		}
		return 0
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

func (d *nativeTableDoc) clearDetail() {
	if d == nil {
		return
	}
	d.detailOpen = false
	d.detailSummary = ""
	d.detailRow = 0
	d.detailColName = ""
	d.detailValue = ""
	d.copied = false
}

func (d *nativeTableDoc) clearSelection() {
	if d == nil {
		return
	}
	d.selection.Clear()
	d.list.Cells = ui.ColumnRange{}
	d.list.Selected = nil
	d.copyRequested = false
	d.clearDetail()
}

func (d *nativeTableDoc) resetListState(keepLayout bool) {
	var layout ui.TableLayout
	if keepLayout {
		layout = d.list.Columns
	}
	d.list = ui.ListState{
		CellSelect:     true,
		Selection:      &d.selection,
		Sort:           &d.sortOrder,
		Columns:        layout,
		VirtualColumns: true,
		RowHeight:      nativeTableRowHeight,
	}
	d.selection.Clear()
	d.clearDetail()
	d.findIndex = 0
	d.copyRequested = false
}

func (d *nativeTableDoc) rebuildViewRows() {
	if d == nil {
		return
	}
	needle := strings.ToLower(strings.TrimSpace(d.filterQuery))
	rows := make([]int, 0, len(d.data.Rows))
	for i, row := range d.data.Rows {
		if needle != "" && !nativeTableRowMatches(row, needle) {
			continue
		}
		rows = append(rows, i)
	}
	if d.sortCol >= 0 && d.sortCol < len(d.data.Headers) {
		col := d.sortCol
		sort.SliceStable(rows, func(i, j int) bool {
			av := nativeTableCell(d.data.Rows[rows[i]], col)
			bv := nativeTableCell(d.data.Rows[rows[j]], col)
			cmp := compareSmartCell(av, bv)
			if d.sortAsc {
				return cmp < 0
			}
			return cmp > 0
		})
	}
	d.viewRows = rows
}

func (d *nativeTableDoc) syncSortFromOrder() bool {
	if d == nil {
		return false
	}
	col := -1
	if d.sortOrder.Column != "" {
		if idx, ok := nativeTableColumnIndex(d.sortOrder.Column); ok && idx >= 0 && idx < len(d.data.Headers) {
			col = idx
		}
	}
	asc := !d.sortOrder.Descending
	if col == d.sortCol && asc == d.sortAsc {
		return false
	}
	d.sortCol, d.sortAsc = col, asc
	return true
}

func (d *nativeTableDoc) syncSortOrderFromFields() {
	if d == nil {
		return
	}
	col := ""
	if d.sortCol >= 0 && d.sortCol < len(d.data.Headers) {
		col = nativeTableColumnID(d.sortCol)
	}
	d.sortOrder = ui.SortOrder{Column: col, Descending: !d.sortAsc}
}

func (d *nativeTableDoc) selectedRowIndices() []int {
	if d == nil || d.selection.Len() == 0 {
		return nil
	}
	rows := make([]int, 0, d.selection.Len())
	for k := range d.selection.All() {
		if k >= 0 && k < len(d.viewRows) {
			rows = append(rows, k)
		}
	}
	sort.Ints(rows)
	return rows
}

func (d *nativeTableDoc) selectedColumnIndices() []int {
	if d == nil || len(d.data.Headers) == 0 {
		return nil
	}
	ids := d.list.SelectedColumns()
	if len(ids) == 0 {
		return nil
	}
	cols := make([]int, 0, len(ids))
	for _, id := range ids {
		idx, ok := nativeTableColumnIndex(id)
		if !ok || idx < 0 || idx >= len(d.data.Headers) {
			continue
		}
		cols = append(cols, idx)
	}
	return cols
}

func (d *nativeTableDoc) selectionTSV() string {
	rows := d.selectedRowIndices()
	cols := d.selectedColumnIndices()
	if len(rows) == 0 || len(cols) == 0 {
		return ""
	}
	var b strings.Builder
	for ri, r := range rows {
		if ri > 0 {
			b.WriteByte('\n')
		}
		orig := d.viewRows[r]
		row := d.data.Rows[orig]
		for ci, col := range cols {
			if ci > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(nativeTableCell(row, col))
		}
	}
	return b.String()
}

// startNativeTableLoad begins reading and parsing a native CSV/TSV preview.
func (a *App) startNativeTableLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	pt.resetNativeTable()
	doc := &nativeTableDoc{
		hostID:   ent.HostID,
		path:     pt.Path,
		maxBytes: nativeTableDefaultMaxBytes,
		sortCol:  -1,
		sortAsc:  true,
		loading:  true,
	}
	pt.nativeTable = doc
	a.reloadNativeTable(pt, doc, gen, doc.maxBytes, "", true)
}

func (a *App) loadNativeTableCSV(token string, maxBytes int64, delimiter string) (preview.CSVResponse, error) {
	if token == "" {
		return preview.CSVResponse{}, errors.New("missing preview token")
	}
	return a.eng.Preview.LoadCSV(token, maxBytes, delimiter)
}

func (a *App) reloadNativeTable(pt *PreviewTab, doc *nativeTableDoc, gen uint64, maxBytes int64, delimiter string, resetLayout bool) {
	if pt == nil || doc == nil || pt.nativeTable != doc {
		return
	}
	doc.loadSeq++
	seq := doc.loadSeq
	doc.loading = true
	doc.err = ""
	token := pt.Plan.Token
	if a.win == nil {
		resp, err := a.loadNativeTableCSV(token, maxBytes, delimiter)
		a.finishNativeTableLoad(pt, doc, gen, seq, maxBytes, resetLayout, resp, err)
		return
	}
	if a.win != nil {
		a.win.Invalidate()
	}
	go func() {
		resp, err := a.loadNativeTableCSV(token, maxBytes, delimiter)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.finishNativeTableLoad(pt, doc, gen, seq, maxBytes, resetLayout, resp, err)
		})
	}()
}

func (a *App) finishNativeTableLoad(pt *PreviewTab, doc *nativeTableDoc, gen, seq uint64, maxBytes int64, resetLayout bool, resp preview.CSVResponse, err error) {
	if pt == nil || pt.nativeTable != doc || pt.LoadGen != gen || doc.loadSeq != seq {
		return
	}
	doc.loading = false
	if err != nil {
		doc.err = err.Error()
		a.syncNativeTableToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	doc.err = ""
	doc.loaded = true
	doc.data = resp
	if maxBytes <= 0 {
		maxBytes = nativeTableDefaultMaxBytes
	}
	doc.maxBytes = maxBytes
	doc.colWidths = computeNativeTableColumnWidths(resp.Headers, resp.Rows)
	if doc.sortCol >= len(resp.Headers) {
		doc.sortCol = -1
		doc.sortAsc = true
	}
	doc.syncSortOrderFromFields()
	doc.rebuildViewRows()
	doc.resetListState(!resetLayout)
	a.syncNativeTableToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeTableToolbarSpec(pt *PreviewTab) preview.ToolbarSpec {
	spec := preview.ToolbarSpec{}
	var doc *nativeTableDoc
	if pt != nil {
		doc = pt.nativeTable
	}
	if doc == nil {
		return spec
	}
	loaded := doc.loaded
	selected := "auto"
	if doc.delimiterChoice != "" {
		selected = doc.delimiterChoice
	}
	filterTotal := 0
	if strings.TrimSpace(doc.filterQuery) != "" {
		filterTotal = len(doc.viewRows)
	}
	spec.Primary = append(spec.Primary,
		preview.ToolbarItem{
			ID:          "filter",
			Kind:        "search",
			Icon:        "filter",
			Tooltip:     a.t("preview.native_table_filter"),
			Placeholder: a.t("preview.native_table_filter"),
			Disabled:    !loaded,
			Total:       filterTotal,
		},
		preview.ToolbarItem{
			ID:       "delimiter",
			Kind:     "menu",
			Icon:     "sliders",
			Tooltip:  a.t("preview.native_table_delimiter"),
			Selected: selected,
			Disabled: !loaded,
			Items: []preview.ToolbarMenuItem{
				{ID: "auto", Label: a.t("preview.native_table_auto")},
				{ID: ",", Label: a.t("preview.native_table_comma")},
				{ID: ";", Label: a.t("preview.native_table_semicolon")},
				{ID: "tab", Label: a.t("preview.native_table_tab")},
			},
		},
	)
	if doc.loaded && doc.data.Truncated && doc.maxBytes < nativeTableHardMaxBytes {
		spec.Secondary = append(spec.Secondary, preview.ToolbarItem{
			ID:      "load-more",
			Kind:    "button",
			Icon:    "plus",
			Tooltip: a.t("preview.native_table_load_more"),
		})
	}
	if doc.loaded {
		if doc.data.Encoding != "" {
			spec.Meta = append(spec.Meta, doc.data.Encoding)
		}
		if strings.TrimSpace(doc.filterQuery) != "" {
			spec.Meta = append(spec.Meta, a.tf("preview.native_table_rows_filtered", len(doc.viewRows), len(doc.data.Rows)))
		} else {
			spec.Meta = append(spec.Meta, a.tf("preview.native_table_rows", len(doc.data.Rows)))
		}
		spec.Meta = append(spec.Meta, a.tf("preview.native_table_cols", len(doc.data.Headers)))
		if doc.data.Truncated {
			spec.Meta = append(spec.Meta, a.tf("preview.native_table_truncated_meta", formatSize(doc.data.LoadedBytes), formatSize(doc.data.TotalSize)))
		}
	}
	if doc.loading && (doc.loaded || len(spec.Meta) == 0) {
		spec.Meta = append(spec.Meta, a.t("preview.native_loading"))
	}
	return spec
}

func (a *App) syncNativeTableToolbar(pt *PreviewTab) {
	if pt == nil || pt.Plan.Token == "" || pt.Plan.Kind != preview.KindNativeTable {
		return
	}
	_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativeTableToolbarSpec(pt))
}

func (a *App) dispatchNativeTableToolbarAction(pt *PreviewTab, id string, event map[string]any) {
	if pt == nil || pt.nativeTable == nil {
		return
	}
	doc := pt.nativeTable
	typ := nativeTableEventString(event, "type")
	switch id {
	case "filter":
		switch typ {
		case "open":
			a.syncNativeTableToolbar(pt)
		case "query":
			doc.filterQuery = nativeTableEventString(event, "query")
			doc.rebuildViewRows()
			doc.resetListState(true)
			a.syncNativeTableToolbar(pt)
			if a.win != nil {
				a.win.Invalidate()
			}
		case "close":
			doc.filterQuery = ""
			doc.rebuildViewRows()
			doc.resetListState(true)
			a.syncNativeTableToolbar(pt)
			if a.win != nil {
				a.win.Invalidate()
			}
		case "next", "prev":
			a.moveNativeTableFilterSelection(pt, doc, typ)
		}
	case "delimiter":
		if typ != "menu" {
			return
		}
		option := nativeTableEventString(event, "option")
		if option == "" {
			option = "auto"
		}
		if doc.loaded && doc.delimiterChoice == option {
			return
		}
		doc.delimiterChoice = option
		a.reloadNativeTable(pt, doc, pt.LoadGen, doc.maxBytes, option, true)
	case "load-more":
		if !doc.loaded || !doc.data.Truncated || doc.maxBytes >= nativeTableHardMaxBytes {
			return
		}
		next := doc.maxBytes * 4
		if next > nativeTableHardMaxBytes || next <= doc.maxBytes {
			next = nativeTableHardMaxBytes
		}
		a.reloadNativeTable(pt, doc, pt.LoadGen, next, doc.delimiterChoice, false)
	}
}

func (a *App) moveNativeTableFilterSelection(pt *PreviewTab, doc *nativeTableDoc, dir string) {
	if pt == nil || doc == nil || !doc.loaded || len(doc.viewRows) == 0 || len(doc.data.Headers) == 0 {
		return
	}
	n := len(doc.viewRows)
	target := doc.findIndex
	rows := doc.selectedRowIndices()
	if len(rows) > 0 {
		target = rows[0]
	}
	if dir == "next" {
		target++
	} else {
		target--
	}
	if target < 0 {
		target = n - 1
	}
	if target >= n {
		target = 0
	}
	doc.findIndex = target
	col := 0
	if id := doc.list.Cells.Cursor; id != "" {
		if ci, ok := nativeTableColumnIndex(id); ok && ci >= 0 && ci < len(doc.data.Headers) {
			col = ci
		}
	}
	doc.selection.Clear()
	doc.selection.Add(target)
	doc.list.Cells = ui.ColumnRange{
		Cursor: nativeTableColumnID(col),
		Anchor: nativeTableColumnID(col),
	}
	a.setNativeTableSingleDetail(doc, target, col)
	doc.list.ScrollIntoView(target)
	a.syncNativeTableToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) syncNativeTableSelection(doc *nativeTableDoc) {
	if doc == nil {
		return
	}
	rows := doc.selectedRowIndices()
	cols := doc.selectedColumnIndices()
	doc.copied = false
	if len(rows) == 0 || len(cols) == 0 {
		doc.clearDetail()
		return
	}
	if len(rows) == 1 && len(cols) == 1 {
		a.setNativeTableSingleDetail(doc, rows[0], cols[0])
		return
	}
	doc.detailOpen = true
	doc.detailSummary = a.tf("preview.native_table_selection_summary", len(rows), len(cols))
	doc.detailRow = 0
	doc.detailColName = ""
	doc.detailValue = ""
}

func (a *App) nativeTableCopyLabel(doc *nativeTableDoc) string {
	if doc == nil {
		return a.t("preview.native_table_copy_cell")
	}
	rows := doc.selectedRowIndices()
	cols := doc.selectedColumnIndices()
	if len(rows)*len(cols) > 1 {
		return a.t("preview.native_table_copy_selection")
	}
	return a.t("preview.native_table_copy_cell")
}

func (a *App) nativeTableColumns(doc *nativeTableDoc) []ui.TableColumn {
	headers := doc.data.Headers
	cols := make([]ui.TableColumn, 0, len(headers)+1)
	cols = append(cols, ui.TableColumn{
		ID:        "#",
		Title:     "#",
		Width:     nativeTableRowHeaderWidth,
		RowHeader: true,
		Fixed:     true,
		Frozen:    true,
	})
	widths := doc.colWidths
	if len(widths) != len(headers) {
		widths = computeNativeTableColumnWidths(headers, doc.data.Rows)
		doc.colWidths = widths
	}
	for i, h := range headers {
		cols = append(cols, ui.TableColumn{
			ID:       nativeTableColumnID(i),
			Title:    h,
			Width:    widths[i],
			MinWidth: nativeTableResizeMinWidth,
			Sortable: true,
		})
	}
	return cols
}

func (a *App) viewPreviewNativeTable(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	if pt == nil {
		return
	}
	doc := pt.nativeTable
	if doc == nil {
		a.viewNativeTableSkeleton(c)
		return
	}
	if doc.loaded && doc.syncSortFromOrder() {
		doc.rebuildViewRows()
		doc.resetListState(true)
	}
	if doc.err != "" {
		a.viewNativeTableStateCard(c,
			a.t("preview.native_table_error_title"),
			a.tf("preview.native_load_failed", doc.err))
		return
	}
	if !doc.loaded {
		a.viewNativeTableSkeleton(c)
		return
	}
	headers := doc.data.Headers
	if len(headers) == 0 || (len(doc.data.Rows) == 0 && strings.TrimSpace(doc.filterQuery) == "") {
		a.viewNativeTableStateCard(c,
			a.t("preview.native_table_empty_title"),
			a.t("preview.native_table_empty_desc"))
		return
	}
	if len(doc.viewRows) == 0 {
		if strings.TrimSpace(doc.filterQuery) != "" {
			a.viewNativeTableStateCard(c,
				a.t("preview.native_table_no_match_title"),
				a.t("preview.native_table_no_match_desc"))
			return
		}
		a.viewNativeTableStateCard(c,
			a.t("preview.native_table_empty_title"),
			a.t("preview.native_table_empty_desc"))
		return
	}
	a.viewNativeTableContent(c, dirTab, pt, doc)
}

func (a *App) viewNativeTableContent(c *ui.Context, dirTab *Tab, pt *PreviewTab, doc *nativeTableDoc) {
	p := a.palette
	headers := doc.data.Headers
	root := ui.Column(c.Key(fmt.Sprintf("native-table-root:%d", pt.ID))).Fill().Clip()
	root.Children(func() {
		cols := a.nativeTableColumns(doc)
		tbl := ui.Table(c.Key(fmt.Sprintf("native-table:%d", pt.ID)), &doc.list, cols, len(doc.viewRows), func(row, col int) {
			if row < 0 || row >= len(doc.viewRows) {
				return
			}
			orig := doc.viewRows[row]
			if col == 0 {
				ui.Text(c, strconv.Itoa(orig+1)).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextMuted).SingleLine()
				return
			}
			dataCol := col - 1
			if dataCol < 0 || dataCol >= len(headers) {
				return
			}
			val := nativeTableCell(doc.data.Rows[orig], dataCol)
			txt := ui.Text(c, val).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine()
			if doc.list.CellSelected(row, col) && doc.list.Emphasized(c) {
				txt.TextColor(c.Theme().AccentText)
			}
			if utf8.RuneCountInString(val) > 16 {
				a.glassTooltip(c, txt, val)
			}
		}).Grow(1).FillWidth()
		if tbl.Changed() {
			a.syncNativeTableSelection(doc)
		}
		tbl = tbl.HandleInput(func(ev ui.InputEvent) bool {
			switch {
			case ev.Kind == ui.InputKeyDown && ev.Mods&(ui.Cmd|ui.Ctrl) != 0 && ev.Key == ui.KeyC:
				doc.copyRequested = true
				return true
			case ev.Kind == ui.InputCommand && strings.EqualFold(ev.Text, "copy"):
				doc.copyRequested = true
				return true
			}
			return false
		})
		_ = tbl
		if doc.copyRequested {
			doc.copyRequested = false
			if tsv := doc.selectionTSV(); tsv != "" {
				c.WriteClipboard(tsv)
				doc.copied = true
			}
		}
		if doc.data.Truncated {
			ui.Row(c.Key(fmt.Sprintf("native-table-trunc:%d", pt.ID))).FillWidth().Height(26).PaddingX(12).Gap(6).
				AlignItems(ui.Center).Background(p.BgSidebar).
				BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
				ui.Icon(c, theme.IconInfo).Size(12, 12).TextColor(p.TextMuted)
				ui.Text(c, a.tf("preview.native_table_truncated_hint", formatSize(doc.data.LoadedBytes), formatSize(doc.data.TotalSize))).
					FontSize(11).TextColor(p.TextMuted).SingleLine().Grow(1).MinWidth(0)
			})
		}
		if doc.detailOpen {
			a.viewNativeTableCellBar(c, pt, doc)
		}
		if dirTab != nil {
			ui.Box(c).FillWidth().Height(previewFABBottomClearance)
		}
	})
}

func (a *App) viewNativeTableCellBar(c *ui.Context, pt *PreviewTab, doc *nativeTableDoc) {
	p := a.palette
	bar := ui.Column(c.Key(fmt.Sprintf("native-table-detail:%d", pt.ID))).FillWidth().Shrink(0).
		Padding(8, 12, 8, 12).Gap(6).Background(p.BgSidebar).
		BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle)
	bar.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			label := doc.detailSummary
			if label == "" {
				label = a.tf("preview.native_table_cell_pos", doc.detailRow, doc.detailColName)
			}
			ui.Text(c, label).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).
				SingleLine().Grow(1).MinWidth(0)
			copyIcon := theme.IconCopy
			if doc.copied {
				copyIcon = theme.IconCheck
			}
			copyTip := a.nativeTableCopyLabel(doc)
			if a.previewToolIconButton(c, fmt.Sprintf("native-table-copy:%d", pt.ID), copyIcon, copyTip, false, false).Clicked() {
				if tsv := doc.selectionTSV(); tsv != "" {
					c.WriteClipboard(tsv)
					doc.copied = true
				}
			}
			if a.previewToolIconButton(c, fmt.Sprintf("native-table-detail-close:%d", pt.ID), theme.IconClose, a.t("preview.native_table_close"), false, false).Clicked() {
				doc.clearSelection()
			}
		})
		if doc.detailSummary == "" {
			ui.Scroll(c.Key(fmt.Sprintf("native-table-detail-scroll:%d", pt.ID))).FillWidth().MaxHeight(96).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					lines := strings.Split(doc.detailValue, "\n")
					for _, line := range lines {
						ui.Text(c, strings.ReplaceAll(line, "\t", "    ")).
							Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary)
					}
				})
			})
		}
	})
}

func (a *App) viewNativeTableSkeleton(c *ui.Context) {
	p := a.palette
	ui.Column(c.Key("native-table-skeleton")).Fill().Children(func() {
		ui.Row(c).FillWidth().Height(30).PaddingX(12).AlignItems(ui.Center).Gap(12).
			Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			a.skeletonBar(c, 4).WidthPercent(22).Height(10)
			a.skeletonBar(c, 4).WidthPercent(26).Height(10)
			a.skeletonBar(c, 4).WidthPercent(18).Height(10)
			a.skeletonBar(c, 4).WidthPercent(16).Height(10)
		})
		ui.Column(c).Grow(1).FillWidth().Clip().Children(func() {
			for i := 0; i < 10; i++ {
				ui.Row(c).FillWidth().Height(28).PaddingX(12).AlignItems(ui.Center).Gap(12).
					BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
					a.skeletonBar(c, 4).WidthPercent(20 + float32((i%3)*5)).Height(10)
					a.skeletonBar(c, 4).WidthPercent(26 + float32(((i+1)%3)*5)).Height(10)
					a.skeletonBar(c, 4).WidthPercent(16 + float32((i%2)*6)).Height(10)
					a.skeletonBar(c, 4).WidthPercent(12 + float32((i%3)*4)).Height(10)
				})
			}
		})
	})
}

func (a *App) viewNativeTableStateCard(c *ui.Context, title, desc string) {
	p := a.palette
	ui.Column(c).Fill().Padding(24, 24, previewFABBottomClearance, 24).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		card := ui.Column(c).MaxWidth(520).Padding(18, 20).Gap(8).Radius(12).
			Background(p.BgSidebar).Border(1, p.BorderSubtle).AlignItems(ui.Start)
		card.Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary)
			if desc != "" {
				ui.Text(c, desc).FontSize(12).TextColor(p.TextMuted)
			}
		})
	})
}

// handleNativeTableCopyShortcut copies the selected cell block as TSV when
// the focused native CSV/TSV preview pane handles Cmd/Ctrl+C, before the
// global file-copy shortcut sees the key.
func (a *App) handleNativeTableCopyShortcut(c *ui.Context) bool {
	if c == nil {
		return false
	}
	pt := a.focusedPreviewTab(c, nil)
	if pt == nil || pt.Plan.Kind != preview.KindNativeTable || pt.nativeTable == nil || pt.ShowInspector {
		return false
	}
	if !c.Shortcut(ui.Cmd, ui.KeyC) && !c.Shortcut(ui.Ctrl, ui.KeyC) {
		return false
	}
	doc := pt.nativeTable
	if tsv := doc.selectionTSV(); tsv != "" {
		c.WriteClipboard(tsv)
		doc.copied = true
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	return true
}

func (a *App) setNativeTableSingleDetail(doc *nativeTableDoc, viewRow, col int) {
	if doc == nil || viewRow < 0 || viewRow >= len(doc.viewRows) || col < 0 || col >= len(doc.data.Headers) {
		return
	}
	origIdx := doc.viewRows[viewRow]
	val := nativeTableCell(doc.data.Rows[origIdx], col)
	doc.detailOpen = true
	doc.detailSummary = ""
	doc.detailRow = origIdx + 1
	doc.detailColName = doc.data.Headers[col]
	doc.detailValue = val
	doc.copied = false
}

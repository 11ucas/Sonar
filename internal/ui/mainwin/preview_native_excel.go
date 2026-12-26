package mainwin

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// nativeExcelDoc is the in-memory state behind one native Excel preview tab.
// The workbook/view snapshots are immutable; filtering and sorting rebuild a
// new view asynchronously while the previous grid stays visible.
type nativeExcelDoc struct {
	hostID provider.HostID
	path   string
	name   string

	loading         bool
	loaded          bool
	loadErr         string
	needsConfirm    bool
	confirmedRemote bool
	confirmSize     int64

	workbook    *preview.ExcelWorkbook
	sheets      []preview.ExcelSheetMeta
	sheet       string
	workbookSeq uint64
	viewSeq     uint64

	view        *preview.ExcelSheetView
	viewLoading bool
	viewErr     string

	query        string
	queryTimer   *time.Timer
	sortCol      int
	sortAsc      bool
	freezeHeader bool

	scroll         ui.ScrollState
	widths         map[string][]float32
	colWidths      []float32
	colX           []float32
	mergeIdx       nativeExcelMergeIndex
	viewW, viewH   float32
	selection      nativeExcelSelection
	focusRequested bool
	resizing       bool
	resizeCol      int
	copyRequested  bool
	copyNotice     string
}

func (pt *PreviewTab) resetNativeExcel() {
	if pt == nil {
		return
	}
	if pt.nativeExcel != nil && pt.nativeExcel.queryTimer != nil {
		pt.nativeExcel.queryTimer.Stop()
		pt.nativeExcel.queryTimer = nil
	}
	pt.nativeExcel = nil
}

func (a *App) invalidateNativeExcel() {
	if a != nil && a.win != nil {
		a.win.Invalidate()
	}
}

// startNativeExcelLoad begins loading a native Excel workbook asynchronously
// (synchronously in headless/test mode) and installs its first sheet view.
func (a *App) startNativeExcelLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	pt.resetNativeExcel()
	name := ent.Name
	if name == "" {
		name = filepath.Base(pt.Path)
	}
	doc := &nativeExcelDoc{
		hostID:       ent.HostID,
		path:         pt.Path,
		name:         name,
		loading:      true,
		sortCol:      -1,
		sortAsc:      true,
		freezeHeader: true,
		widths:       map[string][]float32{},
	}
	pt.nativeExcel = doc
	a.requestNativeExcelWorkbookLoad(pt, ent, gen, doc, false)
}

func (a *App) requestNativeExcelWorkbookLoad(pt *PreviewTab, ent provider.Entry, gen uint64, doc *nativeExcelDoc, confirm bool) {
	if pt == nil || doc == nil || pt.nativeExcel != doc {
		return
	}
	if confirm {
		doc.confirmedRemote = true
	}
	allowConfirm := doc.confirmedRemote
	doc.workbookSeq++
	seq := doc.workbookSeq
	doc.loading = true
	doc.loaded = false
	doc.loadErr = ""
	doc.needsConfirm = false
	doc.workbook = nil
	doc.sheets = nil
	doc.view = nil
	doc.viewLoading = false
	doc.viewErr = ""
	a.syncNativeExcelToolbar(pt)
	a.invalidateNativeExcel()

	apply := func(wb *preview.ExcelWorkbook, err error) {
		a.applyNativeExcelWorkbook(pt, ent, gen, doc, seq, wb, err)
	}
	if a.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		wb, err := a.eng.Preview.OpenExcelWorkbook(ctx, ent, allowConfirm)
		cancel()
		apply(wb, err)
		return
	}
	hostEnt := ent
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		wb, err := a.eng.Preview.OpenExcelWorkbook(ctx, hostEnt, allowConfirm)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.LoadGen != gen || pt.nativeExcel != doc {
				return
			}
			apply(wb, err)
		})
	}()
}

func (a *App) applyNativeExcelWorkbook(pt *PreviewTab, ent provider.Entry, gen uint64, doc *nativeExcelDoc, seq uint64, wb *preview.ExcelWorkbook, err error) {
	if pt == nil || doc == nil || pt.nativeExcel != doc || pt.LoadGen != gen || doc.workbookSeq != seq {
		return
	}
	doc.loading = false
	if err != nil {
		if errors.Is(err, preview.ErrRemoteConfirmRequired) {
			doc.needsConfirm = true
			doc.confirmSize = ent.Size
			doc.loadErr = ""
		} else {
			doc.loadErr = err.Error()
		}
		doc.loaded = false
		doc.workbook = nil
		doc.sheets = nil
		doc.view = nil
		a.syncNativeExcelToolbar(pt)
		a.invalidateNativeExcel()
		return
	}
	doc.workbook = wb
	doc.sheets = wb.Sheets()
	doc.loaded = true
	doc.loadErr = ""
	doc.needsConfirm = false
	doc.viewErr = ""
	if len(doc.sheets) == 0 {
		doc.sheet = ""
		doc.view = nil
		doc.viewLoading = false
		a.syncNativeExcelToolbar(pt)
		a.invalidateNativeExcel()
		return
	}
	target := ""
	if doc.sheet != "" {
		for _, sh := range doc.sheets {
			if sh.Name == doc.sheet {
				target = sh.Name
				break
			}
		}
	}
	sheetChanged := target == "" || target != doc.sheet
	if target == "" {
		target = doc.sheets[0].Name
	}
	if sheetChanged {
		doc.selection = nativeExcelSelection{}
		doc.scroll = ui.ScrollState{}
		doc.copyNotice = ""
		doc.sortCol = -1
		doc.sortAsc = true
	}
	doc.sheet = target
	a.startNativeExcelViewLoad(pt, doc, sheetChanged)
}

func (a *App) startNativeExcelViewLoad(pt *PreviewTab, doc *nativeExcelDoc, sheetChanged bool) {
	if pt == nil || doc == nil || pt.nativeExcel != doc || doc.workbook == nil {
		return
	}
	doc.viewSeq++
	seq := doc.viewSeq
	doc.viewLoading = true
	doc.viewErr = ""
	wb := doc.workbook
	sheet := doc.sheet
	query := doc.query
	sortCol := doc.sortCol
	sortAsc := doc.sortAsc
	freeze := doc.freezeHeader
	apply := func(view *preview.ExcelSheetView, err error) {
		a.applyNativeExcelView(pt, doc, seq, sheetChanged, view, err)
	}
	if a.win == nil {
		view, err := wb.SheetView(sheet, query, sortCol, sortAsc, freeze)
		apply(view, err)
		return
	}
	go func() {
		view, err := wb.SheetView(sheet, query, sortCol, sortAsc, freeze)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.nativeExcel != doc {
				return
			}
			apply(view, err)
		})
	}()
}

func (a *App) applyNativeExcelView(pt *PreviewTab, doc *nativeExcelDoc, seq uint64, sheetChanged bool, view *preview.ExcelSheetView, err error) {
	if pt == nil || doc == nil || pt.nativeExcel != doc || doc.viewSeq != seq {
		return
	}
	doc.viewLoading = false
	if err != nil {
		doc.viewErr = err.Error()
		doc.view = nil
		a.syncNativeExcelToolbar(pt)
		a.invalidateNativeExcel()
		return
	}
	doc.viewErr = ""
	doc.view = view
	if view == nil {
		a.syncNativeExcelToolbar(pt)
		a.invalidateNativeExcel()
		return
	}
	if sheetChanged {
		doc.selection = nativeExcelSelection{}
		doc.scroll = ui.ScrollState{}
		doc.copyNotice = ""
	}
	doc.sheet = view.Sheet
	doc.mergeIdx = newNativeExcelMergeIndex(view.Merges, view.TotalRows, view.ColCount)
	if doc.widths == nil {
		doc.widths = map[string][]float32{}
	}
	widths, ok := doc.widths[doc.sheet]
	if !ok || len(widths) != view.ColCount {
		widths = nativeExcelInitialWidths(view)
		doc.widths[doc.sheet] = widths
	}
	doc.colWidths = widths
	doc.rebuildColumnPrefix()
	doc.clampNativeExcelSelection()
	doc.clampScrollToContent()
	a.syncNativeExcelToolbar(pt)
	a.invalidateNativeExcel()
}

func (doc *nativeExcelDoc) clampNativeExcelSelection() {
	if doc == nil || doc.view == nil || !doc.selection.Active {
		if doc != nil {
			doc.selection = nativeExcelSelection{}
		}
		return
	}
	if doc.view.TotalRows <= 0 || doc.view.ColCount <= 0 {
		doc.selection = nativeExcelSelection{}
		return
	}
	clampCell := func(c nativeExcelCell) nativeExcelCell {
		if c.row < 0 {
			c.row = 0
		}
		if c.row >= doc.view.TotalRows {
			c.row = doc.view.TotalRows - 1
		}
		if c.col < 0 {
			c.col = 0
		}
		if c.col >= doc.view.ColCount {
			c.col = doc.view.ColCount - 1
		}
		return doc.mergeIdx.topLeftFor(c.row, c.col)
	}
	doc.selection.Anchor = clampCell(doc.selection.Anchor)
	doc.selection.Focus = clampCell(doc.selection.Focus)
}

func (a *App) switchNativeExcelSheet(pt *PreviewTab, name string) {
	if pt == nil || pt.nativeExcel == nil {
		return
	}
	doc := pt.nativeExcel
	if doc.workbook == nil || name == "" || name == doc.sheet {
		return
	}
	if doc.queryTimer != nil {
		doc.queryTimer.Stop()
		doc.queryTimer = nil
	}
	doc.sheet = name
	doc.sortCol = -1
	doc.sortAsc = true
	doc.selection = nativeExcelSelection{}
	doc.scroll = ui.ScrollState{}
	doc.copyNotice = ""
	doc.view = nil
	doc.viewErr = ""
	doc.viewLoading = true
	a.syncNativeExcelToolbar(pt)
	a.invalidateNativeExcel()
	a.startNativeExcelViewLoad(pt, doc, true)
}

func (a *App) sortNativeExcelColumn(pt *PreviewTab, col int) {
	if pt == nil || pt.nativeExcel == nil {
		return
	}
	doc := pt.nativeExcel
	if doc.view == nil || col < 0 || col >= doc.view.ColCount {
		return
	}
	if doc.sortCol == col {
		doc.sortAsc = !doc.sortAsc
	} else {
		doc.sortCol = col
		doc.sortAsc = true
	}
	doc.selection = nativeExcelSelection{}
	doc.scroll.Y = 0
	doc.copyNotice = ""
	a.startNativeExcelViewLoad(pt, doc, false)
	a.syncNativeExcelToolbar(pt)
	a.invalidateNativeExcel()
}

func (a *App) setNativeExcelQuery(pt *PreviewTab, query string) {
	if pt == nil || pt.nativeExcel == nil {
		return
	}
	doc := pt.nativeExcel
	if doc.query == query {
		a.syncNativeExcelToolbar(pt)
		return
	}
	doc.query = query
	doc.selection = nativeExcelSelection{}
	doc.scroll.Y = 0
	doc.copyNotice = ""
	if doc.queryTimer != nil {
		doc.queryTimer.Stop()
		doc.queryTimer = nil
	}
	a.syncNativeExcelToolbar(pt)
	if a.win == nil {
		a.startNativeExcelViewLoad(pt, doc, false)
		a.invalidateNativeExcel()
		return
	}
	doc.viewLoading = true
	a.invalidateNativeExcel()
	doc.queryTimer = time.AfterFunc(150*time.Millisecond, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.nativeExcel != doc {
				return
			}
			doc.queryTimer = nil
			if doc.query != query {
				return
			}
			a.startNativeExcelViewLoad(pt, doc, false)
		})
	})
}

func (a *App) moveNativeExcelFilterMatch(pt *PreviewTab, delta int) {
	if pt == nil || pt.nativeExcel == nil {
		return
	}
	doc := pt.nativeExcel
	if doc.view == nil || strings.TrimSpace(doc.query) == "" {
		return
	}
	split := splitExcelFrozenRows(doc.view)
	start := split.BodyStartViewRow
	end := doc.view.TotalRows - 1
	if end < start {
		return
	}
	cur := start
	col := 0
	if doc.selection.Active {
		col = doc.selection.Focus.col
		cur = doc.selection.Focus.row
		if cur < start {
			cur = start
		}
		if cur > end {
			cur = end
		}
	} else if delta < 0 {
		cur = end + 1
	}
	target := cur + delta
	if target < start {
		target = start
	}
	if target > end {
		target = end
	}
	if col < 0 {
		col = 0
	}
	if col >= doc.view.ColCount {
		col = doc.view.ColCount - 1
	}
	cell := doc.mergeIdx.topLeftFor(target, col)
	a.setNativeExcelSelection(pt, doc, cell, cell, false)
	a.revealNativeExcelCell(doc, cell)
	a.invalidateNativeExcel()
}

func (a *App) nativeExcelToolbarSpec(pt *PreviewTab) preview.ToolbarSpec {
	doc := pt.nativeExcel
	spec := preview.ToolbarSpec{}
	if doc == nil {
		return spec
	}
	available := doc.loaded && doc.workbook != nil
	filterItem := preview.ToolbarItem{
		ID:          "filter",
		Kind:        "search",
		Icon:        "filter",
		Tooltip:     a.t("preview.excel_filter"),
		Placeholder: a.t("preview.excel_filter"),
		Disabled:    !available,
	}
	if available && doc.view != nil && strings.TrimSpace(doc.query) != "" {
		total, value := nativeExcelFilterMatchCounts(doc.view, doc.selection, doc.query)
		filterItem.Total = total
		filterItem.Value = value
	}
	spec.Primary = append(spec.Primary,
		filterItem,
		preview.ToolbarItem{
			ID:       "freeze",
			Kind:     "toggle",
			Icon:     "freeze",
			Tooltip:  a.t("preview.excel_freeze"),
			Active:   doc.freezeHeader,
			Disabled: !available,
		},
	)
	if available && doc.view != nil {
		if format := strings.ToUpper(doc.workbook.Format()); format != "" {
			spec.Meta = append(spec.Meta, format)
		}
		if doc.sheet != "" {
			spec.Meta = append(spec.Meta, doc.sheet)
		}
		spec.Meta = append(spec.Meta, fmt.Sprintf("%d %s", doc.view.TotalRows, a.t("preview.excel_rows")))
		spec.Meta = append(spec.Meta, fmt.Sprintf("%d %s", doc.view.ColCount, a.t("preview.excel_cols")))
		if doc.view.Truncated {
			spec.Meta = append(spec.Meta, a.t("preview.excel_truncated"))
		}
	} else if doc.loading {
		spec.Meta = append(spec.Meta, a.t("preview.excel_loading"))
	}
	return spec
}

func (a *App) syncNativeExcelToolbar(pt *PreviewTab) {
	if pt == nil || pt.Plan.Token == "" || pt.Plan.Kind != preview.KindNativeExcel {
		return
	}
	_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativeExcelToolbarSpec(pt))
}

func (a *App) dispatchNativeExcelToolbarAction(pt *PreviewTab, id string, event map[string]any) {
	if pt == nil || pt.nativeExcel == nil {
		return
	}
	doc := pt.nativeExcel
	eventType, _ := event["type"].(string)
	switch id {
	case "filter":
		switch eventType {
		case "query":
			q, _ := event["query"].(string)
			a.setNativeExcelQuery(pt, q)
		case "close":
			if doc.query != "" {
				a.setNativeExcelQuery(pt, "")
			} else {
				a.syncNativeExcelToolbar(pt)
			}
		case "next":
			a.moveNativeExcelFilterMatch(pt, 1)
		case "prev":
			a.moveNativeExcelFilterMatch(pt, -1)
		case "open":
			a.syncNativeExcelToolbar(pt)
		}
	case "freeze":
		if !doc.loaded || doc.workbook == nil {
			return
		}
		doc.freezeHeader = !doc.freezeHeader
		doc.selection = nativeExcelSelection{}
		doc.copyNotice = ""
		a.syncNativeExcelToolbar(pt)
		a.startNativeExcelViewLoad(pt, doc, false)
		a.invalidateNativeExcel()
	}
}

func (a *App) confirmNativeExcelRemoteDownload(pt *PreviewTab, doc *nativeExcelDoc) {
	if pt == nil || doc == nil || pt.nativeExcel != doc {
		return
	}
	a.requestNativeExcelWorkbookLoad(pt, pt.Plan.Entry, pt.LoadGen, doc, true)
}

func (a *App) retryNativeExcel(pt *PreviewTab, doc *nativeExcelDoc, workbook bool) {
	if pt == nil || doc == nil || pt.nativeExcel != doc {
		return
	}
	if workbook {
		a.requestNativeExcelWorkbookLoad(pt, pt.Plan.Entry, pt.LoadGen, doc, doc.confirmedRemote)
		return
	}
	doc.viewErr = ""
	a.startNativeExcelViewLoad(pt, doc, false)
	a.invalidateNativeExcel()
}

func (a *App) viewPreviewNativeExcel(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	doc := pt.nativeExcel
	if doc == nil {
		a.viewNativeExcelLoading(c, pt)
		return
	}
	if doc.needsConfirm {
		a.viewNativeExcelConfirm(c, pt, doc)
		return
	}
	if doc.loadErr != "" {
		a.viewNativeExcelErrorCard(c, pt, doc.loadErr, true)
		return
	}
	if doc.workbook == nil {
		a.viewNativeExcelLoading(c, pt)
		return
	}
	if len(doc.sheets) == 0 {
		a.viewNativeExcelEmptyCard(c, pt, a.t("preview.excel_empty"))
		return
	}
	if doc.view == nil {
		if doc.viewErr != "" {
			a.viewNativeExcelErrorCard(c, pt, doc.viewErr, false)
			return
		}
		a.viewNativeExcelLoading(c, pt)
		return
	}
	if doc.view.TotalRows == 0 || doc.view.ColCount == 0 {
		a.viewNativeExcelEmptySheet(c, pt, doc)
		return
	}
	a.viewNativeExcelGrid(c, pt, doc)
}

func (a *App) viewNativeExcelLoading(c *ui.Context, pt *PreviewTab) {
	p := a.palette
	ui.Column(c.Key(fmt.Sprintf("native-excel-skeleton:%d", pt.ID))).Fill().
		Padding(16, 16, previewFABBottomClearance, 16).Gap(8).Children(func() {
		ui.Text(c, a.t("preview.excel_loading")).FontSize(12).TextColor(p.TextMuted).SingleLine()
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			a.skeletonBar(c, 3).Width(38).Height(11)
			for i := 0; i < 4; i++ {
				a.skeletonBar(c, 3).Grow(1).Height(11)
			}
		})
		for i := 0; i < 9; i++ {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				a.skeletonBar(c, 3).Width(38).Height(10)
				a.skeletonBar(c, 3).Grow(1).Height(10)
				a.skeletonBar(c, 3).Grow(1).Height(10)
				a.skeletonBar(c, 3).Grow(1).Height(10)
			})
		}
	})
}

func (a *App) viewNativeExcelConfirm(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	p := a.palette
	ui.Column(c.Key(fmt.Sprintf("native-excel-confirm:%d", pt.ID))).Fill().
		Padding(24, 24, previewFABBottomClearance, 24).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Size(44, 44).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, theme.IconExtract).Size(22, 22).TextColor(p.TextSecondary)
		})
		ui.Text(c, a.t("archive.remote_confirm_title")).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
		ui.Text(c, a.tf("archive.remote_confirm_desc", formatSize(doc.confirmSize))).
			FontSize(12).TextColor(p.TextSecondary).TextAlign(ui.Center).MaxWidth(360)
		btn := ui.Box(c.Key(fmt.Sprintf("native-excel-confirm-btn:%d", pt.ID))).
			Padding(6, 12).Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("archive.remote_download_btn")).Children(func() {
			ui.Text(c, a.t("archive.remote_download_btn")).FontSize(12).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
		})
		if btn.Clicked() {
			a.confirmNativeExcelRemoteDownload(pt, doc)
		}
	})
}

func (a *App) viewNativeExcelErrorCard(c *ui.Context, pt *PreviewTab, detail string, workbook bool) {
	p := a.palette
	doc := pt.nativeExcel
	ui.Column(c.Key(fmt.Sprintf("native-excel-error:%d", pt.ID))).Fill().
		Padding(24, 24, previewFABBottomClearance, 24).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Size(44, 44).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, theme.IconWarning).Size(22, 22).TextColor(p.AccentWarning)
		})
		ui.Text(c, a.t("preview.excel_error_title")).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
		ui.Text(c, a.t("preview.excel_error_desc")).FontSize(12).TextColor(p.TextSecondary).TextAlign(ui.Center).MaxWidth(380)
		if detail != "" {
			ui.Box(c).MaxWidth(420).Padding(7, 9).Radius(6).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, detail).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted).MaxLines(4)
			})
		}
		retry := ui.Box(c.Key(fmt.Sprintf("native-excel-retry:%d", pt.ID))).
			Padding(6, 12).Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("preview.image_retry")).Children(func() {
			ui.Text(c, a.t("preview.image_retry")).FontSize(12).TextColor(p.TextPrimary)
		})
		if retry.Clicked() {
			a.retryNativeExcel(pt, doc, workbook)
		}
	})
}

func (a *App) viewNativeExcelEmptyCard(c *ui.Context, pt *PreviewTab, message string) {
	p := a.palette
	ui.Column(c.Key(fmt.Sprintf("native-excel-empty:%d", pt.ID))).Fill().
		Padding(24, 24, previewFABBottomClearance, 24).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Size(44, 44).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, theme.IconInfo).Size(22, 22).TextColor(p.TextMuted)
		})
		ui.Text(c, message).FontSize(12.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
	})
}

func (a *App) viewNativeExcelEmptySheet(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	p := a.palette
	ui.Column(c.Key(fmt.Sprintf("native-excel-empty-sheet:%d", pt.ID))).Fill().Children(func() {
		ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(44, 44).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconInfo).Size(22, 22).TextColor(p.TextMuted)
			})
			ui.Text(c, a.t("preview.excel_empty_sheet")).FontSize(12.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
		})
		a.viewNativeExcelSheetBar(c, pt, doc)
		ui.Box(c.Key(fmt.Sprintf("excel-empty-fab-clearance:%d", pt.ID))).FillWidth().Height(previewFABBottom + previewFABHeight).Shrink(0)
	})
}

func nativeExcelActiveCell(doc *nativeExcelDoc) (nativeExcelCell, string, bool) {
	if doc == nil || doc.view == nil || !doc.selection.Active {
		return nativeExcelCell{}, "", false
	}
	cell := doc.mergeIdx.topLeftFor(doc.selection.Focus.row, doc.selection.Focus.col)
	if cell.row < 0 || cell.row >= doc.view.TotalRows || cell.col < 0 || cell.col >= doc.view.ColCount {
		return nativeExcelCell{}, "", false
	}
	return cell, nativeExcelCellValue(doc.view, doc.mergeIdx, cell.row, cell.col), true
}

func (a *App) viewNativeExcelDetailBar(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	cell, value, ok := nativeExcelActiveCell(doc)
	if !ok {
		return
	}
	p := a.palette
	bar := ui.Row(c.Key(fmt.Sprintf("excel-detail:%d", pt.ID))).FillWidth().Shrink(0).
		Padding(6, 10, 6, 10).Gap(8).AlignItems(ui.Center).
		Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle)
	bar.Children(func() {
		ui.Box(c).Padding(2, 6).Radius(4).Background(p.BgCanvas).Border(1, p.BorderSubtle).Shrink(0).Children(func() {
			ui.Text(c, nativeExcelCellReference(doc.view, cell)).Font("DejaVu Sans Mono").FontSize(11).
				TextColor(p.TextSecondary).SingleLine()
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			display := value
			if display == "" {
				display = "—"
			}
			txt := ui.Text(c, display).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextPrimary).MaxLines(8)
			if value != "" {
				a.glassTooltip(c, txt, value)
			}
		})
		if doc.copyNotice != "" {
			ui.Text(c, doc.copyNotice).FontSize(11).TextColor(p.AccentInfo).SingleLine().Shrink(0)
		}
		copyBtn := a.previewToolIconButton(c, fmt.Sprintf("excel-copy-cell:%d", pt.ID), theme.IconCopy, a.t("preview.excel_copy_cell"), false, false)
		if copyBtn.Clicked() {
			c.WriteClipboard(value)
			doc.copyNotice = a.t("preview.excel_copied")
			doc.focusRequested = true
			a.invalidateNativeExcel()
		}
		closeBtn := a.previewToolIconButton(c, fmt.Sprintf("excel-close-cell:%d", pt.ID), theme.IconClose, a.t("preview.excel_close_detail"), false, false)
		if closeBtn.Clicked() {
			doc.selection = nativeExcelSelection{}
			doc.copyNotice = ""
			doc.focusRequested = true
			a.syncNativeExcelToolbar(pt)
			a.invalidateNativeExcel()
		}
	})
}

func (a *App) viewNativeExcelSheetBar(c *ui.Context, pt *PreviewTab, doc *nativeExcelDoc) {
	if doc == nil || len(doc.sheets) == 0 {
		return
	}
	p := a.palette
	bar := ui.Row(c.Key(fmt.Sprintf("excel-sheets:%d", pt.ID))).FillWidth().Height(30).Shrink(0).
		Padding(0, 8, 0, 8).Gap(4).AlignItems(ui.Center).
		Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle)
	bar.Children(func() {
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).FillHeight().Scrollbars(false).AlignItems(ui.Center).Gap(3).Children(func() {
			for _, sh := range doc.sheets {
				sh := sh
				label := fmt.Sprintf("%s (%d)", sh.Name, sh.RowCount)
				active := sh.Name == doc.sheet
				btn := ui.Row(c.Key(fmt.Sprintf("excel-sheet:%d:%s", pt.ID, sh.Name))).Height(22).Shrink(0).
					Padding(0, 9, 0, 9).Radius(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleButton)
				fg := p.TextSecondary
				bg := ui.Color{}
				border := ui.Color{}
				if active {
					fg = p.TextPrimary
					bg = p.BgCanvas
					border = p.BorderDefault
				} else if btn.Hovered() {
					fg = p.TextPrimary
					bg = p.BgHover
				}
				btn.Background(bg).Border(1, border)
				btn.Children(func() {
					t := ui.Text(c, label).FontSize(11.5).TextColor(fg).SingleLine()
					if active {
						t.FontWeight(500)
					}
				})
				if btn.Clicked() {
					a.switchNativeExcelSheet(pt, sh.Name)
				}
			}
		})
		if doc.view != nil && doc.view.Truncated {
			trunc := ui.Text(c, a.t("preview.excel_truncated")).FontSize(10.5).TextColor(p.TextMuted).SingleLine().Shrink(0)
			a.glassTooltip(c, trunc, a.t("preview.excel_truncated"))
		}
	})
}

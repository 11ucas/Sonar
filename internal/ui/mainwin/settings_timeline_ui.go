package mainwin

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	timelineTypeColWidth   float32 = 60
	timelineSourceColWidth float32 = 72
	timelineTimeColWidth   float32 = 46
	timelineStatusColWidth float32 = 82
	timelineCellGap        float32 = 8
	timelineDrawerWidth    float32 = 480
)

type timelineDrawerState struct {
	rec       store.OperationRecord
	batchRows []store.OperationRecord
	batchErr  string
}

type timelineRecordMeta struct {
	SrcPath      string `json:"src_path,omitempty"`
	DstPath      string `json:"dst_path,omitempty"`
	TrashedPath  string `json:"trashed_path,omitempty"`
	BackupPath   string `json:"backup_path,omitempty"`
	SourceHostID string `json:"source_host_id,omitempty"`
	DestHostID   string `json:"dest_host_id,omitempty"`
	DestDir      string `json:"dest_dir,omitempty"`
	Direction    string `json:"direction,omitempty"`
	Items        []struct {
		SourcePath string `json:"source_path,omitempty"`
		DestPath   string `json:"dest_path,omitempty"`
		RelPath    string `json:"rel_path,omitempty"`
	} `json:"items,omitempty"`
}

type timelineRoute struct {
	srcHost string
	srcPath string
	dstHost string
	dstPath string
}

func (r timelineRoute) empty() bool {
	return strings.TrimSpace(r.srcPath) == "" && strings.TrimSpace(r.dstPath) == ""
}

func (a *App) cacheTimelineDrawer() {
	if a == nil || a.timelineSelected == nil {
		return
	}
	a.timelineDrawer = &timelineDrawerState{
		rec:       *a.timelineSelected,
		batchRows: append([]store.OperationRecord(nil), a.timelineBatchRows...),
		batchErr:  a.timelineBatchErr,
	}
}

func parseTimelineRecordMeta(raw string) timelineRecordMeta {
	var meta timelineRecordMeta
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return meta
	}
	_ = json.Unmarshal([]byte(raw), &meta)
	return meta
}

func timelineBaseName(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	trimmed := strings.TrimRight(p, "/\\")
	if trimmed == "" {
		return p
	}
	if i := strings.LastIndexAny(trimmed, "/\\"); i >= 0 {
		if i == len(trimmed)-1 {
			return trimmed
		}
		return trimmed[i+1:]
	}
	return trimmed
}

func timelineRecordDisplayTitle(rec store.OperationRecord) string {
	if p := strings.TrimSpace(rec.Path); p != "" {
		if name := timelineBaseName(p); name != "" {
			return name
		}
	}
	if s := strings.TrimSpace(rec.ParamsSummary); s != "" {
		return truncateTimelineText(s, 46)
	}
	if b := strings.TrimSpace(rec.BatchID); b != "" {
		return b
	}
	return fmt.Sprintf("#%d", rec.ID)
}

func (a *App) timelineRecordRoute(rec store.OperationRecord) timelineRoute {
	meta := parseTimelineRecordMeta(rec.MetaJSON)
	action := strings.ToLower(strings.TrimSpace(rec.Action))
	route := timelineRoute{
		srcPath: strings.TrimSpace(meta.SrcPath),
		dstPath: strings.TrimSpace(meta.DstPath),
	}
	recHost := strings.TrimSpace(rec.HostID)
	switch action {
	case fileops.OperationActionTrash:
		if route.srcPath == "" {
			route.srcPath = strings.TrimSpace(rec.Path)
		}
		if route.dstPath == "" {
			route.dstPath = strings.TrimSpace(meta.TrashedPath)
		}
	case fileops.OperationActionDeletePermanent:
		if route.srcPath == "" {
			route.srcPath = strings.TrimSpace(rec.Path)
		}
		route.dstPath = ""
	case fileops.OperationActionMkdir, fileops.OperationActionCreateFile:
		route.srcPath = ""
		if route.dstPath == "" {
			route.dstPath = strings.TrimSpace(rec.Path)
		}
	case oplog.ActionTransfer:
		if len(meta.Items) == 1 {
			item := meta.Items[0]
			if route.srcPath == "" {
				route.srcPath = strings.TrimSpace(item.SourcePath)
			}
			if route.dstPath == "" {
				route.dstPath = strings.TrimSpace(item.DestPath)
			}
		}
		if route.dstPath == "" {
			route.dstPath = strings.TrimSpace(meta.DestDir)
		}
		if route.dstPath == "" {
			route.dstPath = strings.TrimSpace(rec.Path)
		}
	case oplog.ActionRollback:
		if route.srcPath == "" && route.dstPath == "" {
			route.srcPath = strings.TrimSpace(rec.Path)
		}
	default:
		if route.dstPath == "" && route.srcPath == "" {
			route.dstPath = strings.TrimSpace(rec.Path)
		} else if route.dstPath == "" && route.srcPath != strings.TrimSpace(rec.Path) {
			route.dstPath = strings.TrimSpace(rec.Path)
		}
	}
	route.srcHost = strings.TrimSpace(meta.SourceHostID)
	if route.srcHost == "" {
		route.srcHost = recHost
	}
	route.dstHost = strings.TrimSpace(meta.DestHostID)
	if route.dstHost == "" {
		route.dstHost = recHost
	}
	return route
}

func (a *App) timelineRecordPathSummary(rec store.OperationRecord) string {
	route := a.timelineRecordRoute(rec)
	src := strings.TrimSpace(route.srcPath)
	dst := strings.TrimSpace(route.dstPath)
	if src != "" && dst != "" {
		return a.compactLocalPath(src) + " → " + a.compactLocalPath(dst)
	}
	if src != "" {
		return a.compactLocalPath(src)
	}
	if dst != "" {
		return a.compactLocalPath(dst)
	}
	if rec.Path != "" {
		return a.compactLocalPath(rec.Path)
	}
	if s := strings.TrimSpace(rec.ParamsSummary); s != "" {
		return s
	}
	return a.t("timeline.detail_none")
}

func timelineBatchCounts(rows []store.OperationRecord) map[string]int {
	counts := map[string]int{}
	for _, rec := range rows {
		if id := strings.TrimSpace(rec.BatchID); id != "" {
			counts[id]++
		}
	}
	return counts
}

func timelineResultColor(p theme.Palette, result string) ui.Color {
	switch strings.ToLower(strings.TrimSpace(result)) {
	case oplog.ResultSuccess:
		return p.AccentSuccess
	case oplog.ResultFailed:
		return p.AccentDanger
	case oplog.ResultSkipped:
		return p.AccentWarning
	default:
		return p.TextMuted
	}
}

func (a *App) timelineResultDisplay(rec store.OperationRecord) string {
	if label := a.timelineResultLabel(rec.Result); label != "" {
		return label
	}
	return a.t("timeline.detail_none")
}

func (a *App) viewSettingsTimeline(c *ui.Context) {
	p := a.palette
	if !a.timelineLoaded && a.timelineErr == "" {
		a.RefreshOperationTimeline()
	}
	ui.Column(c.Key("timeline-page")).Fill().Children(func() {
		ui.Row(c.Key("timeline-toolbar")).FillWidth().Padding(4, 28, 10, 28).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.tf("timeline.count", a.timelineTotal)).FontSize(12).TextColor(p.TextMuted).SingleLine()
			ui.Spacer(c)
			prevQuery := a.timelineFilter.Query
			a.glassSearchField(c, "timeline-search", &a.timelineFilter.Query,
				a.t("timeline.search_placeholder"), a.t("timeline.search_placeholder")).Width(230)
			if a.timelineFilter.Query != prevQuery {
				a.SetOperationTimelineSearch(a.timelineFilter.Query)
			}
			refresh := a.glassIconButton(c, "timeline-refresh", a.t("timeline.refresh"), theme.IconRefresh, 32)
			if refresh.Clicked() {
				a.RefreshOperationTimeline()
			}
		})
		ui.Scroll(c.Key("timeline-scroll")).TrackScroll(&a.timelineScroll).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(0, 28, 22, 28).Gap(12).Children(func() {
				a.viewTimelineFilters(c)
				if a.timelineFeedback != "" {
					a.viewTimelineFeedback(c)
				}
				if a.timelineErr != "" {
					a.viewTimelineLazyError(c)
				} else {
					a.viewTimelineTable(c)
				}
			})
		})
		if a.timelineErr == "" && a.timelineTotal > 0 && a.timelinePageCount() > 1 {
			ui.Column(c.Key("timeline-pagination-bar")).FillWidth().Shrink(0).
				BorderWidth(1, 0, 0, 0).BorderColor(p.SettingsCardBorder).
				Padding(8, 28, 10, 28).Children(func() {
				a.viewTimelinePagination(c)
			})
		}
	})
}

func (a *App) viewTimelineFilters(c *ui.Context) {
	ui.Row(c.Key("timeline-filters")).FillWidth().Wrap().Gap(10).AlignItems(ui.End).Children(func() {
		a.viewTimelineFilterSelect(c, "action", a.t("timeline.filter_action"), a.timelineFilter.Action, a.timelineActionOptions(), 132)
		a.viewTimelineFilterSelect(c, "source", a.t("timeline.filter_source"), a.timelineFilter.Source, a.timelineSourceOptions(), 120)
		a.viewTimelineFilterSelect(c, "host", a.t("timeline.filter_host"), a.timelineFilter.HostID, a.timelineHostOptions(), 132)
		a.viewTimelineFilterSelect(c, "result", a.t("timeline.filter_result"), a.timelineFilter.Result, a.timelineResultOptions(), 108)
		if a.timelineHasAnyFilter() {
			clearBtn := a.glassButton(c, "timeline-clear-filters", a.t("timeline.clear_filters"), glassControlNeutral, nil, true)
			if clearBtn.Clicked() {
				a.ClearOperationTimelineFilters()
			}
		}
	})
}

func (a *App) viewTimelineFilterSelect(c *ui.Context, key, label, current string, options []timelineSelectOption, width float32) {
	p := a.palette
	if a.timelineSelectOpen == nil {
		a.timelineSelectOpen = map[string]*bool{}
	}
	openPtr := a.timelineSelectOpen[key]
	if openPtr == nil {
		openPtr = new(bool)
		a.timelineSelectOpen[key] = openPtr
	}
	opts := make([]lg.SelectOption, 0, len(options)+1)
	found := false
	for _, opt := range options {
		opts = append(opts, lg.SelectOption{Value: opt.Value, Label: opt.Label})
		if opt.Value == current {
			found = true
		}
	}
	if !found && current != "" {
		opts = append(opts, lg.SelectOption{Value: current, Label: current})
	}
	val := current
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.TextMuted)
		a.glassSelect(c, "timeline-filter:"+key, &val, opts, width, label, nil, func(open bool) {
			*openPtr = open
		})
	})
	if val == current {
		return
	}
	switch key {
	case "host":
		a.SetOperationTimelineFilter(val, a.timelineFilter.Source, a.timelineFilter.Action, a.timelineFilter.Result)
	case "source":
		a.SetOperationTimelineFilter(a.timelineFilter.HostID, val, a.timelineFilter.Action, a.timelineFilter.Result)
	case "action":
		a.SetOperationTimelineFilter(a.timelineFilter.HostID, a.timelineFilter.Source, val, a.timelineFilter.Result)
	case "result":
		a.SetOperationTimelineFilter(a.timelineFilter.HostID, a.timelineFilter.Source, a.timelineFilter.Action, val)
	}
}

func (a *App) viewTimelineFeedback(c *ui.Context) {
	p := a.palette
	border := p.AccentSuccess.Alpha(0.45)
	textColor := p.TextPrimary
	icon := theme.IconCheck
	iconColor := p.AccentSuccess
	if a.timelineFeedbackErr {
		border = p.AccentDanger.Alpha(0.45)
		textColor = p.AccentDanger
		icon = theme.IconWarning
		iconColor = p.AccentDanger
	}
	ui.Row(c.Key("timeline-feedback")).FillWidth().Padding(10, 12).Radius(10).Background(p.SettingsCard).
		Border(1, border).AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(iconColor)
		ui.Text(c, a.timelineFeedback).FontSize(12).TextColor(textColor).Grow(1)
	})
}

func (a *App) viewTimelineLazyError(c *ui.Context) {
	p := a.palette
	ui.Row(c.Key("timeline-error")).FillWidth().Padding(10, 12).Radius(10).Background(p.SettingsCard).
		Border(1, p.AccentDanger.Alpha(0.45)).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, theme.IconWarning).Size(14, 14).TextColor(p.AccentDanger)
		ui.Text(c, a.tf("timeline.load_error", a.timelineErr)).FontSize(12).TextColor(p.AccentDanger).Grow(1)
		retryBtn := a.glassButton(c, "timeline-error-retry", a.t("timeline.retry_load"), glassControlNeutral, nil, true)
		if retryBtn.Clicked() {
			a.RefreshOperationTimeline()
		}
	})
}

func (a *App) viewTimelineTable(c *ui.Context) {
	p := a.palette
	card := a.settingsCardKeyed(c, "timeline-table").Clip()
	card.Children(func() {
		ui.Row(c.Key("timeline-table-header")).FillWidth().Padding(9, 16).AlignItems(ui.Center).Gap(timelineCellGap).Children(func() {
			ui.Text(c, a.t("timeline.col_object")).FontSize(11).FontWeight(500).TextColor(p.TextMuted).Grow(1).MinWidth(0).SingleLine()
			ui.Text(c, a.t("timeline.col_type")).Width(timelineTypeColWidth).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			ui.Text(c, a.t("timeline.col_source")).Width(timelineSourceColWidth).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			ui.Text(c, a.t("timeline.col_time")).Width(timelineTimeColWidth).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			ui.Text(c, a.t("timeline.col_status")).Width(timelineStatusColWidth).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})
		a.settingsCardDivider(c)
		if len(a.timelineRows) == 0 {
			a.viewTimelineEmpty(c)
			return
		}
		batchCounts := timelineBatchCounts(a.timelineRows)
		now := time.Now()
		groups := groupTimelineByDay(a.timelineRows, now, a.t("timeline.day_today"), a.t("timeline.day_yesterday"))
		for gi, group := range groups {
			group := group
			if gi > 0 {
				a.settingsCardDivider(c)
			}
			ui.Row(c.Key("timeline-day:"+group.Key)).FillWidth().Padding(7, 16).Background(p.SettingsPage).
				AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, group.Label).FontSize(11.5).FontWeight(600).TextColor(p.TextMuted)
				ui.Text(c, strconv.Itoa(len(group.Records))).FontSize(11).TextColor(p.TextMuted)
			})
			a.settingsCardDivider(c)
			for ri, rec := range group.Records {
				rec := rec
				a.viewTimelineTableRow(c, rec, batchCounts[rec.BatchID])
				if ri < len(group.Records)-1 || gi < len(groups)-1 {
					a.settingsCardDivider(c)
				}
			}
		}
	})
}

func timelinePaginationItems(current, total int) []int {
	if total <= 0 {
		return nil
	}
	if total <= 7 {
		items := make([]int, 0, total)
		for i := 1; i <= total; i++ {
			items = append(items, i)
		}
		return items
	}
	shown := map[int]bool{1: true, total: true, current: true}
	if current > 1 {
		shown[current-1] = true
	}
	if current < total {
		shown[current+1] = true
	}
	pages := make([]int, 0, len(shown))
	for page := range shown {
		pages = append(pages, page)
	}
	sort.Ints(pages)
	items := make([]int, 0, len(pages)+2)
	for i, page := range pages {
		if i > 0 && page-pages[i-1] > 1 {
			items = append(items, 0)
		}
		items = append(items, page)
	}
	return items
}

func (a *App) viewTimelinePagination(c *ui.Context) {
	p := a.palette
	current := a.timelinePage
	if current < 1 {
		current = 1
	}
	totalPages := a.timelinePageCount()
	from := (current-1)*timelinePageSize + 1
	if from > a.timelineTotal {
		from = a.timelineTotal
	}
	to := current * timelinePageSize
	if to > a.timelineTotal {
		to = a.timelineTotal
	}
	ui.Row(c.Key("timeline-pagination")).FillWidth().Padding(0, 16, 0, 16).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, a.tf("timeline.page_summary", from, to, a.timelineTotal)).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
		ui.Spacer(c)
		prev := a.glassIconButton(c, "timeline-page-prev", a.t("timeline.page_prev"), theme.IconChevronLeft, 28).Disabled(current <= 1)
		if prev.Clicked() {
			a.SetOperationTimelinePage(current - 1)
		}
		for _, item := range timelinePaginationItems(current, totalPages) {
			if item == 0 {
				ui.Box(c).Width(16).Height(28).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, "…").FontSize(12).TextColor(p.TextMuted)
				})
				continue
			}
			page := item
			active := page == current
			btn := ui.Box(c.Key(fmt.Sprintf("timeline-page:%d", page))).Size(28, 28).Radius(7).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.tf("timeline.page_label", page))
			if active {
				btn.Background(p.BgActive)
			} else if btn.Hovered() {
				btn.Background(p.SettingsCardHover)
			}
			btn.Children(func() {
				weight := 500
				color := p.TextSecondary
				if active {
					weight = 600
					color = p.TextPrimary
				}
				ui.Text(c, strconv.Itoa(page)).FontSize(12).FontWeight(weight).TextColor(color).SingleLine()
			})
			if btn.Clicked() && !active {
				a.SetOperationTimelinePage(page)
			}
		}
		next := a.glassIconButton(c, "timeline-page-next", a.t("timeline.page_next"), theme.IconChevronRight, 28).Disabled(current >= totalPages)
		if next.Clicked() {
			a.SetOperationTimelinePage(current + 1)
		}
	})
}

func (a *App) viewTimelineEmpty(c *ui.Context) {
	p := a.palette
	filtered := a.timelineHasAnyFilter()
	titleKey := "timeline.empty_title"
	descKey := "timeline.empty_desc"
	if filtered {
		titleKey = "timeline.empty_filtered_title"
		descKey = "timeline.empty_filtered_desc"
	}
	ui.Column(c.Key("timeline-empty")).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(34, 20).Children(func() {
		ui.Box(c).Size(42, 42).Radius(12).Background(p.SettingsPage).Border(1, p.SettingsCardBorder).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, theme.IconClock).Size(20, 20).TextColor(p.TextMuted)
		})
		ui.Text(c, a.t(titleKey)).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.t(descKey)).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
		if filtered {
			clearBtn := a.glassButton(c, "timeline-empty-clear", a.t("timeline.clear_filters"), glassControlNeutral, nil, true)
			if clearBtn.Clicked() {
				a.ClearOperationTimelineFilters()
			}
		}
	})
}

func timelineActionIcon(action string) *ui.SVG {
	switch action {
	case fileops.OperationActionMove, fileops.OperationActionRename:
		return theme.IconEdit
	case fileops.OperationActionCopy:
		return theme.IconCopy
	case fileops.OperationActionTrash, fileops.OperationActionDeletePermanent:
		return theme.IconTrash
	case fileops.OperationActionMkdir:
		return theme.IconFolderPlus
	case fileops.OperationActionCreateFile:
		return theme.IconFilePlus
	case fileops.OperationActionOverwrite:
		return theme.IconSave
	case oplog.ActionTransfer:
		return theme.IconArrowUpDown
	case oplog.ActionRollback:
		return theme.IconUndo
	default:
		return theme.IconClock
	}
}

func (a *App) timelineActionTint(rec store.OperationRecord) ui.Color {
	p := a.palette
	if strings.EqualFold(rec.Result, oplog.ResultFailed) {
		return p.AccentDanger
	}
	if rec.Undoable && rec.UndoState == oplog.StateAvailable {
		return p.TechBlue
	}
	return p.TextSecondary
}

func (a *App) viewTimelineTableRow(c *ui.Context, rec store.OperationRecord, batchCount int) {
	p := a.palette
	actionLabel := a.timelineActionLabel(rec.Action)
	title := timelineRecordDisplayTitle(rec)
	row := ui.Row(c.Key(fmt.Sprintf("timeline-row:%d", rec.ID))).FillWidth().Padding(10, 16).Gap(timelineCellGap).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).
		Role(ui.RoleListItem).Label(a.tf("timeline.row_label", actionLabel, title))
	if row.Hovered() {
		row.Background(p.SettingsCardHover)
	}
	undoClicked := false
	row.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(28, 28).Radius(8).Background(p.SettingsPage).Border(1, p.SettingsCardBorder).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, timelineActionIcon(rec.Action)).Size(15, 15).TextColor(a.timelineActionTint(rec))
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
					if batchCount > 1 {
						ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Shrink(0).Children(func() {
							ui.Text(c, fmt.Sprintf("×%d", batchCount)).FontSize(9.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
						})
					}
				})
				ui.Text(c, a.timelineRecordPathSummary(rec)).FontSize(11.5).TextColor(p.TextMuted).
					SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			})
		})
		ui.Text(c, actionLabel).Width(timelineTypeColWidth).FontSize(12).FontWeight(500).TextColor(p.TextSecondary).
			SingleLine().TruncateMiddle()
		sourceText := a.timelineHostLabel(rec.HostID)
		if strings.TrimSpace(sourceText) == "" {
			sourceText = a.timelineRecordSourceLabel(rec)
		}
		ui.Text(c, sourceText).Width(timelineSourceColWidth).FontSize(11.5).TextColor(p.TextMuted).
			SingleLine().TruncateMiddle()
		timeText := a.t("timeline.detail_none")
		if !rec.Timestamp.IsZero() {
			timeText = rec.Timestamp.Local().Format("15:04")
		}
		ui.Text(c, timeText).Width(timelineTimeColWidth).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted).SingleLine()
		ui.Box(c.Key(fmt.Sprintf("timeline-status:%d", rec.ID))).Width(timelineStatusColWidth).AlignItems(ui.Center).Children(func() {
			if row.Hovered() {
				if allowed, _, retry := a.timelineCanUndo(rec); allowed {
					label := a.t("timeline.undo")
					if retry {
						label = a.t("timeline.retry_short")
					}
					undoBtn := a.glassButton(c, fmt.Sprintf("timeline-row-undo:%d", rec.ID), label, glassControlNeutral, theme.IconUndo, true)
					if undoBtn.Clicked() {
						undoClicked = true
						a.RequestTimelineUndo(rec.ID)
					}
					return
				}
			}
			resultColor := timelineResultColor(p, rec.Result)
			ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Box(c).Size(6, 6).Radius(99).Background(resultColor)
				ui.Text(c, a.timelineResultDisplay(rec)).FontSize(11.5).FontWeight(500).TextColor(resultColor).SingleLine()
			})
		})
	})
	if !undoClicked && row.Clicked() {
		if !a.SelectOperationTimeline(rec.ID) {
			a.setTimelineFeedback(a.t("timeline.unavailable"), true)
		}
	}
}

func (a *App) viewTimelineDetailField(c *ui.Context, label, value string) {
	p := a.palette
	if strings.TrimSpace(value) == "" {
		value = a.t("timeline.detail_none")
	}
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
		ui.Text(c, label).Width(88).FontSize(11.5).TextColor(p.TextMuted).Shrink(0)
		ui.Text(c, value).FontSize(11.5).TextColor(p.TextPrimary).Grow(1).MinWidth(0).Selectable()
	})
}

// viewTimelineDrawerOverlay renders the operation drawer over the whole
// settings content area (menu + detail) while the app sidebar stays fixed.
// progress drives both the right-to-left slide and backdrop fade so opening
// and closing share one reversible animation.
func (a *App) viewTimelineDrawerOverlay(c *ui.Context, progress float32, interactive bool) {
	state := a.timelineDrawer
	if state == nil {
		return
	}
	rec := state.rec
	p := a.palette
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	// The scrim and drawer both span the whole content area from the very top
	// edge of the content pane down, so there is no uncovered strip above it.
	layer := ui.Box(c.Key("timeline-drawer-layer")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(30).Clip()
	if !interactive {
		layer.IgnoreInput(true)
	}
	layer.Children(func() {
		backdropMax := float32(0.40)
		if !p.Dark {
			backdropMax = 0.28
		}
		backdrop := ui.Box(c.Key("timeline-drawer-backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, backdropMax*progress))
		if interactive && backdrop.Clicked() {
			a.clearTimelineSelection()
		}
		shadowMax := float32(0.46)
		if !p.Dark {
			shadowMax = 0.22
		}
		panel := ui.Column(c.Key("timeline-drawer-panel")).Absolute().Top(0).Right(0).Bottom(0).
			Width(timelineDrawerWidth).MaxWidthPercent(92).Background(p.SettingsCard).
			BorderWidth(0, 0, 0, 1).BorderColor(p.SettingsCardBorder).
			Shadow(-18, 0, 40, 0, ui.RGBA(0, 0, 0, shadowMax*progress)).
			Role(ui.RoleDialog).Label(a.t("timeline.detail_title"))
		if progress < 1 {
			panel.TranslatePercent((1-progress)*100, 0)
		}
		// Absorb pointer clicks inside the drawer so empty space does not fall
		// through to the closing backdrop.
		_ = panel.Clicked()
		panel.Children(func() {
			ui.Column(c).Fill().Children(func() {
				a.viewTimelineDrawerHeader(c, rec)
				a.settingsCardDivider(c)
				ui.Scroll(c.Key("timeline-drawer-scroll")).Grow(1).FillWidth().Children(func() {
					ui.Column(c).FillWidth().Padding(16, 18).Gap(14).Children(func() {
						if route := a.timelineRecordRoute(rec); !route.empty() {
							a.viewTimelineRouteCard(c, route)
						}
						a.viewTimelineSummaryCards(c, rec)
						a.viewTimelineReasonCard(c, rec)
						if strings.TrimSpace(rec.BatchID) != "" {
							a.viewTimelineDrawerBatch(c, rec, state)
						}
						a.viewTimelineTechnicalDetails(c, rec)
					})
				})
				a.viewTimelineDrawerFooter(c, rec, state)
			})
		})
	})
}

func (a *App) viewTimelineDrawerHeader(c *ui.Context, rec store.OperationRecord) {
	p := a.palette
	title := timelineRecordDisplayTitle(rec)
	timeText := a.t("timeline.detail_none")
	if !rec.Timestamp.IsZero() {
		timeText = rec.Timestamp.Local().Format("2006-01-02 15:04:05")
	}
	ui.Row(c.Key("timeline-drawer-header")).FillWidth().Padding(16, 18).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(p.SettingsPage).Border(1, p.SettingsCardBorder).
			AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, timelineActionIcon(rec.Action)).Size(17, 17).TextColor(a.timelineActionTint(rec))
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			titleText := ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
			a.glassTooltip(c, titleText, title)
			ui.Text(c, a.timelineActionLabel(rec.Action)+" · "+timeText).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		})
		closeBtn := a.glassIconButton(c, "timeline-detail-close", a.t("timeline.detail_close"), theme.IconClose, 28)
		if closeBtn.Clicked() {
			a.clearTimelineSelection()
		}
	})
}

func (a *App) viewTimelineRouteCard(c *ui.Context, route timelineRoute) {
	p := a.palette
	card := ui.Column(c.Key("timeline-route-card")).FillWidth().Padding(13, 14).Radius(10).
		Background(p.SettingsPage).Border(1, p.SettingsCardBorder).Gap(8)
	card.Children(func() {
		if strings.TrimSpace(route.srcPath) != "" {
			a.viewTimelineRouteEndpoint(c, a.t("timeline.detail_route_source"), route.srcHost, route.srcPath, p.TextMuted)
		}
		if strings.TrimSpace(route.srcPath) != "" && strings.TrimSpace(route.dstPath) != "" {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Width(7).Shrink(0)
				ui.Icon(c, theme.IconChevronDown).Size(13, 13).TextColor(p.TextMuted).Shrink(0)
				ui.Box(c).Grow(1).Height(1).Background(p.SettingsCardBorder)
			})
		}
		if strings.TrimSpace(route.dstPath) != "" {
			label := a.t("timeline.detail_route_target")
			if strings.TrimSpace(route.srcPath) == "" {
				label = a.t("timeline.detail_route_location")
			}
			a.viewTimelineRouteEndpoint(c, label, route.dstHost, route.dstPath, p.AccentInfo)
		}
	})
}

func (a *App) viewTimelineRouteEndpoint(c *ui.Context, label, hostID, path string, dotColor ui.Color) {
	p := a.palette
	hostLabel := ""
	if strings.TrimSpace(hostID) != "" {
		hostLabel = a.timelineHostLabel(hostID)
	}
	heading := label
	if hostLabel != "" {
		heading += " · " + hostLabel
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Size(6, 6).Radius(99).Background(dotColor).Shrink(0)
			ui.Text(c, heading).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
		})
		ui.Text(c, a.compactLocalPath(path)).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextPrimary).Selectable()
	})
}

func (a *App) viewTimelineSummaryCards(c *ui.Context, rec store.OperationRecord) {
	p := a.palette
	resultColor := timelineResultColor(p, rec.Result)
	stateLabel, stateColor := a.timelineUndoStateLabel(rec)
	sourceLabel := a.timelineRecordSourceLabel(rec)
	hostLabel := a.timelineHostLabel(rec.HostID)
	ui.Row(c.Key("timeline-summary-cards")).FillWidth().AlignItems(ui.Stretch).Gap(10).Children(func() {
		resultCard := ui.Column(c.Key("timeline-result-card")).Grow(1).MinWidth(0).Padding(11, 13).Radius(10).
			Background(p.SettingsPage).Border(1, p.SettingsCardBorder).Gap(5)
		resultCard.Children(func() {
			ui.Text(c, a.t("timeline.detail_result_card")).FontSize(11).TextColor(p.TextMuted)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Size(6, 6).Radius(99).Background(resultColor)
				ui.Text(c, a.timelineResultDisplay(rec)).FontSize(13).FontWeight(500).TextColor(resultColor).SingleLine()
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
				ui.Text(c, a.t("timeline.detail_undo_state")).FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
				ui.Text(c, stateLabel).FontSize(10.5).FontWeight(500).TextColor(stateColor).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			})
		})
		sourceCard := ui.Column(c.Key("timeline-source-card")).Grow(1).MinWidth(0).Padding(11, 13).Radius(10).
			Background(p.SettingsPage).Border(1, p.SettingsCardBorder).Gap(5)
		sourceCard.Children(func() {
			ui.Text(c, a.t("timeline.detail_source_card")).FontSize(11).TextColor(p.TextMuted)
			ui.Text(c, sourceLabel).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
			ui.Text(c, hostLabel).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		})
	})
}

func (a *App) viewTimelineReasonCard(c *ui.Context, rec store.OperationRecord) {
	p := a.palette
	reason := strings.TrimSpace(rec.Reason)
	allowed, undoReason, _ := a.timelineCanUndo(rec)
	if reason == "" && !allowed {
		reason = strings.TrimSpace(undoReason)
	}
	if reason == "" {
		return
	}
	color := p.TextSecondary
	if strings.EqualFold(rec.Result, oplog.ResultFailed) || rec.UndoState == oplog.StateRollbackFailed {
		color = p.AccentDanger
	}
	card := ui.Column(c.Key("timeline-reason-card")).FillWidth().Padding(10, 12).Radius(10).
		Background(p.SettingsPage).Border(1, p.SettingsCardBorder).Gap(3)
	card.Children(func() {
		ui.Text(c, a.t("timeline.detail_reason")).FontSize(11).TextColor(p.TextMuted)
		ui.Text(c, reason).FontSize(12).TextColor(color)
	})
}

func (a *App) viewTimelineDrawerBatch(c *ui.Context, rec store.OperationRecord, state *timelineDrawerState) {
	p := a.palette
	batchRows := state.batchRows
	batchErr := state.batchErr
	ui.Column(c.Key("timeline-batch-section")).FillWidth().Gap(7).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, a.t("timeline.batch_title")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			if len(batchRows) > 0 {
				ui.Text(c, a.tf("timeline.detail_batch_count", len(batchRows))).FontSize(11).TextColor(p.TextMuted)
			}
		})
		if batchErr != "" {
			ui.Text(c, batchErr).FontSize(11.5).TextColor(p.AccentDanger)
		}
		if len(batchRows) == 0 && batchErr == "" {
			return
		}
		card := ui.Column(c.Key("timeline-batch-card")).FillWidth().Radius(10).
			Background(p.SettingsPage).Border(1, p.SettingsCardBorder).Clip()
		card.Children(func() {
			for i, item := range batchRows {
				item := item
				if i > 0 {
					a.settingsCardDivider(c)
				}
				current := item.ID == rec.ID
				itemTitle := timelineRecordDisplayTitle(item)
				row := ui.Row(c.Key(fmt.Sprintf("timeline-batch-row:%d", item.ID))).FillWidth().Padding(9, 11).
					AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer).
					Role(ui.RoleListItem).Label(a.tf("timeline.batch_item_label", itemTitle))
				if current {
					row.Background(p.SettingsCardHover)
				} else if row.Hovered() {
					row.Background(p.SettingsCard)
				}
				row.Children(func() {
					dotColor := p.TextMuted
					if current {
						dotColor = p.AccentInfo
					}
					ui.Box(c).Size(6, 6).Radius(99).Background(dotColor).Shrink(0)
					titleText := ui.Text(c, itemTitle).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
					a.glassTooltip(c, titleText, timelineRecordTitle(item))
					stateLabel, stateColor := a.timelineUndoStateLabel(item)
					ui.Text(c, stateLabel).FontSize(11).FontWeight(500).TextColor(stateColor).SingleLine().Shrink(0)
				})
				if row.Clicked() {
					_ = a.SelectOperationTimeline(item.ID)
				}
			}
		})
	})
}

func (a *App) viewTimelineTechnicalDetails(c *ui.Context, rec store.OperationRecord) {
	p := a.palette
	card := ui.Column(c.Key("timeline-technical-card")).FillWidth().Radius(10).
		Background(p.SettingsPage).Border(1, p.SettingsCardBorder).Clip()
	card.Children(func() {
		toggle := ui.Row(c.Key("timeline-tech-toggle")).FillWidth().Padding(11, 12).AlignItems(ui.Center).Gap(8).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("timeline.detail_technical"))
		if toggle.Hovered() {
			toggle.Background(p.SettingsCard)
		}
		toggle.Children(func() {
			ui.Text(c, a.t("timeline.detail_technical")).FontSize(12).TextColor(p.TextSecondary).Grow(1).SingleLine().TruncateMiddle()
			icon := theme.IconChevronRight
			if a.timelineTechOpen {
				icon = theme.IconChevronDown
			}
			ui.Icon(c, icon).Size(14, 14).TextColor(p.TextMuted).Shrink(0)
		})
		if toggle.Clicked() {
			a.timelineTechOpen = !a.timelineTechOpen
		}
		if a.timelineTechOpen {
			a.settingsCardDivider(c)
			ui.Column(c).FillWidth().Padding(11, 13).Gap(8).Children(func() {
				a.viewTimelineDetailField(c, a.t("timeline.detail_action"), a.timelineActionLabel(rec.Action))
				a.viewTimelineDetailField(c, a.t("timeline.detail_source"), a.timelineRecordSourceLabel(rec))
				a.viewTimelineDetailField(c, a.t("timeline.detail_host"), a.timelineHostLabel(rec.HostID))
				timeText := a.t("timeline.detail_none")
				if !rec.Timestamp.IsZero() {
					timeText = rec.Timestamp.Local().Format("2006-01-02 15:04:05")
				}
				a.viewTimelineDetailField(c, a.t("timeline.detail_time"), timeText)
				a.viewTimelineDetailField(c, a.t("timeline.detail_summary"), rec.ParamsSummary)
				a.viewTimelineDetailField(c, a.t("timeline.detail_path"), rec.Path)
				a.viewTimelineDetailField(c, a.t("timeline.detail_batch"), rec.BatchID)
				if meta := timelineMetaSummary(rec.MetaJSON); meta != "" {
					a.viewTimelineDetailField(c, a.t("timeline.detail_meta"), meta)
				}
				if rec.UndoOf > 0 {
					a.viewTimelineDetailField(c, a.t("timeline.detail_rollback"), a.tf("timeline.detail_rollback_of", rec.UndoOf))
				}
			})
		}
	})
}

func (a *App) viewTimelineDrawerFooter(c *ui.Context, rec store.OperationRecord, state *timelineDrawerState) {
	p := a.palette
	allowed, _, retry := a.timelineCanUndo(rec)
	batchState := timelineBatchState{Reason: a.t("timeline.reason_batch_none")}
	if strings.TrimSpace(rec.BatchID) != "" {
		batchState = a.timelineBatchUndoState(state.batchRows)
	}
	ui.Column(c.Key("timeline-drawer-footer")).FillWidth().Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(p.SettingsCardBorder).Padding(12, 18).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			undoLabel := a.t("timeline.undo")
			if retry {
				undoLabel = a.t("timeline.retry_undo")
			}
			undoBtn := a.glassButton(c, fmt.Sprintf("timeline-undo:%d", rec.ID), undoLabel, glassControlAccent, theme.IconUndo, false).
				Disabled(!allowed).Grow(1)
			if undoBtn.Clicked() {
				a.RequestTimelineUndo(rec.ID)
			}
			if strings.TrimSpace(rec.BatchID) != "" {
				batchLabel := a.t("timeline.undo_batch")
				if batchState.Retry {
					batchLabel = a.t("timeline.retry_batch")
				}
				batchBtn := a.glassButton(c, "timeline-undo-batch:"+rec.BatchID, batchLabel, glassControlNeutral, theme.IconUndo, false).
					Disabled(batchState.Eligible == 0).Grow(1)
				if batchBtn.Clicked() {
					a.RequestTimelineBatchUndo(rec.BatchID)
				}
			}
		})
	})
}

package mainwin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

const (
	timelinePageSize = 50

	timelineSourceLocal    = "local"
	timelineSourceSSH      = "ssh"
	timelineSourceTransfer = "transfer"
	timelineSourceSync     = "sync"
	timelineSourceExec     = "exec"
	timelineSourceMCP      = "mcp"
)

type timelineFilterState struct {
	HostID string
	Source string
	Action string
	Result string
	Query  string
}

type timelineSelectOption struct {
	Value string
	Label string
}

type timelineDayGroup struct {
	Key     string
	Label   string
	Records []store.OperationRecord
}

type timelineBatchState struct {
	Eligible int
	Retry    bool
	Reason   string
}

func normalizeTimelineSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case timelineSourceLocal:
		return timelineSourceLocal
	case timelineSourceSSH:
		return timelineSourceSSH
	case timelineSourceTransfer:
		return timelineSourceTransfer
	case timelineSourceSync:
		return timelineSourceSync
	case timelineSourceExec:
		return timelineSourceExec
	case timelineSourceMCP:
		return timelineSourceMCP
	default:
		return ""
	}
}

func timelineIsLocalHost(hostID string) bool {
	hostID = strings.TrimSpace(hostID)
	return hostID == "" || hostID == string(provider.LocalHostID)
}

func timelineStoreFilter(f timelineFilterState, limit, offset int) store.OperationFilter {
	source := ""
	host := strings.TrimSpace(f.HostID)
	excludeHost := ""
	switch f.Source {
	case timelineSourceLocal, timelineSourceSSH:
		source = store.OperationSourceFileops
		if f.Source == timelineSourceLocal && host == "" {
			host = string(provider.LocalHostID)
		}
		if f.Source == timelineSourceSSH && host == "" {
			excludeHost = string(provider.LocalHostID)
		}
	case timelineSourceTransfer:
		source = store.OperationSourceTransfer
	case timelineSourceSync:
		source = store.OperationSourceSync
	case timelineSourceExec:
		source = store.OperationSourceExec
	case timelineSourceMCP:
		source = store.OperationSourceMCP
	}
	return store.OperationFilter{
		Source:        source,
		HostID:        host,
		ExcludeHostID: excludeHost,
		Action:        strings.TrimSpace(f.Action),
		Result:        strings.ToLower(strings.TrimSpace(f.Result)),
		Query:         strings.TrimSpace(f.Query),
		Limit:         limit,
		Offset:        offset,
	}
}

func timelineMatchesFilter(rec store.OperationRecord, f timelineFilterState) bool {
	switch f.Source {
	case "":
	case timelineSourceLocal:
		if rec.Source != store.OperationSourceFileops || !timelineIsLocalHost(rec.HostID) {
			return false
		}
	case timelineSourceSSH:
		if rec.Source != store.OperationSourceFileops || timelineIsLocalHost(rec.HostID) {
			return false
		}
	default:
		if rec.Source != f.Source {
			return false
		}
	}
	if f.HostID != "" && rec.HostID != f.HostID {
		if !(f.HostID == string(provider.LocalHostID) && timelineIsLocalHost(rec.HostID)) {
			return false
		}
	}
	if f.Action != "" && rec.Action != f.Action {
		return false
	}
	if f.Result != "" && strings.ToLower(rec.Result) != strings.ToLower(f.Result) {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		if !strings.Contains(strings.ToLower(rec.Path), q) &&
			!strings.Contains(strings.ToLower(rec.ParamsSummary), q) {
			return false
		}
	}
	return true
}

func timelineDayLabel(day, now time.Time, todayLabel, yesterdayLabel string) string {
	loc := now.Location()
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if dayStart.Equal(today) {
		return todayLabel
	}
	if dayStart.Equal(today.AddDate(0, 0, -1)) {
		return yesterdayLabel
	}
	return dayStart.Format("2006-01-02")
}

func groupTimelineByDay(records []store.OperationRecord, now time.Time, todayLabel, yesterdayLabel string) []timelineDayGroup {
	if len(records) == 0 {
		return nil
	}
	now = now.Local()
	groups := make([]timelineDayGroup, 0, 4)
	index := map[string]int{}
	for _, rec := range records {
		ts := rec.Timestamp.Local()
		key := ts.Format("2006-01-02")
		if i, ok := index[key]; ok {
			groups[i].Records = append(groups[i].Records, rec)
			continue
		}
		index[key] = len(groups)
		groups = append(groups, timelineDayGroup{
			Key:     key,
			Label:   timelineDayLabel(ts, now, todayLabel, yesterdayLabel),
			Records: []store.OperationRecord{rec},
		})
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Key > groups[j].Key })
	return groups
}

func timelineRecordTitle(rec store.OperationRecord) string {
	if s := strings.TrimSpace(rec.ParamsSummary); s != "" {
		return s
	}
	if s := strings.TrimSpace(rec.Path); s != "" {
		return s
	}
	if s := strings.TrimSpace(rec.BatchID); s != "" {
		return s
	}
	return fmt.Sprintf("#%d", rec.ID)
}

func truncateTimelineText(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-1]) + "…"
}

func timelineMetaSummary(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return ""
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return truncateTimelineText(raw, 360)
	}
	if len(meta) == 0 {
		return ""
	}
	keys := make([]string, 0, len(meta))
	for k := range meta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	formatValue := func(v any) string {
		switch x := v.(type) {
		case string:
			return x
		case float64:
			return strconv.FormatFloat(x, 'f', -1, 64)
		case bool:
			return strconv.FormatBool(x)
		case nil:
			return ""
		case []any:
			parts := make([]string, 0, len(x))
			for _, item := range x {
				if s, ok := item.(string); ok {
					parts = append(parts, s)
				} else if b, err := json.Marshal(item); err == nil {
					parts = append(parts, string(b))
				}
			}
			return strings.Join(parts, ", ")
		default:
			if b, err := json.Marshal(x); err == nil {
				return string(b)
			}
			return fmt.Sprint(x)
		}
	}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		val := truncateTimelineText(formatValue(meta[k]), 120)
		parts = append(parts, fmt.Sprintf("%s: %s", k, val))
	}
	return truncateTimelineText(strings.Join(parts, " · "), 420)
}

func (a *App) timelineActionLabel(action string) string {
	key := "timeline.action_" + strings.ToLower(strings.TrimSpace(action))
	if text := a.t(key); text != key {
		return text
	}
	if strings.TrimSpace(action) == "" {
		return a.t("timeline.detail_none")
	}
	return action
}

func (a *App) timelineResultLabel(result string) string {
	switch strings.ToLower(strings.TrimSpace(result)) {
	case "":
		return ""
	case oplog.ResultSuccess:
		return a.t("timeline.result_success")
	case oplog.ResultFailed:
		return a.t("timeline.result_failed")
	case oplog.ResultSkipped:
		return a.t("timeline.result_skipped")
	default:
		return result
	}
}

func (a *App) timelineSourceLabel(source string) string {
	switch normalizeTimelineSource(source) {
	case timelineSourceLocal:
		return a.t("timeline.source_local")
	case timelineSourceSSH:
		return a.t("timeline.source_ssh")
	case timelineSourceTransfer:
		return a.t("timeline.source_transfer")
	case timelineSourceSync:
		return a.t("timeline.source_sync")
	case timelineSourceExec:
		return a.t("timeline.source_exec")
	case timelineSourceMCP:
		return a.t("timeline.source_mcp")
	default:
		if text := a.t("timeline.source_" + strings.ToLower(strings.TrimSpace(source))); text != "timeline.source_"+strings.ToLower(strings.TrimSpace(source)) {
			return text
		}
		if strings.TrimSpace(source) == "" {
			return a.t("timeline.detail_none")
		}
		return source
	}
}

func (a *App) timelineRecordSourceLabel(rec store.OperationRecord) string {
	if rec.Source == store.OperationSourceFileops {
		if timelineIsLocalHost(rec.HostID) {
			return a.t("timeline.source_local")
		}
		return a.t("timeline.source_ssh")
	}
	return a.timelineSourceLabel(rec.Source)
}

func (a *App) timelineHostLabel(hostID string) string {
	hostID = strings.TrimSpace(hostID)
	if timelineIsLocalHost(hostID) {
		return a.t("timeline.host_local")
	}
	for _, d := range a.timelineHosts {
		if string(d.ID) == hostID && strings.TrimSpace(d.Name) != "" {
			return d.Name
		}
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(provider.HostID(hostID)); ok && strings.TrimSpace(p.DisplayName()) != "" {
			return p.DisplayName()
		}
	}
	return hostID
}

func (a *App) refreshTimelineHosts() {
	if a == nil || a.eng == nil {
		a.timelineHostsLoaded = true
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	devices, err := a.eng.ListHostDevices(ctx)
	if err == nil {
		a.timelineHosts = devices
	}
	a.timelineHostsLoaded = true
}

func (a *App) timelineHostOptions() []timelineSelectOption {
	opts := []timelineSelectOption{{Value: "", Label: a.t("timeline.filter_all")}}
	seen := map[string]bool{}
	add := func(hostID string) {
		hostID = strings.TrimSpace(hostID)
		if hostID == "" || seen[hostID] {
			return
		}
		seen[hostID] = true
		opts = append(opts, timelineSelectOption{Value: hostID, Label: a.timelineHostLabel(hostID)})
	}
	add(string(provider.LocalHostID))
	for _, d := range a.timelineHosts {
		add(string(d.ID))
	}
	for _, rec := range a.timelineRows {
		add(rec.HostID)
	}
	add(a.timelineFilter.HostID)
	return opts
}

func (a *App) timelineActionOptions() []timelineSelectOption {
	opts := []timelineSelectOption{{Value: "", Label: a.t("timeline.filter_all")}}
	seen := map[string]bool{}
	add := func(action string) {
		action = strings.TrimSpace(action)
		if action == "" || seen[action] {
			return
		}
		seen[action] = true
		opts = append(opts, timelineSelectOption{Value: action, Label: a.timelineActionLabel(action)})
	}
	for _, action := range []string{
		fileops.OperationActionMove,
		fileops.OperationActionRename,
		fileops.OperationActionCopy,
		fileops.OperationActionOverwrite,
		fileops.OperationActionTrash,
		fileops.OperationActionMkdir,
		fileops.OperationActionCreateFile,
		fileops.OperationActionDeletePermanent,
		oplog.ActionTransfer,
		oplog.ActionRollback,
	} {
		add(action)
	}
	for _, rec := range a.timelineRows {
		add(rec.Action)
	}
	add(a.timelineFilter.Action)
	return opts
}

func (a *App) timelineSourceOptions() []timelineSelectOption {
	values := []string{"", timelineSourceLocal, timelineSourceSSH, timelineSourceTransfer, timelineSourceSync, timelineSourceExec, timelineSourceMCP}
	opts := make([]timelineSelectOption, 0, len(values))
	for _, v := range values {
		label := a.t("timeline.filter_all")
		if v != "" {
			label = a.timelineSourceLabel(v)
		}
		opts = append(opts, timelineSelectOption{Value: v, Label: label})
	}
	return opts
}

func (a *App) timelineResultOptions() []timelineSelectOption {
	values := []struct {
		value string
		key   string
	}{
		{"", "timeline.filter_all"},
		{oplog.ResultSuccess, "timeline.result_success"},
		{oplog.ResultFailed, "timeline.result_failed"},
		{oplog.ResultSkipped, "timeline.result_skipped"},
	}
	opts := make([]timelineSelectOption, 0, len(values))
	for _, v := range values {
		opts = append(opts, timelineSelectOption{Value: v.value, Label: a.t(v.key)})
	}
	return opts
}

func (a *App) timelineHasAnyFilter() bool {
	return a.timelineFilter.HostID != "" || a.timelineFilter.Source != "" ||
		a.timelineFilter.Action != "" || a.timelineFilter.Result != "" ||
		strings.TrimSpace(a.timelineFilter.Query) != ""
}

func (a *App) timelineFilterCount() int {
	n := 0
	if a.timelineFilter.HostID != "" {
		n++
	}
	if a.timelineFilter.Source != "" {
		n++
	}
	if a.timelineFilter.Action != "" {
		n++
	}
	if a.timelineFilter.Result != "" {
		n++
	}
	if strings.TrimSpace(a.timelineFilter.Query) != "" {
		n++
	}
	return n
}

// ---- App-level timeline loading / rollback helpers ----

func (a *App) enterOperationTimeline() {
	if a == nil {
		return
	}
	a.clearTimelineSelection()
	a.timelineDrawer = nil
	a.timelineFeedback = ""
	a.timelineFeedbackErr = false
	a.timelineSelectOpen = map[string]*bool{}
	a.timelinePage = 1
	a.timelineScroll.Y = 0
	a.RefreshOperationTimeline()
}

// OpenOperationTimeline opens Settings on the Operation History page and loads it lazily.
func (a *App) OpenOperationTimeline() {
	if a == nil {
		return
	}
	a.OpenSettingsModal(SettingsTabTimeline)
}

// RefreshOperationTimeline reloads the current page and refreshes the selected drawer record.
func (a *App) RefreshOperationTimeline() {
	if a == nil {
		return
	}
	if !a.timelineHostsLoaded {
		a.refreshTimelineHosts()
	}
	page := a.timelinePage
	if page < 1 {
		page = 1
	}
	a.loadTimelinePage(page)
	if a.timelineSelectedID != 0 {
		if !a.selectTimelineRecord(a.timelineSelectedID) {
			a.clearTimelineSelection()
		}
	}
}

func (a *App) timelinePageCount() int {
	pages := (a.timelineTotal + timelinePageSize - 1) / timelinePageSize
	if pages < 1 {
		return 1
	}
	return pages
}

func (a *App) loadTimelinePage(page int) {
	if a == nil {
		return
	}
	a.timelineLoaded = true
	if page < 1 {
		page = 1
	}
	if a.eng == nil {
		a.timelineRows = nil
		a.timelineTotal = 0
		a.timelinePage = 1
		a.timelineErr = a.t("timeline.unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	baseFilter := timelineStoreFilter(a.timelineFilter, 0, 0)
	total, err := a.eng.CountOperationLogs(ctx, baseFilter)
	if err != nil {
		a.timelineErr = err.Error()
		return
	}
	totalPages := (total + timelinePageSize - 1) / timelinePageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	filter := timelineStoreFilter(a.timelineFilter, timelinePageSize, (page-1)*timelinePageSize)
	records, err := a.eng.ListOperationLogs(ctx, filter)
	if err != nil {
		a.timelineErr = err.Error()
		return
	}
	matched := make([]store.OperationRecord, 0, len(records))
	for _, rec := range records {
		if timelineMatchesFilter(rec, a.timelineFilter) {
			matched = append(matched, rec)
		}
	}
	a.timelineRows = matched
	a.timelineTotal = total
	a.timelinePage = page
	a.timelineErr = ""
}

// SetOperationTimelinePage jumps to a 1-based page of matching records.
// It returns false when the requested page is already showing.
func (a *App) SetOperationTimelinePage(page int) bool {
	if a == nil {
		return false
	}
	pages := a.timelinePageCount()
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	if page == a.timelinePage && a.timelineLoaded {
		return false
	}
	a.clearTimelineSelection()
	a.timelineScroll.Y = 0
	a.loadTimelinePage(page)
	return true
}

// OperationTimelineRecords returns the currently loaded timeline rows.
func (a *App) OperationTimelineRecords() []store.OperationRecord {
	if a == nil {
		return nil
	}
	return append([]store.OperationRecord(nil), a.timelineRows...)
}

// OperationTimelineLoaded reports whether the timeline page has been entered.
func (a *App) OperationTimelineLoaded() bool {
	return a != nil && a.timelineLoaded
}

// SetOperationTimelineFilter updates filters and reloads when the page is already loaded.
func (a *App) SetOperationTimelineFilter(hostID, source, action, result string) {
	if a == nil {
		return
	}
	a.timelineFilter = timelineFilterState{
		HostID: strings.TrimSpace(hostID),
		Source: normalizeTimelineSource(source),
		Action: strings.TrimSpace(action),
		Result: strings.ToLower(strings.TrimSpace(result)),
		Query:  a.timelineFilter.Query,
	}
	a.clearTimelineSelection()
	a.timelineScroll.Y = 0
	if a.timelineLoaded {
		a.loadTimelinePage(1)
	}
}

// SetOperationTimelineSearch updates the filename/path search query while
// preserving the structured filters and reloads when the page is loaded.
func (a *App) SetOperationTimelineSearch(query string) {
	if a == nil {
		return
	}
	a.timelineFilter.Query = query
	a.clearTimelineSelection()
	a.timelineScroll.Y = 0
	if a.timelineLoaded {
		a.loadTimelinePage(1)
	}
}

// ClearOperationTimelineFilters resets all filters and search, then reloads.
func (a *App) ClearOperationTimelineFilters() {
	if a == nil {
		return
	}
	a.timelineFilter = timelineFilterState{}
	a.clearTimelineSelection()
	a.timelineScroll.Y = 0
	if a.timelineLoaded {
		a.loadTimelinePage(1)
	}
}

// SelectOperationTimeline selects one operation for the detail pane and loads its batch.
func (a *App) SelectOperationTimeline(id int64) bool {
	if a == nil || id <= 0 {
		return false
	}
	if !a.selectTimelineRecord(id) {
		a.clearTimelineSelection()
		return false
	}
	return true
}

func (a *App) selectTimelineRecord(id int64) bool {
	if a == nil || id <= 0 {
		return false
	}
	if a.eng == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rec, ok, err := a.eng.GetOperationLog(ctx, id)
	if err != nil || !ok {
		return false
	}
	a.timelineSelectedID = rec.ID
	copyRec := rec
	a.timelineSelected = &copyRec
	a.timelineTechOpen = false
	a.timelineBatchRows = nil
	a.timelineBatchErr = ""
	if strings.TrimSpace(rec.BatchID) != "" {
		rows, berr := a.eng.ListOperationBatch(ctx, rec.BatchID)
		if berr != nil {
			a.timelineBatchErr = berr.Error()
		} else {
			a.timelineBatchRows = rows
		}
	}
	return true
}

// ClearOperationTimelineSelection closes the detail pane.
func (a *App) ClearOperationTimelineSelection() {
	if a == nil {
		return
	}
	a.clearTimelineSelection()
}

func (a *App) clearTimelineSelection() {
	a.timelineSelectedID = 0
	a.timelineSelected = nil
	a.timelineTechOpen = false
	a.timelineBatchRows = nil
	a.timelineBatchErr = ""
}

func (a *App) setTimelineFeedback(message string, danger bool) {
	if a == nil {
		return
	}
	a.timelineFeedback = strings.TrimSpace(message)
	a.timelineFeedbackErr = danger
	if a.timelineFeedback != "" {
		a.statusNote = a.timelineFeedback
	}
}

func (a *App) timelineCanUndo(rec store.OperationRecord) (bool, string, bool) {
	if rec.Action == oplog.ActionRollback {
		return false, a.t("timeline.reason_rollback_record"), false
	}
	if rec.UndoState == oplog.StateUndone {
		return false, a.t("timeline.reason_already_undone"), false
	}
	if rec.Result != "" && strings.ToLower(strings.TrimSpace(rec.Result)) != oplog.ResultSuccess {
		reason := strings.TrimSpace(rec.Reason)
		if reason == "" {
			reason = a.t("timeline.reason_operation_failed")
		}
		return false, reason, false
	}
	if rec.UndoState == oplog.StateRollbackFailed && rec.Undoable {
		return true, "", true
	}
	if !rec.Undoable || rec.UndoState == oplog.StateUnreversible {
		reason := strings.TrimSpace(rec.Reason)
		if reason == "" {
			reason = a.t("timeline.reason_not_undoable")
		}
		return false, reason, false
	}
	return true, "", false
}

func (a *App) timelineBatchUndoState(records []store.OperationRecord) timelineBatchState {
	var state timelineBatchState
	if len(records) == 0 {
		state.Reason = a.t("timeline.reason_batch_none")
		return state
	}
	firstReason := ""
	hasAvailable := false
	hasFailed := false
	for _, rec := range records {
		if rec.Action == oplog.ActionRollback {
			continue
		}
		ok, reason, retry := a.timelineCanUndo(rec)
		if ok {
			state.Eligible++
			if retry {
				hasFailed = true
			} else {
				hasAvailable = true
			}
			continue
		}
		if firstReason == "" && reason != "" {
			firstReason = reason
		}
	}
	if state.Eligible == 0 {
		if firstReason != "" {
			state.Reason = firstReason
		} else {
			state.Reason = a.t("timeline.reason_batch_none")
		}
		return state
	}
	state.Retry = hasFailed && !hasAvailable
	return state
}

func (a *App) timelineUndoStateLabel(rec store.OperationRecord) (string, ui.Color) {
	p := a.palette
	switch rec.UndoState {
	case oplog.StateAvailable:
		return a.t("timeline.undo_state_available"), p.TechBlue
	case oplog.StateUndone:
		return a.t("timeline.undo_state_undone"), p.TextMuted
	case oplog.StateUnreversible:
		return a.t("timeline.undo_state_unreversible"), p.TextMuted
	case oplog.StateRollbackFailed:
		return a.t("timeline.undo_state_rollback_failed"), p.AccentDanger
	default:
		if rec.Undoable {
			return a.t("timeline.undo_state_available"), p.TechBlue
		}
		return a.t("timeline.undo_state_unreversible"), p.TextMuted
	}
}

func (a *App) timelineFindRecord(id int64) (store.OperationRecord, bool) {
	if a == nil || id <= 0 {
		return store.OperationRecord{}, false
	}
	if a.timelineSelected != nil && a.timelineSelected.ID == id {
		return *a.timelineSelected, true
	}
	for _, rec := range a.timelineRows {
		if rec.ID == id {
			return rec, true
		}
	}
	if a.eng == nil {
		return store.OperationRecord{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rec, ok, err := a.eng.GetOperationLog(ctx, id)
	if err != nil || !ok {
		return store.OperationRecord{}, false
	}
	return rec, true
}

// RequestTimelineUndo queues the confirmation dialog for undoing one operation.
func (a *App) RequestTimelineUndo(id int64) {
	if a == nil {
		return
	}
	rec, ok := a.timelineFindRecord(id)
	if !ok {
		a.setTimelineFeedback(a.t("timeline.unavailable"), true)
		return
	}
	allowed, reason, retry := a.timelineCanUndo(rec)
	if !allowed {
		a.setTimelineFeedback(reason, true)
		return
	}
	titleKey := "timeline.undo_confirm_title"
	if retry {
		titleKey = "timeline.retry_confirm_title"
	}
	title := timelineRecordTitle(rec)
	fields := []confirmField{
		{Label: a.t("timeline.detail_action"), Value: a.timelineActionLabel(rec.Action)},
		{Label: a.t("timeline.detail_path"), Value: rec.Path},
	}
	if rec.BatchID != "" {
		fields = append(fields, confirmField{Label: a.t("timeline.detail_batch"), Value: rec.BatchID})
	}
	if rec.Reason != "" {
		fields = append(fields, confirmField{Label: a.t("timeline.detail_reason"), Value: rec.Reason})
	}
	a.confirmThen(&confirmRequest{
		title:   a.t(titleKey),
		message: a.tf("timeline.undo_confirm_message", a.timelineActionLabel(rec.Action), title),
		fields:  fields,
		action:  a.t("timeline.undo_confirm_action"),
		cancel:  a.t("dialog.cancel"),
	}, func(confirmed bool) {
		if !confirmed {
			return
		}
		_, _ = a.RollbackTimelineOperation(id)
	})
}

// RequestTimelineBatchUndo queues the confirmation dialog for undoing a whole batch.
func (a *App) RequestTimelineBatchUndo(batchID string) {
	if a == nil {
		return
	}
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		a.setTimelineFeedback(a.t("timeline.reason_batch_none"), true)
		return
	}
	var rows []store.OperationRecord
	if a.timelineSelected != nil && strings.TrimSpace(a.timelineSelected.BatchID) == batchID && len(a.timelineBatchRows) > 0 {
		rows = a.timelineBatchRows
	} else if a.eng != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		loaded, err := a.eng.ListOperationBatch(ctx, batchID)
		cancel()
		if err == nil {
			rows = loaded
		}
	}
	state := a.timelineBatchUndoState(rows)
	if state.Eligible == 0 {
		reason := state.Reason
		if reason == "" {
			reason = a.t("timeline.reason_batch_none")
		}
		a.setTimelineFeedback(reason, true)
		return
	}
	a.confirmThen(&confirmRequest{
		title:   a.t("timeline.undo_confirm_batch_title"),
		message: a.tf("timeline.undo_confirm_batch_message", state.Eligible),
		fields: []confirmField{
			{Label: a.t("timeline.detail_batch"), Value: batchID},
		},
		action: a.t("timeline.undo_confirm_action"),
		cancel: a.t("dialog.cancel"),
	}, func(confirmed bool) {
		if !confirmed {
			return
		}
		_, _ = a.RollbackTimelineBatch(batchID)
	})
}

func (a *App) timelineRemainingSummary(res oplog.RollbackResult) string {
	if a == nil {
		return ""
	}
	parts := make([]string, 0, len(res.Remaining))
	seen := map[string]bool{}
	add := func(id int64, path, reason string) {
		label := strings.TrimSpace(path)
		if label == "" && id > 0 {
			label = a.tf("timeline.rollback_operation_fallback", id)
		}
		if label == "" {
			label = a.t("timeline.rollback_operation_fallback")
		}
		reason = strings.TrimSpace(reason)
		if reason == "" {
			reason = a.t("timeline.rollback_unknown_error")
		}
		line := a.tf("timeline.rollback_remaining_item", label, reason)
		if seen[line] {
			return
		}
		seen[line] = true
		parts = append(parts, line)
	}
	if len(res.Remaining) > 0 {
		for _, rem := range res.Remaining {
			add(rem.OperationID, rem.Path, rem.Reason)
		}
	} else {
		for _, item := range res.Items {
			if item.Status == oplog.RollbackStatusUndone || item.Status == oplog.RollbackStatusAlreadyUndone {
				continue
			}
			add(item.OperationID, item.Path, item.Error)
		}
	}
	return strings.Join(parts, "; ")
}

func (a *App) timelineRollbackFeedback(res oplog.RollbackResult, err error) (string, bool) {
	remaining := a.timelineRemainingSummary(res)
	switch res.Status {
	case oplog.RollbackStatusUndone:
		return a.tf("timeline.rollback_undone", res.Undone), false
	case oplog.RollbackStatusAlreadyUndone:
		return a.t("timeline.rollback_already_undone"), false
	case oplog.RollbackStatusPartial:
		count := len(res.Remaining)
		if count == 0 {
			count = res.Failed
		}
		msg := a.tf("timeline.rollback_partial", res.Undone, count)
		if remaining != "" {
			msg += " " + a.tf("timeline.rollback_remaining", remaining)
		}
		return msg, true
	case oplog.RollbackStatusUnreversible:
		msg := a.t("timeline.rollback_unreversible")
		if remaining != "" {
			msg += " " + a.tf("timeline.rollback_remaining", remaining)
		}
		return msg, true
	case oplog.RollbackStatusFailed:
		detail := ""
		for _, item := range res.Items {
			if strings.TrimSpace(item.Error) != "" {
				detail = item.Error
				break
			}
		}
		if detail == "" && err != nil {
			detail = err.Error()
		}
		if detail == "" {
			detail = remaining
		}
		msg := a.tf("timeline.rollback_failed", detail)
		if remaining != "" && !strings.Contains(msg, remaining) {
			msg += " " + a.tf("timeline.rollback_remaining", remaining)
		}
		return msg, true
	default:
		if err != nil {
			return a.tf("timeline.rollback_failed", err.Error()), true
		}
		if remaining != "" {
			return a.tf("timeline.rollback_remaining", remaining), true
		}
		return a.t("timeline.rollback_unknown_error"), true
	}
}

// RollbackTimelineOperation undoes one operation through the engine, refreshes the
// list/detail and records feedback for the timeline page.
func (a *App) RollbackTimelineOperation(id int64) (oplog.RollbackResult, error) {
	var res oplog.RollbackResult
	if a == nil {
		return res, errors.New("operation history unavailable")
	}
	if a.eng == nil || a.eng.Oplog == nil {
		err := errors.New(a.t("timeline.unavailable"))
		a.setTimelineFeedback(err.Error(), true)
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := a.eng.RollbackOperationLog(ctx, id)
	msg, danger := a.timelineRollbackFeedback(res, err)
	a.setTimelineFeedback(msg, danger)
	a.RefreshOperationTimeline()
	return res, err
}

// RollbackTimelineBatch undoes a batch through the engine and refreshes the timeline.
func (a *App) RollbackTimelineBatch(batchID string) (oplog.RollbackResult, error) {
	var res oplog.RollbackResult
	if a == nil {
		return res, errors.New("operation history unavailable")
	}
	if a.eng == nil || a.eng.Oplog == nil {
		err := errors.New(a.t("timeline.unavailable"))
		a.setTimelineFeedback(err.Error(), true)
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	res, err := a.eng.RollbackOperationBatch(ctx, strings.TrimSpace(batchID))
	msg, danger := a.timelineRollbackFeedback(res, err)
	a.setTimelineFeedback(msg, danger)
	a.RefreshOperationTimeline()
	return res, err
}

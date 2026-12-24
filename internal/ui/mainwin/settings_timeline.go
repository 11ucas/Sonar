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

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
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
	switch f.Source {
	case timelineSourceLocal, timelineSourceSSH:
		source = store.OperationSourceFileops
		if f.Source == timelineSourceLocal && host == "" {
			host = string(provider.LocalHostID)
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
		Source: source,
		HostID: host,
		Action: strings.TrimSpace(f.Action),
		Result: strings.ToLower(strings.TrimSpace(f.Result)),
		Limit:  limit,
		Offset: offset,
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
		a.timelineFilter.Action != "" || a.timelineFilter.Result != ""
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
	return n
}

// ---- App-level timeline loading / rollback helpers ----

func (a *App) enterOperationTimeline() {
	if a == nil {
		return
	}
	a.clearTimelineSelection()
	a.timelineFeedback = ""
	a.timelineFeedbackErr = false
	a.timelineSelectOpen = map[string]*bool{}
	a.RefreshOperationTimeline()
}

// OpenOperationTimeline opens Settings on the Operation History page and loads it lazily.
func (a *App) OpenOperationTimeline() {
	if a == nil {
		return
	}
	a.OpenSettingsModal(SettingsTabTimeline)
}

// RefreshOperationTimeline reloads the first page and refreshes the selected detail.
func (a *App) RefreshOperationTimeline() {
	if a == nil {
		return
	}
	if !a.timelineHostsLoaded {
		a.refreshTimelineHosts()
	}
	a.loadTimeline(true)
	if a.timelineSelectedID != 0 {
		if !a.selectTimelineRecord(a.timelineSelectedID) {
			a.clearTimelineSelection()
		}
	}
}

func (a *App) loadTimeline(reset bool) {
	if a == nil {
		return
	}
	if reset {
		a.timelineRows = nil
		a.timelineOffset = 0
		a.timelineHasMore = false
		a.timelineErr = ""
	}
	a.timelineLoaded = true
	if a.eng == nil {
		a.timelineErr = a.t("timeline.unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	records, err := a.eng.ListOperationLogs(ctx, timelineStoreFilter(a.timelineFilter, timelinePageSize, a.timelineOffset))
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
	a.timelineRows = append(a.timelineRows, matched...)
	a.timelineOffset += len(records)
	a.timelineHasMore = len(records) >= timelinePageSize
}

// LoadMoreOperationTimeline appends the next page of records.
func (a *App) LoadMoreOperationTimeline() {
	if a == nil || !a.timelineHasMore {
		return
	}
	a.loadTimeline(false)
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
	}
	a.clearTimelineSelection()
	if a.timelineLoaded {
		a.loadTimeline(true)
	}
}

// ClearOperationTimelineFilters resets all filters and reloads when loaded.
func (a *App) ClearOperationTimelineFilters() {
	if a == nil {
		return
	}
	a.SetOperationTimelineFilter("", "", "", "")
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

// ---- Timeline UI ----

func (a *App) viewSettingsTimeline(c *ui.Context) {
	p := a.palette
	if !a.timelineLoaded && a.timelineErr == "" {
		a.RefreshOperationTimeline()
	}
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Padding(4, 28, 10, 28).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.t("timeline.desc")).FontSize(12).TextColor(p.TextMuted).Grow(1)
			if a.timelineHasAnyFilter() {
				clearBtn := a.glassButton(c, "timeline-clear-filters", a.t("timeline.clear_filters"), glassControlNeutral, nil, true)
				if clearBtn.Clicked() {
					a.ClearOperationTimelineFilters()
				}
			}
			refreshBtn := a.glassButton(c, "timeline-refresh", a.t("timeline.refresh"), glassControlNeutral, theme.IconRefresh, true)
			if refreshBtn.Clicked() {
				a.RefreshOperationTimeline()
			}
		})
		ui.Scroll(c.Key("timeline-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(0, 28, 22, 28).Gap(12).Children(func() {
				a.viewTimelineFilters(c)
				if a.timelineFeedback != "" {
					a.viewTimelineFeedback(c)
				}
				if a.timelineErr != "" {
					a.viewTimelineLazyError(c)
				}
				if a.timelineSelected != nil {
					a.viewTimelineDetail(c)
				}
				a.viewTimelineList(c)
			})
		})
	})
}

func (a *App) viewTimelineFilters(c *ui.Context) {
	p := a.palette
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Padding(11, 14).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.End).Children(func() {
			a.viewTimelineFilterSelect(c, "host", a.t("timeline.filter_host"), a.timelineFilter.HostID, a.timelineHostOptions(), 150)
			a.viewTimelineFilterSelect(c, "source", a.t("timeline.filter_source"), a.timelineFilter.Source, a.timelineSourceOptions(), 138)
			a.viewTimelineFilterSelect(c, "action", a.t("timeline.filter_action"), a.timelineFilter.Action, a.timelineActionOptions(), 140)
			a.viewTimelineFilterSelect(c, "result", a.t("timeline.filter_result"), a.timelineFilter.Result, a.timelineResultOptions(), 124)
		})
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
		ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted)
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
	ui.Row(c.Key("timeline-feedback")).FillWidth().Padding(10, 12).Radius(8).Background(p.BgCanvas).
		Border(1, border).AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(iconColor)
		ui.Text(c, a.timelineFeedback).FontSize(12).TextColor(textColor).Grow(1)
	})
}

func (a *App) viewTimelineLazyError(c *ui.Context) {
	p := a.palette
	ui.Row(c.Key("timeline-error")).FillWidth().Padding(10, 12).Radius(8).Background(p.BgCanvas).
		Border(1, p.AccentDanger.Alpha(0.45)).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, theme.IconWarning).Size(14, 14).TextColor(p.AccentDanger)
		ui.Text(c, a.tf("timeline.load_error", a.timelineErr)).FontSize(12).TextColor(p.AccentDanger).Grow(1)
		retryBtn := a.glassButton(c, "timeline-error-retry", a.t("timeline.retry_load"), glassControlNeutral, nil, true)
		if retryBtn.Clicked() {
			a.RefreshOperationTimeline()
		}
	})
}

func (a *App) viewTimelineDetailField(c *ui.Context, label, value string) {
	p := a.palette
	if strings.TrimSpace(value) == "" {
		value = a.t("timeline.detail_none")
	}
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
		ui.Text(c, label).Width(92).FontSize(11.5).TextColor(p.TextMuted).Shrink(0)
		ui.Text(c, value).FontSize(11.5).TextColor(p.TextPrimary).Grow(1).MinWidth(0).Selectable()
	})
}

func (a *App) viewTimelineDetail(c *ui.Context) {
	rec := *a.timelineSelected
	p := a.palette
	ui.Column(c.Key("timeline-detail")).FillWidth().Radius(10).Background(p.BgCanvas).
		Border(1, p.BorderStrong).Padding(14).Gap(9).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, theme.IconClock).Size(15, 15).TextColor(p.TechBlue)
			ui.Text(c, a.t("timeline.detail_title")).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			closeBtn := a.glassIconButton(c, "timeline-detail-close", a.t("timeline.detail_close"), theme.IconClose, 26)
			if closeBtn.Clicked() {
				a.clearTimelineSelection()
			}
		})
		a.viewTimelineDetailField(c, a.t("timeline.detail_action"), a.timelineActionLabel(rec.Action))
		a.viewTimelineDetailField(c, a.t("timeline.detail_source"), a.timelineRecordSourceLabel(rec))
		a.viewTimelineDetailField(c, a.t("timeline.detail_host"), a.timelineHostLabel(rec.HostID))
		timeText := a.t("timeline.detail_none")
		if !rec.Timestamp.IsZero() {
			timeText = rec.Timestamp.Local().Format("2006-01-02 15:04:05")
		}
		a.viewTimelineDetailField(c, a.t("timeline.detail_time"), timeText)
		a.viewTimelineDetailField(c, a.t("timeline.detail_result"), a.timelineResultLabel(rec.Result))
		a.viewTimelineDetailField(c, a.t("timeline.detail_path"), rec.Path)
		a.viewTimelineDetailField(c, a.t("timeline.detail_summary"), rec.ParamsSummary)
		batchText := rec.BatchID
		if batchText == "" {
			batchText = a.t("timeline.detail_none")
		}
		a.viewTimelineDetailField(c, a.t("timeline.detail_batch"), batchText)
		stateLabel, stateColor := a.timelineUndoStateLabel(rec)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.t("timeline.detail_undo_state")).Width(92).FontSize(11.5).TextColor(p.TextMuted).Shrink(0)
			ui.Text(c, stateLabel).FontSize(11.5).FontWeight(600).TextColor(stateColor)
		})
		if strings.TrimSpace(rec.Reason) != "" {
			a.viewTimelineDetailField(c, a.t("timeline.detail_reason"), rec.Reason)
		}
		meta := timelineMetaSummary(rec.MetaJSON)
		if meta != "" {
			a.viewTimelineDetailField(c, a.t("timeline.detail_meta"), meta)
		}
		if rec.UndoOf > 0 {
			a.viewTimelineDetailField(c, a.t("timeline.detail_rollback"), a.tf("timeline.detail_rollback_of", rec.UndoOf))
		}

		allowed, reason, retry := a.timelineCanUndo(rec)
		batchState := timelineBatchState{Reason: a.t("timeline.reason_batch_none")}
		if rec.BatchID != "" {
			batchState = a.timelineBatchUndoState(a.timelineBatchRows)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			undoLabel := a.t("timeline.undo")
			if retry {
				undoLabel = a.t("timeline.retry_undo")
			}
			undoBtn := a.glassButton(c, fmt.Sprintf("timeline-undo:%d", rec.ID), undoLabel, glassControlAccent, theme.IconUndo, true).Disabled(!allowed)
			if undoBtn.Clicked() {
				a.RequestTimelineUndo(rec.ID)
			}
			if rec.BatchID != "" {
				batchLabel := a.t("timeline.undo_batch")
				if batchState.Retry {
					batchLabel = a.t("timeline.retry_batch")
				}
				batchBtn := a.glassButton(c, "timeline-undo-batch:"+rec.BatchID, batchLabel, glassControlNeutral, theme.IconUndo, true).Disabled(batchState.Eligible == 0)
				if batchBtn.Clicked() {
					a.RequestTimelineBatchUndo(rec.BatchID)
				}
			}
		})
		if !allowed && reason != "" {
			ui.Text(c, a.tf("timeline.reason_prefix", reason)).FontSize(11.5).TextColor(p.TextMuted)
		}
		if rec.BatchID != "" && batchState.Eligible == 0 && batchState.Reason != "" && batchState.Reason != reason {
			ui.Text(c, a.tf("timeline.batch_disabled", batchState.Reason)).FontSize(11.5).TextColor(p.TextMuted)
		}

		if rec.BatchID != "" {
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, a.t("timeline.batch_title")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
				if len(a.timelineBatchRows) > 0 {
					ui.Text(c, a.tf("timeline.detail_batch_count", len(a.timelineBatchRows))).FontSize(11).TextColor(p.TextMuted)
				}
			})
			if a.timelineBatchErr != "" {
				ui.Text(c, a.timelineBatchErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
			for _, item := range a.timelineBatchRows {
				a.viewTimelineBatchRow(c, item)
			}
		}
	})
}

func (a *App) viewTimelineBatchRow(c *ui.Context, rec store.OperationRecord) {
	p := a.palette
	ui.Column(c).FillWidth().Padding(7, 9).Radius(7).Background(p.BgSidebar).Gap(2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, a.timelineActionLabel(rec.Action)).FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary).Shrink(0)
			ui.Text(c, timelineRecordTitle(rec)).FontSize(11).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			stateLabel, stateColor := a.timelineUndoStateLabel(rec)
			ui.Text(c, stateLabel).FontSize(10.5).TextColor(stateColor).Shrink(0)
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, a.timelineRecordSourceLabel(rec)).FontSize(10).TextColor(p.TextMuted).Shrink(0)
			ui.Text(c, "·").FontSize(10).TextColor(p.TextMuted).Shrink(0)
			ui.Text(c, a.timelineHostLabel(rec.HostID)).FontSize(10).TextColor(p.TextMuted).SingleLine().Shrink(0)
			if !rec.Timestamp.IsZero() {
				ui.Text(c, "·").FontSize(10).TextColor(p.TextMuted).Shrink(0)
				ui.Text(c, rec.Timestamp.Local().Format("15:04:05")).Font("DejaVu Sans Mono").FontSize(10).TextColor(p.TextMuted).Shrink(0)
			}
		})
		if allowed, reason, _ := a.timelineCanUndo(rec); !allowed && reason != "" {
			ui.Text(c, a.tf("timeline.reason_prefix", reason)).FontSize(10.5).TextColor(p.TextMuted)
		}
	})
}

func (a *App) viewTimelineList(c *ui.Context) {
	p := a.palette
	if a.timelineErr != "" {
		return
	}
	if len(a.timelineRows) == 0 {
		filtered := a.timelineHasAnyFilter()
		titleKey := "timeline.empty_title"
		descKey := "timeline.empty_desc"
		if filtered {
			titleKey = "timeline.empty_filtered_title"
			descKey = "timeline.empty_filtered_desc"
		}
		ui.Column(c.Key("timeline-empty")).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(24, 20).Children(func() {
			ui.Box(c).Size(44, 44).Radius(13).Background(p.BgCanvas).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconClock).Size(21, 21).TextColor(p.TextMuted)
			})
			ui.Text(c, a.t(titleKey)).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Text(c, a.t(descKey)).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
			if filtered {
				clearBtn := a.glassButton(c, "timeline-empty-clear", a.t("timeline.clear_filters"), glassControlNeutral, nil, true)
				if clearBtn.Clicked() {
					a.ClearOperationTimelineFilters()
				}
			}
		})
		return
	}

	now := time.Now()
	groups := groupTimelineByDay(a.timelineRows, now, a.t("timeline.day_today"), a.t("timeline.day_yesterday"))
	for _, group := range groups {
		group := group
		ui.Column(c.Key("timeline-day:" + group.Key)).FillWidth().Gap(6).Children(func() {
			ui.Row(c).FillWidth().Padding(2, 2).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, group.Label).FontSize(11.5).FontWeight(600).TextColor(p.TextMuted)
				ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
					ui.Text(c, strconv.Itoa(len(group.Records))).FontSize(9.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
				})
			})
			for _, rec := range group.Records {
				a.viewTimelineRow(c, rec)
			}
		})
	}
	if a.timelineHasMore {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			moreBtn := a.glassButton(c, "timeline-load-more", a.t("timeline.load_more"), glassControlNeutral, nil, true)
			if moreBtn.Clicked() {
				a.LoadMoreOperationTimeline()
			}
		})
	}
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

func (a *App) viewTimelineRow(c *ui.Context, rec store.OperationRecord) {
	p := a.palette
	selected := a.timelineSelected != nil && a.timelineSelected.ID == rec.ID
	actionLabel := a.timelineActionLabel(rec.Action)
	title := timelineRecordTitle(rec)
	bg := p.BgCanvas
	border := p.BorderSubtle
	if selected {
		bg = p.BgHover
		border = p.BorderStrong
	}
	row := ui.Row(c.Key(fmt.Sprintf("timeline-row:%d", rec.ID))).FillWidth().Padding(10, 12).Gap(10).
		AlignItems(ui.Start).Radius(9).Background(bg).Border(1, border).Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Label(a.tf("timeline.row_label", actionLabel, title))
	if row.Hovered() {
		row.Border(1, p.BorderStrong)
	}
	row.Children(func() {
		iconColor := p.TextSecondary
		if rec.Result == oplog.ResultFailed {
			iconColor = p.AccentDanger
		} else if rec.Result == oplog.ResultSuccess && rec.Undoable {
			iconColor = p.TechBlue
		}
		ui.Box(c).Size(28, 28).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, timelineActionIcon(rec.Action)).Size(15, 15).TextColor(iconColor)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, actionLabel).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().Shrink(0)
				if summary := strings.TrimSpace(rec.ParamsSummary); summary != "" {
					ui.Text(c, summary).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				} else if path := strings.TrimSpace(rec.Path); path != "" {
					ui.Text(c, path).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				} else {
					ui.Spacer(c)
				}
				if resultLabel := a.timelineResultLabel(rec.Result); resultLabel != "" {
					resultColor := p.TextMuted
					switch rec.Result {
					case oplog.ResultSuccess:
						resultColor = p.AccentSuccess
					case oplog.ResultFailed:
						resultColor = p.AccentDanger
					}
					ui.Text(c, resultLabel).FontSize(10.5).FontWeight(600).TextColor(resultColor).Shrink(0)
				}
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
				if !rec.Timestamp.IsZero() {
					ui.Text(c, rec.Timestamp.Local().Format("15:04")).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
					ui.Text(c, "·").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
				}
				ui.Text(c, a.timelineRecordSourceLabel(rec)).FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
				ui.Text(c, "·").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
				ui.Text(c, a.timelineHostLabel(rec.HostID)).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
				if rec.BatchID != "" {
					ui.Text(c, "·").FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
					ui.Text(c, a.t("timeline.has_batch")).FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
				}
				ui.Spacer(c)
				stateLabel, stateColor := a.timelineUndoStateLabel(rec)
				ui.Box(c).Padding(1, 5).Radius(4).Background(stateColor.Alpha(0.12)).Children(func() {
					ui.Text(c, stateLabel).FontSize(9.5).FontWeight(500).TextColor(stateColor).SingleLine()
				})
			})
			if allowed, reason, _ := a.timelineCanUndo(rec); !allowed && reason != "" {
				ui.Text(c, a.tf("timeline.reason_prefix", reason)).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
			}
		})
	})
	if row.Clicked() {
		if selected {
			a.clearTimelineSelection()
		} else if !a.SelectOperationTimeline(rec.ID) {
			a.setTimelineFeedback(a.t("timeline.unavailable"), true)
		}
	}
}

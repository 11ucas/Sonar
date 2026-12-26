package mainwin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func insertTimelineRecord(t *testing.T, eng interface {
	InsertOperation(context.Context, store.OperationRecord) (int64, error)
}, rec store.OperationRecord) int64 {
	t.Helper()
	if rec.Timestamp.IsZero() {
		rec.Timestamp = time.Now()
	}
	if rec.MetaJSON == "" {
		rec.MetaJSON = "{}"
	}
	id, err := eng.InsertOperation(context.Background(), rec)
	if err != nil {
		t.Fatalf("insert operation %+v: %v", rec, err)
	}
	return id
}

type timelineStoreInserter struct{ eng *engine.Engine }

func (s timelineStoreInserter) InsertOperation(ctx context.Context, rec store.OperationRecord) (int64, error) {
	return s.eng.Store.InsertOperation(ctx, rec)
}

func timelineIDs(records []store.OperationRecord) []int64 {
	ids := make([]int64, 0, len(records))
	for _, rec := range records {
		ids = append(ids, rec.ID)
	}
	return ids
}

func assertTimelineIDs(t *testing.T, app *App, want ...int64) {
	t.Helper()
	got := timelineIDs(app.OperationTimelineRecords())
	if len(got) != len(want) {
		t.Fatalf("timeline IDs = %v, want %v", got, want)
	}
	seen := map[int64]bool{}
	for _, id := range got {
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			t.Fatalf("timeline IDs = %v, missing %d (want %v)", got, id, want)
		}
	}
}

func TestOperationTimelineGroupingMetaAndDayLabels(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 12, 25, 15, 30, 0, 0, loc)
	records := []store.OperationRecord{
		{ID: 5, Timestamp: now.Add(-30 * time.Minute)},
		{ID: 4, Timestamp: time.Date(2026, 12, 25, 0, 5, 0, 0, loc)},
		{ID: 3, Timestamp: time.Date(2026, 12, 24, 23, 55, 0, 0, loc)},
		{ID: 2, Timestamp: time.Date(2026, 12, 23, 8, 0, 0, 0, loc)},
		{ID: 1, Timestamp: time.Date(2026, 12, 20, 9, 0, 0, 0, loc)},
	}
	groups := groupTimelineByDay(records, now, "Today", "Yesterday")
	if len(groups) != 4 {
		t.Fatalf("group count = %d, want 4: %+v", len(groups), groups)
	}
	wantKeys := []string{"2026-12-25", "2026-12-24", "2026-12-23", "2026-12-20"}
	wantLabels := []string{"Today", "Yesterday", "2026-12-23", "2026-12-20"}
	wantCounts := []int{2, 1, 1, 1}
	for i, g := range groups {
		if g.Key != wantKeys[i] || g.Label != wantLabels[i] || len(g.Records) != wantCounts[i] {
			t.Fatalf("group[%d] = key=%q label=%q count=%d, want key=%q label=%q count=%d",
				i, g.Key, g.Label, len(g.Records), wantKeys[i], wantLabels[i], wantCounts[i])
		}
	}
	if groups[0].Records[0].ID != 5 || groups[0].Records[1].ID != 4 {
		t.Fatalf("today group order = %v", timelineIDs(groups[0].Records))
	}

	meta := timelineMetaSummary("{\"src_path\":\"/a.txt\",\"dst_path\":\"/b.txt\",\"overwrite_op\":\"copy\",\"overwritten\":true}")
	for _, want := range []string{"dst_path: /b.txt", "overwrite_op: copy", "src_path: /a.txt", "overwritten: true"} {
		if !strings.Contains(meta, want) {
			t.Fatalf("meta summary %q missing %q", meta, want)
		}
	}
	if got := timelineMetaSummary("{}"); got != "" {
		t.Fatalf("empty meta summary = %q", got)
	}

	if got := i18n.New(i18n.LangZH).T("settings.cat_timeline"); got != "操作历史" {
		t.Fatalf("zh timeline category = %q", got)
	}
}

func TestOperationTimelineLazyLoadingFiltersDisabledReasonsAndRetry(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	if app.OperationTimelineLoaded() || len(app.OperationTimelineRecords()) != 0 {
		t.Fatalf("timeline must stay unloaded before entering the page")
	}
	if app.timelineSelected != nil || app.timelineFeedback != "" {
		t.Fatalf("timeline detail/feedback should start empty")
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), 0, 0, now.Location())
	insert := func(rec store.OperationRecord) int64 {
		return insertTimelineRecord(t, timelineStoreInserter{eng: eng}, rec)
	}
	localMoveID := insert(store.OperationRecord{
		Timestamp: today, Source: store.OperationSourceFileops, HostID: string(provider.LocalHostID),
		Path: "/tmp/local-b.txt", Action: fileops.OperationActionMove,
		ParamsSummary: "move /tmp/local-a.txt -> /tmp/local-b.txt", Result: oplog.ResultSuccess,
		BatchID: "batch-move", Undoable: true, UndoState: oplog.StateAvailable,
		MetaJSON: `{"src_path":"/tmp/local-a.txt","dst_path":"/tmp/local-b.txt"}`,
	})
	undoneID := insert(store.OperationRecord{
		Timestamp: today.Add(-30 * time.Second), Source: store.OperationSourceFileops, HostID: string(provider.LocalHostID),
		Path: "/tmp/undone.txt", Action: fileops.OperationActionMove, ParamsSummary: "move already undone",
		Result: oplog.ResultSuccess, Undoable: true, UndoState: oplog.StateUndone,
	})
	sshID := insert(store.OperationRecord{
		Timestamp: today.Add(-1 * time.Minute), Source: store.OperationSourceFileops, HostID: "ssh-box",
		Path: "/srv/b.txt", Action: fileops.OperationActionRename, ParamsSummary: "rename /srv/a.txt -> /srv/b.txt",
		Result: oplog.ResultSuccess, Undoable: true, UndoState: oplog.StateAvailable,
	})
	transferID := insert(store.OperationRecord{
		Timestamp: today.Add(-2 * time.Minute), Source: store.OperationSourceTransfer, HostID: "remote-1",
		Path: "/dest/upload.bin", Action: oplog.ActionTransfer, ParamsSummary: "transfer upload",
		Result: oplog.ResultSuccess, Undoable: true, UndoState: oplog.StateAvailable,
	})
	syncID := insert(store.OperationRecord{
		Timestamp: today.AddDate(0, 0, -1), Source: store.OperationSourceSync, HostID: string(provider.LocalHostID),
		Path: "/sync/docs", Action: "sync", ParamsSummary: "sync run", Result: oplog.ResultSuccess,
		Undoable: false, UndoState: oplog.StateUnreversible, Reason: "sync operations are audit-only",
	})
	mcpID := insert(store.OperationRecord{
		Timestamp: today.AddDate(0, 0, -1).Add(-time.Minute), Source: store.OperationSourceMCP,
		HostID: string(provider.LocalHostID), Path: "/tmp/mcp", Action: "tool_call",
		ParamsSummary: "mcp tool call", Result: oplog.ResultFailed,
		Undoable: false, UndoState: oplog.StateUnreversible, Reason: "MCP gateway rejected operation",
	})

	app.OpenSettingsModal(SettingsTabTimeline)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	if !app.OperationTimelineLoaded() || len(app.OperationTimelineRecords()) != 6 {
		t.Fatalf("timeline after open: loaded=%v rows=%d", app.OperationTimelineLoaded(), len(app.OperationTimelineRecords()))
	}
	if !tt.HasText(app.t("settings.cat_timeline")) || !tt.HasText(app.t("timeline.day_today")) || !tt.HasText(app.t("timeline.day_yesterday")) {
		t.Fatalf("timeline page missing title/day groups: %v", tt.Texts())
	}
	for _, col := range []string{"timeline.col_object", "timeline.col_type", "timeline.col_source", "timeline.col_time", "timeline.col_status"} {
		if !tt.HasText(app.t(col)) {
			t.Fatalf("timeline table missing column %q: %v", app.t(col), tt.Texts())
		}
	}
	if !tt.HasText("local-b.txt") || !tt.HasText("/tmp/local-a.txt → /tmp/local-b.txt") {
		t.Fatalf("timeline table missing move row title/path: %v", tt.Texts())
	}
	if !tt.HasText(app.tf("timeline.count", 6)) {
		t.Fatalf("timeline table missing record count: %v", tt.Texts())
	}

	assertTimelineIDs(t, app, localMoveID, undoneID, sshID, transferID, syncID, mcpID)
	app.SetOperationTimelineFilter("", timelineSourceLocal, "", "")
	assertTimelineIDs(t, app, localMoveID, undoneID)
	app.SetOperationTimelineFilter("", timelineSourceSSH, "", "")
	assertTimelineIDs(t, app, sshID)
	app.SetOperationTimelineFilter("", timelineSourceTransfer, "", "")
	assertTimelineIDs(t, app, transferID)
	app.SetOperationTimelineFilter("", timelineSourceSync, "", "")
	assertTimelineIDs(t, app, syncID)
	app.SetOperationTimelineFilter("", timelineSourceMCP, "", "")
	assertTimelineIDs(t, app, mcpID)
	app.SetOperationTimelineFilter("", timelineSourceExec, "", "")
	assertTimelineIDs(t, app)
	app.SetOperationTimelineFilter("", "", "", oplog.ResultFailed)
	assertTimelineIDs(t, app, mcpID)
	app.SetOperationTimelineFilter("", "", fileops.OperationActionRename, "")
	assertTimelineIDs(t, app, sshID)
	app.SetOperationTimelineFilter("ssh-box", "", "", "")
	assertTimelineIDs(t, app, sshID)
	app.SetOperationTimelineFilter("", timelineSourceTransfer, oplog.ActionTransfer, oplog.ResultSuccess)
	assertTimelineIDs(t, app, transferID)
	app.ClearOperationTimelineFilters()
	assertTimelineIDs(t, app, localMoveID, undoneID, sshID, transferID, syncID, mcpID)

	// Search matches path/parameter summaries and combines with structured filters.
	app.SetOperationTimelineSearch("local-a")
	assertTimelineIDs(t, app, localMoveID)
	app.SetOperationTimelineFilter("", timelineSourceLocal, "", "")
	assertTimelineIDs(t, app, localMoveID)
	app.SetOperationTimelineFilter("", timelineSourceSSH, "", "")
	assertTimelineIDs(t, app)
	app.ClearOperationTimelineFilters()
	assertTimelineIDs(t, app, localMoveID, undoneID, sshID, transferID, syncID, mcpID)

	// Non-undoable (MCP failed) item opens the drawer and disables Undo with a reason.
	if !app.SelectOperationTimeline(mcpID) {
		t.Fatal("select mcp operation failed")
	}
	tt.Frame()
	if !tt.HasText("MCP gateway rejected operation") || !tt.HasText(app.t("timeline.detail_reason")) {
		t.Fatalf("non-undoable drawer missing reason: %v", tt.Texts())
	}
	undoInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo"))
	if !ok {
		t.Fatalf("missing Undo button on detail: %v", tt.AccessAll())
	}
	if !undoInfo.Disabled {
		t.Fatal("Undo button must be disabled for non-undoable operation")
	}

	// Already undone item is also disabled with a localized reason.
	if !app.SelectOperationTimeline(undoneID) {
		t.Fatal("select undone operation failed")
	}
	tt.Frame()
	if !tt.HasText(app.t("timeline.reason_already_undone")) {
		t.Fatalf("missing already-undone reason: %v", tt.Texts())
	}
	undoInfo, ok = tt.AccessByRole(ui.RoleButton, app.t("timeline.undo"))
	if !ok || !undoInfo.Disabled {
		t.Fatalf("Undo button for undone operation should be disabled: %+v ok=%v", undoInfo, ok)
	}

	// Undoable item opens the drawer with enabled undo actions; batch/meta
	// details live in the technical-details accordion.
	if !app.SelectOperationTimeline(localMoveID) {
		t.Fatal("select local move failed")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if tt.HasText("dst_path: /tmp/local-b.txt") {
		t.Fatal("technical details should start collapsed in the drawer")
	}
	techInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.detail_technical"))
	if !ok {
		t.Fatalf("missing technical details toggle: %v", tt.AccessAll())
	}
	tt.ClickAt(techInfo.Bounds.X+techInfo.Bounds.W/2, techInfo.Bounds.Y+techInfo.Bounds.H/2)
	tt.Frame()
	if !tt.HasText("batch-move") || !tt.HasText("dst_path: /tmp/local-b.txt") {
		t.Fatalf("drawer technical details missing batch/meta summary: %v", tt.Texts())
	}
	undoInfo, ok = tt.AccessByRole(ui.RoleButton, app.t("timeline.undo"))
	if !ok || undoInfo.Disabled {
		t.Fatalf("Undo button should be enabled: %+v ok=%v", undoInfo, ok)
	}
	batchInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo_batch"))
	if !ok || batchInfo.Disabled {
		t.Fatalf("Undo Batch button should be enabled: %+v ok=%v", batchInfo, ok)
	}

	// Canceling confirmation leaves the operation untouched; confirming fails because
	// the synthetic destination is missing, then refresh shows retryable rollback_failed.
	app.RequestTimelineUndo(localMoveID)
	if !app.hasConfirmRequests() {
		t.Fatal("undo must go through the confirmation queue")
	}
	req := app.currentConfirm()
	app.resolveConfirm(req, false)
	tt.Frame()
	if app.timelineSelected == nil || app.timelineSelected.UndoState != oplog.StateAvailable {
		t.Fatalf("cancel should leave operation available: %+v", app.timelineSelected)
	}
	app.RequestTimelineUndo(localMoveID)
	req = app.currentConfirm()
	if req == nil {
		t.Fatal("missing confirm request for retry undo")
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if app.timelineSelected == nil || app.timelineSelected.UndoState != oplog.StateRollbackFailed {
		t.Fatalf("failed rollback should refresh selected state to rollback_failed: %+v", app.timelineSelected)
	}
	if app.timelineFeedback == "" || !app.timelineFeedbackErr || !strings.Contains(app.timelineFeedback, "Remaining") || !strings.Contains(app.timelineFeedback, "/tmp/local-b.txt") {
		t.Fatalf("rollback failure feedback = %q (danger=%v), want remaining reason", app.timelineFeedback, app.timelineFeedbackErr)
	}
	if app.statusNote != app.timelineFeedback {
		t.Fatalf("statusNote = %q, want timeline feedback %q", app.statusNote, app.timelineFeedback)
	}
	retryInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.retry_undo"))
	if !ok || retryInfo.Disabled {
		t.Fatalf("rollback_failed should show enabled Retry Undo button: %+v ok=%v", retryInfo, ok)
	}
	if !tt.HasText("Undo State") || !tt.HasText(app.t("timeline.undo_state_rollback_failed")) {
		t.Fatalf("detail should show rollback_failed state: %v", tt.Texts())
	}
}

func TestOperationTimelineBatchUndoAndPagination(t *testing.T) {
	app, eng, root := newSettingsDevicesTestApp(t)
	ctx := context.Background()
	archive := filepath.Join(root, "archive")
	if err := os.MkdirAll(archive, 0o755); err != nil {
		t.Fatal(err)
	}
	src1 := filepath.Join(root, "one.txt")
	src2 := filepath.Join(root, "two.txt")
	if err := os.WriteFile(src1, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src2, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst1 := filepath.Join(archive, "one.txt")
	dst2 := filepath.Join(archive, "two.txt")
	moved, err := eng.FileOps.BatchMove(ctx, provider.LocalHostID, []fileops.MovePair{
		{Src: src1, Dst: dst1},
		{Src: src2, Dst: dst2},
	}, "Move two")
	if err != nil || moved != 2 {
		t.Fatalf("BatchMove moved=%d err=%v", moved, err)
	}

	app.OpenOperationTimeline()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	records := app.OperationTimelineRecords()
	if len(records) != 2 {
		t.Fatalf("batch rows = %d, want 2", len(records))
	}
	batchID := records[0].BatchID
	if batchID == "" {
		t.Fatalf("missing batch id: %+v", records[0])
	}
	if !app.SelectOperationTimeline(records[0].ID) {
		t.Fatal("select batch operation failed")
	}
	tt.Frame()
	if len(app.timelineBatchRows) != 2 {
		t.Fatalf("detail batch rows = %d, want 2", len(app.timelineBatchRows))
	}
	batchBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo_batch"))
	if !ok || batchBtn.Disabled {
		t.Fatalf("expected enabled Undo Batch button: %+v ok=%v", batchBtn, ok)
	}
	app.RequestTimelineBatchUndo(batchID)
	if !app.hasConfirmRequests() {
		t.Fatal("batch undo must ask for confirmation")
	}
	app.resolveConfirm(app.currentConfirm(), true)
	tt.Frame()
	for _, p := range []string{src1, src2} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("batch undo did not restore %s: %v", p, err)
		}
	}
	for _, p := range []string{dst1, dst2} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("batch undo left destination %s: %v", p, err)
		}
	}
	if app.timelineFeedback == "" || app.timelineFeedbackErr || !strings.Contains(app.timelineFeedback, "Undid 2") {
		t.Fatalf("batch undo feedback = %q (danger=%v)", app.timelineFeedback, app.timelineFeedbackErr)
	}
	updated := app.OperationTimelineRecords()
	undone := map[int64]string{}
	for _, rec := range updated {
		if rec.Action != oplog.ActionRollback {
			undone[rec.ID] = rec.UndoState
		}
	}
	for _, rec := range records {
		if undone[rec.ID] != oplog.StateUndone {
			t.Fatalf("record %d state after batch undo = %q, want undone (rows=%+v)", rec.ID, undone[rec.ID], updated)
		}
	}

	// Pagination: a fresh app loads page 1 only; jumping replaces rows instead
	// of appending, and out-of-range pages clamp to the last page.
	pagApp, pagEng, _ := newSettingsDevicesTestApp(t)
	base := time.Now()
	for i := 0; i < timelinePageSize+5; i++ {
		insertTimelineRecord(t, timelineStoreInserter{eng: pagEng}, store.OperationRecord{
			Timestamp: base.Add(-time.Duration(i) * time.Second),
			Source:    store.OperationSourceMCP, HostID: string(provider.LocalHostID),
			Action: "tool_call", ParamsSummary: "paged op", Result: oplog.ResultSuccess,
		})
	}
	if pagApp.OperationTimelineLoaded() {
		t.Fatal("pagination app timeline should be lazy before opening")
	}
	pagApp.OpenOperationTimeline()
	if got := len(pagApp.OperationTimelineRecords()); got != timelinePageSize {
		t.Fatalf("first page rows = %d, want %d", got, timelinePageSize)
	}
	if pagApp.timelinePage != 1 || pagApp.timelineTotal != timelinePageSize+5 || pagApp.timelinePageCount() != 2 {
		t.Fatalf("pagination state = page %d total %d pages %d, want 1/%d/2",
			pagApp.timelinePage, pagApp.timelineTotal, pagApp.timelinePageCount(), timelinePageSize+5)
	}
	if !pagApp.SetOperationTimelinePage(2) {
		t.Fatal("SetOperationTimelinePage(2) should switch page")
	}
	if got := len(pagApp.OperationTimelineRecords()); got != 5 {
		t.Fatalf("page 2 rows = %d, want 5", got)
	}
	if pagApp.timelinePage != 2 || pagApp.timelineTotal != timelinePageSize+5 {
		t.Fatalf("page 2 state = page %d total %d", pagApp.timelinePage, pagApp.timelineTotal)
	}
	if pagApp.SetOperationTimelinePage(99) {
		t.Fatal("out-of-range page should clamp to the current last page without reload")
	}
	if pagApp.timelinePage != 2 {
		t.Fatalf("clamped page = %d, want 2", pagApp.timelinePage)
	}
	if !pagApp.SetOperationTimelinePage(1) {
		t.Fatal("SetOperationTimelinePage(1) should switch back")
	}
	if got := len(pagApp.OperationTimelineRecords()); got != timelinePageSize {
		t.Fatalf("page 1 rows after switching back = %d, want %d", got, timelinePageSize)
	}
}

func TestOperationTimelineE2EMoveAndDeleteRollback(t *testing.T) {
	app, eng, root := newSettingsDevicesTestApp(t)
	if app.OperationTimelineLoaded() || len(app.OperationTimelineRecords()) != 0 {
		t.Fatal("timeline should be lazy and empty on startup")
	}
	ctx := context.Background()
	moveSrc := filepath.Join(root, "move-src.txt")
	if err := os.WriteFile(moveSrc, []byte("move-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	moveDir := filepath.Join(root, "moved")
	if err := os.MkdirAll(moveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	moveDst, err := eng.FileOps.Move(ctx, provider.LocalHostID, moveSrc, moveDir)
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	delPath := filepath.Join(root, "delete-src.txt")
	if err := os.WriteFile(delPath, []byte("delete-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := eng.FileOps.DeletePermanent(ctx, provider.LocalHostID, delPath); err != nil {
		t.Fatalf("delete permanent: %v", err)
	}
	if _, err := os.Stat(delPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file still exists: %v", err)
	}

	app.OpenSettingsModal(SettingsTabTimeline)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	if !app.OperationTimelineLoaded() {
		t.Fatal("timeline did not load after opening page")
	}
	records := app.OperationTimelineRecords()
	if len(records) != 2 {
		t.Fatalf("timeline records = %d, want 2: %+v", len(records), records)
	}
	var moveRec, deleteRec store.OperationRecord
	for _, rec := range records {
		switch rec.Action {
		case fileops.OperationActionMove:
			moveRec = rec
		case fileops.OperationActionDeletePermanent:
			deleteRec = rec
		}
	}
	if moveRec.ID == 0 || deleteRec.ID == 0 {
		t.Fatalf("missing move/delete records: %+v", records)
	}
	if !tt.HasText(app.t("timeline.action_move")) || !tt.HasText(app.t("timeline.action_delete_permanent")) {
		t.Fatalf("timeline UI missing move/delete actions: %v", tt.Texts())
	}

	clickUndo := func() {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo"))
		if !ok || info.Disabled {
			t.Fatalf("Undo button not enabled in detail: %+v ok=%v texts=%v", info, ok, tt.Texts())
		}
		tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		tt.Frame()
		if !app.hasConfirmRequests() {
			t.Fatal("clicking Undo did not enqueue confirmation")
		}
		app.resolveConfirm(app.currentConfirm(), true)
		tt.Frame()
	}

	// Undo the move through the timeline UI.
	if !app.SelectOperationTimeline(moveRec.ID) {
		t.Fatal("select move record failed")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	clickUndo()
	got, err := os.ReadFile(moveSrc)
	if err != nil || string(got) != "move-content" {
		t.Fatalf("move rollback did not restore source: content=%q err=%v", string(got), err)
	}
	if _, err := os.Stat(moveDst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("move rollback left destination: %v", err)
	}
	if app.timelineSelected == nil || app.timelineSelected.UndoState != oplog.StateUndone {
		t.Fatalf("selected move record state = %+v, want undone", app.timelineSelected)
	}

	// Undo the permanent delete through the timeline UI.
	if !app.SelectOperationTimeline(deleteRec.ID) {
		t.Fatal("select delete record failed")
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	clickUndo()
	got, err = os.ReadFile(delPath)
	if err != nil || string(got) != "delete-content" {
		t.Fatalf("delete rollback did not restore file: content=%q err=%v", string(got), err)
	}
	if app.timelineSelected == nil || app.timelineSelected.UndoState != oplog.StateUndone {
		t.Fatalf("selected delete record state = %+v, want undone", app.timelineSelected)
	}
	if app.timelineFeedback == "" || app.timelineFeedbackErr || !strings.Contains(app.timelineFeedback, "Undid 1") {
		t.Fatalf("rollback feedback = %q (danger=%v)", app.timelineFeedback, app.timelineFeedbackErr)
	}
}

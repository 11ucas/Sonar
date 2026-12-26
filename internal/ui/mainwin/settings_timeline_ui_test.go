package mainwin

import (
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestOperationTimelineTableHoverUndoDrawerAndSearch(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), 0, 0, now.Location())
	insert := func(rec store.OperationRecord) int64 {
		return insertTimelineRecord(t, timelineStoreInserter{eng: eng}, rec)
	}
	moveID := insert(store.OperationRecord{
		Timestamp: today, Source: store.OperationSourceFileops, HostID: string(provider.LocalHostID),
		Path: "/tmp/ui-b1.txt", Action: fileops.OperationActionMove,
		ParamsSummary: "move /tmp/ui-a1.txt -> /tmp/ui-b1.txt", Result: oplog.ResultSuccess,
		BatchID: "batch-ui", Undoable: true, UndoState: oplog.StateAvailable,
		MetaJSON: `{"src_path":"/tmp/ui-a1.txt","dst_path":"/tmp/ui-b1.txt"}`,
	})
	copyID := insert(store.OperationRecord{
		Timestamp: today.Add(-time.Minute), Source: store.OperationSourceFileops, HostID: string(provider.LocalHostID),
		Path: "/tmp/ui-b2.txt", Action: fileops.OperationActionCopy,
		ParamsSummary: "copy /tmp/ui-a2.txt -> /tmp/ui-b2.txt", Result: oplog.ResultSuccess,
		BatchID: "batch-ui", Undoable: true, UndoState: oplog.StateAvailable,
		MetaJSON: `{"src_path":"/tmp/ui-a2.txt","dst_path":"/tmp/ui-b2.txt"}`,
	})
	insert(store.OperationRecord{
		Timestamp: today.Add(-2 * time.Minute), Source: store.OperationSourceMCP, HostID: string(provider.LocalHostID),
		Path: "/tmp/ui-fail", Action: "tool_call", ParamsSummary: "mcp ui failure",
		Result: oplog.ResultFailed, Reason: "MCP UI rejected", UndoState: oplog.StateUnreversible,
	})

	app.OpenSettingsModal(SettingsTabTimeline)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	if !tt.HasText(app.tf("timeline.count", 3)) || !tt.HasText("×2") {
		t.Fatalf("table should show record count and batch multiplier: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo")); ok {
		t.Fatal("row undo button must stay hidden until the row is hovered")
	}

	// Hovering an undoable row reveals Undo; clicking it confirms without
	// opening the detail drawer.
	rowInfo, ok := tt.AccessByRole(ui.RoleListItem, app.tf("timeline.row_label", app.t("timeline.action_move"), "ui-b1.txt"))
	if !ok {
		t.Fatalf("missing timeline move row button: %v", tt.AccessAll())
	}
	tt.Move(rowInfo.Bounds.X+rowInfo.Bounds.W/2, rowInfo.Bounds.Y+rowInfo.Bounds.H/2)
	tt.Frame()
	undoInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo"))
	if !ok || undoInfo.Disabled {
		t.Fatalf("hovered undoable row should show enabled Undo: row=%+v undo=%+v ok=%v", rowInfo.Bounds, undoInfo.Bounds, ok)
	}
	tt.ClickAt(undoInfo.Bounds.X+undoInfo.Bounds.W/2, undoInfo.Bounds.Y+undoInfo.Bounds.H/2)
	tt.Frame()
	if !app.hasConfirmRequests() {
		t.Fatal("clicking hover Undo should enqueue confirmation")
	}
	if app.timelineSelected != nil {
		t.Fatalf("clicking hover Undo must not open the drawer: %+v", app.timelineSelected)
	}
	app.resolveConfirm(app.currentConfirm(), false)
	tt.Move(4, 4)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo")); ok {
		t.Fatal("undo button should disappear after the pointer leaves the row")
	}

	// Non-undoable rows never show hover Undo.
	failRect, ok := tt.Find("ui-fail")
	if !ok {
		t.Fatal("failed row title missing")
	}
	tt.Move(failRect.X+failRect.W/2, failRect.Y+failRect.H/2)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo")); ok {
		t.Fatal("non-undoable row must not show hover Undo")
	}

	// Clicking the row opens the right-side detail drawer.
	rowInfo, ok = tt.AccessByRole(ui.RoleListItem, app.tf("timeline.row_label", app.t("timeline.action_move"), "ui-b1.txt"))
	if !ok {
		t.Fatalf("missing timeline move row button: %v", tt.AccessAll())
	}
	tt.ClickAt(rowInfo.Bounds.X+rowInfo.Bounds.W/2, rowInfo.Bounds.Y+rowInfo.Bounds.H/2)
	tt.Frame()
	if app.timelineSelected == nil || app.timelineSelected.ID != moveID {
		t.Fatalf("row click should open move drawer, selected=%+v", app.timelineSelected)
	}
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	for _, want := range []string{
		app.t("timeline.detail_route_source"),
		app.t("timeline.detail_route_target"),
		"/tmp/ui-a1.txt",
		"/tmp/ui-b1.txt",
		app.t("timeline.detail_result_card"),
		app.t("timeline.detail_source_card"),
		app.t("timeline.batch_title"),
		app.tf("timeline.detail_batch_count", 2),
		"ui-b2.txt",
	} {
		if !tt.HasText(want) {
			t.Fatalf("drawer missing %q: %v", want, tt.Texts())
		}
	}
	if undoBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo")); !ok || undoBtn.Disabled {
		t.Fatalf("drawer Undo should be enabled: %+v ok=%v", undoBtn, ok)
	}
	if batchBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.undo_batch")); !ok || batchBtn.Disabled {
		t.Fatalf("drawer Undo Batch should be enabled: %+v ok=%v", batchBtn, ok)
	}

	// Technical details are collapsed by default and toggle in place.
	if tt.HasText("dst_path: /tmp/ui-b1.txt") || tt.HasText("batch-ui") {
		t.Fatalf("technical details should start collapsed: %v", tt.Texts())
	}
	techToggle, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.detail_technical"))
	if !ok {
		t.Fatal("missing technical details toggle")
	}
	tt.ClickAt(techToggle.Bounds.X+techToggle.Bounds.W/2, techToggle.Bounds.Y+techToggle.Bounds.H/2)
	tt.Frame()
	if !tt.HasText("batch-ui") || !tt.HasText("dst_path: /tmp/ui-b1.txt") {
		t.Fatalf("expanded technical details missing meta/batch: %v", tt.Texts())
	}

	// Clicking another operation in the batch switches the drawer to it.
	batchItem, ok := tt.AccessByRole(ui.RoleListItem, app.tf("timeline.batch_item_label", "ui-b2.txt"))
	if !ok {
		t.Fatalf("missing batch item button: %v", tt.AccessAll())
	}
	tt.ClickAt(batchItem.Bounds.X+batchItem.Bounds.W/2, batchItem.Bounds.Y+batchItem.Bounds.H/2)
	tt.Frame()
	if app.timelineSelected == nil || app.timelineSelected.ID != copyID {
		t.Fatalf("batch click should switch drawer to copy row, selected=%+v", app.timelineSelected)
	}
	if tt.HasText("dst_path: /tmp/ui-b1.txt") {
		t.Fatal("switching drawer record should collapse technical details again")
	}

	// Clicking inside the drawer (empty space) must not dismiss it; clicking
	// the backdrop outside does.
	panelInfo, ok := tt.AccessByRole(ui.RoleDialog, app.t("timeline.detail_title"))
	if !ok {
		t.Fatalf("missing drawer dialog: %v", tt.AccessAll())
	}
	tt.ClickAt(panelInfo.Bounds.X+24, panelInfo.Bounds.Y+300)
	tt.Frame()
	if app.timelineSelected == nil {
		t.Fatal("clicking inside the drawer should not close it")
	}
	tt.ClickAt(panelInfo.Bounds.X-40, panelInfo.Bounds.Y+300)
	tt.Frame()
	if app.timelineSelected != nil || !app.settingsOpen {
		t.Fatalf("backdrop click should close drawer only: selected=%v open=%v", app.timelineSelected, app.settingsOpen)
	}

	// Reopen, then first Escape closes the drawer only; Settings stays open.
	tt.ClickAt(rowInfo.Bounds.X+rowInfo.Bounds.W/2, rowInfo.Bounds.Y+rowInfo.Bounds.H/2)
	tt.Frame()
	if app.timelineSelected == nil || app.timelineSelected.ID != moveID {
		t.Fatal("row click should reopen the drawer")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !app.settingsOpen || app.timelineSelected != nil {
		t.Fatalf("first Escape should close drawer only: open=%v selected=%v", app.settingsOpen, app.timelineSelected)
	}
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if tt.HasText(app.t("timeline.detail_route_source")) {
		t.Fatal("drawer content should be gone after the exit animation settles")
	}

	// Search uses the live glass search field, filters rows, and Clear restores.
	field, ok := tt.AccessByRole(ui.RoleTextField, app.t("timeline.search_placeholder"))
	if !ok {
		t.Fatalf("missing timeline search field: %v", tt.AccessAll())
	}
	tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tt.Frame()
	tt.Type("ui-a2")
	tt.Frame()
	if app.timelineFilter.Query != "ui-a2" {
		t.Fatalf("search query = %q, want ui-a2", app.timelineFilter.Query)
	}
	if got := app.OperationTimelineRecords(); len(got) != 1 || got[0].ID != copyID {
		t.Fatalf("search rows = %v, want only copy row %d", timelineIDs(got), copyID)
	}
	if !tt.HasText(app.tf("timeline.count", 1)) || !tt.HasText("ui-b2.txt") || tt.HasText("ui-b1.txt") {
		t.Fatalf("search did not update table: %v", tt.Texts())
	}
	clearInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.clear_filters"))
	if !ok {
		t.Fatalf("missing Clear Filters after search: %v", tt.AccessAll())
	}
	tt.ClickAt(clearInfo.Bounds.X+clearInfo.Bounds.W/2, clearInfo.Bounds.Y+clearInfo.Bounds.H/2)
	tt.Frame()
	if app.timelineFilter.Query != "" || len(app.OperationTimelineRecords()) != 3 {
		t.Fatalf("Clear Filters should clear search: query=%q rows=%d", app.timelineFilter.Query, len(app.OperationTimelineRecords()))
	}

	// With the drawer closed, Escape closes Settings.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if app.settingsOpen {
		t.Fatal("Escape should close Settings when the drawer is closed")
	}
}

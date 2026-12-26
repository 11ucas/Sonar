package mainwin

import (
	"fmt"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestOperationTimelinePaginationControlsAndReset(t *testing.T) {
	items := timelinePaginationItems(10, 20)
	want := []int{1, 0, 9, 10, 11, 0, 20}
	if len(items) != len(want) {
		t.Fatalf("pagination items = %v, want %v", items, want)
	}
	for i := range want {
		if items[i] != want[i] {
			t.Fatalf("pagination items = %v, want %v", items, want)
		}
	}

	app, eng, _ := newSettingsDevicesTestApp(t)
	base := time.Now()
	for i := 0; i < 125; i++ {
		insertTimelineRecord(t, timelineStoreInserter{eng: eng}, store.OperationRecord{
			Timestamp: base.Add(-time.Duration(i) * time.Second),
			Source:    store.OperationSourceMCP, HostID: string(provider.LocalHostID),
			Action: "tool_call", ParamsSummary: fmt.Sprintf("paged op %03d", i),
			Result: oplog.ResultSuccess,
		})
	}
	app.OpenSettingsModal(SettingsTabTimeline)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	if !tt.HasText(app.tf("timeline.count", 125)) || !tt.HasText(app.tf("timeline.page_summary", 1, 50, 125)) {
		t.Fatalf("page 1 header/summary missing: %v", tt.Texts())
	}
	if got := len(app.OperationTimelineRecords()); got != 50 {
		t.Fatalf("page 1 rows = %d, want 50", got)
	}

	// Clicking page 2 replaces rows with the next page.
	page2, ok := tt.AccessByRole(ui.RoleButton, app.tf("timeline.page_label", 2))
	if !ok {
		t.Fatalf("missing page 2 button: %v", tt.AccessAll())
	}
	tt.ClickAt(page2.Bounds.X+page2.Bounds.W/2, page2.Bounds.Y+page2.Bounds.H/2)
	tt.Frame()
	if app.timelinePage != 2 || len(app.OperationTimelineRecords()) != 50 {
		t.Fatalf("page 2 not loaded: page=%d rows=%d", app.timelinePage, len(app.OperationTimelineRecords()))
	}
	if !tt.HasText(app.tf("timeline.page_summary", 51, 100, 125)) {
		t.Fatalf("page 2 summary missing: %v", tt.Texts())
	}

	// Next advances to the final partial page and becomes disabled there.
	nextInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("timeline.page_next"))
	if !ok || nextInfo.Disabled {
		t.Fatalf("next button should be enabled on page 2: %+v ok=%v", nextInfo, ok)
	}
	tt.ClickAt(nextInfo.Bounds.X+nextInfo.Bounds.W/2, nextInfo.Bounds.Y+nextInfo.Bounds.H/2)
	tt.Frame()
	if app.timelinePage != 3 || len(app.OperationTimelineRecords()) != 25 {
		t.Fatalf("page 3 not loaded: page=%d rows=%d", app.timelinePage, len(app.OperationTimelineRecords()))
	}
	if !tt.HasText(app.tf("timeline.page_summary", 101, 125, 125)) {
		t.Fatalf("page 3 summary missing: %v", tt.Texts())
	}
	nextInfo, ok = tt.AccessByRole(ui.RoleButton, app.t("timeline.page_next"))
	if !ok || !nextInfo.Disabled {
		t.Fatalf("next button should be disabled on last page: %+v ok=%v", nextInfo, ok)
	}

	// Changing the search resets to page 1 and recalculates the total.
	app.SetOperationTimelineSearch("op 12")
	tt.Frame()
	if app.timelinePage != 1 || app.timelineTotal != 5 || len(app.OperationTimelineRecords()) != 5 {
		t.Fatalf("search should reset page: page=%d total=%d rows=%d", app.timelinePage, app.timelineTotal, len(app.OperationTimelineRecords()))
	}
	if tt.HasText(app.tf("timeline.page_summary", 1, 5, 5)) {
		t.Fatal("single-page result should not render pagination footer")
	}
}

package mainwin

import (
	"math"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestOperationTimelineDrawerGlobalSlideAnimation(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	insertTimelineRecord(t, timelineStoreInserter{eng: eng}, store.OperationRecord{
		Timestamp: time.Now(), Source: store.OperationSourceFileops, HostID: string(provider.LocalHostID),
		Path: "/tmp/slide-b.txt", Action: fileops.OperationActionMove,
		ParamsSummary: "move /tmp/slide-a.txt -> /tmp/slide-b.txt", Result: oplog.ResultSuccess,
		Undoable: true, UndoState: oplog.StateAvailable,
		MetaJSON: `{"src_path":"/tmp/slide-a.txt","dst_path":"/tmp/slide-b.txt"}`,
	})
	app.OpenSettingsModal(SettingsTabTimeline)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if app.timelineDrawerProgress != 0 {
		t.Fatalf("drawer should start closed, progress=%v", app.timelineDrawerProgress)
	}
	rowInfo, ok := tt.AccessByRole(ui.RoleListItem, app.tf("timeline.row_label", app.t("timeline.action_move"), "slide-b.txt"))
	if !ok {
		t.Fatal("missing timeline row")
	}
	tt.ClickAt(rowInfo.Bounds.X+rowInfo.Bounds.W/2, rowInfo.Bounds.Y+rowInfo.Bounds.H/2)
	tt.Frame()
	tt.Frame()
	if app.timelineSelected == nil {
		t.Fatal("row click should select operation")
	}
	if !tt.FramePending() {
		t.Fatal("opening the drawer should schedule animation frames")
	}
	tt.Advance(80 * time.Millisecond)
	mid := app.timelineDrawerProgress
	if mid <= 0.05 || mid >= 0.99 {
		t.Fatalf("mid-open drawer progress = %v, want in (0.05, 0.99)", mid)
	}
	// Mid-flight panel is clipped inside the content area and still sliding in.
	midPanel, ok := tt.AccessByRole(ui.RoleDialog, app.t("timeline.detail_title"))
	if !ok {
		t.Fatal("missing drawer dialog during animation")
	}
	tt.Advance(260 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() || app.timelineDrawerProgress < 0.999 {
		t.Fatalf("drawer open animation did not settle: pending=%v progress=%v", tt.FramePending(), app.timelineDrawerProgress)
	}
	panel, ok := tt.AccessByRole(ui.RoleDialog, app.t("timeline.detail_title"))
	if !ok {
		t.Fatal("missing settled drawer dialog")
	}
	// Global content-area scope: anchored to the content panel's inner right
	// edge and spanning its full inner height (5px padding + 1px border inset).
	const contentInset = float32(5 + 1)
	wantX := float32(1280) - contentInset - timelineDrawerWidth
	if math.Abs(float64(panel.Bounds.X-wantX)) > 1.5 {
		t.Fatalf("drawer panel X = %v, want content-right anchored at %v", panel.Bounds.X, wantX)
	}
	if math.Abs(float64(panel.Bounds.Y-contentInset)) > 1.5 {
		t.Fatalf("drawer panel Y = %v, want flush with content inner top %v", panel.Bounds.Y, contentInset)
	}
	wantH := float32(900) - 2*contentInset
	if math.Abs(float64(panel.Bounds.H-wantH)) > 1.5 {
		t.Fatalf("drawer panel H = %v, want full content inner height %v", panel.Bounds.H, wantH)
	}
	if midPanel.Bounds.X <= panel.Bounds.X-1 {
		t.Fatalf("mid-open panel X = %v should be right of settled X = %v", midPanel.Bounds.X, panel.Bounds.X)
	}

	// Escape starts a natural slide-out; content stays cached until settled.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen != true || app.timelineSelected != nil {
		t.Fatalf("first Escape should only close drawer: open=%v selected=%v", app.settingsOpen, app.timelineSelected)
	}
	if !tt.FramePending() {
		t.Fatal("closing the drawer should schedule exit animation frames")
	}
	tt.Advance(70 * time.Millisecond)
	exitProg := app.timelineDrawerProgress
	if exitProg <= 0.05 || exitProg >= 0.99 {
		t.Fatalf("mid-close drawer progress = %v, want in (0.05, 0.99)", exitProg)
	}
	if app.timelineDrawer == nil {
		t.Fatal("drawer content should remain cached during the exit animation")
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() || app.timelineDrawerProgress != 0 || app.timelineDrawer != nil {
		t.Fatalf("drawer exit should settle cleanly: pending=%v progress=%v cache=%v", tt.FramePending(), app.timelineDrawerProgress, app.timelineDrawer != nil)
	}

	// Reduce Motion snaps open and closed without animation frames.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	rowInfo, ok = tt.AccessByRole(ui.RoleListItem, app.tf("timeline.row_label", app.t("timeline.action_move"), "slide-b.txt"))
	if !ok {
		t.Fatal("missing timeline row after drawer closed")
	}
	tt.ClickAt(rowInfo.Bounds.X+rowInfo.Bounds.W/2, rowInfo.Bounds.Y+rowInfo.Bounds.H/2)
	tt.Frame()
	tt.Frame()
	if app.timelineDrawerProgress != 1 {
		t.Fatalf("ReduceMotion open should snap drawer to 1, got %v", app.timelineDrawerProgress)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.timelineDrawerProgress != 0 || app.timelineDrawer != nil {
		t.Fatalf("ReduceMotion close should snap drawer to 0, got %v", app.timelineDrawerProgress)
	}
}

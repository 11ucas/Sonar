package spacehud

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func testNotchMetrics() screenMetrics {
	return screenMetrics{
		HasNotch:   true,
		NotchWidth: 184,
		BarHeight:  34,
		AppKitX:    0,
		AppKitY:    0,
		ScreenW:    1512,
		ScreenH:    982,
	}
}

func newTestController(t *testing.T, lang string) (*Controller, *spacepkg.Service, *time.Time, *[]hapticKind) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := spacepkg.New(st)
	now := time.Date(2026, 12, 22, 14, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })
	var haptics []hapticKind
	c := New(Options{Service: svc, Language: lang})
	c.nowFn = func() time.Time { return now }
	c.metricsFn = testNotchMetrics
	c.hapticFn = func(k hapticKind) { haptics = append(haptics, k) }
	c.reduceMotionF = func() bool { return false }
	return c, svc, &now, &haptics
}

func TestNoNotchStaysCompletelyHidden(t *testing.T) {
	c, _, now, haptics := newTestController(t, "zh-CN")
	noNotch := screenMetrics{HasNotch: false, BarHeight: 24, ScreenW: 1920, ScreenH: 1080}
	c.metricsFn = func() screenMetrics { return noNotch }

	// Baseline poll, then file drag begins.
	c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 1}, noNotch)
	_, show, _, _, _, active, _ := c.advanceLocked(now.Add(50*time.Millisecond), dragPollState{MouseDown: true, ChangeCount: 2, HasFiles: true}, noNotch)
	if show || active || c.state != stateHidden || c.shown {
		t.Fatalf("notchless screen must remain hidden, got show=%v active=%v state=%v shown=%v", show, active, c.state, c.shown)
	}

	// External EventAdded and NotifyAlreadyStaged must also be ignored on notchless screens.
	c.onEvent(spacepkg.Event{Kind: spacepkg.EventAdded, Added: 1, At: *now})
	c.NotifyAlreadyStaged()
	if c.state != stateHidden || len(*haptics) != 0 {
		t.Fatalf("notchless screen must ignore confirm events, got state=%v haptics=%v", c.state, *haptics)
	}
}

func TestFileDragLifecycleHoverAndCancel(t *testing.T) {
	c, _, now, haptics := newTestController(t, "zh-CN")
	m := testNotchMetrics()

	// Idle baseline.
	_, show, _, _, _, active, _ := c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 10}, m)
	if show || active || c.state != stateHidden {
		t.Fatalf("expected idle hidden state")
	}

	// Non-file drag (e.g. text) must NOT expand notch.
	*now = now.Add(50 * time.Millisecond)
	_, show, _, _, _, active, _ = c.advanceLocked(*now, dragPollState{MouseDown: true, ChangeCount: 11, HasFiles: false}, m)
	if show || active || c.state != stateHidden {
		t.Fatalf("non-file drag must not expand notch, got state=%v show=%v", c.state, show)
	}

	// Mouse release resets baseline.
	*now = now.Add(50 * time.Millisecond)
	c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 11}, m)

	// Real file drag starts -> expands immediately.
	*now = now.Add(50 * time.Millisecond)
	_, show, _, f, _, active, _ := c.advanceLocked(*now, dragPollState{MouseDown: true, ChangeCount: 12, HasFiles: true}, m)
	if !show || !active || c.state != stateDragging || f == nil {
		t.Fatalf("file drag should expand notch, got show=%v active=%v state=%v frame=%v", show, active, c.state, f)
	}
	// Step several animation frames so the spring actually expands away from idle.
	for i := 0; i < 10; i++ {
		*now = now.Add(hudActiveTickInterval)
		c.advanceLocked(*now, dragPollState{MouseDown: true, ChangeCount: 12, HasFiles: true}, m)
	}
	if c.animH.pos <= m.BarHeight+10 {
		t.Fatalf("expected notch height to expand above barH=%v, got %v", m.BarHeight, c.animH.pos)
	}
	if snap := c.snapshot(); snap.dropLabel != "放入暂存区" {
		t.Fatalf("drag label = %q, want 放入暂存区", snap.dropLabel)
	}
	// Panel width must always include 2 * ear radius padding.
	if f.W != int(math.Round(float64(m.NotchWidth+2*hudEarRadius))) {
		t.Fatalf("initial panel width = %d, want notch+%d", f.W, int(2*hudEarRadius))
	}

	// Hover enters -> magnetic highlight + alignment haptic once.
	c.reportDropHover(true)
	c.reportDropHover(true) // duplicate should not refire haptic
	if c.state != stateHovering {
		t.Fatalf("expected stateHovering, got %v", c.state)
	}
	if len(*haptics) != 1 || (*haptics)[0] != hapticAlignment {
		t.Fatalf("expected single alignment haptic, got %v", *haptics)
	}
	if snap := c.snapshot(); snap.dropLabel != "松开以放入暂存区" {
		t.Fatalf("hover label = %q, want 松开以放入暂存区", snap.dropLabel)
	}

	// Hover leaves -> back to dragging.
	c.reportDropHover(false)
	if c.state != stateDragging {
		t.Fatalf("expected stateDragging after leaving hover, got %v", c.state)
	}

	// Release outside notch -> immediate collapse without checkmark, then hidden.
	*now = now.Add(100 * time.Millisecond)
	c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 12}, m)
	if c.state != stateCollapsing {
		t.Fatalf("expected stateCollapsing on cancel, got %v", c.state)
	}
	var hidden bool
	for i := 0; i < 60; i++ {
		*now = now.Add(hudActiveTickInterval)
		_, _, h, _, _, _, _ := c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 12}, m)
		if h {
			hidden = true
			break
		}
	}
	if !hidden || c.state != stateHidden || c.shown {
		t.Fatalf("expected notch to hide after collapse, hidden=%v state=%v shown=%v", hidden, c.state, c.shown)
	}
}

func TestDropConfirmationAddedAndAlreadyStaged(t *testing.T) {
	c, svc, now, haptics := newTestController(t, "zh-CN")
	m := testNotchMetrics()

	// Seed confirm with 1 new file.
	c.metrics = m
	c.enterConfirmLocked(confirmAdded, 1, *now)
	if snap := c.snapshot(); snap.confirmLabel != "已放入暂存区" {
		t.Fatalf("single-file confirm label = %q, want 已放入暂存区", snap.confirmLabel)
	}

	// Multi-file confirm label.
	c.enterConfirmLocked(confirmAdded, 3, *now)
	if snap := c.snapshot(); snap.confirmLabel != "已放入 3 个文件" {
		t.Fatalf("multi-file confirm label = %q, want 已放入 3 个文件", snap.confirmLabel)
	}

	// Already-staged confirm label & hold.
	c.enterConfirmLocked(confirmAlready, 0, *now)
	if snap := c.snapshot(); snap.confirmLabel != "已在暂存区" {
		t.Fatalf("already-staged label = %q, want 已在暂存区", snap.confirmLabel)
	}

	// Bounce curve peaks above 1.0 and settles back to 1.0.
	sx, sy := confirmationBounceScale(hudBounceDuration / 5)
	if sx <= 1.0 || sy <= 1.0 {
		t.Fatalf("expected bounce overshoot > 1.0, got sx=%v sy=%v", sx, sy)
	}
	sxEnd, syEnd := confirmationBounceScale(hudBounceDuration)
	if sxEnd != 1.0 || syEnd != 1.0 {
		t.Fatalf("expected settled scale 1.0, got sx=%v sy=%v", sxEnd, syEnd)
	}

	// Drop dedup: submitDroppedRefs marks lastOwnDropAt so EventAdded won't reset confirmation.
	c.state = stateDragging
	c.shown = true
	c.submitDroppedRefs([]spacepkg.Ref{{HostID: provider.LocalHostID, Path: "/tmp/one.txt", Name: "one.txt"}})
	// Wait briefly for async AddRefs to complete.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		pending := c.pendingDrop
		c.mu.Unlock()
		if !pending {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.mu.Lock()
	gotKind, gotCount, start := c.confirmKind, c.confirmCount, c.confirmStart
	c.mu.Unlock()
	if gotKind != confirmAdded || gotCount != 1 {
		t.Fatalf("after first drop: kind=%v count=%d", gotKind, gotCount)
	}

	// Immediate EventAdded within dedup window must be ignored.
	*now = now.Add(100 * time.Millisecond)
	c.onEvent(spacepkg.Event{Kind: spacepkg.EventAdded, Added: 2, At: *now})
	c.mu.Lock()
	if !c.confirmStart.Equal(start) || c.confirmCount != 1 {
		t.Fatalf("duplicate EventAdded should have been deduped, got count=%d", c.confirmCount)
	}
	c.mu.Unlock()

	// Dropping the exact same ref again switches to confirmAlready.
	*now = now.Add(time.Second)
	c.submitDroppedRefs([]spacepkg.Ref{{HostID: provider.LocalHostID, Path: "/tmp/one.txt", Name: "one.txt"}})
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		pending := c.pendingDrop
		c.mu.Unlock()
		if !pending {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.mu.Lock()
	if c.confirmKind != confirmAlready {
		t.Fatalf("expected confirmAlready for duplicate drop, got %v", c.confirmKind)
	}
	c.mu.Unlock()

	// Verify item persisted in Space service.
	items, err := svc.List(context.Background())
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 staged item, got %d err=%v", len(items), err)
	}
	if len(*haptics) == 0 {
		t.Fatalf("expected haptic feedback on drop")
	}
}

func TestExternalEventAddedShowsConfirmationFromHidden(t *testing.T) {
	c, _, now, haptics := newTestController(t, "en")
	c.onEvent(spacepkg.Event{Kind: spacepkg.EventAdded, Added: 1, At: *now})
	if c.state != stateConfirming || c.confirmKind != confirmAdded {
		t.Fatalf("expected external EventAdded to enter confirmAdded, got state=%v kind=%v", c.state, c.confirmKind)
	}
	if snap := c.snapshot(); snap.confirmLabel != "Added to Staging Area" {
		t.Fatalf("en added label = %q, want Added to Staging Area", snap.confirmLabel)
	}
	if len(*haptics) != 1 || (*haptics)[0] != hapticSuccess {
		t.Fatalf("expected hapticSuccess, got %v", *haptics)
	}

	// After hold expiry, transitions to collapsing and then hidden.
	m := testNotchMetrics()
	c.advanceLocked(*now, dragPollState{}, m) // first frame shown
	for i := 0; i < 10; i++ {
		*now = now.Add(hudActiveTickInterval)
		c.advanceLocked(*now, dragPollState{}, m)
	}
	*now = now.Add(hudConfirmAddedHold)
	c.advanceLocked(*now, dragPollState{}, m)
	if c.state != stateCollapsing {
		t.Fatalf("expected stateCollapsing after confirm hold, got %v", c.state)
	}
}

func TestReduceMotionSnapsWithoutBounce(t *testing.T) {
	c, _, now, _ := newTestController(t, "en")
	c.reduceMotionF = func() bool { return true }
	c.reduceMotion = true
	m := testNotchMetrics()

	c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 1}, m)
	*now = now.Add(50 * time.Millisecond)
	_, show, _, f, _, _, _ := c.advanceLocked(*now, dragPollState{MouseDown: true, ChangeCount: 2, HasFiles: true}, m)
	if !show || f == nil {
		t.Fatal("expected show under Reduce Motion")
	}
	wantW := int(math.Round(float64(hudDragW + 2*hudEarRadius)))
	wantH := int(math.Round(float64(hudDragH)))
	if f.W != wantW || f.H != wantH {
		t.Fatalf("Reduce Motion must snap immediately to %dx%d, got %dx%d", wantW, wantH, f.W, f.H)
	}

	cp, mp := checkDrawProgress(10*time.Millisecond, true)
	if cp != 1 || mp != 1 {
		t.Fatalf("Reduce Motion check draw must be instant (1,1), got (%v,%v)", cp, mp)
	}
}

func TestFrameCentersOnOffsetNotchedScreen(t *testing.T) {
	c, _, _, _ := newTestController(t, "en")
	c.metrics = screenMetrics{
		HasNotch:   true,
		NotchWidth: 180,
		BarHeight:  32,
		AppKitX:    -1512,
		AppKitY:    100,
		ScreenW:    1512,
		ScreenH:    982,
	}
	f := c.frameForLocked(264, 94)
	wantW := int(264 + 2*hudEarRadius)
	wantX := -1512 + (1512-wantW)/2
	wantY := 100 + 982 - 94
	if f.W != wantW || f.H != 94 || f.X != wantX || f.Y != wantY {
		t.Fatalf("frame = %+v, want X=%d Y=%d W=%d H=94", f, wantX, wantY, wantW)
	}
}

func TestSetEnabledFalseStaysHiddenAndCancelsActive(t *testing.T) {
	c, _, now, haptics := newTestController(t, "zh-CN")
	m := testNotchMetrics()

	// Start dragging so panel becomes visible.
	c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 1}, m)
	*now = now.Add(50 * time.Millisecond)
	_, show, _, _, _, _, _ := c.advanceLocked(*now, dragPollState{MouseDown: true, ChangeCount: 2, HasFiles: true}, m)
	if !show || !c.shown || c.state != stateDragging {
		t.Fatalf("expected active dragging state, got show=%v shown=%v state=%v", show, c.shown, c.state)
	}

	// Disabling hides immediately and ignores future drags/events.
	c.SetEnabled(false)
	if c.shown || c.state != stateHidden {
		t.Fatalf("expected hidden after SetEnabled(false), got shown=%v state=%v", c.shown, c.state)
	}
	*now = now.Add(50 * time.Millisecond)
	_, show, _, _, _, active, _ := c.advanceLocked(*now, dragPollState{MouseDown: true, ChangeCount: 3, HasFiles: true}, m)
	if show || active || c.state != stateHidden {
		t.Fatalf("disabled controller must ignore drags, got show=%v active=%v state=%v", show, active, c.state)
	}
	c.onEvent(spacepkg.Event{Kind: spacepkg.EventAdded, Added: 1, At: *now})
	c.NotifyAlreadyStaged()
	if c.state != stateHidden || len(*haptics) != 0 {
		t.Fatalf("disabled controller must ignore confirm events, got state=%v haptics=%v", c.state, *haptics)
	}
}

func TestViewClearsRootThemeBackground(t *testing.T) {
	c, _, _, _ := newTestController(t, "zh-CN")
	c.metrics = testNotchMetrics()
	c.state = stateDragging
	c.animRadius.set(hudDragRadius)
	var seenBg ui.Color
	tt := ui.NewTester(func(ctx *ui.Context) {
		c.View(ctx)
		seenBg = ctx.Theme().Background
	}, 292, 94)
	tt.Frame()
	if seenBg.A != 0 {
		t.Fatalf("expected root theme background to be transparent, got %+v", seenBg)
	}
}

func TestStagingOriginDragSuppressesHUD(t *testing.T) {
	c, _, now, _ := newTestController(t, "zh-CN")
	m := testNotchMetrics()
	c.advanceLocked(*now, dragPollState{MouseDown: false, ChangeCount: 1}, m)
	_, show, _, _, _, active, _ := c.advanceLocked(now.Add(50*time.Millisecond), dragPollState{MouseDown: true, ChangeCount: 2, HasFiles: true, FromStaging: true}, m)
	if show || active || c.state != stateHidden || c.shown {
		t.Fatalf("drag from staging area must not show HUD: show=%v active=%v state=%v shown=%v", show, active, c.state, c.shown)
	}
	// The same drag session stays suppressed on subsequent frames.
	_, show, _, _, _, active, _ = c.advanceLocked(now.Add(100*time.Millisecond), dragPollState{MouseDown: true, ChangeCount: 2, HasFiles: true, FromStaging: true}, m)
	if show || active || c.state != stateHidden || c.shown {
		t.Fatalf("subsequent staging drag frame showed HUD: show=%v active=%v state=%v", show, active, c.state)
	}
}

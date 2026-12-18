package spacehud

import (
	"context"
	"testing"
	"time"

	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/store"
)

func TestHoverIntentAndLeaveGrace(t *testing.T) {
	c := New(Options{Language: "zh-CN"})
	t0 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	c.nowFn = func() time.Time { return t0 }
	c.metrics = screenMetrics{HasNotch: true, NotchWidth: 180, BarHeight: 36}
	c.active = []spacepkg.Item{{ID: "a", Name: "a.txt"}}
	c.reportHover(true)
	c.advanceHoverLocked(t0.Add(50 * time.Millisecond))
	if c.expanded {
		t.Fatal("must not expand before hover intent delay")
	}
	c.advanceHoverLocked(t0.Add(130 * time.Millisecond))
	if !c.expanded {
		t.Fatal("expected expand after hover intent delay")
	}
	t1 := t0.Add(time.Second)
	c.nowFn = func() time.Time { return t1 }
	c.reportHover(false)
	c.advanceHoverLocked(t1.Add(100 * time.Millisecond))
	if !c.expanded {
		t.Fatal("must keep expanded during leave grace")
	}
	c.advanceHoverLocked(t1.Add(250 * time.Millisecond))
	if c.expanded {
		t.Fatal("expected collapse after leave grace")
	}
}

func TestTargetSizeNotchAmbientConfirmAndExpanded(t *testing.T) {
	c := New(Options{Language: "zh-CN"})
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	c.nowFn = func() time.Time { return now }
	c.metrics = screenMetrics{HasNotch: true, NotchWidth: 180, BarHeight: 36}
	c.active = []spacepkg.Item{{ID: "a", Name: "a.txt"}, {ID: "b", Name: "b.txt"}}

	ambientW, ambientH := c.targetSizeLocked(now)
	if ambientH != 36 || ambientW <= 180 {
		t.Fatalf("ambient size = %vx%v", ambientW, ambientH)
	}
	if label, _ := c.rightLabelLocked(now); label != "2 个内容待处理" {
		t.Fatalf("ambient label = %q", label)
	}

	// Confirmation shows the added batch count and widens the pill.
	c.confirmCount = 3
	c.confirmUntil = now.Add(hudConfirmHold)
	confirmW, _ := c.targetSizeLocked(now)
	if confirmW <= ambientW {
		t.Fatalf("confirmation width %v should exceed ambient %v", confirmW, ambientW)
	}
	if label, _ := c.rightLabelLocked(now); label != "3 个文件已添加至暂存区" {
		t.Fatalf("confirm label = %q", label)
	}

	c.expanded = true
	expW, expH := c.targetSizeLocked(now)
	if expW < hudExpandedMin || expH != 36+2*hudRowH+hudBodyExtra {
		t.Fatalf("expanded size = %vx%v", expW, expH)
	}

	// After confirmation hold, the label settles back to pending count.
	c.expanded = false
	afterW, _ := c.targetSizeLocked(now.Add(hudConfirmHold))
	if afterW != ambientW {
		t.Fatalf("settled width = %v, want ambient %v", afterW, ambientW)
	}

	// Notchless fallback always uses the wider symmetric capsule minimum.
	c.metrics = screenMetrics{HasNotch: false, BarHeight: 36, MenuBarHeight: 24}
	c.expanded = false
	fbW, fbH := c.targetSizeLocked(now)
	if fbW < 240 || fbH != 36 {
		t.Fatalf("fallback size = %vx%v", fbW, fbH)
	}
}

func TestOnEventSetsConfirmationAndExpiryReadsLastAdd(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := spacepkg.New(st, t.TempDir())
	c := New(Options{Language: "en", Service: svc})
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	c.nowFn = func() time.Time { return now }
	svc.SetClock(func() time.Time { return now })
	if _, err := svc.AddRefs(context.Background(), []spacepkg.Ref{{HostID: "local", Path: "/a", Name: "a.txt"}}); err != nil {
		t.Fatal(err)
	}
	c.onEvent(spacepkg.Event{Kind: spacepkg.EventAdded, At: now, Added: 1})
	c.mu.Lock()
	if c.confirmCount != 1 || !c.confirmUntil.Equal(now.Add(hudConfirmHold)) {
		t.Fatalf("confirm state = %d / %v", c.confirmCount, c.confirmUntil)
	}
	group, ok := spacepkg.ActiveBurst(c.items, now.Add(4*time.Minute), spacepkg.BurstGap, spacepkg.ActiveWindow)
	if !ok || len(group.Items) != 1 {
		t.Fatalf("active burst at +4m = %+v, %v", group, ok)
	}
	if _, ok := spacepkg.ActiveBurst(c.items, now.Add(5*time.Minute), spacepkg.BurstGap, spacepkg.ActiveWindow); ok {
		t.Fatal("active burst should be hidden at five minutes")
	}
	c.mu.Unlock()
}

func TestTriggerOpenCollapsesAndCallsOpener(t *testing.T) {
	c := New(Options{Language: "en"})
	opened := make(chan struct{}, 1)
	c.openFn = func() { opened <- struct{}{} }
	c.expanded = true
	c.hovered = true
	c.confirmCount = 2
	c.confirmUntil = time.Now().Add(time.Minute)
	c.triggerOpen()
	c.mu.Lock()
	if c.expanded || c.hovered || c.confirmCount != 0 {
		t.Fatalf("state after open = expanded %v hovered %v confirm %d", c.expanded, c.hovered, c.confirmCount)
	}
	c.mu.Unlock()
	select {
	case <-opened:
	case <-time.After(time.Second):
		t.Fatal("opener was not called")
	}
}

func TestHUDRadii(t *testing.T) {
	notch := hudRadii(true, true, 18)
	if notch[0] != 0 || notch[1] != 0 || notch[2] != 18 || notch[3] != 18 {
		t.Fatalf("notch radii = %v, want square top corners", notch)
	}
	notchCompact := hudRadii(true, false, 15)
	if notchCompact[0] != 0 || notchCompact[1] != 0 || notchCompact[2] != 15 || notchCompact[3] != 15 {
		t.Fatalf("compact notch radii = %v, want square top corners", notchCompact)
	}
	fallback := hudRadii(false, true, 18)
	for i, v := range fallback {
		if v != 18 {
			t.Fatalf("fallback radii[%d] = %v, want 18", i, v)
		}
	}
}

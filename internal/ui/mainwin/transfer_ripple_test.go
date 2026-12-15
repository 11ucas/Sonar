package mainwin

import (
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/egoist/mygo/ui"
)

func TestTransferRippleShaderCompiles(t *testing.T) {
	sh, err := getTransferRippleShader()
	if err != nil {
		t.Fatalf("expected transfer ripple Kage shader to compile cleanly, got error: %v", err)
	}
	if sh == nil {
		t.Fatalf("expected non-nil compiled transfer ripple shader")
	}
}

func TestTransferRippleLifecycleAndSettling(t *testing.T) {
	for _, tc := range []struct {
		name      string
		themeMode string
		kind      transferRippleKind
		origin    ui.Point
		hasOrigin bool
		midStep   time.Duration
		endStep   time.Duration
	}{
		{
			name:      "dark_upload_from_drop_origin",
			themeMode: "dark",
			kind:      rippleUpload,
			origin:    ui.Point{X: 620, Y: 340},
			hasOrigin: true,
			midStep:   320 * time.Millisecond,
			endStep:   900 * time.Millisecond,
		},
		{
			name:      "light_download_from_top_center",
			themeMode: "light",
			kind:      rippleDownload,
			hasOrigin: false,
			midStep:   340 * time.Millisecond,
			endStep:   900 * time.Millisecond,
		},
		{
			name:      "dark_complete_arrival_wave",
			themeMode: "dark",
			kind:      rippleComplete,
			hasOrigin: false,
			midStep:   240 * time.Millisecond,
			endStep:   700 * time.Millisecond,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, tt, _ := newMotionTestApp(t)
			app.SetThemeMode(tc.themeMode)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)

			restingImg := cloneImage(tt.Image())

			app.triggerTransferRipple(tc.kind, tc.origin, tc.hasOrigin)
			tt.Frame()
			if !tt.FramePending() {
				t.Fatalf("expected active ripple to schedule animation frames")
			}

			tt.Advance(tc.midStep)
			midImg := cloneImage(tt.Image())
			if imagesEqual(restingImg, midImg) {
				t.Fatalf("expected mid-wave ripple frame to visibly alter rendered pixels")
			}
			if !tt.FramePending() {
				t.Fatalf("expected ripple to remain animating mid-flight")
			}

			tt.Advance(tc.endStep)
			if tt.FramePending() {
				t.Fatalf("expected ripple animation to settle cleanly after duration")
			}
			if len(app.transferRipples) != 0 {
				t.Fatalf("expected expired ripples to be pruned, got %d remaining", len(app.transferRipples))
			}

			settledImg := cloneImage(tt.Image())
			if !imagesEqual(restingImg, settledImg) {
				t.Fatalf("expected settled frame after ripple completion to match resting frame")
			}
		})
	}
}

func TestTransferRippleOriginSmartFallback(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)

	// Simulate pointer hover inside window before a drag-drop cross-device transfer.
	tt.Move(480, 290)
	tt.Frame()
	if !app.hasLastWindowPointer {
		t.Fatalf("expected App.View to record pointer position inside window")
	}

	app.capturePendingTransferOrigin()
	pt, ok := app.consumePendingTransferOrigin()
	if !ok {
		t.Fatalf("expected captured pending transfer origin to be available")
	}
	if pt.X != 480 || pt.Y != 290 {
		t.Fatalf("expected captured origin (480, 290), got (%v, %v)", pt.X, pt.Y)
	}

	// Second consume without a new drag capture falls back to top-center (hasOrigin == false).
	if _, ok := app.consumePendingTransferOrigin(); ok {
		t.Fatalf("expected pending transfer origin to be cleared after consumption")
	}
}

func TestTransferRippleThrottleAndCap(t *testing.T) {
	app, _, _ := newMotionTestApp(t)

	// Rapid bursts within cooldown should coalesce into 1 ripple.
	app.triggerTransferRipple(rippleUpload, ui.Point{X: 300, Y: 200}, true)
	app.triggerTransferRipple(rippleUpload, ui.Point{X: 320, Y: 210}, true)
	if len(app.transferRipples) != 1 {
		t.Fatalf("expected cooldown to coalesce rapid bursts into 1 ripple, got %d", len(app.transferRipples))
	}

	// Bypass cooldown to verify max concurrent cap of transferRippleMaxActive (2).
	app.lastRippleTriggerAt = time.Now().Add(-time.Second)
	app.triggerTransferRipple(rippleDownload, ui.Point{}, false)
	app.lastRippleTriggerAt = time.Now().Add(-time.Second)
	app.triggerTransferRipple(rippleComplete, ui.Point{}, false)

	if len(app.transferRipples) != transferRippleMaxActive {
		t.Fatalf("expected concurrent ripples to be capped at %d, got %d", transferRippleMaxActive, len(app.transferRipples))
	}
	if app.transferRipples[len(app.transferRipples)-1].kind != rippleComplete {
		t.Fatalf("expected newest ripple to be retained when cap is exceeded")
	}
}

func TestTransferRippleReduceMotionAndTransparency(t *testing.T) {
	t.Run("reduce_motion_skips_ripple", func(t *testing.T) {
		app, tt, _ := newMotionTestApp(t)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()

		app.triggerTransferRipple(rippleUpload, ui.Point{X: 500, Y: 300}, true)
		tt.Frame()
		if len(app.transferRipples) != 0 {
			t.Fatalf("expected ReduceMotion to suppress transfer ripples, got %d", len(app.transferRipples))
		}
		if tt.FramePending() {
			t.Fatalf("expected no animation frames scheduled under ReduceMotion")
		}
	})

	t.Run("reduce_transparency_uses_vector_fallback", func(t *testing.T) {
		app, tt, _ := newMotionTestApp(t)
		tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
		tt.Frame()
		tt.Advance(200 * time.Millisecond)

		restingImg := cloneImage(tt.Image())
		app.triggerTransferRipple(rippleUpload, ui.Point{X: 500, Y: 300}, true)
		tt.Frame()
		if !tt.FramePending() {
			t.Fatalf("expected ReduceTransparency fallback ripple to animate")
		}

		tt.Advance(300 * time.Millisecond)
		midImg := cloneImage(tt.Image())
		if imagesEqual(restingImg, midImg) {
			t.Fatalf("expected ReduceTransparency fallback vector ring to render visibly")
		}

		tt.Advance(900 * time.Millisecond)
		if tt.FramePending() {
			t.Fatalf("expected ReduceTransparency fallback ripple to settle cleanly")
		}
	})
}

func TestTransferRippleSameHostDoesNotTrigger(t *testing.T) {
	app, _, tmp := newMotionTestApp(t)
	// Same-host drop delegates to move, never cross-device transfer ripple.
	app.handleDropToDir(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{tmp + "/alpha.txt"},
	}, provider.LocalHostID, tmp)
	if len(app.transferRipples) != 0 {
		t.Fatalf("expected same-host drop not to trigger cross-device ripple, got %d", len(app.transferRipples))
	}

	// Verify direction mapping helper covers all transfer directions.
	if rippleKindForDirection(transfer.DirectionUpload) != rippleUpload {
		t.Fatalf("expected upload direction to map to rippleUpload")
	}
	if rippleKindForDirection(transfer.DirectionDownload) != rippleDownload {
		t.Fatalf("expected download direction to map to rippleDownload")
	}
	if rippleKindForDirection(transfer.DirectionRemoteCopy) != rippleRemote {
		t.Fatalf("expected remote-to-remote direction to map to rippleRemote")
	}
}

func TestTransferRipplePassThroughInteractive(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)

	app.triggerTransferRipple(rippleUpload, ui.Point{X: 600, Y: 380}, true)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	// Clicking the sidebar toggle button underneath the active ripple must still work.
	if app.sidebarToggleBounds.W <= 0 || app.sidebarToggleBounds.H <= 0 {
		t.Fatalf("expected valid sidebar toggle bounds")
	}
	wasOpen := app.showSidebar
	cx := app.sidebarToggleBounds.X + app.sidebarToggleBounds.W/2
	cy := app.sidebarToggleBounds.Y + app.sidebarToggleBounds.H/2
	tt.ClickAt(cx, cy)
	tt.Frame()
	if app.showSidebar == wasOpen {
		t.Fatalf("expected PassThrough ripple overlay not to block clicks on underlying UI")
	}
}

package mainwin

import (
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func TestLiquidGlassControlMaterials(t *testing.T) {
	for _, p := range []theme.Palette{theme.Dark, theme.Light} {
		t.Run(p.Name, func(t *testing.T) {
			lens := glassLensIndicatorMaterial(p)
			if lens.Style != glass.Clear {
				t.Fatalf("lens style = %v, want glass.Clear", lens.Style)
			}
			if lens.Tint.A == 0 || lens.Tint.A == 255 {
				t.Fatalf("lens tint alpha = %d, want translucent", lens.Tint.A)
			}

			for _, kind := range []glassControlKind{
				glassControlNeutral,
				glassControlHover,
				glassControlElevated,
				glassControlAccent,
				glassControlDanger,
			} {
				mat := liquidGlassMaterialFor(p, kind, true)
				if mat.Style != glass.Regular {
					t.Fatalf("kind %d style = %v, want glass.Regular", kind, mat.Style)
				}
				if !mat.Interactive {
					t.Fatalf("kind %d expected Interactive=true", kind)
				}
				if mat.Tint.A == 0 || mat.Tint.A == 255 {
					t.Fatalf("kind %d tint alpha = %d, want translucent", kind, mat.Tint.A)
				}
			}

			for _, state := range []topbarControlState{
				topbarControlDefault,
				topbarControlHover,
				topbarControlAccent,
				topbarControlNeutralActive,
			} {
				mat := topbarControlGlassMaterialFor(p, state, true)
				if mat.Style != glass.Regular || !mat.Interactive || mat.Tint.A == 0 || mat.Tint.A == 255 {
					t.Fatalf("topbar state %d material = %+v, want interactive translucent Regular glass", state, mat)
				}
			}

			if _, ok := topbarTabGlassMaterialFor(p, false, false); ok {
				t.Fatal("inactive unhovered tab should not render a glass material")
			}
			if mat, ok := topbarTabGlassMaterialFor(p, true, false); !ok || !mat.Interactive {
				t.Fatalf("active tab material = (%+v, %v), want interactive glass", mat, ok)
			}
			if mat, ok := topbarTabGlassMaterialFor(p, false, true); !ok || !mat.Interactive {
				t.Fatalf("hovered tab material = (%+v, %v), want interactive glass", mat, ok)
			}

			fabMat := previewFABGlassMaterial(p)
			if fabMat.Style != glass.Regular || !fabMat.Interactive || fabMat.Tint.A == 0 || fabMat.Tint.A == 255 {
				t.Fatalf("preview FAB glass material = %+v, want interactive translucent Regular glass", fabMat)
			}
		})
	}
}

func TestLiquidGlassSpringSettleTimes(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts ui.SpringOptions
	}{
		{"switchKnobAnim", switchKnobAnim.Spring},
		{"glassLensSpringAnim", glassLensSpringAnim.Spring},
	} {
		settle := tc.opts.SettleTime()
		if settle < 100*time.Millisecond || settle > 260*time.Millisecond {
			t.Fatalf("%s settle time = %v, want between 100ms and 260ms", tc.name, settle)
		}
	}
}

func TestLiquidGlassSegmentedLensAndSwitchRender(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	beforeGrid := cloneImage(tt.Image())
	gridInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.grid_view"))
	if !ok {
		t.Fatal("expected grid view button")
	}
	tt.ClickAt(gridInfo.Bounds.X+gridInfo.Bounds.W/2, gridInfo.Bounds.Y+gridInfo.Bounds.H/2)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected view-mode glass lens transition to animate")
	}
	tt.Advance(60 * time.Millisecond)
	midGrid := cloneImage(tt.Image())
	tt.Advance(240 * time.Millisecond)
	afterGrid := cloneImage(tt.Image())
	if imagesEqual(beforeGrid, afterGrid) {
		t.Fatal("expected clicking grid view to change rendered topbar and workspace")
	}
	if imagesEqual(midGrid, afterGrid) {
		t.Fatal("expected traveling glass lens mid-flight frame to differ from settled frame")
	}
	if tt.FramePending() {
		t.Fatal("expected traveling glass lens spring animation to settle within 300ms")
	}

	// Open Settings and verify Liquid Glass switch lens transition & ReduceTransparency fallback.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)

	swInfo, ok := tt.AccessByRole(ui.RoleSwitch, app.t("settings.git_auto_tree"))
	if !ok {
		t.Fatal("expected settings switch")
	}
	tt.ClickAt(swInfo.Bounds.X+swInfo.Bounds.W/2, swInfo.Bounds.Y+swInfo.Bounds.H/2)
	tt.Frame()
	tt.Advance(55 * time.Millisecond)
	midSwitch := cloneImage(tt.Image())
	tt.Advance(230 * time.Millisecond)
	settledSwitch := cloneImage(tt.Image())
	if imagesEqual(midSwitch, settledSwitch) {
		t.Fatal("expected refracting switch knob mid-travel frame to differ from settled frame")
	}
	if tt.FramePending() {
		t.Fatal("expected Liquid Glass switch animation to settle cleanly")
	}
}

func TestPreviewFABUsesNativeGlassLogic(t *testing.T) {
	app := &App{}
	if app.previewFABUsesNativeGlass(nil) {
		t.Fatal("nil preview tab should not use native glass")
	}
	imgTab := &PreviewTab{
		Plan: preview.Plan{
			Kind:     preview.KindWebView,
			PluginID: "sonar.media",
			Entry:    provider.Entry{Path: "/tmp/photo.png", Name: "photo.png"},
		},
	}
	if !app.previewFABUsesNativeGlass(imgTab) {
		t.Fatal("headless media image preview without live WebView should use real refracting glass FAB")
	}
	app.testPreviewWebView = &mygo.WebView{}
	if app.previewFABUsesNativeGlass(imgTab) {
		t.Fatal("live WebView media image preview should use translucent WebView FAB surface")
	}
	inspectorTab := &PreviewTab{
		ShowInspector: true,
		Plan: preview.Plan{
			Kind:     preview.KindWebView,
			PluginID: "sonar.code",
			Entry:    provider.Entry{Path: "/tmp/main.go", Name: "main.go"},
		},
	}
	if !app.previewFABUsesNativeGlass(inspectorTab) {
		t.Fatal("native inspector view should use real refracting glass FAB")
	}
}

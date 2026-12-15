package mainwin

import (
	"image/color"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func opaqueModalPixel(t *testing.T, label string, img interface {
	At(x, y int) color.Color
}, x, y float32) (uint32, uint32, uint32, uint32) {
	t.Helper()
	r, g, b, a := img.At(int(x), int(y)).RGBA()
	return r >> 8, g >> 8, b >> 8, a >> 8
}

func requireOpaqueModalPanel(t *testing.T, label string, app *App, tt *ui.Tester, palette theme.Palette) {
	t.Helper()
	dialog, ok := tt.AccessByRole(ui.RoleDialog, "")
	if !ok {
		t.Fatalf("%s: expected a visible dialog panel", label)
	}
	img := tt.Image()
	if img == nil {
		t.Fatalf("%s: expected a rendered frame", label)
	}
	// Sample an empty corner of the panel body: inside the dialog bounds but
	// clear of the content's own opaque children. An opaque panel paints
	// BgElevated there; a glass panel lets the window behind it show through.
	points := [][2]float32{
		{dialog.Bounds.X + 6, dialog.Bounds.Y + 6},
		{dialog.Bounds.X + dialog.Bounds.W - 6, dialog.Bounds.Y + 6},
		{dialog.Bounds.X + 6, dialog.Bounds.Y + dialog.Bounds.H - 6},
		{dialog.Bounds.X + dialog.Bounds.W - 6, dialog.Bounds.Y + dialog.Bounds.H - 6},
	}
	wantR, wantG, wantB, wantA := palette.BgElevated.R, palette.BgElevated.G, palette.BgElevated.B, palette.BgElevated.A
	found := false
	for _, pt := range points {
		r, g, b, a := opaqueModalPixel(t, label, img, pt[0], pt[1])
		if a == 255 && closeRGB(r, g, b, uint32(wantR), uint32(wantG), uint32(wantB)) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("%s: no sampled panel pixel matches opaque BgElevated %#v (alpha %d, dialog bounds %v): panel is not opaque", label, palette.BgElevated, wantA, dialog.Bounds)
	}
}

func closeRGB(r, g, b, wantR, wantG, wantB uint32) bool {
	const tolerance = 2
	return absDiff(uint32(r), wantR) <= tolerance && absDiff(uint32(g), wantG) <= tolerance && absDiff(uint32(b), wantB) <= tolerance
}

func absDiff(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestQuickJumpUsesLiquidGlassAndAddHostModalIsOpaque(t *testing.T) {
	for _, mode := range []string{config.ThemeDark, config.ThemeLight} {
		t.Run(mode, func(t *testing.T) {
			app, tt, _ := newMotionTestApp(t)
			app.SetThemeMode(mode)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			palette := app.palette

			// Quick-Jump palette now uses real Liquid Glass refraction (720px wide).
			app.openQuickJump()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if !app.quickOpen {
				t.Fatal("expected Quick-Jump modal to open")
			}
			dialog, ok := tt.AccessByRole(ui.RoleDialog, "")
			if !ok {
				t.Fatal("quick-jump: expected a visible dialog panel")
			}
			if dialog.Bounds.W < 700 {
				t.Fatalf("quick-jump: expected expanded Liquid Glass dialog width >= 700, got %.1f", dialog.Bounds.W)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)

			// Add Device modal remains opaque.
			app.openAddHostModal()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if !app.addHostOpen {
				t.Fatal("expected Add Device modal to open (addHostOpen)")
			}
			if !tt.HasText(app.t("remote.title")) {
				t.Fatalf("expected Add Device modal title %q", app.t("remote.title"))
			}
			requireOpaqueModalPanel(t, "add-host", app, tt, palette)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if app.addHostOpen {
				t.Fatal("expected Escape to close Add Device modal")
			}

			// Default App Picker modal is opaque (no liquid glass blur).
			app.openAppPickerModal(config.DefaultAppCategoryImage)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if !app.appPickerOpen {
				t.Fatal("expected App Picker modal to open")
			}
			requireOpaqueModalPanel(t, "app-picker", app, tt, palette)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if app.appPickerOpen {
				t.Fatal("expected Escape to close App Picker modal")
			}

			// Native Tag Picker modal is opaque (no liquid glass blur).
			app.nativeTagPickerOpen = true
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			requireOpaqueModalPanel(t, "native-tags", app, tt, palette)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if app.nativeTagPickerOpen {
				t.Fatal("expected Escape to close Native Tag Picker modal")
			}
		})
	}
}

package mainwin

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func TestPopupGlassMaterialAndInteractiveColors(t *testing.T) {
	for _, p := range []theme.Palette{theme.Light, theme.Dark} {
		t.Run(p.Name, func(t *testing.T) {
			mat := popupGlassMaterial(p)
			if mat.Style != glass.Regular {
				t.Fatalf("popup glass style = %v, want regular", mat.Style)
			}
			if mat.Clarity != 0.3 {
				t.Fatalf("popup glass clarity = %v, want 0.3", mat.Clarity)
			}
			if mat.Tint.A == 0 || mat.Tint.A == 255 {
				t.Fatalf("popup glass tint alpha = %d, want translucent tint", mat.Tint.A)
			}

			hover := popupHoverBackground(p)
			selected := popupSelectedBackground(p)
			if hover.A == 0 || hover.A == 255 {
				t.Fatalf("popup hover alpha = %d, want translucent", hover.A)
			}
			if selected.A == 0 || selected.A == 255 {
				t.Fatalf("popup selected alpha = %d, want translucent", selected.A)
			}
			if hover.A >= selected.A {
				t.Fatalf("popup hover alpha %d should be lighter than selected alpha %d", hover.A, selected.A)
			}
			if border := popupGlassBorder(p); border.A == 0 || border.A == 255 {
				t.Fatalf("popup border alpha = %d, want translucent", border.A)
			}
		})
	}
}

func TestHasVisiblePreviewWebViewDetection(t *testing.T) {
	app, tt, tmp := newMotionTestApp(t)
	mdPath := filepath.Join(tmp, "notes.pdf")
	_ = os.WriteFile(mdPath, []byte("%PDF-1.4\n"), 0o644)
	app.loadTab(app.curTab())
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	tab := app.curTab()
	if tab == nil {
		t.Fatal("expected active tab")
	}
	mdEnt, ok := app.statEntryForPreview(provider.LocalHostID, mdPath)
	if !ok {
		t.Fatal("failed to stat notes.bin")
	}
	app.openFileInNewPreviewTab(mdEnt)
	tab.ShowPreview = true
	if pt := app.activePreviewTab(); pt != nil {
		pt.Plan = preview.Plan{Kind: preview.KindWebView, PluginID: "third.party", Entry: mdEnt}
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// Without a live window / test WebView, no OS WebView surface is mounted.
	if app.hasVisiblePreviewWebView() {
		t.Fatal("expected hasVisiblePreviewWebView() == false without a live window")
	}

	app.testPreviewWebView = &mygo.WebView{}
	if !app.hasVisiblePreviewWebView() {
		t.Fatal("expected hasVisiblePreviewWebView() == true when WebView preview is visible")
	}

	// Native Inspector replaces the WebView surface.
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("expected active preview tab")
	}
	pt.ShowInspector = true
	if app.hasVisiblePreviewWebView() {
		t.Fatal("expected hasVisiblePreviewWebView() == false when Inspector is active")
	}
	pt.ShowInspector = false

	// Closing preview removes the WebView surface.
	tab.ShowPreview = false
	if app.hasVisiblePreviewWebView() {
		t.Fatal("expected hasVisiblePreviewWebView() == false when preview is hidden")
	}

	// Image previews are native now: even with a test WebView available they
	// never mount a live WebView surface.
	imgPath := filepath.Join(tmp, "photo.png")
	_ = os.WriteFile(imgPath, []byte("not-a-real-png"), 0o644)
	tab.ShowPreview = true
	imgEnt, ok := app.statEntryForPreview(provider.LocalHostID, imgPath)
	if !ok {
		t.Fatal("failed to stat photo.png")
	}
	app.openFileInNewPreviewTab(imgEnt)
	pt = app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNativeImage {
		t.Fatalf("expected native image preview tab, got %+v", pt)
	}
	if pt.needsWebView() || app.hasVisiblePreviewWebView() {
		t.Fatal("native image preview must not mount a WebView surface")
	}
	pt.ShowInspector = true
	if app.hasVisiblePreviewWebView() {
		t.Fatal("expected hasVisiblePreviewWebView() == false when image Inspector is active")
	}
}

func compositeOverColor(img *image.RGBA, x, y int, bg ui.Color) (uint8, uint8, uint8, uint8) {
	o := img.PixOffset(x, y)
	sr, sg, sb, sa := uint32(img.Pix[o]), uint32(img.Pix[o+1]), uint32(img.Pix[o+2]), uint32(img.Pix[o+3])
	inv := 255 - sa
	r := uint8((sr*255 + uint32(bg.R)*inv + 127) / 255)
	g := uint8((sg*255 + uint32(bg.G)*inv + 127) / 255)
	b := uint8((sb*255 + uint32(bg.B)*inv + 127) / 255)
	return r, g, b, uint8(sa)
}

func TestPopupMenuAndQuickJumpAvoidWebViewHoleSeam(t *testing.T) {
	for _, mode := range []string{config.ThemeLight, config.ThemeDark} {
		t.Run(mode, func(t *testing.T) {
			app, tt, tmp := newMotionTestApp(t)
			app.SetThemeMode(mode)
			// A PDF plugin page keeps a WebView preview surface (Markdown, images,
			// code, JSON and CSV are native now) so the WebView OpHole seam is still exercised.
			photoPath := filepath.Join(tmp, "note.pdf")
			_ = os.WriteFile(photoPath, []byte("%PDF-1.4\n"), 0o644)
			app.reloadVisibleTabs()
			app.testPreviewWebView = &mygo.WebView{}
			tab := app.curTab()
			photoEnt, ok := app.statEntryForPreview(provider.LocalHostID, photoPath)
			if !ok {
				t.Fatal("failed to stat note.bin")
			}
			app.openFileInNewPreviewTab(photoEnt)
			if pt := app.activePreviewTab(); pt != nil {
				pt.Plan = preview.Plan{Kind: preview.KindWebView, PluginID: "third.party", Entry: photoEnt}
			}
			tab.ShowPreview = true
			tt.Frame()
			tt.Advance(320 * time.Millisecond)

			img := tt.Image()
			// Locate the WebView OpHole by finding a row with a wide transparent run.
			holeRow, holeStartX := -1, -1
			for y := 0; y < img.Bounds().Dy() && holeRow < 0; y++ {
				run := 0
				for x := 300; x < img.Bounds().Dx()-40; x++ {
					if img.RGBAAt(x, y).A == 0 {
						run++
						if run >= 80 {
							holeRow, holeStartX = y, x-run+1
							break
						}
					} else {
						run = 0
					}
				}
			}
			if holeRow < 0 {
				t.Fatal("expected a wide WebView OpHole in the preview pane")
			}

			// Right-click just left of the WebView boundary inside the hole's vertical
			// span so the context menu straddles the native file list and the OpHole.
			clickX := float32(holeStartX) - 60
			if clickX < 60 {
				clickX = 60
			}
			tt.RightClickAt(clickX, float32(holeRow)+20)
			tt.Frame()
			tt.Advance(250 * time.Millisecond)

			menu, ok := tt.AccessByRole(ui.RoleMenu, "")
			if !ok {
				t.Fatal("expected PopoverMenu to open")
			}
			if menu.Bounds.X >= float32(holeStartX) || menu.Bounds.X+menu.Bounds.W <= float32(holeStartX)+30 {
				t.Fatalf("expected menu %+v to straddle WebView boundary at x=%d", menu.Bounds, holeStartX)
			}

			// Sample inside the top padding strip of the menu panel on both sides of the boundary.
			img = tt.Image()
			sampleY := int(menu.Bounds.Y + 3)
			leftX := int(menu.Bounds.X + 8)
			midRightX := holeStartX + 20
			farRightX := int(menu.Bounds.X + menu.Bounds.W - 8)
			pageBg := app.palette.BgCanvas

			lr, lg, lb, la := compositeOverColor(img, leftX, sampleY, pageBg)
			mr, mg, mb, ma := compositeOverColor(img, midRightX, sampleY, pageBg)
			rr, rg, rb, ra := compositeOverColor(img, farRightX, sampleY, pageBg)

			if la != 255 {
				t.Fatalf("left menu pixel over native canvas should be opaque after blending, got alpha=%d", la)
			}
			if ma == 0 || ma == 255 {
				t.Fatalf("right menu pixel over WebView hole should be translucent (0 < a < 255), got alpha=%d", ma)
			}
			// Right-side samples sit over the same WebView hole and must match tightly;
			// left-side may sit over a hovered/selected row tint (~2-4 RGB units).
			if !closeRGB(uint32(mr), uint32(mg), uint32(mb), uint32(rr), uint32(rg), uint32(rb)) {
				t.Fatalf("right menu surface varies over WebView hole: midRight=(%d,%d,%d a=%d) farRight=(%d,%d,%d a=%d)",
					mr, mg, mb, ma, rr, rg, rb, ra)
			}
			if absDiff(uint32(lr), uint32(mr)) > 8 || absDiff(uint32(lg), uint32(mg)) > 8 || absDiff(uint32(lb), uint32(mb)) > 8 {
				t.Fatalf("menu surface differs across WebView boundary: left=(%d,%d,%d) midRight=(%d,%d,%d a=%d) farRight=(%d,%d,%d a=%d)",
					lr, lg, lb, mr, mg, mb, ma, rr, rg, rb, ra)
			}

			// Under ReduceTransparency, the panel must settle to fully opaque across both sides.
			tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			img = tt.Image()
			if a := img.RGBAAt(midRightX, sampleY).A; a != 255 {
				t.Fatalf("expected opaque panel under ReduceTransparency, got alpha=%d", a)
			}
			tt.SetPreferences(ui.Preferences{})
			tt.CloseMenu()
			tt.Frame()
			tt.Advance(220 * time.Millisecond)

			// Quick-Jump modal also straddles the WebView boundary cleanly without dark-grey tearing.
			app.openQuickJump()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			dialog, ok := tt.AccessByRole(ui.RoleDialog, "")
			if !ok {
				t.Fatal("expected Quick-Jump dialog")
			}
			img = tt.Image()
			qy := int(dialog.Bounds.Y + dialog.Bounds.H - 6)
			qLeftX := int(dialog.Bounds.X + 20)
			qRightX := holeStartX + 40
			qlr, qlg, qlb, _ := compositeOverColor(img, qLeftX, qy, pageBg)
			qrr, qrg, qrb, qra := compositeOverColor(img, qRightX, qy, pageBg)
			if qra == 0 || qra == 255 {
				t.Fatalf("expected translucent Quick-Jump shell over WebView hole, got alpha=%d", qra)
			}
			// Left side has 30% dark backdrop mixed in; tolerance allows that subtle backdrop difference
			// while rejecting the opaque ~130-level dark-grey shader hole seam.
			if absDiff(uint32(qlr), uint32(qrr)) > 16 || absDiff(uint32(qlg), uint32(qrg)) > 16 || absDiff(uint32(qlb), uint32(qrb)) > 16 {
				t.Fatalf("Quick-Jump shell differs sharply across WebView boundary: left=(%d,%d,%d) right=(%d,%d,%d)",
					qlr, qlg, qlb, qrr, qrg, qrb)
			}
		})
	}
}

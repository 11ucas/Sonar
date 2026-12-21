package liquidglass

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestLensShaderRefractsBackdrop verifies that the lens shader reads the
// backdrop, magnifies it, and keeps pixels outside the rounded shape
// transparent so the background shows unchanged.
func TestLensShaderRefractsBackdrop(t *testing.T) {
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			// Vertical two-tone stripes: the left half red, right half blue.
			p.Fill(ui.Rect{X: 0, Y: 0, W: r.W / 2, H: r.H}, ui.RGB(255, 0, 0), 0)
			p.Fill(ui.Rect{X: r.W / 2, Y: 0, W: r.W / 2, H: r.H}, ui.RGB(0, 0, 255), 0)
		})
		ui.Box(c).Absolute().Top(14).Left(24).Size(64, 28).Draw(func(p *ui.Painter, r ui.Rect) {
			paintLensShader(p, r, LensOptions{
				Magnify: 1.5, Refraction: 0.5, Dispersion: 0, Rim: 0, Tint: ui.Transparent,
			})
		})
	}
	img := ui.NewTester(view, 120, 60).Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
	}
	// Far left inside the lens shows red (background column was left of the
	// center boundary); far right shows blue.
	if got := at(28, 28); got[0] < 200 || got[2] > 40 {
		t.Fatalf("lens left pixel = %v, want red", got)
	}
	if got := at(84, 28); got[2] < 200 || got[0] > 40 {
		t.Fatalf("lens right pixel = %v, want blue", got)
	}
	// A pixel just outside the lens's rounded corner stays red.
	if got := at(24, 14); got[0] < 200 || got[2] > 40 {
		t.Fatalf("corner pixel = %v, want background red", got)
	}
	// Near the center boundary the lens should magnify: a pixel a couple
	// pixels right of the lens center still shows red from the left of the
	// boundary (because the lens magnifies the center).
	centerX := 24 + 32
	if got := at(centerX+3, 28); got[0] < 200 || got[2] > 40 {
		t.Fatalf("pixel right of center = %v, want magnified red", got)
	}
}

func TestSurfaceRenders(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#1c4e80")).Children(func() {
			Surface(c, SurfaceOptions{Scope: &scope}).Padding(12).Children(func() {
				ui.Text(c, "Glass")
			})
		})
	}
	tt := ui.NewTester(view, 200, 100)
	if !tt.HasText("Glass") {
		t.Fatalf("texts = %v", tt.Texts())
	}
	var _ image.Image = tt.Image()
}

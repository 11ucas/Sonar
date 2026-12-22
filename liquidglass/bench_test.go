package liquidglass

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func lensView(c *ui.Context) {
	ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: 0, Y: 0, W: r.W / 2, H: r.H}, ui.RGB(255, 60, 60), 0)
		p.Fill(ui.Rect{X: r.W / 2, Y: 0, W: r.W / 2, H: r.H}, ui.RGB(60, 120, 255), 0)
	})
	ui.Box(c).Absolute().Top(14).Left(24).Size(64, 28).Draw(func(p *ui.Painter, r ui.Rect) {
		paintLensShader(p, r, LensOptions{})
	})
}

func BenchmarkLensShaderFrame(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		img := ui.NewTester(lensView, 120, 60).Image()
		_ = img.Bounds()
	}
}

func BenchmarkSegmentedFrame(b *testing.B) {
	sel := 1
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Width(360).Children(func() {
			Segmented(c, &sel, []string{"Day", "Week", "Month"}, SegmentedOptions{Scope: &scope})
		})
	}
	b.ReportAllocs()
	for range b.N {
		img := ui.NewTester(view, 420, 120).Image()
		_ = img.Bounds()
	}
}

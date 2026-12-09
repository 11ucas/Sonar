package mainwin

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const popupGlassClarity float32 = 0.3

var tooltipGlassTint = ui.RGBA(20, 21, 24, 184)

func popupGlassMaterial() glass.Glass {
	return glass.Glass{Clarity: popupGlassClarity}
}

func styleGlassPanel(panel ui.Element) {
	panel.Material(popupGlassMaterial()).BorderWidth(0).NoShadow()
}

// glassTooltip replaces the theme's opaque tooltip with the shared dark glass
// one while keeping the anchor's accessible description.
func (a *App) glassTooltip(c *ui.Context, anchor ui.Element, text string) ui.Element {
	if text == "" {
		return anchor
	}
	anchor.Description(text)
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		tip.MaxWidth(320).Padding(4, 8).Radius(7).
			Material(glass.Glass{Tint: tooltipGlassTint}).
			BorderWidth(0).NoShadow().Children(func() {
			ui.Text(c, text).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 243))
		})
	})
	return anchor
}

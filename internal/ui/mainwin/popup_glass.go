package mainwin

import (
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const popupGlassClarity float32 = 0.3

var tooltipGlassTint = ui.RGBA(20, 21, 24, 184.0/255.0)

func popupGlassMaterial(p theme.Palette) glass.Glass {
	tint := ui.RGBA(255, 255, 255, 90.0/255.0)
	if p.Dark {
		tint = ui.RGBA(20, 21, 24, 115.0/255.0)
	}
	return glass.Glass{Clarity: popupGlassClarity, Tint: tint}
}

func popupHoverBackground(p theme.Palette) ui.Color {
	if p.Dark {
		return ui.RGBA(255, 255, 255, 0.055)
	}
	return ui.RGBA(0, 0, 0, 0.055)
}

func popupSelectedBackground(p theme.Palette) ui.Color {
	if p.Dark {
		return ui.RGBA(255, 255, 255, 0.095)
	}
	return ui.RGBA(0, 0, 0, 0.09)
}

func popupGlassBorder(p theme.Palette) ui.Color {
	if p.Dark {
		return ui.RGBA(255, 255, 255, 0.14)
	}
	return ui.RGBA(0, 0, 0, 0.11)
}

func (a *App) styleGlassPanel(panel ui.Element) {
	panel.Material(popupGlassMaterial(a.palette)).
		Border(1, popupGlassBorder(a.palette)).
		NoShadow()
}

func (a *App) stylePopupMenuItem(item ui.Element) {
	item.Transition(hoverColorTransition)
	if item.Highlighted() {
		item.Background(popupHoverBackground(a.palette))
	}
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
			Border(1, ui.RGBA(255, 255, 255, 0.14)).NoShadow().Children(func() {
			ui.Text(c, text).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.95))
		})
	})
	return anchor
}

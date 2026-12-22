// Package glassui adapts Sonar's design tokens and desktop preferences to
// the standalone server-independent liquid glass component module.
package glassui

import (
	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// Scope returns a liquidglass.GlassScope matching Sonar's monochrome palette
// and the user's Reduce Motion and Reduce Transparency preferences.
func Scope(p theme.Palette, prefs ui.Preferences) lg.GlassScope {
	th := lg.DefaultTheme(p.Dark)
	th.SurfaceTint = ui.RGBA(246, 247, 250, 0.58)
	th.ClearTint = ui.RGBA(255, 255, 255, 0.72)
	if p.Dark {
		th.SurfaceTint = ui.RGBA(34, 36, 42, 0.46)
		th.ClearTint = ui.RGBA(255, 255, 255, 0.14)
	}
	th.Accent = p.TechBlue
	th.AccentText = ui.Hex("#FFFFFF")
	th.Text = p.TextPrimary
	th.TextMuted = p.TextSecondary
	th.Border = p.BorderDefault
	th.Danger = p.AccentDanger
	th.Overlay = ui.RGBA(0, 0, 0, 0.30)
	return lg.GlassScope{
		Theme:              th,
		ReduceMotion:       prefs.ReduceMotion,
		ReduceTransparency: prefs.ReduceTransparency,
	}
}

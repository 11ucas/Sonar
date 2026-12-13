package mainwin

import (
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	topbarControlSize       float32 = 30
	topbarSegmentItemHeight float32 = 24
	topbarTabHeight         float32 = 30
	topbarTabCloseSize      float32 = 18
	topbarShadowOffsetY     float32 = 2
	topbarShadowBlur        float32 = 8
)

type topbarSurface struct {
	fill   ui.Color
	border ui.Color
	shadow ui.Color
}

type topbarControlState uint8

const (
	topbarControlDefault topbarControlState = iota
	topbarControlHover
	topbarControlAccent
	topbarControlNeutralActive
)

type topbarControlStyle struct {
	surface    topbarSurface
	foreground ui.Color
}

type topbarButtonState uint8

const (
	topbarButtonDefault topbarButtonState = iota
	topbarButtonAccent
	topbarButtonNeutralActive
)

func topbarControlStyleFor(p theme.Palette, prefs ui.Preferences, state topbarControlState) topbarControlStyle {
	style := topbarControlStyle{
		surface: topbarSurface{
			fill:   ui.RGBA(246, 247, 250, 0.86),
			border: ui.RGBA(15, 23, 42, 0.08),
			shadow: ui.RGBA(15, 23, 42, 0.07),
		},
		foreground: p.TextSecondary,
	}
	if p.Dark {
		style.surface = topbarSurface{
			fill:   ui.RGBA(36, 38, 43, 0.78),
			border: ui.RGBA(255, 255, 255, 0.12),
			shadow: ui.RGBA(0, 0, 0, 0.32),
		}
	}

	switch state {
	case topbarControlHover:
		style.foreground = p.TextPrimary
		if p.Dark {
			style.surface.fill = ui.RGBA(52, 55, 63, 0.85)
			style.surface.border = ui.RGBA(255, 255, 255, 0.18)
		} else {
			style.surface.fill = ui.RGBA(255, 255, 255, 0.95)
			style.surface.border = ui.RGBA(15, 23, 42, 0.12)
			style.surface.shadow = ui.RGBA(15, 23, 42, 0.09)
		}
	case topbarControlAccent:
		style.foreground = p.AccentInfo
		if p.Dark {
			style.surface.fill = ui.RGBA(56, 74, 110, 0.55)
			style.surface.border = p.AccentInfo.Alpha(0.50)
		} else {
			style.surface.fill = ui.RGBA(255, 255, 255, 0.98)
			style.surface.border = p.AccentInfo.Alpha(0.42)
			style.surface.shadow = ui.RGBA(15, 23, 42, 0.11)
		}
	case topbarControlNeutralActive:
		style.foreground = p.TextPrimary
		if p.Dark {
			style.surface.fill = ui.RGBA(255, 255, 255, 0.16)
			style.surface.border = ui.RGBA(255, 255, 255, 0.20)
		} else {
			style.surface.fill = ui.RGBA(255, 255, 255, 0.98)
			style.surface.border = ui.RGBA(15, 23, 42, 0.13)
			style.surface.shadow = ui.RGBA(15, 23, 42, 0.11)
		}
	}

	if prefs.ReduceTransparency {
		switch state {
		case topbarControlHover:
			style.surface.fill = p.BgHover
		case topbarControlAccent, topbarControlNeutralActive:
			style.surface.fill = p.BgActive
		default:
			style.surface.fill = p.BgElevated
		}
		if state != topbarControlAccent {
			style.surface.border = p.BorderDefault
		}
	}
	if prefs.HighContrast {
		if state == topbarControlAccent {
			style.surface.border = p.AccentInfo
		} else {
			style.surface.border = p.BorderStrong
		}
	}
	return style
}

func topbarViewIndicatorSurfaceFor(p theme.Palette, prefs ui.Preferences) topbarSurface {
	surface := topbarSurface{
		fill:   ui.RGBA(255, 255, 255, 1.0),
		border: ui.RGBA(15, 23, 42, 0.05),
		shadow: ui.RGBA(15, 23, 42, 0.10),
	}
	if p.Dark {
		surface = topbarSurface{fill: ui.RGBA(255, 255, 255, 0.16)}
	}
	if prefs.ReduceTransparency {
		surface.fill = p.BgActive
	}
	if prefs.HighContrast {
		surface.border = p.BorderStrong
	}
	return surface
}

func topbarTabSurfaceFor(p theme.Palette, prefs ui.Preferences, active, hovered bool) topbarSurface {
	if !active && !hovered {
		return topbarSurface{}
	}

	surface := topbarSurface{}
	if active {
		surface.fill = ui.RGBA(255, 255, 255, 0.96)
		surface.border = ui.RGBA(15, 23, 42, 0.08)
		surface.shadow = ui.RGBA(15, 23, 42, 0.07)
		if p.Dark {
			surface.fill = ui.RGBA(42, 45, 52, 0.84)
			surface.border = ui.RGBA(255, 255, 255, 0.14)
			surface.shadow = ui.RGBA(0, 0, 0, 0.30)
		}
	} else {
		surface.fill = ui.RGBA(246, 247, 250, 0.84)
		surface.border = ui.RGBA(15, 23, 42, 0.06)
		if p.Dark {
			surface.fill = ui.RGBA(34, 36, 42, 0.62)
			surface.border = ui.RGBA(255, 255, 255, 0.08)
		}
	}

	if prefs.ReduceTransparency {
		if active {
			surface.fill = p.BgActive
		} else {
			surface.fill = p.BgHover
		}
		surface.border = p.BorderDefault
	}
	if prefs.HighContrast {
		surface.border = p.BorderStrong
	}
	return surface
}

func topbarHoverFill(p theme.Palette, prefs ui.Preferences) ui.Color {
	if prefs.ReduceTransparency {
		return p.BgHover
	}
	if p.Dark {
		return ui.RGBA(255, 255, 255, 0.07)
	}
	return ui.RGBA(15, 23, 42, 0.05)
}

func topbarControlGlassMaterialFor(p theme.Palette, state topbarControlState, interactive bool) glass.Glass {
	switch state {
	case topbarControlHover:
		return liquidGlassMaterialFor(p, glassControlHover, interactive)
	case topbarControlAccent:
		tint := p.AccentInfo.Alpha(0.24)
		if p.Dark {
			tint = p.AccentInfo.Alpha(0.38)
		}
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        tint,
			Interactive: interactive,
		}
	case topbarControlNeutralActive:
		return liquidGlassMaterialFor(p, glassControlElevated, interactive)
	default:
		return liquidGlassMaterialFor(p, glassControlNeutral, interactive)
	}
}

func topbarTabGlassMaterialFor(p theme.Palette, active, hovered bool) (glass.Glass, bool) {
	if active {
		return liquidGlassMaterialFor(p, glassControlElevated, true), true
	}
	if hovered {
		return liquidGlassMaterialFor(p, glassControlNeutral, true), true
	}
	return glass.Glass{}, false
}

func (a *App) styleTopbarSurface(el ui.Element, surface topbarSurface) ui.Element {
	bg := el.AnimateColor("topbar-bg", surface.fill, hoverColorAnim)
	border := el.AnimateColor("topbar-border", surface.border, hoverColorAnim)
	shadow := el.AnimateColor("topbar-shadow", surface.shadow, hoverColorAnim)
	return el.
		Background(bg).
		Border(1, border).
		Shadow(0, topbarShadowOffsetY, topbarShadowBlur, 0, shadow)
}

func (a *App) styleTopbarGlassSurface(c *ui.Context, el ui.Element, surface topbarSurface, mat glass.Glass, useGlass bool) ui.Element {
	if !useGlass || c.Preferences().ReduceTransparency {
		return a.styleTopbarSurface(el, surface)
	}
	border := el.AnimateColor("topbar-border", surface.border, hoverColorAnim)
	shadow := el.AnimateColor("topbar-shadow", surface.shadow, hoverColorAnim)
	return el.
		Material(mat).
		Border(1, border).
		Shadow(0, topbarShadowOffsetY, topbarShadowBlur, 0, shadow)
}

func (a *App) topbarCircleButton(c *ui.Context, key string, icon *ui.SVG, tip string, iconSize float32, active topbarButtonState) ui.Element {
	p := a.palette
	b := ui.Box(c.Key(key)).
		Size(topbarControlSize, topbarControlSize).
		Shrink(0).
		Radius(99).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Label(tip).
		Role(ui.RoleButton)
	a.glassTooltip(c, b, tip)

	state := topbarControlDefault
	switch active {
	case topbarButtonAccent:
		state = topbarControlAccent
	case topbarButtonNeutralActive:
		state = topbarControlNeutralActive
	default:
		if b.Hovered() {
			state = topbarControlHover
		}
	}
	style := topbarControlStyleFor(p, c.Preferences(), state)
	b = a.styleTopbarGlassSurface(c, b, style.surface, topbarControlGlassMaterialFor(p, state, true), true)
	fg := b.AnimateColor("topbar-fg", style.foreground, hoverColorAnim)
	return b.Children(func() {
		ui.Icon(c, icon).Size(iconSize, iconSize).TextColor(fg)
	})
}

func (a *App) sidebarGlassIconButton(c *ui.Context, key string, icon *ui.SVG, label, tip string, active topbarButtonState) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(key)).
		Size(topbarControlSize, topbarControlSize).
		Shrink(0).
		Radius(99).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Label(label).
		Role(ui.RoleButton)
	a.glassTooltip(c, b, tip)

	state := topbarControlDefault
	switch active {
	case topbarButtonAccent:
		state = topbarControlAccent
	case topbarButtonNeutralActive:
		state = topbarControlNeutralActive
	default:
		if b.Hovered() {
			state = topbarControlHover
		}
	}
	style := topbarControlStyleFor(p, prefs, state)
	b = a.styleTopbarGlassSurface(c, b, style.surface, topbarControlGlassMaterialFor(p, state, true), true)
	if !prefs.ReduceTransparency {
		intensity := float32(0.75)
		if b.Hovered() || active != topbarButtonDefault {
			intensity = 1.0
		}
		dark := p.Dark
		b.Draw(func(painter *ui.Painter, r ui.Rect) {
			paintGlassSpecularRim(painter, r, r.H/2, dark, intensity)
		})
	}
	fg := b.AnimateColor("sidebar-glass-fg", style.foreground, hoverColorAnim)
	return b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
	})
}

func (a *App) topbarSegIconBtn(c *ui.Context, group, itemKey string, icon *ui.SVG, tip string, active bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key("seg-icon:" + group + ":" + itemKey)).
		Height(topbarSegmentItemHeight).
		PaddingX(10).
		Shrink(0).
		Radius(99).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Label(tip).
		Role(ui.RoleButton)
	a.glassTooltip(c, b, tip)

	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if active {
		targetFg = p.TextPrimary
	} else if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("seg-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("seg-fg", targetFg, hoverColorAnim)
	b.Background(bg)
	return b.Children(func() {
		if active {
			a.glassLensIndicator(c, group, 99)
		}
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
	})
}

func (a *App) topbarTabCloseButton(c *ui.Context) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	tip := a.t("menu.close_tab")
	b := ui.Box(c.Key("close")).
		Size(topbarTabCloseSize, topbarTabCloseSize).
		Shrink(0).
		Radius(99).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Label(tip).
		Role(ui.RoleButton)
	a.glassTooltip(c, b, tip)

	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("close-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("close-fg", targetFg, hoverColorAnim)
	b.Background(bg)
	return b.Children(func() {
		ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(fg)
	})
}

package mainwin

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarDefaultWidth float32 = 240
	sidebarMinWidth     float32 = 196
	sidebarMaxWidth     float32 = 336
	sidebarCardInset    float32 = 8
	sidebarCardRadius   float32 = 16

	dirTopBarHeight       float32 = 42
	dirBreadcrumbTopInset float32 = 10
	dirBreadcrumbHeight   float32 = 28
	dirHeaderGap          float32 = 8
	dirFilterHeight       float32 = 34
	dirRecentTabsHeight   float32 = 28
	dirColumnHeaderHeight float32 = 26
)

func (a *App) glassSidebarTint() ui.Color {
	if a.palette.Dark {
		return a.palette.BgSidebar.Alpha(0.50)
	}
	return a.palette.BgSidebar.Alpha(0.55)
}

func (a *App) glassControlTint(active bool) ui.Color {
	if active {
		return a.palette.BgActive.Alpha(0.75)
	}
	if a.palette.Dark {
		return a.palette.BgElevated.Alpha(0.30)
	}
	return a.palette.BgHover.Alpha(0.52)
}

func (a *App) glassRowTint(active, hovered bool) ui.Color {
	switch {
	case active:
		return a.palette.BgActive.Alpha(0.72)
	case hovered:
		return a.palette.BgHover.Alpha(0.58)
	default:
		return ui.Color{}
	}
}

func (a *App) glassPanel(el ui.Element, c *ui.Context, clarity float32) ui.Element {
	return a.applyGlass(el, c, glass.Glass{
		Style:   glass.Regular,
		Tint:    a.glassSidebarTint(),
		Clarity: clarity,
	}, a.palette.BgSidebar)
}

func (a *App) glassControl(el ui.Element, c *ui.Context, active, interactive bool) ui.Element {
	return a.applyGlass(el, c, glass.Glass{
		Style:       glass.Regular,
		Tint:        a.glassControlTint(active),
		Interactive: interactive,
	}, a.palette.BgElevated)
}

func (a *App) glassRow(el ui.Element, c *ui.Context, active, hovered bool) ui.Element {
	if !active && !hovered {
		return el
	}
	return a.applyGlass(el, c, glass.Glass{
		Style:       glass.Clear,
		Tint:        a.glassRowTint(active, hovered),
		Interactive: true,
	}, a.palette.BgActive)
}

func (a *App) applyGlass(el ui.Element, c *ui.Context, spec glass.Glass, fallback ui.Color) ui.Element {
	if c.Preferences().ReduceTransparency {
		el.Background(fallback).Border(1, a.palette.BorderSubtle)
		return el
	}
	return el.Material(spec)
}

func (a *App) showsDirectoryColumnHeader(t *Tab) bool {
	if t == nil || a.effectiveViewMode(t) == ViewGrid {
		return false
	}
	return t.DirAccess == nil && t.ErrMsg == ""
}

func (a *App) directoryHeaderInset(t *Tab) float32 {
	height := dirTopBarHeight + dirBreadcrumbTopInset + dirBreadcrumbHeight
	if t == nil {
		return height
	}
	if t.CategoryID != "" || t.SearchOpen {
		height += dirHeaderGap + dirFilterHeight
	}
	if t.recentView() {
		height += dirHeaderGap + dirRecentTabsHeight
	}
	if a.showsDirectoryColumnHeader(t) {
		height += dirHeaderGap + dirColumnHeaderHeight
	}
	return height
}

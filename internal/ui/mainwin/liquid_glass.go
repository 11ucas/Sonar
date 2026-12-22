package mainwin

import (
	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/ui/glassui"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type glassControlKind uint8

const (
	glassControlNeutral glassControlKind = iota
	glassControlHover
	glassControlElevated
	glassControlAccent
	glassControlDanger
	glassControlLens
)

// liquidGlassMaterialFor returns the MyGo GPU Liquid Glass material for a
// control role. Regular glass frosts and refracts what sits behind controls
// while Clear glass acts as an optical lens for traveling segmented indicators
// and active switch knobs. Interactive enables AppKit-style press swell and
// pointer-driven rim lighting.
func liquidGlassMaterialFor(p theme.Palette, kind glassControlKind, interactive bool) glass.Glass {
	switch kind {
	case glassControlLens:
		tint := ui.RGBA(255, 255, 255, 0.72)
		if p.Dark {
			tint = ui.RGBA(255, 255, 255, 0.16)
		}
		return glass.Glass{
			Style:       glass.Clear,
			Tint:        tint,
			Interactive: interactive,
		}
	case glassControlAccent:
		tint := p.TechBlue.Alpha(0.84)
		if p.Dark {
			tint = p.TechBlue.Alpha(0.76)
		}
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        tint,
			Interactive: interactive,
		}
	case glassControlDanger:
		tint := p.AccentDanger.Alpha(0.86)
		if p.Dark {
			tint = p.AccentDanger.Alpha(0.78)
		}
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        tint,
			Interactive: interactive,
		}
	case glassControlElevated:
		tint := ui.RGBA(255, 255, 255, 0.78)
		if p.Dark {
			tint = ui.RGBA(56, 60, 70, 0.56)
		}
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        tint,
			Interactive: interactive,
		}
	case glassControlHover:
		tint := ui.RGBA(255, 255, 255, 0.86)
		if p.Dark {
			tint = ui.RGBA(68, 72, 84, 0.60)
		}
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        tint,
			Interactive: interactive,
		}
	default: // glassControlNeutral
		tint := ui.RGBA(246, 247, 250, 0.56)
		if p.Dark {
			tint = ui.RGBA(34, 36, 42, 0.44)
		}
		return glass.Glass{
			Style:       glass.Regular,
			Tint:        tint,
			Interactive: interactive,
		}
	}
}

// glassLensIndicatorMaterial returns the refracting clear lens material used
// by traveling segmented-control selection indicators, using the standalone
// liquid glass library's clear tint for the active theme.
func glassLensIndicatorMaterial(p theme.Palette) glass.Glass {
	th := glassui.Scope(p, ui.Preferences{}).Theme
	return glass.Glass{Style: glass.Clear, Tint: th.ClearTint}
}

// paintGlassSpecularRim draws a subtle hairline specular highlight around the
// top edge of a pill or floating glass surface. Used for surfaces where shader
// refraction cannot sample underlying native child views (e.g. WebView FABs)
// or to give resting glass controls a crisp optical edge.
func paintGlassSpecularRim(painter *ui.Painter, r ui.Rect, radius float32, dark bool, intensity float32) {
	if r.W <= 2 || r.H <= 2 || intensity <= 0 {
		return
	}
	if painter.Preferences().ReduceTransparency {
		return
	}
	topAlpha := float32(0.55) * intensity
	if dark {
		topAlpha = float32(0.22) * intensity
	}
	inset := ui.Rect{
		X: r.X + 0.5,
		Y: r.Y + 0.5,
		W: r.W - 1,
		H: r.H - 1,
	}
	rad := radius
	if maxR := min(inset.W, inset.H) / 2; rad > maxR {
		rad = maxR
	}
	// Subtle vertical top sheen inside the glass bezel.
	sheenH := min(inset.H*0.48, 14)
	if sheenH >= 2 {
		sheen := ui.Rect{X: inset.X, Y: inset.Y, W: inset.W, H: sheenH}
		painter.FillGradient(sheen, ui.LinearGradient{
			From:  ui.RGBA(255, 255, 255, topAlpha*0.55),
			To:    ui.RGBA(255, 255, 255, 0),
			Angle: 180,
		}, rad)
	}
	// Hairline rim stroke catching ambient light.
	painter.Stroke(inset, ui.RGBA(255, 255, 255, topAlpha), rad, 0.75)
}

// glassLensIndicator builds the traveling Liquid Glass selection pill inside a
// segmented control. When Reduce Transparency is active, it falls back to the
// opaque active surface token.
func (a *App) glassLensIndicator(c *ui.Context, group string, radius float32) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	indicator := ui.Box(c.Key("indicator")).
		Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Radius(radius).
		ZIndex(-1).
		PassThrough()
	if prefs.ReduceTransparency {
		indicator.Background(p.BgActive)
		if prefs.HighContrast {
			indicator.Border(1, p.BorderStrong)
		}
	} else {
		border := ui.RGBA(15, 23, 42, 0.08)
		shadow := ui.RGBA(15, 23, 42, 0.10)
		if p.Dark {
			border = ui.RGBA(255, 255, 255, 0.16)
			shadow = ui.RGBA(0, 0, 0, 0.24)
		}
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		indicator.Material(glassLensIndicatorMaterial(p)).
			Border(1, border).
			Shadow(0, 1, 5, 0, shadow)
	}
	return indicator.Transition(segIndicatorTransition(group))
}

// glassScope returns the liquid glass scope matching Sonar's palette and
// the window's Reduce Motion / Reduce Transparency preferences.
func (a *App) glassScope(c *ui.Context) lg.GlassScope {
	return glassui.Scope(a.palette, c.Preferences())
}

// glassActionButton builds an interactive Liquid Glass button for glass
// dialogs and modal action footers using the standalone liquid glass library.
// Prominent primary/destructive buttons use tinted Liquid Glass; secondary
// buttons use frosted neutral glass.
func (a *App) glassActionButton(c *ui.Context, key, label string, kind glassControlKind) ui.Element {
	scope := a.glassScope(c)
	opts := lg.ButtonOptions{
		Scope: &scope,
		Key:   key,
		Label: label,
	}
	switch kind {
	case glassControlAccent:
		opts.Prominent = true
	case glassControlDanger:
		opts.Danger = true
	}
	return lg.Button(c, label, opts).Padding(0, 14).Radius(99)
}

// glassButton builds a settings-page Liquid Glass button with the Sonar
// palette. kind selects the accent/danger glass tint; icon is optional;
// compact reduces padding for inline actions.
func (a *App) glassButton(c *ui.Context, key any, label string, kind glassControlKind, icon *ui.SVG, compact bool) ui.Element {
	scope := a.glassScope(c)
	opts := lg.ButtonOptions{
		Scope:   &scope,
		Key:     key,
		Label:   label,
		Icon:    icon,
		Compact: compact,
	}
	switch kind {
	case glassControlAccent:
		opts.Prominent = true
	case glassControlDanger:
		opts.Danger = true
	}
	return lg.Button(c, label, opts)
}

// glassPrimaryButton builds a prominent Liquid Glass button that keeps
// Sonar's monochrome emphasis (light-on-dark in light mode, dark-on-light
// in dark mode) instead of using the blue accent.
func (a *App) glassPrimaryButton(c *ui.Context, key any, label string, icon *ui.SVG, compact bool) ui.Element {
	scope := a.glassScope(c)
	scope.Theme.Accent = a.palette.TextPrimary
	scope.Theme.AccentText = a.palette.BgCanvas
	return lg.Button(c, label, lg.ButtonOptions{
		Scope:     &scope,
		Key:       key,
		Label:     label,
		Icon:      icon,
		Compact:   compact,
		Prominent: true,
	})
}

// glassIconButton builds a compact icon-only Liquid Glass button with an
// accessible label and a circular hit target of the requested size.
func (a *App) glassIconButton(c *ui.Context, key any, label string, icon *ui.SVG, size float32) ui.Element {
	scope := a.glassScope(c)
	if size <= 0 {
		size = 28
	}
	return lg.Button(c, "", lg.ButtonOptions{
		Scope:   &scope,
		Key:     key,
		Label:   label,
		Icon:    icon,
		Compact: true,
	}).Width(size).Height(size).Padding(0).Radius(size / 2).Gap(0)
}

// glassCircleButton builds a circular icon-only Liquid Glass button for top
// bar controls. The caller chooses the hit target size; the library Button
// supplies the interactive glass, press spring and pointer highlight.
func (a *App) glassCircleButton(c *ui.Context, key any, label string, icon *ui.SVG, size, iconSize float32, prominent bool) ui.Element {
	scope := a.glassScope(c)
	if size <= 0 {
		size = topbarControlSize
	}
	if iconSize <= 0 {
		iconSize = 15
	}
	opts := lg.ButtonOptions{
		Scope:    &scope,
		Label:    label,
		Icon:     icon,
		IconSize: iconSize,
		Style:    lg.Style{Radius: size / 2},
	}
	if key != nil {
		opts.Key = key
	}
	if prominent {
		opts.Prominent = true
	}
	b := lg.Button(c, "", opts).Width(size).Height(size).Padding(0).Radius(size / 2)
	shadow := topbarControlStyleFor(a.palette, c.Preferences(), topbarControlDefault).surface.shadow
	return b.Shadow(0, topbarShadowOffsetY, topbarShadowBlur, 0, shadow)
}

// glassHighlight layers the library's pointer-following specular highlight
// over a glass top bar group.
func (a *App) glassHighlight(c *ui.Context, radius float32) ui.Element {
	scope := a.glassScope(c)
	return lg.Highlight(c, lg.HighlightOptions{Scope: &scope, Intensity: 0.26}).Radius(radius)
}

// glassSegmentedEl builds a Liquid Glass segmented control.
func (a *App) glassSegmentedEl(c *ui.Context, key any, selected *int, labels []string, label string) ui.Element {
	scope := a.glassScope(c)
	return lg.Segmented(c.Key(key), selected, labels, lg.SegmentedOptions{
		Scope: &scope,
		Label: label,
	})
}

// glassSegmented renders a Liquid Glass segmented control and reports
// whether the selection changed this frame.
func (a *App) glassSegmented(c *ui.Context, key any, selected *int, labels []string, label string) bool {
	prev := *selected
	a.glassSegmentedEl(c, key, selected, labels, label)
	return *selected != prev
}

// glassSelect renders a Liquid Glass select pill for a flat option list.
func (a *App) glassSelect(c *ui.Context, key any, value *string, options []lg.SelectOption, width float32, label string, leading func(*ui.Context, string), onOpenChange func(bool)) ui.Element {
	scope := a.glassScope(c)
	return lg.Select(c.Key(key), value, []lg.SelectGroup{{Options: options}}, lg.SelectOptions{
		Scope:          &scope,
		Label:          label,
		Width:          width,
		TriggerLeading: leading,
		OnOpenChange:   onOpenChange,
	})
}

// glassSearchField renders a Liquid Glass search pill.
func (a *App) glassSearchField(c *ui.Context, key any, value *string, label, placeholder string) ui.Element {
	scope := a.glassScope(c)
	return lg.SearchField(c.Key(key), value, lg.SearchFieldOptions{
		Scope:       &scope,
		Label:       label,
		Placeholder: placeholder,
		FocusColor:  a.palette.AccentInfo,
	})
}

// glassTextField renders a Liquid Glass text input pill.
func (a *App) glassTextField(c *ui.Context, key any, value *string, label, placeholder string) ui.Element {
	scope := a.glassScope(c)
	return lg.TextField(c.Key(key), value, lg.TextFieldOptions{
		Scope:       &scope,
		Label:       label,
		Placeholder: placeholder,
		FocusColor:  a.palette.AccentInfo,
	})
}

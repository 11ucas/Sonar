package mainwin

import (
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
// by traveling segmented-control selection indicators.
func glassLensIndicatorMaterial(p theme.Palette) glass.Glass {
	return liquidGlassMaterialFor(p, glassControlLens, false)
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

// paintLiquidGlassSwitchKnob paints the toggle switch knob. At rest it sits as
// a crisp luminous pill; while pressed or gliding across the track it swells
// and opens into a clear refracting Liquid Glass lens that bends the track
// color behind it, echoing Apple's Liquid Glass switch behavior.
func paintLiquidGlassSwitchKnob(painter *ui.Painter, track ui.Rect, pos, press float32, dark bool) {
	const inset = float32(2)
	d := track.H - 2*inset
	if d <= 0 {
		return
	}
	prefs := painter.Preferences()
	// Travel energy peaks at 1.0 mid-cross and when held, settling to 0 at rest.
	midTravel := 4 * pos * (1 - pos)
	if midTravel < 0 {
		midTravel = 0
	}
	energy := max(press, midTravel)
	if prefs.ReduceMotion {
		energy = press
	}

	stretchX := energy * 3.5
	swellY := energy * 1.2
	kw := d + stretchX
	kh := min(track.H-1, d+swellY)
	travel := track.W - 2*inset - kw
	knob := ui.Rect{
		X: track.X + inset + pos*travel,
		Y: track.Y + (track.H-kh)/2,
		W: kw,
		H: kh,
	}
	rad := kh / 2

	shadowAlpha := float32(0.26) + 0.08*energy
	painter.Shadow(knob, rad, 0, 1+0.5*energy, 3+2*energy, 0, ui.RGBA(0, 0, 0, shadowAlpha))

	if prefs.ReduceTransparency || energy <= 0.04 {
		painter.Fill(knob, ui.RGB(255, 255, 255), rad)
		if !prefs.ReduceTransparency {
			rim := ui.RGBA(255, 255, 255, 0.85)
			if dark {
				rim = ui.RGBA(255, 255, 255, 0.55)
			}
			painter.Stroke(knob, rim, rad, 0.75)
		}
		return
	}

	// Open into a clear refracting glass lens as the knob swells and crosses.
	tintAlpha := 0.92 - 0.68*energy
	if tintAlpha < 0.20 {
		tintAlpha = 0.20
	}
	glass.Paint(painter, knob, rad, glass.Glass{
		Style: glass.Clear,
		Tint:  ui.RGBA(255, 255, 255, tintAlpha),
	})
	rimAlpha := 0.55 + 0.30*energy
	painter.Stroke(knob, ui.RGBA(255, 255, 255, rimAlpha), rad, 0.85)
}

// glassActionButton builds an interactive Liquid Glass button for glass
// dialogs and modal action footers. Prominent primary/destructive buttons use
// tinted Liquid Glass; secondary buttons use clear/frosted neutral glass.
func (a *App) glassActionButton(c *ui.Context, key, label string, kind glassControlKind) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.ButtonBase(c.Key(key)).
		Padding(6, 14).Radius(99).
		Cursor(ui.CursorPointer).Label(label)

	isProminent := kind == glassControlAccent || kind == glassControlDanger
	fg := p.TextPrimary
	if isProminent {
		fg = ui.Hex("#FFFFFF")
	}

	if prefs.ReduceTransparency {
		bg := p.BgActive
		border := p.BorderDefault
		switch kind {
		case glassControlAccent:
			bg = p.TechBlue
			border = p.TechBlue
			if b.Hovered() {
				bg = p.TechBlueHover
			}
		case glassControlDanger:
			bg = p.AccentDanger
			border = p.AccentDanger
			if b.Hovered() {
				bg = p.AccentDanger.Alpha(0.88)
			}
		default:
			if b.Hovered() {
				bg = p.BgHover
			}
		}
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		b.Background(bg).Border(1, border)
	} else {
		matKind := kind
		if !isProminent && b.Hovered() {
			matKind = glassControlHover
		}
		border := popupGlassBorder(p)
		shadow := ui.RGBA(0, 0, 0, 0.24)
		if !p.Dark {
			shadow = ui.RGBA(15, 23, 42, 0.08)
		}
		if kind == glassControlAccent {
			border = p.TechBlue.Alpha(0.55)
		} else if kind == glassControlDanger {
			border = p.AccentDanger.Alpha(0.55)
		}
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		b.Material(liquidGlassMaterialFor(p, matKind, true)).
			Border(1, border).
			Shadow(0, 2, 8, 0, shadow)
	}

	weight := 500
	if isProminent {
		weight = 600
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(weight).TextColor(fg).SingleLine()
	})
}

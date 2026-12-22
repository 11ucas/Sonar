package liquidglass

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Material selects the glass material of a surface.
type Material int

const (
	// Regular frosts and tones what is behind the element, as bars,
	// buttons and panels need.
	Regular Material = iota
	// Clear barely frosts or tones what is behind it, for lenses and
	// controls over photos.
	Clear
)

func (m Material) glassStyle() glass.Style {
	if m == Clear {
		return glass.Clear
	}
	return glass.Regular
}

// LensOptions controls the optics of a traveling lens indicator.
type LensOptions struct {
	// Magnify is how much the lens magnifies the backdrop at its center.
	// Values above 1 magnify; 0 uses the default (1.12).
	Magnify float32
	// Refraction is how strongly the lens bends the backdrop toward its
	// rim, from 0 to 1. Zero uses the default (0.45).
	Refraction float32
	// Dispersion splits the red and blue channels near the rim, from 0 to
	// 1. Zero uses the default (0.08).
	Dispersion float32
	// Pinch bends the rim of a thumb lens outward, sampling beyond the lens
	// so the content under it looks shrunken through thick glass. Zero keeps
	// the normal magnifying lens.
	Pinch float32
	// Rim is the strength of the specular highlight on the lens rim. Zero
	// uses the default (1).
	Rim float32
	// Tint colors the lens body; its alpha blends over the refracted
	// backdrop.
	Tint ui.Color
}

func (o LensOptions) withDefaults(t Theme) LensOptions {
	if o.Magnify == 0 {
		o.Magnify = 1.12
	}
	if o.Refraction == 0 {
		o.Refraction = 0.45
	}
	if o.Dispersion == 0 {
		o.Dispersion = 0.08
	}
	if o.Rim == 0 {
		o.Rim = 1
	}
	if o.Tint.A == 0 {
		o.Tint = t.ClearTint
	}
	return o
}

// Theme is the visual configuration of the glass components. The zero
// value can be normalized with DefaultTheme; usually a scope is created
// from the host window with DefaultScope.
type Theme struct {
	Dark bool
	// SurfaceTint is the tint of regular glass surfaces.
	SurfaceTint ui.Color
	// ClearTint is the restrained tint of clear glass and lenses.
	ClearTint ui.Color
	// ThumbTint is the resting fill of switch and slider thumbs before they
	// open into clear glass while pressed.
	ThumbTint ui.Color
	// HoverTint is the tint added to a hovered glass surface.
	HoverTint ui.Color
	// Accent colors selected and prominent controls.
	Accent ui.Color
	// AccentText is text and icons drawn on Accent.
	AccentText ui.Color
	// Text and TextMuted color labels; on clear glass they should remain
	// readable over a photo.
	Text      ui.Color
	TextMuted ui.Color
	// Border outlines glass surfaces.
	Border ui.Color
	// Danger tints destructive actions.
	Danger ui.Color
	// Overlay is the dimming color behind dialogs.
	Overlay ui.Color
	// Lens controls the refraction of traveling lenses.
	Lens LensOptions
}

// DefaultTheme returns the built-in liquid glass theme for a dark or light
// appearance. It follows MyGo's neutral palette while remaining fully
// self-contained.
func DefaultTheme(dark bool) Theme {
	if dark {
		return Theme{
			Dark:        true,
			SurfaceTint: ui.RGBA(34, 36, 42, 0.46),
			ClearTint:   ui.RGBA(255, 255, 255, 0.10),
			ThumbTint:   ui.RGBA(236, 240, 248, 0.84),
			HoverTint:   ui.RGBA(255, 255, 255, 0.06),
			Accent:      ui.Hex("#3B9BFF"),
			AccentText:  ui.Hex("#FFFFFF"),
			Text:        ui.Hex("#ECEEF1"),
			TextMuted:   ui.Hex("#9A9EA8"),
			Border:      ui.RGBA(255, 255, 255, 0.12),
			Danger:      ui.Hex("#FF6961"),
			Overlay:     ui.RGBA(0, 0, 0, 0.42),
			Lens:        LensOptions{Tint: ui.RGBA(255, 255, 255, 0.10)},
		}
	}
	return Theme{
		Dark:        false,
		SurfaceTint: ui.RGBA(246, 247, 250, 0.58),
		ClearTint:   ui.RGBA(255, 255, 255, 0.42),
		ThumbTint:   ui.RGBA(255, 255, 255, 0.92),
		HoverTint:   ui.RGBA(255, 255, 255, 0.20),
		Accent:      ui.Hex("#1677FF"),
		AccentText:  ui.Hex("#FFFFFF"),
		Text:        ui.Hex("#141518"),
		TextMuted:   ui.Hex("#5A5E68"),
		Border:      ui.RGBA(0, 0, 0, 0.10),
		Danger:      ui.Hex("#D64545"),
		Overlay:     ui.RGBA(0, 0, 0, 0.26),
		Lens:        LensOptions{Tint: ui.RGBA(255, 255, 255, 0.42)},
	}
}

func (t Theme) withDefaults() Theme {
	d := DefaultTheme(t.Dark)
	if t.SurfaceTint.A == 0 {
		t.SurfaceTint = d.SurfaceTint
	}
	if t.ClearTint.A == 0 {
		t.ClearTint = d.ClearTint
	}
	if t.ThumbTint.A == 0 {
		t.ThumbTint = d.ThumbTint
	}
	if t.HoverTint.A == 0 {
		t.HoverTint = d.HoverTint
	}
	if t.Accent.A == 0 {
		t.Accent = d.Accent
	}
	if t.AccentText.A == 0 {
		t.AccentText = d.AccentText
	}
	if t.Text.A == 0 {
		t.Text = d.Text
	}
	if t.TextMuted.A == 0 {
		t.TextMuted = d.TextMuted
	}
	if t.Border.A == 0 {
		t.Border = d.Border
	}
	if t.Danger.A == 0 {
		t.Danger = d.Danger
	}
	if t.Overlay.A == 0 {
		t.Overlay = d.Overlay
	}
	if t.Lens.Tint.A == 0 {
		t.Lens.Tint = d.ClearTint
	}
	t.Lens = t.Lens.withDefaults(d)
	return t
}

// GlassScope configures glass components for a group of views. Components
// that receive no Scope derive one from the host window's ui.Theme and
// accessibility preferences.
type GlassScope struct {
	Theme Theme
	// ReduceMotion skips spring travel for pointers and lenses that move
	// without dragging. Dragged Elements still follow the pointer.
	ReduceMotion bool
	// ReduceTransparency paints opaque surfaces and turns lenses into
	// plain translucent controls.
	ReduceTransparency bool
}

// NewScope returns a scope with the given theme and preferences filled in.
func NewScope(theme Theme) GlassScope {
	return GlassScope{Theme: theme.withDefaults()}
}

// DefaultScope builds a scope that adapts MyGo's window theme, dark mode and
// accessibility preferences. Pass a pointer to this scope in component
// options to keep a consistent look across components.
func DefaultScope(c *ui.Context) GlassScope {
	th := DefaultTheme(false)
	if c.Theme().Dark {
		th = DefaultTheme(true)
	}
	return GlassScope{Theme: th.withDefaults(), ReduceMotion: c.Preferences().ReduceMotion, ReduceTransparency: c.Preferences().ReduceTransparency}
}

func resolveScope(c *ui.Context, s *GlassScope) GlassScope {
	if s == nil {
		return DefaultScope(c)
	}
	sc := *s
	sc.Theme = sc.Theme.withDefaults()
	return sc
}

// Style configures the material of a single surface.
type Style struct {
	// Material is Regular (the default) or Clear.
	Material Material
	// Tint overrides the theme's tint when its alpha is above zero.
	Tint ui.Color
	// Radius overrides the default corner radius when positive.
	Radius float32
}

func (s Style) withDefaults(scope GlassScope, radius float32) Style {
	if s.Tint.A == 0 {
		if s.Material == Clear {
			s.Tint = scope.Theme.ClearTint
		} else {
			s.Tint = scope.Theme.SurfaceTint
		}
	}
	if s.Radius <= 0 {
		s.Radius = radius
	}
	return s
}

func glassMaterial(scope GlassScope, style Style, interactive bool) glass.Glass {
	return glass.Glass{
		Style:       style.Material.glassStyle(),
		Tint:        style.Tint,
		Interactive: interactive,
	}
}

func motionEnabled(scope GlassScope) bool { return !scope.ReduceMotion }

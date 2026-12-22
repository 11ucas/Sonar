package liquidglass

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// ButtonOptions configures a glass button.
type ButtonOptions struct {
	Scope *GlassScope
	Style Style
	// Icon shows an icon before the label.
	Icon *ui.SVG
	// IconSize sets the icon size; zero uses 16 DIPs.
	IconSize float32
	// Prominent fills the button with the theme accent, for a primary
	// action.
	Prominent bool
	// Danger tints the button with the theme's danger color.
	Danger bool
	// Compact reduces padding for toolbars and inline actions.
	Compact bool
	// Label overrides the accessible label when set; it defaults to the
	// visible text.
	Label string
	// Key identifies the button across frames when it is built among
	// conditionally reordered siblings.
	Key any
}

// Button returns a glass button that takes focus and reports Clicked for
// pointer, Enter and Space activation.
func Button(c *ui.Context, label string, options ...ButtonOptions) ui.Element {
	var opts ButtonOptions
	if len(options) > 0 {
		opts = options[0]
	}
	if opts.Key != nil {
		c = c.Key(opts.Key)
	}
	scope := resolveScope(c, opts.Scope)
	h := controlH
	padX := float32(14)
	if opts.Compact {
		h = controlHCompact
		padX = controlPadXSm
	}
	style := opts.Style.withDefaults(scope, h/2)
	text := scope.Theme.Text
	var mat glass.Glass
	switch {
	case opts.Prominent:
		tint := scope.Theme.Accent
		if scope.Theme.Dark {
			tint = tint.Alpha(0.78)
		} else {
			tint = tint.Alpha(0.88)
		}
		mat = glass.Glass{Style: glass.Regular, Tint: tint, Interactive: true}
		text = scope.Theme.AccentText
	case opts.Danger:
		tint := scope.Theme.Danger
		if scope.Theme.Dark {
			tint = tint.Alpha(0.78)
		} else {
			tint = tint.Alpha(0.86)
		}
		mat = glass.Glass{Style: glass.Regular, Tint: tint, Interactive: true}
		text = scope.Theme.AccentText
	default:
		mat = glassMaterial(scope, style, true)
	}
	accessible := opts.Label
	if accessible == "" {
		accessible = label
	}
	b := ui.ButtonBase(c).Label(accessible).Height(h).Radius(style.Radius).
		Padding(0, padX).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Border(1, scope.Theme.Border.Alpha(0.7)).Material(mat)
	if !b.IsDisabled() {
		b.AnimatePose(poseFor(scope, b.Pressed(), b.Hovered(), 0.95, 1.025), spring(scope))
	}
	b.Children(func() {
		if opts.Icon != nil {
			iconSize := opts.IconSize
			if iconSize <= 0 {
				iconSize = 16
			}
			ui.Icon(c, opts.Icon).Size(iconSize, iconSize).TextColor(text)
		}
		if label != "" {
			t := ui.Text(c, label).TextColor(text)
			if opts.Prominent || opts.Danger {
				t.Bold()
			}
		}
		pointerGlow(c, b, scope, style.Radius)
	})
	return b
}

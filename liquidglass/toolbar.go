package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ToolbarItem is one control in a Toolbar. A Separator draws a divider, a
// Spacer takes up free space, and any other item is a compact glass button.
type ToolbarItem struct {
	Label     string
	Icon      *ui.SVG
	OnClick   func()
	Disabled  bool
	Separator bool
	Spacer    bool
}

// ToolbarOptions configures a glass toolbar.
type ToolbarOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the toolbar.
	Label string
}

// Toolbar returns a floating glass toolbar holding compact buttons,
// separators and spacers in a single row.
func Toolbar(c *ui.Context, items []ToolbarItem, options ...ToolbarOptions) ui.Element {
	var opts ToolbarOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, controlH/2)
	bar := ui.Row(c).Height(controlH).Padding(3).Radius(style.Radius).Gap(2).AlignItems(ui.Center).
		Material(glassMaterial(scope, style, false)).Border(1, t.Border.Alpha(0.7))
	if opts.Label != "" {
		bar.Label(opts.Label)
	}
	bar.Children(func() {
		for _, it := range items {
			if it.Separator {
				ui.Box(c).Width(1).Height(18).MarginX(4).Background(t.Border.Alpha(0.8))
				continue
			}
			if it.Spacer {
				ui.Box(c).Grow(1)
				continue
			}
			radius := max(style.Radius-4, 6)
			b := ui.ButtonBase(c).Label(it.Label).Height(controlH-6).Padding(0, 9).Radius(radius).
				Gap(5).AlignItems(ui.Center).Disabled(it.Disabled)
			hover := b.Hovered() && !it.Disabled
			bgTarget := ui.Transparent
			if hover {
				bgTarget = t.HoverTint
			}
			if scope.ReduceMotion {
				b.Background(bgTarget)
			} else {
				b.Background(b.AnimateColor("hover", bgTarget, ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}))
			}
			if !it.Disabled {
				b.AnimatePose(poseFor(scope, b.Pressed(), b.Hovered(), 0.92, 1.04), spring(scope))
			}
			color := t.Text
			if it.Disabled {
				color = t.TextMuted
			}
			onClick := it.OnClick
			b.Children(func() {
				if it.Icon != nil {
					ui.Icon(c, it.Icon).Size(15, 15).TextColor(color)
				}
				if it.Label != "" && it.Icon == nil {
					ui.Text(c, it.Label).FontSize(13).TextColor(color)
				}
				pointerGlow(c, b, scope, radius)
			})
			if b.Clicked() && !it.Disabled && onClick != nil {
				onClick()
			}
		}
	})
	return bar
}

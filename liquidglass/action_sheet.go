package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ActionSheetAction is one row of an ActionSheet.
type ActionSheetAction struct {
	Label    string
	Icon     *ui.SVG
	Disabled bool
	// Danger colors the row with the theme's danger color.
	Danger bool
	// Primary colors the row with the theme accent.
	Primary bool
	// KeepOpen leaves the sheet open after the action is chosen.
	KeepOpen bool
	OnClick  func()
}

// ActionSheetOptions configures an ActionSheet.
type ActionSheetOptions struct {
	Scope *GlassScope
	Style Style
	Title string
	// Description is secondary text under the title.
	Description string
	// Actions are stacked rows on the main glass card.
	Actions []ActionSheetAction
	// CancelLabel is shown on a separate glass pill below; zero uses
	// "Cancel". An empty string with CancelHidden omits it.
	CancelLabel string
	// CancelHidden omits the cancel row.
	CancelHidden bool
	// Width is the sheet width; zero uses 380 DIPs.
	Width float32
	// Radius overrides the sheet corner radius (28 by default).
	Radius float32
}

// ActionSheet shows a bottom-aligned glass sheet while *open is true, over
// a dimmed backdrop: a title and description, vertically stacked action
// rows on one glass card, and an optional separate cancel pill. It springs
// up from the bottom edge and slides back down when dismissed.
func ActionSheet(c *ui.Context, open *bool, options ...ActionSheetOptions) ui.Element {
	var opts ActionSheetOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	width := opts.Width
	if width <= 0 {
		width = 380
	}
	radius := opts.Radius
	if radius <= 0 {
		radius = 28
	}
	sheetStyle := opts.Style.withDefaults(scope, radius)
	mat := glassMaterial(scope, sheetStyle, false)
	cancelLabel := opts.CancelLabel
	if cancelLabel == "" && !opts.CancelHidden {
		cancelLabel = "Cancel"
	}

	root := ui.Box(c)
	live := ui.Local(root, "live", func() bool { return false })
	closing := ui.Local(root, "closing", func() bool { return false })
	shown := ui.Local(root, "shown", func() bool { return false })
	if *open {
		*live = true
		*closing = false
	} else if *live && *shown {
		*closing = true
	}
	target := float32(0)
	if *open && !*closing {
		target = 1
	}
	p := target
	if motionEnabled(scope) {
		p = root.AnimateTo("sheet", target, ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.16}})
		if *closing && p < 0.006 {
			*live, *closing = false, false
			p = 0
		}
	} else if *closing {
		*live = false
		*closing = false
		p = 0
	}
	pc := clampFloat32(p, 0, 1)

	root.Children(func() {
		shownThis := *live
		flag := shownThis
		panel := ui.DialogBase(c, &flag, func(backdrop, panel ui.Element) {
			backdrop.Column().Fill().Padding(16).AlignItems(ui.Center).Justify(ui.End).
				Background(t.Overlay)
			panel.Width(width).Column().Gap(8)
			if pc < 0.999 {
				panel.Translate(0, (1-pc)*64)
				panel.Opacity(pc)
			}
			if *closing {
				panel.IgnoreInput(true)
			}

			sheet := ui.Column(c).Width(width).Radius(radius).Padding(0).
				Border(1, t.Border.Alpha(0.8)).Material(mat)
			sheet.Children(func() {
				if opts.Title != "" || opts.Description != "" {
					ui.Column(c).Padding(18, 20, 14, 20).Gap(4).AlignItems(ui.Center).Children(func() {
						if opts.Title != "" {
							ui.Text(c, opts.Title).FontSize(16).Bold().TextColor(t.Text)
						}
						if opts.Description != "" {
							ui.Text(c, opts.Description).FontSize(12.5).TextColor(t.TextMuted)
						}
					})
				}
				for i, action := range opts.Actions {
					act := action
					if i > 0 || opts.Title != "" || opts.Description != "" {
						ui.Row(c).Height(1).Padding(0, 14).Children(func() {
							ui.Box(c).Height(1).FillWidth().Background(t.Border.Alpha(0.45))
						})
					}
					row := ui.ButtonBase(c).Label(act.Label).Row().Height(50).Padding(0, 16).
						Gap(8).AlignItems(ui.Center).Justify(ui.Center).Disabled(act.Disabled)
					hover := row.Hovered() && !act.Disabled
					bgTarget := ui.Transparent
					if hover {
						bgTarget = t.HoverTint
					}
					if motionEnabled(scope) {
						row.Background(row.AnimateColor("bg", bgTarget, ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}))
					} else {
						row.Background(bgTarget)
					}
					color := t.Text
					switch {
					case act.Disabled:
						color = t.TextMuted.Alpha(0.6)
					case act.Danger:
						color = t.Danger
					case act.Primary:
						color = t.Accent
					}
					row.Children(func() {
						if act.Icon != nil {
							ui.Icon(c, act.Icon).Size(17, 17).TextColor(color)
						}
						weight := 500
						if act.Primary || act.Danger {
							weight = 600
						}
						ui.Text(c, act.Label).FontSize(14.5).FontWeight(weight).TextColor(color).SingleLine()
						pointerGlow(c, row, scope, 0)
					})
					if row.Clicked() && !act.Disabled {
						if !act.KeepOpen {
							*open = false
						}
						if act.OnClick != nil {
							act.OnClick()
						}
					}
				}
			})
			if cancelLabel != "" {
				cancel := ui.ButtonBase(c).Label(cancelLabel).Row().Width(width).Height(50).Radius(radius/2).
					AlignItems(ui.Center).Justify(ui.Center).
					Border(1, t.Border.Alpha(0.8)).Material(mat)
				cancel.AnimatePose(poseFor(scope, cancel.Pressed(), cancel.Hovered(), 0.97, 1.01), spring(scope))
				cancel.Children(func() {
					ui.Text(c, cancelLabel).FontSize(14.5).FontWeight(600).TextColor(t.Text)
					pointerGlow(c, cancel, scope, radius/2)
				})
				if cancel.Clicked() {
					*open = false
				}
			}
		})
		if shownThis && !flag {
			// Dismissed through the backdrop or Escape: tell the caller and
			// keep the sheet alive while it slides down.
			if *open {
				*open = false
			}
			*live = true
			*closing = true
		}
		*shown = panel.Valid()
	})
	return root
}

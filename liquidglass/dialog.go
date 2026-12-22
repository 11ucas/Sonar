package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// DialogAction is a button in the action row of a Dialog.
type DialogAction struct {
	Label string
	// Primary highlights the action with the theme accent.
	Primary bool
	// Danger tints the action with the theme's danger color.
	Danger bool
	// KeepOpen leaves the dialog open after the action is chosen.
	KeepOpen bool
	OnClick  func()
}

// DialogOptions configures a Dialog.
type DialogOptions struct {
	Scope *GlassScope
	Style Style
	Title string
	// Description is secondary text under the title.
	Description string
	// Body builds custom content between the description and actions.
	Body func()
	// Actions are shown in a row aligned to the end.
	Actions []DialogAction
	// Width is the panel width; zero uses 380 DIPs.
	Width float32
	// Radius overrides the panel corner radius (24 by default).
	Radius float32
}

// Dialog shows a modal glass panel while *open is true, over a dimmed
// backdrop. Pressing Escape or clicking outside closes it. The panel
// springs in when it opens.
func Dialog(c *ui.Context, open *bool, options ...DialogOptions) ui.Element {
	var opts DialogOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, 24)
	width := opts.Width
	if width <= 0 {
		width = 380
	}
	shadow := ui.RGBA(0, 0, 0, 0.5)
	if !t.Dark {
		shadow = ui.RGBA(0, 0, 0, 0.20)
	}

	root := ui.Box(c)
	live := ui.Local(root, "live", func() bool { return false })
	closing := ui.Local(root, "closing", func() bool { return false })
	shown := ui.Local(root, "shown", func() bool { return false })
	inited := ui.Local(root, "inited", func() bool { return false })
	if *open {
		*live = true
		*closing = false
	} else if *live && *shown {
		*closing = true
	}

	// Like the reference dialog: open from a slightly smaller, lower and
	// transparent panel with a bouncy spring while the scrim fades in;
	// close to a slightly smaller panel with faster, non-bouncy springs.
	const (
		scaleFrom float32 = 0.88
		scaleExit float32 = 0.91
		shiftFrom float32 = 8
		shiftExit float32 = 4
	)
	active := *open || *closing || *live
	var sc, sh, al, scr float32
	if !active {
		if !*inited {
			// Initialize the animation channels at the closed start pose.
			// Spelling them out once avoids any frame while closed.
			sc = root.AnimateTo("dialog-scale", scaleFrom, ui.Animation{Duration: 1})
			sh = root.AnimateTo("dialog-shift", shiftFrom, ui.Animation{Duration: 1})
			al = root.AnimateTo("dialog-alpha", 0, ui.Animation{Duration: 1})
			scr = root.AnimateTo("dialog-scrim", 0, ui.Animation{Duration: 1})
			_, _, _, _ = sc, sh, al, scr
			*inited = true
		}
		return root
	}
	if !*inited {
		*inited = true
		if *open && !*closing {
			sc = root.AnimateTo("dialog-scale", 1, ui.Animation{Duration: 1})
			sh = root.AnimateTo("dialog-shift", 0, ui.Animation{Duration: 1})
			al = root.AnimateTo("dialog-alpha", 1, ui.Animation{Duration: 1})
			scr = root.AnimateTo("dialog-scrim", 1, ui.Animation{Duration: 1})
		} else {
			sc = root.AnimateTo("dialog-scale", scaleFrom, ui.Animation{Duration: 1})
			sh = root.AnimateTo("dialog-shift", shiftFrom, ui.Animation{Duration: 1})
			al = root.AnimateTo("dialog-alpha", 0, ui.Animation{Duration: 1})
			scr = root.AnimateTo("dialog-scrim", 0, ui.Animation{Duration: 1})
		}
	}

	scaleTarget, shiftTarget, alphaTarget, scrimTarget := scaleExit, shiftExit, float32(0), float32(0)
	opening := false
	if *open && !*closing {
		scaleTarget, shiftTarget, alphaTarget, scrimTarget = 1, 0, 1, 1
		opening = true
	}
	scaleAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.22}}
	shiftAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}}
	alphaAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond}}
	scrimAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond}}
	if !opening {
		scaleAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond}}
		shiftAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond}}
		alphaAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 150 * time.Millisecond}}
		scrimAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 170 * time.Millisecond}}
	}
	sc, sh, al, scr = scaleTarget, shiftTarget, alphaTarget, scrimTarget
	if motionEnabled(scope) {
		sc = root.AnimateTo("dialog-scale", scaleTarget, scaleAnim)
		sh = root.AnimateTo("dialog-shift", shiftTarget, shiftAnim)
		al = root.AnimateTo("dialog-alpha", alphaTarget, alphaAnim)
		scr = root.AnimateTo("dialog-scrim", scrimTarget, scrimAnim)
		if *closing && al < 0.006 {
			*live, *closing = false, false
			al = 0
		}
	} else if *closing {
		*live, *closing = false, false
	}

	root.Children(func() {
		shownThis := *live
		flag := shownThis
		panel := ui.DialogBase(c, &flag, func(backdrop, panel ui.Element) {
			backdrop.Background(t.Overlay.Alpha(clamp01(scr)))
			panel.Width(width).Padding(20).Gap(12).Radius(style.Radius).
				Border(1, t.Border.Alpha(0.8)).
				Material(glassMaterial(scope, style, false)).
				Shadow(0, 24, 64, 0, shadow)
			if *closing {
				panel.IgnoreInput(true)
			}
			a := clamp01(al)
			if sc != 1 && sc > 0.01 {
				panel.Scale(sc, sc)
			}
			if sh != 0 {
				panel.Translate(0, sh)
			}
			if a < 0.999 {
				panel.Opacity(a)
			}
			if opts.Title != "" {
				panel.Label(opts.Title)
				ui.Text(c, opts.Title).FontSize(18).Bold().TextColor(t.Text)
			}
			if opts.Description != "" {
				ui.Text(c, opts.Description).FontSize(13).TextColor(t.TextMuted)
			}
			if opts.Body != nil {
				opts.Body()
			}
			if len(opts.Actions) > 0 {
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					for _, action := range opts.Actions {
						act := action
						b := Button(c, act.Label, ButtonOptions{
							Scope:     &scope,
							Prominent: act.Primary,
							Danger:    act.Danger,
							Compact:   true,
						})
						if b.Clicked() {
							if !act.KeepOpen {
								*open = false
							}
							if act.OnClick != nil {
								act.OnClick()
							}
						}
					}
				})
			}
		})
		if shownThis && !flag {
			// DialogBase dismissed the dialog through its backdrop or
			// Escape: tell the caller and keep it alive for the exit motion.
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

// PopoverOptions configures a Popover.
type PopoverOptions struct {
	Scope *GlassScope
	Style Style
	Title string
	// Content builds the popover body.
	Content func()
	// Width is the panel width; zero uses 280 DIPs.
	Width float32
	// Radius overrides the panel corner radius (18 by default).
	Radius float32
}

// Popover shows a glass panel anchored to anchor while *open is true. It
// closes on Escape or a press outside. The app toggles *open from the
// anchor's click handler.
func Popover(c *ui.Context, anchor ui.Element, open *bool, options ...PopoverOptions) ui.Element {
	var opts PopoverOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	style := opts.Style.withDefaults(scope, 18)
	width := opts.Width
	if width <= 0 {
		width = 280
	}
	shadow := ui.RGBA(0, 0, 0, 0.42)
	if !t.Dark {
		shadow = ui.RGBA(0, 0, 0, 0.18)
	}
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		panel.Width(width).Padding(14).Gap(10).Radius(style.Radius).
			Border(1, t.Border.Alpha(0.8)).
			Material(glassMaterial(scope, style, false)).
			Shadow(0, 18, 48, 0, shadow)
		entered := ui.Local(panel, "entered", func() bool { return false })
		pose := ui.Pose{}
		if !*entered && motionEnabled(scope) {
			pose = ui.Pose{Scale: 0.92, Y: 8, Fade: 0.5}
			*entered = true
			c.Invalidate()
		}
		panel.AnimatePose(pose, spring(scope))
		if opts.Title != "" {
			ui.Text(c, opts.Title).FontSize(14).Bold().TextColor(t.Text)
		}
		if opts.Content != nil {
			opts.Content()
		}
	})
}

package liquidglass

import (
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
	return ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		backdrop.Background(t.Overlay)
		panel.Width(width).Padding(20).Gap(12).Radius(style.Radius).
			Border(1, t.Border.Alpha(0.8)).
			Material(glassMaterial(scope, style, false)).
			Shadow(0, 24, 64, 0, shadow)
		if opts.Title != "" {
			panel.Label(opts.Title)
		}
		entered := ui.Local(panel, "entered", func() bool { return false })
		pose := ui.Pose{}
		if !*entered && motionEnabled(scope) {
			pose = ui.Pose{Scale: 0.90, Y: 12, Fade: 0.55}
			*entered = true
			c.Invalidate()
		}
		panel.AnimatePose(pose, spring(scope))
		if opts.Title != "" {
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

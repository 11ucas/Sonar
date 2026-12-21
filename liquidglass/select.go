package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	selectChevrons = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m4 6 4-4 4 4"/><path d="m4 10 4 4 4-4"/></svg>`))
	selectCheck    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m3 8.5 3.2 3.2L13 4.8"/></svg>`))
)

// SelectOption is one choice of a Select.
type SelectOption struct {
	Value    string
	Label    string // defaults to Value
	Icon     *ui.SVG
	Disabled bool
}

// SelectGroup is a labelled group of options, separated from the previous
// group by a divider.
type SelectGroup struct {
	Label   string
	Options []SelectOption
}

// SelectOptions configures a Select.
type SelectOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the select trigger.
	Label string
	// Icon is shown in the trigger when the chosen option has no icon.
	Icon *ui.SVG
	// Width is the width of the trigger and of the expanding list; zero
	// uses 220 DIPs.
	Width float32
	// OnChange runs when the chosen value changes.
	OnChange func(string)
}

const (
	selectTriggerH = float32(44)
	selectPanelPad = float32(8)
	selectBorder   = float32(1)
	selectGroupH   = float32(26)
	selectOptionH  = float32(40)
	selectSepH     = float32(9)
)

// Select returns a glass select pill: a trigger showing the chosen option
// with icons and up/down chevrons. Opening it expands its option list in
// place, growing out of the trigger over it and shrinking back into it when
// closed. It supports grouped options, disabled items, a check mark on the
// chosen item, pointer and keyboard navigation, and type-ahead through
// MyGo's SelectBase.
func Select(c *ui.Context, value *string, groups []SelectGroup, options ...SelectOptions) ui.Element {
	var opts SelectOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	width := opts.Width
	if width <= 0 {
		width = 220
	}
	style := opts.Style.withDefaults(scope, selectTriggerH/2)

	selectedLabel, selectedIcon := *value, opts.Icon
	for _, g := range groups {
		for _, o := range g.Options {
			if o.Value != *value {
				continue
			}
			if o.Label != "" {
				selectedLabel = o.Label
			}
			if o.Icon != nil {
				selectedIcon = o.Icon
			}
		}
	}
	if selectedLabel == "" {
		selectedLabel = opts.Label
		if selectedLabel == "" {
			selectedLabel = "Select"
		}
	}

	var fullH float32 = 2*selectPanelPad + 2*selectBorder
	groupCount := 0
	for _, g := range groups {
		if len(g.Options) == 0 {
			continue
		}
		if groupCount > 0 {
			fullH += selectSepH
		}
		if g.Label != "" {
			fullH += selectGroupH
		}
		fullH += float32(len(g.Options)) * selectOptionH
		groupCount++
	}
	if fullH < selectTriggerH {
		fullH = selectTriggerH
	}

	root := ui.Box(c)
	open := ui.Local(root, "open", func() bool { return false })
	closing := ui.Local(root, "closing", func() bool { return false })
	shown := ui.Local(root, "shown", func() bool { return false })
	prev := ui.Local(root, "prev", func() string { return *value })
	if *value != *prev {
		*prev = *value
		if opts.OnChange != nil {
			opts.OnChange(*value)
		}
	}
	// The select closed since the last pass: keep the list until it has
	// shrunk back into the trigger.
	if !*open && *shown {
		*open, *closing = true, true
	}

	root.Children(func() {
		sel := ui.SelectBaseOpen(c, value, open)
		trig := sel.Trigger
		trig.Width(width).Height(selectTriggerH).Radius(selectTriggerH/2).
			Padding(0, 16).Row().Gap(10).AlignItems(ui.Center).
			Border(1, t.Border.Alpha(0.7)).
			Material(glassMaterial(scope, style, false))
		if opts.Label != "" {
			trig.Label(opts.Label)
		}
		trig.AnimatePose(poseFor(scope, trig.Pressed(), trig.Hovered(), 0.975, 1.015), spring(scope))
		trig.Children(func() {
			if selectedIcon != nil {
				ui.Icon(c, selectedIcon).Size(18, 18).TextColor(t.Text)
			}
			ui.Text(c, selectedLabel).FontSize(14).TextColor(t.Text).SingleLine().Grow(1)
			ui.Icon(c, selectChevrons).Size(16, 16).TextColor(t.TextMuted)
			pointerGlow(c, trig, scope, selectTriggerH/2)
		})

		var target float32
		if *open && !*closing {
			target = 1
		}
		grow := target
		if motionEnabled(scope) {
			grow = trig.AnimateTo("grow", target, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}})
			if *closing && grow < 0.006 {
				*open, *closing = false, false
				grow = 0
			}
		} else {
			*closing = false
		}
		g := clampFloat32(grow, 0, 1)
		panelH := selectTriggerH + g*(fullH-selectTriggerH)

		shadow := ui.RGBA(0, 0, 0, 0.38)
		if !t.Dark {
			shadow = ui.RGBA(0, 0, 0, 0.16)
		}
		panel := sel.Popup(func(panel ui.Element) {
			panel.AttachTo(trig, ui.AnchorTopStart, ui.AnchorTopStart).
				Width(width).Height(panelH).ClipY().
				Padding(selectPanelPad).Radius(selectTriggerH/2).
				Border(1, t.Border.Alpha(0.8)).
				Material(glassMaterial(scope, style, false)).
				Shadow(0, 14, 36, 0, shadow)
			if *closing {
				panel.IgnoreInput(true)
			}
			hi := ui.RGBA(255, 255, 255, 0.09)
			hiStrong := ui.RGBA(255, 255, 255, 0.14)
			if !t.Dark {
				hi = ui.RGBA(0, 0, 0, 0.06)
				hiStrong = ui.RGBA(0, 0, 0, 0.09)
			}
			built := 0
			for _, group := range groups {
				if len(group.Options) == 0 {
					continue
				}
				if built > 0 {
					ui.Row(c).Height(selectSepH).AlignItems(ui.Center).Padding(0, 8).Children(func() {
						ui.Box(c).Height(1).FillWidth().Background(t.Border.Alpha(0.55))
					})
				}
				if group.Label != "" {
					ui.Row(c).Height(selectGroupH).Padding(0, 10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, group.Label).FontSize(12).TextColor(t.TextMuted)
					})
				}
				for _, opt := range group.Options {
					option := opt
					label := option.Label
					if label == "" {
						label = option.Value
					}
					selected := *value == option.Value
					item := sel.Item(option.Value).Row().Height(selectOptionH).Radius(14).
						Padding(0, 10).Gap(10).AlignItems(ui.Center).Disabled(option.Disabled)
					if selected || item.Highlighted() {
						bg := hi
						if item.Highlighted() {
							bg = hiStrong
						}
						item.Background(bg)
					}
					textColor := t.Text
					if option.Disabled {
						textColor = t.TextMuted.Alpha(0.6)
					}
					item.Children(func() {
						if option.Icon != nil {
							ui.Icon(c, option.Icon).Size(17, 17).TextColor(textColor)
						} else {
							ui.Box(c).Size(17, 17)
						}
						txt := ui.Text(c, label).FontSize(14).TextColor(textColor).SingleLine().Grow(1)
						if selected {
							txt.Bold()
						}
						if selected {
							ui.Icon(c, selectCheck).Size(16, 16).TextColor(t.Text)
						}
					})
				}
				built++
			}
		})
		*shown = panel.Valid()
	})
	return root
}

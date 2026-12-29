package liquidglass

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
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
	// Disabled prevents opening the list.
	Disabled bool
	// Icon is shown in the trigger when the chosen option has no icon.
	Icon *ui.SVG
	// TriggerLeading builds optional leading content shown before the
	// trigger's label, such as an icon for the chosen value. When set it
	// replaces the chosen option's icon in the trigger; option icons still
	// render in the list. It receives the library's context and the value
	// currently displayed by the trigger (the frozen value while the list
	// folds closed). It renders content into the trigger's current parent.
	TriggerLeading func(c *ui.Context, value string)
	// Width is the width of the trigger and of the expanding list; zero
	// uses 220 DIPs.
	Width float32
	// Height is the height of the trigger; zero uses the 32 DIP default.
	Height float32
	// OnChange runs when the chosen value changes.
	OnChange func(string)
	// OnOpenChange runs when the list opens or closes.
	OnOpenChange func(bool)
}

const (
	selectTriggerH = controlH
	selectPanelPad = float32(6)
	selectBorder   = float32(1)
	selectGroupH   = float32(22)
	selectOptionH  = float32(32)
	selectSepH     = float32(7)
)

// Select returns a glass select pill: a trigger showing the chosen option
// with icons and up/down chevrons. Opening it melts the trigger into a drop
// of glass that grows and falls in place into the option list, while the
// list content settles from a slightly enlarged, faded state; closing
// reverses the drop back into the trigger. It supports grouped options,
// disabled items, a check mark on the chosen item, pointer and keyboard
// navigation, and type-ahead through MyGo's SelectBase.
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
	triggerH := opts.Height
	if triggerH <= 0 {
		triggerH = selectTriggerH
	}
	style := opts.Style.withDefaults(scope, triggerH/2)
	mat := glassMaterial(scope, style, false)

	innerPad := selectPanelPad + selectBorder
	contentH := float32(0)
	rowCenters := map[string]float32{}
	cursor := innerPad
	groupCount := 0
	hasOptionIcons := false
	for _, g := range groups {
		if len(g.Options) == 0 {
			continue
		}
		if groupCount > 0 {
			contentH += selectSepH
			cursor += selectSepH
		}
		if g.Label != "" {
			contentH += selectGroupH
			cursor += selectGroupH
		}
		for _, o := range g.Options {
			if o.Icon != nil {
				hasOptionIcons = true
			}
			rowCenters[o.Value] = cursor + selectOptionH/2
			cursor += selectOptionH
		}
		contentH += float32(len(g.Options)) * selectOptionH
		groupCount++
	}
	fullH := 2*innerPad + contentH
	if fullH < triggerH {
		fullH = triggerH
	}

	root := ui.Box(c)
	open := ui.Local(root, "open", func() bool { return false })
	reportedOpen := ui.Local(root, "reported-open", func() bool { return false })
	closing := ui.Local(root, "closing", func() bool { return false })
	shown := ui.Local(root, "shown", func() bool { return false })
	prev := ui.Local(root, "prev", func() string { return *value })
	frozenValue := ui.Local(root, "frozenValue", func() string { return *value })
	frozenOffset := ui.Local(root, "frozenOffset", func() float32 { return 0 })
	if *value != *prev {
		*prev = *value
		if opts.OnChange != nil {
			opts.OnChange(*value)
		}
	}
	// The select closed since the last pass: keep the list until the frame
	// has folded back into the trigger when motion is enabled. Under reduced
	// motion (or if the select became disabled), close immediately so the
	// modal backdrop and focus are released.
	if opts.Disabled && *open {
		*open, *closing = false, false
	} else if !motionEnabled(scope) {
		if *closing {
			*open, *closing = false, false
		}
	} else if !*open && *shown {
		*open, *closing = true, true
	}
	// While folding closed after a choice, keep the old choice's label,
	// highlight and panel placement frozen. Otherwise the panel would jump
	// to the newly chosen row's position as soon as the list starts closing.
	dispValue := *value
	if *closing {
		dispValue = *frozenValue
	} else {
		*frozenValue = *value
	}
	selectedLabel, selectedIcon := dispValue, opts.Icon
	for _, g := range groups {
		for _, o := range g.Options {
			if o.Value != dispValue {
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
	// Keep the chosen option at the trigger's absolute position: the panel
	// is placed so that the chosen row's center coincides with the trigger's
	// center, which means the list grows around the selection (upwards for a
	// choice near the end, downwards for a choice near the start).
	selectedRowCenter := triggerH / 2
	if rc, ok := rowCenters[dispValue]; ok {
		selectedRowCenter = rc
	}
	panelOffsetY := float32(0)
	if _, ok := rowCenters[dispValue]; ok {
		panelOffsetY = triggerH/2 - selectedRowCenter
	}
	if !*closing {
		*frozenOffset = panelOffsetY
	}
	useOffset := panelOffsetY
	if *closing {
		useOffset = *frozenOffset
	}
	startCenterY := triggerH/2 - useOffset

	root.Children(func() {
		sel := ui.SelectBaseOpen(c, value, open)
		trig := sel.Trigger
		trig.Width(width).Height(triggerH).Radius(triggerH/2).
			Padding(0, 12).Row().Gap(8).AlignItems(ui.Center).
			Border(1, t.Border.Alpha(0.7)).
			Material(mat)
		if opts.Label != "" {
			trig.Label(opts.Label)
		}
		if opts.Disabled {
			trig.Disabled(true)
		}
		trig.AnimatePose(poseFor(scope, trig.Pressed(), trig.Hovered(), 0.975, 1.015), spring(scope))
		trig.Children(func() {
			if opts.TriggerLeading != nil {
				opts.TriggerLeading(c, dispValue)
			} else if selectedIcon != nil {
				ui.Icon(c, selectedIcon).Size(16, 16).TextColor(t.Text)
			}
			ui.Text(c, selectedLabel).FontSize(13.5).TextColor(t.Text).SingleLine().Grow(1)
			ui.Icon(c, selectChevrons).Size(14, 14).TextColor(t.TextMuted)
			pointerGlow(c, trig, scope, triggerH/2)
		})

		// The trigger melts away as the drop opens and returns as it closes.
		trigEnd := float32(1)
		if *open && !*closing {
			trigEnd = 0
		}
		trigScale := trigEnd
		if motionEnabled(scope) {
			trigScale = trig.AnimateTo("trigger", trigEnd, ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.22}})
		}
		if trigScale < 0.995 {
			trigScale = clampFloat32(trigScale, 0, 1.05)
			trig.Scale(trigScale, trigScale)
		}

		// One spring drives the liquid drop: its growth, the drop's fall
		// from the trigger center to the panel, the corner rounding and the
		// content settling.
		target := float32(0)
		if *open && !*closing {
			target = 1
		}
		h := target
		if motionEnabled(scope) {
			h = trig.AnimateTo("open", target, ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.22}})
			if *closing && h < 0.006 {
				*open, *closing = false, false
				h = 0
			}
		} else if *closing {
			*open, *closing = false, false
			h = 0
		}

		// The trigger's own pill frame stretches open into the panel: the
		// shape starts at the trigger rectangle (same width and 44px height,
		// centered on the trigger) and grows up and down around the chosen
		// row to the full panel. A small width bulge mid-way gives the glass
		// a liquid swell as it unfurls.
		hh := clampFloat32(h, 0, 1.03)
		val := clampFloat32(h, 0, 1)
		bulge := 4 * val * (1 - val)
		blobW := width * (1 + 0.055*bulge)
		blobH := lerp32(triggerH, fullH, hh)
		centerX := width / 2
		centerY := startCenterY + (fullH/2-startCenterY)*hh
		blobX := centerX - blobW/2
		blobY := centerY - blobH/2
		corner := min(min(blobW, blobH)/2, triggerH/2)

		settle := clamp01((val - 0.58) / 0.34)
		settleSmooth := settle * settle * (3 - 2*settle)
		alphaT := clamp01((val - 0.18) / 0.52)
		contentAlpha := alphaT * alphaT * (3 - 2*alphaT)
		contentScale := lerp32(1.16, 1, settleSmooth)

		// An invisible anchor the size of the final panel at its intended
		// top-left corner, shifted so the chosen option stays at the trigger's
		// absolute position. Matching the panel's size means MyGo's window
		// collision check only nudges the panel inside the window when it truly
		// overflows, instead of flipping it to the other side of a small anchor.
		anchor := ui.Box(c).Absolute().Left(0).Top(useOffset).
			Width(width).Height(fullH).PassThrough()
		panel := sel.Popup(func(panel ui.Element) {
			panel.AttachTo(anchor, ui.AnchorTopStart, ui.AnchorTopStart).
				Width(width).Height(fullH).
				IgnoreInput(*closing)
			panel.Draw(func(p *ui.Painter, r ui.Rect) {
				blob := ui.Rect{X: r.X + blobX, Y: r.Y + blobY, W: blobW, H: blobH}
				glass.Paint(p, blob, corner, glass.Glass{Style: style.Material.glassStyle(), Tint: style.Tint})
				p.Stroke(blob, t.Border.Alpha(0.75), corner, selectBorder)
			})
			panel.Children(func() {
				clip := ui.Box(c).Width(width).Height(fullH).
					ClipInset(blobY, width-blobX-blobW, fullH-blobY-blobH, blobX, corner)
				clip.Children(func() {
					inner := ui.Column(c).Width(width).Padding(innerPad)
					if contentScale != 1 {
						inner.Scale(contentScale, contentScale)
					}
					if contentAlpha < 0.999 {
						inner.Opacity(contentAlpha)
					}
					inner.Children(func() {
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
								selected := dispValue == option.Value
								item := sel.Item(option.Value).Row().Height(selectOptionH).Radius(10).
									Padding(0, 8).Gap(8).AlignItems(ui.Center).Disabled(option.Disabled)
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
									if hasOptionIcons {
										if option.Icon != nil {
											ui.Icon(c, option.Icon).Size(15, 15).TextColor(textColor)
										} else {
											ui.Box(c).Size(15, 15)
										}
									}
									txt := ui.Text(c, label).FontSize(13).TextColor(textColor).SingleLine().Grow(1)
									if selected {
										txt.Bold()
									}
									if selected {
										ui.Icon(c, selectCheck).Size(14, 14).TextColor(t.Text)
									}
								})
							}
							built++
						}
					})
				})
			})
		})
		*shown = panel.Valid()
		logicalOpen := *open && !*closing
		if logicalOpen != *reportedOpen {
			*reportedOpen = logicalOpen
			if opts.OnOpenChange != nil {
				opts.OnOpenChange(logicalOpen)
			}
		}
	})
	return root
}

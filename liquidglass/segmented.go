package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// SegmentedOptions configures a segmented control.
type SegmentedOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the group.
	Label string
}

// Segmented returns a glass segmented control with a traveling refracting
// lens behind the chosen segment. Each segment shares the width equally.
func Segmented(c *ui.Context, selected *int, labels []string, options ...SegmentedOptions) ui.Element {
	var opts SegmentedOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	n := len(labels)
	if n == 0 {
		return ui.Box(c)
	}
	if *selected < 0 {
		*selected = 0
	}
	if *selected >= n {
		*selected = n - 1
	}
	maxLabelW := float32(0)
	for _, label := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: label, Size: 13, Weight: 700})
		if w > maxLabelW {
			maxLabelW = w
		}
	}
	segmentMinW := maxLabelW + 26
	t := scope.Theme
	style := opts.Style.withDefaults(scope, controlH/2)
	seg := ui.SegmentedBase(c, selected, n)
	track := seg.Track.Height(controlH).Padding(2).AlignItems(ui.Center).Radius(style.Radius).
		Material(glassMaterial(scope, style, false)).
		Border(1, t.Border.Alpha(0.7))
	if opts.Label != "" {
		track.Label(opts.Label)
	}
	var lensIdx, lensPress float32
	lensTarget := float32(*selected)
	track.Children(func() {
		// The lens paints behind the labels so the selected label stays
		// crisp while the backdrop beneath it refracts. It stretches while
		// traveling and squashes while a segment is pressed, then springs
		// back into place.
		overlay := ui.Box(c).Absolute().Top(2).Bottom(2).Left(2).Right(2).PassThrough()
		overlay.Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W / float32(n)
			travel := clampFloat32(abs32(lensTarget-lensIdx), 0, 1.2)
			scaleX := 1 + 0.30*travel + 0.06*lensPress
			scaleY := 1 - 0.12*travel + 0.07*lensPress
			lensW := w * scaleX
			lensH := r.H * scaleY
			if lensW < 4 {
				lensW = 4
			}
			if lensH < 4 {
				lensH = 4
			}
			cx := r.X + w*(lensIdx+0.5)
			lens := themedLens(t, t.ClearTint, t.ClearTint.Alpha(0.55), clampFloat32(lensPress*0.85+travel*0.20, 0, 1))
			paintLens(p, ui.Rect{X: cx - lensW/2, Y: r.Y + (r.H-lensH)/2, W: lensW, H: lensH}, scope, lens, ui.Transparent)
		})
		anyPressed := false
		for i, label := range labels {
			item := seg.Segment(i).Grow(1).Height(controlH-4).Padding(0, 12).Radius(max(style.Radius-3, 4)).
				AlignItems(ui.Center).Justify(ui.Center).Label(label)
			if segmentMinW > 0 {
				item.MinWidth(segmentMinW)
			}
			pressed := item.Pressed()
			if pressed {
				anyPressed = true
			}
			item.AnimatePose(poseFor(scope, pressed, item.Hovered() && i != *selected, 0.93, 1.02), spring(scope))
			item.Children(func() {
				txt := ui.Text(c, label).FontSize(13).TextColor(t.Text).SingleLine()
				if i == *selected {
					txt.Bold()
				}
			})
		}
		if motionEnabled(scope) {
			lensIdx = overlay.AnimateTo("lens", float32(*selected), spring(scope))
			lensPress = overlay.AnimateTo("press", boolFloat32(anyPressed), quickSpring(scope))
		} else {
			lensIdx = float32(*selected)
			lensPress = boolFloat32(anyPressed)
		}
	})
	return track
}

// Tab is one item of a TabBar.
type Tab struct {
	Label string
	Icon  *ui.SVG
}

// TabBarOptions configures a tab bar.
type TabBarOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name of the tab list; zero uses "Tabs".
	Label string
}

// TabBar returns a glass tab bar with a refracting lens on the selected
// tab. Click a tab or use the arrow keys to choose one; press and drag
// along the bar to slide the lens across tabs, pulling past either end and
// springing back when released.
func TabBar(c *ui.Context, selected *int, tabs []Tab, options ...TabBarOptions) ui.Element {
	var opts TabBarOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	n := len(tabs)
	if n == 0 {
		return ui.Box(c)
	}
	if *selected < 0 {
		*selected = 0
	}
	if *selected >= n {
		*selected = n - 1
	}
	t := scope.Theme
	style := opts.Style.withDefaults(scope, controlH/2)
	list := ui.TabsBase(c, selected, n)
	bar := list.List
	bar.Height(controlH).Padding(2).AlignItems(ui.Center).Radius(style.Radius).
		Material(glassMaterial(scope, style, false)).
		Border(1, t.Border.Alpha(0.7))
	accessible := opts.Label
	if accessible == "" {
		accessible = "Tabs"
	}
	bar.Label(accessible)

	type dragState struct {
		down      bool
		dragging  bool
		startX    float32
		startPos  float32
		pos       float32
		raw       float32
		holdUntil time.Time
	}
	state := ui.Local(bar, "drag", func() dragState { return dragState{pos: float32(*selected), raw: float32(*selected)} })
	innerW := ui.Local(bar, "innerW", func() float32 { return 0 })
	lastSel := ui.Local(bar, "lastSel", func() int { return *selected })
	const minLift = 240 * time.Millisecond
	now := c.Now()
	if *selected != *lastSel {
		*lastSel = *selected
		if motionEnabled(scope) {
			state.holdUntil = now.Add(minLift)
		}
	}
	if !state.down {
		state.pos = float32(*selected)
		state.raw = float32(*selected)
	}
	overshoot := float32(0)
	if state.down && state.dragging {
		if state.raw < 0 {
			overshoot = -state.raw
		} else if state.raw > float32(n-1) {
			overshoot = state.raw - float32(n-1)
		}
	}
	targetPos := float32(*selected)
	anim := spring(scope)
	pressTarget := float32(0)
	pressAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.28}}
	if !motionEnabled(scope) {
		if state.down {
			pressTarget = 1
		}
		state.holdUntil = time.Time{}
	} else if state.down {
		pressTarget = 1
	} else if !state.holdUntil.IsZero() {
		if now.Before(state.holdUntil) {
			pressTarget = 1
			c.After(state.holdUntil.Sub(now))
		} else {
			state.holdUntil = time.Time{}
		}
	}
	if pressTarget == 0 {
		pressAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.14}}
	}
	if state.dragging {
		targetPos = state.pos
		anim = ui.Animation{Spring: ui.SpringOptions{Duration: 140 * time.Millisecond, Bounce: 0.10}}
	}
	stretch := float32(1)
	if overshoot > 0 {
		stretch = 1 + min(overshoot, 1)*0.06
	}

	bar.Children(func() {
		for i, tab := range tabs {
			item := list.Tab(i).Grow(1).Height(controlH-4).Padding(0, 12).Radius(max(style.Radius-3, 4)).
				AlignItems(ui.Center).Justify(ui.Center).Gap(6).Label(tab.Label)
			item.AnimatePose(poseFor(scope, item.Pressed(), false, 0.93, 0), spring(scope))
			if i == *selected {
				item.HandleInput(func(ev ui.InputEvent) bool {
					switch ev.Kind {
					case ui.InputPointerDown:
						if ev.Button != 0 {
							return false
						}
						state.down = true
						state.dragging = false
						state.startX = ev.X
						state.startPos = float32(*selected)
						state.pos = state.startPos
						state.raw = state.startPos
						if motionEnabled(scope) {
							state.holdUntil = now.Add(minLift)
						}
						return true
					case ui.InputPointerMove:
						if !state.down || ev.Button != 0 {
							return false
						}
						if !state.dragging && abs32(ev.X-state.startX) > 4 {
							state.dragging = true
						}
						if state.dragging && *innerW > 0 {
							segW := *innerW / float32(n)
							state.raw = state.startPos + (ev.X-state.startX)/segW
							state.pos = rubberBandIndex(state.raw, n)
							return true
						}
						return state.dragging
					case ui.InputPointerUp:
						if !state.down {
							return false
						}
						state.down = false
						if ev.Canceled {
							state.holdUntil = time.Time{}
						}
						if state.dragging && !ev.Canceled {
							chosen := int(state.pos + 0.5)
							if chosen < 0 {
								chosen = 0
							} else if chosen >= n {
								chosen = n - 1
							}
							*selected = chosen
						}
						state.dragging = false
						return true
					}
					return false
				})
			}
			item.Children(func() {
				color := t.Text
				if i == *selected {
					color = t.Text
				} else if !t.Dark {
					color = t.TextMuted
				}
				if tab.Icon != nil {
					ui.Icon(c, tab.Icon).Size(16, 16).TextColor(color)
				}
				if tab.Label != "" {
					txt := ui.Text(c, tab.Label).FontSize(13).TextColor(color)
					if i == *selected {
						txt.Bold()
					}
				}
			})
		}
		overlay := ui.Box(c).Absolute().Top(2).Bottom(2).Left(2).Right(2).PassThrough()
		idx := targetPos
		press := pressTarget
		if motionEnabled(scope) {
			idx = overlay.AnimateTo("lens", targetPos, anim)
			press = overlay.AnimateTo("press", pressTarget, pressAnim)
		}
		overlay.Draw(func(p *ui.Painter, r ui.Rect) {
			*innerW = r.W
			w := r.W / float32(n)
			travel := clampFloat32(abs32(targetPos-idx), 0, 1.5)
			scaleX := 1 + 0.26*travel + 0.24*press
			scaleY := 1 - 0.10*travel + 0.60*press
			if stretch > 1 {
				scaleX += (stretch - 1) * 1.6
			}
			lensW := (w - 2) * scaleX
			lensH := r.H * scaleY
			if lensW < 4 {
				lensW = 4
			}
			if lensH < 4 {
				lensH = 4
			}
			cx := r.X + w*(idx+0.5)
			lens := themedBarLens(t, clampFloat32(press*0.85+travel*0.20, 0, 1))
			paintLens(p, ui.Rect{X: cx - lensW/2, Y: r.Y + (r.H-lensH)/2, W: lensW, H: lensH}, scope, lens, ui.Transparent)
		})
	})
	sx := stretch
	if motionEnabled(scope) {
		sx = bar.AnimateTo("stretch", stretch, spring(scope))
	}
	if sx != 1 {
		bar.Scale(sx, 1)
	}
	return bar
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// rubberBandIndex damps travel past the ends of the tab range, as iOS
// content resists a pull past its edge.
func rubberBandIndex(raw float32, n int) float32 {
	if raw < 0 {
		d := -raw
		return -(d * 0.35 / (1 + d*0.45))
	}
	if last := float32(n - 1); raw > last {
		d := raw - last
		return last + d*0.35/(1+d*0.45)
	}
	return raw
}

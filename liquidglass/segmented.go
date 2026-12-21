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
	t := scope.Theme
	style := opts.Style.withDefaults(scope, 18)
	seg := ui.SegmentedBase(c, selected, n)
	track := seg.Track.Padding(3).Radius(style.Radius).
		Material(glassMaterial(scope, style, false)).
		Border(1, t.Border.Alpha(0.7))
	if opts.Label != "" {
		track.Label(opts.Label)
	}
	track.Children(func() {
		// The lens paints behind the labels so the selected label stays
		// crisp while the backdrop beneath it refracts.
		overlay := ui.Box(c).Absolute().Top(3).Bottom(3).Left(3).Right(3).PassThrough()
		idx := float32(*selected)
		if motionEnabled(scope) {
			idx = overlay.AnimateTo("lens", float32(*selected), spring(scope))
		}
		overlay.Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W / float32(n)
			x := r.X + w*idx
			paintLens(p, ui.Rect{X: x + 1, Y: r.Y, W: w - 2, H: r.H}, scope, t.Lens, t.ClearTint)
		})
		for i, label := range labels {
			item := seg.Segment(i).Grow(1).Padding(6, 12).Radius(max(style.Radius-3, 4)).
				AlignItems(ui.Center).Justify(ui.Center).Label(label)
			item.Children(func() {
				txt := ui.Text(c, label).FontSize(13).TextColor(t.Text)
				if i == *selected {
					txt.Bold()
				}
			})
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
	style := opts.Style.withDefaults(scope, 22)
	list := ui.TabsBase(c, selected, n)
	bar := list.List
	bar.Padding(3).Radius(style.Radius).
		Material(glassMaterial(scope, style, false)).
		Border(1, t.Border.Alpha(0.7))
	accessible := opts.Label
	if accessible == "" {
		accessible = "Tabs"
	}
	bar.Label(accessible)

	type dragState struct {
		down     bool
		dragging bool
		startX   float32
		startPos float32
		pos      float32
		raw      float32
	}
	state := ui.Local(bar, "drag", func() dragState { return dragState{pos: float32(*selected), raw: float32(*selected)} })
	innerW := ui.Local(bar, "innerW", func() float32 { return 0 })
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
	if state.dragging {
		targetPos = state.pos
		anim = ui.Animation{Duration: 45 * time.Millisecond, Ease: ui.EaseOut}
	}
	stretch := float32(1)
	if overshoot > 0 {
		stretch = 1 + min(overshoot, 1)*0.06
	}

	bar.Children(func() {
		for i, tab := range tabs {
			item := list.Tab(i).Grow(1).Padding(7, 12).Radius(max(style.Radius-3, 4)).
				AlignItems(ui.Center).Justify(ui.Center).Gap(6).Label(tab.Label)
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
		overlay := ui.Box(c).Absolute().Top(3).Bottom(3).Left(3).Right(3).PassThrough()
		idx := targetPos
		if motionEnabled(scope) {
			idx = overlay.AnimateTo("lens", targetPos, anim)
		}
		overlay.Draw(func(p *ui.Painter, r ui.Rect) {
			*innerW = r.W
			w := r.W / float32(n)
			lensW := w - 2
			if stretch > 1 {
				lensW += (stretch - 1) * w * 2
			}
			x := r.X + w*idx + (w-lensW)/2
			paintLens(p, ui.Rect{X: x, Y: r.Y, W: lensW, H: r.H}, scope, t.Lens, t.ClearTint)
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

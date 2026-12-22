package liquidglass

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// SwitchOptions configures a glass switch.
type SwitchOptions struct {
	Scope *GlassScope
	Style Style
	// OnTint colors the track while on; zero uses the system green
	// (#34c759 light, #30d158 dark).
	OnTint ui.Color
	// OffTint colors the track while off; zero uses #e9e9ea in light and
	// #59595e in dark.
	OffTint ui.Color
}

type switchState struct {
	down      bool
	moved     bool
	startX    float32
	startPos  float32
	pos       float32
	lastPos   float32
	landing   bool
	startOn   bool
	commit    bool
	holdUntil time.Time
}

func rubberBandPull(v float32) float32 {
	sign := float32(1)
	if v < 0 {
		sign, v = -1, -v
	}
	return sign * (v * 0.35 / (1 + v*0.45))
}

// Switch is a 40×22 glass switch. At rest its 24×16 white pill thumb sits on
// a colored track; holding it lifts the thumb into a clear refracting glass
// lens that follows the pointer across the track (pulling past either end
// with rubber-band resistance and previewing the side it would land on). A
// tap toggles it, and dragging across commits the side it lands on, with a
// spring back to rest when released. Space and Enter toggle it while
// focused.
func Switch(c *ui.Context, on *bool, options ...SwitchOptions) ui.Element {
	var opts SwitchOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	const (
		trackW   = float32(40)
		trackH   = float32(22)
		inset    = float32(2)
		thumbW   = float32(24)
		thumbH   = float32(16)
		travelX  = trackW - thumbW - 2*inset
		dragSlop = float32(3)
	)
	rtl := c.Direction() == ui.RightToLeft

	root := ui.Box(c).Width(trackW).Height(trackH).Focusable().
		Role(ui.RoleSwitch)
	st := ui.Local(root, "switch", func() switchState {
		v := boolFloat32(*on)
		return switchState{pos: v, lastPos: v, landing: *on}
	})
	// Input handlers run before the next frame is built. The gesture stores
	// its result in the persistent state, and the build applies it to the
	// caller's binding so a local copy holds the new value just like MyGo's
	// own controls.
	if st.commit {
		*on = st.landing
		st.commit = false
	}
	root.Checked(*on)

	const minLift = 280 * time.Millisecond
	now := c.Now()
	root.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			st.down = true
			st.moved = false
			st.startX = ev.X
			st.startPos = clampFloat32(st.lastPos, 0, 1)
			st.pos = st.startPos
			st.landing = *on
			st.startOn = *on
			if motionEnabled(scope) {
				st.holdUntil = now.Add(minLift)
			}
			return true
		case ui.InputPointerMove:
			if !st.down {
				return false
			}
			dx := ev.X - st.startX
			if !st.moved && abs32(dx) > dragSlop {
				st.moved = true
			}
			if st.moved {
				dir := float32(1)
				if rtl {
					dir = -1
				}
				raw := st.startPos + dx*dir/travelX
				edge := clampFloat32(raw, 0, 1)
				st.pos = edge + rubberBandPull(raw-edge)
				if rtl {
					st.landing = ev.X <= trackW/2
				} else {
					st.landing = ev.X >= trackW/2
				}
			}
			return true
		case ui.InputPointerUp:
			if !st.down {
				return false
			}
			st.down = false
			if ev.Canceled {
				st.moved = false
				st.pos = boolFloat32(st.startOn)
				st.landing = st.startOn
				st.holdUntil = time.Time{}
				return true
			}
			target := st.landing
			if !st.moved {
				target = !st.startOn
			}
			st.moved = false
			st.landing = target
			st.pos = boolFloat32(target)
			st.commit = true
			return true
		case ui.InputKeyDown:
			if ev.Repeat {
				return false
			}
			if ev.Key == ui.KeySpace || ev.Key == ui.KeyEnter {
				target := !*on
				st.landing = target
				st.pos = boolFloat32(target)
				st.commit = true
				if motionEnabled(scope) {
					st.holdUntil = now.Add(minLift)
				}
				return true
			}
		}
		return false
	})

	previewOn := *on
	if st.down && st.moved {
		previewOn = st.landing
	}
	posTarget := boolFloat32(previewOn)
	if st.down && st.moved {
		posTarget = st.pos
	}
	posAnim := spring(scope)
	if st.down && st.moved {
		posAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.08}}
	}
	pos := posTarget
	if motionEnabled(scope) {
		pos = root.AnimateTo("pos", posTarget, posAnim)
	}
	st.lastPos = pos
	liftTarget := float32(0)
	liftAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.34}}
	if !motionEnabled(scope) {
		if st.down {
			liftTarget = 1
		}
		st.holdUntil = time.Time{}
	} else if st.down {
		liftTarget = 1
	} else if !st.holdUntil.IsZero() {
		if now.Before(st.holdUntil) {
			// Keep a quick tap lifted long enough for the thumbnail to swell
			// and fall back visibly.
			liftTarget = 1
			c.After(st.holdUntil.Sub(now))
		} else {
			st.holdUntil = time.Time{}
		}
	}
	if liftTarget == 0 {
		liftAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.16}}
	}
	lift := liftTarget
	if motionEnabled(scope) {
		lift = root.AnimateTo("lift", liftTarget, liftAnim)
	}

	onColor := opts.OnTint
	if onColor.A == 0 {
		onColor = ui.Hex("#34c759")
		if t.Dark {
			onColor = ui.Hex("#30d158")
		}
	}
	offColor := opts.OffTint
	if offColor.A == 0 {
		offColor = ui.Hex("#e9e9ea")
		if t.Dark {
			offColor = ui.Hex("#59595e")
		}
	}
	trackTarget := offColor
	if previewOn {
		trackTarget = onColor
	}
	trackCol := trackTarget
	if motionEnabled(scope) {
		trackCol = root.AnimateColor("track", trackTarget, ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut})
	}
	root.Value(fmt.Sprintf("%v", *on))

	e := clampFloat32(lift, 0, 1.35)
	lens := themedThumbLens(t, clampFloat32(e, 0, 1))
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, trackCol, r.H/2)
		dir := float32(1)
		offCenter := r.X + inset + thumbW/2
		if rtl {
			dir = -1
			offCenter = r.X + trackW - inset - thumbW/2
		}
		cx := offCenter + pos*travelX*dir
		cy := r.Y + r.H/2
		grow := e
		lensW := thumbW + 20*grow
		lensH := thumbH + 14*grow
		if e > 0.02 {
			lensRect := ui.Rect{X: cx - lensW/2, Y: cy - lensH/2, W: lensW, H: lensH}
			p.Shadow(lensRect, lensH/2, 0, 2, 5+3*grow, 0, ui.RGBA(0, 0, 0, 0.18+0.08*grow))
			paintLens(p, lensRect, scope, lens, ui.Transparent)
		}
		faceOp := 1 - clampFloat32(e, 0, 1)
		if faceOp > 0.01 {
			face := ui.Rect{X: cx - thumbW/2, Y: cy - thumbH/2, W: thumbW, H: thumbH}
			p.Shadow(face, thumbH/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.16*faceOp))
			p.Fill(face, ui.RGBA(255, 255, 255, 0.97*faceOp), thumbH/2)
		}
	})
	return root
}

// SliderOptions configures a glass slider.
type SliderOptions struct {
	Scope *GlassScope
	Style Style
	// Step snaps values to multiples of Step above lo when positive.
	Step float64
	// Label is the accessible name of the slider.
	Label string
}

// Slider returns a glass slider whose thumb is a rounded capsule: it rests
// as a restrained solid pill and swells into a larger, transparent
// refracting liquid glass lens while hovered or dragged, with spring-loaded
// travel. Drag, arrow keys, Home and End set the bound value.
func Slider(c *ui.Context, value *float64, lo, hi float64, options ...SliderOptions) ui.Element {
	var opts SliderOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	s := ui.SliderBase(c, value, lo, hi).Height(controlH).PaddingX(18)
	if opts.Label != "" {
		s.Label(opts.Label)
	}
	if opts.Step > 0 {
		s.Step(opts.Step)
	}

	atTarget := float32(0)
	if hi > lo {
		atTarget = float32((*value - lo) / (hi - lo))
	}
	atTarget = clampFloat32(atTarget, 0, 1)
	if c.Direction() == ui.RightToLeft {
		atTarget = 1 - atTarget
	}
	pressed := s.Pressed()
	hovered := s.Hovered()
	energyTarget := float32(0)
	if pressed {
		energyTarget = 1
	} else if hovered {
		energyTarget = 0.35
	}
	energy := energyTarget
	disp := atTarget
	if motionEnabled(scope) {
		disp = s.AnimateTo("pos", atTarget, quickSpring(scope))
		energy = s.AnimateTo("energy", energyTarget, spring(scope))
	}
	// Hover only warms the thumb; holding or dragging opens it into a
	// larger, transparent liquid glass lens that pinches what it covers.
	lens := themedThumbLens(t, energy)

	s.Draw(func(p *ui.Painter, r ui.Rect) {
		inset := float32(18)
		cy := r.Y + r.H/2
		track := ui.Rect{X: r.X + inset, Y: cy - 3, W: r.W - 2*inset, H: 6}
		if track.W < 0 {
			track.W = 0
		}
		trackColor := t.TextMuted.Alpha(0.30)
		if t.Dark {
			trackColor = ui.RGBA(255, 255, 255, 0.18)
		}
		if scope.ReduceTransparency {
			trackColor = ui.RGBA(128, 128, 128, 0.45)
		}
		p.Fill(track, trackColor, 3)
		progress := track
		progress.W = track.W * disp
		if progress.W > 0 {
			p.Fill(progress, t.Accent.Alpha(0.82), 3)
		}
		// A capsule (wider than tall) like a slider handle: it grows by nearly
		// half its rest size while pressed, with a spring overshoot.
		scale := 1 + 0.52*energy
		tw, th := 26*scale, 18*scale
		cx := r.X + inset + (r.W-2*inset)*disp
		if energy > 0.04 && !scope.ReduceTransparency {
			halo := max(tw, th)/2 + 4*energy
			p.Fill(ui.Rect{X: cx - halo, Y: cy - halo, W: halo * 2, H: halo * 2},
				t.Accent.Alpha(0.07*energy), halo)
		}
		knob := ui.Rect{X: cx - tw/2, Y: cy - th/2, W: tw, H: th}
		p.Shadow(knob, th/2, 0, 1, 2.5, 0, ui.RGBA(0, 0, 0, 0.20))
		paintLens(p, knob, scope, lens, ui.Transparent)
	})
	return s
}

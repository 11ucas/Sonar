package liquidglass

import (
	"github.com/egoist/mygo/ui"
)

// SwitchOptions configures a glass switch.
type SwitchOptions struct {
	Scope *GlassScope
	Style Style
	// OnTint colors the track while the switch is on; zero uses the
	// theme accent.
	OnTint ui.Color
}

// Switch returns a glass switch whose knob is a refracting lens that
// stretches while pressed and springs elastically between the off and on
// positions.
func Switch(c *ui.Context, on *bool, options ...SwitchOptions) ui.Element {
	var opts SwitchOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	const (
		width, height = float32(52), float32(32)
		pad           = float32(3)
		knobD         = height - 2*pad
	)
	sw := ui.SwitchBase(c, on).Width(width).Height(height).Radius(height / 2)
	pressed := sw.Pressed()
	hovered := sw.Hovered()

	posTarget := float32(0)
	if *on {
		posTarget = 1
	}
	pos := posTarget
	energyTarget := boolFloat32(pressed)
	energy := energyTarget
	if motionEnabled(scope) {
		pos = sw.AnimateTo("pos", posTarget, spring(scope))
		energy = sw.AnimateTo("energy", energyTarget, spring(scope))
	}

	off := ui.RGBA(0, 0, 0, 0.14)
	if t.Dark {
		off = ui.RGBA(255, 255, 255, 0.16)
	}
	if hovered && !*on {
		off = off.Alpha(1.35)
	}
	onColor := opts.OnTint
	if onColor.A == 0 {
		onColor = t.Accent.Alpha(0.90)
	}
	target := off
	if *on {
		target = onColor
	}
	if motionEnabled(scope) {
		sw.Background(sw.AnimateColor("track", target, spring(scope)))
	} else {
		sw.Background(target)
	}
	sw.Border(1, t.Border.Alpha(0.8))
	sw.AnimatePose(poseFor(scope, pressed, hovered, 0.96, 1.025), spring(scope))

	// While pressed or gliding between ends, the knob swells and opens from
	// a solid thumb into a transparent refracting lens.
	mid := 4 * pos * (1 - pos)
	open := max(energy, mid)
	lens := themedLens(t, t.ThumbTint, t.ClearTint.Alpha(0.55), open)

	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		kw := knobD * (1 + 0.34*open)
		kh := knobD * (1 + 0.10*open)
		travel := r.W - 2*pad - kw
		if travel < 0 {
			travel = 0
		}
		x := r.X + pad + pos*travel
		y := r.Y + (r.H-kh)/2
		knob := ui.Rect{X: x, Y: y, W: kw, H: kh}
		p.Shadow(knob, kh/2, 0, 1, 2.5, 0, ui.RGBA(0, 0, 0, 0.20))
		paintLens(p, knob, scope, lens, ui.Transparent)
	})
	return sw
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
	s := ui.SliderBase(c, value, lo, hi).Height(36).PaddingX(24)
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
	// larger, transparent liquid glass lens.
	lens := themedLens(t, t.ThumbTint, t.ClearTint.Alpha(0.55), energy)

	s.Draw(func(p *ui.Painter, r ui.Rect) {
		inset := float32(24)
		cy := r.Y + r.H/2
		track := ui.Rect{X: r.X + inset, Y: cy - 4, W: r.W - 2*inset, H: 8}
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
		p.Fill(track, trackColor, 4)
		progress := track
		progress.W = track.W * disp
		if progress.W > 0 {
			p.Fill(progress, t.Accent.Alpha(0.82), 4)
		}
		// A capsule (wider than tall) like a slider handle: it grows by nearly
		// half its rest size while pressed, with a spring overshoot.
		scale := 1 + 0.52*energy
		tw, th := 32*scale, 24*scale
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

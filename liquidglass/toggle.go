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

	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		// The knob stretches horizontally while pressed and mid-travel, as
		// a soft droplet, then springs back into a circle.
		kw := knobD * (1 + 0.30*energy)
		kh := knobD * (1 - 0.06*energy)
		travel := r.W - 2*pad - kw
		if travel < 0 {
			travel = 0
		}
		x := r.X + pad + pos*travel
		y := r.Y + (r.H-kh)/2
		knob := ui.Rect{X: x, Y: y, W: kw, H: kh}
		paintLens(p, knob, scope, t.Lens, ui.Transparent)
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

// Slider returns a glass slider whose thumb is a refracting lens that grows
// and glows while hovered or dragged, with spring-loaded travel. Drag, arrow
// keys, Home and End set the bound value.
func Slider(c *ui.Context, value *float64, lo, hi float64, options ...SliderOptions) ui.Element {
	var opts SliderOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	s := ui.SliderBase(c, value, lo, hi).Height(28).PaddingX(13)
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

	s.Draw(func(p *ui.Painter, r ui.Rect) {
		inset := float32(14)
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
			p.Fill(progress, t.Accent.Alpha(0.88), 4)
		}
		size := float32(22) * (1 + 0.30*energy)
		cx := r.X + inset + (r.W-2*inset)*disp
		if energy > 0.02 && !scope.ReduceTransparency {
			halo := size/2 + 5*energy
			p.Fill(ui.Rect{X: cx - halo, Y: cy - halo, W: halo * 2, H: halo * 2},
				t.Accent.Alpha(0.16*energy), halo)
		}
		knob := ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}
		paintLens(p, knob, scope, t.Lens, ui.Transparent)
	})
	return s
}

package liquidglass

import (
	"time"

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
// springs between the off and on positions.
func Switch(c *ui.Context, on *bool, options ...SwitchOptions) ui.Element {
	var opts SwitchOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	const (
		width, height = float32(52), float32(32)
		pad, knobSize = float32(3), float32(26)
	)
	sw := ui.SwitchBase(c, on).Width(width).Height(height).Radius(height / 2)
	off := t.TextMuted.Alpha(0.26)
	if t.Dark {
		off = ui.RGBA(255, 255, 255, 0.14)
	}
	onColor := opts.OnTint
	if onColor.A == 0 {
		onColor = t.Accent.Alpha(0.88)
	}
	target := off
	if *on {
		target = onColor
	}
	if motionEnabled(scope) {
		anim := ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
		sw.Background(sw.AnimateColor("track", target, anim))
	} else {
		sw.Background(target)
	}
	sw.Border(1, t.Border.Alpha(0.8))
	sw.Children(func() {
		knob := ui.Box(c).Absolute().Top(pad).Left(pad).Size(knobSize, knobSize).
			Radius(knobSize / 2).PassThrough()
		to := float32(0)
		if *on {
			to = width - 2*pad - knobSize
		}
		if motionEnabled(scope) {
			to = knob.AnimateTo("knob", to, spring(scope))
		}
		knob.Translate(to, 0)
		knob.Draw(func(p *ui.Painter, r ui.Rect) {
			paintLens(p, r, scope, t.Lens, ui.Transparent)
		})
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

// Slider returns a glass slider whose thumb is a refracting lens. Drag,
// arrow keys, Home and End set the bound value.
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
	const thumb = float32(22)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := float32(0)
		if hi > lo {
			at = float32((*value - lo) / (hi - lo))
		}
		if at < 0 {
			at = 0
		} else if at > 1 {
			at = 1
		}
		if c.Direction() == ui.RightToLeft {
			at = 1 - at
		}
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
		progress.W = track.W * at
		if progress.W > 0 {
			p.Fill(progress, t.Accent.Alpha(0.85), 4)
		}
		cx := r.X + inset + (r.W-2*inset)*at
		knob := ui.Rect{X: cx - thumb/2, Y: cy - thumb/2, W: thumb, H: thumb}
		paintLens(p, knob, scope, t.Lens, ui.Transparent)
	})
	return s
}

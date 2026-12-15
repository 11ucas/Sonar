package mainwin

import (
	"math"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

type transferRippleKind uint8

const (
	rippleUpload transferRippleKind = iota
	rippleDownload
	rippleRemote
	rippleComplete
)

const (
	transferRippleStartDuration    = 1100 * time.Millisecond
	transferRippleCompleteDuration = 780 * time.Millisecond
	transferRippleCooldown         = 180 * time.Millisecond
	transferRippleMaxActive        = 2
)

type transferRipple struct {
	kind      transferRippleKind
	startedAt time.Time
	duration  time.Duration
	origin    ui.Point
	hasOrigin bool
}

// transferRippleShaderSource is a Kage fragment shader rendering an Apple
// NameDrop / Liquid Glass optical water ripple: real-time backdrop refraction
// with subtle RGB chromatic dispersion, luminous crest speculars, and a soft
// secondary trailing wake. Pixels outside the active wave bands return
// transparent premultiplied alpha so underlying UI stays completely crisp.
const transferRippleShaderSource = `package main

var Origin vec2
var Progress float
var MaxRadius float
var Strength float
var MaxDisp float
var Accent vec3
var Dark float

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	delta := pos - Origin
	dist := length(delta)

	r1 := Progress * MaxRadius
	bw1 := mix(56.0, 108.0, Progress)
	d1 := (dist - r1) / bw1

	r2 := r1 - bw1*1.12
	bw2 := bw1 * 0.72
	d2 := (dist - r2) / bw2

	out1 := abs(d1) > 1.65
	out2 := r2 <= 0.0 || abs(d2) > 1.45
	if out1 && out2 {
		return vec4(0.0)
	}

	dir := vec2(0.0, 1.0)
	if dist > 0.001 {
		dir = delta / dist
	}

	env1 := exp(-d1*d1*3.2) * smoothstep(1.65, 0.95, abs(d1))
	env2 := 0.0
	if r2 > 0.0 {
		env2 = 0.42 * exp(-d2*d2*3.6) * smoothstep(1.45, 0.85, abs(d2)) * smoothstep(0.0, 36.0, r2)
	}

	// Physical water wave surface slope (derivative of Gaussian crest).
	slope1 := -d1 * env1 * 2.1
	slope2 := -d2 * env2 * 1.6
	dispMag := (slope1 + slope2) * MaxDisp * Strength

	// Subtle prismatic RGB chromatic dispersion across the refracting wave.
	pR := clamp(pos-dir*(dispMag*1.18), vec2(0.0), sz)
	pG := clamp(pos-dir*dispMag, vec2(0.0), sz)
	pB := clamp(pos-dir*(dispMag*0.82), vec2(0.0), sz)

	sR := backdropSample(pR)
	sG := backdropSample(pG)
	sB := backdropSample(pB)
	base := vec3(sR.r, sG.g, sB.b)

	// Crisp specular ridge + gentle iridescent Liquid Glass rim along the crest.
	crest1 := exp(-d1*d1*16.0) * smoothstep(1.65, 0.95, abs(d1))
	crest2 := 0.0
	if r2 > 0.0 {
		crest2 = 0.32 * exp(-d2*d2*14.0) * smoothstep(1.45, 0.85, abs(d2)) * smoothstep(0.0, 36.0, r2)
	}
	crest := crest1 + crest2

	irid := vec3(
		smoothstep(-0.65, 0.55, d1),
		0.72,
		smoothstep(0.65, -0.55, d1),
	)
	rimTint := mix(Accent, irid, 0.28)
	highlightColor := mix(rimTint, vec3(1.0, 1.0, 1.0), 0.56)

	var sheenGain float
	var glowGain float
	if Dark > 0.5 {
		sheenGain = 0.44 * Strength
		glowGain = 0.22 * Strength
		rgb := base + highlightColor*(crest*sheenGain) + rimTint*((env1+env2*0.7)*glowGain)
		rgb = clamp(rgb, 0.0, 1.0)
		alpha := clamp((env1+env2)*1.35, 0.0, 1.0) * smoothstep(0.0, 0.06, Strength)
		return vec4(rgb*alpha, alpha)
	}

	// Light mode: balance luminous crest with subtle cool-tinted caustic rim
	// so the optical wave remains vivid against bright surfaces.
	sheenGain = 0.30 * Strength
	glowGain = 0.20 * Strength
	rgb := mix(base, rimTint, clamp((env1+env2*0.65)*glowGain, 0.0, 0.38))
	rgb = rgb + highlightColor*(crest*sheenGain)
	rgb = clamp(rgb, 0.0, 1.0)
	alpha := clamp((env1+env2)*1.35, 0.0, 1.0) * smoothstep(0.0, 0.06, Strength)
	return vec4(rgb*alpha, alpha)
}
`

var (
	transferRippleShaderOnce sync.Once
	transferRippleShaderInst *shader.Shader
	transferRippleShaderErr  error
)

func getTransferRippleShader() (*shader.Shader, error) {
	transferRippleShaderOnce.Do(func() {
		transferRippleShaderInst, transferRippleShaderErr = shader.Compile(transferRippleShaderSource)
	})
	return transferRippleShaderInst, transferRippleShaderErr
}

func rippleKindForDirection(dir transfer.Direction) transferRippleKind {
	switch dir {
	case transfer.DirectionUpload:
		return rippleUpload
	case transfer.DirectionDownload:
		return rippleDownload
	default:
		return rippleRemote
	}
}

func rippleAccentRGB(p theme.Palette, kind transferRippleKind) ([3]float32, ui.Color) {
	var col ui.Color
	switch kind {
	case rippleDownload:
		// Crisp aqua / sky-teal dispersion for incoming downloads.
		col = ui.RGB(45, 200, 220)
		if !p.Dark {
			col = ui.RGB(14, 165, 200)
		}
	case rippleComplete:
		// Subtle emerald / success shimmer for completion arrival.
		col = p.AccentSuccess
		if col.A == 0 {
			col = ui.RGB(52, 211, 153)
		}
	case rippleRemote:
		// Luminous cyan-indigo tint for remote-to-remote transfers.
		col = ui.RGB(96, 165, 250)
		if !p.Dark {
			col = ui.RGB(59, 130, 246)
		}
	default: // rippleUpload
		col = p.TechBlue
		if col.A == 0 {
			col = ui.RGB(56, 189, 248)
		}
	}
	return [3]float32{
		float32(col.R) / 255.0,
		float32(col.G) / 255.0,
		float32(col.B) / 255.0,
	}, col
}

// rippleEaseOut maps linear progress t in [0,1] to a snappy-launch, graceful-tail
// propagation curve reminiscent of iOS NameDrop's expanding wave.
func rippleEaseOut(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 1 - float32(math.Pow(float64(1-t), 2.5))
}

// rippleEnvelope returns the normalized optical intensity envelope in [0,1]:
// quick attack in the first 8%, sustained glide, and silky fade-out over the tail.
func rippleEnvelope(t float32) float32 {
	if t <= 0 || t >= 1 {
		return 0
	}
	attack := float32(1)
	if t < 0.08 {
		attack = t / 0.08
	}
	decay := float32(1)
	if t > 0.56 {
		u := (t - 0.56) / 0.44
		decay = 1 - u*u*(3-2*u)
	}
	return attack * decay
}

// rippleMaxRadius computes the distance from origin to the farthest corner of r
// plus a small margin so the wave exits cleanly beyond the viewport edges.
func rippleMaxRadius(r ui.Rect, origin ui.Point) float32 {
	dx := max(origin.X, r.W-origin.X)
	dy := max(origin.Y, r.H-origin.Y)
	return float32(math.Hypot(float64(dx), float64(dy))) + 110
}

// capturePendingTransferOrigin snapshots the last known pointer position inside
// the window so drag-and-drop cross-device transfers erupt right from the drop point.
func (a *App) capturePendingTransferOrigin() {
	if a.hasLastWindowPointer {
		a.pendingTransferOrigin = a.lastWindowPointer
		a.hasPendingTransferOrigin = true
	} else {
		a.hasPendingTransferOrigin = false
	}
}

func (a *App) clearPendingTransferOrigin() {
	a.hasPendingTransferOrigin = false
	a.pendingTransferOrigin = ui.Point{}
}

func (a *App) consumePendingTransferOrigin() (ui.Point, bool) {
	if !a.hasPendingTransferOrigin {
		return ui.Point{}, false
	}
	pt := a.pendingTransferOrigin
	a.hasPendingTransferOrigin = false
	a.pendingTransferOrigin = ui.Point{}
	return pt, true
}

// triggerTransferRipple queues an optical water ripple for a cross-device transfer
// start or completion event. Honors OS ReduceMotion, coalesces rapid bursts, and
// caps concurrent waves to keep the screen clean.
func (a *App) triggerTransferRipple(kind transferRippleKind, origin ui.Point, hasOrigin bool) {
	if a.lastPrefs.ReduceMotion {
		a.transferRipples = nil
		return
	}

	now := time.Now()
	if !a.lastRippleTriggerAt.IsZero() && now.Sub(a.lastRippleTriggerAt) < transferRippleCooldown {
		// Allow a completion ripple to supersede a very recent same-type burst only after cooldown.
		return
	}
	a.lastRippleTriggerAt = now

	dur := transferRippleStartDuration
	if kind == rippleComplete {
		dur = transferRippleCompleteDuration
	}

	ripple := transferRipple{
		kind:      kind,
		duration:  dur,
		origin:    origin,
		hasOrigin: hasOrigin,
	}

	if len(a.transferRipples) >= transferRippleMaxActive {
		copy(a.transferRipples, a.transferRipples[len(a.transferRipples)-transferRippleMaxActive+1:])
		a.transferRipples = a.transferRipples[:transferRippleMaxActive-1]
	}
	a.transferRipples = append(a.transferRipples, ripple)

	if a.win != nil {
		a.win.Invalidate()
	}
}

// viewTransferRippleOverlay mounts a full-window PassThrough overlay that paints
// active optical transfer ripples above the workspace without blocking interaction.
func (a *App) viewTransferRippleOverlay(c *ui.Context) {
	if len(a.transferRipples) == 0 {
		return
	}
	if c.Preferences().ReduceMotion {
		a.transferRipples = nil
		return
	}

	ui.Overlay(c, func() {
		ui.Box(c.Key("overlay:transfer-ripple")).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			PassThrough().
			Draw(func(painter *ui.Painter, r ui.Rect) {
				a.paintTransferRipples(painter, r)
			})
	})
}

func (a *App) paintTransferRipples(painter *ui.Painter, r ui.Rect) {
	if len(a.transferRipples) == 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	prefs := painter.Preferences()
	if prefs.ReduceMotion {
		a.transferRipples = nil
		return
	}

	now := painter.Now()
	if now.IsZero() {
		now = time.Now()
	}

	sh, shErr := getTransferRippleShader()
	useShader := !prefs.ReduceTransparency && shErr == nil && sh != nil

	darkFlag := float32(0)
	if a.palette.Dark {
		darkFlag = 1
	}

	kept := a.transferRipples[:0]
	for i := range a.transferRipples {
		rp := a.transferRipples[i]
		if rp.startedAt.IsZero() {
			rp.startedAt = now
		}
		elapsed := now.Sub(rp.startedAt)
		if elapsed < 0 {
			elapsed = 0
		}
		if elapsed >= rp.duration {
			continue
		}

		t := float32(elapsed) / float32(rp.duration)
		prog := rippleEaseOut(t)
		env := rippleEnvelope(t)

		origin := ui.Point{X: r.W * 0.5, Y: 0}
		if rp.hasOrigin {
			origin.X = min(max(rp.origin.X, 0), r.W)
			origin.Y = min(max(rp.origin.Y, 0), r.H)
		}
		maxRad := rippleMaxRadius(r, origin)

		maxDisp := float32(18.0)
		strengthScale := float32(1.0)
		if rp.kind == rippleComplete {
			maxDisp = 10.5
			strengthScale = 0.72
		}

		accentRGB, accentCol := rippleAccentRGB(a.palette, rp.kind)
		strength := env * strengthScale

		if useShader {
			sh.Draw(painter, r, shader.Options{
				Uniforms: map[string]any{
					"Origin":    [2]float32{origin.X, origin.Y},
					"Progress":  prog,
					"MaxRadius": maxRad,
					"Strength":  strength,
					"MaxDisp":   maxDisp,
					"Accent":    accentRGB,
					"Dark":      darkFlag,
				},
			})
		} else {
			paintTransferRippleFallback(painter, r, origin, prog*maxRad, strength, accentCol)
		}

		kept = append(kept, rp)
	}
	a.transferRipples = kept

	if len(a.transferRipples) > 0 {
		painter.AnimationFrame()
	}
}

// paintTransferRippleFallback renders crisp, non-refractive expanding rings when
// OS ReduceTransparency is active or shader compilation is unavailable.
func paintTransferRippleFallback(painter *ui.Painter, r ui.Rect, origin ui.Point, radius, strength float32, accent ui.Color) {
	if radius <= 1 || strength <= 0.01 {
		return
	}
	painter.Clip(r, 0, func() {
		outerRect := ui.Rect{
			X: r.X + origin.X - radius,
			Y: r.Y + origin.Y - radius,
			W: radius * 2,
			H: radius * 2,
		}
		painter.Stroke(outerRect, accent.Alpha(0.55*strength), radius, 2.5)

		innerRadius := radius - 38
		if innerRadius > 4 {
			innerRect := ui.Rect{
				X: r.X + origin.X - innerRadius,
				Y: r.Y + origin.Y - innerRadius,
				W: innerRadius * 2,
				H: innerRadius * 2,
			}
			painter.Stroke(innerRect, accent.Alpha(0.28*strength), innerRadius, 1.5)
		}
	})
}

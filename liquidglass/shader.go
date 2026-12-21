package liquidglass

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// lensShader refracts the backdrop inside a rounded lens. pos is relative to
// the lens rectangle (the box the shader draws). Center, Half and Radius
// describe the lens shape; the shader samples the backdrop at an offset
// scaled toward the center (magnification) with extra bending near the rim,
// plus a slight chromatic split and a specular rim highlight.
var lensShader = shader.MustCompile(`package main

var Center vec2
var Half vec2
var Radius float
var Magnify float
var Refract float
var Dispersion float
var Rim float
var EdgeWidth float
var Pinch float
var Tint vec4

func sdRoundBox(p vec2, b vec2, r float) float {
	q := abs(p) - b + vec2(r, r)
	return length(max(q, vec2(0, 0))) + min(max(q.x, q.y), 0.0) - r
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos - Center
	d := sdRoundBox(q, Half, Radius)
	a := clamp(0.5 - d, 0.0, 1.0)
	if a <= 0.0 {
		return vec4(0, 0, 0, 0)
	}
	edge := clamp(-d/EdgeWidth, 0.0, 1.0)
	// Pull the sample point toward the center: the middle magnifies by
	// 1/Magnify, and the rim bends more strongly, as a thick rounded lens.
	bend := (1.0 - edge) * (1.0 - edge)
	k := (1.0 / Magnify) * (1.0 - Refract*bend + Pinch*bend)
	s := q * k
	sample := Center + s
	spread := Dispersion * bend
	sr := Center + s*(1.0-spread)
	sb := Center + s*(1.0+spread)
	base := backdropSample(pos)
	rc := backdropSample(sr)
	gc := backdropSample(sample)
	bc := backdropSample(sb)
	col := vec3(rc.r, gc.g, bc.b)
	al := max(base.a, gc.a)
	// Rim highlight, brighter along the top edge.
	top := clamp(0.5 - q.y/max(Half.y, 0.001), 0.0, 1.0)
	hl := (1.0 - edge)
	hl = hl * hl * hl * Rim * (0.05 + 0.16*top)
	col = col + vec3(hl, hl, hl)
	// Tint with straight alpha blended in premultiplied space. Resting
	// thumbs carry a high tint alpha so they read as solid pills; pressed
	// lenses carry a low alpha and stay transparent.
	ta := clamp(Tint.a*(0.86+0.14*edge), 0.0, 1.0)
	col = col*(1.0-ta) + Tint.rgb*ta
	al = al*(1.0-ta) + ta
	return vec4(col*al, al) * a
}
`)

// highlightShader draws a radial specular glow following the pointer.
var highlightShader = shader.MustCompile(`package main

var Center vec2
var Radius float
var Intensity float
var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
	d := length(pos-Center) / max(Radius, 0.001)
	g := clamp(1.0-d, 0.0, 1.0)
	a := g*g*Intensity*Tint.a
	return vec4(Tint.rgb*a, a)
}
`)

// paintLens draws the refracting lens in r. On a CPU renderer (or with
// reduced transparency) it falls back to the glass plugin's Clear material,
// which is fast and matches the platform's material behaviour.
func paintLens(p *ui.Painter, r ui.Rect, scope GlassScope, lens LensOptions, tint ui.Color) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	lens = lens.withDefaults(scope.Theme)
	if tint.A > 0 {
		lens.Tint = tint
	}
	radius := min(r.W, r.H) / 2
	if scope.ReduceTransparency || (!p.Accelerated() && r.W*r.H > 6000) {
		glass.Paint(p, r, radius, glass.Glass{Style: glass.Clear, Tint: lens.Tint})
		return
	}
	paintLensShader(p, r, lens)
}

func paintLensShader(p *ui.Painter, r ui.Rect, lens LensOptions) {
	halfX, halfY := r.W/2, r.H/2
	edge := min(halfX, halfY) * 0.55
	if edge <= 0 {
		edge = 1
	}
	// A pinching thumb lens samples outside its own outline, so paint and
	// capture the backdrop over a larger rectangle around the lens.
	margin := float32(0)
	if lens.Pinch > 0 {
		margin = (halfX+halfY)*lens.Pinch + 2
	}
	draw := ui.Rect{X: r.X - margin, Y: r.Y - margin, W: r.W + 2*margin, H: r.H + 2*margin}
	lensShader.Draw(p, draw, shader.Options{Uniforms: map[string]any{
		"Center":     []float32{halfX + margin, halfY + margin},
		"Half":       []float32{halfX, halfY},
		"Radius":     min(halfX, halfY),
		"Magnify":    lens.Magnify,
		"Refract":    lens.Refraction,
		"Pinch":      lens.Pinch,
		"Dispersion": lens.Dispersion,
		"Rim":        lens.Rim,
		"EdgeWidth":  edge,
		"Tint":       lens.Tint,
	}})
}

func paintHighlight(p *ui.Painter, r ui.Rect, cx, cy float32, intensity float32, tint ui.Color) {
	if r.W <= 0 || r.H <= 0 || intensity <= 0 {
		return
	}
	if !p.Accelerated() {
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: cx / r.W, Y: cy / r.H},
			Radius: max(r.W, r.H) * 0.75,
			Stops:  []ui.GradientStop{{Color: tint.Alpha(intensity), At: 0}, {Color: ui.Transparent, At: 1}},
		}, min(r.W, r.H)/2)
		return
	}
	highlightShader.Draw(p, r, shader.Options{Uniforms: map[string]any{
		"Center":    []float32{cx, cy},
		"Radius":    max(r.W, r.H) * 0.75,
		"Intensity": intensity,
		"Tint":      tint,
	}})
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

package liquidglass

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// ColorPickerOptions configures a ColorPicker.
type ColorPickerOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name; zero uses "Color".
	Label string
	// Size is the wheel diameter; zero uses 240 DIPs.
	Size float32
	// Disabled makes the wheel non-interactive and dimmed.
	Disabled bool
	// OnChange runs as the color changes, with a lowercase #rrggbb hex.
	OnChange func(string)
	// OnCommit runs when a drag or key press ends.
	OnCommit func(string)
}

type colorWheelState struct {
	h, s, v   float64
	seen      string
	dirty     bool
	down      bool
	keyChange bool
}

// ColorPicker is a hue and saturation color wheel. A small knob filled with
// the chosen color marks the color; pressing the wheel lifts the knob into
// a clear refracting liquid glass lens that follows the pointer, showing
// the wheel colors bent at its rim with a dot at the exact color. Arrow
// keys turn the hue and change the saturation (hold Shift for steps of 10)
// while focused. Values are lowercase six-digit hex colors.
func ColorPicker(c *ui.Context, value *string, options ...ColorPickerOptions) ui.Element {
	var opts ColorPickerOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	label := opts.Label
	if label == "" {
		label = "Color"
	}
	size := opts.Size
	if size <= 0 {
		size = 240
	}
	pixels := int(math.Round(float64(size) * 2))
	if pixels > 768 {
		pixels = 768
	}
	if pixels < 64 {
		pixels = 64
	}

	startVal := *value
	if startVal == "" {
		startVal = "#007aff"
	}
	h0, s0, v0, ok := cpParseHex(startVal)
	if !ok {
		h0, s0, v0 = 211, 1, 1
	}

	root := ui.Box(c).Width(size).Height(size).Focusable().
		Role(ui.RoleSlider).RoleDescription("color wheel").Label(label)
	if opts.Disabled {
		root.Disabled(true)
	}
	st := ui.Local(root, "color-wheel", func() colorWheelState {
		return colorWheelState{h: h0, s: s0, v: v0, seen: *value}
	})

	if *value != st.seen {
		st.seen = *value
		if val := *value; val != "" {
			if nh, ns, nv, ok := cpParseHex(val); ok {
				if ns > 0 && nv > 0 {
					st.h = nh
				}
				if nv > 0 {
					st.s = ns
				}
				st.v = nv
			}
		}
	}
	current := cpHsvToHex(st.h, st.s, st.v)
	if st.dirty {
		st.dirty = false
		if current != *value {
			*value = current
			st.seen = current
			if opts.OnChange != nil {
				opts.OnChange(current)
			}
		}
	}
	root.Value(current)

	radius := float64(size) / 2
	pick := func(x, y float32) {
		dx := float64(x) - radius
		dy := float64(y) - radius
		dist := math.Hypot(dx, dy)
		st.h = cpWrap(math.Atan2(dy, dx) * 180 / math.Pi)
		st.s = math.Max(0, math.Min(1, dist/radius))
		st.v = 1
		st.dirty = true
	}
	commit := func() {
		if opts.OnCommit != nil {
			opts.OnCommit(cpHsvToHex(st.h, st.s, st.v))
		}
	}

	root.HandleInput(func(ev ui.InputEvent) bool {
		if opts.Disabled {
			return false
		}
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			st.down = true
			pick(ev.X, ev.Y)
			return true
		case ui.InputPointerMove:
			if !st.down {
				return false
			}
			pick(ev.X, ev.Y)
			return true
		case ui.InputPointerUp:
			if !st.down {
				return false
			}
			st.down = false
			if !ev.Canceled {
				commit()
			}
			return true
		case ui.InputKeyDown:
			step := 1.0
			if ev.Mods&ui.Shift != 0 {
				step = 10
			}
			changed := false
			switch ev.Key {
			case ui.KeyRight:
				st.h = cpWrap(st.h + step)
				st.v = 1
				changed = true
			case ui.KeyLeft:
				st.h = cpWrap(st.h - step)
				st.v = 1
				changed = true
			case ui.KeyUp:
				st.s = math.Max(0, math.Min(1, st.s+step/100))
				st.v = 1
				changed = true
			case ui.KeyDown:
				st.s = math.Max(0, math.Min(1, st.s-step/100))
				st.v = 1
				changed = true
			}
			if changed {
				st.dirty = true
				st.keyChange = true
				return true
			}
		case ui.InputKeyUp:
			if st.keyChange {
				st.keyChange = false
				commit()
			}
		}
		return false
	})

	liftTarget := float32(0)
	if st.down || st.keyChange {
		liftTarget = 1
	}
	lift := liftTarget
	if motionEnabled(scope) {
		lift = root.AnimateTo("lift", liftTarget, spring(scope))
	}
	ang := st.h * math.Pi / 180
	knobX := float32(radius + math.Cos(ang)*st.s*radius)
	knobY := float32(radius + math.Sin(ang)*st.s*radius)
	col := ui.Hex(current)
	bmp := colorWheelBitmap(pixels)
	e := clampFloat32(lift, 0, 1.16)

	root.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Image(bmp, ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, ui.FillBox)
		cx := r.X + knobX
		cy := r.Y + knobY
		const restD, lensD = float32(20), float32(34)
		d := restD + (lensD-restD)*clampFloat32(e, 0, 1) + max(0, e-1)*8
		knob := ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}
		if e < 0.06 {
			p.Shadow(knob, d/2, 0, 2, 5, 0, ui.RGBA(0, 0, 0, 0.32))
			p.Fill(knob, col, d/2)
			p.Stroke(knob, ui.RGBA(255, 255, 255, 0.92), d/2, 2)
			return
		}
		p.Shadow(knob, d/2, 0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.28))
		lens := themedLens(t, t.ThumbTint, t.ClearTint.Alpha(0.55), clampFloat32(e, 0, 1))
		paintLens(p, knob, scope, lens, ui.Transparent)
		dot := ui.Rect{X: cx - 4.5, Y: cy - 4.5, W: 9, H: 9}
		p.Fill(dot, col, 4.5)
		p.Stroke(dot, ui.RGBA(255, 255, 255, 0.85), 4.5, 1.5)
	})
	return root
}

var colorWheelCache = struct {
	mu   sync.Mutex
	imgs map[int]*ui.Bitmap
}{imgs: map[int]*ui.Bitmap{}}

func colorWheelBitmap(pixels int) *ui.Bitmap {
	colorWheelCache.mu.Lock()
	defer colorWheelCache.mu.Unlock()
	if b, ok := colorWheelCache.imgs[pixels]; ok {
		return b
	}
	img := image.NewRGBA(image.Rect(0, 0, pixels, pixels))
	radius := float64(pixels) / 2
	for y := 0; y < pixels; y++ {
		for x := 0; x < pixels; x++ {
			dx := float64(x) + 0.5 - radius
			dy := float64(y) + 0.5 - radius
			dist := math.Hypot(dx, dy)
			coverage := math.Max(0, math.Min(1, radius-dist+0.5))
			if coverage <= 0 {
				continue
			}
			h := cpWrap(math.Atan2(dy, dx) * 180 / math.Pi)
			s := math.Min(1, dist/radius)
			cr, cg, cb := cpWheelRGB(h, s, 1)
			a := uint8(coverage*255 + 0.5)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(cr*float64(a) + 0.5),
				G: uint8(cg*float64(a) + 0.5),
				B: uint8(cb*float64(a) + 0.5),
				A: a,
			})
		}
	}
	b := ui.NewBitmap(img)
	colorWheelCache.imgs[pixels] = b
	return b
}

func cpWrap(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	return h
}

func cpEase(t float64) float64 {
	return t * t * (3 - 2*t)
}

func cpUnease(y float64) float64 {
	return 0.5 - math.Sin(math.Asin(1-2*y)/3)
}

// cpWheelRGB eases each HSV sector so hues blend without the creases linear
// HSV leaves at primaries and secondaries, while keeping those colors in
// place.
func cpWheelRGB(h, s, v float64) (float64, float64, float64) {
	f := func(n float64) float64 {
		k := math.Mod(n+h/60, 6)
		if k < 0 {
			k += 6
		}
		k = math.Max(0, math.Min(math.Min(k, 4-k), 1))
		return v - v*s*cpEase(k)
	}
	return f(5), f(3), f(1)
}

func cpParseHex(hex string) (h, s, v float64, ok bool) {
	str := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(str) != 6 {
		return 0, 0, 0, false
	}
	n, err := strconv.ParseUint(str, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	r := float64((n>>16)&255) / 255
	g := float64((n>>8)&255) / 255
	b := float64(n&255) / 255
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	d := maxC - minC
	sector := 0.0
	if d > 0 {
		switch maxC {
		case r:
			sector = math.Mod((g-b)/d+6, 6)
		case g:
			sector = (b-r)/d + 2
		default:
			sector = (r-g)/d + 4
		}
	}
	whole := math.Floor(sector)
	h = cpWrap((whole + cpUnease(sector-whole)) * 60)
	if maxC > 0 {
		s = d / maxC
	}
	return h, s, maxC, true
}

func cpHsvToHex(h, s, v float64) string {
	r, g, b := cpWheelRGB(cpWrap(h), math.Max(0, math.Min(1, s)), math.Max(0, math.Min(1, v)))
	return fmt.Sprintf("#%02x%02x%02x",
		uint8(r*255+0.5), uint8(g*255+0.5), uint8(b*255+0.5))
}

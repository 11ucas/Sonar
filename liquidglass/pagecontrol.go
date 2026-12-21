package liquidglass

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// PageControlOptions configures a PageControl.
type PageControlOptions struct {
	Scope *GlassScope
	Style Style
	// Label is the accessible name; zero uses "Page".
	Label string
	// MaxVisible is the largest number of dots shown at once, at least 3;
	// zero uses 7.
	MaxVisible int
	// HideSingle hides the control when there is only one page.
	HideSingle bool
	// Disabled makes the control non-interactive and dimmed.
	Disabled bool
	// OnChange runs when the current page changes.
	OnChange func(int)
}

// PageControl is a glass capsule of page dots with a brighter, larger dot
// for the current page. End dots shrink when more pages lie past that edge.
// Click a dot, drag across the capsule to scrub pages, or use the arrow
// keys, Home, End, PageUp and PageDown while it has the keyboard focus.
// With more pages than MaxVisible, a window of dots slides to follow the
// current page.
func PageControl(c *ui.Context, current *int, count int, options ...PageControlOptions) ui.Element {
	var opts PageControlOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	if count <= 0 || (count == 1 && opts.HideSingle) {
		return ui.Box(c)
	}
	if *current < 0 {
		*current = 0
	}
	if *current >= count {
		*current = count - 1
	}
	maxVisible := opts.MaxVisible
	if maxVisible <= 0 {
		maxVisible = 7
	}
	if maxVisible < 3 {
		maxVisible = 3
	}
	visible := min(count, maxVisible)
	const (
		pitch  = float32(16)
		pad    = float32(12)
		height = float32(36)
	)
	width := 2*pad + float32(visible)*pitch
	radius := height / 2
	style := opts.Style.withDefaults(scope, radius)

	root := ui.Box(c).Width(width).Height(height).Radius(radius).
		Material(glassMaterial(scope, style, false)).
		Border(1, t.Border.Alpha(0.7)).
		Focusable().Role(ui.RoleSlider)
	if opts.Disabled {
		root.Disabled(true)
	}
	label := opts.Label
	if label == "" {
		label = "Page"
	}
	root.Label(label)
	root.Value(fmt.Sprintf("%d of %d", *current+1, count))

	rtl := c.Direction() == ui.RightToLeft
	first := func(page int) int {
		return clampInt(page-visible/2, 0, count-visible)
	}
	type state struct {
		down  bool
		first int
	}
	st := ui.Local(root, "state", func() state { return state{} })
	last := ui.Local(root, "last", func() int { return *current })
	if *current != *last {
		*last = *current
		if opts.OnChange != nil {
			opts.OnChange(*current)
		}
	}
	setPage := func(page int) {
		page = clampInt(page, 0, count-1)
		if page != *current {
			*current = page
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
			f := first(*current)
			start := pad + pitch/2
			dir := float32(1)
			if rtl {
				start = pad + float32(visible)*pitch - pitch/2
				dir = -1
			}
			delta := int(math.Round(float64((ev.X - start) * dir / pitch)))
			idx := clampInt(delta, 0, visible-1)
			st.down = true
			st.first = f
			setPage(f + idx)
			return true
		case ui.InputPointerMove:
			if !st.down {
				return false
			}
			start := pad + pitch/2
			dir := float32(1)
			if rtl {
				start = pad + float32(visible)*pitch - pitch/2
				dir = -1
			}
			delta := int(math.Round(float64((ev.X - start) * dir / pitch)))
			setPage(st.first + delta)
			return true
		case ui.InputPointerUp:
			if !st.down {
				return false
			}
			st.down = false
			return true
		case ui.InputKeyDown:
			dir := 1
			if rtl {
				dir = -1
			}
			switch ev.Key {
			case ui.KeyLeft:
				setPage(*current - dir)
				return true
			case ui.KeyRight:
				setPage(*current + dir)
				return true
			case ui.KeyUp:
				setPage(*current + 1)
				return true
			case ui.KeyDown:
				setPage(*current - 1)
				return true
			case ui.KeyHome:
				setPage(0)
				return true
			case ui.KeyEnd:
				setPage(count - 1)
				return true
			case ui.KeyPageUp:
				setPage(*current + visible)
				return true
			case ui.KeyPageDown:
				setPage(*current - visible)
				return true
			}
		}
		return false
	})

	winFirst := first(*current)
	scaleAnim := ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}
	alphaAnim := ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}
	scales := make([]float32, visible)
	alphas := make([]float32, visible)
	for i := 0; i < visible; i++ {
		index := winFirst + i
		edge := (i == 0 && winFirst > 0) || (i == visible-1 && winFirst+visible < count)
		selected := *current == index
		scaleTarget := float32(1)
		alphaTarget := float32(0.32)
		switch {
		case selected:
			scaleTarget = 1.12
			alphaTarget = 1
		case edge:
			scaleTarget = 0.62
		}
		if motionEnabled(scope) {
			scales[i] = root.AnimateTo(fmt.Sprintf("dot-scale-%d", i), scaleTarget, scaleAnim)
			alphas[i] = root.AnimateTo(fmt.Sprintf("dot-alpha-%d", i), alphaTarget, alphaAnim)
		} else {
			scales[i] = scaleTarget
			alphas[i] = alphaTarget
		}
	}

	// The whole pill presses in slightly while dragging or pressing.
	if motionEnabled(scope) {
		pose := ui.Pose{}
		if st.down && !opts.Disabled {
			pose.Scale = 1.06
		}
		root.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut})
	}

	root.Draw(func(p *ui.Painter, r ui.Rect) {
		cy := r.Y + r.H/2
		for i := 0; i < visible; i++ {
			cx := r.X + pad + float32(i)*pitch + pitch/2
			if rtl {
				cx = r.X + pad + float32(visible-1-i)*pitch + pitch/2
			}
			d := float32(7) * scales[i]
			p.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, t.Text.Alpha(clamp01(alphas[i])), d/2)
		}
	})
	return root
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

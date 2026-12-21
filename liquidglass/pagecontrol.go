package liquidglass

import (
	"fmt"
	"math"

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
	// OnChange runs when the current page changes.
	OnChange func(int)
}

// PageControl is a glass capsule of page dots with a glass lens on the
// current page. Click or drag across the capsule to scrub pages, or use the
// left and right arrow keys, Home and End while it has the keyboard focus.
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
		pitch  = float32(20)
		pad    = float32(12)
		height = float32(32)
	)
	width := 2*pad + float32(visible)*pitch
	radius := height / 2
	style := opts.Style.withDefaults(scope, radius)

	root := ui.Box(c).Width(width).Height(height).Radius(radius).
		Material(glassMaterial(scope, style, false)).
		Border(1, t.Border.Alpha(0.7)).
		Focusable().Role(ui.RoleSlider)
	label := opts.Label
	if label == "" {
		label = "Page"
	}
	root.Label(label)
	root.Value(fmt.Sprintf("%d of %d", *current+1, count))

	first := func(page int) int {
		return clampInt(page-visible/2, 0, count-visible)
	}
	type state struct {
		down      bool
		startX    float32
		startPage int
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
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			f := first(*current)
			idx := int((ev.X - pad) / pitch)
			idx = clampInt(idx, 0, visible-1)
			st.down = true
			st.startX = ev.X
			st.startPage = f + idx
			setPage(st.startPage)
			return true
		case ui.InputPointerMove:
			if !st.down {
				return false
			}
			delta := int(math.Round(float64((ev.X - st.startX) / pitch)))
			setPage(st.startPage + delta)
			return true
		case ui.InputPointerUp:
			if !st.down {
				return false
			}
			st.down = false
			return true
		case ui.InputKeyDown:
			if ev.Mods != 0 {
				return false
			}
			switch ev.Key {
			case ui.KeyLeft:
				setPage(*current - 1)
				return true
			case ui.KeyRight:
				setPage(*current + 1)
				return true
			case ui.KeyHome:
				setPage(0)
				return true
			case ui.KeyEnd:
				setPage(count - 1)
				return true
			}
		}
		return false
	})

	winFirst := first(*current)
	relTarget := float32(*current - winFirst)
	rel := relTarget
	press := float32(0)
	if st.down {
		press = 1
	}
	if motionEnabled(scope) {
		rel = root.AnimateTo("dot", relTarget, spring(scope))
	}
	lens := themedLens(t, t.ThumbTint, t.ClearTint.Alpha(0.55), press)
	dotColor := t.TextMuted.Alpha(0.55)
	if t.Dark {
		dotColor = ui.RGBA(255, 255, 255, 0.34)
	} else {
		dotColor = ui.RGBA(0, 0, 0, 0.26)
	}
	root.Draw(func(p *ui.Painter, r ui.Rect) {
		cy := r.Y + r.H/2
		baseX := r.X + pad
		for i := 0; i < visible; i++ {
			cx := baseX + float32(i)*pitch + pitch/2
			p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, dotColor, 3)
		}
		activeCx := baseX + rel*pitch + pitch/2
		w := float32(18) * (1 + 0.24*press)
		h := float32(8) * (1 + 0.38*press)
		knob := ui.Rect{X: activeCx - w/2, Y: cy - h/2, W: w, H: h}
		p.Shadow(knob, h/2, 0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.18))
		paintLens(p, knob, scope, lens, ui.Transparent)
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

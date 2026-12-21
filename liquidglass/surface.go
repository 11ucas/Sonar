package liquidglass

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// SurfaceOptions configures a glass surface.
type SurfaceOptions struct {
	Scope *GlassScope
	Style Style
	// Interactive makes the glass swell slightly while pressed and light
	// its rim as the pointer hovers.
	Interactive bool
	// Padding sets the surface's inner padding; zero uses 8 DIPs.
	Padding []float32
}

// Surface returns a glass container. Add content with Children; it is the
// base building block of the other components.
func Surface(c *ui.Context, options ...SurfaceOptions) ui.Element {
	var opts SurfaceOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	style := opts.Style.withDefaults(scope, 22)
	pad := opts.Padding
	if len(pad) == 0 {
		pad = []float32{8}
	}
	return ui.Box(c).Radius(style.Radius).Padding(pad...).
		Border(1, scope.Theme.Border.Alpha(0.7)).
		Material(glassMaterial(scope, style, opts.Interactive))
}

// GroupOptions configures a merged glass group.
type GroupOptions struct {
	Scope *GlassScope
	// Radius is the corner radius shared by the panes; zero uses 22.
	Radius float32
	// Merge is how strongly nearby panes blend; zero leaves the glass
	// plugin's default.
	Merge float32
	// Gap is the spacing between panes; zero uses 6.
	Gap float32
}

// GroupBuilder is a merged glass surface, as glass.Group: panes that nearly
// touch blend into one surface with a single bezel. Set Radius/Merge on the
// returned value, add panes with Pane, and wrap them in a Row/Column with
// Gap.
type GroupBuilder struct {
	*glass.Group
}

// Group starts a merged glass group. Add panes with Pane and lay them out
// with Children, as glass.Group.
func Group(c *ui.Context, options ...GroupOptions) *GroupBuilder {
	var opts GroupOptions
	if len(options) > 0 {
		opts = options[0]
	}
	_ = resolveScope(c, opts.Scope)
	g := glass.NewGroup(c)
	if opts.Radius > 0 {
		g.Radius = opts.Radius
	} else {
		g.Radius = 22
	}
	if opts.Merge > 0 {
		g.Merge = opts.Merge
	}
	if opts.Gap > 0 {
		g.Gap(opts.Gap)
	} else {
		g.Gap(6)
	}
	return &GroupBuilder{Group: g}
}

// HighlightOptions configures a pointer-following specular highlight.
type HighlightOptions struct {
	Scope *GlassScope
	// Tint is the highlight color; zero uses a soft white.
	Tint ui.Color
	// Intensity scales the glow, from 0 to 1; zero uses 0.7.
	Intensity float32
}

// Highlight is an overlay that draws a soft specular glow following the
// pointer over its parent. Place it with Absolute().Fill() (or as the last
// child of a relatively positioned glass surface) and call PassThrough so it
// never blocks input. Without a pointer over the element it fades out.
func Highlight(c *ui.Context, options ...HighlightOptions) ui.Element {
	var opts HighlightOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	tint := opts.Tint
	if tint.A == 0 {
		tint = ui.RGBA(255, 255, 255, 0.8)
	}
	intensity := opts.Intensity
	if intensity <= 0 {
		intensity = 0.7
	}
	el := ui.Box(c).Absolute().Fill().PassThrough().Radius(22)
	anim := ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	fade := float32(0)
	x, y, over := el.PointerPosition()
	if over && !scope.ReduceTransparency {
		fade = 1
	}
	lastX := ui.Local(el, "lx", func() float32 { return 0 })
	lastY := ui.Local(el, "ly", func() float32 { return 0 })
	if over {
		*lastX, *lastY = x, y
	}
	glow := fade
	if motionEnabled(scope) {
		glow = el.AnimateTo("glow", fade, anim)
	}
	if glow <= 0.001 {
		return el
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		paintHighlight(p, r, *lastX, *lastY, intensity*glow, tint)
	})
	return el
}

package liquidglass

import (
	"github.com/egoist/mygo/ui"
)

// CalloutOptions configures a Callout.
type CalloutOptions struct {
	Scope *GlassScope
	Style Style
	Title string
	// Content builds custom content under the title.
	Content func()
	// Width is the panel width; zero uses 240 DIPs.
	Width float32
	// Radius overrides the panel corner radius (18 by default).
	Radius float32
}

// Callout shows a glass callout bubble anchored above or below anchor while
// *open is true, with a small tip pointing at the anchor. It closes on
// Escape or a press outside.
func Callout(c *ui.Context, anchor ui.Element, open *bool, options ...CalloutOptions) ui.Element {
	var opts CalloutOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	width := opts.Width
	if width <= 0 {
		width = 240
	}
	style := opts.Style.withDefaults(scope, 18)

	root := ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorBottom, ui.AnchorTop).
			Margin(10, 0, 0, 0).Width(width).
			Padding(12, 14).Gap(6).Radius(style.Radius).
			Border(1, t.Border.Alpha(0.8)).
			Material(glassMaterial(scope, style, false))
		if opts.Title != "" {
			ui.Text(c, opts.Title).FontSize(14).Bold().TextColor(t.Text)
		}
		if opts.Content != nil {
			opts.Content()
		}
		// A small tip pointing at the anchor's centre. The anchor side is
		// read while drawing, so it follows AttachTo flipping above.
		tipFill := t.SurfaceTint
		if t.Dark {
			tipFill = ui.RGBA(52, 58, 72, 0.94)
		} else {
			tipFill = ui.RGBA(246, 247, 250, 0.96)
		}
		tipBorder := t.Border.Alpha(0.85)
		panel.DrawOver(func(p *ui.Painter, r ui.Rect) {
			_, self := panel.AttachedAnchors()
			cx := r.X + width/2
			const halfW, reach = float32(7), float32(8)
			var tip ui.Path
			if self == ui.AnchorTop {
				// Panel below the anchor: tip on the top edge pointing up.
				y := r.Y + 1
				tip.MoveTo(cx-halfW, y).LineTo(cx, y-reach).LineTo(cx+halfW, y).Close()
				p.FillPath(&tip, tipFill)
				var line ui.Path
				line.MoveTo(cx-halfW, y).LineTo(cx, y-reach).LineTo(cx+halfW, y)
				p.StrokePath(&line, 1, tipBorder)
			} else {
				// Panel above the anchor: tip on the bottom edge pointing down.
				y := r.Y + r.H - 1
				tip.MoveTo(cx-halfW, y).LineTo(cx, y+reach).LineTo(cx+halfW, y).Close()
				p.FillPath(&tip, tipFill)
				var line ui.Path
				line.MoveTo(cx-halfW, y).LineTo(cx, y+reach).LineTo(cx+halfW, y)
				p.StrokePath(&line, 1, tipBorder)
			}
		})
	})
	return root
}

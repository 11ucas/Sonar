package liquidglass

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// MorphPiece is one glass piece of a Morph group. The first piece is the
// collapsed control; the others fan out from it when expanded.
type MorphPiece struct {
	Label    string
	Icon     *ui.SVG
	OnClick  func()
	Disabled bool
}

// MorphOptions configures a Morph group.
type MorphOptions struct {
	Scope *GlassScope
	Style Style
	// Gap is the spacing between pieces when expanded; zero uses 8.
	Gap float32
	// Vertical lays pieces out top to bottom instead of left to right.
	Vertical bool
	// Radius is the shared pane corner radius; zero uses 20.
	Radius float32
	// PieceWidth is the width of every piece; zero uses 104 DIPs. Equal
	// widths keep the group's footprint stable as pieces spread and gather.
	PieceWidth float32
}

const morphHeight = float32(40)

// Morph lays out glass pieces in a stable footprint. When expanded is false
// only the first piece shows, centered over the footprint; when true the
// pieces spring out to their places with a scale and fade, and gather back
// into the first piece when collapsed. It is built on MyGo's public layout,
// pose animation and glass material APIs.
func Morph(c *ui.Context, expanded bool, pieces []MorphPiece, options ...MorphOptions) ui.Element {
	var opts MorphOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	gap := opts.Gap
	if gap <= 0 {
		gap = 8
	}
	radius := opts.Radius
	if radius <= 0 {
		radius = 20
	}
	pieceW := opts.PieceWidth
	if pieceW <= 0 {
		pieceW = 104
	}

	var root ui.Element
	if opts.Vertical {
		root = ui.Column(c).Gap(gap).AlignItems(ui.Center)
	} else {
		root = ui.Row(c).Gap(gap).AlignItems(ui.Center)
	}
	n := len(pieces)
	motion := ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.18}}

	style := opts.Style.withDefaults(scope, radius)
	root.Children(func() {
		for i, piece := range pieces {
			idx := i
			it := piece
			b := ui.ButtonBase(c).Label(it.Label).Row().Width(pieceW).Height(morphHeight).
				Padding(0, 12).Gap(8).Radius(radius).AlignItems(ui.Center).Justify(ui.Center).
				Border(1, t.Border.Alpha(0.7)).
				Material(glassMaterial(scope, style, i == 0 && !expanded)).
				Disabled(it.Disabled)
			color := t.Text
			if it.Disabled {
				color = t.TextMuted
			}
			b.Children(func() {
				if it.Icon != nil {
					ui.Icon(c, it.Icon).Size(16, 16).TextColor(color)
				}
				ui.Text(c, it.Label).FontSize(13).TextColor(color).SingleLine()
				if expanded || idx == 0 {
					pointerGlow(c, b, scope, radius)
				}
			})
			var target ui.Pose
			if !expanded {
				if opts.Vertical {
					target.Y = (float32(n-1)/2 - float32(idx)) * (morphHeight + gap)
				} else {
					target.X = (float32(n-1)/2 - float32(idx)) * (pieceW + gap)
				}
				if idx > 0 {
					target.Scale = 0.05
					target.Fade = 1
					b.IgnoreInput(true)
				}
			}
			b.AnimatePose(target, motion)
			if b.Clicked() && !it.Disabled && it.OnClick != nil {
				if idx == 0 || expanded {
					it.OnClick()
				}
			}
		}
	})
	return root
}

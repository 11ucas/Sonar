package liquidglass

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

var (
	menuCheck        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m3 8.5 3.2 3.2L13 4.8"/></svg>`))
	menuChevronRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m6 3.5 4.5 4.5L6 12.5"/></svg>`))
)

// MenuItem is one entry of a Menu or ContextMenu.
type MenuItem struct {
	Label string
	// Heading draws a non-interactive section label and ignores the other
	// fields.
	Heading bool
	// Separator draws a divider and ignores the other fields.
	Separator bool
	Icon      *ui.SVG
	// Subtitle is a smaller second line under the label.
	Subtitle string
	// Shortcut is shown at the end of the row, such as "⌘R".
	Shortcut string
	Disabled bool
	// Checkable shows a check mark beside the label; Checked is its state.
	Checkable bool
	Checked   bool
	// Radio shows a radio mark beside the label; Checked is its state.
	Radio bool
	// Danger colors a destructive item.
	Danger bool
	// Submenu nests items under this one.
	Submenu []MenuItem
	// OnChoose runs when the item is chosen.
	OnChoose func()
}

const (
	menuItemH     = float32(32)
	menuSubtitleH = float32(40)
	menuHeadingH  = float32(22)
	menuSepH      = float32(7)
	menuPanelPad  = float32(5)
	menuBorder    = float32(1)
	menuTriggerH  = controlH
)

// menuOptions configures Menu and ContextMenu panels.
type menuOptions struct {
	scope *GlassScope
	style Style
	width float32
	gap   float32
}

func menuItemHeight(it MenuItem) float32 {
	if it.Separator {
		return menuSepH
	}
	if it.Heading {
		return menuHeadingH
	}
	if it.Subtitle != "" {
		return menuSubtitleH
	}
	return menuItemH
}

func menuItemsHeight(items []MenuItem) float32 {
	h := float32(0)
	for _, it := range items {
		h += menuItemHeight(it)
	}
	return h
}

func menuHighlightColors(dark bool) (normal, strong ui.Color) {
	if dark {
		return ui.RGBA(255, 255, 255, 0.09), ui.RGBA(255, 255, 255, 0.14)
	}
	return ui.RGBA(0, 0, 0, 0.06), ui.RGBA(0, 0, 0, 0.09)
}

// buildMenuItems fills a menu panel or submenu panel with rows drawn in the
// library's restrained glass style. It returns whether any row has an icon.
func buildMenuItems(c *ui.Context, m ui.MenuParts, items []MenuItem, scope GlassScope, t Theme, width float32) {
	hi, hiStrong := menuHighlightColors(t.Dark)
	hasIcons := false
	for _, it := range items {
		if !it.Separator && !it.Heading && it.Icon != nil {
			hasIcons = true
			break
		}
	}
	for _, it := range items {
		item := it
		if item.Separator {
			ui.Row(c).Height(menuSepH).AlignItems(ui.Center).Padding(0, 8).Children(func() {
				ui.Box(c).Height(1).FillWidth().Background(t.Border.Alpha(0.55))
			})
			continue
		}
		if item.Heading {
			ui.Row(c).Height(menuHeadingH).Padding(0, 10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, item.Label).FontSize(12).TextColor(t.TextMuted)
			})
			continue
		}
		h := menuItemHeight(item)
		var row ui.Element
		switch {
		case len(item.Submenu) > 0:
			row = m.SubmenuItem()
		case item.Checkable:
			row = m.CheckItem(item.Checked)
		case item.Radio:
			row = m.RadioItem(item.Checked)
		default:
			row = m.Item()
		}
		row.Row().Height(h).Radius(10).Padding(0, 8).Gap(8).AlignItems(ui.Center).Disabled(item.Disabled)
		if row.Highlighted() {
			row.Background(hiStrong)
		} else if item.Checked && (item.Checkable || item.Radio) {
			row.Background(hi)
		}
		color := t.Text
		if item.Disabled {
			color = t.TextMuted.Alpha(0.6)
		} else if item.Danger {
			color = t.Danger
		}
		label := item.Label
		subtitle := item.Subtitle
		shortcut := item.Shortcut
		checked := item.Checked && (item.Checkable || item.Radio)
		hasSub := len(item.Submenu) > 0
		icon := item.Icon
		row.Children(func() {
			if hasIcons {
				if icon != nil {
					ui.Icon(c, icon).Size(15, 15).TextColor(color)
				} else {
					ui.Box(c).Size(15, 15)
				}
			}
			if subtitle != "" {
				ui.Column(c).Grow(1).Gap(0).Children(func() {
					ui.Text(c, label).FontSize(13).TextColor(color).SingleLine()
					ui.Text(c, subtitle).FontSize(11).TextColor(t.TextMuted).SingleLine()
				})
			} else {
				txt := ui.Text(c, label).FontSize(13).TextColor(color).SingleLine().Grow(1)
				if item.Radio && checked {
					txt.FontWeight(500)
				}
			}
			if shortcut != "" {
				ui.Text(c, shortcut).FontSize(12).TextColor(t.TextMuted).SingleLine()
			}
			if checked {
				ui.Icon(c, menuCheck).Size(15, 15).TextColor(t.Text)
			}
			if hasSub {
				ui.Icon(c, menuChevronRight).Size(14, 14).TextColor(t.TextMuted)
			}
		})
		if hasSub {
			subItems := item.Submenu
			m.Submenu(row, func(panel ui.Element) {
				style := Style{}
				style = style.withDefaults(scope, 18)
				panel.Width(width).Padding(menuPanelPad).Radius(style.Radius).
					Border(1, t.Border.Alpha(0.8)).
					Material(glassMaterial(scope, style, false))
				panel.Children(func() {
					inner := ui.Column(c).Width(width - 2*(menuPanelPad+menuBorder)).Padding(0)
					inner.Children(func() {
						buildMenuItems(c, m, subItems, scope, t, width)
					})
				})
			})
		} else if row.Clicked() && !item.Disabled && item.OnChoose != nil {
			item.OnChoose()
		}
	}
}

// menuDropGeometry computes the glass drop shape and content settle values
// for a menu opening with progress h from a start point in panel-local
// coordinates toward the full panel.
type menuDrop struct {
	blobX, blobY, blobW, blobH float32
	corner                     float32
	contentScale, contentAlpha float32
}

func menuDropFrame(h float32, width, height, startX, startY, seed, triggerRadius, panelRadius float32) menuDrop {
	hh := clampFloat32(h, 0, 1.05)
	blobW := lerp32(seed, width, hh)
	blobH := blobW * lerp32(1, height/max(width, 1), hh)
	centerX := startX + (width/2-startX)*hh
	centerY := startY + (height/2-startY)*hh
	radius := min(blobW, blobH) / 2
	round := clamp01((1 - hh) / 0.22)
	corner := lerp32(min(radius, panelRadius), radius, round)
	if triggerRadius > 0 {
		corner = lerp32(min(radius, panelRadius), radius, round)
	}
	settle := clamp01((hh - 0.58) / 0.34)
	settleSmooth := settle * settle * (3 - 2*settle)
	alphaT := clamp01((hh - 0.18) / 0.52)
	return menuDrop{
		blobX:        centerX - blobW/2,
		blobY:        centerY - blobH/2,
		blobW:        blobW,
		blobH:        blobH,
		corner:       corner,
		contentScale: lerp32(1.16, 1, settleSmooth),
		contentAlpha: alphaT * alphaT * (3 - 2*alphaT),
	}
}

// MenuOptions configures a Menu button.
type MenuOptions struct {
	Scope *GlassScope
	Style Style
	Icon  *ui.SVG
	// Compact uses a smaller trigger button.
	Compact bool
	// IconOnly hides the visible label and uses label as the accessible
	// name, for compact icon-trigger menus. Requires Icon; when Icon is nil
	// the label is still shown.
	IconOnly bool
	// Width is the panel width; zero uses 220 DIPs.
	Width float32
	// Gap is the distance between the trigger and the panel; zero uses 6.
	Gap float32
	// Radius overrides the panel corner radius (16 by default).
	Radius float32
	// OnOpenChange runs when the menu opens or closes.
	OnOpenChange func(bool)
}

// Menu returns a glass button that opens a glass menu with the given
// items. Opening melts the trigger into a drop of glass that grows and
// falls into the menu panel; choosing an item or dismissing it shrinks the
// drop back into the trigger. Rows support icons, subtitles, shortcuts,
// check and radio marks and submenus, with MyGo's MenuBase providing the
// keyboard, focus and screen reader behaviour.
func Menu(c *ui.Context, label string, items []MenuItem, options ...MenuOptions) ui.Element {
	var opts MenuOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	width := opts.Width
	if width <= 0 {
		width = 220
	}
	gap := opts.Gap
	if gap <= 0 {
		gap = 6
	}
	panelRadius := opts.Radius
	if panelRadius <= 0 {
		panelRadius = controlH / 2
	}
	style := opts.Style.withDefaults(scope, menuTriggerH/2)
	mat := glassMaterial(scope, style, false)
	innerPad := menuPanelPad + menuBorder
	fullH := 2*innerPad + menuItemsHeight(items)
	if fullH < menuTriggerH {
		fullH = menuTriggerH
	}

	root := ui.Box(c)
	open := ui.Local(root, "open", func() bool { return false })
	reportedOpen := ui.Local(root, "reported-open", func() bool { return false })
	closing := ui.Local(root, "closing", func() bool { return false })
	shown := ui.Local(root, "shown", func() bool { return false })
	if !motionEnabled(scope) {
		if *closing {
			*open, *closing = false, false
		}
	} else if !*open && *shown {
		*open, *closing = true, true
	}
	// Freeze the trigger's resting rect while the menu is open, since the
	// trigger melts (scales away) during the drop.
	trigRect := ui.Local(root, "trigRect", func() ui.Rect { return ui.Rect{} })

	root.Children(func() {
		m := ui.MenuBase(c, open)
		trig := m.Trigger
		trigH := menuTriggerH
		if opts.Compact {
			trigH = controlHCompact
		}
		trig.Row().Height(trigH).Radius(trigH/2).Padding(0, 12).
			Gap(6).AlignItems(ui.Center).Border(1, t.Border.Alpha(0.7)).Material(mat)
		if label != "" {
			trig.Label(label)
		}
		trig.AnimatePose(poseFor(scope, trig.Pressed(), trig.Hovered(), 0.97, 1.02), spring(scope))
		trig.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if !*open && !*closing {
				*trigRect = r
			}
		})
		trig.Children(func() {
			if opts.Icon != nil {
				ui.Icon(c, opts.Icon).Size(15, 15).TextColor(t.Text)
			}
			if !opts.IconOnly || opts.Icon == nil {
				ui.Text(c, label).FontSize(13).TextColor(t.Text).SingleLine()
			}
			pointerGlow(c, trig, scope, trigH/2)
		})

		trigEnd := float32(1)
		if *open && !*closing {
			trigEnd = 0
		}
		ts := trigEnd
		if motionEnabled(scope) {
			ts = trig.AnimateTo("menu-trigger", trigEnd, ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.22}})
		}
		if ts < 0.995 {
			ts = clampFloat32(ts, 0, 1.05)
			trig.Scale(ts, ts)
		}

		target := float32(0)
		if *open && !*closing {
			target = 1
		}
		h := target
		if motionEnabled(scope) {
			h = trig.AnimateTo("menu-open", target, ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.22}})
			if *closing && h < 0.006 {
				*open, *closing = false, false
				h = 0
			}
		} else if *closing {
			*open, *closing = false, false
			h = 0
		}

		panel := m.Popup(func(panel ui.Element) {
			pRect := ui.Local(panel, "rect", func() ui.Rect { return ui.Rect{} })
			panel.AttachTo(root, ui.AnchorBottomStart, ui.AnchorTopStart).
				Margin(gap, 0, 0, 0).Width(width).Height(fullH).
				IgnoreInput(*closing)

			buildChildren := func(clipTop, clipRight, clipBottom, clipLeft, clipRadius, contentScale, contentAlpha float32) {
				clip := ui.Box(c).Width(width).Height(fullH).
					ClipInset(clipTop, clipRight, clipBottom, clipLeft, clipRadius)
				clip.Children(func() {
					inner := ui.Column(c).Width(width).Padding(innerPad)
					if contentScale != 1 {
						inner.Scale(contentScale, contentScale)
					}
					if contentAlpha < 0.999 {
						inner.Opacity(contentAlpha)
					}
					inner.Children(func() {
						buildMenuItems(c, m, items, scope, t, width)
					})
				})
			}

			tr := *trigRect
			pr := *pRect
			ready := tr.W > 0 && pr.W > 0
			panel.Draw(func(p *ui.Painter, r ui.Rect) {
				*pRect = r
				if !ready {
					return
				}
				startX := tr.X + tr.W/2 - r.X
				startY := tr.Y + tr.H/2 - r.Y
				seed := (18.0 / 56.0) * min(tr.W, tr.H)
				if seed < 8 {
					seed = 8
				}
				d := menuDropFrame(h, width, fullH, startX, startY, seed, tr.H/2, panelRadius)
				blob := ui.Rect{X: r.X + d.blobX, Y: r.Y + d.blobY, W: d.blobW, H: d.blobH}
				glass.Paint(p, blob, d.corner, mat)
				p.Stroke(blob, t.Border.Alpha(0.75), d.corner, menuBorder)
			})
			if !ready {
				c.Invalidate()
				buildChildren(0, width, fullH, 0, 0, 1, 0)
				return
			}
			startX := tr.X + tr.W/2 - pr.X
			startY := tr.Y + tr.H/2 - pr.Y
			seed := (18.0 / 56.0) * min(tr.W, tr.H)
			if seed < 8 {
				seed = 8
			}
			d := menuDropFrame(h, width, fullH, startX, startY, seed, tr.H/2, panelRadius)
			buildChildren(
				d.blobY,
				width-d.blobX-d.blobW,
				fullH-d.blobY-d.blobH,
				d.blobX,
				d.corner,
				d.contentScale,
				d.contentAlpha,
			)
		})
		*shown = panel.Valid()
		logicalOpen := *open && !*closing
		if logicalOpen != *reportedOpen {
			*reportedOpen = logicalOpen
			if opts.OnOpenChange != nil {
				opts.OnOpenChange(logicalOpen)
			}
		}
	})
	return root
}

// ContextMenuOptions configures a ContextMenu.
type ContextMenuOptions struct {
	Scope *GlassScope
	Style Style
	// Width is the panel width; zero uses 220 DIPs.
	Width float32
	// Radius overrides the panel corner radius (16 by default).
	Radius float32
}

// ContextMenu attaches a glass menu to target, opened by right-click, the
// menu key or Shift+F10. The menu grows out of the click point as a drop of
// glass and shrinks back into it when closed. It returns target so calls
// can be chained or assigned back.
func ContextMenu(c *ui.Context, target ui.Element, items []MenuItem, options ...ContextMenuOptions) ui.Element {
	var opts ContextMenuOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	t := scope.Theme
	width := opts.Width
	if width <= 0 {
		width = 220
	}
	panelRadius := opts.Radius
	if panelRadius <= 0 {
		panelRadius = controlH / 2
	}
	style := opts.Style.withDefaults(scope, 16)
	mat := glassMaterial(scope, style, false)
	innerPad := menuPanelPad + menuBorder
	fullH := 2*innerPad + menuItemsHeight(items)
	if fullH < menuTriggerH {
		fullH = menuTriggerH
	}

	open := ui.Local(target, "menu-open", func() bool { return false })
	closing := ui.Local(target, "menu-closing", func() bool { return false })
	shown := ui.Local(target, "menu-shown", func() bool { return false })
	rect := ui.Local(target, "menu-rect", func() ui.Rect { return ui.Rect{} })
	pt := ui.Local(target, "menu-point", func() ui.Point { return ui.Point{} })
	if !*open && !*closing {
		if x, y, over := target.PointerPosition(); over {
			*pt = ui.Point{X: x, Y: y}
		}
	}
	if !motionEnabled(scope) {
		if *closing {
			*open, *closing = false, false
		}
	} else if !*open && *shown {
		*open, *closing = true, true
	}
	target.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !*open && !*closing {
			*rect = r
		}
	})

	hTarget := float32(0)
	if *open && !*closing {
		hTarget = 1
	}
	h := hTarget
	if motionEnabled(scope) {
		h = target.AnimateTo("menu-open", hTarget, ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.22}})
		if *closing && h < 0.006 {
			*open, *closing = false, false
			h = 0
		}
	} else if *closing {
		*open, *closing = false, false
		h = 0
	}

	m := ui.ContextMenuBase(c, target, open)
	m.Popup(func(panel ui.Element) {
		pRect := ui.Local(panel, "rect", func() ui.Rect { return ui.Rect{} })
		panel.Width(width).Height(fullH).IgnoreInput(*closing)

		buildContextChildren := func(clipTop, clipRight, clipBottom, clipLeft, clipRadius, contentScale, contentAlpha float32) {
			clip := ui.Box(c).Width(width).Height(fullH).
				ClipInset(clipTop, clipRight, clipBottom, clipLeft, clipRadius)
			clip.Children(func() {
				inner := ui.Column(c).Width(width).Padding(innerPad)
				if contentScale != 1 {
					inner.Scale(contentScale, contentScale)
				}
				if contentAlpha < 0.999 {
					inner.Opacity(contentAlpha)
				}
				inner.Children(func() {
					buildMenuItems(c, m, items, scope, t, width)
				})
			})
		}

		tr := *rect
		pr := *pRect
		ready := tr.W > 0 && pr.W > 0
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			*pRect = r
			if !ready {
				return
			}
			startX := tr.X + pt.X - r.X
			startY := tr.Y + pt.Y - r.Y
			d := menuDropFrame(h, width, fullH, startX, startY, 0, 0, panelRadius)
			blob := ui.Rect{X: r.X + d.blobX, Y: r.Y + d.blobY, W: d.blobW, H: d.blobH}
			if d.blobW > 0.5 && d.blobH > 0.5 {
				glass.Paint(p, blob, d.corner, mat)
				p.Stroke(blob, t.Border.Alpha(0.75), d.corner, menuBorder)
			}
		})
		if !ready {
			c.Invalidate()
			buildContextChildren(0, width, fullH, 0, 0, 1, 0)
			return
		}
		startX := tr.X + pt.X - pr.X
		startY := tr.Y + pt.Y - pr.Y
		d := menuDropFrame(h, width, fullH, startX, startY, 0, 0, panelRadius)
		buildContextChildren(
			d.blobY,
			width-d.blobX-d.blobW,
			fullH-d.blobY-d.blobH,
			d.blobX,
			d.corner,
			d.contentScale,
			d.contentAlpha,
		)
	})
	return target
}

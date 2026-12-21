package liquidglass

import (
	"github.com/egoist/mygo/ui"
)

// MenuItem is one entry of a Menu or ContextMenu.
type MenuItem struct {
	Label string
	// Separator draws a divider and ignores the other fields.
	Separator bool
	Disabled  bool
	// Checkable shows a check box beside the label; Checked is its state.
	Checkable bool
	Checked   bool
	// Radio shows a radio mark beside the label; Checked is its state.
	Radio bool
	// Danger colors a destructive item.
	Danger       bool
	ShortcutMods ui.Modifiers
	ShortcutKey  ui.Key
	// Submenu nests items under this one.
	Submenu []MenuItem
	// OnChoose runs when the item is chosen.
	OnChoose func()
}

func buildMenu(m *ui.Menu, items []MenuItem) {
	if m == nil {
		return
	}
	for _, it := range items {
		if it.Separator {
			m.Separator()
			continue
		}
		if len(it.Submenu) > 0 {
			sub := m.Submenu(it.Label, func(sm *ui.Menu) { buildMenu(sm, it.Submenu) })
			if sub != nil {
				if it.Disabled {
					sub.Disabled(true)
				}
				if it.ShortcutKey != 0 {
					sub.Shortcut(it.ShortcutMods, it.ShortcutKey)
				}
			}
			continue
		}
		mi := m.Item(it.Label)
		if mi == nil {
			continue
		}
		if it.Disabled {
			mi.Disabled(true)
		}
		if it.Danger {
			mi.Danger()
		}
		switch {
		case it.Checkable:
			mi.Checked(it.Checked)
		case it.Radio:
			mi.Radio(it.Checked)
		}
		if it.ShortcutKey != 0 {
			mi.Shortcut(it.ShortcutMods, it.ShortcutKey)
		}
		if mi.Chosen() && it.OnChoose != nil {
			it.OnChoose()
		}
	}
}

func menuPanel(c *ui.Context, scope GlassScope, radius float32) func(ui.Element) {
	if radius <= 0 {
		radius = 16
	}
	t := scope.Theme
	shadow := ui.RGBA(0, 0, 0, 0.42)
	if !t.Dark {
		shadow = ui.RGBA(0, 0, 0, 0.18)
	}
	return func(panel ui.Element) {
		panel.NoShadow().
			Radius(radius).
			Border(1, t.Border.Alpha(0.8)).
			Material(glassMaterial(scope, Style{}, false)).
			Shadow(0, 16, 44, 0, shadow)
		entered := ui.Local(panel, "entered", func() bool { return false })
		pose := ui.Pose{}
		if !*entered && motionEnabled(scope) {
			pose = ui.Pose{Scale: 0.94, Y: -4, Fade: 0.35}
			*entered = true
			c.Invalidate()
		}
		panel.AnimatePose(pose, spring(scope))
	}
}

// MenuOptions configures a Menu button.
type MenuOptions struct {
	Scope *GlassScope
	Style Style
	Icon  *ui.SVG
	// Compact uses a smaller trigger button.
	Compact bool
	// Radius overrides the menu panel's corner radius (16 by default).
	Radius float32
}

// Menu returns a glass button that opens a glass popup menu with the given
// items. It supports keyboard navigation, type-ahead, check and radio items,
// submenus and shortcuts, drawn in the window on every platform.
func Menu(c *ui.Context, label string, items []MenuItem, options ...MenuOptions) ui.Element {
	var opts MenuOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	btn := Button(c, label, ButtonOptions{
		Scope:   &scope,
		Style:   opts.Style,
		Icon:    opts.Icon,
		Compact: opts.Compact,
	})
	btn.PopoverMenuButton(func(m *ui.Menu) { buildMenu(m, items) }, ui.PopoverMenuButtonOptions{
		Panel: menuPanel(c, scope, opts.Radius),
	})
	return btn
}

// ContextMenuOptions configures a ContextMenu.
type ContextMenuOptions struct {
	Scope *GlassScope
	Style Style
	// Radius overrides the menu panel's corner radius (16 by default).
	Radius float32
}

// ContextMenu attaches a glass popup menu to target, opened by right-click,
// the menu key or Shift+F10. It returns target so calls can be chained or
// assigned back.
func ContextMenu(c *ui.Context, target ui.Element, items []MenuItem, options ...ContextMenuOptions) ui.Element {
	var opts ContextMenuOptions
	if len(options) > 0 {
		opts = options[0]
	}
	scope := resolveScope(c, opts.Scope)
	target.PopoverMenu(func(m *ui.Menu) { buildMenu(m, items) }, ui.PopoverMenuOptions{
		Panel: menuPanel(c, scope, opts.Radius),
	})
	return target
}

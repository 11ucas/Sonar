package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type shortcutRow struct {
	keys  string
	label string
}

type shortcutGroup struct {
	title string
	items []shortcutRow
}

var shortcutGroups = []shortcutGroup{
	{
		title: "NAVIGATION & SEARCH",
		items: []shortcutRow{
			{"⌘ K / ⌘ ⇧ F", "Quick Jump fuzzy search"},
			{"⌘ L", "Edit path address bar"},
			{"⌘ [ / ⌘ ]", "History back / forward"},
			{"Backspace", "Parent directory"},
			{"Space / ⌘ P", "Toggle preview pane"},
			{"⌘ B", "Toggle sidebar"},
		},
	},
	{
		title: "MULTI-SELECT, DRAG & FILE OPS",
		items: []shortcutRow{
			{"⌘ A", "Select all items"},
			{"⇧ ↑ / ⇧ ↓", "Extend selection with keyboard"},
			{"⇧ Click / ⌘ Click", "Range / toggle multi-select"},
			{"Drag & Drop", "Move to folder, split pane, or AI"},
			{"⌘ C / ⌘ X / ⌘ V", "Copy / Cut / Paste (cross-host)"},
			{"⌘ ⇧ C", "Copy full path"},
			{"F2 / ⌘ R", "Rename selected"},
			{"⌘ ⇧ N / ⌘ N", "New folder / New file"},
			{"⌘ ⌫ / Del", "Move selected to Trash (undoable)"},
			{"⌘ Z", "Undo last operation or batch"},
		},
	},
	{
		title: "VIEWS & WORKSPACE",
		items: []shortcutRow{
			{"⌘ 1 / ⌘ 2", "List view / Image grid view"},
			{"⌘ \\", "Toggle dual-pane split"},
			{"⌘ T / ⌘ W", "New tab / Close tab"},
			{"⌘ ⇧ .", "Toggle hidden files"},
		},
	},
	{
		title: "AI, QUICK JUMP & VIM",
		items: []shortcutRow{
			{"⌘ ,", "AI & privacy settings"},
			{"/  #  ?  @", "Dirs / AI / Content / Host"},
			{"j / k / h / l", "Vim navigation (when enabled)"},
			{"⌘ /  or  ?", "Show / hide this cheat sheet"},
		},
	},
}

func (a *App) viewShortcutsModal(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeySlash) {
		a.shortcutsOpen = false
		return
	}
	p := a.palette
	needle := strings.ToLower(strings.TrimSpace(a.shortcutsQuery))

	filterGroup := func(g shortcutGroup) shortcutGroup {
		if needle == "" {
			return g
		}
		out := shortcutGroup{title: g.title}
		for _, it := range g.items {
			if strings.Contains(strings.ToLower(it.label), needle) ||
				strings.Contains(strings.ToLower(it.keys), needle) ||
				strings.Contains(strings.ToLower(g.title), needle) {
				out.items = append(out.items, it)
			}
		}
		return out
	}

	g0 := filterGroup(shortcutGroups[0])
	g1 := filterGroup(shortcutGroups[1])
	g2 := filterGroup(shortcutGroups[2])
	g3 := filterGroup(shortcutGroups[3])

	ui.Column(c).Width(748).MaxHeight(560).Background(p.BgElevated).Children(func() {
		// Header + inline filter input
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconLogo).Size(16, 16).TextColor(p.IconBrand)
			ui.Text(c, "Keyboard Shortcuts").FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			ui.Row(c).Width(220).Height(28).PaddingX(8).AlignItems(ui.Center).Gap(6).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).TextColor(p.TextMuted)
				ui.TextInput(c, &a.shortcutsQuery).Grow(1).
					Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
					Placeholder("Filter shortcuts...")
			})
			a.kbdHint(c, "Esc", "Close")
		})

		// Two-column grid of shortcut groups
		if len(g0.items)+len(g1.items)+len(g2.items)+len(g3.items) == 0 {
			ui.Box(c).FillWidth().Padding(32).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "No matching shortcuts").FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			ui.Row(c).FillWidth().Padding(14, 18, 18, 18).Gap(22).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Gap(16).Children(func() {
					if len(g0.items) > 0 {
						a.renderShortcutGroup(c, g0)
					}
					if len(g2.items) > 0 {
						a.renderShortcutGroup(c, g2)
					}
				})
				ui.Column(c).Grow(1).Gap(16).Children(func() {
					if len(g1.items) > 0 {
						a.renderShortcutGroup(c, g1)
					}
					if len(g3.items) > 0 {
						a.renderShortcutGroup(c, g3)
					}
				})
			})
		}
	})
}

func (a *App) renderShortcutGroup(c *ui.Context, g shortcutGroup) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, g.title).FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
		for _, item := range g.items {
			ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, item.label).FontSize(12).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1)
				ui.Box(c).Padding(2, 6).Radius(4).Background(p.BgKbd).Border(1, p.BorderSubtle).Children(func() {
					ui.Text(c, item.keys).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextPrimary).SingleLine()
				})
			})
		}
	})
}

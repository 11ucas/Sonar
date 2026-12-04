package mainwin

import (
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
		title: "FILE OPS & MULTI-SELECT",
		items: []shortcutRow{
			{"⌘ A", "Select all items"},
			{"⇧ Click / ⌘ Click", "Range / toggle multi-select"},
			{"⌘ C / ⌘ X / ⌘ V", "Copy / Cut / Paste (cross-host)"},
			{"⌘ ⇧ C", "Copy full path"},
			{"F2 / ⌘ R", "Rename selected"},
			{"⌘ ⇧ N / ⌘ N", "New folder / New file"},
			{"⌘ ⌫ / Del", "Move selected to Trash"},
			{"⌘ Z", "Undo last operation / batch"},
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
	p := a.palette
	ui.Column(c).Width(680).MaxHeight(520).Background(p.BgElevated).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconLogo).Size(16, 16).TextColor(p.IconBrand)
			ui.Text(c, "Keyboard Shortcuts").FontSize(14).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			a.kbdHint(c, "Esc", "Close")
		})

		// Two-column grid of shortcut groups
		ui.Row(c).FillWidth().Padding(14, 18, 18, 18).Gap(22).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Gap(16).Children(func() {
				a.renderShortcutGroup(c, shortcutGroups[0])
				a.renderShortcutGroup(c, shortcutGroups[2])
			})
			ui.Column(c).Grow(1).Gap(16).Children(func() {
				a.renderShortcutGroup(c, shortcutGroups[1])
				a.renderShortcutGroup(c, shortcutGroups[3])
			})
		})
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

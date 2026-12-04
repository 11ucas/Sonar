package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type shortcutRow struct {
	keys     string
	labelKey string
}

type shortcutGroup struct {
	titleKey string
	items    []shortcutRow
}

var shortcutGroups = []shortcutGroup{
	{
		titleKey: "shortcuts.group.nav",
		items: []shortcutRow{
			{"⌘ K / ⌘ ⇧ F", "shortcuts.item.quick_jump"},
			{"⌘ L", "shortcuts.item.edit_path"},
			{"⌘ [ / ⌘ ]", "shortcuts.item.history"},
			{"Backspace", "shortcuts.item.parent_dir"},
			{"← / →", "shortcuts.item.tree_nav"},
			{"Space / ⌘ P", "shortcuts.item.toggle_preview"},
			{"⌘ B", "shortcuts.item.toggle_sidebar"},
		},
	},
	{
		titleKey: "shortcuts.group.ops",
		items: []shortcutRow{
			{"⌘ A", "shortcuts.item.select_all"},
			{"⇧ ↑ / ⇧ ↓", "shortcuts.item.shift_arrows"},
			{"⇧ Click / ⌘ Click", "shortcuts.item.multi_click"},
			{"Drag & Drop", "shortcuts.item.drag_drop"},
			{"⌘ C / ⌘ X / ⌘ V", "shortcuts.item.clipboard"},
			{"⌘ ⇧ C", "shortcuts.item.copy_path"},
			{"F2 / ⌘ R", "shortcuts.item.rename"},
			{"⌘ ⇧ N / ⌘ N", "shortcuts.item.new_item"},
			{"⌘ ⌫ / Del", "shortcuts.item.trash"},
			{"⌘ Z", "shortcuts.item.undo"},
		},
	},
	{
		titleKey: "shortcuts.group.views",
		items: []shortcutRow{
			{"⌘ 1 / ⌘ 2 / ⌘ 3", "shortcuts.item.view_mode"},
			{"⌘ \\ / ⌘ ⇧ \\", "shortcuts.item.split_pane"},
			{"⌘ ⇧ W", "shortcuts.item.close_preview_tab"},
			{"⌘ T / ⌘ W", "shortcuts.item.tabs"},
			{"⌘ ⇧ .", "shortcuts.item.hidden_files"},
		},
	},
	{
		titleKey: "shortcuts.group.ai_vim",
		items: []shortcutRow{
			{"⌘ ,", "shortcuts.item.ai_settings"},
			{"/  #  ?  @", "shortcuts.item.prefixes"},
			{"j / k / h / l", "shortcuts.item.vim_nav"},
			{"⌘ /  or  ?", "shortcuts.item.cheat_sheet"},
		},
	},
}

type renderedShortcutGroup struct {
	title string
	items []renderedShortcutRow
}

type renderedShortcutRow struct {
	keys  string
	label string
}

func (a *App) viewShortcutsModal(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeySlash) {
		a.shortcutsOpen = false
		return
	}
	p := a.palette
	needle := strings.ToLower(strings.TrimSpace(a.shortcutsQuery))

	filterGroup := func(g shortcutGroup) renderedShortcutGroup {
		title := a.t(g.titleKey)
		out := renderedShortcutGroup{title: title}
		for _, it := range g.items {
			lbl := a.t(it.labelKey)
			if needle == "" ||
				strings.Contains(strings.ToLower(lbl), needle) ||
				strings.Contains(strings.ToLower(it.keys), needle) ||
				strings.Contains(strings.ToLower(title), needle) {
				out.items = append(out.items, renderedShortcutRow{keys: it.keys, label: lbl})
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
			ui.Text(c, a.t("shortcuts.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			ui.Row(c).Width(220).Height(28).PaddingX(8).AlignItems(ui.Center).Gap(6).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).TextColor(p.TextMuted)
				ui.TextInput(c, &a.shortcutsQuery).Grow(1).
					Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
					Placeholder(a.t("shortcuts.filter_placeholder"))
			})
			a.kbdHint(c, "Esc", a.t("quick.hint_close"))
		})

		// Two-column grid of shortcut groups
		if len(g0.items)+len(g1.items)+len(g2.items)+len(g3.items) == 0 {
			ui.Box(c).FillWidth().Padding(32).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("shortcuts.no_matches")).FontSize(13).TextColor(p.TextMuted)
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

func (a *App) renderShortcutGroup(c *ui.Context, g renderedShortcutGroup) {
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

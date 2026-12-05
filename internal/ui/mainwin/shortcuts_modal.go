package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type shortcutRow struct {
	actionID string
	keys     string
	labelKey string
}

type shortcutGroup struct {
	titleKey string
	items    []shortcutRow
}

func (a *App) cheatSheetGroups() []shortcutGroup {
	return []shortcutGroup{
		{
			titleKey: "shortcuts.group.nav",
			items: []shortcutRow{
				{actionID: shortcut.ActionQuickJump},
				{actionID: shortcut.ActionFind},
				{actionID: shortcut.ActionEditPath},
				{actionID: shortcut.ActionHistoryBack},
				{actionID: shortcut.ActionHistoryForward},
				{actionID: shortcut.ActionGoParent},
				{actionID: shortcut.ActionToggleSidebar},
				{actionID: shortcut.ActionTogglePreview},
				{actionID: shortcut.ActionOpenSettings},
				{actionID: shortcut.ActionShowShortcuts},
				{keys: "← / →", labelKey: "shortcuts.item.tree_nav"},
			},
		},
		{
			titleKey: "shortcuts.group.ops",
			items: []shortcutRow{
				{actionID: shortcut.ActionNewFolder},
				{actionID: shortcut.ActionNewFile},
				{actionID: shortcut.ActionRename},
				{actionID: shortcut.ActionCopyPath},
				{actionID: shortcut.ActionTrash},
				{actionID: shortcut.ActionHiddenFiles},
				{keys: "⇧ Click / ⌘ Click", labelKey: "shortcuts.item.multi_click"},
				{keys: "Drag & Drop", labelKey: "shortcuts.item.drag_drop"},
				{keys: "/  #  ?  @", labelKey: "shortcuts.item.prefixes"},
			},
		},
		{
			titleKey: "shortcuts.group.views",
			items: []shortcutRow{
				{actionID: shortcut.ActionViewList},
				{actionID: shortcut.ActionViewGrid},
				{actionID: shortcut.ActionViewTree},
				{actionID: shortcut.ActionSplitPreviewRight},
				{actionID: shortcut.ActionSplitPreviewDown},
				{actionID: shortcut.ActionClosePreviewTab},
				{actionID: shortcut.ActionNewTab},
				{actionID: shortcut.ActionCloseTabOrWindow},
				{actionID: shortcut.ActionCloseWindow},
			},
		},
		{
			titleKey: "shortcuts.group.global",
			items: []shortcutRow{
				{actionID: shortcut.ActionGlobalQuickJump},
			},
		},
		{
			titleKey: "shortcuts.group.system",
			items: []shortcutRow{
				{actionID: shortcut.ActionCopy},
				{actionID: shortcut.ActionCut},
				{actionID: shortcut.ActionPaste},
				{actionID: shortcut.ActionSelectAll},
				{actionID: shortcut.ActionUndo},
				{actionID: shortcut.ActionOpenSelected},
				{actionID: shortcut.ActionClearSelection},
				{actionID: shortcut.ActionExtendSelection},
				{actionID: shortcut.ActionVimNavigation},
			},
		},
	}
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
	if a.shortcut(c, shortcut.ActionShowShortcuts) {
		a.shortcutsOpen = false
		return
	}
	p := a.palette
	needle := strings.ToLower(strings.TrimSpace(a.shortcutsQuery))

	filterGroup := func(g shortcutGroup) renderedShortcutGroup {
		title := a.t(g.titleKey)
		out := renderedShortcutGroup{title: title}
		for _, it := range g.items {
			labelKey := it.labelKey
			keys := it.keys
			if it.actionID != "" {
				action, ok := shortcut.ActionByID(it.actionID)
				if !ok || !action.ShowInCheatSheet {
					continue
				}
				labelKey = action.LabelKey
				keys = a.ShortcutDisplay(it.actionID)
				if keys == "" {
					keys = a.t("settings.shortcuts_unassigned")
				}
			}
			label := a.t(labelKey)
			if needle == "" ||
				strings.Contains(strings.ToLower(label), needle) ||
				strings.Contains(strings.ToLower(keys), needle) ||
				strings.Contains(strings.ToLower(title), needle) {
				out.items = append(out.items, renderedShortcutRow{keys: keys, label: label})
			}
		}
		return out
	}

	var groups []renderedShortcutGroup
	total := 0
	for _, g := range a.cheatSheetGroups() {
		r := filterGroup(g)
		total += len(r.items)
		groups = append(groups, r)
	}

	ui.Column(c).Width(748).MaxHeight(560).Background(p.BgElevated).Children(func() {
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconLogo).Size(16, 16).TextColor(p.IconBrand)
			ui.Text(c, a.t("shortcuts.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			searchField := ui.Row(c).Width(200).Height(28).PaddingX(8).AlignItems(ui.Center).Gap(6).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
			searchField.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).TextColor(p.TextMuted)
				a.styledTextInput(c, &a.shortcutsQuery).
					Placeholder(a.t("shortcuts.filter_placeholder"))
			})
			a.highlightFocusedInputFrame(searchField)
			customize := ui.Row(c).Height(28).PaddingX(9).Radius(6).
				Border(1, p.BorderDefault).AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer)
			if customize.Hovered() {
				customize.Background(p.BgHover).Border(1, p.BorderStrong)
			}
			customize.Children(func() {
				ui.Icon(c, theme.IconKeyboard).Size(12, 12).TextColor(p.TextSecondary)
				ui.Text(c, a.t("settings.shortcuts_customize")).FontSize(11.5).
					FontWeight(500).TextColor(p.TextSecondary).SingleLine()
			})
			if customize.Clicked() {
				a.shortcutsOpen = false
				a.OpenSettingsModal(SettingsTabShortcuts)
			}
			a.kbdHint(c, "Esc", a.t("quick.hint_close"))
		})

		if total == 0 {
			ui.Box(c).FillWidth().Padding(32).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("shortcuts.no_matches")).FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			ui.Scroll(c).FillWidth().MaxHeight(486).Children(func() {
				ui.Row(c).FillWidth().Padding(14, 18, 18, 18).Gap(22).AlignItems(ui.Start).Children(func() {
					mid := (len(groups) + 1) / 2
					ui.Column(c).Grow(1).Gap(16).Children(func() {
						for _, g := range groups[:mid] {
							if len(g.items) > 0 {
								a.renderShortcutGroup(c, g)
							}
						}
					})
					ui.Column(c).Grow(1).Gap(16).Children(func() {
						for _, g := range groups[mid:] {
							if len(g.items) > 0 {
								a.renderShortcutGroup(c, g)
							}
						}
					})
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

package mainwin

import (
	"runtime"
	"strconv"
	"strings"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

var shortcutSettingsGroups = []shortcut.Group{
	shortcut.GroupNavigation,
	shortcut.GroupGlobal,
	shortcut.GroupFileOps,
	shortcut.GroupViews,
	shortcut.GroupSystem,
}

func shortcutGroupLabelKey(group shortcut.Group) string {
	switch group {
	case shortcut.GroupGlobal:
		return "shortcuts.group.global"
	case shortcut.GroupFileOps:
		return "shortcuts.group.file"
	case shortcut.GroupViews:
		return "shortcuts.group.views"
	case shortcut.GroupSystem:
		return "shortcuts.group.system"
	default:
		return "shortcuts.group.nav"
	}
}

func (a *App) viewSettingsShortcuts(c *ui.Context) {
	p := a.palette
	needle := strings.ToLower(strings.TrimSpace(a.shortcutFilter))
	hasCustom := a.shortcutHasCustomizations()

	ui.Column(c).Fill().Padding(6, 28, 18, 28).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			scope := a.glassScope(c)
			lg.SearchField(c.Key("settings-shortcuts-filter"), &a.shortcutFilter, lg.SearchFieldOptions{
				Scope:       &scope,
				Label:       a.t("settings.shortcuts_filter_placeholder"),
				Placeholder: a.t("settings.shortcuts_filter_placeholder"),
				FocusColor:  p.AccentInfo,
				Disabled:    a.shortcutRecordingAction != "",
			}).Grow(1)

			reset := a.glassButton(c, "settings-shortcuts-reset-all", a.t("settings.shortcuts_reset_all"), glassControlNeutral, nil, true).Disabled(!hasCustom)
			if hasCustom && reset.Clicked() {
				if err := a.resetAllShortcuts(); err != nil {
					a.shortcutPageErr = err
				} else {
					a.shortcutPageErr = nil
					a.shortcutErr = nil
					a.shortcutErrAction = ""
					a.shortcutErrSlot = -1
					a.statusNote = a.t("note.shortcuts_reset")
				}
			}
		})

		if a.shortcutPageErr != nil {
			ui.Text(c, a.shortcutErrorMessage(a.shortcutPageErr)).FontSize(11.5).TextColor(p.AccentDanger)
		}

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(18).Padding(2, 0, 12, 0).Children(func() {
				rendered := 0
				for _, group := range shortcutSettingsGroups {
					if a.viewShortcutSettingsGroup(c, group, needle) {
						rendered++
					}
				}
				if rendered == 0 {
					ui.Box(c).FillWidth().Padding(28).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("shortcuts.no_matches")).FontSize(13).TextColor(p.TextMuted)
					})
				}
			})
		})
	})
}

func (a *App) viewShortcutSettingsGroup(c *ui.Context, group shortcut.Group, needle string) bool {
	actions := shortcut.ActionsInGroup(group)
	title := a.t(shortcutGroupLabelKey(group))
	var shown []shortcut.Action
	for _, action := range actions {
		if !action.ShowInSettings {
			continue
		}
		label := a.t(action.LabelKey)
		display := a.ShortcutDisplay(action.ID)
		if needle == "" ||
			strings.Contains(strings.ToLower(label), needle) ||
			strings.Contains(strings.ToLower(display), needle) ||
			strings.Contains(strings.ToLower(title), needle) {
			shown = append(shown, action)
		}
	}
	if len(shown) == 0 {
		return false
	}

	p := a.palette
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, title).FontSize(10.5).FontWeight(600).TextColor(p.TextMuted)
		ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
			for i, action := range shown {
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
				}
				a.viewShortcutSettingsRow(c, action)
			}
		})
	})
	return true
}

func (a *App) viewShortcutSettingsRow(c *ui.Context, action shortcut.Action) {
	p := a.palette
	bindings := a.keymap.Bindings(action.ID)
	customized := a.shortcutActionCustomized(action.ID)

	ui.Column(c).FillWidth().Padding(5, 10).Gap(4).Children(func() {
		row := ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(6)
		row.Children(func() {
			ui.Text(c, a.t(action.LabelKey)).FontSize(12.5).TextColor(p.TextPrimary).
				SingleLine().TruncateMiddle().Grow(1)

			for slot := range bindings {
				a.viewShortcutKeycap(c, row, action, slot, bindings[slot])
			}

			if action.Customizable && customized {
				reset := a.glassIconButton(c, "settings-shortcut-reset:"+action.ID, a.t("settings.shortcuts_reset"), theme.IconRefresh, 22)
				a.glassTooltip(c, reset, a.t("settings.shortcuts_reset"))
				if reset.Clicked() {
					if err := a.resetShortcutAction(action.ID); err != nil {
						a.shortcutPageErr = nil
						a.shortcutErr = err
						a.shortcutErrAction = action.ID
						a.shortcutErrSlot = -1
					} else {
						a.shortcutPageErr = nil
						a.shortcutErr = nil
						a.shortcutErrAction = ""
						a.shortcutErrSlot = -1
						a.statusNote = a.t("note.shortcut_reset")
					}
				}
			}
		})

		if a.shortcutErrAction == action.ID && a.shortcutErr != nil {
			ui.Text(c, a.shortcutErrorMessage(a.shortcutErr)).FontSize(10.5).TextColor(p.AccentDanger)
		}
	})
}

func (a *App) viewShortcutKeycap(c *ui.Context, row ui.Element, action shortcut.Action, slot int, binding shortcut.Binding) {
	p := a.palette
	recording := a.shortcutRecordingAction == action.ID && a.shortcutRecordingSlot == slot
	label := binding.Display(runtime.GOOS)
	if binding.IsZero() {
		label = a.t("settings.shortcuts_unassigned")
	}
	if recording {
		label = a.t("settings.shortcuts_press_keys")
	}

	keycap := ui.Box(c.Key("settings-shortcut:"+action.ID+":"+strconv.Itoa(slot))).
		Height(24).PaddingX(7).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
		Background(p.BgKbd).Border(1, p.BorderSubtle).Children(func() {
		ui.Text(c, label).Font("DejaVu Sans Mono").FontSize(10.5).
			TextColor(p.TextPrimary).SingleLine()
	})
	if action.Customizable {
		keycap.Cursor(ui.CursorPointer)
		if recording {
			keycap.Background(p.BgActive).Border(1, p.TechBlue)
			keycap.Focusable().Focus().HandleInput(a.handleShortcutCaptureInput)
		} else if keycap.Hovered() {
			keycap.Background(p.BgHover).Border(1, p.BorderStrong)
		}
		if keycap.Clicked() {
			a.shortcutPageErr = nil
			a.beginShortcutRecording(action.ID, slot)
		}
	}

	if action.Customizable && !binding.IsZero() && !recording && row.Hovered() {
		clear := a.glassIconButton(c, "settings-shortcut-clear:"+action.ID+":"+strconv.Itoa(slot), a.t("settings.shortcuts_clear"), theme.IconClose, 20)
		a.glassTooltip(c, clear, a.t("settings.shortcuts_clear"))
		if clear.Clicked() {
			a.cancelShortcutRecording()
			if err := a.clearShortcutSlot(action.ID, slot); err != nil {
				a.shortcutErr = err
				a.shortcutErrAction = action.ID
				a.shortcutErrSlot = slot
			} else {
				a.shortcutErr = nil
				a.shortcutErrAction = ""
				a.shortcutErrSlot = -1
				a.statusNote = a.t("note.shortcut_cleared")
			}
		}
	}
}

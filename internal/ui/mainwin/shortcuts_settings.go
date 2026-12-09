package mainwin

import (
	"runtime"
	"strconv"
	"strings"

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
		ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).Gap(8).Children(func() {
			searchField := ui.Row(c).Grow(1).Height(28).PaddingX(8).AlignItems(ui.Center).Gap(6).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
			searchField.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).TextColor(p.TextMuted)
				a.styledTextInput(c, &a.shortcutFilter).
					Disabled(a.shortcutRecordingAction != "").
					Placeholder(a.t("settings.shortcuts_filter_placeholder"))
			})
			a.highlightFocusedInputFrame(searchField)

			reset := ui.Row(c).Key("settings-shortcuts-reset-all").Height(28).PaddingX(10).
				Radius(6).Border(1, p.BorderDefault).AlignItems(ui.Center).Justify(ui.Center).
				Background(p.BgCanvas)
			if hasCustom {
				reset.Cursor(ui.CursorPointer)
				if reset.Hovered() {
					reset.Background(p.BgHover).Border(1, p.BorderStrong)
				}
			} else {
				reset.Disabled(true)
			}
			reset.Children(func() {
				ui.Text(c, a.t("settings.shortcuts_reset_all")).FontSize(11.5).
					FontWeight(500).TextColor(p.TextSecondary).SingleLine()
			})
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
		ui.Column(c).FillWidth().Radius(9).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
			for i, action := range shown {
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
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
				reset := ui.Box(c).Key("settings-shortcut-reset:"+action.ID).
					Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer)
				a.glassTooltip(c, reset, a.t("settings.shortcuts_reset"))
				if reset.Hovered() {
					reset.Background(p.BgHover)
				}
				reset.Children(func() {
					ui.Text(c, "↺").FontSize(12).TextColor(p.TextMuted)
				})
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
		clear := ui.Box(c.Key("settings-shortcut-clear:"+action.ID+":"+strconv.Itoa(slot))).
			Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer)
		a.glassTooltip(c, clear, a.t("settings.shortcuts_clear"))
		if clear.Hovered() {
			clear.Background(p.BgHover)
		}
		clear.Children(func() {
			ui.Text(c, "×").FontSize(12).TextColor(p.TextMuted)
		})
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

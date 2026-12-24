package mainwin

import (
	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSettingsGeneral(c *ui.Context) {
	p := a.palette

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Grouped card: Language + Device Switch
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				// Language Select row
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.language")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.language_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})

					a.viewLanguageSelect(c)
				})

				// Divider
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Device Switch row
				switchMode := a.DeviceSwitchMode()
				hintKey := "settings.device_switch_hint_auto"
				switch switchMode {
				case config.DeviceSwitchCurrentWindow:
					hintKey = "settings.device_switch_hint_cur"
				case config.DeviceSwitchNewWindow:
					hintKey = "settings.device_switch_hint_new"
				}
				ui.Column(c).FillWidth().Padding(13, 16).Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Text(c, a.t("settings.device_switch")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).Grow(1)
						modeIdx := 0
						modes := []string{config.DeviceSwitchAuto, config.DeviceSwitchCurrentWindow, config.DeviceSwitchNewWindow}
						switch switchMode {
						case config.DeviceSwitchCurrentWindow:
							modeIdx = 1
						case config.DeviceSwitchNewWindow:
							modeIdx = 2
						}
						if a.glassSegmented(c, "device-switch", &modeIdx, []string{
							a.t("settings.device_switch_auto"),
							a.t("settings.device_switch_current"),
							a.t("settings.device_switch_new"),
						}, a.t("settings.device_switch")) {
							a.SetDeviceSwitchMode(modes[modeIdx])
						}
					})
					ui.Text(c, a.t(hintKey)).FontSize(11.5).TextColor(p.TextMuted)
				})

				// Divider
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Git Repository Tree View toggle row
				gitAuto := a.GitAutoTree()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.git_auto_tree")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.git_auto_tree_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:git-auto-tree", a.t("settings.git_auto_tree"), gitAuto); changed {
						a.SetGitAutoTree(next)
					}
				})

				imageGrid := a.ImageAutoGrid()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.image_auto_grid")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.image_auto_grid_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:image-auto-grid", a.t("settings.image_auto_grid"), imageGrid); changed {
						a.SetImageAutoGrid(next)
					}
				})

				autoFolderSize := a.AutoFolderSize()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.auto_folder_size")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.auto_folder_size_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:auto-folder-size", a.t("settings.auto_folder_size"), autoFolderSize); changed {
						a.setAutoFolderSizeFromSettings(next)
					}
				})

				showHiddenDefault := a.ShowHiddenDefault()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.show_hidden_default")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.show_hidden_default_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:show-hidden-default", a.t("settings.show_hidden_default"), showHiddenDefault); changed {
						a.SetShowHiddenDefault(next)
					}
				})

				if a.eng != nil && a.eng.LocalSearchIndexSupported() {
					pathIndexEnabled := a.LocalPathIndexEnabled()
					ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.linux_path_index")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.linux_path_index_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if next, changed := a.viewSwitch(c, "switch:linux-path-index", a.t("settings.linux_path_index"), pathIndexEnabled); changed {
							a.SetLocalPathIndexEnabled(next)
						}
					})
				}

				if a.effectivePlatform() == "darwin" {
					spaceNotch := a.SpaceNotchEnabled()
					ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.space_notch")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.space_notch_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if next, changed := a.viewSwitch(c, "switch:space-notch", a.t("settings.space_notch"), spaceNotch); changed {
							a.SetSpaceNotchEnabled(next)
						}
					})
				}
			})

			a.viewICloudSettings(c)
			a.viewMacOSPermissionSettings(c)
		})
	})
}

func (a *App) viewLanguageSelect(c *ui.Context) {
	curLang := a.Language()
	langVal := curLang

	labelFor := func(code string) string {
		if code == i18n.LangZH {
			return a.t("settings.lang_zh")
		}
		return a.t("settings.lang_en")
	}

	scope := a.glassScope(c)
	lg.Select(c.Key("settings-language"), &langVal, []lg.SelectGroup{{
		Options: []lg.SelectOption{
			{Value: i18n.LangZH, Label: labelFor(i18n.LangZH)},
			{Value: i18n.LangEN, Label: labelFor(i18n.LangEN)},
		},
	}}, lg.SelectOptions{
		Scope:        &scope,
		Label:        a.t("settings.language"),
		Width:        150,
		OnOpenChange: func(open bool) { a.settingsLangOpen = open },
	})

	if langVal != curLang {
		a.SetLanguage(langVal)
	}
}

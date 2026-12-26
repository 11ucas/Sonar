package mainwin

import (
	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSettingsGeneral(c *ui.Context) {
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(12).Children(func() {
			card := a.settingsCard(c)
			card.Children(func() {
				a.settingsCardRow(c).Children(func() {
					a.settingsRowText(c, a.t("settings.language"), a.t("settings.language_desc"))
					a.viewLanguageSelect(c)
				})

				a.settingsCardDivider(c)

				gitAuto := a.GitAutoTree()
				a.settingsCardRow(c).Children(func() {
					a.settingsRowText(c, a.t("settings.git_auto_tree"), a.t("settings.git_auto_tree_desc"))
					if next, changed := a.viewSwitch(c, "switch:git-auto-tree", a.t("settings.git_auto_tree"), gitAuto); changed {
						a.SetGitAutoTree(next)
					}
				})

				a.settingsCardDivider(c)

				imageGrid := a.ImageAutoGrid()
				a.settingsCardRow(c).Children(func() {
					a.settingsRowText(c, a.t("settings.image_auto_grid"), a.t("settings.image_auto_grid_desc"))
					if next, changed := a.viewSwitch(c, "switch:image-auto-grid", a.t("settings.image_auto_grid"), imageGrid); changed {
						a.SetImageAutoGrid(next)
					}
				})

				a.settingsCardDivider(c)

				autoFolderSize := a.AutoFolderSize()
				a.settingsCardRow(c).Children(func() {
					a.settingsRowText(c, a.t("settings.auto_folder_size"), a.t("settings.auto_folder_size_desc"))
					if next, changed := a.viewSwitch(c, "switch:auto-folder-size", a.t("settings.auto_folder_size"), autoFolderSize); changed {
						a.setAutoFolderSizeFromSettings(next)
					}
				})

				a.settingsCardDivider(c)

				showHiddenDefault := a.ShowHiddenDefault()
				a.settingsCardRow(c).Children(func() {
					a.settingsRowText(c, a.t("settings.show_hidden_default"), a.t("settings.show_hidden_default_desc"))
					if next, changed := a.viewSwitch(c, "switch:show-hidden-default", a.t("settings.show_hidden_default"), showHiddenDefault); changed {
						a.SetShowHiddenDefault(next)
					}
				})

				if a.eng != nil && a.eng.LocalSearchIndexSupported() {
					a.settingsCardDivider(c)
					pathIndexEnabled := a.LocalPathIndexEnabled()
					a.settingsCardRow(c).Children(func() {
						a.settingsRowText(c, a.t("settings.linux_path_index"), a.t("settings.linux_path_index_desc"))
						if next, changed := a.viewSwitch(c, "switch:linux-path-index", a.t("settings.linux_path_index"), pathIndexEnabled); changed {
							a.SetLocalPathIndexEnabled(next)
						}
					})
				}

				if a.effectivePlatform() == "darwin" {
					a.settingsCardDivider(c)
					spaceNotch := a.SpaceNotchEnabled()
					a.settingsCardRow(c).Children(func() {
						a.settingsRowText(c, a.t("settings.space_notch"), a.t("settings.space_notch_desc"))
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

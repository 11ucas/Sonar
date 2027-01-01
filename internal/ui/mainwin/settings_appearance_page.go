package mainwin

import (
	"github.com/11ucas/sonar/internal/config"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSettingsAppearance(c *ui.Context) {
	p := a.palette
	mode := a.ThemeMode()

	ui.Column(c).Fill().Padding(6, 28, 22, 28).Gap(14).Children(func() {
		ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
			ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, a.t("settings.theme")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.theme_desc")).FontSize(11.5).TextColor(p.TextMuted)
				})

				modeIdx := 0
				modes := []string{config.ThemeSystem, config.ThemeDark, config.ThemeLight}
				switch mode {
				case config.ThemeDark:
					modeIdx = 1
				case config.ThemeLight:
					modeIdx = 2
				}
				if a.glassSegmented(c, "theme-mode", &modeIdx, []string{
					a.t("settings.theme_system"),
					a.t("settings.theme_dark"),
					a.t("settings.theme_light"),
				}, a.t("settings.theme")) {
					a.SetThemeMode(modes[modeIdx])
				}
			})
		})
	})
}

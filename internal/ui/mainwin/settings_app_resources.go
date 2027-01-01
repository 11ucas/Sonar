package mainwin

import (
	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	appResourceSettingsTabEnabled  = "enabled"
	appResourceSettingsTabDisabled = "disabled"
)

type appResourceSettingsApp struct {
	id      appresources.AppID
	nameKey string
	descKey string
	logo    *ui.SVG
}

var appResourceSettingsApps = []appResourceSettingsApp{
	{
		id:      appresources.AppWeChat,
		nameKey: "app_resources.wechat",
		descKey: "settings.app_resources_wechat_desc",
		logo:    theme.WeChatLogo,
	},
}

func (a *App) appResourceAppName(appID appresources.AppID) string {
	for _, app := range appResourceSettingsApps {
		if app.id == appID {
			return a.t(app.nameKey)
		}
	}
	return string(appID)
}

func (a *App) effectiveAppResourceSettingsTab() string {
	if a.settingsAppResourceTab == appResourceSettingsTabEnabled || a.settingsAppResourceTab == appResourceSettingsTabDisabled {
		return a.settingsAppResourceTab
	}
	if a.appResourceAnyEnabled() {
		return appResourceSettingsTabEnabled
	}
	return appResourceSettingsTabDisabled
}

func (a *App) viewSettingsAppResources(c *ui.Context) {
	active := a.effectiveAppResourceSettingsTab()
	ui.Column(c).Fill().Children(func() {
		a.viewAppResourceSettingsTabs(c, active)
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			ui.Scroll(c).Fill().Children(func() {
				ui.Column(c).FillWidth().Padding(16, 28, 22, 28).Gap(12).Children(func() {
					count := 0
					for _, app := range appResourceSettingsApps {
						enabled := a.appResourceAppEnabled(app.id)
						if (active == appResourceSettingsTabEnabled) != enabled {
							continue
						}
						count++
						a.viewAppResourceSettingsCard(c, app, enabled)
					}
					if count == 0 {
						emptyKey := "settings.app_resources_empty_enabled"
						if active == appResourceSettingsTabDisabled {
							emptyKey = "settings.app_resources_empty_disabled"
						}
						p := a.palette
						ui.Box(c).FillWidth().Padding(36, 16).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Text(c, a.t(emptyKey)).FontSize(12.5).TextColor(p.TextMuted).TextAlign(ui.Center)
						})
					}
				})
			})
		})
	})
}

func (a *App) viewAppResourceSettingsTabs(c *ui.Context, active string) {
	idx := 0
	if active == appResourceSettingsTabDisabled {
		idx = 1
	}
	ui.Row(c).FillWidth().Padding(6, 28, 0, 28).Children(func() {
		a.glassSegmentedEl(c, "appres-settings-tabs", &idx, []string{
			a.t("settings.app_resources_tab_enabled"),
			a.t("settings.app_resources_tab_disabled"),
		}, "").Width(280)
	})
	if active == appResourceSettingsTabEnabled && idx == 1 {
		a.settingsAppResourceTab = appResourceSettingsTabDisabled
	} else if active == appResourceSettingsTabDisabled && idx == 0 {
		a.settingsAppResourceTab = appResourceSettingsTabEnabled
	}
}

func (a *App) viewAppResourceSettingsCard(c *ui.Context, app appResourceSettingsApp, enabled bool) {
	p := a.palette
	name := a.t(app.nameKey)
	ui.Column(c.Key("settings-appres-card:"+string(app.id))).FillWidth().Radius(12).
		Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Image(c, app.logo).Size(44, 44).Fit(ui.Contain).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, name).FontSize(13.5).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t(app.descKey)).FontSize(12).TextColor(p.TextMuted)
			})
			if next, changed := a.viewSwitch(c, "switch:appres:"+string(app.id), name, enabled); changed {
				a.requestSetAppResourceAppEnabled(app.id, next)
			}
		})
	})
}

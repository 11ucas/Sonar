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
	p := a.palette
	ui.Row(c).FillWidth().Padding(14, 24, 0, 24).Children(func() {
		ui.Row(c).Grow(1).Padding(3).Radius(9).Background(p.BgSidebar).
			Border(1, p.BorderSubtle).Gap(3).Children(func() {
			a.viewAppResourceSettingsTabButton(c, appResourceSettingsTabEnabled, a.t("settings.app_resources_tab_enabled"), active == appResourceSettingsTabEnabled)
			a.viewAppResourceSettingsTabButton(c, appResourceSettingsTabDisabled, a.t("settings.app_resources_tab_disabled"), active == appResourceSettingsTabDisabled)
		})
	})
}

func (a *App) viewAppResourceSettingsTabButton(c *ui.Context, id, label string, active bool) {
	p := a.palette
	btn := ui.Row(c.Key("appres-settings-tab:" + id)).Grow(1).Height(30).
		AlignItems(ui.Center).Justify(ui.Center).Radius(7).Clip().
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	targetBg := transparentOf(p.BgCanvas)
	targetBorder := ui.RGBA(0, 0, 0, 0)
	targetFg := p.TextSecondary
	if active {
		targetBg = p.BgCanvas
		targetBorder = p.BorderSubtle
		targetFg = p.TextPrimary
	} else if btn.Hovered() {
		targetBg = transparentOf(p.BgHover)
		targetFg = p.TextPrimary
	}
	bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	border := btn.AnimateColor("border", targetBorder, hoverColorAnim)
	fg := btn.AnimateColor("fg", targetFg, hoverColorAnim)
	btn.Background(bg).Border(1, border)
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
	if btn.Clicked() && !active {
		a.settingsAppResourceTab = id
	}
}

func (a *App) viewAppResourceSettingsCard(c *ui.Context, app appResourceSettingsApp, enabled bool) {
	p := a.palette
	name := a.t(app.nameKey)
	ui.Column(c.Key("settings-appres-card:"+string(app.id))).FillWidth().Radius(10).
		Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Image(c, app.logo).Size(44, 44).Fit(ui.Contain).Shrink(0)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, name).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t(app.descKey)).FontSize(11.5).TextColor(p.TextMuted)
			})
			if next, changed := a.viewSwitch(c, "switch:appres:"+string(app.id), name, enabled); changed {
				a.requestSetAppResourceAppEnabled(app.id, next)
			}
		})
	})
}

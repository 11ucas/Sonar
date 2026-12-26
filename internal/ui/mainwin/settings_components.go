package mainwin

import (
	"github.com/egoist/mygo/ui"
)

// Shared building blocks for the Settings content pane. Cards use the
// settings-specific raised surface so the page reads as one content surface
// with grouped cards instead of dark wells inside a modal shell.
func (a *App) settingsCard(c *ui.Context) ui.Element {
	p := a.palette
	return ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder)
}

func (a *App) settingsCardKeyed(c *ui.Context, key any) ui.Element {
	p := a.palette
	return ui.Column(c.Key(key)).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder)
}

func (a *App) settingsCardRow(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().Padding(15, 18).AlignItems(ui.Center).Gap(18)
}

func (a *App) settingsCardDivider(c *ui.Context) {
	p := a.palette
	ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
}

func (a *App) settingsRowText(c *ui.Context, title, desc string) ui.Element {
	p := a.palette
	col := ui.Column(c).Grow(1).MinWidth(0).Gap(3)
	col.Children(func() {
		ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(p.TextPrimary)
		if desc != "" {
			ui.Text(c, desc).FontSize(12).TextColor(p.TextMuted)
		}
	})
	return col
}

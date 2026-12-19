package mainwin

import (
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) refreshDefaultFolderStatus() {
	a.defaultFolderStatusChecked = true
	if a.defaultFolderStatusFn != nil {
		a.defaultFolderStatus = a.defaultFolderStatusFn()
	}
}

func (a *App) applySetDefaultFolderHandler() {
	if a.defaultFolderBusy || a.setDefaultFolderFn == nil {
		return
	}
	a.defaultFolderBusy = true
	a.defaultFolderErr = ""
	fn := a.setDefaultFolderFn
	win := a.win
	finish := func(err error) {
		a.defaultFolderBusy = false
		if err != nil {
			a.defaultFolderErr = err.Error()
		} else {
			a.defaultFolderErr = ""
		}
		a.refreshDefaultFolderStatus()
	}
	if win == nil {
		finish(fn())
		return
	}
	go func() {
		err := fn()
		dispatchUI(win, func() { finish(err) })
	}()
}

func (a *App) openDefaultFolderSettings() {
	if a.openDefaultFolderSettingsFn == nil {
		return
	}
	a.defaultFolderErr = ""
	fn := a.openDefaultFolderSettingsFn
	win := a.win
	finish := func(err error) {
		if err != nil {
			a.defaultFolderErr = err.Error()
		}
		a.refreshDefaultFolderStatus()
	}
	if win == nil {
		finish(fn())
		return
	}
	go func() {
		err := fn()
		dispatchUI(win, func() { finish(err) })
	}()
}

func (a *App) viewDefaultFolderHandlerSettings(c *ui.Context) {
	st := a.defaultFolderStatus
	if !st.Supported {
		return
	}
	p := a.palette
	title := a.t("settings.default_folder_title")
	desc := a.t("settings.default_folder_desc")
	if st.IsDefault {
		desc = a.t("settings.default_folder_desc_default")
	} else if st.CurrentHandler != "" {
		desc = a.tf("settings.default_folder_current", st.CurrentHandler)
	}
	statusText := a.t("settings.default_folder_not_default")
	statusColor := p.TextMuted
	switch {
	case st.IsDefault:
		statusText = a.t("settings.default_folder_is_default")
		statusColor = p.AccentSuccess
	case st.Registered && !st.Settable:
		statusText = a.t("settings.default_folder_registered")
		statusColor = p.TechBlue
	case !st.Settable && !st.CanOpenSettings:
		statusText = a.t("settings.default_folder_unsupported")
	}

	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Box(c).Size(30, 30).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconFolder).Size(15, 15).TextColor(statusColor)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Box(c).Padding(1, 6).Radius(99).Background(p.BgActive).Children(func() {
						ui.Text(c, statusText).FontSize(10.5).FontWeight(600).TextColor(statusColor)
					})
				})
				ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
				if a.defaultFolderErr != "" {
					ui.Text(c, a.defaultFolderErr).FontSize(11).TextColor(p.AccentDanger)
				}
			})
			if st.Settable && !st.IsDefault {
				btn := ui.Row(c.Key("settings:default-folder-set")).Height(30).PaddingX(12).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(7).
					Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
				if btn.Hovered() && !a.defaultFolderBusy {
					btn.Background(p.BgHover).Border(1, p.BorderStrong)
				}
				btn.Children(func() {
					label := a.t("settings.default_folder_set")
					if a.defaultFolderBusy {
						label = a.t("settings.default_folder_setting")
					}
					ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
				if btn.Clicked() && !a.defaultFolderBusy {
					a.applySetDefaultFolderHandler()
				}
			}
			if st.CanOpenSettings {
				btn := ui.Row(c.Key("settings:default-folder-settings")).Height(30).PaddingX(12).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(7).
					Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
				if btn.Hovered() {
					btn.Background(p.BgHover).Border(1, p.BorderStrong)
				}
				btn.Children(func() {
					ui.Icon(c, theme.IconExternal).Size(12, 12).TextColor(p.TextSecondary)
					ui.Text(c, a.t("settings.default_folder_open_settings")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
				if btn.Clicked() {
					a.openDefaultFolderSettings()
				}
			}
		})
	})
}

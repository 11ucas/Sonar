package mainwin

import (
	"runtime"

	"github.com/11ucas/sonar/internal/osmenu"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewOSMenuStatusCard(c *ui.Context) {
	st := osmenu.CurrentStatus()
	if !st.Supported {
		return
	}
	p := a.palette
	ui.Row(c.Key("transfers:os-menu-card")).FillWidth().Padding(10, 12).Gap(10).AlignItems(ui.Center).
		Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
		ui.Icon(c, theme.IconSend).Size(14, 14).TextColor(p.TextSecondary)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, a.t("transfer.os_menu_title")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary)
			ui.Text(c, a.t(osMenuDescriptionKey(runtime.GOOS, st))).FontSize(11).TextColor(p.TextMuted)
		})
		if st.Managed {
			lbl := a.t("transfer.os_menu_install")
			if st.Installed {
				lbl = a.t("transfer.os_menu_uninstall")
			}
			btn := a.glassButton(c, "transfers:os-menu-toggle", lbl, glassControlNeutral, nil, true)
			if btn.Clicked() {
				var err error
				if st.Installed {
					err = osmenu.Uninstall()
				} else {
					err = osmenu.Install()
				}
				if err != nil {
					a.statusNote = err.Error()
				}
			}
		} else {
			ui.Text(c, a.t("transfer.os_menu_installed")).FontSize(11).TextColor(p.TechBlue).SingleLine()
		}
	})
}

func osMenuDescriptionKey(goos string, st osmenu.Status) string {
	switch {
	case goos == "windows":
		return "transfer.os_menu_windows_desc"
	case st.Managed:
		return "transfer.os_menu_linux_desc"
	default:
		return "transfer.os_menu_macos_desc"
	}
}

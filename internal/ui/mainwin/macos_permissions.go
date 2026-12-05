package mainwin

import (
	"context"
	"errors"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type macOSPermissionStatus int

const (
	macOSPermissionUnknown macOSPermissionStatus = iota
	macOSPermissionGranted
	macOSPermissionDenied
)

type macOSPermissionProvider struct {
	Check func() (macOSPermissionStatus, error)
	Guide func(context.Context) (macOSPermissionStatus, error)
}

// StartMacOSPermissionOnboarding checks Full Disk Access after the first frame.
// Call it from the UI thread; it only acts on macOS, where a provider is
// installed by newMacOSPermissionProvider.
func (a *App) StartMacOSPermissionOnboarding() {
	if a.macPermission == nil || a.macPermissionStarted {
		return
	}
	a.macPermissionStarted = true
	win := a.win
	go a.evaluateMacOSPermissionForWindow(win, true)
}

func (a *App) evaluateMacOSPermission(showPrompt bool) {
	a.evaluateMacOSPermissionForWindow(a.win, showPrompt)
}

func (a *App) evaluateMacOSPermissionForWindow(win *mygo.Window, showPrompt bool) {
	if a.macPermission == nil {
		return
	}
	status, err := a.macPermission.Check()
	dispatchUI(win, func() {
		a.applyMacOSPermissionResult(status, err, showPrompt)
	})
}

func (a *App) applyMacOSPermissionResult(status macOSPermissionStatus, err error, showPrompt bool) {
	a.macPermissionChecked = true
	a.macPermissionStatus = status
	a.macPermissionErr = ""
	if err != nil {
		a.macPermissionErr = err.Error()
	}
	if status == macOSPermissionGranted {
		a.macPermissionOpen = false
		a.refreshICloudStatus()
		if a.eng != nil {
			a.eng.StartIndexing(context.Background())
		}
		return
	}
	if showPrompt && a.eng != nil && a.eng.Config != nil && !a.eng.Config.MacOSFDAPrompted {
		a.eng.Config.MacOSFDAPrompted = true
		a.saveConfigAsync()
		a.macPermissionOpen = true
	}
}

// OpenMacOSPermissionGuide opens System Settings and waits for Full Disk Access.
// It is safe to call from a UI event handler.
func (a *App) OpenMacOSPermissionGuide() {
	if a.macPermission == nil || a.macPermissionBusy {
		return
	}
	a.macPermissionBusy = true
	a.macPermissionErr = ""
	win := a.win
	go func() {
		status, err := a.macPermission.Guide(context.Background())
		dispatchUI(win, func() {
			a.macPermissionBusy = false
			if errors.Is(err, context.Canceled) {
				err = nil
			}
			a.applyMacOSPermissionResult(status, err, false)
		})
	}()
}

func (a *App) macPermissionNeedsSetup() bool {
	return a.macPermission != nil && a.macPermissionStatus != macOSPermissionGranted
}

func (a *App) ensureMacIndexingReady() bool {
	if !a.macPermissionNeedsSetup() {
		return true
	}
	a.macPermissionOpen = true
	return false
}

func dispatchUI(win *mygo.Window, fn func()) {
	if win != nil {
		win.Update(fn)
		return
	}
	fn()
}

func (a *App) viewMacOSPermissionModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(500).Children(func() {
		ui.Row(c).FillWidth().Padding(22, 24, 14, 24).AlignItems(ui.Center).Gap(13).Children(func() {
			ui.Box(c).Size(38, 38).Radius(10).Background(p.AccentInfoBg).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconLock).Size(18, 18).TextColor(p.AccentInfo)
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, a.t("macos.fda.title")).FontSize(17).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.t("macos.fda.subtitle")).FontSize(11.5).TextColor(p.TextMuted)
			})
		})

		ui.Column(c).FillWidth().Padding(0, 24, 18, 24).Gap(10).Children(func() {
			ui.Text(c, a.t("macos.fda.body")).FontSize(12.5).TextColor(p.TextSecondary)
			ui.Box(c).FillWidth().Padding(10, 12).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, a.t("macos.fda.steps")).FontSize(11.5).TextColor(p.TextMuted)
			})
		})

		ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
		ui.Row(c).FillWidth().Padding(16, 24).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Spacer(c)
			later := ui.Row(c.Key("macos-fda-later")).Height(32).PaddingX(14).
				AlignItems(ui.Center).Justify(ui.Center).Radius(7).
				Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("macos.fda.later")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
			})
			if later.Clicked() {
				a.macPermissionOpen = false
			}

			guide := ui.Row(c.Key("macos-fda-guide")).Height(32).PaddingX(14).
				AlignItems(ui.Center).Justify(ui.Center).Radius(7).
				Background(p.TechBlue).Cursor(ui.CursorPointer)
			if a.macPermissionBusy {
				guide.Background(p.BgActive)
			}
			guide.Children(func() {
				label := a.t("macos.fda.grant")
				if a.macPermissionBusy {
					label = a.t("macos.fda.opening")
				}
				fg := ui.Hex("#FFFFFF")
				if a.macPermissionBusy {
					fg = p.TextMuted
				}
				ui.Icon(c, theme.IconExternal).Size(13, 13).TextColor(fg)
				ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(fg)
			})
			if guide.Clicked() && !a.macPermissionBusy {
				a.macPermissionOpen = false
				a.OpenMacOSPermissionGuide()
			}
		})
	})
}

func (a *App) viewMacOSPermissionSettings(c *ui.Context) {
	if a.macPermission == nil {
		return
	}
	p := a.palette
	statusText := a.t("macos.fda.status_required")
	desc := a.t("macos.fda.settings_desc_required")
	statusColor := p.AccentDanger
	if a.macPermissionStatus == macOSPermissionGranted {
		statusText = a.t("macos.fda.status_granted")
		desc = a.t("macos.fda.settings_desc_granted")
		statusColor = p.AccentSuccess
	} else if !a.macPermissionChecked {
		statusText = a.t("macos.fda.status_checking")
		statusColor = p.TextMuted
	}

	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Box(c).Size(30, 30).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconLock).Size(15, 15).TextColor(statusColor)
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, a.t("macos.fda.settings_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Box(c).Padding(1, 6).Radius(99).Background(p.BgActive).Children(func() {
						ui.Text(c, statusText).FontSize(10.5).FontWeight(600).TextColor(statusColor)
					})
				})
				ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
				if a.macPermissionErr != "" {
					ui.Text(c, a.macPermissionErr).FontSize(11).TextColor(p.AccentDanger)
				}
			})
			if a.macPermissionStatus != macOSPermissionGranted {
				label := a.t("macos.fda.grant")
				if a.macPermissionBusy {
					label = a.t("macos.fda.opening")
				}
				btn := ui.Row(c.Key("settings:macos-fda")).Height(30).PaddingX(12).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(7).
					Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
				if btn.Hovered() && !a.macPermissionBusy {
					btn.Background(p.BgHover).Border(1, p.BorderStrong)
				}
				btn.Children(func() {
					ui.Icon(c, theme.IconExternal).Size(12, 12).TextColor(p.TextSecondary)
					ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.TextPrimary)
				})
				if btn.Clicked() && !a.macPermissionBusy {
					a.OpenMacOSPermissionGuide()
				}
			}
		})
	})
}

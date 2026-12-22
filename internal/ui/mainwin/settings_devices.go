package mainwin

import (
	"context"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) refreshSettingsDevices() {
	a.settingsDevicesSet = true
	a.settingsDevicesErr = ""
	if a.eng == nil {
		a.settingsDevices = nil
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	devices, err := a.eng.ListHostDevices(ctx)
	if err != nil {
		a.settingsDevicesErr = err.Error()
		return
	}
	a.settingsDevices = devices
}

func (a *App) handleHostChange(change engine.HostChange) {
	apply := func() {
		if change.Kind == engine.HostChangePath && a.eng != nil && a.eng.Registry != nil {
			if p, ok := a.eng.Registry.Get(change.HostID); ok {
				if pp, ok := p.(provider.ConnectionPathProvider); ok {
					path := pp.ConnectionPath()
					if path.Mode == provider.ConnectionPathRelay && path.Reason == provider.ConnectionPathFallback {
						a.statusNote = a.tf("note.connect_path_fallback", p.DisplayName())
					}
				}
			}
		}
		if change.Kind == engine.HostChangeRemoved {
			a.hostMetaMu.Lock()
			delete(a.sshProbeInFlight, change.HostID)
			delete(a.sshProbeAttempted, change.HostID)
			a.hostMetaMu.Unlock()
			for _, tab := range a.allTabs() {
				if tab != nil && tab.HostID == change.HostID {
					a.navigateTo(tab, provider.LocalHostID, a.homeDir, "")
					tab.BackStack = nil
					tab.ForwardStack = nil
				}
			}
			a.deviceMenuOpen = false
			if a.addHostMode == "edit" && a.addHostEditID == change.HostID {
				a.closeHostModal()
			}
		}
		a.settingsDevicesSet = false
		if a.settingsOpen && a.settingsTab == SettingsTabDevices {
			a.refreshSettingsDevices()
		}
		a.updateWindowTitle()
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	if a.win != nil {
		a.win.Update(apply)
		return
	}
	apply()
}

func (a *App) viewSettingsDevices(c *ui.Context) {
	p := a.palette
	if !a.settingsDevicesSet {
		a.refreshSettingsDevices()
	}

	ui.Column(c).Fill().Padding(6, 28, 22, 28).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.t("settings.devices_manage_title")).FontSize(12.5).FontWeight(500).TextColor(p.TextSecondary).Grow(1)
			addBtn := ui.Row(c.Key("settings-devices-add")).Height(30).PaddingX(10).Gap(6).
				Radius(7).Background(p.TextPrimary).Cursor(ui.CursorPointer).AlignItems(ui.Center).
				Role(ui.RoleButton).Label(a.t("device.add_device"))
			addBtn.Children(func() {
				ui.Icon(c, theme.IconPlus).Size(12, 12).TextColor(p.BgCanvas)
				ui.Text(c, a.t("device.add_device")).FontSize(12).FontWeight(500).TextColor(p.BgCanvas).SingleLine()
			})
			if addBtn.Clicked() {
				a.openAddHostModalFromSettings()
			}
		})

		if a.settingsDevicesErr != "" {
			ui.Box(c).FillWidth().Padding(9, 11).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, a.settingsDevicesErr).FontSize(11.5).TextColor(p.AccentDanger)
			})
		}

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				remoteCount := 0
				for _, device := range a.settingsDevices {
					item := device
					if item.ID != provider.LocalHostID {
						remoteCount++
					}
					a.viewSettingsDeviceRow(c, item)
				}
				if remoteCount == 0 {
					ui.Box(c).FillWidth().Padding(12, 10).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
						ui.Text(c, a.t("settings.devices_no_remote")).FontSize(11.5).TextColor(p.TextMuted)
					})
				}
			})
		})
	})
}

func (a *App) viewSettingsDeviceRow(c *ui.Context, device engine.HostDevice) {
	p := a.palette
	row := ui.Row(c.Key("settings-device:"+string(device.ID))).FillWidth().Height(58).Padding(8, 11).Gap(10).
		AlignItems(ui.Center).Radius(9).Background(p.BgCanvas).Border(1, p.BorderSubtle)
	if row.Hovered() {
		row.Border(1, p.BorderStrong)
	}

	name := device.Name
	if device.ID == provider.LocalHostID || strings.TrimSpace(name) == "" {
		if device.ID == provider.LocalHostID {
			name = a.t("device.this_machine")
		} else {
			name = string(device.ID)
		}
	}
	dotColor := p.TextMuted
	if device.Online {
		dotColor = p.AccentSuccess
	}
	statusLabel := ""
	if device.SessionOnly {
		statusLabel = a.t("settings.devices_session")
	} else if device.NeedsCredentials {
		statusLabel = a.t("settings.devices_credentials")
	} else if device.ID != provider.LocalHostID && !device.Online {
		statusLabel = a.t("settings.devices_offline")
	}

	row.Children(func() {
		ui.Box(c).Size(32, 32).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, theme.IconDevice).Size(16, 16).TextColor(p.IconCyan)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Size(6, 6).Radius(99).Background(dotColor)
				ui.Text(c, name).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				a.viewDeviceKindBadge(c, device.Kind, device.Badge)
				if device.Kind == "daemon" {
					a.viewConnectionPathBadge(c, device.Path)
				}
				if statusLabel != "" {
					ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
						ui.Text(c, statusLabel).FontSize(9.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
					})
				}
			})
			if strings.TrimSpace(device.Location) != "" {
				ui.Text(c, device.Location).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			}
		})

		if device.Editable {
			editBtn := a.deviceActionButton(c, "settings-device-edit:"+string(device.ID), theme.IconEdit, a.t("settings.devices_edit"), false)
			if editBtn.Clicked() {
				a.openEditHostModal(device.ID)
			}
			deleteBtn := a.deviceActionButton(c, "settings-device-delete:"+string(device.ID), theme.IconClose, a.t("device.remove_host"), true)
			if deleteBtn.Clicked() {
				a.confirmRemoveRemoteHost(device.ID, name)
			}
		}
	})
}

func (a *App) deviceActionButton(c *ui.Context, key string, icon *ui.SVG, tip string, danger bool) ui.Element {
	p := a.palette
	btn := ui.Box(c.Key(key)).Size(26, 26).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(tip)
	a.glassTooltip(c, btn, tip)
	if btn.Hovered() {
		if danger {
			btn.Background(p.BgHover)
		} else {
			btn.Background(p.BgHover)
		}
	}
	col := p.TextMuted
	if btn.Hovered() {
		if danger {
			col = p.AccentDanger
		} else {
			col = p.TextPrimary
		}
	}
	btn.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(col)
	})
	return btn
}

func (a *App) viewDeviceKindBadge(c *ui.Context, kind, badge string) {
	p := a.palette
	label := "S3"
	switch kind {
	case "local":
		label = a.t("device.local_badge")
	case "daemon":
		label = a.t("device.connect_badge")
	case "ssh":
		label = a.t("device.ssh_badge")
	case "s3":
		if b := strings.TrimSpace(badge); b != "" {
			label = b
		}
	}
	ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
		ui.Text(c, label).FontSize(9.5).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) confirmRemoveRemoteHost(hostID provider.HostID, name string) {
	if confirm := a.confirmHostRemovalFn; confirm != nil {
		if confirm(name) {
			a.removeRemoteHost(hostID, name)
		}
		return
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("device.remove_host"),
		message:     a.tf("device.remove_confirm", name),
		detail:      a.t("device.remove_confirm_detail"),
		action:      a.t("device.remove_action"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			a.removeRemoteHost(hostID, name)
		}
	})
}

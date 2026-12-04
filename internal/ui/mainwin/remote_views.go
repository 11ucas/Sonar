package mainwin

import (
	"context"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openAddHostModal() {
	a.addHostOpen = true
	a.addHostKind = "daemon"
	a.addHostName = ""
	a.addHostEndpoint = ""
	a.addHostCode = ""
	a.addHostSSHUser = ""
	a.addHostSSHKey = "~/.ssh/id_ed25519"
	a.addHostSSHPass = ""
	a.addHostSSHRoot = ""
	a.addHostErr = ""
	a.addHostBusy = false
}

func (a *App) submitAddHost() {
	if a.addHostBusy {
		return
	}
	a.addHostErr = ""
	endpoint := strings.TrimSpace(a.addHostEndpoint)
	if endpoint == "" {
		a.addHostErr = a.t("remote.err_endpoint")
		return
	}

	name := strings.TrimSpace(a.addHostName)
	if name == "" {
		name = endpoint
	}

	if a.addHostKind == "daemon" {
		code := strings.TrimSpace(a.addHostCode)
		if code == "" {
			a.addHostErr = a.t("remote.err_pairing_code")
			return
		}
		a.addHostBusy = true
		go func() {
			dp, err := a.eng.PairAndAddDaemon(context.Background(), name, endpoint, code)
			finish := func() {
				a.addHostBusy = false
				if err != nil {
					a.addHostErr = err.Error()
					return
				}
				a.addHostOpen = false
				a.statusNote = a.tf("note.paired_host", dp.DisplayName(), dp.HostID())
				a.SelectDevice(dp.HostID(), dp.HomeDir())
			}
			if a.win != nil {
				a.win.Update(finish)
			} else {
				finish()
			}
		}()
		return
	}

	// SSH / SFTP mode
	user := strings.TrimSpace(a.addHostSSHUser)
	if user == "" {
		a.addHostErr = a.t("remote.err_ssh_user")
		return
	}
	cfg := sshprov.Config{
		Name:     name,
		Addr:     endpoint,
		User:     user,
		KeyPath:  strings.TrimSpace(a.addHostSSHKey),
		Password: a.addHostSSHPass,
		RootDir:  strings.TrimSpace(a.addHostSSHRoot),
	}
	a.addHostBusy = true
	go func() {
		sp, err := a.eng.AddSSHHost(context.Background(), cfg)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				a.addHostErr = err.Error()
				return
			}
			a.addHostOpen = false
			a.statusNote = a.tf("note.connected_ssh", sp.DisplayName())
			a.SelectDevice(sp.HostID(), sp.HomeDir())
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) syncRemoteSnapshotAsync(hostID provider.HostID, name string) {
	a.statusNote = a.tf("note.syncing_snapshot", name)
	go func() {
		n, err := a.eng.SyncHostSnapshot(context.Background(), hostID)
		finish := func() {
			if err != nil {
				a.statusNote = a.tf("note.snapshot_failed", err.Error())
				return
			}
			a.statusNote = a.tf("note.snapshot_cached", n, name)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) removeRemoteHost(hostID provider.HostID, name string) {
	if err := a.eng.RemoveHost(context.Background(), hostID); err != nil {
		a.statusNote = a.tf("note.remove_host_failed", err.Error())
		return
	}
	if a.curTab().HostID == hostID {
		a.deviceMenuOpen = false
		a.navigateTo(a.curTab(), provider.LocalHostID, a.homeDir, "")
	}
	a.statusNote = a.tf("note.removed_host", name)
}

func (a *App) viewAddHostModal(c *ui.Context) {
	p := a.palette

	ui.Column(c).Width(520).Background(p.BgElevated).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconDevice).Size(16, 16).TextColor(p.IconCyan)
			ui.Text(c, a.t("remote.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
				if a.segBtn(c, "add-host-kind", "daemon", a.t("remote.daemon"), a.addHostKind == "daemon").Clicked() {
					a.addHostKind = "daemon"
					a.addHostErr = ""
				}
				if a.segBtn(c, "add-host-kind", "ssh", a.t("remote.ssh"), a.addHostKind == "ssh").Clicked() {
					a.addHostKind = "ssh"
					a.addHostErr = ""
				}
			})
		})

		// Body
		ui.Column(c).FillWidth().Padding(16, 18).Gap(11).Children(func() {
			a.formFieldRow(c, a.t("remote.display_name"), &a.addHostName, a.t("remote.display_name_ph"))
			if a.addHostKind == "daemon" {
				a.formFieldRow(c, a.t("remote.endpoint"), &a.addHostEndpoint, a.t("remote.endpoint_ph"))
				a.formFieldRow(c, a.t("remote.pairing_code"), &a.addHostCode, a.t("remote.pairing_code_ph"))
				ui.Box(c).FillWidth().Padding(8, 10).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					ui.Text(c, a.t("remote.daemon_hint")).
						FontSize(11).TextColor(p.TextMuted)
				})
			} else {
				a.formFieldRow(c, a.t("remote.host_port"), &a.addHostEndpoint, a.t("remote.host_port_ph"))
				a.formFieldRow(c, a.t("remote.username"), &a.addHostSSHUser, a.t("remote.username_ph"))
				a.formFieldRow(c, a.t("remote.private_key"), &a.addHostSSHKey, a.t("remote.private_key_ph"))
				a.formFieldRow(c, a.t("remote.password"), &a.addHostSSHPass, a.t("remote.password_ph"))
				a.formFieldRow(c, a.t("remote.root_path"), &a.addHostSSHRoot, a.t("remote.root_path_ph"))
			}

			if a.addHostErr != "" {
				ui.Text(c, a.addHostErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			if a.eng.Identity != nil {
				ui.Text(c, a.tf("remote.device_id", a.eng.Identity.ShortID)).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted)
			}
			ui.Spacer(c)
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.addHostOpen = false
			}
			ctaLabel := a.t("remote.pair_connect")
			if a.addHostKind == "ssh" {
				ctaLabel = a.t("remote.connect_ssh")
			}
			if a.addHostBusy {
				ctaLabel = a.t("remote.connecting")
			}
			okBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, ctaLabel).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if okBtn.Clicked() && !a.addHostBusy {
				a.submitAddHost()
			}
		})
	})
}

func (a *App) formFieldRow(c *ui.Context, label string, val *string, placeholder string) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(p.TextSecondary).Width(104)
		ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
			ui.TextInput(c, val).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder(placeholder)
		})
	})
}

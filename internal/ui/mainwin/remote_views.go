package mainwin

import (
	"context"
	"fmt"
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
		a.addHostErr = "Endpoint / host address is required"
		return
	}

	name := strings.TrimSpace(a.addHostName)
	if name == "" {
		name = endpoint
	}

	if a.addHostKind == "daemon" {
		code := strings.TrimSpace(a.addHostCode)
		if code == "" {
			a.addHostErr = "6-digit pairing code from `sonar daemon --pair` is required"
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
				a.statusNote = fmt.Sprintf("Paired with @%s (%s)", dp.DisplayName(), dp.HostID())
				a.navigateTo(a.activePaneTab(), dp.HostID(), dp.HomeDir(), "")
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
		a.addHostErr = "SSH username is required"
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
			a.statusNote = fmt.Sprintf("Connected SSH host %s", sp.DisplayName())
			a.navigateTo(a.activePaneTab(), sp.HostID(), sp.HomeDir(), "")
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) syncRemoteSnapshotAsync(hostID provider.HostID, name string) {
	a.statusNote = "Syncing offline snapshot from " + name + "..."
	go func() {
		n, err := a.eng.SyncHostSnapshot(context.Background(), hostID)
		finish := func() {
			if err != nil {
				a.statusNote = "Snapshot sync failed: " + err.Error()
				return
			}
			a.statusNote = fmt.Sprintf("Cached %d paths from %s for offline search", n, name)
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
		a.statusNote = "Remove failed: " + err.Error()
		return
	}
	if a.curTab().HostID == hostID {
		a.navigateTo(a.curTab(), provider.LocalHostID, a.homeDir, "")
	}
	a.statusNote = "Removed remote host " + name
}

func (a *App) viewAddHostModal(c *ui.Context) {
	p := a.palette

	ui.Column(c).Width(520).Background(p.BgElevated).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconDevice).Size(16, 16).TextColor(p.IconCyan)
			ui.Text(c, "Add Remote Host").FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
				if a.segBtn(c, "Sonar Daemon", a.addHostKind == "daemon").Clicked() {
					a.addHostKind = "daemon"
					a.addHostErr = ""
				}
				if a.segBtn(c, "SSH / SFTP", a.addHostKind == "ssh").Clicked() {
					a.addHostKind = "ssh"
					a.addHostErr = ""
				}
			})
		})

		// Body
		ui.Column(c).FillWidth().Padding(16, 18).Gap(11).Children(func() {
			a.formFieldRow(c, "Display Name", &a.addHostName, "e.g. linux-nas or prod-box")
			if a.addHostKind == "daemon" {
				a.formFieldRow(c, "Endpoint", &a.addHostEndpoint, "e.g. 192.168.1.20:9842 or tailscale-ip:9842")
				a.formFieldRow(c, "Pairing Code", &a.addHostCode, "6-digit code from `sonar daemon --pair`")
				ui.Box(c).FillWidth().Padding(8, 10).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					ui.Text(c, "Mutual TLS 1.3 with pinned Ed25519 certificate · Supports live @host federated search & offline snapshots.").
						FontSize(11).TextColor(p.TextMuted)
				})
			} else {
				a.formFieldRow(c, "Host : Port", &a.addHostEndpoint, "e.g. 10.0.0.5:22")
				a.formFieldRow(c, "Username", &a.addHostSSHUser, "e.g. root or ubuntu")
				a.formFieldRow(c, "Private Key", &a.addHostSSHKey, "~/.ssh/id_ed25519 (optional if using password)")
				a.formFieldRow(c, "Password", &a.addHostSSHPass, "optional password auth")
				a.formFieldRow(c, "Root Path", &a.addHostSSHRoot, "optional initial directory (defaults to home)")
			}

			if a.addHostErr != "" {
				ui.Text(c, a.addHostErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			if a.eng.Identity != nil {
				ui.Text(c, "Device ID: "+a.eng.Identity.ShortID).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted)
			}
			ui.Spacer(c)
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "Cancel").FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.addHostOpen = false
			}
			ctaLabel := "Pair & Connect"
			if a.addHostKind == "ssh" {
				ctaLabel = "Connect SSH"
			}
			if a.addHostBusy {
				ctaLabel = "Connecting..."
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

package mainwin

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

func (a *App) loadConnectDrafts() {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	a.connectRelayDraft = config.NormalizeConnectRelayOverride(a.eng.Config.Connect.RelayURL)
	if secret, err := engine.LoadConnectHostSecret(); err == nil {
		a.connectSecretDraft = secret
	}
	a.connectDraftsLoaded = true
}

func (a *App) refreshSettingsConnect() {
	if a.eng == nil {
		return
	}
	a.connectStatus = a.eng.ConnectStatus()
	a.connectPeers = a.eng.ListConnectPeers()
	if a.connectStatus.InviteURL == "" {
		a.connectQR = nil
		a.connectQRURL = ""
		a.connectInviteExpiry = time.Time{}
		if a.connectInviteTimer != nil {
			a.connectInviteTimer.Stop()
			a.connectInviteTimer = nil
		}
		a.connectInviteGen++
		return
	}
	if a.connectQRURL != a.connectStatus.InviteURL {
		png, err := qrcode.Encode(a.connectStatus.InviteURL, qrcode.Medium, 320)
		if err != nil {
			a.connectErr = err.Error()
			a.connectQR = nil
			a.connectQRURL = ""
			return
		}
		bitmap, err := ui.DecodeBitmap(png)
		if err != nil {
			a.connectErr = err.Error()
			a.connectQR = nil
			a.connectQRURL = ""
			return
		}
		a.connectQR = bitmap
		a.connectQRURL = a.connectStatus.InviteURL
		a.connectErr = ""
	}
	if !a.connectStatus.InviteExpiresAt.Equal(a.connectInviteExpiry) {
		a.scheduleConnectInviteExpiry(a.connectStatus.InviteExpiresAt)
	}
}

func (a *App) scheduleConnectInviteExpiry(expiry time.Time) {
	if a.connectInviteTimer != nil {
		a.connectInviteTimer.Stop()
	}
	a.connectInviteExpiry = expiry
	a.connectInviteGen++
	generation := a.connectInviteGen
	delay := time.Until(expiry)
	if delay > time.Second {
		delay = time.Second
	}
	if delay < 0 {
		delay = 0
	}
	a.connectInviteTimer = time.AfterFunc(delay, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if generation != a.connectInviteGen {
				return
			}
			if time.Now().Before(expiry) {
				a.scheduleConnectInviteExpiry(expiry)
			} else {
				a.refreshSettingsConnect()
			}
			a.win.Invalidate()
		})
	})
}

func (a *App) applyConnectSettings(enable bool) {
	if a.connectBusy {
		return
	}
	a.connectErr = ""
	relayURL := config.NormalizeConnectRelayOverride(a.connectRelayDraft)
	if err := engine.SaveConnectHostSecret(a.connectSecretDraft); err != nil && strings.TrimSpace(a.connectSecretDraft) != "" {
		a.connectErr = a.tf("settings.connect_secret_store_failed", err)
		return
	}
	a.eng.Config.Connect.Enabled = enable
	a.eng.Config.Connect.RelayURL = relayURL
	a.saveConfigAsync()
	a.connectBusy = true
	a.statusNote = ""

	go func() {
		var err error
		if enable {
			secret := strings.TrimSpace(os.Getenv("SONAR_CONNECT_HOST_SECRET"))
			if secret == "" {
				secret = strings.TrimSpace(a.connectSecretDraft)
			}
			err = a.eng.StartConnectHost(context.Background(), relayURL, secret, "127.0.0.1:0")
		} else {
			a.eng.StopConnectHost()
		}
		finish := func() {
			a.connectBusy = false
			if err != nil {
				a.connectErr = err.Error()
			}
			a.refreshSettingsConnect()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) createConnectInvite() {
	if a.connectBusy {
		return
	}
	a.connectBusy = true
	a.connectErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := a.eng.CreateConnectInvite(ctx)
		finish := func() {
			a.connectBusy = false
			if err != nil {
				a.connectErr = err.Error()
			}
			a.refreshSettingsConnect()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) resetConnectRoom() {
	if a.connectBusy {
		return
	}
	a.connectBusy = true
	a.connectErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.eng.ResetConnectHost(ctx)
		finish := func() {
			a.connectBusy = false
			if err != nil {
				a.connectErr = err.Error()
			}
			a.refreshSettingsConnect()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) revokeConnectPeer(fingerprint, name string) {
	if a.connectBusy {
		return
	}
	revoke := func() {
		a.runConnectPeerAction(func(ctx context.Context) error {
			return a.eng.RevokeConnectPeer(ctx, fingerprint)
		})
	}
	if confirm := a.confirmPeerRevokeFn; confirm != nil {
		if confirm(name) {
			revoke()
		}
		return
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("settings.connect_revoke"),
		message:     a.tf("settings.connect_revoke_confirm", name),
		detail:      a.t("settings.connect_revoke_detail"),
		action:      a.t("settings.connect_revoke"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			revoke()
		}
	})
}

func (a *App) revokeAllConnectPeers() {
	if a.connectBusy {
		return
	}
	revoke := func() {
		a.runConnectPeerAction(a.eng.RevokeAllConnectPeers)
	}
	if confirm := a.confirmPeerRevokeFn; confirm != nil {
		if confirm(a.t("settings.connect_revoke_all")) {
			revoke()
		}
		return
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("settings.connect_revoke_all"),
		message:     a.t("settings.connect_revoke_all_confirm"),
		action:      a.t("settings.connect_revoke_all"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			revoke()
		}
	})
}

func (a *App) runConnectPeerAction(action func(context.Context) error) {
	a.connectBusy = true
	a.connectErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := action(ctx)
		finish := func() {
			a.connectBusy = false
			if err != nil {
				a.connectErr = err.Error()
			}
			a.refreshSettingsConnect()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) viewSettingsConnect(c *ui.Context) {
	p := a.palette
	if !a.connectDraftsLoaded {
		a.loadConnectDrafts()
	}
	a.refreshSettingsConnect()
	status := a.connectStatus
	stateLabel, stateColor := a.connectStatePresentation(status)

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(12).Children(func() {
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Box(c).Size(30, 30).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, theme.IconConnect).Size(15, 15).TextColor(p.IconCyan)
					})
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(7, 7).Radius(99).Background(stateColor)
							ui.Text(c, stateLabel).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						})
						ui.Text(c, a.t("settings.connect_summary")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:sonar-connect", a.t("settings.connect_enable"), status.Enabled); changed && !a.connectBusy {
						a.applyConnectSettings(next)
					}
				})
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				ui.Column(c).FillWidth().Padding(13, 16).Gap(10).Children(func() {
					ui.Text(c, a.t("settings.connect_relay_default_hint")).FontSize(10.5).TextColor(p.TextMuted)
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						hintColor := p.TextMuted
						if status.Enabled && status.Error != "" {
							hintColor = p.AccentDanger
						}
						ui.Text(c, a.connectHint(status)).FontSize(11).TextColor(hintColor).Grow(1)
						if status.NeedsReset &&
							a.connectActionButton(c, "settings-connect-reset", a.t("settings.connect_reset_room"), false, true, a.connectBusy) {
							a.resetConnectRoom()
						}
						if a.connectActionButton(c, "settings-connect-save", a.t("settings.connect_reconnect"), true, false, a.connectBusy) {
							a.applyConnectSettings(status.Enabled)
						}
					})
					advanced := ui.Row(c.Key("settings-connect-advanced")).FillWidth().Height(26).
						AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("settings.connect_advanced"))
					advanced.Children(func() {
						icon := theme.IconChevronRight
						if a.connectAdvanced {
							icon = theme.IconChevronDown
						}
						ui.Icon(c, icon).Size(12, 12).TextColor(p.TextMuted)
						ui.Text(c, a.t("settings.connect_advanced")).FontSize(11.5).TextColor(p.TextSecondary)
					})
					if advanced.Clicked() {
						a.connectAdvanced = !a.connectAdvanced
					}
					if a.connectAdvanced {
						a.formFieldRow(c, a.t("settings.connect_relay_url"), &a.connectRelayDraft,
							a.t("settings.connect_relay_override_ph"))
						ui.Text(c, a.t("settings.connect_relay_override_hint")).FontSize(10.5).TextColor(p.TextMuted)
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Text(c, a.t("settings.connect_host_secret")).Width(104).FontSize(12).TextColor(p.TextSecondary)
							field := ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
								Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
							field.Children(func() {
								a.styledTextInput(c, &a.connectSecretDraft).
									Password().Placeholder(a.t("settings.connect_host_secret_ph"))
							})
							a.highlightFocusedInputFrame(field)
						})
						ui.Text(c, a.t("settings.connect_host_secret_hint")).FontSize(10.5).TextColor(p.TextMuted)
					}
					if a.connectErr != "" && a.connectErr != status.Error {
						ui.Text(c, a.connectErr).FontSize(11.5).TextColor(p.AccentDanger)
					}
				})
			})

			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Row(c).FillWidth().Padding(13, 14).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, a.t("settings.connect_invite_title")).FontSize(12.5).FontWeight(500).TextColor(p.TextSecondary).Grow(1)
					if status.InviteURL == "" && status.State == connectivity.HostOnline &&
						a.connectActionButton(c, "settings-connect-add-device", a.t("settings.connect_add_device"), true, false, a.connectBusy) {
						a.createConnectInvite()
					}
				})
				if status.InviteURL == "" {
					ui.Box(c).FillWidth().Padding(0, 14, 14, 14).Children(func() {
						hint := a.t("settings.connect_online_hint")
						if status.State != connectivity.HostOnline {
							hint = a.t("settings.connect_offline_hint")
						}
						ui.Text(c, hint).FontSize(11.5).TextColor(p.TextMuted)
					})
				} else {
					ui.Row(c).FillWidth().Padding(0, 14, 14, 14).Gap(14).Children(func() {
						qrBox := ui.Box(c).Size(156, 156).Radius(8).Background(ui.Color{R: 255, G: 255, B: 255, A: 255}).
							Border(1, p.BorderSubtle).Padding(8).AlignItems(ui.Center).Justify(ui.Center)
						qrBox.Children(func() {
							if a.connectQR != nil {
								ui.Image(c, a.connectQR).Fill().Fit(ui.Contain)
							}
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
							ui.Text(c, a.t("settings.connect_scan_hint")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary)
							a.glassTooltip(c, ui.Text(c, status.InviteURL).Font("DejaVu Sans Mono").FontSize(9.5).TextColor(p.TextMuted).
								SingleLine().TruncateMiddle(), status.InviteURL)
							ui.Text(c, a.tf("settings.connect_expires", formatConnectCountdown(status.InviteExpiresAt))).
								FontSize(10.5).TextColor(p.TextMuted)
							ui.Row(c).Gap(6).Children(func() {
								if a.connectActionButton(c, "settings-connect-copy", a.t("settings.connect_copy_url"), false, false, false) {
									c.WriteClipboard(status.InviteURL)
									a.statusNote = a.t("settings.connect_copied")
								}
								if a.connectActionButton(c, "settings-connect-refresh", a.t("settings.connect_new_invite"), false, false, a.connectBusy) {
									a.createConnectInvite()
								}
							})
						})
					})
				}
			})

			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Row(c).FillWidth().Padding(13, 14).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, a.tf("settings.connect_peers_title", len(a.connectPeers))).
						FontSize(12.5).FontWeight(500).TextColor(p.TextSecondary).Grow(1)
					if len(a.connectPeers) > 0 &&
						a.connectActionButton(c, "settings-connect-revoke-all", a.t("settings.connect_revoke_all"), false, true, a.connectBusy) {
						a.revokeAllConnectPeers()
					}
				})
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				if len(a.connectPeers) == 0 {
					ui.Box(c).FillWidth().Padding(12, 14).Children(func() {
						ui.Text(c, a.t("settings.connect_no_peers")).FontSize(11.5).TextColor(p.TextMuted)
					})
				} else {
					for _, peer := range a.connectPeers {
						item := peer
						ui.Row(c).FillWidth().Padding(9, 12).AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
								AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.TextMuted)
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Text(c, item.Name).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
								ui.Text(c, shortFingerprint(item.Fingerprint)).Font("DejaVu Sans Mono").
									FontSize(9.5).TextColor(p.TextMuted).SingleLine()
							})
							if item.PairedAt > 0 {
								ui.Text(c, a.tf("settings.connect_paired_at", time.Unix(item.PairedAt, 0).Format("2006-01-02"))).
									FontSize(10).TextColor(p.TextMuted)
							}
							if a.connectActionButton(c, "settings-connect-revoke:"+item.Fingerprint,
								a.t("settings.connect_revoke"), false, true, a.connectBusy) {
								a.revokeConnectPeer(item.Fingerprint, item.Name)
							}
						})
						ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
					}
				}
			})
		})
	})
}

func (a *App) connectStatePresentation(status engine.ConnectStatus) (string, ui.Color) {
	p := a.palette
	if !status.Enabled && status.State != connectivity.HostOnline {
		return a.t("settings.connect_state_off"), p.TextMuted
	}
	switch status.State {
	case connectivity.HostOnline:
		return a.t("settings.connect_state_online"), p.AccentSuccess
	case connectivity.HostError:
		return a.t("settings.connect_state_error"), p.AccentDanger
	case connectivity.HostReconnecting:
		return a.t("settings.connect_state_reconnecting"), p.AccentWarning
	default:
		return a.t("settings.connect_state_off"), p.TextMuted
	}
}

func (a *App) connectHint(status engine.ConnectStatus) string {
	if !status.Enabled {
		return a.t("settings.connect_off_hint")
	}
	if status.Error != "" {
		if status.Error == connectivity.ErrHostAlreadyRunning.Error() {
			return a.t("settings.connect_already_running")
		}
		return status.Error
	}
	if status.RoomID != "" {
		return a.tf("settings.connect_room", shortConnectID(status.RoomID))
	}
	return a.t("settings.connect_connecting_hint")
}

func (a *App) connectActionButton(c *ui.Context, key, label string, primary, danger, disabled bool) bool {
	p := a.palette
	bg := p.BgActive
	fg := p.TextSecondary
	border := p.BorderDefault
	if primary {
		bg = p.TextPrimary
		fg = p.BgCanvas
		border = p.TextPrimary
	} else if danger {
		fg = p.AccentDanger
	}
	if disabled {
		fg = p.TextMuted
		if primary {
			bg = p.BorderStrong
			border = p.BorderStrong
		}
	}
	btn := ui.Row(c.Key(key)).Height(28).PaddingX(10).AlignItems(ui.Center).Justify(ui.Center).
		Radius(6).Background(bg).Border(1, border).Role(ui.RoleButton).Label(label)
	if !disabled {
		btn.Cursor(ui.CursorPointer)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
	})
	return !disabled && btn.Clicked()
}

func formatConnectCountdown(expires time.Time) string {
	d := time.Until(expires)
	if d <= 0 {
		return "0m 00s"
	}
	d = d.Round(time.Second)
	minutes := int(d / time.Minute)
	seconds := int((d % time.Minute) / time.Second)
	return fmt.Sprintf("%dm %02ds", minutes, seconds)
}

func shortFingerprint(fingerprint string) string {
	fingerprint = strings.TrimSpace(fingerprint)
	if len(fingerprint) <= 20 {
		return fingerprint
	}
	return fingerprint[:10] + "…" + fingerprint[len(fingerprint)-8:]
}

func shortConnectID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 10 {
		return id[:10]
	}
	return id
}

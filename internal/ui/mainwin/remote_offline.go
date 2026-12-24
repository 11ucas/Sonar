package mainwin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	remoteUnavailableOffline       = "offline"
	remoteUnavailableUnauthorized  = "unauthorized"
	remoteUnavailableUnknownKey    = "ssh-unknown-key"
	remoteUnavailableMismatchedKey = "ssh-key-changed"

	remoteRetryDefaultDelay = 5 * time.Second
)

func remoteUnavailableKindForError(err error) string {
	if err == nil {
		return ""
	}
	var unknown *sshprov.HostKeyUnknownError
	if errors.As(err, &unknown) {
		return remoteUnavailableUnknownKey
	}
	var mismatch *sshprov.HostKeyMismatchError
	if errors.As(err, &mismatch) {
		return remoteUnavailableMismatchedKey
	}
	if errors.Is(err, provider.ErrHostAccessDenied) {
		return remoteUnavailableUnauthorized
	}
	if errors.Is(err, provider.ErrHostOffline) || errors.Is(err, context.DeadlineExceeded) {
		return remoteUnavailableOffline
	}
	return ""
}

func (a *App) remoteUnavailableKind(hostID provider.HostID, err error) string {
	if kind := remoteUnavailableKindForError(err); kind != "" {
		return kind
	}
	if a.eng == nil || a.eng.Registry == nil || err == nil {
		return ""
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok || p.Kind() != "ssh" {
		return ""
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"unable to authenticate",
		"no supported methods remain",
		"permission denied (publickey",
	} {
		if strings.Contains(message, marker) {
			return remoteUnavailableUnauthorized
		}
	}
	for _, marker := range []string{
		"ssh: handshake failed",
		"ssh: connect",
		"connection refused",
		"connection reset",
		"connection timed out",
		"i/o timeout",
		"no route to host",
		"network is unreachable",
		"broken pipe",
		"use of closed network connection",
		"dial tcp",
		"no such host",
	} {
		if strings.Contains(message, marker) {
			return remoteUnavailableOffline
		}
	}
	return ""
}

func (a *App) scheduleRemoteHostRetry(t *Tab, hostID provider.HostID, dir string) {
	if t == nil || hostID == provider.LocalHostID {
		return
	}
	if a.win == nil && a.dirLoadAsyncFn == nil && a.remoteRetryDelay <= 0 {
		return
	}
	if t.remoteRetryTimer != nil {
		t.remoteRetryTimer.Stop()
		t.remoteRetryTimer = nil
	}
	delay := a.remoteRetryDelay
	if delay <= 0 {
		delay = remoteRetryDefaultDelay
	}
	gen := t.DirGen
	t.remoteRetryTimer = time.AfterFunc(delay, func() {
		run := func() {
			if t.DirGen != gen || t.HostID != hostID || t.Dir != dir || t.CategoryID != "" ||
				t.RemoteUnavailable == "" || t.DirLoading {
				return
			}
			t.remoteRetryTimer = nil
			a.loadDirAsync(t, hostID, dir, "")
		}
		if a.win != nil {
			a.win.Update(run)
		} else {
			run()
		}
	})
}

func (a *App) retryRemoteHostTab(t *Tab) {
	if t == nil || t.HostID == "" || t.HostID == provider.LocalHostID {
		return
	}
	a.markWindowInteracted()
	a.loadDirInternal(t, t.HostID, t.Dir, "")
}

// reopenSelectedRemoteHost turns picking the device that is already open into an
// explicit reconnect. Remote hosts stay mounted in the tab while they are
// offline, so this used to be a silent no-op and paired devices could only be
// reached again after a fresh QR scan or a manual folder change.
func (a *App) reopenSelectedRemoteHost(t *Tab, hostID provider.HostID) {
	if t == nil || hostID == "" || hostID == provider.LocalHostID || a.eng == nil {
		return
	}
	if t.remoteRetryTimer != nil {
		t.remoteRetryTimer.Stop()
		t.remoteRetryTimer = nil
	}
	a.markWindowInteracted()
	// Use the regular directory load so headless and windowed callers both apply
	// the result; loadDirAsync drops its outcome outside a live window.
	a.loadDirInternal(t, hostID, t.Dir, "")
}

// remoteHostIsMobileShare reports whether hostID is an Android/iOS share host.
// Those hosts only serve files while the phone keeps sharing running, so an
// offline fallback needs to explain that instead of asking about Sonar being open.
func (a *App) remoteHostIsMobileShare(hostID provider.HostID) bool {
	if a.eng == nil || a.eng.Registry == nil {
		return false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return false
	}
	return p.Capabilities().AndroidShare
}

func (a *App) hostInfoByID(hostID provider.HostID) (provider.HostInfo, bool) {
	if a.eng == nil || a.eng.Registry == nil {
		return provider.HostInfo{}, false
	}
	for _, host := range a.eng.Registry.Hosts() {
		if host.ID == hostID {
			return host, true
		}
	}
	return provider.HostInfo{}, false
}

func (a *App) viewRemoteHostFallback(c *ui.Context, t *Tab) {
	if t == nil || t.RemoteUnavailable == "" {
		return
	}
	p := a.palette
	host, hasHost := a.hostInfoByID(t.HostID)
	name := string(t.HostID)
	kind := ""
	var path provider.ConnectionPath
	if hasHost {
		name = a.hostDisplayName(host)
		kind = host.Kind
		path = host.Path
	}
	if strings.TrimSpace(name) == "" {
		name = a.t("settings.connect_device_fallback")
	}
	unauthorized := t.RemoteUnavailable == remoteUnavailableUnauthorized
	keyUnknown := t.RemoteUnavailable == remoteUnavailableUnknownKey
	keyMismatch := t.RemoteUnavailable == remoteUnavailableMismatchedKey
	titleKey := "remote_offline.title"
	descKey := "remote_offline.desc"
	if unauthorized {
		titleKey = "remote_offline.denied_title"
		descKey = "remote_offline.denied_desc"
	} else if keyUnknown {
		titleKey = "remote_offline.key_unknown_title"
		descKey = "remote_offline.key_unknown_desc"
	} else if keyMismatch {
		titleKey = "remote_offline.key_changed_title"
		descKey = "remote_offline.key_changed_desc"
	} else if a.remoteHostIsMobileShare(t.HostID) {
		descKey = "remote_offline.desc_mobile"
	} else if path.Mode == provider.ConnectionPathLAN {
		descKey = "remote_offline.desc_lan"
	}
	icon := theme.IconDeviceOffline
	if unauthorized {
		icon = theme.IconLock
	} else if keyMismatch {
		icon = theme.IconWarning
	} else if keyUnknown {
		icon = theme.IconKey
	}

	ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Column(c).Key("remote-offline-fallback:"+string(t.HostID)).FillWidth().MaxWidth(460).
			Padding(34, 30, 30, 30).Gap(14).AlignItems(ui.Center).Radius(16).
			Background(p.BgElevated).Border(1, p.BorderSubtle).Children(func() {
			ui.Box(c).Size(68, 68).Radius(20).Background(p.BgCanvas).
				Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icon).Size(30, 30).TextColor(p.TextMuted)
			})

			ui.Column(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.tf(titleKey, name)).FontSize(17).FontWeight(600).
					TextColor(p.TextPrimary).TextAlign(ui.Center)
				ui.Text(c, a.t(descKey)).FontSize(12.5).TextColor(p.TextSecondary).
					TextAlign(ui.Center).MaxWidth(360)
			})

			if kind != "" || path.Mode != "" {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					if kind != "" {
						a.viewDeviceKindBadge(c, kind, "")
					}
					if path.Mode != "" {
						a.viewConnectionPathBadge(c, path)
					}
				})
			}

			if !unauthorized && !keyUnknown && !keyMismatch {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Box(c).Size(5, 5).Radius(99).Background(p.TextMuted)
					ui.Text(c, a.t("remote_offline.auto_retry")).FontSize(11).TextColor(p.TextMuted).TextAlign(ui.Center)
				})
			}
			if keyMismatch {
				ui.Text(c, a.t("remote_offline.key_changed_hint")).FontSize(11.5).
					TextColor(p.AccentDanger).TextAlign(ui.Center).MaxWidth(380)
			}

			ui.Row(c).Margin(4, 0, 0, 0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				retryLabel := a.t("remote_offline.retry")
				retry := ui.Row(c.Key("remote-offline-retry")).Height(36).PaddingX(16).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(8).Background(p.TechBlue).
					Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(retryLabel)
				if retry.Hovered() {
					retry.Background(p.TechBlueHover)
				}
				retry.Children(func() {
					ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
					ui.Text(c, retryLabel).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).SingleLine()
				})
				if retry.Clicked() {
					a.retryRemoteHostTab(t)
				}

				localLabel := a.t("remote_offline.back_local")
				local := ui.Row(c.Key("remote-offline-local")).Height(36).PaddingX(14).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(8).Background(p.BgActive).
					Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(localLabel)
				if local.Hovered() {
					local.Background(p.BgHover).Border(1, p.BorderStrong)
				}
				local.Children(func() {
					ui.Icon(c, theme.IconHome).Size(13, 13).TextColor(p.TextSecondary)
					ui.Text(c, localLabel).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
				if local.Clicked() {
					a.navigateTo(t, provider.LocalHostID, cleanPathForHost(provider.LocalHostID, a.homeDir), "")
				}

				manageLabel := a.t("remote_offline.manage")
				manage := ui.Row(c.Key("remote-offline-devices")).Height(36).PaddingX(14).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(8).Background(p.BgActive).
					Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(manageLabel)
				if manage.Hovered() {
					manage.Background(p.BgHover).Border(1, p.BorderStrong)
				}
				manage.Children(func() {
					ui.Icon(c, theme.IconSettings).Size(13, 13).TextColor(p.TextSecondary)
					ui.Text(c, manageLabel).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
				if manage.Clicked() {
					a.OpenSettingsModal(SettingsTabDevices)
				}
			})
		})
	})
}

func (a *App) viewMultiColumnRemoteOffline(c *ui.Context, t *Tab, col *PreviewColumn, topOffset float32) {
	if col == nil || col.Unavailable == "" {
		return
	}
	p := a.palette
	name := string(col.HostID)
	host, hasHost := a.hostInfoByID(col.HostID)
	if hasHost {
		name = a.hostDisplayName(host)
	}
	titleKey := "remote_offline.title"
	if col.Unavailable == remoteUnavailableUnauthorized {
		titleKey = "remote_offline.denied_title"
	}
	icon := theme.IconDeviceOffline
	if col.Unavailable == remoteUnavailableUnauthorized {
		icon = theme.IconLock
	}
	ui.Column(c).Fill().Padding(topOffset+16, 14, 16, 14).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Size(40, 40).Radius(12).Background(p.BgCanvas).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(19, 19).TextColor(p.TextMuted)
		})
		ui.Text(c, a.tf(titleKey, name)).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
		ui.Text(c, a.t("remote_offline.short_desc")).FontSize(11).TextColor(p.TextMuted).TextAlign(ui.Center)
		retryLabel := a.t("remote_offline.retry")
		retry := ui.Row(c.Key("mcol-remote-retry:"+string(col.HostID))).Height(28).PaddingX(12).Gap(5).
			AlignItems(ui.Center).Justify(ui.Center).Radius(7).Background(p.BgActive).
			Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(retryLabel)
		if retry.Hovered() {
			retry.Background(p.BgHover).Border(1, p.BorderStrong)
		}
		retry.Children(func() {
			ui.Icon(c, theme.IconRefresh).Size(11, 11).TextColor(p.TextSecondary)
			ui.Text(c, retryLabel).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
		})
		if retry.Clicked() {
			a.startColumnLoad(t, col, false)
		}
	})
}

package mainwin

import (
	"context"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	connectTabLink   = "link"
	connectTabPaired = "paired"
)

func (a *App) normalizeConnectTab() string {
	if a.connectTab == connectTabPaired {
		return connectTabPaired
	}
	return connectTabLink
}

func (a *App) refreshSettingsConnect() {
	if a.eng != nil {
		a.connectStatus = a.eng.ConnectStatus()
		a.connectPeers = sortConnectPeers(a.eng.ListConnectPeers())
		a.connectPeerActivities = a.eng.ConnectPeerActivities()
	}
	if a.connectStatus.InviteURL == "" {
		a.connectQR = nil
		a.connectQRURL = ""
		return
	}
	if a.connectQRURL == a.connectStatus.InviteURL && a.connectQR != nil {
		return
	}
	png, err := qrcode.Encode(a.connectStatus.InviteURL, qrcode.Medium, 360)
	if err != nil {
		a.connectQR = nil
		a.connectQRURL = ""
		return
	}
	bitmap, err := ui.DecodeBitmap(png)
	if err != nil {
		a.connectQR = nil
		a.connectQRURL = ""
		return
	}
	a.connectQR = bitmap
	a.connectQRURL = a.connectStatus.InviteURL
}

func sortConnectPeers(peers []daemon.PeerRecord) []daemon.PeerRecord {
	out := append([]daemon.PeerRecord(nil), peers...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PairedAt != out[j].PairedAt {
			return out[i].PairedAt > out[j].PairedAt
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Fingerprint < out[j].Fingerprint
	})
	return out
}

func (a *App) requestEnableConnect() {
	if a.connectBusy {
		return
	}
	a.confirmThen(&confirmRequest{
		title:        a.t("settings.connect_enable_confirm_title"),
		message:      a.t("settings.connect_enable_confirm_message"),
		action:       a.t("settings.connect_confirm"),
		cancel:       a.t("dialog.cancel"),
		illustration: a.viewConnectEncryptedDiagram,
	}, func(confirmed bool) {
		if confirmed {
			a.applyConnectSettings(true)
		}
	})
}

func (a *App) applyConnectSettings(enable bool) {
	if a.connectBusy {
		return
	}
	a.connectErr = ""
	if a.applyConnectSettingsFn != nil {
		a.applyConnectSettingsFn(enable)
		return
	}
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	a.eng.Config.Connect.Enabled = enable
	a.saveConfigAsync()
	a.connectBusy = true
	a.statusNote = ""
	a.refreshSettingsConnect()
	if a.win != nil {
		a.win.Invalidate()
	}

	go func() {
		if enable {
			secret := strings.TrimSpace(os.Getenv("SONAR_CONNECT_HOST_SECRET"))
			if secret == "" {
				if stored, keyErr := engine.LoadConnectHostSecret(); keyErr == nil {
					secret = stored
				}
			}
			relayURL := a.eng.Config.Connect.EffectiveRelayURL()
			_ = a.eng.StartConnectHost(context.Background(), relayURL, secret, "127.0.0.1:0")
		} else {
			a.eng.StopConnectHost()
		}
		finish := func() {
			a.connectBusy = false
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

func (a *App) retryConnect() {
	if a.connectBusy {
		return
	}
	if a.connectStatus.State == connectivity.HostOnline {
		a.createConnectInvite()
		return
	}
	if a.eng != nil {
		if err := a.eng.RetryConnectHost(); err == nil {
			return
		}
	}
	a.applyConnectSettings(true)
}

func (a *App) createConnectInvite() {
	if a.eng == nil {
		return
	}
	a.runConnectAction("settings.connect_invite_failed", func(ctx context.Context) error {
		_, err := a.eng.CreateConnectInvite(ctx)
		return err
	})
}

func (a *App) requestResetConnect() {
	if a.connectBusy {
		return
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("settings.connect_reset_action"),
		message:     a.t("settings.connect_reset_confirm"),
		detail:      a.t("settings.connect_reset_detail"),
		action:      a.t("settings.connect_reset_action"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			a.resetConnectRoom()
		}
	})
}

func (a *App) resetConnectRoom() {
	if a.eng == nil {
		return
	}
	a.runConnectAction("settings.connect_reset_failed", func(ctx context.Context) error {
		return a.eng.ResetConnectHost(ctx)
	})
}

func (a *App) revokeConnectPeer(fingerprint, name string) {
	if a.connectBusy {
		return
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("settings.connect_disconnect"),
		message:     a.tf("settings.connect_disconnect_confirm", name),
		detail:      a.t("settings.connect_disconnect_detail"),
		action:      a.t("settings.connect_disconnect"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if !confirmed || a.eng == nil {
			return
		}
		a.runConnectAction("settings.connect_disconnect_failed", func(ctx context.Context) error {
			return a.eng.RevokeConnectPeer(ctx, fingerprint)
		})
	})
}

func (a *App) runConnectAction(failureKey string, action func(context.Context) error) {
	if a.connectBusy {
		return
	}
	a.connectBusy = true
	a.connectErr = ""
	if a.win != nil {
		a.win.Invalidate()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := action(ctx)
		finish := func() {
			a.connectBusy = false
			if err != nil {
				a.connectErr = a.t(failureKey)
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

func shortFingerprint(fingerprint string) string {
	fingerprint = strings.TrimSpace(fingerprint)
	if len(fingerprint) <= 20 {
		return fingerprint
	}
	return fingerprint[:10] + "…" + fingerprint[len(fingerprint)-8:]
}

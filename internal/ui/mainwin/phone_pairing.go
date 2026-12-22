package mainwin

import (
	"context"
	"errors"
	"strings"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

func (a *App) cancelPhonePairing() {
	if a.pairingCancel != nil {
		a.pairingCancel()
		a.pairingCancel = nil
	}
	a.pairingSession = nil
	a.pairingQR = nil
	a.pairingQRURL = ""
	a.pairingState = ""
	a.pairingErr = ""
}

func (a *App) startPhonePairing() {
	if a.addHostBusy || a.pairingState == "creating" || a.eng == nil {
		return
	}
	a.cancelPhonePairing()
	ctx, cancel := context.WithCancel(context.Background())
	a.pairingCancel = cancel
	a.pairingState = "creating"
	a.pairingErr = ""
	if a.win != nil {
		a.win.Invalidate()
	}
	update := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
		} else {
			fn()
		}
	}
	current := func() bool {
		// The cancel func is replaced on every new session; a stale goroutine
		// must never overwrite the state of a newer or closed session.
		return ctx.Err() == nil && a.pairingCancel != nil && a.pairingState != ""
	}
	go func() {
		session, err := a.eng.CreateConnectPairing(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			update(func() {
				if !current() {
					return
				}
				a.pairingState = "error"
				a.pairingErr = err.Error()
			})
			return
		}
		png, err := qrcode.Encode(session.QRURL(), qrcode.Medium, 360)
		var bitmap *ui.Bitmap
		if err == nil {
			bitmap, err = ui.DecodeBitmap(png)
		}
		update(func() {
			if !current() {
				return
			}
			a.pairingSession = session
			a.pairingQR = bitmap
			a.pairingQRURL = session.QRURL()
			if err != nil {
				a.pairingState = "error"
				a.pairingErr = err.Error()
				return
			}
			a.pairingState = "waiting"
		})
		if err != nil {
			return
		}
		result, err := session.Wait(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			update(func() {
				if !current() {
					return
				}
				a.pairingQR = nil
				if errors.Is(err, connectivity.ErrPairingExpired) {
					a.pairingState = "expired"
					return
				}
				a.pairingState = "error"
				a.pairingErr = err.Error()
			})
			return
		}
		update(func() {
			if !current() {
				return
			}
			a.pairingState = "connecting"
			a.addHostBusy = true
		})
		dp, addErr := a.eng.AddConnectHost(ctx, result.InviteURL)
		update(func() {
			if ctx.Err() != nil && addErr != nil {
				return
			}
			a.addHostBusy = false
			a.pairingCancel = nil
			if addErr != nil {
				a.pairingState = "error"
				a.pairingErr = addErr.Error()
				return
			}
			a.pairingState = ""
			a.pairingSession = nil
			a.pairingQR = nil
			a.pairingQRURL = ""
			a.statusNote = a.tf("note.connected_host", dp.DisplayName(), dp.HostID())
			a.completeHostAdd(dp.HostID(), dp.HomeDir())
		})
	}()
}

func (a *App) viewPhonePairingPanel(c *ui.Context) {
	if a.addHostMode == "edit" || a.pairingState == "" {
		return
	}
	p := a.palette
	ui.Column(c).FillWidth().Padding(10, 12).Radius(8).
		Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(8).AlignItems(ui.Center).Children(func() {
		switch a.pairingState {
		case "creating":
			ui.Text(c, a.t("remote.pair_creating")).FontSize(11.5).TextColor(p.TextMuted).TextAlign(ui.Center)
		case "waiting", "connecting":
			if a.pairingQR != nil {
				ui.Box(c).Key("phone-pair-qr").Size(178, 178).Radius(12).
					Background(ui.RGBA(255, 255, 255, 255)).Padding(10).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Image(c, a.pairingQR).Fill().Fit(ui.Contain)
				})
			}
			ui.Text(c, a.t("remote.pair_title")).FontSize(12.5).FontWeight(500).
				TextColor(p.TextPrimary).TextAlign(ui.Center)
			ui.Text(c, a.t("remote.pair_hint")).FontSize(10.5).TextColor(p.TextMuted).TextAlign(ui.Center)
			status := a.t("remote.pair_waiting")
			if a.pairingState == "connecting" {
				status = a.t("remote.pair_connecting")
			}
			ui.Text(c, status).FontSize(11).TextColor(p.TextSecondary).TextAlign(ui.Center)
		default:
			title := a.t("remote.pair_expired")
			hint := a.t("remote.pair_expired_hint")
			if a.pairingState == "error" {
				title = a.t("remote.pair_failed")
				hint = strings.TrimSpace(a.pairingErr)
				if hint == "" {
					hint = a.t("remote.pair_expired_hint")
				}
			}
			ui.Text(c, title).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).TextAlign(ui.Center)
			ui.Text(c, hint).FontSize(10.5).TextColor(p.TextMuted).TextAlign(ui.Center)
			label := a.t("remote.pair_regenerate")
			btn := ui.Box(c.Key("phone-pair-regenerate")).Padding(6, 12).Radius(7).
				Background(p.BgActive).Border(1, p.BorderDefault).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label).Disabled(a.addHostBusy)
			if btn.Hovered() && !a.addHostBusy {
				btn.Border(1, p.BorderStrong)
			}
			btn.Children(func() {
				ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary)
			})
			if btn.Clicked() && !a.addHostBusy {
				a.startPhonePairing()
			}
		}
	})
}

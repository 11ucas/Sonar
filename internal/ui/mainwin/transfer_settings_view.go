package mainwin

import (
	"github.com/egoist/mygo/ui"
)

// viewTransferSettingsCard renders global transfer throttling and checksum behavior controls.
func (a *App) viewTransferSettingsCard(c *ui.Context) {
	p := a.palette
	ui.Column(c.Key("transfer-settings-card")).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		// Global bandwidth limit row.
		ui.Row(c).FillWidth().Padding(12, 14).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("transfer.settings_bandwidth")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("transfer.settings_bandwidth_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			inputBox := ui.Row(c).Width(110).Height(30).Padding(0, 9).AlignItems(ui.Center).
				Radius(6).Background(p.BgActive).Border(1, p.BorderDefault)
			a.highlightFocusedInputFrame(inputBox)
			inputBox.Children(func() {
				inp := a.styledTextInput(c.Key("transfer-bandwidth-input"), &a.transferBandwidthInput).
					Placeholder(a.t("transfer.settings_bandwidth_ph")).
					Label(a.t("transfer.settings_bandwidth_lbl")).
					FontSize(12)
				inp.OnSubmit(func() {
					a.applyTransferBandwidthInput()
				})
			})
			ui.Text(c, a.t("transfer.settings_bandwidth_unit")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			applyBtn := a.glassButton(c, "transfer:apply-bandwidth", a.t("transfer.settings_apply"), glassControlNeutral, nil, true)
			if applyBtn.Clicked() {
				a.applyTransferBandwidthInput()
			}
		})
		if a.transferBandwidthErr != "" {
			ui.Row(c).FillWidth().Padding(0, 14, 10, 14).Children(func() {
				ui.Text(c, a.transferBandwidthErr).FontSize(11).TextColor(p.AccentDanger)
			})
		}

		ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

		// Post-transfer checksum verification row.
		verify := a.TransferVerifyChecksum()
		ui.Row(c).FillWidth().Padding(12, 14).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("transfer.settings_verify")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("transfer.settings_verify_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			if next, changed := a.viewSwitch(c, "switch:transfer-verify-checksum", a.t("transfer.settings_verify"), verify); changed {
				a.SetTransferVerifyChecksum(next)
			}
		})
	})
}

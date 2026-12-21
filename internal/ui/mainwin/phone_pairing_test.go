package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestAddConnectHostOffersPhonePairingQR(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModalFromSettings()
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleButton, app.t("remote.scan_phone"))
	if !ok {
		t.Fatalf("expected Scan with phone action on the Sonar Connect form")
	}
	if info.Bounds.W < 40 || info.Bounds.H < 12 {
		t.Fatalf("scan action has an unusable hit target: %+v", info.Bounds)
	}
	if app.pairingState != "" {
		t.Fatal("pairing must not start before the user clicks the scan action")
	}
}

func TestPhonePairingPanelStates(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModalFromSettings()
	app.pairingState = "waiting"
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	if !tt.HasText(app.t("remote.pair_title")) || !tt.HasText(app.t("remote.pair_hint")) || !tt.HasText(app.t("remote.pair_waiting")) {
		t.Fatal("expected phone pairing QR guidance while waiting")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("remote.scan_phone_again")); !ok {
		t.Fatal("expected Regenerate action while a pairing session is active")
	}

	app.pairingState = "expired"
	tt.Frame()
	if !tt.HasText(app.t("remote.pair_expired")) || !tt.HasText(app.t("remote.pair_expired_hint")) {
		t.Fatal("expected expired state copy")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("remote.pair_regenerate")); !ok {
		t.Fatal("expected Regenerate QR code button after expiry")
	}

	app.pairingState = "error"
	app.pairingErr = "relay unavailable"
	tt.Frame()
	if !tt.HasText(app.t("remote.pair_failed")) || !tt.HasText("relay unavailable") {
		t.Fatal("expected pairing error details")
	}

	app.closeHostModal()
	if app.pairingState != "" || app.pairingQR != nil || app.pairingSession != nil {
		t.Fatal("closing the modal must clear pairing state")
	}
}

func TestQRCodeIconIsMyGoCompatible(t *testing.T) {
	if unsup := theme.IconQRCode.Unsupported(); len(unsup) > 0 {
		t.Fatalf("IconQRCode uses unsupported SVG features: %v", unsup)
	}
}

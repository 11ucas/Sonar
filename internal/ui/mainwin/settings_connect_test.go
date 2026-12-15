package mainwin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

func TestSettingsConnectTabShowsOffStateAndRelayControls(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.OpenSettingsModal(SettingsTabConnect)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, text := range []string{
		app.t("settings.cat_connect"),
		app.t("settings.connect_enable"),
		app.t("settings.connect_relay_default_hint"),
		app.t("settings.connect_state_off"),
		app.t("settings.connect_off_hint"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected Sonar Connect settings to show %q", text)
		}
	}
	if app.settingsTab != SettingsTabConnect || !app.connectDraftsLoaded {
		t.Fatalf("expected the Connect tab and loaded drafts, tab=%q loaded=%v", app.settingsTab, app.connectDraftsLoaded)
	}
	if app.connectRelayDraft != "" {
		t.Fatalf("expected the built-in relay to stay implicit, got %q", app.connectRelayDraft)
	}
	if tt.HasText(config.DefaultConnectRelayURL) {
		t.Fatal("default relay URL must not be shown in settings")
	}
}

func TestSettingsConnectAdvancedShowsCustomRelayOverride(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.connectAdvanced = true
	app.OpenSettingsModal(SettingsTabConnect)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, text := range []string{
		app.t("settings.connect_relay_url"),
		app.t("settings.connect_relay_override_hint"),
		app.t("settings.connect_host_secret"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected advanced Connect settings to show %q", text)
		}
	}
	if app.connectRelayDraft != "" {
		t.Fatalf("expected an empty custom relay draft, got %q", app.connectRelayDraft)
	}
	if tt.HasText(config.DefaultConnectRelayURL) {
		t.Fatal("default relay URL must not be shown in advanced settings")
	}
}

func TestSettingsConnectInviteQRPeerListAndCountdown(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectDraftsLoaded = true
	expires := time.Now().Add(5 * time.Minute)
	inviteURL, err := connectivity.BuildInvite(
		"https://relay.example.com",
		"AbCdEfGhIjKlMnOp",
		"invite-secret",
		strings.Repeat("a", 64),
		expires,
	)
	if err != nil {
		t.Fatal(err)
	}
	app.connectStatus = engine.ConnectStatus{
		Enabled:         true,
		State:           connectivity.HostOnline,
		RelayURL:        "https://relay.example.com",
		RoomID:          "AbCdEfGhIjKlMnOp",
		InviteURL:       inviteURL,
		InviteExpiresAt: expires,
	}
	app.connectPeers = []daemon.PeerRecord{{
		Fingerprint: strings.Repeat("b", 64),
		Name:        "Alice laptop",
		PairedAt:    time.Now().Add(-time.Hour).Unix(),
		TokenHash:   strings.Repeat("c", 64),
	}}
	png, err := qrcode.Encode(inviteURL, qrcode.Medium, 320)
	if err != nil {
		t.Fatal(err)
	}
	app.connectQR, err = ui.DecodeBitmap(png)
	if err != nil {
		t.Fatal(err)
	}
	app.connectQRURL = inviteURL
	app.connectInviteExpiry = expires
	t.Cleanup(func() {
		if app.connectInviteTimer != nil {
			app.connectInviteTimer.Stop()
		}
	})

	tt := ui.NewTester(func(c *ui.Context) { app.viewSettingsConnect(c) }, 1000, 1000)
	tt.Frame()
	for _, text := range []string{
		app.t("settings.connect_state_online"),
		app.t("settings.connect_scan_hint"),
		app.t("settings.connect_copy_url"),
		app.t("settings.connect_new_invite"),
		"Alice laptop",
		app.tf("settings.connect_paired_at", time.Now().Add(-time.Hour).Format("2006-01-02")),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected invite/peer UI to show %q", text)
		}
	}
	if !tt.HasText(inviteURL) {
		t.Fatal("expected the complete invitation URL")
	}
	if !tt.HasText("Expires in") || !tt.HasText("single use") {
		t.Fatal("expected the invitation countdown")
	}
	if app.connectQR == nil {
		t.Fatal("expected a rendered invitation QR code")
	}
}

func TestSettingsConnectInviteContentStaysInsideNarrowView(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectDraftsLoaded = true

	expires := time.Now().Add(7 * time.Minute)
	inviteURL, err := connectivity.BuildInvite(
		"https://relay.example.com",
		"AbCdEfGhIjKlMnOp",
		"invite-secret",
		strings.Repeat("a", 64),
		expires,
	)
	if err != nil {
		t.Fatal(err)
	}
	app.connectStatus = engine.ConnectStatus{
		Enabled:         true,
		State:           connectivity.HostOnline,
		RelayURL:        "https://relay.example.com",
		RoomID:          "AbCdEfGhIjKlMnOp",
		InviteURL:       inviteURL,
		InviteExpiresAt: expires,
	}
	qrPNG, err := qrcode.Encode(inviteURL, qrcode.Medium, 320)
	if err != nil {
		t.Fatal(err)
	}
	app.connectQR, err = ui.DecodeBitmap(qrPNG)
	if err != nil {
		t.Fatal(err)
	}

	const width = 560
	tt := ui.NewTester(func(c *ui.Context) { app.viewSettingsConnect(c) }, width, 900)
	tt.Frame()

	for _, text := range []string{
		app.t("settings.connect_scan_hint"),
		inviteURL,
	} {
		rect, ok := tt.Find(text)
		if !ok {
			t.Fatalf("expected %q to render", text)
		}
		if rect.X+rect.W > width-28 {
			t.Fatalf("%q overflows the card: x=%.1f width=%.1f right=%.1f", text, rect.X, rect.W, rect.X+rect.W)
		}
	}
	clickRoleButton(t, tt, app.t("settings.connect_copy_url"))
	if got := tt.Clipboard(); got != inviteURL {
		t.Fatalf("Copy URL wrote %q, want the complete invitation URL", got)
	}
}

func TestSettingsConnectErrorCanBeReset(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectDraftsLoaded = true
	app.connectStatus = engine.ConnectStatus{
		Enabled:    true,
		State:      connectivity.HostError,
		RelayURL:   "https://relay.example.com",
		RoomID:     "AbCdEfGhIjKlMnOp",
		Error:      "relay HTTP 401: unauthorized",
		NeedsReset: true,
	}
	tt := ui.NewTester(func(c *ui.Context) { app.viewSettingsConnect(c) }, 1000, 800)
	tt.Frame()
	if !tt.HasText(app.t("settings.connect_state_error")) ||
		!tt.HasText("relay HTTP 401: unauthorized") {
		t.Fatal("expected the relay error state and detail")
	}
	if countRoleButtons(tt, app.t("settings.connect_reset_room")) != 1 {
		t.Fatal("expected a Reset Room action")
	}
}

func TestSettingsConnectAlreadyRunningShowsLocalizedMessageOnce(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectDraftsLoaded = true
	app.connectStatus = engine.ConnectStatus{
		Enabled: true,
		State:   connectivity.HostError,
		Error:   connectivity.ErrHostAlreadyRunning.Error(),
	}
	app.connectErr = connectivity.ErrHostAlreadyRunning.Error()

	tt := ui.NewTester(func(c *ui.Context) { app.viewSettingsConnect(c) }, 1000, 800)
	tt.Frame()

	want := app.t("settings.connect_already_running")
	if !tt.HasText(want) {
		t.Fatalf("expected localized already-running message %q", want)
	}
	if tt.HasText(connectivity.ErrHostAlreadyRunning.Error()) {
		t.Fatal("expected raw ErrHostAlreadyRunning text not to be duplicated")
	}
}

func hasAccessTooltip(tt *ui.Tester, desc string) bool {
	for _, info := range tt.AccessAll() {
		if info.Description == desc {
			return true
		}
	}
	return false
}

func TestAddConnectHostModalIsURLOnly(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModalFromSettings()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.t("remote.connect_url")) || !hasAccessTooltip(tt, app.t("remote.connect_hint")) {
		t.Fatal("expected URL-only Sonar Connect add form with tooltip explanation")
	}
	if tt.HasText(app.t("remote.connect_hint")) {
		t.Fatal("connect hint should live in tooltip rather than inline copy")
	}
	if tt.HasText(app.t("remote.display_name")) || tt.HasText(app.t("remote.pairing_code")) {
		t.Fatal("new Connect hosts must not ask for a display name or pairing code")
	}
	if !tt.HasText(app.t("remote.connect")) {
		t.Fatal("expected the Connect action")
	}
}

func TestConnectHostEditAllowsRenameButLegacyDaemonKeepsEndpointEditor(t *testing.T) {
	t.Run("relay", func(t *testing.T) {
		app, eng, _ := newSettingsDevicesTestApp(t)
		const hostID = "relay-edit-host"
		cfg := remote.DaemonConfig{
			HostID:      hostID,
			Name:        "relay-name",
			Transport:   connectivity.TransportRelay,
			Endpoint:    "https://relay.example.com/c/AbCdEfGhIjKlMnOp",
			Fingerprint: strings.Repeat("a", 64),
			RelayURL:    "https://relay.example.com",
			RoomID:      "AbCdEfGhIjKlMnOp",
		}
		raw, _ := json.Marshal(cfg)
		if err := eng.Store.UpsertHost(context.Background(), store.HostRecord{
			ID:          hostID,
			Name:        cfg.Name,
			Kind:        "daemon",
			Endpoint:    cfg.Endpoint,
			Fingerprint: cfg.Fingerprint,
			ConfigJSON:  string(raw),
		}); err != nil {
			t.Fatal(err)
		}
		app.openEditHostModal(hostID)
		tt := ui.NewTester(app.View, 1280, 800)
		tt.Frame()
		if !app.addHostIsRelay || app.addHostEndpoint != cfg.Endpoint {
			t.Fatalf("unexpected relay prefill: relay=%v endpoint=%q", app.addHostIsRelay, app.addHostEndpoint)
		}
		if !tt.HasText(app.t("remote.display_name")) || !hasAccessTooltip(tt, app.t("remote.connect_edit_hint")) ||
			!tt.HasText(cfg.Endpoint) {
			t.Fatal("expected rename-only relay edit with fixed URL and tooltip")
		}
	})

	t.Run("legacy-direct", func(t *testing.T) {
		app, eng, _ := newSettingsDevicesTestApp(t)
		const hostID = "direct-edit-host"
		cfg := remote.DaemonConfig{
			HostID:      hostID,
			Name:        "direct-name",
			Endpoint:    "127.0.0.1:9842",
			Fingerprint: strings.Repeat("b", 64),
		}
		raw, _ := json.Marshal(cfg)
		if err := eng.Store.UpsertHost(context.Background(), store.HostRecord{
			ID:          hostID,
			Name:        cfg.Name,
			Kind:        "daemon",
			Endpoint:    cfg.Endpoint,
			Fingerprint: cfg.Fingerprint,
			ConfigJSON:  string(raw),
		}); err != nil {
			t.Fatal(err)
		}
		app.openEditHostModal(hostID)
		tt := ui.NewTester(app.View, 1280, 800)
		tt.Frame()
		if app.addHostIsRelay || app.addHostEndpoint != cfg.Endpoint {
			t.Fatalf("unexpected legacy prefill: relay=%v endpoint=%q", app.addHostIsRelay, app.addHostEndpoint)
		}
		if !tt.HasText(app.t("remote.endpoint")) || !hasAccessTooltip(tt, app.t("remote.daemon_edit_hint")) {
			t.Fatal("expected legacy direct daemon endpoint editing with tooltip")
		}
	})
}

package mainwin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func connectTestView(app *App, withConfirm bool) func(*ui.Context) {
	return func(c *ui.Context) {
		app.viewSettingsConnect(c)
		if withConfirm {
			app.viewConfirmModal(c)
		}
	}
}

func connectTestInvite(t *testing.T) string {
	t.Helper()
	inviteURL, err := connectivity.BuildInvite(
		"https://relay.example.com",
		"AbCdEfGhIjKlMnOp",
		"invite-secret",
		strings.Repeat("a", 64),
	)
	if err != nil {
		t.Fatal(err)
	}
	return inviteURL
}

func TestSettingsConnectOffStateShowsOnboardingAndConfirm(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.OpenSettingsModal(SettingsTabConnect)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, text := range []string{
		app.t("settings.cat_connect"),
		app.t("settings.connect_slogan"),
		app.t("settings.connect_enable"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected Sonar Connect onboarding to show %q", text)
		}
	}
	for _, hidden := range []string{"Custom Relay URL", "Deployment Password", "Advanced", "Reset Room", "Save & Reconnect"} {
		if tt.HasText(hidden) {
			t.Fatalf("did not expect advanced settings text %q", hidden)
		}
	}
	if countRoleButtons(tt, app.t("settings.connect_tab_link")) != 0 ||
		countRoleButtons(tt, app.t("settings.connect_tab_paired")) != 0 {
		t.Fatal("disabled onboarding page must not show enabled tabs")
	}

	var applied []bool
	app.applyConnectSettingsFn = func(enable bool) { applied = append(applied, enable) }

	clickRoleButton(t, tt, app.t("settings.connect_enable"))
	req := app.currentConfirm()
	if req == nil {
		t.Fatal("expected enabling Sonar Connect to ask for confirmation")
	}
	if req.title != app.t("settings.connect_enable_confirm_title") ||
		req.message != app.t("settings.connect_enable_confirm_message") ||
		req.action != app.t("settings.connect_confirm") ||
		req.cancel != app.t("dialog.cancel") {
		t.Fatalf("unexpected enable confirmation: %+v", req)
	}
	for _, text := range []string{
		app.t("settings.connect_enable_confirm_message"),
		app.t("settings.connect_confirm"),
		app.t("dialog.cancel"),
		app.t("settings.connect_diagram_device_a"),
		app.t("settings.connect_diagram_device_b"),
		app.t("settings.connect_diagram_service"),
		app.t("settings.connect_diagram_encrypted"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected the enable confirmation dialog to render %q", text)
		}
	}
	clickRoleButton(t, tt, app.t("dialog.cancel"))
	if app.currentConfirm() != nil {
		t.Fatal("expected cancel to close the confirmation")
	}
	if len(applied) != 0 {
		t.Fatal("cancel must not enable Sonar Connect")
	}

	clickRoleButton(t, tt, app.t("settings.connect_enable"))
	clickRoleButton(t, tt, app.t("settings.connect_confirm"))
	if len(applied) != 1 || !applied[0] {
		t.Fatalf("expected confirm to enable Sonar Connect once, got %v", applied)
	}
}

func TestSettingsConnectLinkTabShowsTabsPersistentInviteAndActions(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	inviteURL := connectTestInvite(t)
	app.connectStatus = engine.ConnectStatus{
		Enabled:   true,
		State:     connectivity.HostOnline,
		RelayURL:  "https://relay.example.com",
		RoomID:    "AbCdEfGhIjKlMnOp",
		InviteURL: inviteURL,
	}
	tt := ui.NewTester(connectTestView(app, false), 600, 500)
	tt.Frame()

	for _, text := range []string{
		app.t("settings.connect_tab_link"),
		app.t("settings.connect_tab_paired"),
		inviteURL,
		app.t("settings.connect_link_hint"),
		app.t("settings.connect_copy_url"),
		app.t("settings.connect_new_invite"),
		app.t("settings.connect_close"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected enabled Connect tab to show %q", text)
		}
	}
	if app.connectQR == nil {
		t.Fatal("expected a rendered invitation QR code")
	}
	for _, hidden := range []string{"Expires in", "single use", "10m", "Advanced", "Custom Relay URL"} {
		if tt.HasText(hidden) {
			t.Fatalf("did not expect old invite or advanced text %q", hidden)
		}
	}

	clickRoleButton(t, tt, app.t("settings.connect_copy_url"))
	if got := tt.Clipboard(); got != inviteURL {
		t.Fatalf("Copy Link wrote %q, want the complete invitation URL", got)
	}

	var applied []bool
	app.applyConnectSettingsFn = func(enable bool) { applied = append(applied, enable) }
	clickRoleButton(t, tt, app.t("settings.connect_close"))
	if len(applied) != 1 || applied[0] {
		t.Fatalf("expected close to disable Sonar Connect, got %v", applied)
	}

	clickAccessRole(t, tt, ui.RoleRadio, app.t("settings.connect_tab_paired"))
	if app.connectTab != connectTabPaired {
		t.Fatalf("expected Paired tab selection, got %q", app.connectTab)
	}
	if !tt.HasText(app.t("settings.connect_no_peers_title")) {
		t.Fatal("expected the empty paired state")
	}
}

func TestSettingsConnectInviteContentStaysInsideNarrowView(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	inviteURL := connectTestInvite(t)
	app.connectStatus = engine.ConnectStatus{
		Enabled:   true,
		State:     connectivity.HostOnline,
		RelayURL:  "https://relay.example.com",
		RoomID:    "AbCdEfGhIjKlMnOp",
		InviteURL: inviteURL,
	}
	app.connectTab = connectTabLink

	const width = 560
	tt := ui.NewTester(func(c *ui.Context) { app.viewSettingsConnect(c) }, width, 900)
	tt.Frame()
	rect, ok := tt.Find(inviteURL)
	if !ok {
		t.Fatal("expected the invitation URL to render")
	}
	if rect.X+rect.W > width-20 {
		t.Fatalf("invitation URL overflows the card: x=%.1f width=%.1f right=%.1f", rect.X, rect.W, rect.X+rect.W)
	}
}

func TestSettingsConnectReconnectingAndErrorStatesOfferRetryWithoutRawError(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   engine.ConnectStatus
		wantText string
		rawError string
	}{
		{
			name: "reconnecting",
			status: engine.ConnectStatus{
				Enabled: true,
				State:   connectivity.HostReconnecting,
				Error:   "Post \"https://relay.example.com/v1/rooms\": context deadline exceeded",
			},
			wantText: "settings.connect_reconnecting",
			rawError: "context deadline exceeded",
		},
		{
			name: "error",
			status: engine.ConnectStatus{
				Enabled: true,
				State:   connectivity.HostError,
				Error:   "relay HTTP 500: internal error",
			},
			wantText: "settings.connect_status_error",
			rawError: "relay HTTP 500: internal error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _ := newSettingsDevicesTestApp(t)
			originalEngine := app.eng
			app.eng = nil
			t.Cleanup(func() { app.eng = originalEngine })
			app.connectStatus = tc.status
			var applied []bool
			app.applyConnectSettingsFn = func(enable bool) { applied = append(applied, enable) }
			tt := ui.NewTester(connectTestView(app, false), 600, 500)
			tt.Frame()

			if !tt.HasText(app.t(tc.wantText)) {
				t.Fatalf("expected status message %q", app.t(tc.wantText))
			}
			if tt.HasText(tc.rawError) {
				t.Fatalf("raw relay error %q must not be shown", tc.rawError)
			}
			if countRoleButtons(tt, app.t("settings.connect_retry")) != 1 {
				t.Fatal("expected one retry button")
			}
			clickRoleButton(t, tt, app.t("settings.connect_retry"))
			if len(applied) != 1 || !applied[0] {
				t.Fatalf("expected retry to restart the relay host, got %v", applied)
			}
			clickAccessRole(t, tt, ui.RoleRadio, app.t("settings.connect_tab_paired"))
			if app.connectTab != connectTabPaired {
				t.Fatal("expected Paired tab to remain reachable while reconnecting")
			}
		})
	}
}

func TestSettingsConnectNeedsResetRequiresConfirmation(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectStatus = engine.ConnectStatus{
		Enabled:    true,
		State:      connectivity.HostError,
		RelayURL:   "https://relay.example.com",
		RoomID:     "AbCdEfGhIjKlMnOp",
		Error:      "relay HTTP 401: unauthorized",
		NeedsReset: true,
	}
	tt := ui.NewTester(connectTestView(app, true), 600, 500)
	tt.Frame()

	if !tt.HasText(app.t("settings.connect_reset_needed")) || tt.HasText("relay HTTP 401: unauthorized") {
		t.Fatal("expected the friendly reset notice without the raw relay error")
	}
	clickRoleButton(t, tt, app.t("settings.connect_reset_action"))
	req := app.currentConfirm()
	if req == nil {
		t.Fatal("expected resetting the connection to ask for confirmation")
	}
	if !req.destructive || req.message != app.t("settings.connect_reset_confirm") ||
		req.detail != app.t("settings.connect_reset_detail") {
		t.Fatalf("unexpected reset confirmation: %+v", req)
	}
	if !tt.HasText(app.t("settings.connect_reset_confirm")) ||
		!tt.HasText(app.t("settings.connect_reset_detail")) {
		t.Fatal("expected the reset confirmation dialog to render")
	}
	clickRoleButton(t, tt, app.t("dialog.cancel"))
	if app.currentConfirm() != nil {
		t.Fatal("expected cancel to close the reset confirmation")
	}
}

func TestSettingsConnectAlreadyRunningShowsLocalizedMessageOnce(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectStatus = engine.ConnectStatus{
		Enabled: true,
		State:   connectivity.HostError,
		Error:   connectivity.ErrHostAlreadyRunning.Error(),
	}
	app.connectErr = connectivity.ErrHostAlreadyRunning.Error()
	tt := ui.NewTester(connectTestView(app, false), 600, 500)
	tt.Frame()

	want := app.t("settings.connect_already_running")
	if !tt.HasText(want) {
		t.Fatalf("expected localized already-running message %q", want)
	}
	if tt.HasText(connectivity.ErrHostAlreadyRunning.Error()) {
		t.Fatal("expected raw ErrHostAlreadyRunning text not to be displayed")
	}
	if countRoleButtons(tt, want) != 0 {
		t.Fatal("status message must not be duplicated as a button")
	}
}

func TestSettingsConnectPairedTabHoverDisconnectAndConfirm(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	inviteURL := connectTestInvite(t)
	pairedAt := time.Date(2026, 12, 19, 14, 30, 0, 0, time.Local)
	app.connectStatus = engine.ConnectStatus{
		Enabled:   true,
		State:     connectivity.HostOnline,
		RelayURL:  "https://relay.example.com",
		RoomID:    "AbCdEfGhIjKlMnOp",
		InviteURL: inviteURL,
	}
	app.connectPeers = []daemon.PeerRecord{
		{
			Fingerprint: strings.Repeat("b", 64),
			Name:        "Alice laptop",
			Platform:    "darwin",
			PairedAt:    pairedAt.Unix(),
			TokenHash:   strings.Repeat("c", 64),
		},
		{
			Fingerprint: strings.Repeat("d", 64),
			Name:        "Shop PC",
			Platform:    "windows",
			PairedAt:    pairedAt.Add(-time.Hour).Unix(),
			TokenHash:   strings.Repeat("e", 64),
		},
	}
	app.connectTab = connectTabPaired
	tt := ui.NewTester(connectTestView(app, true), 600, 640)
	tt.Frame()

	for _, text := range []string{
		"Alice laptop",
		"Shop PC",
		app.t("settings.connect_platform_macos"),
		app.t("settings.connect_platform_windows"),
		app.tf("settings.connect_paired_at", pairedAt.Format("2006-01-02 15:04")),
		shortFingerprint(strings.Repeat("b", 64)),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected paired list to show %q", text)
		}
	}
	if tt.HasText("Revoke All") || tt.HasText("全部撤销") {
		t.Fatal("bulk revoke must be removed")
	}
	if countRoleButtons(tt, app.t("settings.connect_disconnect")) != 0 {
		t.Fatal("disconnect action should appear only on hover")
	}

	rect, ok := tt.Find("Alice laptop")
	if !ok {
		t.Fatal("expected Alice laptop row")
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if countRoleButtons(tt, app.t("settings.connect_disconnect")) != 1 {
		t.Fatal("expected hovered peer row to reveal Disconnect")
	}
	clickRoleButton(t, tt, app.t("settings.connect_disconnect"))
	req := app.currentConfirm()
	if req == nil {
		t.Fatal("expected disconnecting a peer to ask for confirmation")
	}
	if !req.destructive || req.message != app.tf("settings.connect_disconnect_confirm", "Alice laptop") ||
		req.detail != app.t("settings.connect_disconnect_detail") {
		t.Fatalf("unexpected disconnect confirmation: %+v", req)
	}
	clickRoleButton(t, tt, app.t("dialog.cancel"))
	if app.currentConfirm() != nil {
		t.Fatal("expected cancel to close the disconnect confirmation")
	}
	if !tt.HasText("Alice laptop") {
		t.Fatal("canceling disconnect must keep the peer")
	}

	tt.Move(4, 4)
	tt.Frame()
	if countRoleButtons(tt, app.t("settings.connect_disconnect")) != 0 {
		t.Fatal("disconnect action should hide after hover leaves the row")
	}
}

func TestSortConnectPeersNewestFirst(t *testing.T) {
	peers := []daemon.PeerRecord{
		{Fingerprint: strings.Repeat("1", 64), Name: "Older", PairedAt: 100},
		{Fingerprint: strings.Repeat("2", 64), Name: "Newest", PairedAt: 300},
		{Fingerprint: strings.Repeat("3", 64), Name: "Middle", PairedAt: 200},
	}
	sorted := sortConnectPeers(peers)
	if sorted[0].Name != "Newest" || sorted[1].Name != "Middle" || sorted[2].Name != "Older" {
		t.Fatalf("unexpected peer order: %+v", sorted)
	}
	if peers[0].Name != "Older" {
		t.Fatal("sortConnectPeers must not mutate the input slice")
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

func TestAddConnectHostModalKeepsURLField(t *testing.T) {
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

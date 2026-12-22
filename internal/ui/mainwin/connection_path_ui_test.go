package mainwin

import (
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type pathStubProvider struct {
	*stubRemoteProvider
	path provider.ConnectionPath
}

func (p *pathStubProvider) ConnectionPath() provider.ConnectionPath { return p.path }

func TestConnectionPathBadgeLabelsAndTooltips(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	cases := []struct {
		name        string
		path        provider.ConnectionPath
		wantLabel   string
		wantTooltip string
	}{
		{
			name:        "lan",
			path:        provider.ConnectionPath{Mode: provider.ConnectionPathLAN, Address: "192.168.1.20:51234"},
			wantLabel:   app.t("settings.path_lan"),
			wantTooltip: app.tf("settings.path_lan_tip", "192.168.1.20:51234"),
		},
		{
			name:        "relay",
			path:        provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathNotSameLAN},
			wantLabel:   app.t("settings.path_relay"),
			wantTooltip: app.tf("settings.path_relay_tip", app.t("settings.path_reason_not_same_lan")),
		},
		{
			name:        "fallback",
			path:        provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathFallback},
			wantLabel:   app.t("settings.path_relay"),
			wantTooltip: app.tf("settings.path_relay_tip", app.t("settings.path_reason_fallback")),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				app.viewConnectionPathBadge(c, tc.path)
			}, 320, 80)
			tt.Frame()
			if !tt.HasText(tc.wantLabel) {
				t.Fatalf("expected path badge label %q", tc.wantLabel)
			}
			if !hasAccessTooltip(tt, tc.wantTooltip) {
				t.Fatalf("expected path badge tooltip %q", tc.wantTooltip)
			}
		})
	}
}

func TestSettingsConnectShowsLANStatusAndPeerPaths(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	inviteURL := connectTestInvite(t)
	app.connectStatus = engine.ConnectStatus{
		Enabled:      true,
		State:        connectivity.HostOnline,
		RelayURL:     "https://relay.example.com",
		RoomID:       "AbCdEfGhIjKlMnOp",
		InviteURL:    inviteURL,
		LANAvailable: true,
		LANAddr:      "192.168.1.20:51234",
	}
	tt := ui.NewTester(connectTestView(app, false), 600, 620)
	tt.Frame()
	if want := app.tf("settings.connect_lan_ready", "192.168.1.20:51234"); !tt.HasText(want) {
		t.Fatalf("expected LAN ready text %q", want)
	}

	app.connectStatus.LANAvailable = false
	app.connectStatus.LANAddr = ""
	tt.Frame()
	if !tt.HasText(app.t("settings.connect_lan_unavailable")) {
		t.Fatal("expected LAN unavailable notice on host connection tab")
	}

	now := time.Now()
	app.connectPeers = []daemon.PeerRecord{
		{Fingerprint: strings.Repeat("a", 64), Name: "LAN laptop", Platform: "darwin", PairedAt: now.Unix()},
		{Fingerprint: strings.Repeat("b", 64), Name: "Relay laptop", Platform: "linux", PairedAt: now.Unix()},
	}
	app.connectPeerActivities = []daemon.PeerActivity{
		{Fingerprint: strings.Repeat("a", 64), Listener: daemon.ListenerLAN, RemoteAddr: "192.168.1.30:50000", LastSeenAt: now},
		{Fingerprint: strings.Repeat("b", 64), Listener: daemon.ListenerLocal, RemoteAddr: "127.0.0.1:50001", LastSeenAt: now},
	}
	app.connectTab = connectTabPaired
	tt.Frame()
	if !tt.HasText(app.t("settings.connect_peer_lan")) || !tt.HasText(app.t("settings.connect_peer_relay")) {
		t.Fatal("expected paired device list to show LAN direct and relay paths")
	}
}

func TestSettingsDevicesShowsPathBadge(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	devices := []engine.HostDevice{
		{ID: "lan-host", Name: "LAN Host", Kind: "daemon", Online: true, Path: provider.ConnectionPath{Mode: provider.ConnectionPathLAN, Address: "192.168.1.20:51234"}},
		{ID: "relay-host", Name: "Relay Host", Kind: "daemon", Online: true, Path: provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathNotSameLAN}},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		for _, device := range devices {
			app.viewSettingsDeviceRow(c, device)
		}
	}, 720, 200)
	tt.Frame()
	if !tt.HasText(app.t("settings.path_lan")) || !tt.HasText(app.t("settings.path_relay")) {
		t.Fatal("expected device rows to show LAN direct and relay path badges")
	}
}

func TestHostPathFallbackNotifiesUser(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	const hostID provider.HostID = "relay-fallback-host"
	p := &pathStubProvider{
		stubRemoteProvider: &stubRemoteProvider{id: hostID, name: "Studio Mac", kind: "daemon", online: true},
		path:               provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathFallback},
	}
	eng.Registry.Register(p)
	app.handleHostChange(engine.HostChange{Kind: engine.HostChangePath, HostID: hostID})
	want := app.tf("note.connect_path_fallback", "Studio Mac")
	if app.statusNote != want {
		t.Fatalf("statusNote = %q, want %q", app.statusNote, want)
	}
}

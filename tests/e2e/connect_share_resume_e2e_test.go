//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

// TestE2ESonarConnectOfflineDeviceReselectReconnects covers the interview-free
// recovery path: a phone that stopped sharing keeps its pairing, and picking the
// already-open device on the desktop reconnects it without a new QR scan.
func TestE2ESonarConnectOfflineDeviceReselectReconnects(t *testing.T) {
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	tr := i18n.New(i18n.LangEN)

	hostRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostRoot, "resumed.txt"), []byte("back"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostCfg := config.Default()
	hostCfg.Language = i18n.LangEN
	hostCfg.IndexRoots = []string{hostRoot}
	hostCfg.Connect.Enabled = true
	hostCfg.Connect.RelayURL = relay.URL()
	hostEng, err := engine.New(hostCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer hostEng.Close()
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitConnectE2E(t, "host online", func() bool {
		return hostEng.ConnectStatus().State == connectivity.HostOnline
	})
	invite, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}

	clientRoot := t.TempDir()
	clientCfg := config.Default()
	clientCfg.Language = i18n.LangEN
	clientCfg.IndexRoots = []string{clientRoot}
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer clientEng.Close()
	phone, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}

	app := mainwin.NewApp(clientEng, clientRoot)
	defer app.Close()
	app.SelectDevice(phone.HostID(), hostRoot)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("resumed.txt") {
		t.Fatalf("paired phone directory did not render; texts=%v", tt.Texts())
	}

	// The phone stops sharing (app closed or sharing switched off).
	hostEng.StopConnectHost()
	app.SelectDevice(provider.LocalHostID, clientRoot)
	tt.Frame()
	app.SelectDevice(phone.HostID(), hostRoot)
	tt.Frame()
	offlineTitle := tr.Tf("remote_offline.title", phone.DisplayName())
	if !tt.HasText(offlineTitle) {
		t.Fatalf("expected offline fallback for the paired phone; texts=%v", tt.Texts())
	}

	// Reopening the phone app brings sharing back with the same pairing.
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitConnectE2E(t, "host back online", func() bool {
		return hostEng.ConnectStatus().State == connectivity.HostOnline
	})

	// Picking the device that is already open used to be a silent no-op.
	app.SelectDevice(phone.HostID(), hostRoot)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("resumed.txt") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("re-selecting the offline device did not reconnect; texts=%v", tt.Texts())
}

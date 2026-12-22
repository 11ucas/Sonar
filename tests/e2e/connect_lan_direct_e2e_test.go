//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

func waitConnectE2E(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// TestE2ESonarConnectDirectLANPath verifies a paired Sonar Connect client takes
// the authenticated LAN listener and the desktop UI displays the direct path.
func TestE2ESonarConnectDirectLANPath(t *testing.T) {
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	hostRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostRoot, "hello.txt"), []byte("lan e2e"), 0o644); err != nil {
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
	status := hostEng.ConnectStatus()
	if !status.LANAvailable {
		t.Skipf("no private LAN address available for E2E direct path: %q %q", status.LANAddr, status.LANError)
	}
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
	dp, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}
	waitConnectE2E(t, "client direct LAN path", func() bool {
		return dp.ConnectionPath().Mode == provider.ConnectionPathLAN
	})
	entries, err := dp.ListDir(ctx, hostRoot)
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("direct list = %+v err=%v", entries, err)
	}

	app := mainwin.NewApp(clientEng, clientRoot)
	defer app.Close()
	app.OpenSettingsModal(mainwin.SettingsTabDevices)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("LAN direct") {
		t.Fatalf("expected devices settings to show LAN direct path, got %v", tt.Texts())
	}
	if strings.Contains(strings.Join(tt.Texts(), "|"), "Via relay") {
		t.Fatal("direct connection must not be labeled as relayed")
	}
}

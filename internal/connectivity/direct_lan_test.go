package connectivity_test

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/zalando/go-keyring"
)

func newDirectTestEngine(t *testing.T, relayURL, root, identityDir string, addrs func() []string) *engine.Engine {
	t.Helper()
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.Connect.Enabled = true
	cfg.Connect.RelayURL = relayURL
	eng, err := engine.New(cfg, engine.Options{
		DBPath:              ":memory:",
		IdentityDir:         identityDir,
		UserPluginsDir:      t.TempDir(),
		DisableWatcher:      true,
		DisableConnect:      true,
		ConnectLANAddresses: addrs,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	return eng
}

func TestConnectHostDirectLANAndRelayFallback(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	hostRoot := t.TempDir()
	docPath := filepath.Join(hostRoot, "lan-note.txt")
	if err := os.WriteFile(docPath, []byte("direct lan payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostEng := newDirectTestEngine(t, relay.URL(), hostRoot, t.TempDir(), nil)
	hostEng.Indexer.ScanAll(ctx)
	_ = hostEng.Search.Reload(ctx)
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	status := waitConnectOnline(t, hostEng, 10*time.Second)
	if !status.LANAvailable || status.LANAddr == "" {
		t.Skipf("no private LAN address available for direct integration test: lanAddr=%q err=%q", status.LANAddr, status.LANError)
	}
	host, _, err := net.SplitHostPort(status.LANAddr)
	if err != nil || net.ParseIP(host) == nil {
		t.Fatalf("unexpected LANAddr %q: %v", status.LANAddr, err)
	}
	// /v1/direct must reject an unpaired client certificate.
	untrustedID, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	untrustedClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS13,
			Certificates:       []tls.Certificate{untrustedID.TLSCert},
			InsecureSkipVerify: true,
		}},
	}
	resp, err := untrustedClient.Get("https://" + status.LANAddr + "/v1/direct")
	if err != nil {
		t.Fatalf("untrusted /v1/direct request failed to reach listener: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("untrusted /v1/direct status = %d, want 403/401", resp.StatusCode)
	}

	invite, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clientIDDir := t.TempDir()
	clientEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), clientIDDir)
	dp, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}

	waitForConnect(t, 10*time.Second, func() bool {
		return dp.ConnectionPath().Mode == provider.ConnectionPathLAN
	})
	path := dp.ConnectionPath()
	pathHost, pathPort, err := net.SplitHostPort(path.Address)
	if err != nil || net.ParseIP(pathHost) == nil || pathPort == "" {
		t.Fatalf("unexpected direct path address %q: %v", path.Address, err)
	}
	if _, hostPort, _ := net.SplitHostPort(status.LANAddr); hostPort != pathPort {
		t.Fatalf("direct path port = %q, want host LAN port %q (address=%q host=%q)", pathPort, hostPort, path.Address, host)
	}

	beforeSessions := relay.clientSessionCount(status.RoomID)
	entries, err := dp.ListDir(ctx, hostRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "lan-note.txt" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
	if _, err := dp.ListDir(ctx, hostRoot); err != nil {
		t.Fatalf("second direct list failed: %v", err)
	}
	if after := relay.clientSessionCount(status.RoomID); after != beforeSessions {
		t.Fatalf("direct requests opened relay sessions: before=%d after=%d", beforeSessions, after)
	}
	activities := hostEng.ConnectPeerActivities()
	foundLAN := false
	for _, activity := range activities {
		if activity.Fingerprint == clientEng.Identity.Fingerprint && activity.Listener == "lan" {
			foundLAN = true
		}
	}
	if !foundLAN {
		t.Fatalf("expected host to record a LAN activity for client, got %+v", activities)
	}
	cache, err := connectivity.LoadDirectCache(clientIDDir, string(dp.HostID()))
	if err != nil || cache.LastMode != "lan" || !cache.Info.Available {
		t.Fatalf("unexpected direct cache: %+v err=%v", cache, err)
	}

	// A fresh provider using the cached endpoint must still reach the host while the relay is gone.
	relay.server.Close()
	cfg := dp.Config()
	cfg.IdentityDir = clientIDDir
	token, err := connectivity.LoadClientToken(clientIDDir, string(dp.HostID()))
	if err != nil {
		t.Fatal(err)
	}
	offlineProvider, err := remote.NewDaemonProviderWithToken(cfg, clientEng.Identity, token.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offlineProvider.ListDir(ctx, hostRoot); err != nil {
		t.Fatalf("direct access failed while relay was offline: %v", err)
	}
	if offlineProvider.ConnectionPath().Mode != provider.ConnectionPathLAN {
		t.Fatalf("offline provider path = %+v, want lan", offlineProvider.ConnectionPath())
	}

	// Revocation must block the direct listener as well as the relay.
	peer := hostEng.ListConnectPeers()[0]
	// The relay is down, so best-effort remote token cleanup may report an error;
	// local trust must still be revoked immediately.
	_ = hostEng.RevokeConnectPeer(ctx, peer.Fingerprint)
	if _, err := dp.ListDir(ctx, hostRoot); err == nil {
		t.Fatal("expected revoked client to lose direct access")
	}
	if _, err := offlineProvider.ListDir(ctx, hostRoot); err == nil {
		t.Fatal("expected revoked client with cached direct endpoint to lose access")
	}
}

func TestConnectHostUnreachableLANFallsBackToRelay(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	hostRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostRoot, "b.txt"), []byte("relay fallback"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostEng := newDirectTestEngine(t, relay.URL(), hostRoot, t.TempDir(), func() []string { return []string{"10.255.255.1"} })
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitConnectOnline(t, hostEng, 10*time.Second)
	invite, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clientEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	dp, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		path := dp.ConnectionPath()
		return path.Mode == provider.ConnectionPathRelay && path.Reason == provider.ConnectionPathNotSameLAN
	})
	if _, err := dp.ListDir(ctx, hostRoot); err != nil {
		t.Fatalf("relay fallback failed: %v", err)
	}
}

func TestConnectHostDirectFallsBackToRelayAndUpgrades(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	hostRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostRoot, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostIDDir := t.TempDir()
	hostEng := newDirectTestEngine(t, relay.URL(), hostRoot, hostIDDir, nil)
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	status := waitConnectOnline(t, hostEng, 10*time.Second)
	if !status.LANAvailable {
		t.Skip("no private LAN address available for direct integration test")
	}
	invite, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clientEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	dp, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		return dp.ConnectionPath().Mode == provider.ConnectionPathLAN
	})
	firstAddr := dp.ConnectionPath().Address
	if _, err := dp.ListDir(ctx, hostRoot); err != nil {
		t.Fatal(err)
	}

	// Restart the host: its LAN listener gets a new ephemeral port while the
	// relay room and client pairing remain valid.
	hostEng.StopConnectHost()
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitConnectOnline(t, hostEng, 10*time.Second)
	waitForConnect(t, 10*time.Second, func() bool {
		_, err := dp.ListDir(ctx, hostRoot)
		return err == nil
	})
	// Falling back to the relay triggers an authenticated advertisement refresh,
	// which automatically re-probes the new LAN endpoint and upgrades the path.
	waitForConnect(t, 10*time.Second, func() bool {
		path := dp.ConnectionPath()
		return path.Mode == provider.ConnectionPathLAN && path.Address != "" && path.Address != firstAddr
	})
	before := relay.clientSessionCount(status.RoomID)
	if _, err := dp.ListDir(ctx, hostRoot); err != nil {
		t.Fatal(err)
	}
	if after := relay.clientSessionCount(status.RoomID); after != before {
		t.Fatalf("upgraded requests still used relay: before=%d after=%d", before, after)
	}
}

func TestConnectHostWithoutLANAdvertisesUnavailable(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	hostRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(hostRoot, "a.txt"), []byte("relay"), 0o644); err != nil {
		t.Fatal(err)
	}
	hostEng := newDirectTestEngine(t, relay.URL(), hostRoot, t.TempDir(), func() []string { return nil })
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitConnectOnline(t, hostEng, 10*time.Second)
	invite, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	clientEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	dp, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 5*time.Second, func() bool {
		return dp.ConnectionPath().Reason == provider.ConnectionPathHostUnavailable
	})
	if dp.ConnectionPath().Mode != provider.ConnectionPathRelay {
		t.Fatalf("expected relay mode, got %+v", dp.ConnectionPath())
	}
	if _, err := dp.ListDir(ctx, hostRoot); err != nil {
		t.Fatalf("relay fallback failed: %v", err)
	}
}

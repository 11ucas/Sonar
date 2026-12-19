package connectivity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/zalando/go-keyring"
)

func TestConnectHostClientRelayEndToEnd(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	hostRoot := t.TempDir()
	docPath := filepath.Join(hostRoot, "reports", "q4_budget.md")
	if err := os.MkdirAll(filepath.Dir(docPath), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := []byte("# Q4 Budget\nTotal infrastructure spend: $12,400\n")
	if err := os.WriteFile(docPath, doc, 0o644); err != nil {
		t.Fatal(err)
	}

	hostIDDir := t.TempDir()
	directTrust := daemon.NewPeerTrustStore(filepath.Join(hostIDDir, "trusted_peers.json"))
	if err := directTrust.Trust(strings.Repeat("f", 64), "Direct daemon"); err != nil {
		t.Fatal(err)
	}
	hostEng := newConnectTestEngine(t, relay.URL(), hostRoot, hostIDDir)
	hostEng.Indexer.ScanAll(ctx)
	_ = hostEng.Search.Reload(ctx)

	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	hostStatus := waitConnectOnline(t, hostEng, 10*time.Second)
	if hostStatus.RoomID == "" {
		t.Fatal("expected a relay room ID")
	}

	invite, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(invite.URL, "/c/"+hostStatus.RoomID+"#") {
		t.Fatalf("unexpected invite URL: %s", invite.URL)
	}

	clientIDDir := t.TempDir()
	clientEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), clientIDDir)
	dp, err := clientEng.AddConnectHost(ctx, invite.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !dp.IsRelay() || dp.Config().RoomID != hostStatus.RoomID || dp.HomeDir() == "" {
		t.Fatalf("unexpected relay provider: %+v", dp.Config())
	}
	if dp.HostID() != provider.HostID(hostEng.Identity.ShortID) {
		t.Fatalf("host ID = %s, want %s", dp.HostID(), hostEng.Identity.ShortID)
	}
	if _, err := connectivity.LoadClientToken(clientIDDir, string(dp.HostID())); err != nil {
		t.Fatalf("client token was not stored: %v", err)
	}

	entries, err := dp.ListDir(ctx, hostRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "reports" {
		t.Fatalf("unexpected remote directory: %+v", entries)
	}
	rc, total, err := dp.OpenRead(ctx, docPath, provider.ReadRange{Offset: 2, Length: 10})
	if err != nil {
		t.Fatal(err)
	}
	part, readErr := io.ReadAll(rc)
	_ = rc.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(part) != "Q4 Budget\n" || total != int64(len(doc)) {
		t.Fatalf("unexpected ranged read %q total=%d", part, total)
	}

	newPath := filepath.Join(hostRoot, "written-through-relay.txt")
	if err := dp.WriteFile(ctx, newPath, strings.NewReader("relay write"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(newPath)
	if err != nil || string(written) != "relay write" {
		t.Fatalf("relay write = %q err=%v", written, err)
	}

	found := clientEng.Search.Query(ctx, search.Request{HostID: dp.HostID(), Directory: hostRoot, Query: "q4 budget"}, nil)
	if found.Status != search.Complete || len(found.Hits) != 1 || found.Hits[0].Name != "q4_budget.md" {
		t.Fatalf("relay directory search: %+v", found)
	}

	localCopy := filepath.Join(t.TempDir(), "pulled-q4-budget.md")
	if err := clientEng.FileOps.CrossHostCopy(ctx, dp.HostID(), docPath, provider.LocalHostID, localCopy); err != nil {
		t.Fatal(err)
	}
	if pulled, err := os.ReadFile(localCopy); err != nil || string(pulled) != string(doc) {
		t.Fatalf("cross-host copy = %q err=%v", pulled, err)
	}
	if count := clientEng.Store.TotalFiles(ctx, string(dp.HostID())); count != 0 {
		t.Fatal("pairing downloaded a retired path snapshot")
	}

	peerRecords := hostEng.ListConnectPeers()
	if len(peerRecords) != 1 || peerRecords[0].Fingerprint != clientEng.Identity.Fingerprint ||
		!peerRecords[0].IsRelayPeer() {
		t.Fatalf("unexpected paired client list: %+v", peerRecords)
	}
	if relay.peerCount(hostStatus.RoomID) != 1 {
		t.Fatalf("relay peer count = %d, want 1", relay.peerCount(hostStatus.RoomID))
	}

	hostEng.StopConnectHost()
	if _, err := dp.ListDir(ctx, hostRoot); err == nil {
		t.Fatal("expected relay host to be offline")
	}
	offline := clientEng.Search.Query(ctx, search.Request{Query: "@" + string(dp.HostID()) + " q4_budget"}, nil)
	if len(offline.Hits) != 0 {
		t.Fatalf("unexpected offline hits: %+v", offline)
	}

	beforeControl := relay.controlCount(hostStatus.RoomID)
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		return relay.controlCount(hostStatus.RoomID) > beforeControl &&
			hostEng.ConnectStatus().State == connectivity.HostOnline
	})
	if _, err := dp.ListDir(ctx, hostRoot); err != nil {
		t.Fatalf("client did not reconnect with its saved token: %v", err)
	}

	beforeControl = relay.controlCount(hostStatus.RoomID)
	relay.dropControl(hostStatus.RoomID)
	waitForConnect(t, 10*time.Second, func() bool {
		return relay.controlCount(hostStatus.RoomID) > beforeControl &&
			hostEng.ConnectStatus().State == connectivity.HostOnline
	})
	waitForConnect(t, 10*time.Second, func() bool {
		_, err := dp.ListDir(ctx, hostRoot)
		return err == nil
	})

	peer := hostEng.ListConnectPeers()[0]
	if err := hostEng.RevokeConnectPeer(ctx, peer.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if got := hostEng.ListConnectPeers(); len(got) != 0 {
		t.Fatalf("revoked peer is still listed: %+v", got)
	}
	if got := relay.peerCount(hostStatus.RoomID); got != 0 {
		t.Fatalf("relay peer count after revoke = %d, want 0", got)
	}
	if _, err := dp.ListDir(ctx, hostRoot); err == nil {
		t.Fatal("expected revoked client to be rejected")
	}
	direct, ok := daemon.NewPeerTrustStore(filepath.Join(hostIDDir, "trusted_peers.json")).
		Peer(strings.Repeat("f", 64))
	if !ok || direct.IsRelayPeer() {
		t.Fatalf("expected direct daemon trust to survive relay revoke, got %+v ok=%v", direct, ok)
	}
}

func TestConnectInviteIsAutoGeneratedReusableAndRotatable(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	hostRoot := t.TempDir()
	idDir := t.TempDir()
	hostEng := newConnectTestEngine(t, relay.URL(), hostRoot, idDir)
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		status := hostEng.ConnectStatus()
		return status.State == connectivity.HostOnline && status.InviteURL != ""
	})
	initial := hostEng.ConnectStatus()
	if !strings.Contains(initial.InviteURL, "/c/"+initial.RoomID+"#") {
		t.Fatalf("unexpected auto-generated invite URL: %s", initial.InviteURL)
	}

	client1 := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	dp1, err := client1.AddConnectHost(ctx, initial.InviteURL)
	if err != nil {
		t.Fatalf("first client pairing failed: %v", err)
	}
	client2 := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	if _, err := client2.AddConnectHost(ctx, initial.InviteURL); err != nil {
		t.Fatalf("second client could not reuse the invitation: %v", err)
	}
	peers := hostEng.ListConnectPeers()
	if len(peers) != 2 {
		t.Fatalf("paired peers = %+v, want 2", peers)
	}
	for _, peer := range peers {
		if !peer.IsRelayPeer() || peer.Platform != runtime.GOOS {
			t.Fatalf("unexpected paired peer metadata: %+v (want platform %q)", peer, runtime.GOOS)
		}
	}

	rotated, err := hostEng.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.URL == initial.InviteURL || hostEng.ConnectStatus().InviteURL != rotated.URL {
		t.Fatalf("invite did not rotate: old=%s new=%s status=%s", initial.InviteURL, rotated.URL, hostEng.ConnectStatus().InviteURL)
	}
	oldClient := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	if _, err := oldClient.AddConnectHost(ctx, initial.InviteURL); err == nil {
		t.Fatal("old invitation still paired a new client after rotation")
	}
	if _, err := dp1.ListDir(ctx, hostRoot); err != nil {
		t.Fatalf("already-paired client lost access after rotation: %v", err)
	}
	newClient := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	if _, err := newClient.AddConnectHost(ctx, rotated.URL); err != nil {
		t.Fatalf("rotated invitation failed to pair: %v", err)
	}
}

func TestConnectRemoteFileIconUsesHostIconLoader(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	hostRoot := t.TempDir()
	hostEng := newConnectTestEngine(t, relay.URL(), hostRoot, t.TempDir())
	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		status := hostEng.ConnectStatus()
		return status.State == connectivity.HostOnline && status.InviteURL != ""
	})
	invite := hostEng.ConnectStatus().InviteURL
	clientEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	dp, err := clientEng.AddConnectHost(ctx, invite)
	if err != nil {
		t.Fatal(err)
	}
	data, err := dp.FileIconPNG(ctx, "/Applications/Demo.app", 64)
	if err != nil {
		t.Fatalf("remote icon request failed: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 64 || cfg.Height != 64 {
		t.Fatalf("remote icon PNG = %dx%d err=%v", cfg.Width, cfg.Height, err)
	}
}

func TestConnectRejectedRoomCanBeReset(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := newFakeRelay(t)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	idDir := t.TempDir()
	hostEng := newConnectTestEngine(t, relay.URL(), t.TempDir(), idDir)

	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	first := waitConnectOnline(t, hostEng, 10*time.Second)
	hostEng.StopConnectHost()

	statePath := filepath.Join(idDir, "sonar-connect-host.json")
	var state connectivity.HostState
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state.HostToken = "rejected-host-token"
	data, _ = json.Marshal(state)
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := hostEng.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		status := hostEng.ConnectStatus()
		return status.State == connectivity.HostError && status.NeedsReset
	})
	resetStatus := hostEng.ConnectStatus()
	if resetStatus.RoomID != first.RoomID {
		t.Fatalf("expected rejected room %s, got %s", first.RoomID, resetStatus.RoomID)
	}
	if err := hostEng.ResetConnectHost(ctx); err != nil {
		t.Fatal(err)
	}
	waitForConnect(t, 10*time.Second, func() bool {
		return hostEng.ConnectStatus().State == connectivity.HostOnline
	})
	if got := hostEng.ConnectStatus().RoomID; got == "" || got == first.RoomID {
		t.Fatalf("expected a fresh relay room, got %q", got)
	}
}

func newConnectTestEngine(t *testing.T, relayURL, root, identityDir string) *engine.Engine {
	t.Helper()
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.Connect.Enabled = true
	cfg.Connect.RelayURL = relayURL
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    identityDir,
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
		FileIcon: func(_ string, size int) ([]byte, error) {
			if size <= 0 {
				size = 64
			}
			img := image.NewRGBA(image.Rect(0, 0, size, size))
			for y := 0; y < size; y++ {
				for x := 0; x < size; x++ {
					img.SetRGBA(x, y, color.RGBA{R: 0x0e, G: 0x9e, B: 0x68, A: 0xff})
				}
			}
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	return eng
}

func waitConnectOnline(t *testing.T, eng *engine.Engine, timeout time.Duration) engine.ConnectStatus {
	t.Helper()
	waitForConnect(t, timeout, func() bool {
		return eng.ConnectStatus().State == connectivity.HostOnline
	})
	return eng.ConnectStatus()
}

func waitForConnect(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

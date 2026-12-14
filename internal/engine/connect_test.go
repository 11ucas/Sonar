package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

func TestUniqueConnectHostNameUsesHostIDOnCollision(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	ctx := context.Background()
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID:   "existing",
		Name: "Studio Mac",
		Kind: "daemon",
	}); err != nil {
		t.Fatal(err)
	}
	name, err := eng.uniqueConnectHostName(ctx, "abcdefghijkl", "Studio Mac")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Studio Mac (abcdefgh)" {
		t.Fatalf("collision name = %q", name)
	}
	name, err = eng.uniqueConnectHostName(ctx, "existing", "Studio Mac")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Studio Mac" {
		t.Fatalf("re-pairing the same host should keep its name, got %q", name)
	}
}

func TestRelayHostEditOnlyChangesNameAndRemovalDeletesToken(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	eng, st := newDeviceTestEngine(t)
	idDir := t.TempDir()
	identity, err := daemon.LoadOrCreateIdentity(idDir)
	if err != nil {
		t.Fatal(err)
	}
	eng.Identity = identity
	eng.identityDir = idDir
	ctx := context.Background()

	const hostID = "relay-host-1234"
	const roomID = "AbCdEfGhIjKlMnOp"
	cfg := remote.DaemonConfig{
		HostID:      hostID,
		Name:        "old-name",
		Transport:   connectivity.TransportRelay,
		Endpoint:    "https://relay.example.com/c/" + roomID,
		Fingerprint: strings.Repeat("a", 64),
		HomeDir:     "/home/studio",
		RelayURL:    "https://relay.example.com",
		RoomID:      roomID,
	}
	raw, _ := json.Marshal(cfg)
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID:          hostID,
		Name:        cfg.Name,
		Kind:        "daemon",
		Endpoint:    cfg.Endpoint,
		Fingerprint: cfg.Fingerprint,
		ConfigJSON:  string(raw),
	}); err != nil {
		t.Fatal(err)
	}
	if err := connectivity.SaveClientToken(idDir, hostID, connectivity.ClientToken{
		Token:       "client-token",
		RelayURL:    cfg.RelayURL,
		RoomID:      roomID,
		Fingerprint: cfg.Fingerprint,
	}); err != nil {
		t.Fatal(err)
	}

	updated, err := eng.UpdateDaemonHost(ctx, hostID, "studio", cfg.Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DisplayName() != "studio" || !updated.IsRelay() {
		t.Fatalf("unexpected updated relay host: %s %+v", updated.DisplayName(), updated.Config())
	}
	if _, err := eng.UpdateDaemonHost(ctx, hostID, "studio", "https://relay.example.com/c/DifferentRoom1234"); err == nil {
		t.Fatal("expected a relay URL change to be rejected")
	}
	if err := eng.RemoveHost(ctx, hostID); err != nil {
		t.Fatal(err)
	}
	if _, err := connectivity.LoadClientToken(idDir, hostID); !os.IsNotExist(err) {
		t.Fatalf("expected relay client token removal, got %v", err)
	}
}

func TestSavedRelayHostRestoresFromSeparateClientToken(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	idDir := t.TempDir()
	eng, err := New(cfg, Options{
		DBPath:         ":memory:",
		IdentityDir:    idDir,
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	ctx := context.Background()

	const hostID = "relay-restore-1"
	const roomID = "AbCdEfGhIjKlMnOp"
	daemonCfg := remote.DaemonConfig{
		HostID:      hostID,
		Name:        "remote-studio",
		Transport:   connectivity.TransportRelay,
		Endpoint:    "http://127.0.0.1:1/c/" + roomID,
		Fingerprint: strings.Repeat("b", 64),
		HomeDir:     "/home/studio",
		RelayURL:    "http://127.0.0.1:1",
		RoomID:      roomID,
	}
	raw, _ := json.Marshal(daemonCfg)
	if err := eng.Store.UpsertHost(ctx, store.HostRecord{
		ID:          hostID,
		Name:        daemonCfg.Name,
		Kind:        "daemon",
		Endpoint:    daemonCfg.Endpoint,
		Fingerprint: daemonCfg.Fingerprint,
		ConfigJSON:  string(raw),
	}); err != nil {
		t.Fatal(err)
	}
	if err := connectivity.SaveClientToken(idDir, hostID, connectivity.ClientToken{
		Token:       "restore-token",
		RelayURL:    daemonCfg.RelayURL,
		RoomID:      roomID,
		Fingerprint: daemonCfg.Fingerprint,
	}); err != nil {
		t.Fatal(err)
	}
	eng.loadSavedRemoteHosts(ctx)
	host, ok := eng.Registry.Get(hostID)
	if !ok {
		t.Fatal("saved relay host was not restored")
	}
	relayProvider, ok := host.(*remote.DaemonProvider)
	if !ok || !relayProvider.IsRelay() || relayProvider.Config().RoomID != roomID {
		t.Fatalf("unexpected restored provider: %T %+v", host, host)
	}
}

func TestOfflineConnectRevocationUsesSavedRoomAndPreservesDirectPeers(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	var (
		mu       sync.Mutex
		requests []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	idDir := t.TempDir()
	trust := daemon.NewPeerTrustStore(filepath.Join(idDir, "trusted_peers.json"))
	relayPeers := []daemon.PeerRecord{
		{Fingerprint: strings.Repeat("1", 64), Name: "One", TokenHash: strings.Repeat("a", 64)},
		{Fingerprint: strings.Repeat("2", 64), Name: "Two", TokenHash: strings.Repeat("b", 64)},
	}
	for _, peer := range relayPeers {
		if err := trust.TrustPeer(peer); err != nil {
			t.Fatal(err)
		}
	}
	direct := daemon.PeerRecord{Fingerprint: strings.Repeat("d", 64), Name: "Direct"}
	if err := trust.TrustPeer(direct); err != nil {
		t.Fatal(err)
	}
	state := connectivity.HostState{
		RelayURL:  server.URL,
		RoomID:    "AbCdEfGhIjKlMnOp",
		HostToken: "host-token",
	}
	data, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(idDir, "sonar-connect-host.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	eng := &Engine{identityDir: idDir}
	if err := eng.RevokeConnectPeer(context.Background(), relayPeers[0].Fingerprint); err != nil {
		t.Fatal(err)
	}
	trust = daemon.NewPeerTrustStore(filepath.Join(idDir, "trusted_peers.json"))
	if _, ok := trust.Peer(relayPeers[0].Fingerprint); ok {
		t.Fatal("expected the first relay peer to be revoked")
	}
	if _, ok := trust.Peer(relayPeers[1].Fingerprint); !ok {
		t.Fatal("expected the second relay peer to remain")
	}
	if _, ok := trust.Peer(direct.Fingerprint); !ok {
		t.Fatal("expected direct daemon trust to remain")
	}
	if err := eng.RevokeAllConnectPeers(context.Background()); err != nil {
		t.Fatal(err)
	}
	trust = daemon.NewPeerTrustStore(filepath.Join(idDir, "trusted_peers.json"))
	if _, ok := trust.Peer(relayPeers[1].Fingerprint); ok {
		t.Fatal("expected remaining relay peers to be revoked")
	}
	if _, ok := trust.Peer(direct.Fingerprint); !ok {
		t.Fatal("revoke-all must not remove direct daemon trust")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("relay revoke requests = %+v, want 2", requests)
	}
	wantPrefix := "DELETE /v1/rooms/AbCdEfGhIjKlMnOp/peers/"
	for _, request := range requests {
		if !strings.HasPrefix(request, wantPrefix) {
			t.Fatalf("unexpected relay revoke request: %s", request)
		}
	}
}

func TestStartConnectHostConcurrentCallsSerializeCleanly(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer relay.Close()

	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	eng, err := New(cfg, Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	const workers = 4
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- eng.StartConnectHost(context.Background(), relay.URL, "", "127.0.0.1:0")
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent StartConnectHost failed: %v", err)
		}
	}
	if status := eng.ConnectStatus(); status.Error != "" {
		t.Fatalf("unexpected ConnectStatus error after concurrent starts: %q", status.Error)
	}
}

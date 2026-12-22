package mobile_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/cmd/mobile"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/store"
)

func TestMobileClientStartsHostOnlyAndPurgesLegacyOutboundState(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "sonar-mobile.db")
	identityDir := filepath.Join(root, "identity")
	ctx := context.Background()

	cfg := config.Default()
	cfg.IndexRoots = nil
	seed, err := engine.New(cfg, engine.Options{
		DBPath:         dbPath,
		UserPluginsDir: filepath.Join(root, "plugins"),
		IdentityDir:    identityDir,
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	const hostID = "legacy-relay-client"
	if err := seed.Store.UpsertHost(ctx, store.HostRecord{
		ID:          hostID,
		Name:        "Old desktop",
		Kind:        "daemon",
		Endpoint:    "https://relay.example.com/c/room",
		Fingerprint: strings.Repeat("a", 64),
		ConfigJSON:  `{"relayUrl":"https://relay.example.com","roomId":"room"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := seed.Store.ReplaceHostSnapshot(ctx, hostID, []store.FileRecord{{
		HostID:     hostID,
		Path:       "/cached.txt",
		ParentPath: "/",
		Name:       "cached.txt",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := connectivity.SaveClientToken(identityDir, hostID, connectivity.ClientToken{
		Token:    "legacy-token",
		RelayURL: "https://relay.example.com",
		RoomID:   "room",
	}); err != nil {
		t.Fatal(err)
	}
	if err := connectivity.SaveClientToken(identityDir, "orphan", connectivity.ClientToken{Token: "orphan-token"}); err != nil {
		t.Fatal(err)
	}
	hostStatePath := filepath.Join(identityDir, "sonar-connect-host.json")
	hostState := []byte(`{"relayUrl":"https://relay.example.com","roomId":"phone-room","hostToken":"host-token"}`)
	if err := os.WriteFile(hostStatePath, hostState, 0o600); err != nil {
		t.Fatal(err)
	}
	trustedFingerprint := strings.Repeat("b", 64)
	if err := daemon.NewPeerTrustStore(filepath.Join(identityDir, "trusted_peers.json")).Trust(trustedFingerprint, "Desktop"); err != nil {
		t.Fatal(err)
	}
	fingerprint := seed.Identity.Fingerprint
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	app, err := mobile.NewClient(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := app.DeviceFingerprint(); got != fingerprint {
		t.Fatalf("device fingerprint = %q, want %q", got, fingerprint)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	hosts, err := st.ListHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 0 {
		t.Fatalf("legacy outbound hosts still exist: %+v", hosts)
	}
	if got := st.TotalFiles(ctx, hostID); got != 0 {
		t.Fatalf("legacy cached snapshot still has %d rows", got)
	}
	if _, err := connectivity.LoadClientToken(identityDir, hostID); !os.IsNotExist(err) {
		t.Fatalf("expected legacy client token removal, got %v", err)
	}
	if _, err := connectivity.LoadClientToken(identityDir, "orphan"); !os.IsNotExist(err) {
		t.Fatalf("expected orphan client token removal, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(identityDir, "sonar-connect-clients")); !os.IsNotExist(err) {
		t.Fatalf("client token directory still exists: %v", err)
	}
	gotState, err := os.ReadFile(hostStatePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotState) != string(hostState) {
		t.Fatalf("host state changed: %s", gotState)
	}
	if _, ok := daemon.NewPeerTrustStore(filepath.Join(identityDir, "trusted_peers.json")).Peer(trustedFingerprint); !ok {
		t.Fatal("trusted inbound desktop was removed")
	}
}

func TestMobileParsesPairingQRAndRejectsOtherCodes(t *testing.T) {
	client, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if _, err := client.ParsePairingQR("https://example.com/hello"); err == nil {
		t.Fatal("expected non-pairing QR to be rejected")
	}
	if _, err := client.ParsePairingQR("https://connect.mysonar.app/c/aaaaaaaaaaaaaaaaaaaa#invite=x&fp=y"); err == nil {
		t.Fatal("expected computer invitation QR to be rejected as a pairing code")
	}
	pub := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	fragment := url.Values{}
	fragment.Set("claim", strings.Repeat("c", 32))
	fragment.Set("pk", pub)
	fragment.Set("n", "MacBook Pro")
	fragment.Set("p", "darwin")
	raw := "https://connect.mysonar.app/p/" + strings.Repeat("s", 20) + "#" + fragment.Encode()
	out, err := client.ParsePairingQR(raw)
	if err != nil {
		t.Fatal(err)
	}
	var parsed connectivity.PairingQR
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.DeviceName != "MacBook Pro" || parsed.Platform != "darwin" || parsed.SessionID != strings.Repeat("s", 20) {
		t.Fatalf("unexpected parsed pairing QR: %+v", parsed)
	}
}

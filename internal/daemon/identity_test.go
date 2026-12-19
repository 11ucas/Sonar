package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPeerTrustStoreLoadsLegacyNamesAndStructuredRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trusted_peers.json")
	legacy := map[string]string{
		strings.Repeat("a", 64): "Legacy Laptop",
	}
	data, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewPeerTrustStore(path)
	legacyPeer, ok := store.Peer(strings.Repeat("A", 64))
	if !ok || legacyPeer.Name != "Legacy Laptop" || legacyPeer.IsRelayPeer() ||
		legacyPeer.Fingerprint != strings.Repeat("a", 64) {
		t.Fatalf("unexpected legacy peer: %+v ok=%v", legacyPeer, ok)
	}

	relayPeer := PeerRecord{
		Fingerprint: strings.Repeat("b", 64),
		Name:        "Relay Client",
		Platform:    "darwin",
		PairedAt:    123,
		LastSeenAt:  456,
		TokenHash:   strings.Repeat("c", 64),
	}
	if err := store.TrustPeer(relayPeer); err != nil {
		t.Fatal(err)
	}
	reloaded := NewPeerTrustStore(path)
	got, ok := reloaded.Peer(relayPeer.Fingerprint)
	if !ok || got != relayPeer || !got.IsRelayPeer() || got.Platform != "darwin" {
		t.Fatalf("unexpected relay peer: %+v ok=%v", got, ok)
	}
	peers := reloaded.Peers()
	if len(peers) != 2 || peers[0].Fingerprint != strings.Repeat("a", 64) ||
		peers[1].Fingerprint != relayPeer.Fingerprint {
		t.Fatalf("peers should be ordered by pairing time: %+v", peers)
	}
	if err := reloaded.RevokePeer(relayPeer.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, ok := NewPeerTrustStore(path).Peer(relayPeer.Fingerprint); ok {
		t.Fatal("expected revoked peer to stay removed")
	}
}

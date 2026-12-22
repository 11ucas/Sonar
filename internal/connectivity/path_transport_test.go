package connectivity

import (
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
)

func newTestPathTransport(t *testing.T) *PathTransport {
	t.Helper()
	id, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	transport, err := NewTransport(RelayConfig{
		RelayURL:    "https://relay.example.com",
		RoomID:      "AbCdEfGhIjKlMnOp",
		Fingerprint: strings.Repeat("a", 64),
	}, id)
	if err != nil {
		t.Fatal(err)
	}
	return transport
}

func TestPathTransportLegacyAndUnavailableReasons(t *testing.T) {
	transport := newTestPathTransport(t)
	transport.applyDiscovery(daemon.DirectInfo{}, true)
	if path := transport.ConnectionPath(); path.Mode != provider.ConnectionPathRelay || path.Reason != provider.ConnectionPathLegacyHost {
		t.Fatalf("legacy path = %+v", path)
	}

	transport.applyDiscovery(daemon.DirectInfo{Version: 1, Available: false, UnavailableReason: "disabled"}, false)
	if path := transport.ConnectionPath(); path.Mode != provider.ConnectionPathRelay || path.Reason != provider.ConnectionPathHostUnavailable {
		t.Fatalf("unavailable path = %+v", path)
	}
}

func TestNormalizeDirectInfoRejectsNonPrivateCandidates(t *testing.T) {
	info := normalizeDirectInfo(daemon.DirectInfo{
		Version:   1,
		Available: true,
		Candidates: []daemon.DirectCandidate{
			{Address: "192.168.1.20", Port: 5000},
			{Address: "fd00::20", Port: 5000},
			{Address: "127.0.0.1", Port: 5000},
			{Address: "8.8.8.8", Port: 5000},
			{Address: "169.254.1.2", Port: 5000},
			{Address: "192.168.1.20", Port: 5000},
			{Address: "not-an-ip", Port: 5000},
			{Address: "192.168.1.30", Port: 0},
		},
	})
	if !info.Available || len(info.Candidates) != 2 {
		t.Fatalf("normalized candidates = %+v", info)
	}
	if info.Candidates[0].Address != "192.168.1.20" || info.Candidates[1].Address != "fd00::20" {
		t.Fatalf("unexpected candidates: %+v", info.Candidates)
	}
	onlyInvalid := normalizeDirectInfo(daemon.DirectInfo{
		Version:    1,
		Available:  true,
		Candidates: []daemon.DirectCandidate{{Address: "127.0.0.1", Port: 5000}},
	})
	if onlyInvalid.Available || onlyInvalid.UnavailableReason == "" {
		t.Fatalf("expected loopback-only advertisement to be unavailable: %+v", onlyInvalid)
	}
}

func TestPathTransportFallbackReasonRetainedForRetry(t *testing.T) {
	transport := newTestPathTransport(t)
	transport.mu.Lock()
	transport.hasInfo = true
	transport.info = daemon.DirectInfo{
		Version:    1,
		Available:  true,
		Candidates: []daemon.DirectCandidate{{Address: "192.168.1.20", Port: 5000}},
	}
	transport.preferred = pathLAN
	transport.lastGood = transport.info.Candidates[0]
	transport.setPathLocked()
	transport.mu.Unlock()
	if path := transport.ConnectionPath(); path.Mode != provider.ConnectionPathLAN || path.Address != "192.168.1.20:5000" {
		t.Fatalf("lan path = %+v", path)
	}
	transport.recordRelayFailure(0, true)
	if path := transport.ConnectionPath(); path.Mode != provider.ConnectionPathRelay || path.Reason != provider.ConnectionPathFallback {
		t.Fatalf("fallback path = %+v", path)
	}
}

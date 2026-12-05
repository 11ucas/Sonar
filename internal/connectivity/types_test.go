package connectivity

import (
	"strings"
	"testing"
	"time"
)

func TestInviteRoundTripKeepsSecretsInFragment(t *testing.T) {
	roomID := "AbCdEfGhIjKlMnOp"
	secret := strings.Repeat("s", 43)
	fingerprint := strings.Repeat("a", 64)
	raw, err := BuildInvite("https://relay.example.com/", roomID, secret, fingerprint, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "https://relay.example.com/c/"+roomID+"#") {
		t.Fatalf("unexpected invite URL: %s", raw)
	}
	if strings.Contains(strings.SplitN(raw, "#", 2)[0], secret) {
		t.Fatalf("invitation secret leaked into URL path: %s", raw)
	}
	invite, err := ParseInvite(raw)
	if err != nil {
		t.Fatal(err)
	}
	if invite.RelayURL != "https://relay.example.com" || invite.RoomID != roomID ||
		invite.Secret != secret || invite.Fingerprint != fingerprint {
		t.Fatalf("unexpected parsed invite: %+v", invite)
	}
}

func TestInviteRejectsUnsafeOrIncompleteURLs(t *testing.T) {
	fingerprint := strings.Repeat("a", 64)
	tests := []string{
		"http://relay.example.com/c/AbCdEfGhIjKlMnOp#invite=secret&fp=" + fingerprint,
		"https://relay.example.com/not-a-room#invite=secret&fp=" + fingerprint,
		"https://relay.example.com/c/short#invite=secret&fp=" + fingerprint,
		"https://relay.example.com/c/AbCdEfGhIjKlMnOp#fp=" + fingerprint,
		"https://relay.example.com/c/AbCdEfGhIjKlMnOp#invite=secret&fp=bad",
	}
	for _, raw := range tests {
		if _, err := ParseInvite(raw); err == nil {
			t.Fatalf("expected invite to be rejected: %s", raw)
		}
	}
	if _, err := BuildInvite("https://user:pass@relay.example.com", "AbCdEfGhIjKlMnOp", "secret", fingerprint, time.Time{}); err == nil {
		t.Fatal("expected relay credentials in URL to be rejected")
	}
	if _, err := BuildInvite("https://relay.example.com", "AbCdEfGhIjKlMnOp", "secret", strings.Repeat("z", 64), time.Time{}); err == nil {
		t.Fatal("expected non-hex fingerprint to be rejected")
	}
}

func TestLoopbackHTTPRelayIsAllowedForDevelopment(t *testing.T) {
	raw, err := BuildInvite("http://127.0.0.1:8787", "AbCdEfGhIjKlMnOp", "secret", strings.Repeat("b", 64), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	invite, err := ParseInvite(raw)
	if err != nil {
		t.Fatal(err)
	}
	if invite.RelayURL != "http://127.0.0.1:8787" {
		t.Fatalf("unexpected relay URL: %s", invite.RelayURL)
	}
}

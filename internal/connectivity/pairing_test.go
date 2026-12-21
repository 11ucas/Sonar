package connectivity_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
)

type pairRelaySession struct {
	claimToken string
	publicKey  string
	ciphertext string
	expiresAt  time.Time
}

type miniPairRelay struct {
	server   *httptest.Server
	secret   string
	mu       sync.Mutex
	sessions map[string]*pairRelaySession
	next     int
}

func newMiniPairRelay(t *testing.T, secret string) *miniPairRelay {
	t.Helper()
	relay := &miniPairRelay{secret: secret, sessions: make(map[string]*pairRelaySession)}
	relay.server = httptest.NewServer(http.HandlerFunc(relay.serve))
	t.Cleanup(relay.server.Close)
	return relay
}

func (r *miniPairRelay) serve(w http.ResponseWriter, req *http.Request) {
	parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
	if len(parts) == 2 && parts[0] == "v1" && parts[1] == "pair-sessions" && req.Method == http.MethodPost {
		if r.secret != "" && req.Header.Get("X-Sonar-Host-Secret") != r.secret {
			http.Error(w, "invalid deployment password", http.StatusForbidden)
			return
		}
		var body struct {
			PublicKey string `json:"publicKey"`
		}
		_ = json.NewDecoder(req.Body).Decode(&body)
		if len(body.PublicKey) != 43 {
			http.Error(w, "invalid public key", http.StatusBadRequest)
			return
		}
		now := time.Now()
		r.mu.Lock()
		r.next++
		id := strings.Repeat("s", 20) + string(rune('a'+r.next%26))
		token := strings.Repeat("t", 30) + string(rune('a'+r.next%26))
		r.sessions[id] = &pairRelaySession{claimToken: token, publicKey: body.PublicKey, expiresAt: now.Add(connectivity.PairingSessionTTL)}
		r.mu.Unlock()
		writeTestJSON(w, http.StatusOK, map[string]any{"sessionId": id, "claimToken": token, "expiresAt": now.Add(connectivity.PairingSessionTTL).UnixMilli()})
		return
	}
	if len(parts) >= 3 && parts[0] == "v1" && parts[1] == "pair-sessions" {
		r.mu.Lock()
		session := r.sessions[parts[2]]
		r.mu.Unlock()
		if session == nil {
			http.Error(w, "pairing session not found", http.StatusNotFound)
			return
		}
		if req.Header.Get("Authorization") != "Bearer "+session.claimToken {
			http.Error(w, "invalid claim token", http.StatusForbidden)
			return
		}
		if time.Now().After(session.expiresAt) {
			http.Error(w, "pairing session expired", http.StatusGone)
			return
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(parts) == 3 && req.Method == http.MethodGet {
			if session.ciphertext == "" {
				writeTestJSON(w, http.StatusOK, map[string]any{"state": "pending"})
			} else {
				writeTestJSON(w, http.StatusOK, map[string]any{"state": "claimed", "ciphertext": session.ciphertext})
			}
			return
		}
		if len(parts) == 4 && parts[3] == "claim" && req.Method == http.MethodPut {
			var body struct {
				Ciphertext string `json:"ciphertext"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			if body.Ciphertext == "" {
				http.Error(w, "invalid ciphertext", http.StatusBadRequest)
				return
			}
			if session.ciphertext != "" {
				http.Error(w, "pairing session already claimed", http.StatusConflict)
				return
			}
			session.ciphertext = body.Ciphertext
			writeTestJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
	}
	http.NotFound(w, req)
}

func writeTestJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func testInvite(t *testing.T, relayURL, room string) string {
	t.Helper()
	invite, err := connectivity.BuildInvite(relayURL, room, "invite-secret", strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	return invite
}

func TestPairingSessionRoundTrip(t *testing.T) {
	relay := newMiniPairRelay(t, "deploy-secret")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	session, err := connectivity.CreatePairingSession(ctx, relay.server.URL, "deploy-secret", "MacBook Pro", "darwin")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(session.QRURL(), relay.server.URL+"/p/") || !strings.Contains(session.QRURL(), "#") {
		t.Fatalf("unexpected QR URL %q", session.QRURL())
	}
	qr, err := connectivity.ParsePairingQR(session.QRURL())
	if err != nil {
		t.Fatal(err)
	}
	if qr.DeviceName != "MacBook Pro" || qr.Platform != "darwin" || qr.SessionID != session.SessionID {
		t.Fatalf("unexpected QR payload %+v", qr)
	}

	inviteURL := testInvite(t, relay.server.URL, strings.Repeat("r", 20))
	go func() {
		time.Sleep(150 * time.Millisecond)
		if err := connectivity.ClaimPairingSession(ctx, qr, inviteURL); err != nil {
			t.Errorf("claim failed: %v", err)
		}
	}()
	result, err := session.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if result.InviteURL != inviteURL {
		t.Fatalf("got invite %q, want %q", result.InviteURL, inviteURL)
	}
}

func TestPairingSessionRejectsBadInput(t *testing.T) {
	relay := newMiniPairRelay(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	session, err := connectivity.CreatePairingSession(ctx, relay.server.URL, "", "PC", "linux")
	if err != nil {
		t.Fatal(err)
	}
	qr, err := connectivity.ParsePairingQR(session.QRURL())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connectivity.ParsePairingQR("https://relay.example/c/" + strings.Repeat("r", 20)); err == nil {
		t.Fatal("expected a non-pairing URL to be rejected")
	}
	if _, err := connectivity.ParsePairingQR("http://relay.example/p/" + strings.Repeat("r", 20) + "#claim=x&pk=" + strings.Repeat("A", 43)); err == nil {
		t.Fatal("expected a non-loopback HTTP relay to be rejected")
	}
	if err := connectivity.ClaimPairingSession(ctx, qr, testInvite(t, "https://other.example", strings.Repeat("r", 20))); err == nil {
		t.Fatal("expected a mismatched relay invite to be rejected")
	}
	if err := connectivity.ClaimPairingSession(ctx, qr, "not-an-invite"); err == nil {
		t.Fatal("expected an invalid invite URL to be rejected")
	}
}

func TestPairingSessionReportsExpiry(t *testing.T) {
	relay := newMiniPairRelay(t, "")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	session, err := connectivity.CreatePairingSession(ctx, relay.server.URL, "", "PC", "linux")
	if err != nil {
		t.Fatal(err)
	}
	relay.mu.Lock()
	relay.sessions[session.SessionID].expiresAt = time.Now().Add(-time.Second)
	relay.mu.Unlock()
	if _, err := session.Wait(ctx); err != connectivity.ErrPairingExpired {
		t.Fatalf("expected expiry, got %v", err)
	}
}

package remote_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
)

func TestDaemonProviderClassifiesOfflineAndDeniedErrors(t *testing.T) {
	localID, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{name: "forbidden", status: http.StatusForbidden, body: "untrusted peer certificate", want: provider.ErrHostAccessDenied},
		{name: "unauthorized", status: http.StatusUnauthorized, body: "mTLS required", want: provider.ErrHostAccessDenied},
		{name: "gateway", status: http.StatusBadGateway, body: "relay unavailable", want: provider.ErrHostOffline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, tc.body, tc.status)
			}))
			defer srv.Close()
			cfg := remote.DaemonConfig{
				HostID:      "host-" + tc.name,
				Name:        "Remote",
				Transport:   connectivity.TransportDirect,
				Endpoint:    srv.URL,
				Fingerprint: daemon.CertFingerprint(srv.Certificate().Raw),
			}
			dp := remote.NewDaemonProvider(cfg, localID)
			_, err := dp.ListDir(context.Background(), "/")
			if !errors.Is(err, tc.want) {
				t.Fatalf("ListDir error = %v, want %v", err, tc.want)
			}
			if dp.Online() {
				t.Fatal("expected provider to be marked offline after classified failure")
			}
		})
	}
}

func TestDaemonProviderClassifiesRelayHostOfflineAsOffline(t *testing.T) {
	localID, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sessions") {
			http.Error(w, `{"error":"host is offline"}`, http.StatusConflict)
			return
		}
		http.NotFound(w, r)
	}))
	defer relay.Close()
	cfg := remote.DaemonConfig{
		HostID:      "relay-offline-host",
		Name:        "Remote",
		Transport:   connectivity.TransportRelay,
		Endpoint:    relay.URL + "/c/AbCdEfGhIjKlMnOp",
		Fingerprint: strings.Repeat("a", 64),
		RelayURL:    relay.URL,
		RoomID:      "AbCdEfGhIjKlMnOp",
	}
	dp, err := remote.NewDaemonProviderWithToken(cfg, localID, "client-token")
	if err != nil {
		t.Fatal(err)
	}
	_, err = dp.ListDir(context.Background(), "/")
	if !errors.Is(err, provider.ErrHostOffline) {
		t.Fatalf("ListDir error = %v, want ErrHostOffline", err)
	}
	if dp.Online() {
		t.Fatal("expected relay-offline provider to be marked offline")
	}
}

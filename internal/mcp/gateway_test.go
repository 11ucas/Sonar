package mcp

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAllowedHTTPHost(t *testing.T) {
	for _, tc := range []struct {
		host string
		want bool
	}{
		{"127.0.0.1:19842", true},
		{"localhost:19842", true},
		{"[::1]:19842", true},
		{"127.0.0.1", true},
		{"evil.example:19842", false},
		{"127.0.0.1:1", false},
		{"0.0.0.0:19842", false},
	} {
		if got := allowedHTTPHost(tc.host, 19842); got != tc.want {
			t.Errorf("allowedHTTPHost(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestHTTPHardeningRejectsOriginAndForgedHost(t *testing.T) {
	token := "test-token"
	handler := requireBearer(hardenHTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), 19842), token)

	run := func(req *http.Request) int {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19842/mcp", nil)
	req.Host = "127.0.0.1:19842"
	req.Header.Set("Authorization", "Bearer "+token)
	if code := run(req); code != http.StatusOK {
		t.Fatalf("valid loopback request = %d", code)
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19842/mcp", nil)
	req.Host = "127.0.0.1:19842"
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Authorization", "Bearer "+token)
	if code := run(req); code != http.StatusForbidden {
		t.Fatalf("origin request = %d, want 403", code)
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19842/mcp", nil)
	req.Host = "evil.example:19842"
	req.Header.Set("Authorization", "Bearer "+token)
	if code := run(req); code != http.StatusForbidden {
		t.Fatalf("forged host request = %d, want 403", code)
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19842/mcp", nil)
	req.Host = "127.0.0.1:19842"
	if code := run(req); code != http.StatusUnauthorized {
		t.Fatalf("missing bearer request = %d, want 401", code)
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19842/mcp", nil)
	req.Host = "127.0.0.1:19842"
	req.Header.Set("Authorization", "Bearer wrong")
	if code := run(req); code != http.StatusUnauthorized {
		t.Fatalf("wrong bearer request = %d, want 401", code)
	}
}

func TestDiscoveryFileIsPrivateAndDiscoverable(t *testing.T) {
	dir := t.TempDir()
	info := DiscoveryInfo{
		PID: 1, IPCNetwork: IPCNetworkUnix, IPCAddr: filepath.Join(dir, "missing.sock"),
		Token: "secret", Version: "test", StartedAt: "2026-01-01T00:00:00Z",
	}
	data, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, DiscoveryFileName)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("discovery permissions = %o", st.Mode().Perm())
	}
	if _, ok := DiscoverGateway(dir); ok {
		t.Fatal("stale discovery with no live socket must be rejected")
	}
}

func TestHealthEndpointUsesLoopbackAddressForTCP(t *testing.T) {
	tcp := DiscoveryInfo{IPCNetwork: IPCNetworkTCP, IPCAddr: "127.0.0.1:51234"}
	if got := healthEndpoint(tcp); got != "http://127.0.0.1:51234/health" {
		t.Fatalf("tcp health endpoint = %q", got)
	}
	unix := DiscoveryInfo{IPCNetwork: IPCNetworkUnix, IPCAddr: "/tmp/mcp.sock"}
	if got := healthEndpoint(unix); got != "http://unix/health" {
		t.Fatalf("unix health endpoint = %q", got)
	}
}

func TestListenerPortReadsEphemeralPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	want := ln.Addr().(*net.TCPAddr).Port
	got, err := listenerPort(ln)
	if err != nil || got != want {
		t.Fatalf("listenerPort = %d, %v; want %d", got, err, want)
	}
	if _, err := listenerPort(nil); err == nil {
		t.Fatal("nil listener must return an error")
	}
}

func TestRequireBearerRejectsCrossOriginOnTCPIPC(t *testing.T) {
	// Windows IPC is loopback TCP, so it carries the same Origin/Host hardening
	// as the optional HTTP listener. Verify the composed chain rejects both.
	handler := requireBearer(hardenHTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), 51234), "tcp-token")

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:51234/mcp", nil)
	req.Host = "127.0.0.1:51234"
	req.Header.Set("Authorization", "Bearer tcp-token")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin TCP IPC request = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:51234/mcp", nil)
	req.Host = "127.0.0.1:51234"
	req.Header.Set("Authorization", "Bearer tcp-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid TCP IPC request = %d, want 200", rec.Code)
	}
}

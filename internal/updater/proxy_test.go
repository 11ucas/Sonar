package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// failSumsOnceTransport fails the first checksum request with a
// timeout-shaped error, then delegates everything. It simulates github.com
// being unreachable for the first attempt (the reported
// "fetch checksum: ... context deadline exceeded").
type failSumsOnceTransport struct {
	seen atomic.Bool
	base http.RoundTripper
}

func (rt *failSumsOnceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/sums") && rt.seen.CompareAndSwap(false, true) {
		return nil, fmt.Errorf("dial tcp: i/o timeout")
	}
	return rt.base.RoundTrip(req)
}

// TestApplyUpdateRetriesChecksumFetchOnTimeout reproduces the reported
// failure: the first SHA256SUMS.txt request times out and the whole update
// fails. The checksum fetch must retry and complete the install.
func TestApplyUpdateRetriesChecksumFetchOnTimeout(t *testing.T) {
	newBin := append([]byte("#!/bin/sh\necho sonar-0.3.2\n"), []byte(strings.Repeat("X", 1024))...)
	archive := makeLinuxTarGz(t, "0.3.2", newBin)
	assetName := "sonar-0.3.2-linux-amd64.tar.gz"
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v0.3.2",
				Assets: []ghAsset{
					{Name: assetName, Size: int64(len(archive)), BrowserDownloadURL: srv.URL + "/asset"},
					{Name: "SHA256SUMS.txt", Size: int64(len(sums)), BrowserDownloadURL: srv.URL + "/sums"},
				},
			})
		case "/sums":
			_, _ = w.Write([]byte(sums))
		case "/asset":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(archive)))
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	fakeExec := filepath.Join(tmp, "sonar")
	if err := os.WriteFile(fakeExec, []byte("old-binary-0.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}

	var relaunched atomic.Bool
	client := &http.Client{Transport: &failSumsOnceTransport{base: http.DefaultTransport}}

	mgr := New(Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     client,
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})

	if _, err := mgr.Check(context.Background(), true); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		t.Fatalf("ApplyUpdate failed after checksum retry: %v", err)
	}
	if !relaunched.Load() {
		t.Fatalf("expected relaunch after retried checksum fetch")
	}
}

// TestApplyUpdateChecksumFetchExceedsOldDeadline proves the checksum fetch is
// no longer capped at the old single 20s attempt: a sums endpoint that stalls
// for 21s and then answers must still complete the update.
func TestApplyUpdateChecksumFetchExceedsOldDeadline(t *testing.T) {
	newBin := []byte("new-binary-0.3.2")
	archive := makeLinuxTarGz(t, "0.3.2", newBin)
	assetName := "sonar-0.3.2-linux-amd64.tar.gz"
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v0.3.2",
				Assets: []ghAsset{
					{Name: assetName, Size: int64(len(archive)), BrowserDownloadURL: srv.URL + "/asset"},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/sums"},
				},
			})
		case "/sums":
			time.Sleep(21 * time.Second)
			_, _ = w.Write([]byte(sums))
		case "/asset":
			_, _ = w.Write(archive)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	fakeExec := filepath.Join(tmp, "sonar")
	_ = os.WriteFile(fakeExec, []byte("old"), 0o755)

	mgr := New(Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() {},
	})
	if _, err := mgr.Check(context.Background(), true); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- mgr.ApplyUpdate(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ApplyUpdate failed with slow checksum endpoint: %v", err)
		}
	case <-time.After(40 * time.Second):
		t.Fatalf("ApplyUpdate did not finish within 40s")
	}
}

// TestProxyForURLPrefersEnvThenSystem verifies proxy resolution in the
// updater: explicit environment proxies win, the system-proxy hook is the
// fallback, and loopback targets bypass any proxy.
func TestProxyForURLPrefersEnvThenSystem(t *testing.T) {
	restore := setSystemProxyForTest(func(req *http.Request) (*url.URL, error) {
		return &url.URL{Scheme: "http", Host: "127.0.0.1:7897"}, nil
	})
	defer restore()

	mgr := New(Options{CurrentVersion: "0.3.0", GOOS: "linux", GOARCH: "amd64"})
	mgr.envProxy = func(*http.Request) (*url.URL, error) { return nil, nil }

	req := httptest.NewRequest(http.MethodGet, "https://github.com/11ucas/Sonar/releases/download/v1/SHA256SUMS.txt", nil)
	got, err := mgr.proxyForURL(req)
	if err != nil {
		t.Fatalf("proxyForURL: %v", err)
	}
	if got == nil || got.Host != "127.0.0.1:7897" {
		t.Fatalf("expected system proxy 127.0.0.1:7897, got %v", got)
	}

	// Env proxy wins over the system hook.
	mgr.envProxy = func(*http.Request) (*url.URL, error) {
		return &url.URL{Scheme: "http", Host: "127.0.0.1:9999"}, nil
	}
	got, err = mgr.proxyForURL(req)
	if err != nil {
		t.Fatalf("proxyForURL with env: %v", err)
	}
	if got == nil || got.Host != "127.0.0.1:9999" {
		t.Fatalf("expected env proxy 127.0.0.1:9999, got %v", got)
	}

	// Loopback targets bypass proxies entirely.
	loopReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:1234/sums", nil)
	got, err = mgr.proxyForURL(loopReq)
	if err != nil {
		t.Fatalf("proxyForURL loopback: %v", err)
	}
	if got != nil {
		t.Fatalf("loopback must bypass proxy, got %v", got)
	}
}

func TestHostBypassedMatchesExceptionsList(t *testing.T) {
	exceptions := []string{"*.local", "169.254/16", "10.0.0.0/8", "example.com", "<local>"}
	cases := []struct {
		host string
		want bool
	}{
		{"printer.local", true},
		{"169.254.1.2", true},
		{"10.3.4.5", true},
		{"api.example.com", true},
		{"example.com", true},
		{"notexample.com", false},
		{"example.com.evil.com", false},
		{"printer", true}, // <local>: bare hostname without a dot
		{"foo.bar", false},
		{"192.168.1.5", false},
	}
	for _, tc := range cases {
		if got := hostBypassed(tc.host, exceptions); got != tc.want {
			t.Errorf("hostBypassed(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestDefaultHTTPTransportConfiguresTimeouts(t *testing.T) {
	tr := defaultHTTPTransport()
	if tr.DialContext == nil {
		t.Fatalf("expected defaultHTTPTransport to configure DialContext")
	}
	if tr.TLSHandshakeTimeout != defaultTLSHandshakeTimeout {
		t.Fatalf("TLSHandshakeTimeout = %v, want %v", tr.TLSHandshakeTimeout, defaultTLSHandshakeTimeout)
	}
}

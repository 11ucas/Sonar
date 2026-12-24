package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestDaemonHashStrongWhenCapabilityAdvertised(t *testing.T) {
	digest := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/fs/hash" || r.URL.Query().Get("path") != "/file.bin" {
			t.Errorf("unexpected request %s %s", r.URL.Path, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(provider.HashResult{
			Algorithm: provider.HashAlgorithmSHA256, Digest: digest, Size: 5,
			Confidence: provider.HashConfidenceStrong, Reason: "remote",
		})
	}))
	defer server.Close()

	p := &DaemonProvider{
		cfg:    DaemonConfig{HostID: "remote-hash", Endpoint: server.URL},
		client: server.Client(),
		caps:   provider.Capabilities{Readable: true, Hash: true},
	}
	res, err := p.Hash(context.Background(), "/file.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Strong() || res.Digest != digest || res.Algorithm != provider.HashAlgorithmSHA256 {
		t.Fatalf("unexpected daemon hash result: %+v", res)
	}
}

func TestDaemonHashLegacyCapabilityFallsBackWeak(t *testing.T) {
	mod := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	hashCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/fs/hash":
			hashCalls++
			http.Error(w, "not found", http.StatusNotFound)
		case "/v1/fs/stat":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(provider.Entry{Path: "/legacy.bin", Size: 88, ModTime: mod})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	p := &DaemonProvider{
		cfg:    DaemonConfig{HostID: "legacy-hash", Endpoint: server.URL},
		client: server.Client(),
		caps:   provider.Capabilities{Readable: true},
	}
	res, err := p.Hash(context.Background(), "/legacy.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Weak() || res.Algorithm != provider.HashAlgorithmSizeMtime || res.Confidence != provider.HashConfidenceWeak ||
		res.Size != 88 || !res.ModTime.Equal(mod) || !strings.Contains(res.Reason, "does not advertise") {
		t.Fatalf("unexpected legacy weak hash: %+v", res)
	}
	if hashCalls != 0 {
		t.Fatalf("legacy host must not be probed for hash endpoint, got %d calls", hashCalls)
	}
}

func TestDaemonHashEndpointUnavailableFallsBackWeak(t *testing.T) {
	mod := time.Date(2026, 12, 25, 12, 30, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/fs/hash":
			http.Error(w, "not implemented", http.StatusNotImplemented)
		case "/v1/fs/stat":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(provider.Entry{Path: "/file.bin", Size: 77, ModTime: mod})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	p := &DaemonProvider{
		cfg:    DaemonConfig{HostID: "old-daemon", Endpoint: server.URL},
		client: server.Client(),
		caps:   provider.Capabilities{Readable: true, Hash: true},
	}
	res, err := p.Hash(context.Background(), "/file.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Weak() || res.Size != 77 || !res.ModTime.Equal(mod) ||
		!strings.Contains(res.Reason, "501") || !strings.Contains(res.Reason, "unavailable") {
		t.Fatalf("unexpected weak fallback after 501: %+v", res)
	}
}

package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReleaseManifestDefaultsAndOverrides(t *testing.T) {
	t.Setenv("SONAR_UPDATE_MANIFEST_URL", "")
	t.Setenv("SONAR_UPDATE_API_URL", "")
	t.Setenv("SONAR_UPDATE_RELEASES_URL", "")
	t.Setenv("SONAR_ALPHA_INDEX_URL", "")

	mgr := New(Options{})
	if mgr.opts.ReleaseManifestURL != DefaultReleaseManifestURL {
		t.Fatalf("default release manifest URL = %q, want %q", mgr.opts.ReleaseManifestURL, DefaultReleaseManifestURL)
	}
	if mgr.opts.AlphaIndexURL != DefaultAlphaIndexURL {
		t.Fatalf("default alpha index URL = %q, want %q", mgr.opts.AlphaIndexURL, DefaultAlphaIndexURL)
	}
	if !strings.HasPrefix(DefaultReleaseManifestURL, DefaultCDNBaseURL+"/") {
		t.Fatalf("manifest URL %q is not on CDN base %q", DefaultReleaseManifestURL, DefaultCDNBaseURL)
	}
	if !strings.HasPrefix(DefaultAlphaIndexURL, DefaultCDNBaseURL+"/") {
		t.Fatalf("alpha index URL %q is not on CDN base %q", DefaultAlphaIndexURL, DefaultCDNBaseURL)
	}

	const custom = "https://cdn.example.test/releases/latest.json"
	t.Setenv("SONAR_UPDATE_MANIFEST_URL", custom)
	mgr = New(Options{})
	if mgr.opts.ReleaseManifestURL != custom {
		t.Fatalf("overridden release manifest URL = %q, want %q", mgr.opts.ReleaseManifestURL, custom)
	}
}

func TestCheckAndApplyViaCDNManifest(t *testing.T) {
	newBin := append([]byte("#!/bin/sh\necho sonar-0.4.8\n"), bytes.Repeat([]byte("C"), 64*1024)...)
	archive := makeLinuxTarGz(t, "0.4.8", newBin)
	assetName := "sonar-0.4.8-linux-amd64.tar.gz"
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var manifestHits, assetHits, sumsHits, githubHits atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest.json":
			manifestHits.Add(1)
			manifest := releaseManifest{
				SchemaVersion: 1,
				Channel:       "stable",
				Version:       "0.4.8",
				Tag:           "v0.4.8",
				ReleaseURL:    "https://github.com/11ucas/Sonar/releases/tag/v0.4.8",
				ChecksumsURL:  "/releases/v0.4.8/SHA256SUMS.txt",
				Assets: []releaseManifestAsset{
					{
						Name: assetName,
						Size: int64(len(archive)),
						URL:  "/releases/v0.4.8/" + assetName,
					},
				},
			}
			_ = json.NewEncoder(w).Encode(manifest)
		case "/releases/v0.4.8/SHA256SUMS.txt":
			sumsHits.Add(1)
			_, _ = w.Write([]byte(sums))
		case "/releases/v0.4.8/" + assetName:
			assetHits.Add(1)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(archive)))
			_, _ = w.Write(archive)
		default:
			githubHits.Add(1)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	fakeExec := filepath.Join(tmp, "sonar")
	if err := os.WriteFile(fakeExec, []byte("old-binary-0.4.7"), 0o755); err != nil {
		t.Fatal(err)
	}

	mgr := New(Options{
		CurrentVersion:     "0.4.7",
		ReleaseManifestURL: srv.URL + "/releases/latest.json",
		ReleasesURL:        srv.URL + "/11ucas/Sonar/releases/latest",
		APIURL:             srv.URL + "/api/latest",
		GOOS:               "linux",
		GOARCH:             "amd64",
		HTTPClient:         srv.Client(),
		ReloadDelay:        -1,
		ExecPathFn:         func() (string, error) { return fakeExec, nil },
	})

	rel, err := mgr.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if rel == nil || rel.Version != "0.4.8" || rel.Tag != "v0.4.8" {
		t.Fatalf("unexpected release: %+v", rel)
	}
	wantAssetURL := srv.URL + "/releases/v0.4.8/" + assetName
	if rel.AssetURL != wantAssetURL {
		t.Fatalf("AssetURL = %q, want %q", rel.AssetURL, wantAssetURL)
	}
	wantSumURL := srv.URL + "/releases/v0.4.8/SHA256SUMS.txt"
	if rel.ChecksumURL != wantSumURL {
		t.Fatalf("ChecksumURL = %q, want %q", rel.ChecksumURL, wantSumURL)
	}
	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		t.Fatalf("ApplyUpdate failed: %v", err)
	}
	if manifestHits.Load() != 1 || sumsHits.Load() != 1 || assetHits.Load() != 1 {
		t.Fatalf("unexpected CDN hits: manifest=%d sums=%d asset=%d", manifestHits.Load(), sumsHits.Load(), assetHits.Load())
	}
	if githubHits.Load() != 0 {
		t.Fatalf("GitHub fallback should not be called, got %d hits", githubHits.Load())
	}
	got, err := os.ReadFile(fakeExec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, newBin) {
		t.Fatalf("replaced binary mismatch")
	}
}

func TestFetchLatestReleaseFallsBackToGitHubWhenManifestFails(t *testing.T) {
	ver := "0.4.8"
	assetName := "Sonar-0.4.8-darwin-arm64.zip"
	sums := fmt.Sprintf("%s  %s\n", strings.Repeat("a", 64), assetName)

	var manifestHits, redirectHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest.json":
			manifestHits.Add(1)
			http.Error(w, "cdn unavailable", http.StatusServiceUnavailable)
		case "/11ucas/Sonar/releases/latest":
			redirectHits.Add(1)
			http.Redirect(w, r, "/11ucas/Sonar/releases/tag/v"+ver, http.StatusFound)
		case "/11ucas/Sonar/releases/download/v" + ver + "/SHA256SUMS.txt":
			_, _ = w.Write([]byte(sums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion:     "0.4.7",
		ReleaseManifestURL: srv.URL + "/releases/latest.json",
		ReleasesURL:        srv.URL + "/11ucas/Sonar/releases/latest",
		GOOS:               "darwin",
		GOARCH:             "arm64",
		HTTPClient:         srv.Client(),
	})

	rel, err := mgr.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check with manifest fallback failed: %v", err)
	}
	if rel == nil || rel.Version != ver {
		t.Fatalf("expected fallback release %s, got %+v", ver, rel)
	}
	if !strings.Contains(rel.AssetURL, "/11ucas/Sonar/releases/download/v"+ver+"/"+assetName) {
		t.Fatalf("expected GitHub asset URL after fallback, got %q", rel.AssetURL)
	}
	if manifestHits.Load() != 1 || redirectHits.Load() != 1 {
		t.Fatalf("unexpected hits: manifest=%d redirect=%d", manifestHits.Load(), redirectHits.Load())
	}
}

func TestFetchLatestReleaseManifestRejectsUnsupportedSchema(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/latest.json" {
			_, _ = w.Write([]byte(`{"schema_version":99,"version":"0.4.8","assets":[]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion:     "0.4.7",
		ReleaseManifestURL: srv.URL + "/releases/latest.json",
		GOOS:               "linux",
		GOARCH:             "amd64",
		HTTPClient:         srv.Client(),
	})
	if _, err := mgr.fetchLatestReleaseFromManifest(context.Background(), srv.URL+"/releases/latest.json"); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Fatalf("expected schema error, got %v", err)
	}
}

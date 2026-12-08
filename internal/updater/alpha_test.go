package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSelectLatestAlphaPerSlug(t *testing.T) {
	older := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	linux := func(ver string) ghAsset {
		return ghAsset{Name: "sonar-" + ver + "-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.test/" + ver}
	}
	sums := ghAsset{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.test/sums"}

	got := selectLatestAlphas([]ghRelease{
		{
			TagName:     "v0.3.30-alpha.demo.aaa1111",
			Prerelease:  true,
			PublishedAt: older,
			Assets:      []ghAsset{linux("0.3.30-alpha.demo.aaa1111"), sums},
		},
		{
			TagName:     "v0.3.30-alpha.demo.abc1234",
			Prerelease:  true,
			PublishedAt: newer,
			Assets:      []ghAsset{linux("0.3.30-alpha.demo.abc1234"), sums},
		},
		{
			TagName:     "v0.3.30-alpha.other.deadbee",
			Prerelease:  true,
			PublishedAt: older.Add(time.Hour),
			Assets:      []ghAsset{linux("0.3.30-alpha.other.deadbee"), sums},
		},
		{
			TagName:    "v0.3.30-alpha.darwin-only.cafebabe",
			Prerelease: true,
			Assets: []ghAsset{
				{Name: "Sonar-0.3.30-alpha.darwin-only.cafebabe-darwin-arm64.zip", BrowserDownloadURL: "https://example.test/mac"},
				sums,
			},
		},
		{
			TagName:     "v0.3.30-alpha.draft.bbbbbbb",
			Draft:       true,
			Prerelease:  true,
			PublishedAt: newer.Add(time.Hour),
			Assets:      []ghAsset{linux("0.3.30-alpha.draft.bbbbbbb"), sums},
		},
		{
			TagName:    "v0.3.29",
			Prerelease: false,
			Assets:     []ghAsset{linux("0.3.29"), sums},
		},
		{
			TagName:    "v0.3.30-beta.1",
			Prerelease: true,
			Assets:     []ghAsset{linux("0.3.30-beta.1"), sums},
		},
		{
			TagName:     "v0.3.30-alpha.nosum.ccc3333",
			Prerelease:  true,
			PublishedAt: newer,
			Assets:      []ghAsset{linux("0.3.30-alpha.nosum.ccc3333")},
		},
	}, "linux", "amd64")

	if len(got) != 2 {
		t.Fatalf("expected 2 alphas, got %+v", got)
	}
	if got[0].Version != "0.3.30-alpha.demo.abc1234" {
		t.Fatalf("newest row = %s", got[0].Version)
	}
	if got[1].Version != "0.3.30-alpha.other.deadbee" {
		t.Fatalf("second row = %s", got[1].Version)
	}
}

func TestLoadAlphasPaginatesAndKeepsNewest(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/11ucas/Sonar/releases" {
			http.NotFound(w, r)
			return
		}
		sums := ghAsset{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/sums"}
		page := r.URL.Query().Get("page")
		var batch []ghRelease
		if page == "1" {
			batch = make([]ghRelease, releasesPerPage)
			for i := range batch {
				ver := fmt.Sprintf("0.3.30-alpha.page-%02d.aaa1111", i)
				if i == 0 {
					ver = "0.3.30-alpha.demo.aaa1111"
				}
				batch[i] = ghRelease{
					TagName:     "v" + ver,
					Prerelease:  true,
					PublishedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
					Assets: []ghAsset{
						{Name: "sonar-" + ver + "-linux-amd64.tar.gz", BrowserDownloadURL: srv.URL + "/old"},
						sums,
					},
				}
			}
		} else {
			ver := "0.3.30-alpha.demo.abc1234"
			batch = []ghRelease{{
				TagName:     "v" + ver,
				Prerelease:  true,
				PublishedAt: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
				Assets: []ghAsset{
					{Name: "sonar-" + ver + "-linux-amd64.tar.gz", BrowserDownloadURL: srv.URL + "/new"},
					sums,
				},
			}}
		}
		_ = json.NewEncoder(w).Encode(batch)
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: "0.3.30-alpha.demo.aaa1111",
		APIURL:         srv.URL + "/repos/11ucas/Sonar/releases/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
	})
	got, err := mgr.LoadAlphas(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var demo ReleaseInfo
	found := false
	for _, rel := range got {
		if rel.Version == "0.3.30-alpha.demo.abc1234" {
			demo = rel
			found = true
		}
		if rel.Version == "0.3.30-alpha.demo.aaa1111" {
			t.Fatal("older sha of the same feature was kept")
		}
	}
	if !found || demo.AssetURL != srv.URL+"/new" {
		t.Fatalf("latest demo alpha = %+v", demo)
	}
}

func TestLoadAlphasUsesStaticIndexWithoutAPI(t *testing.T) {
	older := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	linux := func(ver string) ghAsset {
		return ghAsset{Name: "sonar-" + ver + "-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.test/" + ver}
	}
	sums := ghAsset{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.test/sums"}

	var apiHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/alphas.json":
			_ = json.NewEncoder(w).Encode(alphaIndexManifest{
				SchemaVersion: alphaIndexSchema,
				GeneratedAt:   newer,
				Releases: []ghRelease{
					{
						TagName:     "v0.3.30-alpha.demo.aaa1111",
						Prerelease:  true,
						PublishedAt: older,
						Assets:      []ghAsset{linux("0.3.30-alpha.demo.aaa1111"), sums},
					},
					{
						TagName:     "v0.3.30-alpha.demo.abc1234",
						Prerelease:  true,
						PublishedAt: newer,
						Assets:      []ghAsset{linux("0.3.30-alpha.demo.abc1234"), sums},
					},
					{
						TagName:     "v0.3.30-alpha.other.deadbee",
						Prerelease:  true,
						PublishedAt: older.Add(time.Hour),
						Assets:      []ghAsset{linux("0.3.30-alpha.other.deadbee"), sums},
					},
				},
			})
		case "/repos/11ucas/Sonar/releases":
			apiHits.Add(1)
			http.Error(w, "should not be called", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: "0.3.30-alpha.demo.abc1234",
		APIURL:         srv.URL + "/repos/11ucas/Sonar/releases/latest",
		AlphaIndexURL:  srv.URL + "/alphas.json",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
	})
	got, err := mgr.LoadAlphas(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 alphas from static index, got %+v", got)
	}
	if got[0].Version != "0.3.30-alpha.demo.abc1234" {
		t.Fatalf("newest demo alpha = %+v", got[0])
	}
	if apiHits.Load() != 0 {
		t.Fatalf("static index success still called GitHub API %d times", apiHits.Load())
	}
}

func TestLoadAlphasFallsBackToAPI(t *testing.T) {
	ver := "0.3.30-alpha.demo.abc1234"
	tests := []struct {
		name  string
		index http.HandlerFunc
	}{
		{
			name: "index missing",
			index: func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			},
		},
		{
			name: "index malformed",
			index: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("{"))
			},
		},
		{
			name: "index schema mismatch",
			index: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"schema_version":2,"releases":[]}`))
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var apiHits atomic.Int32
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/alphas.json":
					tc.index(w, r)
				case "/repos/11ucas/Sonar/releases":
					apiHits.Add(1)
					_ = json.NewEncoder(w).Encode([]ghRelease{{
						TagName:     "v" + ver,
						Prerelease:  true,
						PublishedAt: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
						Assets: []ghAsset{
							{Name: "sonar-" + ver + "-linux-amd64.tar.gz", BrowserDownloadURL: srv.URL + "/asset"},
							{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/sums"},
						},
					}})
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			mgr := New(Options{
				CurrentVersion: ver,
				APIURL:         srv.URL + "/repos/11ucas/Sonar/releases/latest",
				AlphaIndexURL:  srv.URL + "/alphas.json",
				GOOS:           "linux",
				GOARCH:         "amd64",
				HTTPClient:     srv.Client(),
			})
			got, err := mgr.LoadAlphas(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Version != ver {
				t.Fatalf("API fallback alphas = %+v", got)
			}
			if apiHits.Load() != 1 {
				t.Fatalf("expected one GitHub API fallback request, got %d", apiHits.Load())
			}
		})
	}
}

func TestAlphaIndexURLDefaultsAndOverrides(t *testing.T) {
	t.Setenv("SONAR_UPDATE_API_URL", "")
	t.Setenv("SONAR_UPDATE_RELEASES_URL", "")
	t.Setenv("SONAR_ALPHA_INDEX_URL", "")

	mgr := New(Options{})
	if mgr.opts.AlphaIndexURL != DefaultAlphaIndexURL {
		t.Fatalf("default alpha index URL = %q", mgr.opts.AlphaIndexURL)
	}

	const custom = "https://example.test/alphas.json"
	t.Setenv("SONAR_ALPHA_INDEX_URL", custom)
	mgr = New(Options{})
	if mgr.opts.AlphaIndexURL != custom {
		t.Fatalf("overridden alpha index URL = %q", mgr.opts.AlphaIndexURL)
	}
}

func TestLoadAlphasKeepsPreviousListWhenBothSourcesFail(t *testing.T) {
	ver := "0.3.30-alpha.demo.abc1234"
	reset := time.Date(2026, 12, 8, 2, 48, 54, 0, time.UTC)
	var fail atomic.Bool
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/alphas.json":
			if fail.Load() {
				http.Error(w, "index unavailable", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(alphaIndexManifest{
				SchemaVersion: alphaIndexSchema,
				GeneratedAt:   reset.Add(-time.Hour),
				Releases: []ghRelease{{
					TagName:     "v" + ver,
					Prerelease:  true,
					PublishedAt: reset.Add(-time.Hour),
					Assets: []ghAsset{
						{Name: "sonar-" + ver + "-linux-amd64.tar.gz", BrowserDownloadURL: srv.URL + "/asset"},
						{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/sums"},
					},
				}},
			})
		case "/repos/11ucas/Sonar/releases":
			if fail.Load() {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
				http.Error(w, "rate limited", http.StatusForbidden)
				return
			}
			http.Error(w, "should not be called", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: ver,
		APIURL:         srv.URL + "/repos/11ucas/Sonar/releases/latest",
		AlphaIndexURL:  srv.URL + "/alphas.json",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
	})
	if _, err := mgr.LoadAlphas(context.Background()); err != nil {
		t.Fatal(err)
	}

	fail.Store(true)
	got, err := mgr.LoadAlphas(context.Background())
	if err == nil {
		t.Fatal("expected both data sources to fail")
	}
	if len(got) != 1 || got[0].Version != ver {
		t.Fatalf("previous alpha list was not preserved: %+v", got)
	}
	st := mgr.State()
	if len(st.Alphas) != 1 || st.Alphas[0].Version != ver || st.AlphasErr == "" {
		t.Fatalf("unexpected updater state: %+v", st)
	}
	for _, want := range []string{
		"alpha index unavailable",
		"GitHub API rate limit exceeded",
		"resets at " + reset.Format(time.RFC3339),
	} {
		if !strings.Contains(st.AlphasErr, want) {
			t.Fatalf("error %q does not contain %q", st.AlphasErr, want)
		}
	}
}

func TestManualCheckOffersOlderStableWithoutBadge(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ghRelease{
			TagName: "v0.3.29",
			HTMLURL: srv.URL + "/tag/v0.3.29",
			Assets: []ghAsset{
				{Name: "sonar-0.3.29-linux-amd64.tar.gz", BrowserDownloadURL: srv.URL + "/asset"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL + "/sums"},
			},
		})
	}))
	defer srv.Close()

	opts := Options{
		CurrentVersion: "0.3.30-alpha.demo.abc1234",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
	}
	auto := New(opts)
	if rel, err := auto.Check(context.Background(), false); err != nil || rel != nil {
		t.Fatalf("auto check rel=%+v err=%v", rel, err)
	}
	if auto.State().HasUpdate() || auto.State().StableOffer != nil {
		t.Fatalf("background check offered a downgrade: %+v", auto.State())
	}

	manual := New(opts)
	if rel, err := manual.Check(context.Background(), true); err != nil || rel != nil {
		t.Fatalf("manual check rel=%+v err=%v", rel, err)
	}
	st := manual.State()
	if st.HasUpdate() || st.Upgrade || st.Status != StatusUpToDate {
		t.Fatalf("manual downgrade lit the badge: %+v", st)
	}
	if st.StableOffer == nil || st.StableOffer.Version != "0.3.29" {
		t.Fatalf("stable offer = %+v", st.StableOffer)
	}
}

func TestSameNumberStableStillCountsAsUpgrade(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ghRelease{
			TagName: "v0.3.29",
			Assets: []ghAsset{
				{Name: "sonar-0.3.29-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.test/asset"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example.test/sums"},
			},
		})
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: "0.3.29-alpha.demo.abc1234",
		APIURL:         srv.URL,
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
	})
	rel, err := mgr.Check(context.Background(), false)
	if err != nil || rel == nil || !mgr.State().HasUpdate() {
		t.Fatalf("expected same-number stable to be an upgrade, rel=%+v err=%v state=%+v", rel, err, mgr.State())
	}
}

func TestSwitchToInstallsOlderAlpha(t *testing.T) {
	ver := "0.3.30-alpha.other.deadbee"
	assetName := "sonar-" + ver + "-linux-amd64.tar.gz"
	payload := []byte("alpha-other-binary")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\n")
	body = append(body, payload...)
	if err := tw.WriteHeader(&tar.Header{Name: "sonar-" + ver + "-linux-amd64/bin/sonar", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := buf.Bytes()
	sum := sha256Hex(archive)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sums":
			fmt.Fprintf(w, "%s  %s\n", sum, assetName)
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
	if err := os.WriteFile(fakeExec, []byte("current-alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	var relaunched atomic.Bool
	mgr := New(Options{
		CurrentVersion: "0.3.30-alpha.demo.abc1234",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})
	rel := &ReleaseInfo{
		Version:     ver,
		Tag:         "v" + ver,
		AssetName:   assetName,
		AssetURL:    srv.URL + "/asset",
		ChecksumURL: srv.URL + "/sums",
		AssetSize:   int64(len(archive)),
	}
	if mgr.State().HasUpdate() {
		t.Fatal("badge lit before any install")
	}
	done := make(chan error, 1)
	go func() { done <- mgr.applyUpdate(context.Background(), rel) }()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !relaunched.Load() {
		t.Fatal("expected relaunch")
	}
	got, err := os.ReadFile(fakeExec)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("installed bytes mismatch, err=%v", err)
	}
	if mgr.State().HasUpdate() {
		t.Fatalf("switching alphas lit the stable-upgrade badge: %+v", mgr.State())
	}
}

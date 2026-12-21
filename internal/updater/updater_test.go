package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestUpdaterDefaultsUseGitHub(t *testing.T) {
	t.Setenv("SONAR_UPDATE_API_URL", "")
	t.Setenv("SONAR_UPDATE_RELEASES_URL", "")
	t.Setenv("SONAR_ALPHA_INDEX_URL", "")

	mgr := New(Options{})
	if mgr.opts.APIURL != DefaultAPIURL {
		t.Fatalf("default API URL = %q, want %q", mgr.opts.APIURL, DefaultAPIURL)
	}
	if mgr.opts.ReleasesURL != DefaultReleasesURL {
		t.Fatalf("default releases URL = %q, want %q", mgr.opts.ReleasesURL, DefaultReleasesURL)
	}
	if mgr.opts.AlphaIndexURL != DefaultAlphaIndexURL {
		t.Fatalf("default alpha index URL = %q, want %q", mgr.opts.AlphaIndexURL, DefaultAlphaIndexURL)
	}
	if !strings.HasPrefix(DefaultAlphaIndexURL, "https://raw.githubusercontent.com/"+DefaultRepo+"/alpha-builds/") {
		t.Fatalf("default alpha index URL %q is not hosted on GitHub", DefaultAlphaIndexURL)
	}
	for _, rawURL := range []string{mgr.opts.APIURL, mgr.opts.ReleasesURL, mgr.opts.AlphaIndexURL} {
		if strings.Contains(rawURL, "r2.mysonar.app") {
			t.Fatalf("default updater URL %q still points at Cloudflare R2", rawURL)
		}
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		cur  string
		cand string
		want bool
	}{
		{"0.3.0", "0.3.1", true},
		{"0.3.0", "v0.3.1", true},
		{"v0.3.1", "v0.3.1", false},
		{"0.3.2", "0.3.1", false},
		{"0.3.0-dev", "0.3.0", true},
		{"0.3.0-alpha.feat.1234567", "0.3.0", true},
		{"0.3.0-dev", "0.2.9", false},
		{"0.3.0", "0.4.0", true},
		{"0.3.0", "1.0.0", true},
		{"1.0.0", "0.9.9", false},
		{"dev", "0.3.1", true},
		{"0.3.0", "not-a-ver", false},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.cur, tc.cand); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.cur, tc.cand, got, tc.want)
		}
	}
}

func TestExpectedAssetName(t *testing.T) {
	cases := []struct {
		ver, goos, goarch, want string
	}{
		{"0.3.1", "darwin", "arm64", "Sonar-0.3.1-darwin-arm64.zip"},
		{"v0.3.1", "darwin", "amd64", "Sonar-0.3.1-darwin-amd64.zip"},
		{"0.3.1", "linux", "amd64", "sonar-0.3.1-linux-amd64.tar.gz"},
		{"0.3.1", "linux", "arm64", "sonar-0.3.1-linux-arm64.tar.gz"},
	}
	for _, tc := range cases {
		got, err := ExpectedAssetName(tc.ver, tc.goos, tc.goarch)
		if err != nil {
			t.Fatalf("ExpectedAssetName(%q,%q,%q) unexpected err: %v", tc.ver, tc.goos, tc.goarch, err)
		}
		if got != tc.want {
			t.Errorf("ExpectedAssetName(%q,%q,%q) = %q, want %q", tc.ver, tc.goos, tc.goarch, got, tc.want)
		}
	}
}

func TestParseChecksumForAsset(t *testing.T) {
	h1 := strings.Repeat("a", 64)
	h2 := strings.Repeat("b", 64)
	manifest := fmt.Sprintf("%s  Sonar-0.3.2-darwin-arm64.zip\n%s *sonar-0.3.2-linux-amd64.tar.gz\n", h1, h2)

	got, err := ParseChecksumForAsset(strings.NewReader(manifest), "sonar-0.3.2-linux-amd64.tar.gz")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != h2 {
		t.Fatalf("got %q, want %q", got, h2)
	}
	if _, err := ParseChecksumForAsset(strings.NewReader(manifest), "missing.tar.gz"); err == nil {
		t.Fatalf("expected error for missing asset")
	}
}

func makeLinuxTarGz(t *testing.T, ver string, binContent []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	name := fmt.Sprintf("sonar-%s-linux-amd64/bin/sonar", ver)
	if err := tw.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o755,
		Size:     int64(len(binContent)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binContent); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeDarwinAppZip(t *testing.T, binContent []byte, plistContent string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addFile := func(name string, content []byte, mode os.FileMode) {
		hdr := &zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}

	addFile("Sonar.app/Contents/Info.plist", []byte(plistContent), 0o644)
	addFile("Sonar.app/Contents/MacOS/sonar", binContent, 0o755)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestEndToEndLinuxUpdateAndReload(t *testing.T) {
	newBin := append([]byte("#!/bin/sh\necho sonar-0.3.2\n"), bytes.Repeat([]byte("X"), 128*1024)...)
	archive := makeLinuxTarGz(t, "0.3.2", newBin)
	assetName := "sonar-0.3.2-linux-amd64.tar.gz"
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v0.3.2",
				HTMLURL: "https://github.com/11ucas/Sonar/releases/tag/v0.3.2",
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
	var mu sync.Mutex
	var statuses []Status
	var sawProgress bool

	mgr := New(Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})
	mgr.Subscribe(func(st State) {
		mu.Lock()
		statuses = append(statuses, st.Status)
		if st.Status == StatusDownloading && st.Progress > 0 {
			sawProgress = true
		}
		mu.Unlock()
	})

	rel, err := mgr.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if rel == nil || rel.Version != "0.3.2" {
		t.Fatalf("expected release 0.3.2, got %+v", rel)
	}
	if !mgr.State().HasUpdate() {
		t.Fatalf("expected HasUpdate()=true")
	}

	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		t.Fatalf("ApplyUpdate failed: %v", err)
	}
	if !relaunched.Load() {
		t.Fatalf("expected RelaunchFn to be invoked after install")
	}

	gotBytes, err := os.ReadFile(fakeExec)
	if err != nil {
		t.Fatalf("read replaced binary: %v", err)
	}
	if !bytes.Equal(gotBytes, newBin) {
		t.Fatalf("replaced binary content mismatch (len got=%d want=%d)", len(gotBytes), len(newBin))
	}
	if info, err := os.Stat(fakeExec); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable permissions on replaced binary, mode=%v err=%v", info.Mode(), err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !sawProgress {
		t.Fatalf("expected progress > 0 notifications during download")
	}
	wantOrder := []Status{StatusChecking, StatusAvailable, StatusDownloading, StatusInstalling, StatusRestarting}
	idx := 0
	for _, s := range statuses {
		if idx < len(wantOrder) && s == wantOrder[idx] {
			idx++
		}
	}
	if idx != len(wantOrder) {
		t.Fatalf("expected status sequence %v, observed %v", wantOrder, statuses)
	}
}

func TestEndToEndDarwinAppBundleReplace(t *testing.T) {
	newBin := []byte("new-darwin-arm64-binary-0.3.2")
	newPlist := "<plist>0.3.2</plist>"
	archive := makeDarwinAppZip(t, newBin, newPlist)
	assetName := "Sonar-0.3.2-darwin-arm64.zip"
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
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Create a fake /Applications/Sonar.app bundle tree
	tmp := t.TempDir()
	appDir := filepath.Join(tmp, "Sonar.app")
	binPath := filepath.Join(appDir, "Contents", "MacOS", "sonar")
	plistPath := filepath.Join(appDir, "Contents", "Info.plist")
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binPath, []byte("old-0.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plistPath, []byte("<plist>0.3.0</plist>"), 0o644); err != nil {
		t.Fatal(err)
	}

	var relaunched atomic.Bool
	mgr := New(Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL + "/latest",
		GOOS:           "darwin",
		GOARCH:         "arm64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return binPath, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})

	if _, err := mgr.Check(context.Background(), false); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		t.Fatalf("ApplyUpdate failed: %v", err)
	}
	if !relaunched.Load() {
		t.Fatalf("expected relaunch callback on darwin")
	}

	gotBin, err := os.ReadFile(binPath)
	if err != nil || !bytes.Equal(gotBin, newBin) {
		t.Fatalf("expected replaced macOS binary, got %q err=%v", string(gotBin), err)
	}
	gotPlist, err := os.ReadFile(plistPath)
	if err != nil || string(gotPlist) != newPlist {
		t.Fatalf("expected replaced Info.plist, got %q err=%v", string(gotPlist), err)
	}
}

func TestChecksumMismatchRejectsUpdate(t *testing.T) {
	archive := makeLinuxTarGz(t, "0.3.2", []byte("corrupted-or-tampered"))
	assetName := "sonar-0.3.2-linux-amd64.tar.gz"
	badSum := strings.Repeat("0", 64)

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
			fmt.Fprintf(w, "%s  %s\n", badSum, assetName)
		case "/asset":
			_, _ = w.Write(archive)
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	fakeExec := filepath.Join(tmp, "sonar")
	_ = os.WriteFile(fakeExec, []byte("original-intact"), 0o755)

	mgr := New(Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
	})
	if _, err := mgr.Check(context.Background(), true); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	err := mgr.ApplyUpdate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
	if mgr.State().Status != StatusError || !mgr.State().HasUpdate() {
		t.Fatalf("expected StatusError with HasUpdate=true for retry, got %+v", mgr.State())
	}
	got, _ := os.ReadFile(fakeExec)
	if string(got) != "original-intact" {
		t.Fatalf("binary should remain untouched after checksum mismatch")
	}
}

func TestBackgroundCheckFailureIsSilent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL,
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
	})

	// Background check failure stays StatusIdle without ManualError
	if _, err := mgr.Check(context.Background(), false); err == nil {
		t.Fatalf("expected error from HTTP 403")
	}
	st := mgr.State()
	if st.Status != StatusIdle || st.ManualError {
		t.Fatalf("expected background failure to remain silent idle, got %+v", st)
	}

	// Manual check failure surfaces StatusError with ManualError=true
	if _, err := mgr.Check(context.Background(), true); err == nil {
		t.Fatalf("expected error from HTTP 403")
	}
	st = mgr.State()
	if st.Status != StatusError || !st.ManualError || st.Err == "" {
		t.Fatalf("expected manual failure to set StatusError, got %+v", st)
	}
}

func TestCheckAndApplyViaReleasesRedirect(t *testing.T) {
	newBin := []byte("new-darwin-arm64-binary-0.3.5")
	newPlist := "<plist>0.3.5</plist>"
	archive := makeDarwinAppZip(t, newBin, newPlist)
	assetName := "Sonar-0.3.5-darwin-arm64.zip"
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var sumsHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/11ucas/Sonar/releases/latest":
			http.Redirect(w, r, "/11ucas/Sonar/releases/tag/v0.3.5", http.StatusFound)
		case "/11ucas/Sonar/releases/download/v0.3.5/SHA256SUMS.txt":
			sumsHits.Add(1)
			_, _ = w.Write([]byte(sums))
		case "/11ucas/Sonar/releases/download/v0.3.5/" + assetName:
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(archive)))
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 1. Already up to date: only the 302 redirect is needed (no SHA256SUMS.txt fetch)
	upToDateMgr := New(Options{
		CurrentVersion: "0.3.5",
		ReleasesURL:    srv.URL + "/11ucas/Sonar/releases/latest",
		GOOS:           "darwin",
		GOARCH:         "arm64",
		HTTPClient:     srv.Client(),
	})
	rel, err := upToDateMgr.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("up-to-date redirect check failed: %v", err)
	}
	if rel != nil || upToDateMgr.State().Status != StatusUpToDate {
		t.Fatalf("expected StatusUpToDate, got rel=%+v state=%+v", rel, upToDateMgr.State())
	}
	if sumsHits.Load() != 0 {
		t.Fatalf("expected 0 SHA256SUMS.txt requests when already up to date, got %d", sumsHits.Load())
	}

	// 2. Older version: discovers v0.3.5 via 302 redirect, verifies SHA256SUMS, downloads & replaces app
	tmp := t.TempDir()
	appDir := filepath.Join(tmp, "Sonar.app")
	binPath := filepath.Join(appDir, "Contents", "MacOS", "sonar")
	plistPath := filepath.Join(appDir, "Contents", "Info.plist")
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(binPath, []byte("old-0.3.3"), 0o755)
	_ = os.WriteFile(plistPath, []byte("<plist>0.3.3</plist>"), 0o644)

	var relaunched atomic.Bool
	mgr := New(Options{
		CurrentVersion: "0.3.3",
		ReleasesURL:    srv.URL + "/11ucas/Sonar/releases/latest",
		GOOS:           "darwin",
		GOARCH:         "arm64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return binPath, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})

	rel, err = mgr.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check via redirect failed: %v", err)
	}
	if rel == nil || rel.Version != "0.3.5" || rel.AssetName != assetName {
		t.Fatalf("unexpected release info: %+v", rel)
	}
	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		t.Fatalf("ApplyUpdate via redirect failed: %v", err)
	}
	if !relaunched.Load() {
		t.Fatalf("expected relaunch callback after redirect update")
	}
	if got, _ := os.ReadFile(binPath); !bytes.Equal(got, newBin) {
		t.Fatalf("expected replaced binary, got %q", string(got))
	}
}

func TestFallbackToReleasesRedirectOnAPI403(t *testing.T) {
	assetName := "Sonar-0.3.5-darwin-arm64.zip"
	sums := fmt.Sprintf("%s  %s\n", strings.Repeat("a", 64), assetName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/latest":
			http.Error(w, "API rate limit exceeded", http.StatusForbidden)
		case "/11ucas/Sonar/releases/latest":
			http.Redirect(w, r, "/11ucas/Sonar/releases/tag/v0.3.5", http.StatusFound)
		case "/11ucas/Sonar/releases/download/v0.3.5/SHA256SUMS.txt":
			_, _ = w.Write([]byte(sums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: "0.3.3",
		APIURL:         srv.URL + "/api/latest",
		ReleasesURL:    srv.URL + "/11ucas/Sonar/releases/latest",
		GOOS:           "darwin",
		GOARCH:         "arm64",
		HTTPClient:     srv.Client(),
	})

	rel, err := mgr.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("expected fallback to redirect on API 403, got error: %v", err)
	}
	if rel == nil || rel.Version != "0.3.5" {
		t.Fatalf("expected v0.3.5 via fallback, got %+v", rel)
	}
}

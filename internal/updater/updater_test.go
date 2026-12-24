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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
	if info, err := os.Stat(fakeExec); err != nil {
		t.Fatalf("stat replaced binary: %v", err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable permissions on replaced binary, mode=%v", info.Mode())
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

func TestParseContentRange(t *testing.T) {
	cases := []struct {
		header      string
		start       int64
		end         int64
		total       int64
		unsatisfied bool
		ok          bool
	}{
		{"bytes 0-99/200", 0, 99, 200, false, true},
		{"BYTES 100-199/200", 100, 199, 200, false, true},
		{"bytes 50-99/*", 50, 99, -1, false, true},
		{"bytes */200", 0, 0, 200, true, true},
		{"bytes */*", 0, 0, 0, false, false},
		{"bytes 100-50/200", 0, 0, 0, false, false},
		{"bytes 0-200/200", 0, 0, 0, false, false},
		{"items 0-10/20", 0, 0, 0, false, false},
		{"", 0, 0, 0, false, false},
	}
	for _, tc := range cases {
		st, en, tot, unsat, ok := parseContentRange(tc.header)
		if ok != tc.ok {
			t.Errorf("parseContentRange(%q) ok=%v, want %v", tc.header, ok, tc.ok)
			continue
		}
		if !ok {
			continue
		}
		if st != tc.start || en != tc.end || tot != tc.total || unsat != tc.unsatisfied {
			t.Errorf("parseContentRange(%q) = (%d,%d,%d,%v), want (%d,%d,%d,%v)",
				tc.header, st, en, tot, unsat, tc.start, tc.end, tc.total, tc.unsatisfied)
		}
	}
}

type failAssetNTimesTransport struct {
	remaining atomic.Int32
	hits      atomic.Int32
	base      http.RoundTripper
}

func (rt *failAssetNTimesTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/asset") {
		rt.hits.Add(1)
		if rt.remaining.Add(-1) >= 0 {
			return nil, fmt.Errorf("dial tcp 57.155.223.240:443: i/o timeout")
		}
	}
	return rt.base.RoundTrip(req)
}

func TestDownloadRetriesOnDialTimeoutAndSucceeds(t *testing.T) {
	newBin := append([]byte("#!/bin/sh\necho sonar-0.4.10\n"), bytes.Repeat([]byte("A"), 64*1024)...)
	archive := makeLinuxTarGz(t, "0.4.10", newBin)
	assetName := "sonar-0.4.10-linux-amd64.tar.gz"
	sums := fmt.Sprintf("%s  %s\n", sha256Hex(archive), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(ghRelease{
				TagName: "v0.4.10",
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

	rt := &failAssetNTimesTransport{base: srv.Client().Transport}
	rt.remaining.Store(2)

	tmp := t.TempDir()
	fakeExec := filepath.Join(tmp, "sonar")
	_ = os.WriteFile(fakeExec, []byte("old"), 0o755)

	var relaunched atomic.Bool
	mgr := New(Options{
		CurrentVersion: "0.4.9",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     &http.Client{Transport: rt},
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})
	mgr.downloadRetryBaseDelay = 5 * time.Millisecond
	mgr.downloadRetryMaxDelay = 20 * time.Millisecond

	if _, err := mgr.Check(context.Background(), true); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if err := mgr.ApplyUpdate(context.Background()); err != nil {
		t.Fatalf("ApplyUpdate failed after dial retries: %v", err)
	}
	if !relaunched.Load() {
		t.Fatalf("expected relaunch after successful retry")
	}
	if got := rt.hits.Load(); got != 3 {
		t.Fatalf("expected 3 asset attempts, got %d", got)
	}
}

func TestDownloadResumesWithRangeAfterMidStreamDrop(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 16*1024) // 256 KiB
	wantHash := sha256Hex(payload)
	const etag = `"sonar-asset-v1"`

	var mu sync.Mutex
	var seenRanges []string
	var seenIfRanges []string
	var attempts int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		attempt := attempts
		seenRanges = append(seenRanges, r.Header.Get("Range"))
		seenIfRanges = append(seenIfRanges, r.Header.Get("If-Range"))
		mu.Unlock()

		var start int64
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			spec := strings.TrimPrefix(rng, "bytes=")
			if s, _, ok := strings.Cut(spec, "-"); ok && s != "" {
				fmt.Sscanf(s, "%d", &start)
			}
		}

		// Drop connection mid-stream on attempts 1 and 2 via hijacked TCP close.
		if attempt == 1 || attempt == 2 {
			cut := start + 64*1024
			if cut > int64(len(payload)) {
				cut = int64(len(payload))
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Errorf("server does not support hijacking")
				return
			}
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			if start == 0 {
				fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nETag: %s\r\nContent-Length: %d\r\n\r\n", etag, len(payload))
			} else {
				fmt.Fprintf(rw, "HTTP/1.1 206 Partial Content\r\nETag: %s\r\nContent-Range: bytes %d-%d/%d\r\nContent-Length: %d\r\n\r\n",
					etag, start, len(payload)-1, len(payload), int64(len(payload))-start)
			}
			_, _ = rw.Write(payload[start:cut])
			_ = rw.Flush()
			return
		}

		// Attempt 3 completes the remaining range cleanly.
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", int64(len(payload))-start))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start:])
	}))
	defer srv.Close()

	mgr := New(Options{
		CurrentVersion: "0.4.9",
		HTTPClient:     srv.Client(),
	})
	mgr.downloadRetryBaseDelay = 5 * time.Millisecond
	mgr.downloadRetryMaxDelay = 20 * time.Millisecond

	var progressMu sync.Mutex
	var maxSeenBytes int64
	mgr.Subscribe(func(st State) {
		progressMu.Lock()
		defer progressMu.Unlock()
		if st.DownloadedBytes < maxSeenBytes {
			t.Errorf("downloaded bytes regressed during Range resume: %d < %d", st.DownloadedBytes, maxSeenBytes)
		}
		if st.DownloadedBytes > maxSeenBytes {
			maxSeenBytes = st.DownloadedBytes
		}
	})

	dst := filepath.Join(t.TempDir(), "asset.bin")
	gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, int64(len(payload)))
	if err != nil {
		t.Fatalf("downloadWithProgress failed: %v", err)
	}
	if gotHash != wantHash {
		t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
	}
	gotBytes, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(gotBytes, payload) {
		t.Fatalf("downloaded file mismatch: len=%d want=%d err=%v", len(gotBytes), len(payload), err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seenRanges) != 3 {
		t.Fatalf("expected 3 attempts, got %d (%v)", len(seenRanges), seenRanges)
	}
	if seenRanges[0] != "" || seenRanges[1] != "bytes=65536-" || seenRanges[2] != "bytes=131072-" {
		t.Fatalf("unexpected Range headers: %v", seenRanges)
	}
	if seenIfRanges[1] != etag || seenIfRanges[2] != etag {
		t.Fatalf("expected If-Range=%s on resumed requests, got %v", etag, seenIfRanges)
	}
}

func TestDownloadHandlesBounded206Chunks(t *testing.T) {
	payload := bytes.Repeat([]byte("chunked-data-1234"), 10*1024) // 170 KiB
	wantHash := sha256Hex(payload)
	const window int64 = 32 * 1024

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var start int64
		if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
			spec := strings.TrimPrefix(rng, "bytes=")
			if s, _, ok := strings.Cut(spec, "-"); ok && s != "" {
				fmt.Sscanf(s, "%d", &start)
			}
		}
		end := start + window - 1
		if end >= int64(len(payload)) {
			end = int64(len(payload)) - 1
		}
		if start == 0 {
			// Simulate a first chunk drop so subsequent requests use Range.
			hj := w.(http.Hijacker)
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(payload))
			_, _ = rw.Write(payload[:window])
			_ = rw.Flush()
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[start : end+1])
	}))
	defer srv.Close()

	mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
	mgr.downloadMaxRetries = 1
	mgr.downloadRetryBaseDelay = 2 * time.Millisecond

	dst := filepath.Join(t.TempDir(), "asset.bin")
	gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, int64(len(payload)))
	if err != nil {
		t.Fatalf("downloadWithProgress failed: %v", err)
	}
	if gotHash != wantHash {
		t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
	}
	if hits.Load() < 5 {
		t.Fatalf("expected >= 5 bounded chunk requests, got %d", hits.Load())
	}
}

func TestDownloadFallsBackToFullRewriteWhenServerIgnoresRange(t *testing.T) {
	payload := bytes.Repeat([]byte("full-rewrite-fallback"), 4096)
	wantHash := sha256Hex(payload)

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			hj := w.(http.Hijacker)
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(payload))
			_, _ = rw.Write(payload[:len(payload)/2])
			_ = rw.Flush()
			return
		}
		// Ignore Range header and return 200 OK with the full payload.
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
	mgr.downloadRetryBaseDelay = 5 * time.Millisecond

	dst := filepath.Join(t.TempDir(), "asset.bin")
	gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, int64(len(payload)))
	if err != nil {
		t.Fatalf("downloadWithProgress failed: %v", err)
	}
	if gotHash != wantHash {
		t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
	}
	gotBytes, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(gotBytes, payload) {
		t.Fatalf("file content mismatch after 200 fallback: len=%d want=%d err=%v", len(gotBytes), len(payload), err)
	}
}

func TestDownloadHandles416AlreadyCompleteAndReset(t *testing.T) {
	payload := []byte("exact-payload-for-416-test")
	wantHash := sha256Hex(payload)

	t.Run("already complete", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				// Advertise larger length than actual so downloader tries a follow-up Range.
				hj := w.(http.Hijacker)
				conn, rw, err := hj.Hijack()
				if err != nil {
					return
				}
				defer conn.Close()
				fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(payload)+10)
				_, _ = rw.Write(payload)
				_ = rw.Flush()
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(payload)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		}))
		defer srv.Close()

		mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
		mgr.downloadRetryBaseDelay = 5 * time.Millisecond

		dst := filepath.Join(t.TempDir(), "asset.bin")
		gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, 0)
		if err != nil {
			t.Fatalf("downloadWithProgress failed: %v", err)
		}
		if gotHash != wantHash {
			t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
		}
	})

	t.Run("stale offset resets to zero", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch attempts.Add(1) {
			case 1:
				hj := w.(http.Hijacker)
				conn, rw, err := hj.Hijack()
				if err != nil {
					return
				}
				defer conn.Close()
				fmt.Fprintf(rw, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(payload)+50)
				_, _ = rw.Write(bytes.Repeat([]byte("Z"), len(payload)+10))
				_ = rw.Flush()
			case 2:
				w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(payload)))
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			default:
				if r.Header.Get("Range") != "" {
					t.Errorf("expected Range header cleared after 416 reset, got %q", r.Header.Get("Range"))
				}
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
				_, _ = w.Write(payload)
			}
		}))
		defer srv.Close()

		mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
		mgr.downloadRetryBaseDelay = 5 * time.Millisecond

		dst := filepath.Join(t.TempDir(), "asset.bin")
		gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, 0)
		if err != nil {
			t.Fatalf("downloadWithProgress failed: %v", err)
		}
		if gotHash != wantHash {
			t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
		}
	})
}

func TestDownloadIdleTimeoutTriggersRetryAndResumes(t *testing.T) {
	payload := bytes.Repeat([]byte("idle-timeout-resume-"), 2048) // 40 KiB
	wantHash := sha256Hex(payload)
	const firstChunk = 10 * 1024

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:firstChunk])
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			// Stall until the client's idle watchdog cancels the request.
			<-r.Context().Done()
			return
		}
		if got := r.Header.Get("Range"); got != fmt.Sprintf("bytes=%d-", firstChunk) {
			t.Errorf("expected Range bytes=%d-, got %q", firstChunk, got)
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", firstChunk, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-firstChunk))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[firstChunk:])
	}))
	defer srv.Close()

	mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
	mgr.downloadIdleTimeout = 120 * time.Millisecond
	mgr.downloadRetryBaseDelay = 5 * time.Millisecond

	dst := filepath.Join(t.TempDir(), "asset.bin")
	gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, int64(len(payload)))
	if err != nil {
		t.Fatalf("downloadWithProgress failed after idle timeout: %v", err)
	}
	if gotHash != wantHash {
		t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
	}
	if attempts.Load() != 2 {
		t.Fatalf("expected 2 attempts (1 stalled + 1 resumed), got %d", attempts.Load())
	}
}

func TestDownloadDoesNotRetryDefinitiveHTTP404(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	defer srv.Close()

	mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
	mgr.downloadRetryBaseDelay = 5 * time.Millisecond

	dst := filepath.Join(t.TempDir(), "asset.bin")
	_, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, 0)
	if err == nil || !strings.Contains(err.Error(), "download HTTP 404") {
		t.Fatalf("expected download HTTP 404 error, got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 404 not to be retried, got %d requests", hits.Load())
	}
}

func TestDownloadRetriesTransientHTTP503(t *testing.T) {
	payload := []byte("transient-503-recovered")
	wantHash := sha256Hex(payload)

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) <= 2 {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	mgr := New(Options{CurrentVersion: "0.4.9", HTTPClient: srv.Client()})
	mgr.downloadRetryBaseDelay = 5 * time.Millisecond

	dst := filepath.Join(t.TempDir(), "asset.bin")
	gotHash, err := mgr.downloadWithProgress(context.Background(), srv.URL+"/asset", dst, int64(len(payload)))
	if err != nil {
		t.Fatalf("expected recovery after transient 503, got %v", err)
	}
	if gotHash != wantHash {
		t.Fatalf("sha256 mismatch: got %s, want %s", gotHash, wantHash)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 3 attempts, got %d", hits.Load())
	}
}

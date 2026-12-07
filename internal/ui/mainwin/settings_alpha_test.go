package mainwin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/updater"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo/ui"
)

func TestDevAboutHasNoAlphaList(t *testing.T) {
	oldVersion := version.Version
	version.Version = "0.3.0-dev"
	t.Cleanup(func() { version.Version = oldVersion })

	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	app.OpenSettingsModal(SettingsTabAbout)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("Alpha builds") || tt.HasText("Switch") {
		t.Fatal("dev builds should keep the about page without an alpha list")
	}
}

func TestAlphaAboutSwitchesBranchAndOffersStable(t *testing.T) {
	const (
		current = "0.3.30-alpha.demo.abc1234"
		other   = "0.3.30-alpha.other.deadbee"
	)
	oldVersion := version.Version
	oldSigning := version.SigningMode
	version.Version = current
	version.SigningMode = "release"
	t.Cleanup(func() {
		version.Version = oldVersion
		version.SigningMode = oldSigning
	})

	payload := []byte("switched-alpha-binary")
	archive := alphaTarGz(t, other, payload)
	assetName := "sonar-" + other + "-linux-amd64.tar.gz"
	sum := sha256Hex(archive)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/11ucas/Sonar/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v0.3.29",
				"html_url": srv.URL + "/tag/v0.3.29",
				"assets": []map[string]any{
					{"name": "sonar-0.3.29-linux-amd64.tar.gz", "browser_download_url": srv.URL + "/stable"},
					{"name": "SHA256SUMS.txt", "browser_download_url": srv.URL + "/stable-sums"},
				},
			})
		case "/repos/11ucas/Sonar/releases":
			writeAlphaPage(w, srv.URL, r.URL.Query().Get("page"))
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

	app, eng, root := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()

	fakeExec := filepath.Join(root, "sonar")
	if err := os.WriteFile(fakeExec, []byte("running-alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	var relaunched atomic.Bool
	eng.Updater = updater.New(updater.Options{
		CurrentVersion: current,
		APIURL:         srv.URL + "/repos/11ucas/Sonar/releases/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})

	app.OpenSettingsModal(SettingsTabAbout)
	tt := ui.NewTester(app.View, 1280, 800)
	waitForText(t, tt, "v"+other)
	if !tt.HasText("Current") {
		t.Fatal("expected the running alpha to be marked current")
	}
	if tt.HasText("aaa1111") {
		t.Fatal("older build of the same feature was listed")
	}
	if tt.HasText("New version") || app.updateState().HasUpdate() {
		t.Fatal("opening the alpha list lit the stable-upgrade badge")
	}

	if err := tt.Click("Check for Updates"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Install Stable")
	if app.updateState().HasUpdate() {
		t.Fatal("offering the latest stable lit the sidebar badge")
	}
	if offer := app.updateState().StableOffer; offer == nil || offer.Version != "0.3.29" {
		t.Fatalf("stable offer = %+v", offer)
	}

	if err := tt.Click("Switch"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !relaunched.Load() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(15 * time.Millisecond)
	}
	if !relaunched.Load() {
		t.Fatalf("expected relaunch after switching alphas, state=%+v", eng.Updater.State())
	}
	got, err := os.ReadFile(fakeExec)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("expected the other alpha's binary, err=%v got=%q", err, got)
	}
	if eng.Updater.State().HasUpdate() {
		t.Fatal("installing an alpha lit the stable-upgrade badge")
	}
}

func writeAlphaPage(w http.ResponseWriter, base, page string) {
	asset := func(ver string) map[string]any {
		return map[string]any{
			"name":                 "sonar-" + ver + "-linux-amd64.tar.gz",
			"browser_download_url": base + "/asset",
		}
	}
	sums := map[string]any{"name": "SHA256SUMS.txt", "browser_download_url": base + "/sums"}
	older := "2026-12-01T00:00:00Z"
	newer := "2026-12-06T00:00:00Z"
	if page == "2" {
		_ = json.NewEncoder(w).Encode([]any{})
		return
	}
	_ = json.NewEncoder(w).Encode([]any{
		map[string]any{
			"tag_name":     "v0.3.30-alpha.demo.aaa1111",
			"prerelease":   true,
			"published_at": older,
			"assets":       []any{asset("0.3.30-alpha.demo.aaa1111"), sums},
		},
		map[string]any{
			"tag_name":     "v0.3.30-alpha.demo.abc1234",
			"prerelease":   true,
			"published_at": newer,
			"assets":       []any{asset("0.3.30-alpha.demo.abc1234"), sums},
		},
		map[string]any{
			"tag_name":     "v0.3.30-alpha.other.deadbee",
			"prerelease":   true,
			"published_at": "2026-12-05T00:00:00Z",
			"assets":       []any{asset("0.3.30-alpha.other.deadbee"), sums},
		},
	})
}

func alphaTarGz(t *testing.T, ver string, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name:     "sonar-" + ver + "-linux-amd64/bin/sonar",
		Mode:     0o755,
		Size:     int64(len(payload)),
		Typeflag: tar.TypeReg,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(payload); err != nil {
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

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func waitForText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(text) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q", text)
}

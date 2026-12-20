package mainwin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/egoist/mygo/ui"
)

func newS3LinkTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("list-type") != "2" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<ListBucketResult><Contents><Key>start/docs/report 2026.txt</Key><Size>12</Size></Contents><CommonPrefixes><Prefix>start/folder/</Prefix></CommonPrefixes></ListBucketResult>`)
	}))
	t.Cleanup(server.Close)
	return server
}

func newS3LinkTestApp(t *testing.T, endpoint, externalURL string, manual bool, creds *s3prov.Credentials) *App {
	t.Helper()
	cfg := config.Default()
	cfg.Language = "en"
	cfg.IndexRoots = []string{t.TempDir()}
	e, err := engine.New(cfg, engine.Options{DBPath: ":memory:", IdentityDir: t.TempDir(), DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	p, err := s3prov.New(t.Context(), s3prov.Config{
		ID: "s3-links", Name: "Links", Bucket: "test-bucket", Prefix: "start/", Region: "auto",
		PathStyle: true, Manual: manual, ReadOnly: true, Endpoint: endpoint, ExternalURL: externalURL,
	}, creds)
	if err != nil {
		t.Fatal(err)
	}
	e.Registry.Register(p)
	a := NewAppForHost(e, p.HostID(), "/")
	t.Cleanup(a.Close)
	a.setPreviewOpen(false)
	a.dirLoadAsyncFn = func(fn func()) { fn() }
	a.treeLoadAsyncFn = func(fn func()) { fn() }
	return a
}

func TestS3ContextMenuCopiesAccessAndTemporaryLinks(t *testing.T) {
	server := newS3LinkTestServer(t)
	a := newS3LinkTestApp(t, server.URL, "https://cdn.example.com/files/", true, &s3prov.Credentials{AccessKey: "AKIA-TEST", SecretKey: "secret"})
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if len(a.curTab().Entries) != 2 {
		t.Fatalf("unexpected S3 entries: %+v", a.curTab().Entries)
	}

	if err := tt.RightClick("report 2026.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	requireMenuLabels(t, tt.Menu(), []string{
		a.t("menu.copy_access_link"),
		a.t("menu.copy_temp_link"),
		a.t("menu.copy_path"),
	}, nil)
	if err := tt.ChooseMenuItem(a.t("menu.copy_access_link")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, want := tt.Clipboard(), "https://cdn.example.com/files/start/docs/report%202026.txt"; got != want {
		t.Fatalf("access link = %q, want %q", got, want)
	}
	if a.statusNote != a.t("note.copied_access_link") {
		t.Fatalf("access link note = %q", a.statusNote)
	}

	if err := tt.RightClick("report 2026.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(a.t("menu.copy_temp_link")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tempURL, err := url.Parse(tt.Clipboard())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, _ := url.Parse(server.URL)
	if tempURL.Host != endpoint.Host || tempURL.Path != "/test-bucket/start/docs/report 2026.txt" {
		t.Fatalf("unexpected temporary link URL: %s", tempURL)
	}
	q := tempURL.Query()
	if q.Get("X-Amz-Expires") != "3600" || q.Get("X-Amz-Signature") == "" ||
		!strings.Contains(q.Get("X-Amz-Credential"), "AKIA-TEST/") {
		t.Fatalf("unexpected temporary link query: %v", q)
	}
	if a.statusNote != a.t("note.copied_temp_link") {
		t.Fatalf("temporary link note = %q", a.statusNote)
	}

	if err := tt.RightClick("folder"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	requireMenuLabels(t, tt.Menu(), nil, []string{
		a.t("menu.copy_access_link"),
		a.t("menu.copy_temp_link"),
	})
	tt.CloseMenu()
	tt.Frame()

	tab := a.curTab()
	filePath, folderPath := "", ""
	for _, entry := range tab.Entries {
		if entry.IsDir {
			folderPath = entry.Path
		} else {
			filePath = entry.Path
		}
	}
	tab.SelectedIdx = 0
	tab.SelectedSet = map[string]bool{filePath: true, folderPath: true}
	tt.Frame()
	if err := tt.RightClick("report 2026.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	requireMenuLabels(t, tt.Menu(), nil, []string{
		a.t("menu.copy_access_link"),
		a.t("menu.copy_temp_link"),
	})
	tt.CloseMenu()
	tab.SelectedSet = nil
	tab.SelectedIdx = -1
	tt.Frame()
}

func TestS3ContextMenuHidesAccessLinkWithoutExternalURL(t *testing.T) {
	server := newS3LinkTestServer(t)
	a := newS3LinkTestApp(t, server.URL, "", true, &s3prov.Credentials{AccessKey: "AKIA-TEST", SecretKey: "secret"})
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("report 2026.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	requireMenuLabels(t, tt.Menu(), []string{
		a.t("menu.copy_temp_link"),
		a.t("menu.copy_path"),
	}, []string{a.t("menu.copy_access_link")})
}

func TestS3ContextMenuTemporaryLinkFailureKeepsClipboard(t *testing.T) {
	server := newS3LinkTestServer(t)
	a := newS3LinkTestApp(t, server.URL, "", true, &s3prov.Credentials{AccessKey: "AKIA-TEST", SecretKey: "secret"})
	a.s3PresignFn = func(context.Context, *s3prov.Provider, string, time.Duration) (string, error) {
		return "", errors.New("signing denied")
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("report 2026.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(a.t("menu.copy_path")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sentinel := tt.Clipboard()
	if sentinel == "" {
		t.Fatal("expected copy path to populate clipboard")
	}
	if err := tt.RightClick("report 2026.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(a.t("menu.copy_temp_link")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.Clipboard() != sentinel {
		t.Fatalf("failed temporary link overwrote clipboard: %q", tt.Clipboard())
	}
	if a.statusNote != a.tf("s3.presign_failed", "signing denied") {
		t.Fatalf("expected presign failure status note, got %q", a.statusNote)
	}
}

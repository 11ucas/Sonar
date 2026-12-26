package webdav

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/net/webdav"
)

func newTestDAVServer(t testing.TB, prefix string, wrap func(http.Handler) http.Handler) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	davHandler := &webdav.Handler{
		Prefix:     prefix,
		FileSystem: webdav.Dir(dir),
		LockSystem: webdav.NewMemLS(),
	}
	var h http.Handler = davHandler
	if wrap != nil {
		h = wrap(h)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts, dir
}

func newTestProvider(t testing.TB, ts *httptest.Server, root string) *Provider {
	t.Helper()
	p := New(Config{
		HostID: "webdav-test",
		Name:   "Test WebDAV",
		URL:    ts.URL + "/dav",
		Root:   root,
	})
	return p
}

func basicAuthWrap(user, pass string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="webdav"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerAuthWrap(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func readAll(t *testing.T, p *Provider, target string, r provider.ReadRange) string {
	t.Helper()
	rc, _, err := p.OpenRead(t.Context(), target, r)
	if err != nil {
		t.Fatalf("OpenRead(%q) error: %v", target, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll(%q) error: %v", target, err)
	}
	return string(data)
}

func TestProviderMetadataAndCapabilities(t *testing.T) {
	ts, _ := newTestDAVServer(t, "/dav/root", nil)
	p := newTestProvider(t, ts, "/root")
	if got := p.Kind(); got != "webdav" {
		t.Fatalf("Kind() = %q", got)
	}
	if got := p.HostID(); got != provider.HostID("webdav-test") {
		t.Fatalf("HostID() = %q", got)
	}
	if got := p.DisplayName(); got != "Test WebDAV" {
		t.Fatalf("DisplayName() = %q", got)
	}
	if got := p.HomeDir(); got != "/" {
		t.Fatalf("HomeDir() = %q", got)
	}
	if got := p.Badge(); got != "WebDAV" {
		t.Fatalf("Badge() = %q", got)
	}
	caps := p.Capabilities()
	if !caps.Readable || !caps.Writable || caps.Watchable || caps.Indexed || caps.NativeTags {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	if p.Online() {
		t.Fatal("provider should start offline")
	}
	if err := p.Connect(t.Context()); err != nil {
		t.Fatalf("Connect() error: %v", err)
	}
	if !p.Online() {
		t.Fatal("provider should be online after Connect")
	}
	// Default HostID derives from the name when omitted.
	def := New(Config{Name: "My NAS", URL: ts.URL})
	if got := def.HostID(); got != provider.HostID("webdav-my-nas") {
		t.Fatalf("default HostID() = %q", got)
	}
}

func TestWebDAVFileOperations(t *testing.T) {
	ts, dir := newTestDAVServer(t, "/dav/root", nil)
	p := newTestProvider(t, ts, "/root/")
	ctx := t.Context()

	if err := p.Mkdir(ctx, "/docs/nested dir"); err != nil {
		t.Fatalf("Mkdir nested: %v", err)
	}
	if err := p.Mkdir(ctx, "/docs"); err != nil {
		t.Fatalf("Mkdir existing dir: %v", err)
	}
	if err := p.Mkdir(ctx, "/"); err != nil {
		t.Fatalf("Mkdir root: %v", err)
	}

	filename := "/docs/nested dir/hello world 50% #1.txt"
	content := "hello webdav"
	if err := p.WriteFile(ctx, filename, strings.NewReader(content), time.Time{}); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	diskPath := dir + "/docs/nested dir/hello world 50% #1.txt"
	if got, err := os.ReadFile(diskPath); err != nil || string(got) != content {
		t.Fatalf("disk file = %q, %v", got, err)
	}

	entry, err := p.Stat(ctx, filename)
	if err != nil {
		t.Fatalf("Stat file: %v", err)
	}
	if entry.Path != filename || entry.Name != "hello world 50% #1.txt" || entry.IsDir ||
		entry.Size != int64(len(content)) || entry.Ext != ".txt" || entry.HostID != p.HostID() {
		t.Fatalf("unexpected file entry: %+v", entry)
	}
	if entry.ModTime.IsZero() {
		t.Fatal("expected file ModTime from getlastmodified")
	}
	if !strings.HasPrefix(entry.MimeType, "text/plain") {
		t.Fatalf("MimeType = %q", entry.MimeType)
	}

	dirEntry, err := p.Stat(ctx, "/docs/nested dir")
	if err != nil {
		t.Fatalf("Stat dir: %v", err)
	}
	if !dirEntry.IsDir || dirEntry.Path != "/docs/nested dir" || dirEntry.Name != "nested dir" || dirEntry.Size != 0 {
		t.Fatalf("unexpected dir entry: %+v", dirEntry)
	}
	rootEntry, err := p.Stat(ctx, "/")
	if err != nil {
		t.Fatalf("Stat root: %v", err)
	}
	if !rootEntry.IsDir || rootEntry.Path != "/" {
		t.Fatalf("unexpected root entry: %+v", rootEntry)
	}

	entries, err := p.ListDir(ctx, "/docs/nested dir")
	if err != nil {
		t.Fatalf("ListDir nested: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "hello world 50% #1.txt" || entries[0].IsDir {
		t.Fatalf("unexpected nested entries: %+v", entries)
	}
	entries, err = p.ListDir(ctx, "/")
	if err != nil {
		t.Fatalf("ListDir root: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "docs" || !entries[0].IsDir {
		t.Fatalf("unexpected root entries: %+v", entries)
	}
	if _, err := p.ListDir(ctx, filename); err == nil {
		t.Fatal("ListDir on a file should fail")
	}

	if got := readAll(t, p, filename, provider.ReadRange{}); got != content {
		t.Fatalf("OpenRead full = %q", got)
	}
	if got := readAll(t, p, filename, provider.ReadRange{Offset: 6, Length: 6}); got != "webdav" {
		t.Fatalf("OpenRead range = %q", got)
	}
	if got := readAll(t, p, filename, provider.ReadRange{Offset: 6}); got != "webdav" {
		t.Fatalf("OpenRead offset = %q", got)
	}
	if got := readAll(t, p, filename, provider.ReadRange{Length: 5}); got != "hello" {
		t.Fatalf("OpenRead first N = %q", got)
	}
	if got := readAll(t, p, filename, provider.ReadRange{Offset: 100}); got != "" {
		t.Fatalf("OpenRead past EOF = %q", got)
	}

	if _, _, err := p.OpenRead(ctx, "/missing.txt", provider.ReadRange{}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("OpenRead missing error = %v", err)
	}
	if _, err := p.Stat(ctx, "/missing.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Stat missing error = %v", err)
	}

	// Conditional writes use metadata checks and If-Unmodified-Since.
	if err := p.WriteFile(ctx, filename, strings.NewReader("stale attempt"), entry.ModTime.Add(-time.Hour)); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("stale WriteFile error = %v, want ErrConflict", err)
	}
	if got := readAll(t, p, filename, provider.ReadRange{}); got != content {
		t.Fatalf("file changed after conflict: %q", got)
	}
	if err := p.WriteFile(ctx, filename, strings.NewReader("updated"), entry.ModTime); err != nil {
		t.Fatalf("matching-mtime WriteFile error: %v", err)
	}
	if got := readAll(t, p, filename, provider.ReadRange{}); got != "updated" {
		t.Fatalf("updated content = %q", got)
	}

	// Nested paths normalize internal . and .. segments.
	if err := p.WriteFile(ctx, "/docs/a.txt", strings.NewReader("A"), time.Time{}); err != nil {
		t.Fatalf("WriteFile a: %v", err)
	}
	norm, err := p.Stat(ctx, "/docs/./nested dir/../a.txt")
	if err != nil {
		t.Fatalf("Stat normalized path: %v", err)
	}
	if norm.Path != "/docs/a.txt" {
		t.Fatalf("normalized Path = %q", norm.Path)
	}

	// Name conflicts and missing parents map to ErrConflict (HTTP 409).
	if err := p.Mkdir(ctx, "/docs/a.txt"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("Mkdir over file error = %v", err)
	}
	if err := p.WriteFile(ctx, "/missing-parent/file.txt", strings.NewReader("x"), time.Time{}); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("WriteFile missing parent error = %v", err)
	}

	// Rename/MOVE without overwriting.
	if err := p.Rename(ctx, "/docs/a.txt", "/docs/b.txt"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := p.Stat(ctx, "/docs/a.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("renamed source Stat error = %v", err)
	}
	if got := readAll(t, p, "/docs/b.txt", provider.ReadRange{}); got != "A" {
		t.Fatalf("renamed content = %q", got)
	}
	if err := p.WriteFile(ctx, "/docs/c.txt", strings.NewReader("C"), time.Time{}); err != nil {
		t.Fatalf("WriteFile c: %v", err)
	}
	if err := p.Rename(ctx, "/docs/b.txt", "/docs/c.txt"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("Rename over existing error = %v", err)
	}
	if got := readAll(t, p, "/docs/b.txt", provider.ReadRange{}); got != "A" {
		t.Fatalf("source changed after failed rename: %q", got)
	}
	if got := readAll(t, p, "/docs/c.txt", provider.ReadRange{}); got != "C" {
		t.Fatalf("destination changed after failed rename: %q", got)
	}
	if err := p.Rename(ctx, "/docs/b.txt", "/docs/b.txt"); err == nil {
		t.Fatal("Rename to same path should fail")
	}

	// Copy file and collection recursively without overwriting.
	if err := p.Copy(ctx, "/docs/c.txt", "/docs/copy.txt"); err != nil {
		t.Fatalf("Copy file: %v", err)
	}
	if got := readAll(t, p, "/docs/copy.txt", provider.ReadRange{}); got != "C" {
		t.Fatalf("copied content = %q", got)
	}
	if err := p.Copy(ctx, "/docs", "/backup"); err != nil {
		t.Fatalf("Copy dir: %v", err)
	}
	if got := readAll(t, p, "/backup/nested dir/hello world 50% #1.txt", provider.ReadRange{}); got != "updated" {
		t.Fatalf("copied nested content = %q", got)
	}
	if err := p.Copy(ctx, "/docs", "/backup"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("Copy over existing error = %v", err)
	}
	if err := p.Copy(ctx, "/docs/c.txt", "/docs/c.txt"); err == nil {
		t.Fatal("Copy to same path should fail")
	}
	if err := p.Rename(ctx, "/backup", "/renamed backup"); err != nil {
		t.Fatalf("Rename dir: %v", err)
	}
	if got := readAll(t, p, "/renamed backup/nested dir/hello world 50% #1.txt", provider.ReadRange{}); got != "updated" {
		t.Fatalf("renamed dir nested content = %q", got)
	}

	// WebDAV has no standard trash; permanent delete works for files and dirs.
	if _, err := p.MoveToTrash(ctx, "/docs/copy.txt"); !errors.Is(err, provider.ErrTrashUnavailable) {
		t.Fatalf("MoveToTrash error = %v", err)
	}
	if _, err := p.Stat(ctx, "/docs/copy.txt"); err != nil {
		t.Fatalf("file should still exist after MoveToTrash: %v", err)
	}
	if err := p.DeletePermanent(ctx, "/docs/copy.txt"); err != nil {
		t.Fatalf("DeletePermanent file: %v", err)
	}
	if _, err := p.Stat(ctx, "/docs/copy.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file Stat error = %v", err)
	}
	if err := p.DeletePermanent(ctx, "/renamed backup"); err != nil {
		t.Fatalf("DeletePermanent dir: %v", err)
	}
	if _, err := p.Stat(ctx, "/renamed backup"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted dir Stat error = %v", err)
	}
	if err := p.DeletePermanent(ctx, "/missing.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("DeletePermanent missing error = %v", err)
	}
	if err := p.DeletePermanent(ctx, "/"); err == nil {
		t.Fatal("DeletePermanent root should fail")
	}
	if err := p.Rename(ctx, "/", "/x"); err == nil {
		t.Fatal("Rename root should fail")
	}
	if err := p.Copy(ctx, "/docs/c.txt", "/"); err == nil {
		t.Fatal("Copy to root should fail")
	}
}

func TestPathValidation(t *testing.T) {
	ts, _ := newTestDAVServer(t, "/dav/root", nil)
	p := newTestProvider(t, ts, "/root")
	ctx := t.Context()

	bad := []string{"/../secret", "/a/../../b", `\..\secret`, "/a/\x00b", "../x"}
	for _, target := range bad {
		if _, err := p.Stat(ctx, target); !errors.Is(err, ErrPathEscape) {
			t.Errorf("Stat(%q) error = %v, want ErrPathEscape", target, err)
		}
		if _, err := p.ListDir(ctx, target); !errors.Is(err, ErrPathEscape) {
			t.Errorf("ListDir(%q) error = %v, want ErrPathEscape", target, err)
		}
		if _, _, err := p.OpenRead(ctx, target, provider.ReadRange{}); !errors.Is(err, ErrPathEscape) {
			t.Errorf("OpenRead(%q) error = %v, want ErrPathEscape", target, err)
		}
		if err := p.WriteFile(ctx, target, strings.NewReader("x"), time.Time{}); !errors.Is(err, ErrPathEscape) {
			t.Errorf("WriteFile(%q) error = %v, want ErrPathEscape", target, err)
		}
		if err := p.Mkdir(ctx, target); !errors.Is(err, ErrPathEscape) {
			t.Errorf("Mkdir(%q) error = %v, want ErrPathEscape", target, err)
		}
		if err := p.DeletePermanent(ctx, target); !errors.Is(err, ErrPathEscape) {
			t.Errorf("DeletePermanent(%q) error = %v, want ErrPathEscape", target, err)
		}
		if err := p.Rename(ctx, "/ok", target); !errors.Is(err, ErrPathEscape) {
			t.Errorf("Rename to %q error = %v, want ErrPathEscape", target, err)
		}
	}

	for _, cfg := range []Config{
		{URL: ""},
		{URL: "ftp://example.com/dav"},
		{URL: "http:///dav"},
		{URL: "http://user:pass@example.com/dav"},
		{URL: ts.URL, Root: "/../root"},
	} {
		badProvider := New(cfg)
		if err := badProvider.Connect(ctx); !errors.Is(err, ErrInvalidURL) && !errors.Is(err, ErrPathEscape) {
			t.Errorf("Connect(%+v) error = %v, want config error", cfg, err)
		}
		if _, err := badProvider.ListDir(ctx, "/"); err == nil {
			t.Errorf("ListDir with invalid config %+v should fail", cfg)
		}
	}
}

func TestAuthentication(t *testing.T) {
	basicTS, _ := newTestDAVServer(t, "/dav/root", func(next http.Handler) http.Handler {
		return basicAuthWrap("alice", "s3cret", next)
	})
	ctx := t.Context()

	ok := New(Config{HostID: "basic", URL: basicTS.URL + "/dav", Root: "/root", Username: "alice", Password: "s3cret"})
	if err := ok.Connect(ctx); err != nil {
		t.Fatalf("Basic Connect: %v", err)
	}
	if err := ok.WriteFile(ctx, "/auth.txt", strings.NewReader("ok"), time.Time{}); err != nil {
		t.Fatalf("Basic WriteFile: %v", err)
	}

	wrong := New(Config{HostID: "wrong", URL: basicTS.URL + "/dav", Root: "/root", Username: "alice", Password: "nope"})
	if err := wrong.Connect(ctx); !errors.Is(err, provider.ErrHostAccessDenied) {
		t.Fatalf("Basic wrong password error = %v", err)
	}
	missing := New(Config{HostID: "missing", URL: basicTS.URL + "/dav", Root: "/root"})
	if _, err := missing.ListDir(ctx, "/"); !errors.Is(err, provider.ErrHostAccessDenied) {
		t.Fatalf("Basic missing credentials error = %v", err)
	}

	bearerTS, _ := newTestDAVServer(t, "/dav/root", func(next http.Handler) http.Handler {
		return bearerAuthWrap("token-123", next)
	})
	goodBearer := New(Config{HostID: "bearer", URL: bearerTS.URL + "/dav", Root: "/root", BearerToken: "token-123"})
	if err := goodBearer.WriteFile(ctx, "/bearer.txt", strings.NewReader("yes"), time.Time{}); err != nil {
		t.Fatalf("Bearer WriteFile: %v", err)
	}
	// Bearer takes precedence over Basic when both are configured.
	precedence := New(Config{HostID: "both", URL: bearerTS.URL + "/dav", Root: "/root", Username: "x", Password: "y", BearerToken: "token-123"})
	if err := precedence.WriteFile(ctx, "/both.txt", strings.NewReader("yes"), time.Time{}); err != nil {
		t.Fatalf("Bearer precedence WriteFile: %v", err)
	}
	badBearer := New(Config{HostID: "badbearer", URL: bearerTS.URL + "/dav", Root: "/root", BearerToken: "wrong"})
	if err := badBearer.Connect(ctx); !errors.Is(err, provider.ErrHostAccessDenied) {
		t.Fatalf("Bearer wrong token error = %v", err)
	}
}

func TestStatusErrorMapping(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/207empty":
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"></d:multistatus>`))
		case "/207bad":
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte("<not-xml"))
		default:
			var code int
			if _, err := fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/"), "%d", &code); err != nil {
				code = 500
			}
			w.WriteHeader(code)
			_, _ = w.Write([]byte("status body"))
		}
	}))
	defer ts.Close()
	p := New(Config{HostID: "status", URL: ts.URL, Root: "/"})
	ctx := t.Context()

	cases := []struct {
		path string
		want error
	}{
		{"/401", provider.ErrHostAccessDenied},
		{"/403", provider.ErrHostAccessDenied},
		{"/404", os.ErrNotExist},
		{"/409", provider.ErrConflict},
		{"/412", provider.ErrConflict},
		{"/423", provider.ErrConflict},
		{"/405", provider.ErrUnsupported},
		{"/501", provider.ErrUnsupported},
		{"/502", provider.ErrHostOffline},
		{"/503", provider.ErrHostOffline},
		{"/504", provider.ErrHostOffline},
		{"/207empty", os.ErrNotExist},
	}
	for _, tc := range cases {
		_, err := p.Stat(ctx, tc.path)
		if !errors.Is(err, tc.want) {
			t.Errorf("Stat(%s) error = %v, want %v", tc.path, err, tc.want)
		}
	}
	if _, err := p.Stat(ctx, "/500"); err == nil || errors.Is(err, provider.ErrConflict) {
		t.Fatalf("Stat(500) error = %v, want generic error", err)
	}
	if _, err := p.Stat(ctx, "/207bad"); err == nil || !strings.Contains(err.Error(), "invalid PROPFIND") {
		t.Fatalf("invalid PROPFIND error = %v", err)
	}
}

func TestRedirects(t *testing.T) {
	dir := t.TempDir()
	davHandler := &webdav.Handler{
		Prefix:     "/dav/root",
		FileSystem: webdav.Dir(dir),
		LockSystem: webdav.NewMemLS(),
	}
	var redirectStatus int = http.StatusMovedPermanently
	var methodsMu sync.Mutex
	gotMethods := make(map[string]map[string]bool)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methodsMu.Lock()
		if gotMethods[r.URL.Path] == nil {
			gotMethods[r.URL.Path] = make(map[string]bool)
		}
		gotMethods[r.URL.Path][r.Method] = true
		methodsMu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/dav/oldroot") {
			target := "/dav/root" + strings.TrimPrefix(r.URL.Path, "/dav/oldroot")
			if target == "/dav/root" {
				target = "/dav/root/"
			}
			http.Redirect(w, r, target, redirectStatus)
			return
		}
		davHandler.ServeHTTP(w, r)
	}))
	defer ts.Close()
	ctx := t.Context()

	p := New(Config{HostID: "redirect", URL: ts.URL + "/dav/oldroot"})
	if err := p.Connect(ctx); err != nil {
		t.Fatalf("Connect through redirect: %v", err)
	}
	if err := p.WriteFile(ctx, "/redirected.txt", strings.NewReader("via redirect"), time.Time{}); err != nil {
		t.Fatalf("WriteFile through redirect: %v", err)
	}
	if got := readAll(t, p, "/redirected.txt", provider.ReadRange{}); got != "via redirect" {
		t.Fatalf("redirected read = %q", got)
	}
	entries, err := p.ListDir(ctx, "/")
	if err != nil || len(entries) != 1 || entries[0].Name != "redirected.txt" {
		t.Fatalf("ListDir through redirect = %+v, %v", entries, err)
	}
	if err := p.DeletePermanent(ctx, "/redirected.txt"); err != nil {
		t.Fatalf("DeletePermanent through redirect: %v", err)
	}
	if _, err := p.Stat(ctx, "/redirected.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("redirected delete Stat error = %v", err)
	}
	methodsMu.Lock()
	for _, method := range []string{http.MethodPut, http.MethodGet, http.MethodDelete, "PROPFIND"} {
		if !gotMethods["/dav/oldroot/redirected.txt"][method] {
			t.Errorf("redirected path did not receive preserved method %s: %v", method, gotMethods["/dav/oldroot/redirected.txt"])
		}
	}
	methodsMu.Unlock()

	// Cross-host redirect must not leak Authorization credentials.
	var receivedAuth sync.Map
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth.Store("authorization", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`))
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/", http.StatusFound)
	}))
	defer redirector.Close()
	cross := New(Config{HostID: "cross", URL: redirector.URL, Username: "alice", Password: "secret"})
	entry, err := cross.Stat(ctx, "/")
	if err != nil {
		t.Fatalf("cross-host Stat: %v", err)
	}
	if !entry.IsDir {
		t.Fatalf("cross-host entry = %+v", entry)
	}
	if auth, _ := receivedAuth.Load("authorization"); auth != nil && auth.(string) != "" {
		t.Fatalf("Authorization leaked across hosts: %q", auth)
	}

	// Redirect loop and invalid redirect targets return errors.
	loop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path, http.StatusFound)
	}))
	defer loop.Close()
	if _, err := New(Config{URL: loop.URL}).Stat(ctx, "/"); err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("redirect loop error = %v", err)
	}
	badScheme := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://example.com/dav", http.StatusFound)
	}))
	defer badScheme.Close()
	if _, err := New(Config{URL: badScheme.URL}).Stat(ctx, "/"); !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("redirect bad scheme error = %v", err)
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"></d:multistatus>`))
	}))
	defer slow.Close()

	p := New(Config{HostID: "slow", URL: slow.URL, Timeout: 30 * time.Millisecond})
	_, err := p.Stat(t.Context(), "/")
	if !errors.Is(err, provider.ErrHostOffline) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stat timeout error = %v", err)
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("timeout error should be a net.Error timeout: %v", err)
	}
	if _, _, err := p.OpenRead(t.Context(), "/file.txt", provider.ReadRange{}); !errors.Is(err, provider.ErrHostOffline) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("OpenRead timeout error = %v", err)
	}
	if p.Online() {
		t.Fatal("provider should be offline after timeout")
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.Stat(canceled, "/"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Stat error = %v", err)
	}
}

func TestTLSVerification(t *testing.T) {
	dir := t.TempDir()
	davHandler := &webdav.Handler{
		Prefix:     "/",
		FileSystem: webdav.Dir(dir),
		LockSystem: webdav.NewMemLS(),
	}
	ts := httptest.NewTLSServer(davHandler)
	defer ts.Close()
	ctx := t.Context()

	// Self-signed certificate must fail with a clear TLS certificate error.
	untrusted := New(Config{HostID: "tls-bad", URL: ts.URL})
	err := untrusted.Connect(ctx)
	if !errors.Is(err, provider.ErrHostOffline) || !errors.Is(err, ErrTLSCertificate) {
		t.Fatalf("untrusted TLS Connect error = %v", err)
	}
	if !strings.Contains(strings.ToLower(err.Error()), "certificate") {
		t.Fatalf("TLS error should mention certificate: %v", err)
	}

	pool := x509.NewCertPool()
	pool.AddCert(ts.Certificate())
	trusted := New(Config{
		HostID:    "tls-good",
		URL:       ts.URL,
		Root:      "/",
		TLSConfig: &tls.Config{RootCAs: pool},
	})
	if err := trusted.Connect(ctx); err != nil {
		t.Fatalf("trusted TLS Connect error: %v", err)
	}
	if err := trusted.WriteFile(ctx, "/tls.txt", strings.NewReader("secure"), time.Time{}); err != nil {
		t.Fatalf("trusted TLS WriteFile error: %v", err)
	}
	if got := readAll(t, trusted, "/tls.txt", provider.ReadRange{}); got != "secure" {
		t.Fatalf("trusted TLS read = %q", got)
	}
}

func TestOpenReadRangeFallback(t *testing.T) {
	var sawRange string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		sawRange = r.Header.Get("Range")
		// Intentionally ignore Range and return the full representation.
		w.Header().Set("Content-Length", "11")
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer ts.Close()
	p := New(Config{HostID: "range", URL: ts.URL})
	rc, total, err := p.OpenRead(t.Context(), "/file.txt", provider.ReadRange{Offset: 3, Length: 4})
	if err != nil {
		t.Fatalf("OpenRead error: %v", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll error: %v", err)
	}
	if string(data) != "3456" || total != 11 {
		t.Fatalf("fallback range = %q total=%d", data, total)
	}
	if sawRange != "bytes=3-6" {
		t.Fatalf("Range header = %q", sawRange)
	}
}

func TestConditionalWriteHeaderAnd412(t *testing.T) {
	modTime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var mu sync.Mutex
	var gotHeader string
	rejectPut := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>%s</D:href><D:propstat><D:prop><D:getcontentlength>1</D:getcontentlength><D:getlastmodified>%s</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`, r.URL.Path, modTime.Format(http.TimeFormat))
		case "PUT":
			mu.Lock()
			gotHeader = r.Header.Get("If-Unmodified-Since")
			reject := rejectPut
			mu.Unlock()
			if reject {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	}))
	defer ts.Close()
	p := New(Config{HostID: "conditional", URL: ts.URL})
	if err := p.WriteFile(t.Context(), "/file.txt", strings.NewReader("x"), modTime); err != nil {
		t.Fatalf("conditional WriteFile error: %v", err)
	}
	mu.Lock()
	header := gotHeader
	mu.Unlock()
	if header != modTime.Format(http.TimeFormat) {
		t.Fatalf("If-Unmodified-Since = %q, want %q", header, modTime.Format(http.TimeFormat))
	}
	mu.Lock()
	rejectPut = true
	mu.Unlock()
	if err := p.WriteFile(t.Context(), "/file.txt", strings.NewReader("y"), modTime); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("412 WriteFile error = %v, want ErrConflict", err)
	}
}

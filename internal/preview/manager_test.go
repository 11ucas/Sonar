package preview

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func TestPreviewBridgeSecurityRangeAndEdit(t *testing.T) {
	tmp := t.TempDir()
	codePath := filepath.Join(tmp, "hello.go")
	if err := os.WriteFile(codePath, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))

	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	ent, err := reg.Local().Stat(context.Background(), codePath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Kind != KindWebView || plan.PluginID != "sonar.code" || !plan.Editable {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	// 1. Requests without session nonce must be rejected (403).
	resp, err := http.Get(mgr.BaseURL() + "/api/file/meta")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without nonce, got %d", resp.StatusCode)
	}

	// 2. Plugin HTML must load with strict CSP header.
	resp, err = http.Get(plan.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for plugin entry, got %d", resp.StatusCode)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Fatalf("missing strict CSP header: %q", csp)
	}

	// 3. HTTP Range streaming (206 Partial Content).
	token := mgr.active.Token
	streamURL := mgr.BaseURL() + "/api/file/stream?nonce=" + mgr.sessionNonce + "&file=" + token
	req, _ := http.NewRequest(http.MethodGet, streamURL, nil)
	req.Header.Set("Range", "bytes=0-6")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(part) != "package" {
		t.Fatalf("expected 206 'package', got %d %q", resp.StatusCode, string(part))
	}

	req.Header.Set("Range", "bytes=0-0")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, err = io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusPartialContent || string(part) != "p" {
		t.Fatalf("single-byte range: status=%d body=%q err=%v", resp.StatusCode, part, err)
	}

	// 4. Saving while edit mode is disabled must be blocked (403).
	saveURL := mgr.BaseURL() + "/api/file/save?nonce=" + mgr.sessionNonce + "&file=" + token
	resp, err = http.Post(saveURL, "text/plain", strings.NewReader("changed"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when edit mode disabled, got %d", resp.StatusCode)
	}

	// 5. Enabling edit mode allows save with matching mtime, and rejects stale mtime (409).
	mgr.SetEditEnabled(true)
	req, _ = http.NewRequest(http.MethodPost, saveURL, strings.NewReader("package updated\n"))
	req.Header.Set("X-Sonar-Expected-Mtime", "12345") // stale
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale mtime, got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, saveURL, strings.NewReader("package updated\n"))
	req.Header.Set("X-Sonar-Expected-Mtime", "")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid save, got %d", resp.StatusCode)
	}
	saved, _ := os.ReadFile(codePath)
	if string(saved) != "package updated\n" {
		t.Fatalf("unexpected saved content: %q", string(saved))
	}
}

func TestArchiveListAndRead(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "bundle.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("notes/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("hello from inside zip"))
	_ = zw.Close()
	_ = f.Close()

	entries, err := ListArchive(zipPath)
	if err != nil || len(entries) != 1 || entries[0].Path != "notes/hello.txt" {
		t.Fatalf("unexpected archive entries: %+v err=%v", entries, err)
	}
	data, trunc, err := ReadArchiveEntry(zipPath, "notes/hello.txt")
	if err != nil || trunc || string(data) != "hello from inside zip" {
		t.Fatalf("unexpected inner read: %q trunc=%v err=%v", string(data), trunc, err)
	}
	_ = time.Now()
}

func TestMultiWindowPreviewTokensAndSavedListeners(t *testing.T) {
	tmp := t.TempDir()
	f1 := filepath.Join(tmp, "win1.go")
	f2 := filepath.Join(tmp, "win2.go")
	_ = os.WriteFile(f1, []byte("package one\n"), 0o644)
	_ = os.WriteFile(f2, []byte("package two\n"), 0o644)

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	e1, _ := reg.Local().Stat(context.Background(), f1)
	e2, _ := reg.Local().Stat(context.Background(), f2)
	p1 := mgr.Resolve(e1)
	p2 := mgr.Resolve(e2)
	if p1.Token == "" || p2.Token == "" || p1.Token == p2.Token {
		t.Fatalf("expected distinct non-empty tokens, got %q and %q", p1.Token, p2.Token)
	}

	// Both window tokens remain readable concurrently.
	for _, tc := range []struct {
		tok  string
		want string
	}{
		{p1.Token, "package one\n"},
		{p2.Token, "package two\n"},
	} {
		resp, err := http.Get(mgr.BaseURL() + "/api/file/stream?nonce=" + mgr.sessionNonce + "&file=" + tc.tok)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != tc.want {
			t.Fatalf("token %s: got %d %q, want %q", tc.tok, resp.StatusCode, string(body), tc.want)
		}
	}

	// Per-token edit mode isolation + multiple AddOnSaved listeners with unsubscribe.
	var hits1, hits2 int
	unsub1 := mgr.AddOnSaved(func(provider.HostID, string) { hits1++ })
	unsub2 := mgr.AddOnSaved(func(provider.HostID, string) { hits2++ })
	defer unsub2()

	mgr.SetEditEnabledForToken(p1.Token, true)
	resp, err := http.Post(mgr.BaseURL()+"/api/file/save?nonce="+mgr.sessionNonce+"&file="+p2.Token, "text/plain", strings.NewReader("blocked"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected p2 save to stay forbidden when only p1 edit is enabled, got %d", resp.StatusCode)
	}

	resp, err = http.Post(mgr.BaseURL()+"/api/file/save?nonce="+mgr.sessionNonce+"&file="+p1.Token, "text/plain", strings.NewReader("package one_v2\n"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || hits1 != 1 || hits2 != 1 {
		t.Fatalf("expected p1 save 200 and both listeners called once, got status=%d hits=(%d,%d)", resp.StatusCode, hits1, hits2)
	}

	unsub1()
	resp, err = http.Post(mgr.BaseURL()+"/api/file/save?nonce="+mgr.sessionNonce+"&file="+p1.Token, "text/plain", strings.NewReader("package one_v3\n"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if hits1 != 1 || hits2 != 2 {
		t.Fatalf("expected unsubscribed listener 1 not to fire, got hits=(%d,%d)", hits1, hits2)
	}
}

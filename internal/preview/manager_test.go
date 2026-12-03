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

	"github.com/smart-finder/smart-finder/internal/provider"
	"github.com/smart-finder/smart-finder/internal/provider/local"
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
	if plan.Kind != KindWebView || plan.PluginID != "smart-finder.code" || !plan.Editable {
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
	req.Header.Set("X-SF-Expected-Mtime", "12345") // stale
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale mtime, got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodPost, saveURL, strings.NewReader("package updated\n"))
	req.Header.Set("X-SF-Expected-Mtime", "")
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

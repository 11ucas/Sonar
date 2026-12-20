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

func TestPreviewBridgeSecurityRangeAndReadonly(t *testing.T) {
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

	// 4. Saving requires explicit edit mode and a completed full read first.
	saveURL := mgr.BaseURL() + "/api/file/save?nonce=" + mgr.sessionNonce + "&file=" + token
	resp, err = http.Post(saveURL, "text/plain", strings.NewReader("changed"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when edit mode disabled, got %d", resp.StatusCode)
	}

	mgr.SetEditEnabledForToken(token, true)
	resp, err = http.Post(saveURL, "text/plain", strings.NewReader("changed"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 before a full text read, got %d", resp.StatusCode)
	}

	readURL := mgr.BaseURL() + "/api/file/text?nonce=" + mgr.sessionNonce + "&file=" + token + "&maxBytes=1048576"
	resp, err = http.Get(readURL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp, err = http.Post(saveURL, "text/plain", strings.NewReader("package updated\n"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving editable code plugin, got %d", resp.StatusCode)
	}
	saved, _ := os.ReadFile(codePath)
	if string(saved) != "package updated\n" {
		t.Fatalf("expected saved content to update file, got %q", string(saved))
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

func TestMultiWindowPreviewTokensReadonly(t *testing.T) {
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

	// Both window tokens can edit and save their own file independently.
	for i, tok := range []string{p1.Token, p2.Token} {
		readURL := mgr.BaseURL() + "/api/file/text?nonce=" + mgr.sessionNonce + "&file=" + tok + "&maxBytes=1048576"
		resp, err := http.Get(readURL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("token %s: read text got %d", tok, resp.StatusCode)
		}
		mgr.SetEditEnabledForToken(tok, true)
		payload := []string{"package one saved\n", "package two saved\n"}[i]
		resp, err = http.Post(mgr.BaseURL()+"/api/file/save?nonce="+mgr.sessionNonce+"&file="+tok, "text/plain", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("token %s: save got %d", tok, resp.StatusCode)
		}
	}
	for i, fp := range []string{f1, f2} {
		saved, _ := os.ReadFile(fp)
		want := []string{"package one saved\n", "package two saved\n"}[i]
		if string(saved) != want {
			t.Fatalf("expected saved content in %s, got %q", fp, string(saved))
		}
	}
}

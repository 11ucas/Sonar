package mainwin

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

type nativeCodeStubProvider struct {
	id     provider.HostID
	kind   string
	mu     sync.Mutex
	files  map[string][]byte
	mtimes map[string]time.Time
}

func newNativeCodeStubProvider(id provider.HostID, kind string, files map[string][]byte) *nativeCodeStubProvider {
	mtimes := make(map[string]time.Time, len(files))
	now := time.Now()
	for path := range files {
		mtimes[path] = now
	}
	return &nativeCodeStubProvider{id: id, kind: kind, files: files, mtimes: mtimes}
}

func (p *nativeCodeStubProvider) HostID() provider.HostID { return p.id }
func (p *nativeCodeStubProvider) DisplayName() string     { return string(p.id) }
func (p *nativeCodeStubProvider) Kind() string            { return p.kind }
func (p *nativeCodeStubProvider) HomeDir() string         { return "/" }
func (p *nativeCodeStubProvider) Online() bool            { return true }
func (p *nativeCodeStubProvider) Capabilities() provider.Capabilities {
	writable := p.kind != "s3"
	return provider.Capabilities{Readable: true, Writable: writable}
}
func (p *nativeCodeStubProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return nil, nil
}
func (p *nativeCodeStubProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	data, ok := p.files[path]
	if !ok {
		return provider.Entry{}, os.ErrNotExist
	}
	return provider.Entry{
		HostID: p.id, Path: path, Name: filepath.Base(path), Ext: filepath.Ext(path),
		Size: int64(len(data)), ModTime: p.mtimes[path], MimeType: "text/plain",
	}, nil
}
func (p *nativeCodeStubProvider) OpenRead(_ context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	p.mu.Lock()
	data, ok := p.files[path]
	if !ok {
		p.mu.Unlock()
		return nil, 0, os.ErrNotExist
	}
	copied := append([]byte(nil), data...)
	p.mu.Unlock()
	if r.Offset > 0 && r.Offset < int64(len(copied)) {
		copied = copied[r.Offset:]
	} else if r.Offset >= int64(len(copied)) {
		copied = nil
	}
	return io.NopCloser(bytes.NewReader(copied)), int64(len(data)), nil
}
func (p *nativeCodeStubProvider) WriteFile(_ context.Context, path string, r io.Reader, expectedModTime time.Time) error {
	if p.kind == "s3" {
		return provider.ErrReadOnly
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !expectedModTime.IsZero() && !p.mtimes[path].Truncate(time.Millisecond).Equal(expectedModTime.Truncate(time.Millisecond)) {
		return provider.ErrConflict
	}
	p.files[path] = data
	p.mtimes[path] = time.Now()
	return nil
}
func (p *nativeCodeStubProvider) Mkdir(context.Context, string) error          { return nil }
func (p *nativeCodeStubProvider) Rename(context.Context, string, string) error { return nil }
func (p *nativeCodeStubProvider) Copy(context.Context, string, string) error   { return nil }
func (p *nativeCodeStubProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", nil
}
func (p *nativeCodeStubProvider) DeletePermanent(context.Context, string) error { return nil }

func openStubPreview(t *testing.T, app *App, hostID provider.HostID, path string) *PreviewTab {
	t.Helper()
	ent, ok := app.statEntryForPreview(hostID, path)
	if !ok {
		t.Fatalf("failed to stat %s:%s", hostID, path)
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatalf("no active preview tab for %s:%s", hostID, path)
	}
	return pt
}

func TestNativeCodePreviewAllDevicesAndJSON(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ssh := newNativeCodeStubProvider("ssh-1", "ssh", map[string][]byte{
		"/home/ops/app.go":      []byte("package app\n"),
		"/home/ops/config.json": []byte("{\"ok\":true}\n"),
	})
	s3 := newNativeCodeStubProvider("s3-1", "s3", map[string][]byte{
		"/bucket/bundle.ts": []byte("export const x = 1\n"),
	})
	app.eng.Registry.Register(ssh)
	app.eng.Registry.Register(s3)

	// SSH JSON: native preview, edit and save through the remote provider.
	pt := openStubPreview(t, app, ssh.id, "/home/ops/config.json")
	if pt.Plan.Kind != preview.KindNativeCode || pt.Plan.PluginID != "sonar.json" || !pt.Plan.Editable || pt.needsWebView() {
		t.Fatalf("expected editable native json over ssh, got %+v", pt.Plan)
	}
	doc := pt.nativeCode
	if doc == nil || !doc.loaded || !doc.editable || !doc.isJSON {
		t.Fatalf("expected loaded native json doc, got %+v", doc)
	}
	app.setPreviewTabEditMode(pt, true)
	doc.st.Select(0, 0)
	doc.st.Insert(" ")
	app.syncNativeCodeState(pt, doc)
	app.saveNativeCode(pt, false)
	ssh.mu.Lock()
	gotSSH := string(ssh.files["/home/ops/config.json"])
	ssh.mu.Unlock()
	if gotSSH != " {\"ok\":true}\n" {
		t.Fatalf("ssh saved json = %q", gotSSH)
	}

	// S3 Code: native read-only preview, no WebView, editing stays blocked.
	ptS3 := openStubPreview(t, app, s3.id, "/bucket/bundle.ts")
	if ptS3.Plan.Kind != preview.KindNativeCode || ptS3.Plan.PluginID != "sonar.code" || ptS3.Plan.Editable || ptS3.needsWebView() {
		t.Fatalf("expected read-only native code over s3, got %+v", ptS3.Plan)
	}
	docS3 := ptS3.nativeCode
	if docS3 == nil || !docS3.loaded || docS3.editable || docS3.blockedReason != "readonly" {
		t.Fatalf("expected read-only native s3 doc, got %+v", docS3)
	}
	if strings.TrimSpace(ptS3.NativeTextBody) != "export const x = 1" {
		t.Fatalf("s3 native body = %q", ptS3.NativeTextBody)
	}
	app.setPreviewTabEditMode(ptS3, true)
	if ptS3.EditMode {
		t.Fatal("s3 native preview must not enter edit mode")
	}
	if ptS3.needsWebView() || ptS3.WV != nil {
		t.Fatal("s3 native preview must not use WebView")
	}
}

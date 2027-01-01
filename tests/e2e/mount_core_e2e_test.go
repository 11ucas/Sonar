//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
)

type mountE2EProvider struct {
	mu        sync.Mutex
	online    bool
	connects  int
	files     map[string][]byte
	openCalls int
	statCalls int
}

func (p *mountE2EProvider) HostID() provider.HostID { return "mount-e2e" }
func (p *mountE2EProvider) DisplayName() string     { return "Mount E2E" }
func (p *mountE2EProvider) Kind() string            { return "daemon" }
func (p *mountE2EProvider) HomeDir() string         { return "/" }
func (p *mountE2EProvider) Online() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.online
}
func (p *mountE2EProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: false}
}
func (p *mountE2EProvider) Connect(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.connects++
	p.online = true
	return nil
}
func (p *mountE2EProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.statCalls++
	if path == "/" {
		return provider.Entry{Path: "/", Name: "/", IsDir: true}, nil
	}
	if path == "/docs" {
		return provider.Entry{Path: "/docs", Name: "docs", IsDir: true}, nil
	}
	data, ok := p.files[path]
	if !ok {
		return provider.Entry{}, os.ErrNotExist
	}
	return provider.Entry{Path: path, Name: path[strings.LastIndex(path, "/")+1:], Size: int64(len(data)), ModTime: time.Unix(1700000000, 0)}, nil
}
func (p *mountE2EProvider) ListDir(_ context.Context, path string) ([]provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if path == "/" {
		return []provider.Entry{{Path: "/docs", Name: "docs", IsDir: true}}, nil
	}
	if path == "/docs" {
		return []provider.Entry{{Path: "/docs/report.txt", Name: "report.txt", Size: int64(len(p.files["/docs/report.txt"])), ModTime: time.Unix(1700000000, 0)}}, nil
	}
	return nil, os.ErrNotExist
}
func (p *mountE2EProvider) OpenRead(_ context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.openCalls++
	data, ok := p.files[path]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	size := int64(len(data))
	start := r.Offset
	if start < 0 || start > size {
		start = size
	}
	end := size
	if r.Length > 0 && start+r.Length < end {
		end = start + r.Length
	}
	return io.NopCloser(bytes.NewReader(data[start:end])), size, nil
}
func (p *mountE2EProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return provider.ErrReadOnly
}
func (p *mountE2EProvider) Mkdir(context.Context, string) error          { return provider.ErrReadOnly }
func (p *mountE2EProvider) Rename(context.Context, string, string) error { return provider.ErrReadOnly }
func (p *mountE2EProvider) Copy(context.Context, string, string) error   { return provider.ErrReadOnly }
func (p *mountE2EProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrReadOnly
}
func (p *mountE2EProvider) DeletePermanent(context.Context, string) error {
	return provider.ErrReadOnly
}

// TestE2EMountCoreReadCacheAndReconnect exercises the OS-independent mount VFS
// on all CI platforms: directory listing, cached stat, ranged chunk reads,
// prefetch, cache invalidation after reconnect, and offline auto-connect.
func TestE2EMountCoreReadCacheAndReconnect(t *testing.T) {
	content := make([]byte, 7000)
	for i := range content {
		content[i] = byte('a' + i%26)
	}
	prov := &mountE2EProvider{online: false, files: map[string][]byte{"/docs/report.txt": content}}
	cfg := mountfs.DefaultConfig()
	cfg.ChunkSize = 1024
	cfg.MaxChunkBytes = 4096
	cfg.ReadAheadChunks = 2
	cfg.MetaTTL = time.Minute
	cfg.MaxRetries = 1
	cfg.RetryBackoff = time.Millisecond
	fs, err := mountfs.New(mountfs.Options{Provider: prov, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	ctx := context.Background()

	entries, err := fs.ListDir(ctx, "/")
	if err != nil || len(entries) != 1 || entries[0].Name != "docs" {
		t.Fatalf("root listing = %+v, %v", entries, err)
	}
	stat, err := fs.Stat(ctx, "/docs/report.txt")
	if err != nil || stat.Size != int64(len(content)) {
		t.Fatalf("stat = %+v, %v", stat, err)
	}
	if _, err := fs.Stat(ctx, "/docs/report.txt"); err != nil {
		t.Fatal(err)
	}
	prov.mu.Lock()
	statCalls := prov.statCalls
	prov.mu.Unlock()
	if statCalls > 2 {
		t.Fatalf("expected cached stat, provider stat calls=%d", statCalls)
	}
	file, err := fs.Open(ctx, "/docs/report.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := file.Read(ctx, 0, len(content))
	if err != nil || !bytes.Equal(got, content) {
		t.Fatalf("read mismatch len=%d err=%v", len(got), err)
	}
	// Force a fresh read from an offline provider and verify Connect runs.
	_ = fs.Invalidate("/docs/report.txt")
	prov.mu.Lock()
	prov.online = false
	prov.mu.Unlock()
	reader, err := fs.Open(ctx, "/docs/report.txt")
	if err != nil {
		t.Fatal(err)
	}
	partial, err := reader.Read(ctx, 2048, 700)
	if err != nil || !bytes.Equal(partial, content[2048:2748]) {
		t.Fatalf("ranged read after reconnect mismatch err=%v", err)
	}
	prov.mu.Lock()
	connects := prov.connects
	prov.mu.Unlock()
	if connects < 1 {
		t.Fatalf("expected at least one reconnect, got %d", connects)
	}
	if _, err := fs.Stat(ctx, "/missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing stat err = %v", err)
	}
}

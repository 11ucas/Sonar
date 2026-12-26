//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
)

type mountWriteE2EProvider struct {
	mu    sync.Mutex
	files map[string][]byte
	mods  map[string]time.Time
	seq   int64
}

func newMountWriteE2EProvider(files map[string]string) *mountWriteE2EProvider {
	p := &mountWriteE2EProvider{files: map[string][]byte{}, mods: map[string]time.Time{}}
	for k, v := range files {
		p.files[k] = []byte(v)
		p.mods[k] = time.Unix(1700000000, 0)
	}
	return p
}
func (p *mountWriteE2EProvider) HostID() provider.HostID { return "mount-write-e2e" }
func (p *mountWriteE2EProvider) DisplayName() string     { return "Mount Write E2E" }
func (p *mountWriteE2EProvider) Kind() string            { return "daemon" }
func (p *mountWriteE2EProvider) HomeDir() string         { return "/" }
func (p *mountWriteE2EProvider) Online() bool            { return true }
func (p *mountWriteE2EProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}
func (p *mountWriteE2EProvider) nextModLocked() time.Time {
	p.seq++
	return time.Unix(1700000000+p.seq, 0)
}
func (p *mountWriteE2EProvider) ListDir(_ context.Context, dir string) ([]provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []provider.Entry
	prefix := dir
	if prefix != "/" {
		prefix += "/"
	}
	seen := map[string]bool{}
	for path, data := range p.files {
		if path == dir || !strings.HasPrefix(path, prefix) {
			continue
		}
		rest := strings.TrimPrefix(path, prefix)
		name := rest
		isDir := false
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			name = rest[:idx]
			isDir = true
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, provider.Entry{Path: path, Name: name, IsDir: isDir, Size: int64(len(data)), ModTime: p.mods[path]})
	}
	if len(out) == 0 && dir != "/" {
		return nil, os.ErrNotExist
	}
	return out, nil
}
func (p *mountWriteE2EProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if data, ok := p.files[path]; ok {
		return provider.Entry{Path: path, Name: path[strings.LastIndex(path, "/")+1:], Size: int64(len(data)), ModTime: p.mods[path]}, nil
	}
	prefix := path + "/"
	for k := range p.files {
		if strings.HasPrefix(k, prefix) {
			return provider.Entry{Path: path, Name: path[strings.LastIndex(path, "/")+1:], IsDir: true}, nil
		}
	}
	return provider.Entry{}, os.ErrNotExist
}
func (p *mountWriteE2EProvider) OpenRead(_ context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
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
func (p *mountWriteE2EProvider) CreateFile(_ context.Context, path string, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.files[path]; ok {
		return provider.ErrConflict
	}
	p.files[path] = data
	p.mods[path] = p.nextModLocked()
	return nil
}
func (p *mountWriteE2EProvider) WriteFile(_ context.Context, path string, r io.Reader, expected time.Time) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if cur, ok := p.mods[path]; ok && !expected.IsZero() && !cur.Truncate(time.Millisecond).Equal(expected.Truncate(time.Millisecond)) {
		return provider.ErrConflict
	}
	p.files[path] = data
	p.mods[path] = p.nextModLocked()
	return nil
}
func (p *mountWriteE2EProvider) MkdirSingle(_ context.Context, path string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.files[path]; ok {
		return provider.ErrConflict
	}
	for k := range p.files {
		if strings.HasPrefix(k, path+"/") {
			return provider.ErrConflict
		}
	}
	// directory represented implicitly; keep marker file? mountfs Stat probes dirs
	// only via provider Stat; add a zero-size sentinel with explicit dir not needed
	// in this fake because ListDir discovers prefixes. Put empty marker data? No:
	// directory is enough to satisfy MkdirConflict check via fake dir set below.
	p.files[path+"/.keep"] = nil
	return nil
}
func (p *mountWriteE2EProvider) RemoveSingle(_ context.Context, path string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.files[path]; ok {
		delete(p.files, path)
		delete(p.mods, path)
		return nil
	}
	for k := range p.files {
		if strings.HasPrefix(k, path+"/") {
			return errors.New("not empty")
		}
	}
	return os.ErrNotExist
}
func (p *mountWriteE2EProvider) RenameNoReplace(_ context.Context, oldPath, newPath string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.files[newPath]; ok {
		return provider.ErrConflict
	}
	if _, ok := p.files[oldPath]; !ok {
		return os.ErrNotExist
	}
	p.files[newPath] = p.files[oldPath]
	p.mods[newPath] = p.mods[oldPath]
	delete(p.files, oldPath)
	delete(p.mods, oldPath)
	return nil
}
func (p *mountWriteE2EProvider) WriteFileUnsafe(ctx context.Context, path string, data string) error {
	return p.WriteFile(ctx, path, strings.NewReader(data), time.Time{})
}
func (p *mountWriteE2EProvider) Mkdir(context.Context, string) error { return provider.ErrUnsupported }
func (p *mountWriteE2EProvider) Rename(context.Context, string, string) error {
	return provider.ErrUnsupported
}
func (p *mountWriteE2EProvider) Copy(context.Context, string, string) error {
	return provider.ErrUnsupported
}
func (p *mountWriteE2EProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrUnsupported
}
func (p *mountWriteE2EProvider) DeletePermanent(context.Context, string) error {
	return provider.ErrUnsupported
}

// TestE2EMountWriteStagingConflictRecoveryAndQuota exercises the writable
// staging lifecycle on every CI platform.
func TestE2EMountWriteStagingConflictRecoveryAndQuota(t *testing.T) {
	ctx := context.Background()
	prov := newMountWriteE2EProvider(map[string]string{"/a.txt": "base", "/b.txt": "bee"})
	stagingDir := filepath.Join(t.TempDir(), "staging")
	cfg := mountfs.DefaultConfig()
	cfg.MetaTTL = time.Minute
	cfg.ReadAheadChunks = 0
	cfg.MaxRetries = 0
	cfg.StagingQuotaBytes = 1 << 20
	fs, err := mountfs.New(mountfs.Options{Provider: prov, Config: cfg, StagingDir: stagingDir})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()

	if _, err := fs.ListDir(ctx, "/"); err != nil {
		t.Fatal(err)
	}
	h, err := fs.OpenWrite(ctx, "/a.txt", mountfs.OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.Read(ctx, 0, 100)
	if err != nil || string(got) != "base" {
		t.Fatalf("initial staged read = %q, %v", got, err)
	}
	if _, err := h.WriteAt(ctx, []byte("CHANGED"), 0); err != nil {
		t.Fatal(err)
	}
	if err := h.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	// Newly created file + double flush.
	n, err := fs.OpenWrite(ctx, "/new.txt", mountfs.OpenWriteOptions{Create: true, Exclusive: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.WriteAt(ctx, []byte("one"), 0); err != nil {
		t.Fatal(err)
	}
	if err := n.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := n.WriteAt(ctx, []byte("two"), 3); err != nil {
		t.Fatal(err)
	}
	if err := fs.FlushWrites(ctx); err != nil {
		t.Fatalf("FlushWrites: %v", err)
	}
	if err := h.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := n.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if got := readMountE2EPath(t, fs, "/a.txt"); got != "CHANGED" {
		t.Fatalf("a.txt after flush = %q", got)
	}
	if got := readMountE2EPath(t, fs, "/new.txt"); got != "onetwo" {
		t.Fatalf("new.txt after double flush = %q", got)
	}
	// Conflict preserves staging for recovery on a new process/FS.
	conflict, err := fs.OpenWrite(ctx, "/b.txt", mountfs.OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conflict.WriteAt(ctx, []byte("local-edit"), 0); err != nil {
		t.Fatal(err)
	}
	if err := prov.WriteFileUnsafe(ctx, "/b.txt", "external"); err != nil {
		t.Fatal(err)
	}
	if err := conflict.Close(ctx); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("conflict close err = %v, want ErrConflict", err)
	}
	fs2, err := mountfs.New(mountfs.Options{Provider: prov, Config: cfg, StagingDir: stagingDir})
	if err != nil {
		t.Fatal(err)
	}
	defer fs2.Close()
	recovered := fs2.RecoveredStaging()
	if len(recovered) != 1 || recovered[0].VirtualPath != "/b.txt" || recovered[0].Size != 10 {
		t.Fatalf("recovered staging = %+v", recovered)
	}
	if err := fs2.DiscardStaging(recovered[0].ID); err != nil {
		t.Fatal(err)
	}
	if stats := fs2.StagingStats(); stats.Bytes != 0 || stats.Recovered != 0 {
		t.Fatalf("stats after discard = %+v", stats)
	}

	// Quota enforcement.
	smallCfg := cfg
	smallCfg.StagingQuotaBytes = 4
	small, err := mountfs.New(mountfs.Options{Provider: prov, Config: smallCfg, StagingDir: filepath.Join(t.TempDir(), "small")})
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	q, err := small.OpenWrite(ctx, "/quota.txt", mountfs.OpenWriteOptions{Create: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.WriteAt(ctx, []byte("12345"), 0); !errors.Is(err, mountfs.ErrNoSpace) {
		t.Fatalf("quota write err = %v, want ErrNoSpace", err)
	}
	if err := q.Discard(); err != nil {
		t.Fatal(err)
	}
}

func readMountE2EPath(t *testing.T, fs *mountfs.FS, path string) string {
	t.Helper()
	f, err := fs.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := f.Read(context.Background(), 0, 4096)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

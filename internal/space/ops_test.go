package space

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
)

type memProvider struct {
	mu    sync.Mutex
	id    provider.HostID
	name  string
	files map[string][]byte
	dirs  map[string]bool
}

func newMemProvider(id provider.HostID, name string) *memProvider {
	return &memProvider{id: id, name: name, files: map[string][]byte{}, dirs: map[string]bool{"/": true}}
}

func (p *memProvider) HostID() provider.HostID { return p.id }
func (p *memProvider) DisplayName() string     { return p.name }
func (p *memProvider) Kind() string            { return "daemon" }
func (p *memProvider) HomeDir() string         { return "/" }
func (p *memProvider) Online() bool            { return true }
func (p *memProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true, Watchable: false}
}

func (p *memProvider) mkdirsLocked(dir string) {
	for d := path.Clean(dir); d != "/" && d != "."; d = path.Dir(d) {
		p.dirs[d] = true
	}
}

func (p *memProvider) put(dir, name, body string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mkdirsLocked(dir)
	p.files[path.Join(dir, name)] = []byte(body)
}

func (p *memProvider) get(full string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, ok := p.files[full]
	return string(b), ok
}

func (p *memProvider) Stat(ctx context.Context, raw string) (provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	clean := path.Clean(raw)
	if body, ok := p.files[clean]; ok {
		return provider.Entry{HostID: p.id, Path: clean, Name: path.Base(clean), Size: int64(len(body)), Mode: 0o644, ModTime: time.Now()}, nil
	}
	if p.dirs[clean] {
		return provider.Entry{HostID: p.id, Path: clean, Name: path.Base(clean), IsDir: true, Mode: 0o755, ModTime: time.Now()}, nil
	}
	return provider.Entry{}, os.ErrNotExist
}

func (p *memProvider) ListDir(ctx context.Context, raw string) ([]provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	clean := path.Clean(raw)
	if !p.dirs[clean] {
		return nil, os.ErrNotExist
	}
	var out []provider.Entry
	for full, body := range p.files {
		if path.Dir(full) == clean {
			out = append(out, provider.Entry{HostID: p.id, Path: full, Name: path.Base(full), Size: int64(len(body)), Mode: 0o644, ModTime: time.Now()})
		}
	}
	for d := range p.dirs {
		if d != "/" && path.Dir(d) == clean {
			out = append(out, provider.Entry{HostID: p.id, Path: d, Name: path.Base(d), IsDir: true, Mode: 0o755, ModTime: time.Now()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (p *memProvider) OpenRead(ctx context.Context, raw string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	body, ok := p.files[path.Clean(raw)]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	off := r.Offset
	if off < 0 {
		off = 0
	}
	if off > int64(len(body)) {
		off = int64(len(body))
	}
	end := int64(len(body))
	if r.Length > 0 && off+r.Length < end {
		end = off + r.Length
	}
	return io.NopCloser(bytes.NewReader(body[off:end])), end - off, nil
}

func (p *memProvider) WriteFile(ctx context.Context, raw string, r io.Reader, _ time.Time) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mkdirsLocked(path.Dir(path.Clean(raw)))
	p.files[path.Clean(raw)] = b
	return nil
}

func (p *memProvider) Mkdir(ctx context.Context, raw string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mkdirsLocked(path.Clean(raw))
	return nil
}

func (p *memProvider) Rename(ctx context.Context, oldPath, newPath string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	oldClean, newClean := path.Clean(oldPath), path.Clean(newPath)
	if body, ok := p.files[oldClean]; ok {
		delete(p.files, oldClean)
		p.mkdirsLocked(path.Dir(newClean))
		p.files[newClean] = body
		return nil
	}
	if p.dirs[oldClean] {
		prefix := oldClean + "/"
		rename := map[string][]byte{}
		for f, b := range p.files {
			if strings.HasPrefix(f, prefix) {
				rename[newClean+f[len(oldClean):]] = b
				delete(p.files, f)
			}
		}
		for f, b := range rename {
			p.files[f] = b
		}
		for d := range p.dirs {
			if d == oldClean || strings.HasPrefix(d, prefix) {
				p.dirs[newClean+d[len(oldClean):]] = true
				delete(p.dirs, d)
			}
		}
		return nil
	}
	return os.ErrNotExist
}

func (p *memProvider) Copy(ctx context.Context, srcPath, dstPath string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	srcClean, dstClean := path.Clean(srcPath), path.Clean(dstPath)
	if body, ok := p.files[srcClean]; ok {
		p.mkdirsLocked(path.Dir(dstClean))
		p.files[dstClean] = append([]byte(nil), body...)
		return nil
	}
	if p.dirs[srcClean] {
		prefix := srcClean + "/"
		for f, b := range p.files {
			if strings.HasPrefix(f, prefix) {
				nf := dstClean + f[len(srcClean):]
				p.mkdirsLocked(path.Dir(nf))
				p.files[nf] = append([]byte(nil), b...)
			}
		}
		return nil
	}
	return os.ErrNotExist
}

func (p *memProvider) MoveToTrash(ctx context.Context, raw string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	clean := path.Clean(raw)
	if _, ok := p.files[clean]; ok {
		delete(p.files, clean)
		return "", nil
	}
	if p.dirs[clean] {
		for f := range p.files {
			if strings.HasPrefix(f, clean+"/") {
				delete(p.files, f)
			}
		}
		for d := range p.dirs {
			if d == clean || strings.HasPrefix(d, clean+"/") {
				delete(p.dirs, d)
			}
		}
		return "", nil
	}
	return "", os.ErrNotExist
}

func (p *memProvider) DeletePermanent(ctx context.Context, raw string) error {
	_, err := p.MoveToTrash(ctx, raw)
	return err
}

func newOpsFixture(t *testing.T) (*Ops, *Service, *provider.Registry, *memProvider, *memProvider, *memProvider) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := provider.NewRegistry()
	a := newMemProvider("host-a", "MacBook")
	b := newMemProvider("host-b", "Linux Box")
	c := newMemProvider("host-c", "NAS")
	reg.Register(a)
	reg.Register(b)
	reg.Register(c)
	svc := New(st, t.TempDir())
	fops := fileops.New(reg)
	tm := transfer.NewManager(reg, st, transfer.Options{CacheDir: t.TempDir()})
	t.Cleanup(tm.Close)
	ops := NewOps(svc, reg, fops, tm)
	return ops, svc, reg, a, b, c
}

func TestCopyItemsMixedHostsAndGlobalConflictPlan(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, b, c := newOpsFixture(t)
	a.put("/one", "report.txt", "from-a")
	b.put("/two", "report.txt", "from-b")
	if _, err := svc.AddRefs(ctx, []Ref{
		{HostID: "host-a", Path: "/one/report.txt", Name: "report.txt"},
		{HostID: "host-b", Path: "/two/report.txt", Name: "report.txt"},
	}); err != nil {
		t.Fatal(err)
	}
	items, _ := svc.List(ctx)
	res, err := ops.CopyItems(ctx, items, "host-c", "/dest", transfer.ConflictRename)
	if err != nil {
		t.Fatal(err)
	}
	if res.FailedCount() != 0 || res.CompletedCount() != 2 {
		t.Fatalf("copy result = %+v", res)
	}
	got1, ok1 := c.get("/dest/report.txt")
	got2, ok2 := c.get("/dest/report copy.txt")
	if !ok1 || !ok2 || !((got1 == "from-a" && got2 == "from-b") || (got1 == "from-b" && got2 == "from-a")) {
		t.Fatalf("dest files = %q/%v, %q/%v", got1, ok1, got2, ok2)
	}
	// Copy leaves both staged references untouched.
	still, _ := svc.List(ctx)
	if len(still) != 2 {
		t.Fatalf("staged after copy = %d, want 2", len(still))
	}
}

func TestMoveItemsAcrossHostsCopiesVerifiesThenRemovesSourceAndStage(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, b, c := newOpsFixture(t)
	a.put("/src", "a.txt", "alpha")
	b.put("/src", "b.txt", "beta")
	if _, err := svc.AddRefs(ctx, []Ref{
		{HostID: "host-a", Path: "/src/a.txt", Name: "a.txt"},
		{HostID: "host-b", Path: "/src/b.txt", Name: "b.txt"},
	}); err != nil {
		t.Fatal(err)
	}
	items, _ := svc.List(ctx)
	res, err := ops.MoveItems(ctx, items, "host-c", "/moved", transfer.ConflictRename)
	if err != nil {
		t.Fatal(err)
	}
	if res.FailedCount() != 0 || res.CompletedCount() != 2 {
		t.Fatalf("move result = %+v", res)
	}
	if got, ok := c.get("/moved/a.txt"); !ok || got != "alpha" {
		t.Fatalf("moved a = %q/%v", got, ok)
	}
	if got, ok := c.get("/moved/b.txt"); !ok || got != "beta" {
		t.Fatalf("moved b = %q/%v", got, ok)
	}
	if _, ok := a.get("/src/a.txt"); ok {
		t.Fatal("source a should be removed after verified copy")
	}
	if _, ok := b.get("/src/b.txt"); ok {
		t.Fatal("source b should be removed after verified copy")
	}
	still, _ := svc.List(ctx)
	if len(still) != 0 {
		t.Fatalf("staged after move = %+v", still)
	}
}

func TestArchiveMixedHostsUsesHostFolders(t *testing.T) {
	_, svc, reg, a, b, _ := newOpsFixture(t)
	ctx := context.Background()
	a.put("/docs", "same.txt", "from-a")
	b.put("/docs", "same.txt", "from-b")
	_, _ = svc.AddRefs(ctx, []Ref{
		{HostID: "host-a", Path: "/docs/same.txt", Name: "same.txt"},
		{HostID: "host-b", Path: "/docs/same.txt", Name: "same.txt"},
	})
	items, _ := svc.List(ctx)
	arch := NewArchiveService(svc, reg)
	item, err := arch.Archive(ctx, items, fileops.ArchiveFormatZip, ArchiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(item.Path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("archive missing: %v", err)
	}
	// Both source references remain staged alongside the new archive.
	all, _ := svc.List(ctx)
	if len(all) != 3 {
		t.Fatalf("staged count = %d, want 3", len(all))
	}
	if item.Name != "Space Archive.zip" {
		t.Fatalf("archive name = %q", item.Name)
	}
	zr, err := zip.OpenReader(item.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]bool{}
	for _, f := range zr.File {
		got[f.Name] = true
	}
	if !got["MacBook/same.txt"] || !got["Linux Box/same.txt"] {
		t.Fatalf("multi-host archive entries = %v", got)
	}
}

func TestDeleteItemsHandlesMixedHostsAndMissing(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, b, _ := newOpsFixture(t)
	a.put("/x", "a.txt", "a")
	b.put("/x", "b.txt", "b")
	_, _ = svc.AddRefs(ctx, []Ref{
		{HostID: "host-a", Path: "/x/a.txt", Name: "a.txt"},
		{HostID: "host-b", Path: "/x/missing.txt", Name: "missing.txt"},
	})
	items, _ := svc.List(ctx)
	res, err := ops.DeleteItems(ctx, items, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.CompletedCount() != 1 || res.FailedCount() != 1 {
		t.Fatalf("delete result = %+v", res)
	}
	if _, ok := a.get("/x/a.txt"); ok {
		t.Fatal("a should be deleted")
	}
	still, _ := svc.List(ctx)
	if len(still) != 1 || still[0].Name != "missing.txt" {
		t.Fatalf("staged after partial delete = %+v", still)
	}
	_ = fmt.Sprint()
}

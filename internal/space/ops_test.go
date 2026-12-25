package space

import (
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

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
	svc := New(st)
	tm := transfer.NewManager(reg, st, transfer.Options{CacheDir: t.TempDir()})
	t.Cleanup(tm.Close)
	ops := NewOps(svc, reg, tm)
	return ops, svc, reg, a, b, c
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

func TestMoveItemsSameHostMovesSourceAndRemovesStage(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, _, _ := newOpsFixture(t)
	a.put("/src", "note.txt", "hello")
	_, _ = svc.AddRefs(ctx, []Ref{{HostID: "host-a", Path: "/src/note.txt", Name: "note.txt"}})
	items, _ := svc.List(ctx)
	res, err := ops.MoveItems(ctx, items, "host-a", "/dest", transfer.ConflictRename)
	if err != nil {
		t.Fatal(err)
	}
	if res.CompletedCount() != 1 || res.FailedCount() != 0 {
		t.Fatalf("move result = %+v", res)
	}
	if got, ok := a.get("/dest/note.txt"); !ok || got != "hello" {
		t.Fatalf("dest = %q/%v", got, ok)
	}
	if _, ok := a.get("/src/note.txt"); ok {
		t.Fatal("source should be gone after same-host move")
	}
	still, _ := svc.List(ctx)
	if len(still) != 0 {
		t.Fatalf("staged after move = %+v", still)
	}
}

func TestMoveItemsMissingSourceStaysStaged(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, _, _, _ := newOpsFixture(t)
	_, _ = svc.AddRefs(ctx, []Ref{{HostID: "host-a", Path: "/gone.txt", Name: "gone.txt"}})
	items, _ := svc.List(ctx)
	res, err := ops.MoveItems(ctx, items, "host-c", "/dest", transfer.ConflictRename)
	if err != nil {
		t.Fatal(err)
	}
	if res.FailedCount() != 1 || res.CompletedCount() != 0 {
		t.Fatalf("move result = %+v", res)
	}
	still, _ := svc.List(ctx)
	if len(still) != 1 || still[0].Name != "gone.txt" {
		t.Fatalf("failed item must stay staged: %+v", still)
	}
}

func TestMoveItemsSamePathCompletesAndRemovesStage(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, _, _ := newOpsFixture(t)
	a.put("/same", "here.txt", "x")
	_, _ = svc.AddRefs(ctx, []Ref{{HostID: "host-a", Path: "/same/here.txt", Name: "here.txt"}})
	items, _ := svc.List(ctx)
	res, err := ops.MoveItems(ctx, items, "host-a", "/same", transfer.ConflictRename)
	if err != nil {
		t.Fatal(err)
	}
	if res.CompletedCount() != 1 {
		t.Fatalf("move result = %+v", res)
	}
	if got, ok := a.get("/same/here.txt"); !ok || got != "x" {
		t.Fatalf("file changed: %q/%v", got, ok)
	}
	still, _ := svc.List(ctx)
	if len(still) != 0 {
		t.Fatalf("same-path move should unstage: %+v", still)
	}
}

package mountfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

type writableConnectProvider struct {
	*fakeProvider
	seq int64
}

func newWritableConnectProvider(files map[string]string) *writableConnectProvider {
	return &writableConnectProvider{fakeProvider: newFakeProvider("daemon", files)}
}

func (p *writableConnectProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}

func (p *writableConnectProvider) nextModTimeLocked() time.Time {
	p.seq++
	return time.Unix(1700000000+p.seq, 0)
}

func (p *writableConnectProvider) isValidParentLocked(v string) bool {
	parent := path.Dir(v)
	if parent == "/" {
		_, ok := p.nodes["/"]
		return ok
	}
	n, ok := p.nodes[parent]
	return ok && n.isDir
}

func (p *writableConnectProvider) CreateFile(ctx context.Context, providerPath string, r io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	if _, ok := p.nodes[v]; ok {
		return provider.ErrConflict
	}
	if !p.isValidParentLocked(v) {
		return os.ErrNotExist
	}
	p.nodes[v] = &fakeNode{data: data, modTime: p.nextModTimeLocked()}
	return nil
}

func (p *writableConnectProvider) WriteFile(ctx context.Context, providerPath string, r io.Reader, expected time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	node, ok := p.nodes[v]
	if ok {
		if node.isDir {
			return ErrIsDir
		}
		if !expected.IsZero() && !node.modTime.Truncate(time.Millisecond).Equal(expected.Truncate(time.Millisecond)) {
			return provider.ErrConflict
		}
		node.data = data
		node.modTime = p.nextModTimeLocked()
		return nil
	}
	if !p.isValidParentLocked(v) {
		return os.ErrNotExist
	}
	p.nodes[v] = &fakeNode{data: data, modTime: p.nextModTimeLocked()}
	return nil
}

func (p *writableConnectProvider) MkdirSingle(ctx context.Context, providerPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	if _, ok := p.nodes[v]; ok {
		return provider.ErrConflict
	}
	if !p.isValidParentLocked(v) {
		return os.ErrNotExist
	}
	p.nodes[v] = &fakeNode{isDir: true, modTime: p.nextModTimeLocked()}
	return nil
}

func (p *writableConnectProvider) RemoveSingle(ctx context.Context, providerPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	node, ok := p.nodes[v]
	if !ok {
		return os.ErrNotExist
	}
	if node.isDir {
		for key := range p.nodes {
			if key != v && strings.HasPrefix(key, v+"/") {
				return syscall.ENOTEMPTY
			}
		}
	}
	delete(p.nodes, v)
	return nil
}

func (p *writableConnectProvider) RenameNoReplace(ctx context.Context, oldProviderPath, newProviderPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	oldV, err := p.virtualPath(oldProviderPath)
	if err != nil {
		return err
	}
	newV, err := p.virtualPath(newProviderPath)
	if err != nil {
		return err
	}
	if _, ok := p.nodes[oldV]; !ok {
		return os.ErrNotExist
	}
	if _, ok := p.nodes[newV]; ok {
		return provider.ErrConflict
	}
	if !p.isValidParentLocked(newV) {
		return os.ErrNotExist
	}
	moved := make(map[string]*fakeNode)
	for key, node := range p.nodes {
		switch {
		case key == oldV:
			moved[newV] = node
		case strings.HasPrefix(key, oldV+"/"):
			moved[newV+strings.TrimPrefix(key, oldV)] = node
		}
	}
	for key := range p.nodes {
		if key == oldV || strings.HasPrefix(key, oldV+"/") {
			delete(p.nodes, key)
		}
	}
	for key, node := range moved {
		p.nodes[key] = node
	}
	return nil
}

func (p *writableConnectProvider) Mkdir(ctx context.Context, providerPath string) error {
	return p.MkdirSingle(ctx, providerPath)
}

func (p *writableConnectProvider) Rename(ctx context.Context, oldPath, newPath string) error {
	return p.RenameNoReplace(ctx, oldPath, newPath)
}

func (p *writableConnectProvider) DeletePermanent(ctx context.Context, providerPath string) error {
	return p.RemoveSingle(ctx, providerPath)
}

type writableS3Provider struct {
	*fakeProvider
	seq   int64
	etags map[string]string
}

func newWritableS3Provider(files map[string]string) *writableS3Provider {
	return &writableS3Provider{fakeProvider: newFakeProvider("s3", files), etags: make(map[string]string)}
}

func (p *writableS3Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}

func (p *writableS3Provider) currentETagLocked(v string) string {
	if _, ok := p.nodes[v]; !ok {
		return ""
	}
	if etag := p.etags[v]; etag != "" {
		return etag
	}
	etag := fmt.Sprintf("etag-init-%d", len(p.etags)+1)
	p.etags[v] = etag
	return etag
}

func (p *writableS3Provider) ObjectETag(ctx context.Context, providerPath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return "", err
	}
	if _, ok := p.nodes[v]; !ok {
		return "", os.ErrNotExist
	}
	return p.currentETagLocked(v), nil
}

func (p *writableS3Provider) Upload(ctx context.Context, providerPath string, src io.ReaderAt, size int64, etag string, progress func(int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	existing, exists := p.nodes[v]
	if etag == "" {
		if exists {
			return provider.ErrConflict
		}
	} else {
		if !exists || existing.isDir || p.currentETagLocked(v) != etag {
			return provider.ErrConflict
		}
	}
	buf := make([]byte, size)
	if size > 0 {
		if _, err := io.ReadFull(io.NewSectionReader(src, 0, size), buf); err != nil {
			return err
		}
	}
	parent := path.Dir(v)
	if parent != "/" {
		if n, ok := p.nodes[parent]; !ok || !n.isDir {
			return os.ErrNotExist
		}
	}
	p.seq++
	p.nodes[v] = &fakeNode{data: buf, modTime: time.Unix(1700000000+p.seq, 0)}
	p.etags[v] = fmt.Sprintf("etag-%d", p.seq)
	if progress != nil {
		progress(size)
	}
	return nil
}

func (p *writableS3Provider) externalWrite(virtualPath string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq++
	p.nodes[virtualPath] = &fakeNode{data: append([]byte(nil), data...), modTime: time.Unix(1700000000+p.seq, 0)}
	p.etags[virtualPath] = fmt.Sprintf("etag-%d", p.seq)
}

func (p *writableS3Provider) Mkdir(ctx context.Context, providerPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	if _, ok := p.nodes[v]; ok {
		return provider.ErrConflict
	}
	parent := path.Dir(v)
	if parent != "/" {
		if n, ok := p.nodes[parent]; !ok || !n.isDir {
			return os.ErrNotExist
		}
	}
	p.seq++
	p.nodes[v] = &fakeNode{isDir: true, modTime: time.Unix(1700000000+p.seq, 0)}
	return nil
}

func (p *writableS3Provider) DeletePermanent(ctx context.Context, providerPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v, err := p.virtualPath(providerPath)
	if err != nil {
		return err
	}
	node, ok := p.nodes[v]
	if !ok {
		return os.ErrNotExist
	}
	if node.isDir {
		for key := range p.nodes {
			if key != v && strings.HasPrefix(key, v+"/") {
				return errors.New("folder is not empty")
			}
		}
	}
	delete(p.nodes, v)
	delete(p.etags, v)
	return nil
}

func newWritableTestFS(t *testing.T, p provider.FileProvider, root string) *FS {
	t.Helper()
	cfg := DefaultConfig()
	cfg.MetaTTL = time.Minute
	cfg.ReadAheadChunks = 0
	cfg.RetryBackoff = time.Millisecond
	fs, err := New(Options{Provider: p, Root: root, Config: cfg, StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fs.Close() })
	return fs
}

func TestConnectMutationInvalidatesOwnMetadataCache(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/doc.txt": "old"})
	fs := newWritableTestFS(t, fp, "")
	ctx := context.Background()
	entry, err := fs.Stat(ctx, "/doc.txt")
	if err != nil || entry.Size != 3 {
		t.Fatalf("warm stat = %+v, %v", entry, err)
	}
	wh, err := fs.OpenWrite(ctx, "/doc.txt", OpenWriteOptions{Truncate: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wh.WriteAt(ctx, []byte("longer content"), 0); err != nil {
		t.Fatal(err)
	}
	if err := wh.Close(ctx); err != nil {
		t.Fatal(err)
	}
	entry, err = fs.Stat(ctx, "/doc.txt")
	if err != nil || entry.Size != int64(len("longer content")) {
		t.Fatalf("stat after write = %+v, %v", entry, err)
	}
}

func TestConnectWriteCreateReplaceConflictAndInvalidation(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{
		"/existing.txt": "old",
		"/dir/keep.txt": "keep",
	})
	fs := newWritableTestFS(t, fp, "")
	ctx := context.Background()
	if !fs.Writable() {
		t.Fatal("expected writable FS")
	}
	// Warm the root directory cache, then verify mutations invalidate it.
	if _, err := fs.ListDir(ctx, "/"); err != nil {
		t.Fatal(err)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("hello")), 5, WritePrecondition{CreateOnly: true}); err != nil {
		t.Fatalf("create: %v", err)
	}
	entries, err := fs.ListDir(ctx, "/")
	if err != nil {
		t.Fatal(err)
	}
	foundNew := false
	for _, e := range entries {
		if e.Name == "new.txt" && !e.IsDir && e.Size == 5 {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("new file missing after cache invalidation: %+v", entries)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("again")), 5, WritePrecondition{CreateOnly: true}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate create err = %v, want ErrConflict", err)
	}
	version, err := fs.Version(ctx, "/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if version.ModTime.IsZero() || version.Size != 5 {
		t.Fatalf("version = %+v", version)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("bad")), 3, WritePrecondition{ModTime: version.ModTime.Add(time.Second)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale replace err = %v, want ErrConflict", err)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("nope")), 4, WritePrecondition{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("missing precondition err = %v, want ErrConflict", err)
	}
	file, err := fs.Open(ctx, "/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := file.Read(ctx, 0, 100)
	if err != nil || string(data) != "hello" {
		t.Fatalf("content after conflict = %q, %v", data, err)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("updated")), 7, WritePrecondition{ModTime: version.ModTime}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	file2, err := fs.Open(ctx, "/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err = file2.Read(ctx, 0, 100)
	if err != nil || string(data) != "updated" {
		t.Fatalf("updated content = %q, %v", data, err)
	}
	if err := fs.Mkdir(ctx, "/newdir"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Mkdir(ctx, "/newdir"); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate mkdir err = %v", err)
	}
	if err := fs.Rename(ctx, "/new.txt", "/newdir/moved.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Stat(ctx, "/new.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old path after rename err = %v", err)
	}
	if e, err := fs.Stat(ctx, "/newdir/moved.txt"); err != nil || e.Size != 7 {
		t.Fatalf("renamed stat = %+v, %v", e, err)
	}
	if err := fs.Rename(ctx, "/newdir/moved.txt", "/dir/keep.txt"); !errors.Is(err, ErrConflict) {
		t.Fatalf("rename onto existing err = %v", err)
	}
	if err := fs.Remove(ctx, "/newdir"); err == nil {
		t.Fatal("removing non-empty dir should fail")
	}
	if err := fs.Remove(ctx, "/newdir/moved.txt"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Remove(ctx, "/newdir"); err != nil {
		t.Fatal(err)
	}
	if err := fs.Mkdir(ctx, "/"); !errors.Is(err, ErrConflict) {
		t.Fatalf("mkdir root err = %v", err)
	}
	if err := fs.WriteFile(ctx, "/", bytes.NewReader(nil), 0, WritePrecondition{CreateOnly: true}); !errors.Is(err, ErrIsDir) {
		t.Fatalf("write root err = %v", err)
	}
	if err := fs.Remove(ctx, "/"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("remove root err = %v", err)
	}

	// Read-only provider rejects all mutations.
	ro := newFakeProvider("daemon", map[string]string{"/a.txt": "a"})
	roFS := newWritableTestFS(t, ro, "")
	if roFS.Writable() {
		t.Fatal("read-only provider reported writable")
	}
	if err := roFS.WriteFile(ctx, "/b.txt", bytes.NewReader([]byte("b")), 1, WritePrecondition{CreateOnly: true}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only write err = %v", err)
	}
	if err := roFS.Mkdir(ctx, "/d"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only mkdir err = %v", err)
	}
	if err := roFS.Remove(ctx, "/a.txt"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only remove err = %v", err)
	}
	if err := roFS.Rename(ctx, "/a.txt", "/b.txt"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only rename err = %v", err)
	}
}

func TestS3WriteUploadPreconditionsAndUnsupportedRename(t *testing.T) {
	fp := newWritableS3Provider(map[string]string{
		"/photos/existing.txt": "old",
		"/photos/sub/a.txt":    "a",
	})
	fs := newWritableTestFS(t, fp, "/photos")
	ctx := context.Background()
	if !fs.Writable() {
		t.Fatal("expected writable S3 FS")
	}
	if _, err := fs.ListDir(ctx, "/"); err != nil {
		t.Fatal(err)
	}
	version, err := fs.Version(ctx, "/existing.txt")
	if err != nil {
		t.Fatal(err)
	}
	if version.ETag == "" || version.Size != 3 {
		t.Fatalf("s3 version = %+v", version)
	}
	if _, err := fs.Version(ctx, "/sub"); !errors.Is(err, ErrIsDir) {
		t.Fatalf("version on dir err = %v", err)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("hello")), 5, WritePrecondition{CreateOnly: true}); err != nil {
		t.Fatalf("s3 create: %v", err)
	}
	entries, err := fs.ListDir(ctx, "/")
	if err != nil {
		t.Fatal(err)
	}
	foundNew := false
	for _, e := range entries {
		if e.Name == "new.txt" && e.Size == 5 {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("s3 new file missing from invalidated listing: %+v", entries)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("again")), 5, WritePrecondition{CreateOnly: true}); !errors.Is(err, ErrConflict) {
		t.Fatalf("s3 duplicate create err = %v", err)
	}
	newVersion, err := fs.Version(ctx, "/new.txt")
	if err != nil || newVersion.ETag == "" {
		t.Fatalf("new version = %+v, %v", newVersion, err)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("stale")), 5, WritePrecondition{ETag: "wrong-etag"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale s3 replace err = %v", err)
	}
	openFile, err := fs.Open(ctx, "/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := openFile.Read(ctx, 0, 100)
	if string(data) != "hello" {
		t.Fatalf("content after conflict = %q", data)
	}
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("updated")), 7, WritePrecondition{ETag: newVersion.ETag}); err != nil {
		t.Fatalf("s3 replace: %v", err)
	}
	updatedFile, _ := fs.Open(ctx, "/new.txt")
	data, _ = updatedFile.Read(ctx, 0, 100)
	if string(data) != "updated" {
		t.Fatalf("updated s3 content = %q", data)
	}
	// External modification invalidates captured ETag.
	fp.externalWrite("/photos/new.txt", []byte("external"))
	if err := fs.WriteFile(ctx, "/new.txt", bytes.NewReader([]byte("overwrite")), 9, WritePrecondition{ETag: newVersion.ETag}); !errors.Is(err, ErrConflict) {
		t.Fatalf("external conflict err = %v", err)
	}
	if err := fs.Mkdir(ctx, "/folder"); err != nil {
		t.Fatalf("s3 mkdir: %v", err)
	}
	if err := fs.Mkdir(ctx, "/folder"); !errors.Is(err, ErrConflict) {
		t.Fatalf("s3 duplicate mkdir err = %v", err)
	}
	if err := fs.Rename(ctx, "/new.txt", "/folder/new.txt"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("s3 rename err = %v, want ErrUnsupported", err)
	}
	if err := fs.Remove(ctx, "/new.txt"); err != nil {
		t.Fatalf("s3 remove file: %v", err)
	}
	if _, err := fs.Stat(ctx, "/new.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed s3 file stat err = %v", err)
	}
	if err := fs.Remove(ctx, "/folder"); err != nil {
		t.Fatalf("s3 remove empty folder: %v", err)
	}
	if err := fs.Mkdir(ctx, "/"); !errors.Is(err, ErrConflict) {
		t.Fatalf("s3 mkdir root err = %v", err)
	}
	if err := fs.Remove(ctx, "/"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("s3 remove root err = %v", err)
	}
	if err := fs.WriteFile(ctx, "/", bytes.NewReader(nil), 0, WritePrecondition{CreateOnly: true}); !errors.Is(err, ErrIsDir) {
		t.Fatalf("s3 write root err = %v", err)
	}
}

func TestReadOnlyOptionOverridesWritableProvider(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{
		"/a.txt": "a",
	})
	cfg := DefaultConfig()
	cfg.MetaTTL = 0
	fs, err := New(Options{Provider: fp, Config: cfg, ReadOnly: true, StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	ctx := context.Background()
	if fs.Writable() {
		t.Fatal("forced read-only mount reported writable")
	}
	if err := fs.WriteFile(ctx, "/b.txt", bytes.NewReader([]byte("b")), 1, WritePrecondition{CreateOnly: true}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("forced read-only write err = %v", err)
	}
	if _, err := fs.OpenWrite(ctx, "/a.txt", OpenWriteOptions{}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("forced read-only OpenWrite err = %v", err)
	}
}

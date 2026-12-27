package mountfs

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

type blockingListProvider struct {
	*writableConnectProvider
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingListProvider) ListDir(ctx context.Context, path string) ([]provider.Entry, error) {
	entries, err := p.writableConnectProvider.ListDir(ctx, path)
	p.once.Do(func() {
		close(p.started)
		<-p.release
	})
	return entries, err
}

// TestListDirDoesNotCacheStaleEntriesAcrossMutation reproduces the race where a
// ListDir fetch spans a write mutation: the fetch captured the old directory
// listing, the mutation invalidated caches, and the fetch then re-inserted the
// stale entry into the metadata cache after the invalidation.
func TestListDirDoesNotCacheStaleEntriesAcrossMutation(t *testing.T) {
	ctx := context.Background()
	base := newWritableConnectProvider(map[string]string{"/file.txt": "old"})
	prov := &blockingListProvider{
		writableConnectProvider: base,
		started:                 make(chan struct{}),
		release:                 make(chan struct{}),
	}
	fsys, err := New(Options{Provider: prov, Config: DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()

	listDone := make(chan error, 1)
	go func() {
		_, err := fsys.ListDir(ctx, "/")
		listDone <- err
	}()
	<-prov.started

	updated := []byte("new-content")
	if err := fsys.WriteFile(ctx, "/file.txt", strings.NewReader(string(updated)), int64(len(updated)), WritePrecondition{ModTime: time.Unix(1700000000, 0)}); err != nil {
		t.Fatalf("write during list: %v", err)
	}
	close(prov.release)
	if err := <-listDone; err != nil {
		t.Fatalf("list dir: %v", err)
	}

	entry, err := fsys.Stat(ctx, "/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Size != int64(len(updated)) {
		t.Fatalf("stale metadata cached: size=%d want=%d", entry.Size, len(updated))
	}
	f, err := fsys.Open(ctx, "/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := f.Read(ctx, 0, 64)
	if err != nil || string(got) != string(updated) {
		t.Fatalf("read after race = %q, %v; want %q", got, err, updated)
	}
}

type blockingOpenProvider struct {
	*fakeProvider
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingOpenProvider) OpenRead(ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	rc, size, err := p.fakeProvider.OpenRead(ctx, path, r)
	p.once.Do(func() {
		close(p.started)
		<-p.release
	})
	return rc, size, err
}

// TestReadChunkDoesNotCacheStaleDataAcrossInvalidation reproduces the chunk
// cache variant: an in-flight range fetch started before invalidation and
// completed after it must not repopulate the chunk cache with stale bytes.
func TestReadChunkDoesNotCacheStaleDataAcrossInvalidation(t *testing.T) {
	ctx := context.Background()
	base := newFakeProvider("daemon", map[string]string{"/big.txt": "old-data"})
	prov := &blockingOpenProvider{
		fakeProvider: base,
		started:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	fsys, err := New(Options{Provider: prov, Config: DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	f, err := fsys.Open(ctx, "/big.txt")
	if err != nil {
		t.Fatal(err)
	}
	readDone := make(chan error, 1)
	go func() {
		_, err := f.Read(ctx, 0, 64)
		readDone <- err
	}()
	<-prov.started

	prov.setFile("/big.txt", []byte("new-data"))
	if err := fsys.Invalidate("/big.txt"); err != nil {
		t.Fatal(err)
	}
	close(prov.release)
	if err := <-readDone; err != nil {
		t.Fatalf("in-flight read: %v", err)
	}
	_ = f.Close()

	fresh, err := fsys.Open(ctx, "/big.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	got, err := fresh.Read(ctx, 0, 64)
	if err != nil || string(got) != "new-data" {
		t.Fatalf("read after invalidation = %q, %v; want new-data", got, err)
	}
}

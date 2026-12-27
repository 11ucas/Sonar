package mountfs

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func newTestFS(t *testing.T, p provider.FileProvider, root string, mutate func(*Config)) *FS {
	t.Helper()
	cfg := DefaultConfig()
	cfg.MetaTTL = time.Minute
	cfg.ReadAheadChunks = 0
	cfg.RetryBackoff = time.Millisecond
	if mutate != nil {
		mutate(&cfg)
	}
	fs, err := New(Options{Provider: p, Root: root, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fs.Close() })
	return fs
}

func TestFSStatAndListDirCaching(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{
		"/docs/a.txt":     "alpha",
		"/docs/b.txt":     "beta",
		"/docs/sub/c.txt": "gamma",
		"/readme.md":      "root",
	})
	fs := newTestFS(t, fp, "", nil)
	ctx := context.Background()

	entries, err := fs.ListDir(ctx, "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "docs" || entries[1].Name != "readme.md" {
		t.Fatalf("root entries = %+v", entries)
	}
	if !entries[0].IsDir || entries[1].IsDir {
		t.Fatalf("entry types wrong: %+v", entries)
	}
	// Directory metadata is cached from the root listing.
	doc, err := fs.Stat(ctx, "/docs")
	if err != nil || !doc.IsDir {
		t.Fatalf("docs stat = %+v, %v", doc, err)
	}
	// Listing a directory populates child metadata; child Stat must hit cache.
	if sub, err := fs.ListDir(ctx, "/docs"); err != nil || len(sub) != 3 {
		t.Fatalf("docs entries = %+v, %v", sub, err)
	}
	statBefore, listBefore, _ := fp.counts()
	e, err := fs.Stat(ctx, "/docs/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if e.Size != 5 || e.IsDir || e.Name != "a.txt" || e.Path != "/docs/a.txt" {
		t.Fatalf("stat = %+v", e)
	}
	statAfter, listAfter, _ := fp.counts()
	if statAfter != statBefore || listAfter != listBefore {
		t.Fatalf("expected cached child stat, stat %d->%d list %d->%d", statBefore, statAfter, listBefore, listAfter)
	}
	again, err := fs.ListDir(ctx, "/")
	if err != nil || len(again) != 2 {
		t.Fatalf("cached list = %+v, %v", again, err)
	}
	_, listAfter2, _ := fp.counts()
	if listAfter2 != listBefore {
		t.Fatalf("expected cached ListDir, calls %d -> %d", listBefore, listAfter2)
	}
	if _, err := fs.Stat(ctx, "/missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing stat err = %v", err)
	}
	if _, err := fs.ListDir(ctx, "/readme.md"); !errors.Is(err, ErrNotDir) {
		t.Fatalf("ListDir file err = %v", err)
	}
	if _, err := fs.Open(ctx, "/docs"); !errors.Is(err, ErrIsDir) {
		t.Fatalf("Open dir err = %v", err)
	}
	if _, err := fs.Stat(ctx, "relative"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("relative stat err = %v", err)
	}
	if _, err := fs.Stat(ctx, "/../etc"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("traversal stat err = %v", err)
	}
}

func TestFSCacheTTLExpiryAndInvalidate(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/docs/a.txt": "alpha"})
	fs := newTestFS(t, fp, "", func(c *Config) { c.MetaTTL = time.Second })
	now := time.Unix(2000, 0)
	fs.now = func() time.Time { return now }
	ctx := context.Background()

	if _, err := fs.Stat(ctx, "/docs/a.txt"); err != nil {
		t.Fatal(err)
	}
	_, _, _ = fp.counts()
	stat1, list1, _ := fp.counts()
	if _, err := fs.Stat(ctx, "/docs/a.txt"); err != nil {
		t.Fatal(err)
	}
	stat2, list2, _ := fp.counts()
	if stat1 != 1 || stat2 != 1 || list1 != 0 || list2 != 0 {
		t.Fatalf("expected cached stat: %d/%d list %d/%d", stat1, stat2, list1, list2)
	}
	stats := fs.Stats()
	if stats.MetadataHits == 0 || stats.MetadataMisses == 0 {
		t.Fatalf("expected hit/miss stats: %+v", stats)
	}
	now = now.Add(2 * time.Second)
	fp.setFile("/docs/a.txt", []byte("alpha-updated"))
	e, err := fs.Stat(ctx, "/docs/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if e.Size != int64(len("alpha-updated")) {
		t.Fatalf("expected refreshed size, got %d", e.Size)
	}
	stat3, _, _ := fp.counts()
	if stat3 != 2 {
		t.Fatalf("expected stat refetch after TTL, calls=%d", stat3)
	}
	if err := fs.Invalidate("/docs"); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Stat(ctx, "/docs/a.txt"); err != nil {
		t.Fatal(err)
	}
	stat4, _, _ := fp.counts()
	if stat4 != 3 {
		t.Fatalf("expected stat refetch after invalidate, calls=%d", stat4)
	}
}

type slowStatProvider struct {
	*fakeProvider
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *slowStatProvider) Stat(ctx context.Context, providerPath string) (provider.Entry, error) {
	entry, err := p.fakeProvider.Stat(ctx, providerPath)
	p.once.Do(func() { close(p.started) })
	<-p.release
	return entry, err
}

func TestFSInvalidateDropsInFlightStat(t *testing.T) {
	base := newFakeProvider("daemon", map[string]string{"/a.txt": "old"})
	fp := &slowStatProvider{fakeProvider: base, started: make(chan struct{}), release: make(chan struct{})}
	fs := newTestFS(t, fp, "", nil)
	type result struct {
		entry provider.Entry
		err   error
	}
	done := make(chan result, 1)
	go func() {
		entry, err := fs.Stat(context.Background(), "/a.txt")
		done <- result{entry: entry, err: err}
	}()
	select {
	case <-fp.started:
	case <-time.After(5 * time.Second):
		t.Fatal("stat did not reach provider")
	}
	base.setFile("/a.txt", []byte("new-content"))
	if err := fs.Invalidate("/a.txt"); err != nil {
		t.Fatal(err)
	}
	close(fp.release)
	first := <-done
	if first.err != nil || first.entry.Size != 3 {
		t.Fatalf("in-flight stat = %+v, %v", first.entry, first.err)
	}
	got, err := fs.Stat(context.Background(), "/a.txt")
	if err != nil || got.Size != int64(len("new-content")) {
		t.Fatalf("stat after invalidate = %+v, %v", got, err)
	}
}

func TestFSS3PathsAndSubpath(t *testing.T) {
	fp := newFakeProvider("s3", map[string]string{
		"/photos/2026/a.txt":     "hello",
		"/photos/2026/sub/b.txt": "world",
		"/other.txt":             "nope",
	})
	fs := newTestFS(t, fp, "/photos/2026", nil)
	ctx := context.Background()

	root, err := fs.Stat(ctx, "/")
	if err != nil || !root.IsDir || root.Name != "/" {
		t.Fatalf("s3 root = %+v, %v", root, err)
	}
	entries, err := fs.ListDir(ctx, "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "a.txt" || entries[1].Name != "sub" || !entries[1].IsDir {
		t.Fatalf("s3 root entries = %+v", entries)
	}
	file, err := fs.Open(ctx, "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := file.Read(ctx, 0, 100)
	if err != nil || string(data) != "hello" {
		t.Fatalf("s3 read = %q, %v", data, err)
	}
	sub, err := fs.ListDir(ctx, "/sub")
	if err != nil || len(sub) != 1 || sub[0].Name != "b.txt" {
		t.Fatalf("s3 sub = %+v, %v", sub, err)
	}
	if _, err := fs.Stat(ctx, "/other.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("s3 out-of-root stat err = %v", err)
	}
}

func TestFSSubpathGenericRoot(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/docs/a.txt": "alpha", "/other.txt": "other"})
	fs := newTestFS(t, fp, "/docs", nil)
	ctx := context.Background()
	entries, err := fs.ListDir(ctx, "/")
	if err != nil || len(entries) != 1 || entries[0].Name != "a.txt" {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
	file, err := fs.Open(ctx, "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := file.Read(ctx, 0, 10)
	if err != nil || string(data) != "alpha" {
		t.Fatalf("read = %q, %v", data, err)
	}
}

func TestFSSingleFlight(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": "data"})
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fp.setStatHook(func(string) {
		once.Do(func() { close(entered) })
		<-release
	})
	fs := newTestFS(t, fp, "", nil)
	ctx := context.Background()
	const workers = 8
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			e, err := fs.Stat(ctx, "/f.txt")
			if err == nil && (e.Size != 4 || e.Name != "f.txt") {
				err = errors.New("unexpected entry")
			}
			errs <- err
		}()
	}
	<-entered
	close(release)
	for i := 0; i < workers; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	stat, _, _ := fp.counts()
	if stat != 1 {
		t.Fatalf("expected single provider Stat, got %d", stat)
	}
}

func TestFSConcurrencyLimit(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		files["/"+name] = "x"
	}
	fp := newFakeProvider("daemon", files)
	fp.setStatHook(func(string) { time.Sleep(15 * time.Millisecond) })
	fs := newTestFS(t, fp, "", func(c *Config) { c.MaxConcurrent = 2 })
	ctx := context.Background()
	var wg sync.WaitGroup
	for name := range files {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			if _, err := fs.Stat(ctx, p); err != nil {
				t.Errorf("stat %s: %v", p, err)
			}
		}(name)
	}
	wg.Wait()
	fp.mu.Lock()
	maxActive := fp.maxActive
	fp.mu.Unlock()
	if maxActive > 2 || maxActive == 0 {
		t.Fatalf("max concurrent provider calls = %d, want 1..2", maxActive)
	}
}

func TestFSOfflineReconnect(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/a.txt": "x"})
	fp.setOnline(false)
	fs := newTestFS(t, fp, "", nil)
	ctx := context.Background()
	if _, err := fs.Stat(ctx, "/a.txt"); err != nil {
		t.Fatalf("reconnect stat = %v", err)
	}
	fp.mu.Lock()
	connectCalls := fp.connect
	fp.mu.Unlock()
	if connectCalls != 1 {
		t.Fatalf("connect calls = %d, want 1", connectCalls)
	}
	// Force a new stat and failed reconnect.
	fs.now = func() time.Time { return time.Now().Add(time.Hour) }
	fp.setOnline(false)
	fp.mu.Lock()
	fp.connectErr = errFakeConnect
	fp.mu.Unlock()
	if _, err := fs.Stat(ctx, "/a.txt"); !errors.Is(err, errFakeConnect) {
		t.Fatalf("failed reconnect err = %v", err)
	}
}

func TestFSCacheBounds(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{
		"/d1/a.txt": "a", "/d2/b.txt": "b", "/d3/c.txt": "c",
	})
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.MaxMetaEntries = 3
		c.MaxMetaBytes = 1024
	})
	ctx := context.Background()
	for _, dir := range []string{"/d1", "/d2", "/d3"} {
		if _, err := fs.ListDir(ctx, dir); err != nil {
			t.Fatal(err)
		}
	}
	stats := fs.Stats()
	if stats.MetaEntries+stats.DirEntries > 3 {
		t.Fatalf("entries bound exceeded: %+v", stats)
	}
	if stats.MetaBytes > 1024 || stats.Evictions == 0 {
		t.Fatalf("bytes/eviction stats = %+v", stats)
	}
}

func TestFSErrorsAfterClose(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": "0123"})
	fs := newTestFS(t, fp, "", nil)
	ctx := context.Background()
	file, err := fs.Open(ctx, "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := file.ReadAt(ctx, make([]byte, 1), 0); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("closed read err = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fs.Stat(canceled, "/f.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled stat err = %v", err)
	}
	// Reading to EOF uses io.EOF for ReadAt and empty slice for Read.
	file2, _ := fs.Open(ctx, "/f.txt")
	if n, err := file2.ReadAt(ctx, make([]byte, 1), 4); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("ReadAt EOF = %d, %v", n, err)
	}
	if data, err := file2.Read(ctx, 4, 1); err != nil || len(data) != 0 {
		t.Fatalf("Read EOF = %q, %v", data, err)
	}
}

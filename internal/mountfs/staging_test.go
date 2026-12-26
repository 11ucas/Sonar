package mountfs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newStagingTestFS(t *testing.T, p *writableConnectProvider, dir string, quota int64) *FS {
	t.Helper()
	cfg := DefaultConfig()
	cfg.MetaTTL = time.Minute
	cfg.ReadAheadChunks = 0
	cfg.RetryBackoff = time.Millisecond
	cfg.StagingQuotaBytes = quota
	fs, err := New(Options{Provider: p, Config: cfg, StagingDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = fs.Close() })
	return fs
}

func readPath(t *testing.T, fs *FS, path string, size int) string {
	t.Helper()
	f, err := fs.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := f.Read(context.Background(), 0, size)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWriteHandleReadYourWritesAndCommitOnClose(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/doc.txt": "hello world"})
	dir := filepath.Join(t.TempDir(), "staging")
	fs := newStagingTestFS(t, fp, dir, 1<<20)
	ctx := context.Background()
	h, err := fs.OpenWrite(ctx, "/doc.txt", OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if h.Path() != "/doc.txt" || h.Dirty() || h.Size() != 0 {
		// size stays lazy until materialized
		if h.Path() != "/doc.txt" || h.Dirty() {
			t.Fatalf("handle meta path=%s dirty=%v size=%d", h.Path(), h.Dirty(), h.Size())
		}
	}
	data, err := h.Read(ctx, 0, 100)
	if err != nil || string(data) != "hello world" {
		t.Fatalf("initial staged read = %q, %v", data, err)
	}
	if h.Size() != 11 {
		t.Fatalf("size after materialize = %d", h.Size())
	}
	n, err := h.WriteAt(ctx, []byte("HELLO"), 0)
	if err != nil || n != 5 {
		t.Fatalf("write = %d, %v", n, err)
	}
	if !h.Dirty() {
		t.Fatal("handle should be dirty after write")
	}
	data, err = h.Read(ctx, 0, 100)
	if err != nil || string(data) != "HELLO world" {
		t.Fatalf("read-your-writes = %q, %v", data, err)
	}
	if got := readPath(t, fs, "/doc.txt", 100); got != "hello world" {
		t.Fatalf("provider changed before flush: %q", got)
	}
	if err := h.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if got := readPath(t, fs, "/doc.txt", 100); got != "HELLO world" {
		t.Fatalf("provider content after close = %q", got)
	}
	stats := fs.StagingStats()
	if stats.Bytes != 0 || stats.ActiveHandles != 0 {
		t.Fatalf("staging stats after close = %+v", stats)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("staging dir not clean: %v", entries)
	}
	if _, err := h.Read(context.Background(), 0, 1); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("read after close err = %v", err)
	}
}

func TestWriteHandleCreateExclusiveAndDoubleFlush(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/dir/existing.txt": "x"})
	dir := filepath.Join(t.TempDir(), "staging")
	fs := newStagingTestFS(t, fp, dir, 1<<20)
	ctx := context.Background()
	if _, err := fs.OpenWrite(ctx, "/missing.txt", OpenWriteOptions{}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open missing without create err = %v", err)
	}
	if _, err := fs.OpenWrite(ctx, "/dir", OpenWriteOptions{}); !errors.Is(err, ErrIsDir) {
		t.Fatalf("open dir err = %v", err)
	}
	if _, err := fs.OpenWrite(ctx, "/dir/existing.txt", OpenWriteOptions{Exclusive: true}); !errors.Is(err, ErrConflict) {
		t.Fatalf("open existing exclusive err = %v", err)
	}
	h, err := fs.OpenWrite(ctx, "/new.txt", OpenWriteOptions{Create: true, Exclusive: true})
	if err != nil {
		t.Fatal(err)
	}
	if !h.Dirty() {
		t.Fatal("new file should be dirty")
	}
	if _, err := h.WriteAt(ctx, []byte("abc"), 0); err != nil {
		t.Fatal(err)
	}
	if err := h.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if h.Dirty() {
		t.Fatal("handle should be clean after flush")
	}
	if got := readPath(t, fs, "/new.txt", 100); got != "abc" {
		t.Fatalf("after first flush = %q", got)
	}
	if _, err := h.WriteAt(ctx, []byte("d"), 3); err != nil {
		t.Fatal(err)
	}
	if !h.Dirty() {
		t.Fatal("second write should mark dirty")
	}
	if err := h.Flush(ctx); err != nil {
		t.Fatalf("second flush: %v", err)
	}
	if got := readPath(t, fs, "/new.txt", 100); got != "abcd" {
		t.Fatalf("after second flush = %q", got)
	}
	if err := h.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.OpenWrite(ctx, "/new.txt", OpenWriteOptions{Create: true, Exclusive: true}); !errors.Is(err, ErrConflict) {
		t.Fatalf("exclusive create existing err = %v", err)
	}
	// New file with no writes commits an empty file.
	empty, err := fs.OpenWrite(ctx, "/empty.txt", OpenWriteOptions{Create: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := empty.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if got := readPath(t, fs, "/empty.txt", 10); got != "" {
		t.Fatalf("empty file content = %q", got)
	}
}

func TestWriteHandleTruncate(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/f.txt": "abcdefghij"})
	dir := filepath.Join(t.TempDir(), "staging")
	fs := newStagingTestFS(t, fp, dir, 1<<20)
	ctx := context.Background()
	h, err := fs.OpenWrite(ctx, "/f.txt", OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Truncate(ctx, 4); err != nil {
		t.Fatal(err)
	}
	data, err := h.Read(ctx, 0, 100)
	if err != nil || string(data) != "abcd" {
		t.Fatalf("after truncate to 4 = %q, %v", data, err)
	}
	if err := h.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if got := readPath(t, fs, "/f.txt", 100); got != "abcd" {
		t.Fatalf("committed truncate = %q", got)
	}
	// Truncate on open commits an empty file without downloading.
	trunc, err := fs.OpenWrite(ctx, "/f.txt", OpenWriteOptions{Truncate: true})
	if err != nil {
		t.Fatal(err)
	}
	if trunc.Size() != 0 || !trunc.Dirty() {
		t.Fatalf("truncate open size=%d dirty=%v", trunc.Size(), trunc.Dirty())
	}
	if _, err := trunc.WriteAt(ctx, []byte("xy"), 0); err != nil {
		t.Fatal(err)
	}
	if err := trunc.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if got := readPath(t, fs, "/f.txt", 100); got != "xy" {
		t.Fatalf("committed truncated rewrite = %q", got)
	}
}

func TestStagingQuotaAndNoSpace(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/big.txt": "0123456789"})
	dir := filepath.Join(t.TempDir(), "staging")
	fs := newStagingTestFS(t, fp, dir, 8)
	ctx := context.Background()
	h, err := fs.OpenWrite(ctx, "/new.txt", OpenWriteOptions{Create: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.WriteAt(ctx, []byte("hello"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := h.WriteAt(ctx, []byte("1234"), 5); !errors.Is(err, ErrNoSpace) {
		t.Fatalf("quota exceed err = %v, want ErrNoSpace", err)
	}
	if h.Size() != 5 {
		t.Fatalf("size after rejected write = %d", h.Size())
	}
	if _, err := h.WriteAt(ctx, []byte("123"), 5); err != nil {
		t.Fatal(err)
	}
	if stats := fs.StagingStats(); stats.Bytes != 8 || stats.Limit != 8 {
		t.Fatalf("stats at quota = %+v", stats)
	}
	if err := h.Truncate(ctx, 6); err != nil {
		t.Fatal(err)
	}
	if stats := fs.StagingStats(); stats.Bytes != 6 {
		t.Fatalf("stats after shrink = %+v", stats)
	}
	if err := h.Close(ctx); err != nil {
		t.Fatal(err)
	}
	// Materializing a file larger than the quota fails with ErrNoSpace.
	big, err := fs.OpenWrite(ctx, "/big.txt", OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := big.WriteAt(ctx, []byte("x"), 0); !errors.Is(err, ErrNoSpace) {
		t.Fatalf("materialize over quota err = %v, want ErrNoSpace", err)
	}
	if err := big.Discard(); err != nil {
		t.Fatal(err)
	}
	if got := readPath(t, fs, "/big.txt", 100); got != "0123456789" {
		t.Fatalf("provider content changed after failed staged write: %q", got)
	}
	if stats := fs.StagingStats(); stats.Bytes != 0 {
		t.Fatalf("staging bytes after discard = %+v", stats)
	}
}

func TestStagingConflictPreservesRecoveryAndDiscard(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/f.txt": "base"})
	dir := filepath.Join(t.TempDir(), "staging")
	fs := newStagingTestFS(t, fp, dir, 1<<20)
	ctx := context.Background()
	h, err := fs.OpenWrite(ctx, "/f.txt", OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.WriteAt(ctx, []byte("changed"), 0); err != nil {
		t.Fatal(err)
	}
	// Remote modification after open invalidates the captured modification time.
	if err := fp.WriteFile(ctx, "/f.txt", strings.NewReader("external"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(ctx); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflicting close err = %v, want ErrConflict", err)
	}
	if err := fs.Invalidate("/"); err != nil {
		t.Fatal(err)
	}
	if got := readPath(t, fs, "/f.txt", 100); got != "external" {
		t.Fatalf("remote content after conflict = %q", got)
	}
	if stats := fs.StagingStats(); stats.Bytes != 7 {
		t.Fatalf("conflict staging stats = %+v", stats)
	}
	// Reopening the same staging directory discovers the dirty file.
	fs2, err := New(Options{Provider: fp, Config: DefaultConfig(), StagingDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer fs2.Close()
	recovered := fs2.RecoveredStaging()
	if len(recovered) != 1 || recovered[0].VirtualPath != "/f.txt" || recovered[0].Size != 7 {
		t.Fatalf("recovered = %+v", recovered)
	}
	data, err := os.ReadFile(fs2.stageDataPath(recovered[0].ID))
	if err != nil || string(data) != "changed" {
		t.Fatalf("recovered data = %q, %v", data, err)
	}
	if err := fs2.DiscardStaging(recovered[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(fs2.RecoveredStaging()) != 0 || fs2.StagingStats().Bytes != 0 {
		t.Fatalf("recovered not cleared: %+v", fs2.RecoveredStaging())
	}
	if _, err := os.Stat(filepath.Join(dir, recovered[0].ID+".data")); !os.IsNotExist(err) {
		t.Fatalf("data file still exists: %v", err)
	}
}

func TestStagingCrashRecoveryAndFlushWrites(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/a.txt": "a", "/b.txt": "b"})
	dir := filepath.Join(t.TempDir(), "staging")
	fs := newStagingTestFS(t, fp, dir, 1<<20)
	ctx := context.Background()
	h1, err := fs.OpenWrite(ctx, "/a.txt", OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h1.WriteAt(ctx, []byte("A1"), 0); err != nil {
		t.Fatal(err)
	}
	h2, err := fs.OpenWrite(ctx, "/c.txt", OpenWriteOptions{Create: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h2.WriteAt(ctx, []byte("C1"), 0); err != nil {
		t.Fatal(err)
	}
	if err := fs.FlushWrites(ctx); err != nil {
		t.Fatalf("FlushWrites: %v", err)
	}
	if got := readPath(t, fs, "/a.txt", 100); got != "A1" {
		t.Fatalf("flushwrites a = %q", got)
	}
	if got := readPath(t, fs, "/c.txt", 100); got != "C1" {
		t.Fatalf("flushwrites c = %q", got)
	}
	if h1.Dirty() || h2.Dirty() {
		t.Fatalf("handles still dirty after FlushWrites")
	}
	if err := h1.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h2.Close(ctx); err != nil {
		t.Fatal(err)
	}

	// Simulate a crash while a dirty handle is open.
	crashDir := filepath.Join(t.TempDir(), "crash-staging")
	fsCrash := newStagingTestFS(t, fp, crashDir, 1<<20)
	crash, err := fsCrash.OpenWrite(ctx, "/a.txt", OpenWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := crash.WriteAt(ctx, []byte("dirty"), 0); err != nil {
		t.Fatal(err)
	}
	crash.mu.Lock()
	_ = crash.file.Close()
	crash.mu.Unlock()
	// New process scans the staging directory.
	fresh := newStagingTestFS(t, fp, crashDir, 1<<20)
	recovered := fresh.RecoveredStaging()
	if len(recovered) != 1 || recovered[0].VirtualPath != "/a.txt" || recovered[0].Size != 5 {
		t.Fatalf("crash recovered = %+v", recovered)
	}
	if stats := fresh.StagingStats(); stats.Bytes != 5 || stats.Recovered != 1 {
		t.Fatalf("crash stats = %+v", stats)
	}
	// Orphan data files without metadata are cleaned up on the next scan.
	orphanDir := filepath.Join(t.TempDir(), "orphan")
	if err := os.MkdirAll(orphanDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphanDir, "orphan.data"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Provider: fp, Config: DefaultConfig(), StagingDir: orphanDir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(orphanDir, "orphan.data")); !os.IsNotExist(err) {
		t.Fatalf("orphan data should be removed: %v", err)
	}
}

func TestOpenWriteRequiresStagingAndWritable(t *testing.T) {
	fp := newWritableConnectProvider(map[string]string{"/a.txt": "a"})
	cfg := DefaultConfig()
	cfg.MetaTTL = 0
	fs, err := New(Options{Provider: fp, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if _, err := fs.OpenWrite(context.Background(), "/a.txt", OpenWriteOptions{}); !errors.Is(err, ErrNoStaging) {
		t.Fatalf("missing staging dir err = %v", err)
	}
	ro := newFakeProvider("daemon", map[string]string{"/a.txt": "a"})
	roFS, err := New(Options{Provider: ro, Config: cfg, StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer roFS.Close()
	if _, err := roFS.OpenWrite(context.Background(), "/a.txt", OpenWriteOptions{}); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("read-only open write err = %v", err)
	}
}

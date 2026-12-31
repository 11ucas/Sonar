package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCopyStateBufferReuseAndCap(t *testing.T) {
	st := newCopyState(context.Background(), nil, nil, 0, 0)

	first := st.acquireBuffer(64 << 10)
	if len(first) != 64<<10 {
		t.Fatalf("buffer length = %d, want %d", len(first), 64<<10)
	}
	st.releaseBuffer(first)

	reused := st.acquireBuffer(8 << 10)
	if len(reused) != 8<<10 {
		t.Fatalf("reused buffer length = %d, want %d", len(reused), 8<<10)
	}
	if cap(reused) != cap(first) || &reused[0] != &first[0] {
		t.Fatal("buffer was not reused from the copy state pool")
	}
	st.releaseBuffer(reused)

	capped := st.acquireBuffer(1 << 20)
	if len(capped) != copyBufferSize {
		t.Fatalf("large buffer length = %d, want %d", len(capped), copyBufferSize)
	}
	if cap(capped) != copyBufferSize {
		t.Fatalf("large buffer capacity = %d, want %d", cap(capped), copyBufferSize)
	}
	st.releaseBuffer(capped)
}

func TestCopyStateProgressNeverRegresses(t *testing.T) {
	var last int64
	regressed := false
	st := newCopyState(context.Background(), nil, func(copied, total int64) {
		if copied < last {
			regressed = true
		}
		last = copied
	}, 10_000, 0)

	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				st.add(1)
			}
		}()
	}
	wg.Wait()
	if regressed {
		t.Fatalf("progress regressed before final value %d", last)
	}
	if last != 4_000 {
		t.Fatalf("progress after concurrent adds = %d, want 4000", last)
	}
	st.finish()
	if last != 10_000 {
		t.Fatalf("final progress = %d, want 10000", last)
	}
}

func disableTreeClone(t *testing.T) {
	t.Helper()
	orig := cloneTreeFn
	cloneTreeFn = nil
	t.Cleanup(func() { cloneTreeFn = orig })
}

func TestCopyWithWorkerPoolBoundedConcurrency(t *testing.T) {
	disableTreeClone(t)
	origLimit := copyWorkerLimitFn
	origWorker := copyFileWorkerFn
	defer func() {
		copyWorkerLimitFn = origLimit
		copyFileWorkerFn = origWorker
	}()

	copyWorkerLimitFn = func() int { return 3 }
	const fileCount = 12
	var active, peak atomic.Int32
	release := make(chan struct{})
	var releaseOnce sync.Once
	copyFileWorkerFn = func(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) error {
		current := active.Add(1)
		defer active.Add(-1)
		for {
			old := peak.Load()
			if current <= old || peak.CompareAndSwap(old, current) {
				break
			}
		}
		if current >= 3 {
			releaseOnce.Do(func() { close(release) })
		}
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		return origWorker(ctx, src, dst, info, st)
	}

	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < fileCount; i++ {
		name := fmt.Sprintf("file-%02d.txt", i)
		if err := os.WriteFile(filepath.Join(src, name), []byte("payload-"+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(root, "dst")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := New(nil).Copy(ctx, src, dst); err != nil {
		t.Fatalf("copy with worker pool: %v", err)
	}
	if got := peak.Load(); got != 3 {
		t.Fatalf("peak concurrent file copies = %d, want bounded pool of 3", got)
	}
	for i := 0; i < fileCount; i++ {
		name := fmt.Sprintf("file-%02d.txt", i)
		got, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "payload-"+name {
			t.Fatalf("%s content = %q", name, got)
		}
	}
}

func TestCopyWithWorkerPoolAggregatesErrorsAndCleansStaging(t *testing.T) {
	disableTreeClone(t)
	origLimit := copyWorkerLimitFn
	origWorker := copyFileWorkerFn
	defer func() {
		copyWorkerLimitFn = origLimit
		copyFileWorkerFn = origWorker
	}()

	copyWorkerLimitFn = func() int { return 2 }
	errA := errors.New("copy a failed")
	errB := errors.New("copy b failed")
	var arrivals atomic.Int32
	release := make(chan struct{})
	copyFileWorkerFn = func(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) error {
		if arrivals.Add(1) == 2 {
			close(release)
		}
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		if filepath.Base(src) == "a.txt" {
			return errA
		}
		return errB
	}

	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(root, "dst")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := New(nil).Copy(ctx, src, dst)
	if !errors.Is(err, errA) || !errors.Is(err, errB) {
		t.Fatalf("copy error = %v, want both aggregated errors", err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial destination left behind: %v", err)
	}
	assertNoCopyTemps(t, root)
}

func TestCopyWithWorkerPoolCancellationCleansStaging(t *testing.T) {
	disableTreeClone(t)
	origLimit := copyWorkerLimitFn
	origWorker := copyFileWorkerFn
	defer func() {
		copyWorkerLimitFn = origLimit
		copyFileWorkerFn = origWorker
	}()

	copyWorkerLimitFn = func() int { return 2 }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{}, 1)
	copyFileWorkerFn = func(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) error {
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return ctx.Err()
	}
	go func() {
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()

	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if err := os.WriteFile(filepath.Join(src, fmt.Sprintf("file-%d.txt", i)), []byte("payload"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(root, "dst")
	err := New(nil).Copy(ctx, src, dst)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("copy error = %v, want context.Canceled", err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial destination left behind: %v", err)
	}
	assertNoCopyTemps(t, root)
}

func TestCopyFallsBackWhenTreeCloneFails(t *testing.T) {
	origClone := cloneTreeFn
	defer func() { cloneTreeFn = origClone }()

	var calls atomic.Int32
	cloneTreeFn = func(src, dst string) (bool, error) {
		calls.Add(1)
		if err := os.MkdirAll(dst, 0o700); err != nil {
			return false, err
		}
		if err := os.WriteFile(filepath.Join(dst, "partial-clone"), []byte("partial"), 0o600); err != nil {
			return false, err
		}
		if err := os.Chmod(dst, 0o555); err != nil {
			return false, err
		}
		return false, errors.New("clone unsupported")
	}

	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(src, "sub", "note.txt")
	if err := os.WriteFile(note, []byte("payload"), 0o640); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(note, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dst")
	if err := New(nil).Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("copy fallback: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("clone attempts = %d, want 1", calls.Load())
	}
	if _, err := os.Lstat(filepath.Join(dst, "partial-clone")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial clone artifact leaked into destination: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "sub", "note.txt"))
	if err != nil || string(got) != "payload" {
		t.Fatalf("fallback content = %q err=%v", got, err)
	}
	info, err := os.Stat(filepath.Join(dst, "sub", "note.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Fatalf("fallback mode = %o, want 640", info.Mode().Perm())
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf("fallback mtime = %v, want %v", info.ModTime(), oldTime)
	}
	assertNoCopyTemps(t, root)
}

func TestCopyPreservesReadOnlyAndMergesIntoExistingDirectory(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dst, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "note.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "nested.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	readOnlySrc := filepath.Join(src, "readonly.txt")
	if err := os.WriteFile(readOnlySrc, []byte("read-only"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2021, 6, 7, 8, 9, 10, 0, time.UTC)
	if err := os.Chtimes(readOnlySrc, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readOnlySrc, 0o444); err != nil {
		t.Fatal(err)
	}
	readOnlyDst := filepath.Join(dst, "readonly.txt")
	t.Cleanup(func() {
		_ = os.Chmod(readOnlySrc, 0o644)
		_ = os.Chmod(readOnlyDst, 0o644)
	})
	if err := os.WriteFile(filepath.Join(dst, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "note.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "sub", "keep2.txt"), []byte("keep2"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := New(nil).Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("merge copy: %v", err)
	}
	checks := map[string]string{
		"note.txt":       "new",
		"keep.txt":       "keep",
		"sub/nested.txt": "nested",
		"sub/keep2.txt":  "keep2",
		"readonly.txt":   "read-only",
	}
	for rel, want := range checks {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q err=%v, want %q", rel, got, err, want)
		}
	}
	info, err := os.Stat(readOnlyDst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o222 != 0 {
		t.Fatalf("read-only destination mode = %o", info.Mode().Perm())
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf("read-only destination mtime = %v, want %v", info.ModTime(), oldTime)
	}
	assertNoCopyTemps(t, root)
}

func assertNoCopyTemps(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".sonar-copy-") || strings.HasPrefix(entry.Name(), ".sonar-move-") {
			t.Fatalf("temp artifact left behind: %s", entry.Name())
		}
	}
}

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

// forceParallelCopy disables the tree/file fast paths and pins the worker
// count so tests exercise the portable parallel copy path on any machine.
func forceParallelCopy(t *testing.T, workers int) {
	t.Helper()
	origClone := cloneTreeFn
	origCopyFile := platformCopyFileFn
	origWorkerCount := copyWorkerCountFn
	cloneTreeFn = func(string, string) bool { return false }
	platformCopyFileFn = func(context.Context, string, string, os.FileInfo, *copyState) (bool, bool, error) {
		return false, false, nil
	}
	copyWorkerCountFn = func(tasks int) int {
		if tasks <= 1 {
			return 1
		}
		if tasks < workers {
			return tasks
		}
		return workers
	}
	t.Cleanup(func() {
		cloneTreeFn = origClone
		platformCopyFileFn = origCopyFile
		copyWorkerCountFn = origWorkerCount
	})
}

type copyFixtureFile struct {
	rel  string
	data string
	mode os.FileMode
}

func buildCopyFixture(t *testing.T) (src string, fileCount int, total int64) {
	t.Helper()
	root := t.TempDir()
	src = filepath.Join(root, "tree")
	dirs := []string{"", "sub", "sub/deep", "empty"}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(src, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	baseTime := time.Date(2023, 7, 8, 9, 10, 11, 0, time.UTC)
	var files []copyFixtureFile
	for i := 0; i < 12; i++ {
		data := strings.Repeat(fmt.Sprintf("line-%02d-", i), 64*(i+1))
		if i == 0 {
			data = ""
		}
		if i == 2 {
			// Larger than copyBufferSize so a single file spans many chunks.
			data = strings.Repeat("0123456789abcdef", (300*1024)/16)
		}
		mode := os.FileMode(0o644)
		if i%3 == 0 {
			mode = 0o640
		}
		files = append(files, copyFixtureFile{rel: fmt.Sprintf("file_%02d.bin", i), data: data, mode: mode})
	}
	files = append(files,
		copyFixtureFile{rel: filepath.Join("sub", "alpha.txt"), data: "alpha", mode: 0o644},
		copyFixtureFile{rel: filepath.Join("sub", "beta.txt"), data: strings.Repeat("beta", 1000), mode: 0o640},
		copyFixtureFile{rel: filepath.Join("sub", "deep", "gamma.txt"), data: "gamma", mode: 0o644},
		copyFixtureFile{rel: filepath.Join("sub", "deep", "delta.txt"), data: "", mode: 0o600},
	)
	for i, f := range files {
		p := filepath.Join(src, f.rel)
		if err := os.WriteFile(p, []byte(f.data), f.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, f.mode); err != nil {
			t.Fatal(err)
		}
		modTime := baseTime.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, modTime, modTime); err != nil {
			t.Fatal(err)
		}
		total += int64(len(f.data))
	}
	if runtime.GOOS != "windows" {
		readOnly := filepath.Join(src, "readonly.txt")
		if err := os.WriteFile(readOnly, []byte("read-only"), 0o444); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(readOnly, 0o444); err != nil {
			t.Fatal(err)
		}
		modTime := baseTime.Add(100 * time.Minute)
		if err := os.Chtimes(readOnly, modTime, modTime); err != nil {
			t.Fatal(err)
		}
		files = append(files, copyFixtureFile{rel: "readonly.txt"})
		total += int64(len("read-only"))
	}
	// Symlinks are best-effort on Windows where privilege may be unavailable.
	haveSymlinks := true
	for _, link := range []struct{ name, target string }{
		{"link-file", "file_01.bin"},
		{"link-dir", "sub"},
		{"broken-link", "does-not-exist"},
	} {
		if err := os.Symlink(link.target, filepath.Join(src, link.name)); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatalf("create symlink %s: %v", link.name, err)
			}
			haveSymlinks = false
			break
		}
	}
	_ = haveSymlinks

	dirTimes := []struct {
		rel  string
		mode os.FileMode
		off  time.Duration
	}{
		{"sub", 0o750, 200 * time.Minute},
		{filepath.Join("sub", "deep"), 0o711, 201 * time.Minute},
		{"empty", 0o701, 202 * time.Minute},
		{"", 0o750, 203 * time.Minute},
	}
	for _, d := range dirTimes {
		p := filepath.Join(src, d.rel)
		if err := os.Chmod(p, d.mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range dirTimes {
		p := filepath.Join(src, d.rel)
		modTime := baseTime.Add(d.off)
		if err := os.Chtimes(p, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	return src, len(files), total
}

type copyTreeEntry struct {
	rel     string
	kind    string
	perm    os.FileMode
	modTime time.Time
	data    string
	link    string
}

func snapshotCopyTree(t *testing.T, root string) []copyTreeEntry {
	t.Helper()
	var entries []copyTreeEntry
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := copyTreeEntry{rel: rel, perm: info.Mode().Perm(), modTime: info.ModTime()}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			entry.kind = "symlink"
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			entry.link = target
		case info.IsDir():
			entry.kind = "dir"
		case info.Mode().IsRegular():
			entry.kind = "file"
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			entry.data = string(data)
		default:
			entry.kind = "other"
		}
		entries = append(entries, entry)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return entries
}

func assertCopyTreesEqual(t *testing.T, label, wantRoot, gotRoot string) {
	t.Helper()
	want := snapshotCopyTree(t, wantRoot)
	got := snapshotCopyTree(t, gotRoot)
	if len(want) != len(got) {
		t.Fatalf("%s: entry count=%d, want %d", label, len(got), len(want))
	}
	for i := range want {
		w, g := want[i], got[i]
		if w.rel != g.rel {
			t.Fatalf("%s: entry[%d] rel=%q, want %q", label, i, g.rel, w.rel)
		}
		if w.kind != g.kind {
			t.Fatalf("%s: %s kind=%q, want %q", label, w.rel, g.kind, w.kind)
		}
		switch w.kind {
		case "symlink":
			if w.link != g.link {
				t.Fatalf("%s: %s link=%q, want %q", label, w.rel, g.link, w.link)
			}
			continue
		case "file":
			if w.data != g.data {
				t.Fatalf("%s: %s content differs (len %d vs %d)", label, w.rel, len(g.data), len(w.data))
			}
		}
		if !w.modTime.Equal(g.modTime) {
			t.Fatalf("%s: %s mtime=%v, want %v", label, w.rel, g.modTime, w.modTime)
		}
		if runtime.GOOS != "windows" && w.perm != g.perm {
			t.Fatalf("%s: %s mode=%o, want %o", label, w.rel, g.perm, w.perm)
		}
	}
}

func countRegularFiles(t *testing.T, root string) int {
	t.Helper()
	count := 0
	if err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			count++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertNoCopyArtifacts(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sonar-copy-") || strings.HasPrefix(e.Name(), ".sonar-move-") {
			t.Fatalf("temp artifact left behind: %s", e.Name())
		}
	}
}

func TestParallelCopyMatchesSerialTree(t *testing.T) {
	forceParallelCopy(t, 4)
	src, fileCount, _ := buildCopyFixture(t)
	root := filepath.Dir(src)
	serialDst := filepath.Join(root, "serial-copy")
	parallelDst := filepath.Join(root, "parallel-copy")

	parallelCountFn := copyWorkerCountFn
	p := New(nil)

	copyWorkerCountFn = func(int) int { return 1 }
	if err := p.Copy(context.Background(), src, serialDst); err != nil {
		t.Fatalf("serial copy: %v", err)
	}
	copyWorkerCountFn = parallelCountFn
	if err := p.Copy(context.Background(), src, parallelDst); err != nil {
		t.Fatalf("parallel copy: %v", err)
	}

	assertCopyTreesEqual(t, "serial vs source", src, serialDst)
	assertCopyTreesEqual(t, "parallel vs source", src, parallelDst)
	if got := countRegularFiles(t, parallelDst); got != fileCount {
		t.Fatalf("parallel copy file count=%d, want %d", got, fileCount)
	}
}

func TestParallelCopyFailureCancelsWorkersAndCleansStaging(t *testing.T) {
	forceParallelCopy(t, 4)
	const fileSize = 32 * 1024
	src := buildManyFiles(t, 24, fileSize)
	root := filepath.Dir(src)
	failName := "file_000.bin"

	var started atomic.Int32
	ready := make(chan struct{})
	var readyOnce sync.Once
	portableCopy := platformCopyFileFn
	platformCopyFileFn = func(ctx context.Context, srcPath, dstPath string, info os.FileInfo, st *copyState) (bool, bool, error) {
		if started.Add(1) >= 2 {
			readyOnce.Do(func() { close(ready) })
		}
		if filepath.Base(srcPath) == failName {
			select {
			case <-ready:
			case <-time.After(2 * time.Second):
			}
			return false, false, errors.New("simulated parallel copy failure")
		}
		select {
		case <-ctx.Done():
			return false, false, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
		return false, false, nil
	}
	t.Cleanup(func() { platformCopyFileFn = portableCopy })

	p := New(nil)
	dst := filepath.Join(root, "dst-copy")
	err := p.Copy(context.Background(), src, dst)
	if err == nil || !strings.Contains(err.Error(), "simulated parallel copy failure") {
		t.Fatalf("copy error=%v, want simulated failure", err)
	}
	if started.Load() < 2 {
		t.Fatalf("only %d worker(s) started; parallel copy did not overlap", started.Load())
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination left behind after failure: %v", err)
	}
	assertNoCopyArtifacts(t, root)
	if got, err := os.ReadFile(filepath.Join(src, failName)); err != nil || len(got) != fileSize {
		t.Fatalf("source damaged after failure: len=%d err=%v", len(got), err)
	}
}

func TestParallelCopyCancelStopsWorkersAndCleansStaging(t *testing.T) {
	forceParallelCopy(t, 4)
	const fileSize = 64 * 1024
	src := buildManyFiles(t, 32, fileSize)
	root := filepath.Dir(src)
	dst := filepath.Join(root, "dst-copy")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var cancelled atomic.Bool
	p := New(nil)
	err := p.CopyWithProgress(ctx, src, dst, func(copied, total int64) {
		if copied > 0 && cancelled.CompareAndSwap(false, true) {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled parallel copy error=%v, want context.Canceled", err)
	}
	if !cancelled.Load() {
		t.Fatal("progress callback was not invoked")
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination left behind after cancel: %v", err)
	}
	assertNoCopyArtifacts(t, root)
	if got := countRegularFiles(t, src); got != 32 {
		t.Fatalf("source files=%d, want 32", got)
	}
}

func TestParallelCopyProgressCallbackSerialized(t *testing.T) {
	forceParallelCopy(t, 4)
	const (
		fileCount = 24
		fileSize  = 64 * 1024
	)
	src := buildManyFiles(t, fileCount, fileSize)
	root := filepath.Dir(src)
	dst := filepath.Join(root, "dst-copy")
	expectedTotal := int64(fileCount * fileSize)

	var inFlight atomic.Int32
	var concurrent atomic.Bool
	var calls atomic.Int32
	var invalid atomic.Bool
	var sawTotal atomic.Bool
	p := New(nil)
	err := p.CopyWithProgress(context.Background(), src, dst, func(copied, total int64) {
		calls.Add(1)
		if inFlight.Add(1) > 1 {
			concurrent.Store(true)
		}
		if copied < 0 || copied > expectedTotal || total != expectedTotal {
			invalid.Store(true)
		}
		if copied == expectedTotal && total == expectedTotal {
			sawTotal.Store(true)
		}
		time.Sleep(100 * time.Microsecond)
		inFlight.Add(-1)
	})
	if err != nil {
		t.Fatalf("parallel copy: %v", err)
	}
	if concurrent.Load() {
		t.Fatal("progress callback was invoked concurrently")
	}
	if invalid.Load() {
		t.Fatalf("progress callback reported out-of-range values (want total=%d)", expectedTotal)
	}
	if calls.Load() < 2 {
		t.Fatalf("progress callback calls=%d, want at least 2", calls.Load())
	}
	if !sawTotal.Load() {
		t.Fatalf("progress callback never reported final total %d", expectedTotal)
	}
	if got := countRegularFiles(t, dst); got != fileCount {
		t.Fatalf("copied files=%d, want %d", got, fileCount)
	}
}

func buildManyFiles(t *testing.T, count, size int) string {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte(strings.Repeat("z", size))
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("file_%03d.bin", i)
		if err := os.WriteFile(filepath.Join(src, name), payload, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return src
}

func TestCopyWorkerCountBounds(t *testing.T) {
	if got := defaultCopyWorkerCount(0); got != 1 {
		t.Fatalf("workers for 0 tasks=%d, want 1", got)
	}
	if got := defaultCopyWorkerCount(1); got != 1 {
		t.Fatalf("workers for 1 task=%d, want 1", got)
	}
	if got := defaultCopyWorkerCount(2); got < 1 || got > 2 {
		t.Fatalf("workers for 2 tasks=%d", got)
	}
	if got := defaultCopyWorkerCount(100); got < 1 || got > copyMaxWorkers {
		t.Fatalf("workers for 100 tasks=%d, want <= %d", got, copyMaxWorkers)
	}
}

func TestParallelCopySmallAndMergeCases(t *testing.T) {
	forceParallelCopy(t, 4)
	p := New(nil)
	ctx := context.Background()

	t.Run("single file", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "one.txt")
		if err := os.WriteFile(src, []byte("single"), 0o640); err != nil {
			t.Fatal(err)
		}
		oldTime := time.Date(2022, 2, 3, 4, 5, 6, 0, time.UTC)
		if err := os.Chtimes(src, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, "copy.txt")
		if err := p.Copy(ctx, src, dst); err != nil {
			t.Fatalf("copy single file: %v", err)
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != "single" {
			t.Fatalf("copied single content=%q err=%v", got, err)
		}
		fi, err := os.Lstat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if !fi.ModTime().Equal(oldTime) {
			t.Fatalf("single file mtime=%v, want %v", fi.ModTime(), oldTime)
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
			t.Fatalf("single file mode=%o, want 640", fi.Mode().Perm())
		}
	})

	t.Run("empty directory", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "empty")
		if err := os.Mkdir(src, 0o701); err != nil {
			t.Fatal(err)
		}
		oldTime := time.Date(2022, 4, 5, 6, 7, 8, 0, time.UTC)
		if err := os.Chtimes(src, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, "empty-copy")
		if err := p.Copy(ctx, src, dst); err != nil {
			t.Fatalf("copy empty dir: %v", err)
		}
		fi, err := os.Lstat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if !fi.IsDir() {
			t.Fatalf("empty copy is not a directory: mode=%v", fi.Mode())
		}
		if entries, err := os.ReadDir(dst); err != nil || len(entries) != 0 {
			t.Fatalf("empty copy entries=%d err=%v", len(entries), err)
		}
		if !fi.ModTime().Equal(oldTime) {
			t.Fatalf("empty dir mtime=%v, want %v", fi.ModTime(), oldTime)
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o701 {
			t.Fatalf("empty dir mode=%o, want 701", fi.Mode().Perm())
		}
	})

	t.Run("single symlink", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "link")
		if err := os.Symlink("target-name", src); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlink creation unavailable on windows: %v", err)
			}
			t.Fatal(err)
		}
		dst := filepath.Join(root, "link-copy")
		if err := p.Copy(ctx, src, dst); err != nil {
			t.Fatalf("copy symlink: %v", err)
		}
		target, err := os.Readlink(dst)
		if err != nil || target != "target-name" {
			t.Fatalf("copied symlink target=%q err=%v", target, err)
		}
	})

	t.Run("merge into existing directory", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "src")
		dst := filepath.Join(root, "dst")
		for _, d := range []string{src, filepath.Join(src, "swap"), filepath.Join(src, "sub"), filepath.Join(src, "sub", "nested"), dst, filepath.Join(dst, "sub"), filepath.Join(dst, "flip")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		write := func(path, content string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(filepath.Join(src, "a.txt"), "new-a")
		write(filepath.Join(src, "only-src.txt"), "only-src")
		write(filepath.Join(src, "flip"), "now-file")
		write(filepath.Join(src, "swap", "child.txt"), "child")
		write(filepath.Join(src, "sub", "fresh.txt"), "fresh")
		write(filepath.Join(src, "sub", "nested", "n.txt"), "n")

		write(filepath.Join(dst, "a.txt"), "old-a")
		write(filepath.Join(dst, "extra.txt"), "extra")
		write(filepath.Join(dst, "swap"), "old-swap-file")
		write(filepath.Join(dst, "sub", "fresh.txt"), "old-fresh")
		write(filepath.Join(dst, "sub", "old.txt"), "old")
		write(filepath.Join(dst, "flip", "inside.txt"), "old-dir")

		oldTime := time.Date(2022, 8, 9, 10, 11, 12, 0, time.UTC)
		if err := os.Chtimes(src, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" {
			if err := os.Chmod(src, 0o750); err != nil {
				t.Fatal(err)
			}
		}

		if err := p.Copy(ctx, src, dst); err != nil {
			t.Fatalf("merge copy: %v", err)
		}
		check := func(rel, want string) {
			t.Helper()
			got, err := os.ReadFile(filepath.Join(dst, rel))
			if err != nil || string(got) != want {
				t.Fatalf("%s content=%q err=%v, want %q", rel, got, err, want)
			}
		}
		check("a.txt", "new-a")
		check("only-src.txt", "only-src")
		check("flip", "now-file")
		check("extra.txt", "extra")
		check(filepath.Join("swap", "child.txt"), "child")
		check(filepath.Join("sub", "fresh.txt"), "fresh")
		check(filepath.Join("sub", "old.txt"), "old")
		check(filepath.Join("sub", "nested", "n.txt"), "n")
		if fi, err := os.Lstat(filepath.Join(dst, "swap")); err != nil || !fi.IsDir() {
			t.Fatalf("swap should be a directory: info=%v err=%v", fi, err)
		}
		if fi, err := os.Lstat(filepath.Join(dst, "flip")); err != nil || fi.IsDir() {
			t.Fatalf("flip should be a regular file: info=%v err=%v", fi, err)
		}
		fi, err := os.Lstat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if !fi.ModTime().Equal(oldTime) {
			t.Fatalf("merged root mtime=%v, want %v", fi.ModTime(), oldTime)
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o750 {
			t.Fatalf("merged root mode=%o, want 750", fi.Mode().Perm())
		}
		assertNoCopyArtifacts(t, root)
	})
}

package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestRenameNoOverwriteFilesAndDirectories(t *testing.T) {
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "src.txt")
	dstFile := filepath.Join(dir, "dst.txt")
	if err := os.WriteFile(srcFile, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dstFile, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	if err := p.Rename(context.Background(), srcFile, dstFile); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("rename over existing file error = %v, want ErrConflict", err)
	}
	if got, _ := os.ReadFile(srcFile); string(got) != "source" {
		t.Fatalf("source changed after conflict: %q", got)
	}
	if got, _ := os.ReadFile(dstFile); string(got) != "existing" {
		t.Fatalf("existing target overwritten: %q", got)
	}

	// Directory rename over existing directory also conflicts.
	srcDir := filepath.Join(dir, "src-dir")
	dstDir := filepath.Join(dir, "dst-dir")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	_ = os.WriteFile(filepath.Join(srcDir, "a.txt"), []byte("a"), 0o644)
	_ = os.WriteFile(filepath.Join(dstDir, "b.txt"), []byte("b"), 0o644)
	if err := p.Rename(context.Background(), srcDir, dstDir); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("rename over existing dir error = %v, want ErrConflict", err)
	}
	if _, err := os.Stat(filepath.Join(srcDir, "a.txt")); err != nil {
		t.Fatalf("source dir disturbed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "b.txt")); err != nil {
		t.Fatalf("target dir disturbed: %v", err)
	}

	// Renaming to a fresh name works.
	fresh := filepath.Join(dir, "fresh.txt")
	if err := p.Rename(context.Background(), srcFile, fresh); err != nil {
		t.Fatalf("rename to fresh path: %v", err)
	}
	if _, err := os.Stat(srcFile); !os.IsNotExist(err) {
		t.Fatalf("old path still exists after rename")
	}
	if got, _ := os.ReadFile(fresh); string(got) != "source" {
		t.Fatalf("renamed content = %q", got)
	}
}

func TestCopyPreservesMetadataSymlinksAndBrokenLinks(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(src, "note.txt")
	if err := os.WriteFile(filePath, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filePath, 0o640); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)
	if err := os.Chtimes(filePath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(src, "empty"), 0o701); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(src, "empty"), oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("note.txt", filepath.Join(src, "good-link")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable on windows: %v", err)
		}
		t.Fatal(err)
	}
	if err := os.Symlink("does-not-exist", filepath.Join(src, "broken-link")); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(root, "copy")
	p := New(nil)
	if err := p.Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("copy tree: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "note.txt")); string(got) != "payload" {
		t.Fatalf("copied file content = %q", got)
	}
	fi, err := os.Lstat(filepath.Join(dst, "note.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("file mode = %o, want 640", fi.Mode().Perm())
	}
	if !fi.ModTime().Equal(oldTime) {
		t.Fatalf("file mtime = %v, want %v", fi.ModTime(), oldTime)
	}
	di, err := os.Lstat(filepath.Join(dst, "empty"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && (di.Mode().Perm() != 0o701 || !di.IsDir()) {
		t.Fatalf("dir mode = %o isDir=%v, want 701", di.Mode().Perm(), di.IsDir())
	}
	if !di.ModTime().Equal(oldTime) {
		t.Fatalf("dir mtime = %v, want %v", di.ModTime(), oldTime)
	}
	rootInfo, err := os.Lstat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && rootInfo.Mode().Perm() != 0o750 {
		t.Fatalf("root dir mode = %o, want 750", rootInfo.Mode().Perm())
	}
	good, err := os.Readlink(filepath.Join(dst, "good-link"))
	if err != nil || good != "note.txt" {
		t.Fatalf("good symlink = %q err=%v", good, err)
	}
	broken, err := os.Lstat(filepath.Join(dst, "broken-link"))
	if err != nil || broken.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("broken symlink not copied as symlink: info=%v err=%v", broken, err)
	}
	target, err := os.Readlink(filepath.Join(dst, "broken-link"))
	if err != nil || target != "does-not-exist" {
		t.Fatalf("broken symlink target = %q err=%v", target, err)
	}
	// Top-level broken symlink copy too.
	topBroken := filepath.Join(root, "top-broken")
	if err := os.Symlink("nowhere", topBroken); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable on windows: %v", err)
		}
		t.Fatal(err)
	}
	topCopy := filepath.Join(root, "top-broken-copy")
	if err := p.Copy(context.Background(), topBroken, topCopy); err != nil {
		t.Fatalf("copy top-level broken symlink: %v", err)
	}
	if target, err := os.Readlink(topCopy); err != nil || target != "nowhere" {
		t.Fatalf("top-level broken symlink copy = %q err=%v", target, err)
	}
}

func TestCopyCancelCleansPartialTargetAndTemps(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "big.bin")
	payload := strings.Repeat("x", 4<<20)
	if err := os.WriteFile(src, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Join(root, "dst")
	_ = os.MkdirAll(dstDir, 0o755)
	dst := filepath.Join(dstDir, "big.bin")

	ctx, cancel := context.WithCancel(context.Background())
	p := New(nil)
	var reported bool
	err := p.CopyWithProgress(ctx, src, dst, func(copied, total int64) {
		if copied > 0 && !reported {
			reported = true
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled copy error = %v, want context.Canceled", err)
	}
	if !reported {
		t.Fatal("progress callback was not invoked")
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial destination left behind: %v", err)
	}
	entries, _ := os.ReadDir(dstDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sonar-copy-") || strings.HasPrefix(e.Name(), ".sonar-move-") {
			t.Fatalf("temp artifact left behind: %s", e.Name())
		}
	}
	if got, err := os.ReadFile(src); err != nil || len(got) != len(payload) {
		t.Fatalf("source damaged after cancel: len=%d err=%v", len(got), err)
	}
}

func TestCrossDeviceMoveFallbackCopyVerifyDelete(t *testing.T) {
	origExclusive := renameExclusiveFn
	origReplace := renameReplaceFn
	defer func() {
		renameExclusiveFn = origExclusive
		renameReplaceFn = origReplace
	}()
	renameReplaceFn = renameReplace

	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "moved")
	_ = os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	f := filepath.Join(src, "sub", "data.txt")
	_ = os.WriteFile(f, []byte("move-me"), 0o644)
	_ = os.Chmod(f, 0o600)
	oldTime := time.Date(2021, 1, 2, 3, 4, 5, 0, time.UTC)
	_ = os.Chtimes(f, oldTime, oldTime)
	haveLink := os.Symlink("sub/data.txt", filepath.Join(src, "link")) == nil
	srcLinkTarget := ""
	if haveLink {
		srcLinkTarget, _ = os.Readlink(filepath.Join(src, "link"))
	}

	renameExclusiveFn = func(oldPath, newPath string) error {
		if oldPath == src && newPath == dst {
			return platformCrossDeviceError()
		}
		return origExclusive(oldPath, newPath)
	}
	p := New(nil)
	var lastCopied, lastTotal int64
	if err := p.MoveWithProgress(context.Background(), src, dst, func(copied, total int64) {
		lastCopied, lastTotal = copied, total
	}); err != nil {
		t.Fatalf("cross-device move: %v", err)
	}
	if lastTotal != int64(len("move-me")) || lastCopied != lastTotal {
		t.Fatalf("progress = %d/%d", lastCopied, lastTotal)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source should be removed after verified move: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dst, "sub", "data.txt")); string(got) != "move-me" {
		t.Fatalf("moved content = %q", got)
	}
	fi, err := os.Stat(filepath.Join(dst, "sub", "data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && (fi.Mode().Perm() != 0o600 || !fi.ModTime().Equal(oldTime)) {
		t.Fatalf("moved metadata mode=%o mtime=%v", fi.Mode().Perm(), fi.ModTime())
	}
	if runtime.GOOS == "windows" && !fi.ModTime().Equal(oldTime) {
		t.Fatalf("moved mtime = %v, want %v", fi.ModTime(), oldTime)
	}
	if haveLink {
		if target, err := os.Readlink(filepath.Join(dst, "link")); err != nil || target != srcLinkTarget {
			t.Fatalf("moved symlink = %q, want %q err=%v", target, srcLinkTarget, err)
		}
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sonar-move-") {
			t.Fatalf("move temp dir left behind: %s", e.Name())
		}
	}
}

func TestCrossDeviceMoveFailurePreservesSourceAndCleansTarget(t *testing.T) {
	origExclusive := renameExclusiveFn
	defer func() { renameExclusiveFn = origExclusive }()
	root := t.TempDir()
	src := filepath.Join(root, "src.txt")
	dstDir := filepath.Join(root, "dst")
	_ = os.MkdirAll(dstDir, 0o755)
	dst := filepath.Join(dstDir, "src.txt")
	payload := strings.Repeat("y", 3<<20)
	_ = os.WriteFile(src, []byte(payload), 0o644)

	renameExclusiveFn = func(oldPath, newPath string) error {
		if oldPath == src && newPath == dst {
			return platformCrossDeviceError()
		}
		return origExclusive(oldPath, newPath)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := New(nil)
	var canceled bool
	err := p.MoveWithProgress(ctx, src, dst, func(copied, total int64) {
		if copied > 0 && !canceled {
			canceled = true
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled cross-device move error = %v", err)
	}
	if got, err := os.ReadFile(src); err != nil || len(got) != len(payload) {
		t.Fatalf("source damaged after failed move: len=%d err=%v", len(got), err)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial destination left behind: %v", err)
	}
	entries, _ := os.ReadDir(dstDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sonar-move-") || strings.HasPrefix(e.Name(), ".sonar-copy-") {
			t.Fatalf("temp artifact left behind: %s", e.Name())
		}
	}
	// Existing destination must produce a conflict before any copy starts.
	_ = os.WriteFile(dst, []byte("existing"), 0o644)
	err = p.MoveWithProgress(context.Background(), src, dst, nil)
	if !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("cross-device move over existing target = %v, want ErrConflict", err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "existing" {
		t.Fatalf("existing target overwritten: %q", got)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("source removed on conflict: %v", err)
	}
}

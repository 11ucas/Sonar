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
)

func TestCopyStateBufferForReusesAndCaps(t *testing.T) {
	st := &copyState{}
	small := st.bufferFor(10)
	if len(small) != 10 || cap(small) != 10 {
		t.Fatalf("small buffer len=%d cap=%d, want 10/10", len(small), cap(small))
	}
	first := &small[0]

	big := st.bufferFor(8 << 20)
	if len(big) != copyBufferSize || cap(big) != copyBufferSize {
		t.Fatalf("big buffer len=%d cap=%d, want %d", len(big), cap(big), copyBufferSize)
	}
	if &big[0] == first {
		t.Fatal("small buffer should grow when a larger file needs it")
	}
	bigFirst := &big[0]

	again := st.bufferFor(4)
	if len(again) != 4 {
		t.Fatalf("reused buffer len=%d, want 4", len(again))
	}
	if &again[0] != bigFirst {
		t.Fatal("buffer should be reused across files in one copy")
	}
	if cap(again) != copyBufferSize {
		t.Fatalf("reused buffer cap=%d, want %d", cap(again), copyBufferSize)
	}
}

func TestCopyFileContentReusesStateBuffer(t *testing.T) {
	dir := t.TempDir()
	st := &copyState{ctx: context.Background()}
	for i := 0; i < 2; i++ {
		src := filepath.Join(dir, "src")
		if err := os.WriteFile(src, []byte("hello world"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := os.Create(filepath.Join(dir, "dst"))
		if err != nil {
			t.Fatal(err)
		}
		if err := copyFileContent(context.Background(), src, out, st, 11); err != nil {
			out.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if st.buf == nil {
				t.Fatal("copyFileContent did not populate the reusable buffer")
			}
			first := &st.buf[0]
			defer func() {
				if len(st.buf) > 0 && &st.buf[0] != first {
					t.Fatal("buffer was reallocated between small files")
				}
			}()
		}
	}
	if st.copied != 22 {
		t.Fatalf("copied=%d, want 22", st.copied)
	}
}

func TestCopyFallbackWhenPlatformFastPathsUnavailable(t *testing.T) {
	origClone := cloneTreeFn
	origCopyFile := platformCopyFileFn
	defer func() {
		cloneTreeFn = origClone
		platformCopyFileFn = origCopyFile
	}()
	cloneTreeFn = func(string, string) bool { return false }
	platformCopyFileFn = func(context.Context, string, string, os.FileInfo, *copyState) (bool, bool, error) {
		return false, false, nil
	}

	root := t.TempDir()
	src := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "sub", "note.txt")
	if err := os.WriteFile(file, []byte("fallback payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o640); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2019, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(file, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(src, "link")
	if err := os.Symlink("sub/note.txt", link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable on windows: %v", err)
		}
		t.Fatal(err)
	}

	dst := filepath.Join(root, "copy")
	p := New(nil)
	if err := p.Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("fallback copy: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "sub", "note.txt"))
	if err != nil || string(got) != "fallback payload" {
		t.Fatalf("copied content=%q err=%v", got, err)
	}
	fi, err := os.Lstat(filepath.Join(dst, "sub", "note.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode=%o, want 640", fi.Mode().Perm())
	}
	if !fi.ModTime().Equal(oldTime) {
		t.Fatalf("mtime=%v, want %v", fi.ModTime(), oldTime)
	}
	wantTarget := filepath.FromSlash("sub/note.txt")
	if target, err := os.Readlink(filepath.Join(dst, "link")); err != nil || target != wantTarget {
		t.Fatalf("symlink target=%q want=%q err=%v", target, wantTarget, err)
	}
}

func TestCopyFastPathErrorCleansTemps(t *testing.T) {
	origCopyFile := platformCopyFileFn
	defer func() { platformCopyFileFn = origCopyFile }()
	platformCopyFileFn = func(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) (bool, bool, error) {
		_ = os.WriteFile(dst, []byte("partial"), 0o600)
		return false, false, errors.New("simulated fast path failure")
	}

	root := t.TempDir()
	src := filepath.Join(root, "src.bin")
	if err := os.WriteFile(src, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Join(root, "dst")
	dst := filepath.Join(dstDir, "src.bin")
	p := New(nil)
	err := p.Copy(context.Background(), src, dst)
	if err == nil || !strings.Contains(err.Error(), "simulated fast path failure") {
		t.Fatalf("copy error=%v, want simulated failure", err)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination left behind: %v", err)
	}
	entries, _ := os.ReadDir(dstDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sonar-copy-") {
			t.Fatalf("temp artifact left behind: %s", e.Name())
		}
	}
}

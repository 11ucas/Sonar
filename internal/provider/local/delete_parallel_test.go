package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDeletePermanentNestedTree(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "tree")
	for i := 0; i < 5; i++ {
		dir := filepath.Join(target, fmt.Sprintf("a%d", i), fmt.Sprintf("b%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 20; j++ {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", j)), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("target still exists: %v", err)
	}
}

func TestDeletePermanentEmptyDir(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "empty")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("empty dir still exists: %v", err)
	}
}

func TestDeletePermanentSingleFile(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "file.txt")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
}

func TestDeletePermanentReadOnly(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "ro")
	sub := filepath.Join(target, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "readonly.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(sub, 0o755)
		_ = os.Chmod(target, 0o755)
	})
	if err := os.Chmod(target, 0o555); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("target still exists: %v", err)
	}
}

func TestDeletePermanentSymlinkNotFollowed(t *testing.T) {
	root := t.TempDir()
	keep := filepath.Join(root, "keep")
	if err := os.MkdirAll(keep, 0o755); err != nil {
		t.Fatal(err)
	}
	keptFile := filepath.Join(keep, "important.txt")
	if err := os.WriteFile(keptFile, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(target, "link-to-keep")
	if err := os.Symlink(keep, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink unavailable: %v", err)
		}
		t.Fatal(err)
	}
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("link dir still exists: %v", err)
	}
	if got, err := os.ReadFile(keptFile); err != nil || string(got) != "keep" {
		t.Fatalf("symlink target was modified: content=%q err=%v", got, err)
	}

	// Deleting the symlink path itself must also leave the target intact.
	if err := os.Symlink(keep, target); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent(symlink): %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("symlink still exists: %v", err)
	}
	if _, err := os.Stat(keptFile); err != nil {
		t.Fatalf("symlink target dir was affected: %v", err)
	}
}

func TestDeletePermanentMissingPath(t *testing.T) {
	root := t.TempDir()
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), filepath.Join(root, "does-not-exist")); err != nil {
		t.Fatalf("missing path should succeed, got %v", err)
	}
}

func TestDeletePermanentCanceledContext(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "cancel")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := New(nil)
	if err := p.DeletePermanent(ctx, target); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if _, err := os.Lstat(filepath.Join(target, "f.txt")); err != nil {
		t.Fatalf("canceled delete removed files: %v", err)
	}
}

func TestDeletePermanentLargeTree(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "large")
	for d := 0; d < 10; d++ {
		dir := filepath.Join(target, fmt.Sprintf("dir%02d", d))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f := 0; f < 50; f++ {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%03d.bin", f)), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := New(nil)
	if err := p.DeletePermanent(context.Background(), target); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("large tree still exists: %v", err)
	}
}

func TestDeletePermanentErrorReturned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only parent directory does not block deletion on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	parent := t.TempDir()
	target := filepath.Join(parent, "locked")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
	p := New(nil)
	err := p.DeletePermanent(context.Background(), target)
	if err == nil {
		t.Fatal("expected error deleting entry inside read-only parent")
	}
	if !strings.Contains(err.Error(), "locked") {
		t.Fatalf("error should mention the path: %v", err)
	}
}

func BenchmarkDelete20kFiles(b *testing.B) {
	if testing.Short() {
		b.Skip("creates 20k files per iteration")
	}
	p := New(nil)
	ctx := context.Background()
	base := b.TempDir()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		dir := filepath.Join(base, fmt.Sprintf("run%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		names := []string{".txt", ".md", ".go", ".json", ".png", ".pdf"}
		for j := 0; j < 20000; j++ {
			name := fmt.Sprintf("file_%05d%s", j, names[j%len(names)])
			if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
				b.Fatal(err)
			}
		}
		b.StartTimer()
		if err := p.DeletePermanent(ctx, dir); err != nil {
			b.Fatal(err)
		}
	}
}

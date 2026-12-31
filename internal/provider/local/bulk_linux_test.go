//go:build linux

package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxListDirFastMatchesFallback(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"beta.TXT", "Alpha.md", ".hidden.json", "photo.PNG"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readonlyPath := filepath.Join(dir, "readonly.dat")
	if err := os.WriteFile(readonlyPath, []byte("r"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readonlyPath, 0o444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(readonlyPath, 0o644)
	for _, name := range []string{"zeta-dir", "Alpha-Dir", "target-dir"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "target.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(dir, "link-file")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Symlink("target-dir", filepath.Join(dir, "link-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}

	p := New(nil)
	ctx := context.Background()
	fast, ok := p.listDirFast(ctx, dir)
	if !ok {
		t.Fatal("expected Linux fast path")
	}
	fallback, err := p.listDirFallback(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	assertEntriesEqual(t, fast, fallback)
	assertEntriesEqual(t, fast, referenceListDir(t, dir))
	assertListDirSorted(t, fast)
}

func TestLinuxListDirFastEmptyDirectory(t *testing.T) {
	dir := t.TempDir()
	entries, ok := New(nil).listDirFast(context.Background(), dir)
	if !ok {
		t.Fatal("expected Linux fast path for empty directory")
	}
	if len(entries) != 0 {
		t.Fatalf("entries=%d want 0", len(entries))
	}
}

func TestLinuxListDirFastFallsBackForICloudStub(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".note.txt.icloud"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	if _, ok := p.listDirFast(context.Background(), dir); ok {
		t.Fatal("expected legacy placeholder to fall back to os.ReadDir")
	}
	entries, err := p.ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "note.txt" || !entries[0].IsCloudOnly() {
		t.Fatalf("unexpected fallback entries: %+v", entries)
	}
}

func TestLinuxListDirFastFallsBackOnMissingPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	p := New(nil)
	if _, ok := p.listDirFast(context.Background(), missing); ok {
		t.Fatal("missing path must not succeed on fast path")
	}
	if _, err := p.ListDir(context.Background(), missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ListDir error=%v want os.ErrNotExist", err)
	}
}

//go:build windows

package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestWindowsFindDataLayout(t *testing.T) {
	if got, want := unsafe.Sizeof(win32FindData{}), uintptr(592); got != want {
		t.Fatalf("win32FindData size=%d want %d", got, want)
	}
}

func TestWindowsListDirFastMatchesFallback(t *testing.T) {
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
	for _, name := range []string{"zeta-dir", "Alpha-Dir"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	p := New(nil)
	ctx := context.Background()
	fast, ok := p.listDirFast(ctx, dir)
	if !ok {
		t.Fatal("expected Windows bulk fast path")
	}
	fallback, err := p.listDirFallback(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	assertEntriesEqual(t, fast, fallback)
	assertListDirSorted(t, fast)

	byName := make(map[string]int, len(fast))
	for i, ent := range fast {
		byName[ent.Name] = i
	}
	if got := fast[byName["readonly.dat"]].Mode; got != 0o444 {
		t.Fatalf("readonly mode=%o want 444", got)
	}
	if got := fast[byName["Alpha-Dir"]].Mode; got != 0o777 {
		t.Fatalf("directory mode=%o want 777", got)
	}
}

func TestWindowsListDirFastFallsBackForReparsePoint(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "target.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}

	p := New(nil)
	if _, ok := p.listDirFast(context.Background(), dir); ok {
		t.Fatal("expected reparse point to fall back to os.ReadDir")
	}
	entries, err := p.ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	assertEntriesEqual(t, entries, referenceListDir(t, dir))
}

func TestWindowsListDirFastFallsBackForICloudStub(t *testing.T) {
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

func TestWindowsListDirFastFallsBackOnMissingPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	p := New(nil)
	if _, ok := p.listDirFast(context.Background(), missing); ok {
		t.Fatal("missing path must not succeed on fast path")
	}
	if _, err := p.ListDir(context.Background(), missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ListDir error=%v want os.ErrNotExist", err)
	}
}

func TestWindowsListDirFastEmptyDirectoryFallback(t *testing.T) {
	dir := t.TempDir()
	entries, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries=%d want 0", len(entries))
	}
}

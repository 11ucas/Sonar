//go:build windows

package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsListDirFastMatchesOSMetadata(t *testing.T) {
	dir := filepath.Clean(t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "note.TXT"), []byte("hello"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.md"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "Folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	got, ok := p.listDirFast(context.Background(), dir)
	if !ok {
		t.Fatal("expected Windows bulk fast path")
	}
	if len(got) != 3 {
		t.Fatalf("entries=%d want 3", len(got))
	}
	if cap(got) != len(got) {
		t.Fatalf("entries cap=%d want len=%d", cap(got), len(got))
	}
	if got[0].Name != "Folder" || !got[0].IsDir {
		t.Fatalf("expected directories first, got %+v", got[0])
	}
	for _, ent := range got {
		assertNameSharesPath(t, ent)
	}
	byName := make(map[string]int, len(got))
	for i := range got {
		byName[got[i].Name] = i
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range des {
		idx, ok := byName[de.Name()]
		if !ok {
			t.Fatalf("missing entry %q", de.Name())
		}
		ent := got[idx]
		info, err := de.Info()
		if err != nil {
			t.Fatal(err)
		}
		if ent.Path != filepath.Join(dir, de.Name()) {
			t.Fatalf("path=%q want %q", ent.Path, filepath.Join(dir, de.Name()))
		}
		if ent.IsDir != info.IsDir() || ent.Size != info.Size() ||
			ent.Mode != uint32(info.Mode().Perm()) || !ent.ModTime.Equal(info.ModTime()) {
			t.Fatalf("entry %q mismatch: %+v vs info dir=%v size=%d mode=%o mod=%v",
				de.Name(), ent, info.IsDir(), info.Size(), info.Mode().Perm(), info.ModTime())
		}
	}
	note := got[byName["note.TXT"]]
	if note.IsDir || note.Ext != ".txt" || note.MimeType != "text/plain" || note.IsHidden {
		t.Fatalf("unexpected note.TXT entry: %+v", note)
	}
	hidden := got[byName[".hidden.md"]]
	if !hidden.IsHidden || hidden.Ext != ".md" || hidden.MimeType != "text/markdown" {
		t.Fatalf("unexpected .hidden.md entry: %+v", hidden)
	}
}

func TestWindowsListDirFastFallsBackForSymlinksAndPlaceholders(t *testing.T) {
	dir := filepath.Clean(t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "target.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "target.txt"), filepath.Join(dir, "link.txt")); err == nil {
		if _, ok := New(nil).listDirFast(context.Background(), dir); ok {
			t.Fatal("directory with symlink should fall back to generic path")
		}
	}
	stubDir := filepath.Clean(t.TempDir())
	if err := os.WriteFile(filepath.Join(stubDir, ".Doc.pdf.icloud"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := New(nil).listDirFast(context.Background(), stubDir); ok {
		t.Fatal("directory with legacy icloud placeholder should fall back")
	}
}

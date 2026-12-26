//go:build darwin

package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

func TestDarwinListDirFastMatchesOSMetadata(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("hello"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.md"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "Folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	tags := []provider.NativeTag{{Name: "Review", Color: 4}}
	raw, err := nativetag.Encode(tags)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(filepath.Join(dir, "b.txt"), finderTagsXAttr, raw, 0); err != nil {
		t.Fatal(err)
	}

	p := New(nil)
	got, err := p.ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]provider.Entry, len(got))
	for _, ent := range got {
		byName[ent.Name] = ent
	}
	if len(got) != 4 {
		t.Fatalf("entries=%d want 4", len(got))
	}
	if got[0].Name != "Folder" || !got[0].IsDir {
		t.Fatalf("expected directories first, got %q", got[0].Name)
	}
	b := byName["b.txt"]
	st, _ := os.Stat(filepath.Join(dir, "b.txt"))
	if b.IsDir || b.Size != 5 || b.Mode != uint32(st.Mode().Perm()) || b.MimeType != "text/plain" {
		t.Fatalf("unexpected b.txt entry: %+v", b)
	}
	if !b.ModTime.Equal(st.ModTime()) {
		t.Fatalf("modtime=%v want %v", b.ModTime, st.ModTime())
	}
	if b.NativeTagsKnown != true || len(b.NativeTags) != 1 || b.NativeTags[0] != tags[0] {
		t.Fatalf("tags=%+v known=%v", b.NativeTags, b.NativeTagsKnown)
	}
	fold := byName["Folder"]
	dirInfo, _ := os.Stat(filepath.Join(dir, "Folder"))
	if !fold.IsDir || fold.Mode != uint32(dirInfo.Mode().Perm()) || fold.Size != dirInfo.Size() {
		t.Fatalf("unexpected folder entry: %+v", fold)
	}
	link := byName["link"]
	if link.Symlink != "b.txt" || link.IsDir || link.Size != 5 {
		t.Fatalf("unexpected symlink entry: %+v", link)
	}
	hidden := byName[".hidden.md"]
	if !hidden.IsHidden || hidden.Ext != ".md" || hidden.MimeType != "text/markdown" {
		t.Fatalf("unexpected hidden entry: %+v", hidden)
	}
}

func TestDarwinListDirFastDefersTagsForLargeDirectories(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < bulkNativeTagsMaxEntries+5; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f_%03d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, ok := New(nil).listDirFast(context.Background(), dir)
	if !ok {
		t.Fatal("expected bulk fast path")
	}
	if len(entries) != bulkNativeTagsMaxEntries+5 {
		t.Fatalf("entries=%d", len(entries))
	}
	for _, ent := range entries {
		if ent.NativeTagsKnown || len(ent.NativeTags) != 0 {
			t.Fatalf("large directory should defer tags, got %+v", ent.NativeTags)
		}
		if !strings.HasSuffix(ent.Name, ".txt") {
			t.Fatalf("unexpected name %q", ent.Name)
		}
	}
}

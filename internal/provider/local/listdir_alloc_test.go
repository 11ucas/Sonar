package local

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func TestListDirGenericMatchesListDirOnOrdinaryDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("hello"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.md"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "AlphaDir"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	ctx := context.Background()
	clean := filepath.Clean(dir)
	generic, err := p.listDirGeneric(ctx, clean)
	if err != nil {
		t.Fatal(err)
	}
	if len(generic) != 3 || cap(generic) != 3 {
		t.Fatalf("generic len=%d cap=%d want 3/3", len(generic), cap(generic))
	}
	wantOrder := []string{"AlphaDir", ".hidden.md", "b.txt"}
	for i, want := range wantOrder {
		if generic[i].Name != want || generic[i].Path != joinChildPath(clean, want) {
			t.Fatalf("generic[%d]=(%q,%q) want (%q,%q)", i, generic[i].Name, generic[i].Path, want, joinChildPath(clean, want))
		}
	}

	listed, err := p.ListDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != len(generic) {
		t.Fatalf("ListDir entries=%d generic=%d", len(listed), len(generic))
	}
	if cap(listed) != len(listed) {
		t.Fatalf("ListDir cap=%d want %d", cap(listed), len(listed))
	}
	for i := range listed {
		a, b := listed[i], generic[i]
		if a.HostID != b.HostID || a.Path != b.Path || a.Name != b.Name || a.Ext != b.Ext ||
			a.IsDir != b.IsDir || a.Size != b.Size || a.Mode != b.Mode ||
			!a.ModTime.Equal(b.ModTime) || !a.AddedTime.Equal(b.AddedTime) ||
			a.MimeType != b.MimeType || a.IsHidden != b.IsHidden ||
			a.Symlink != b.Symlink || a.CloudState != b.CloudState {
			t.Fatalf("entry %d mismatch: ListDir=%+v generic=%+v", i, a, b)
		}
		if !strings.HasSuffix(a.Path, a.Name) || a.Path[len(a.Path)-len(a.Name):] != a.Name {
			t.Fatalf("entry %d path %q does not end with name %q", i, a.Path, a.Name)
		}
	}
}

func TestListDirFastAgreesWithGenericWhenAvailable(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("hello"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.md"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "AlphaDir"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	ctx := context.Background()
	clean := filepath.Clean(dir)
	fast, ok := p.listDirFast(ctx, clean)
	if !ok {
		t.Skip("platform fast path unavailable")
	}
	generic, err := p.listDirGeneric(ctx, clean)
	if err != nil {
		t.Fatal(err)
	}
	if len(fast) != len(generic) || cap(fast) != len(fast) {
		t.Fatalf("fast len=%d cap=%d generic=%d", len(fast), cap(fast), len(generic))
	}
	for i := range fast {
		a, b := fast[i], generic[i]
		if a.Path != b.Path || a.Name != b.Name || a.Ext != b.Ext ||
			a.IsDir != b.IsDir || a.Size != b.Size || a.Mode != b.Mode ||
			!a.ModTime.Equal(b.ModTime) || !a.AddedTime.Equal(b.AddedTime) ||
			a.MimeType != b.MimeType || a.IsHidden != b.IsHidden ||
			a.Symlink != b.Symlink || a.CloudState != b.CloudState {
			t.Fatalf("fast entry %d mismatch: fast=%+v generic=%+v", i, a, b)
		}
		if !strings.HasSuffix(a.Path, a.Name) || a.Path[len(a.Path)-len(a.Name):] != a.Name {
			t.Fatalf("fast entry %d path %q does not end with name %q", i, a.Path, a.Name)
		}
	}
}

func TestListDirGenericResolvesSymlinksLikeListDir(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	p := New(nil)
	ctx := context.Background()
	clean := filepath.Clean(dir)
	generic, err := p.listDirGeneric(ctx, clean)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := p.ListDir(ctx, clean)
	if err != nil {
		t.Fatal(err)
	}
	find := func(entries []provider.Entry, name string) provider.Entry {
		for _, e := range entries {
			if e.Name == name {
				return e
			}
		}
		t.Fatalf("missing entry %q", name)
		return provider.Entry{}
	}
	gl := find(generic, "link.txt")
	ll := find(listed, "link.txt")
	if gl.Symlink != "target.txt" || gl.IsDir || gl.Path != joinChildPath(clean, "link.txt") {
		t.Fatalf("unexpected generic symlink entry: %+v", gl)
	}
	if ll.Symlink != gl.Symlink || ll.IsDir != gl.IsDir || ll.Path != gl.Path || ll.Size != gl.Size {
		t.Fatalf("ListDir symlink entry %+v differs from generic %+v", ll, gl)
	}
}

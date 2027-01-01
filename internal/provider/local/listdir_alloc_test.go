package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/provider"
)

func TestJoinChildPathBytesMatchesJoinChildPath(t *testing.T) {
	root := filepath.Clean(string(os.PathSeparator))
	abs := filepath.Clean(t.TempDir())
	rel := filepath.Clean(filepath.Join("some", "relative", "dir"))
	cases := []struct {
		dir  string
		name string
	}{
		{".", "child.txt"},
		{abs, "child.txt"},
		{rel, "child.txt"},
		{root, "child.txt"},
		{abs, ".Env.TXT"},
		{rel, "éclair.txt"},
	}
	for _, tc := range cases {
		full, name := joinChildPathBytes(tc.dir, []byte(tc.name))
		want := joinChildPath(tc.dir, tc.name)
		if full != want || name != tc.name {
			t.Fatalf("joinChildPathBytes(%q,%q)=(%q,%q) want (%q,%q)", tc.dir, tc.name, full, name, want, tc.name)
		}
	}
}

func TestJoinChildPathUTF16MatchesReference(t *testing.T) {
	root := filepath.Clean(string(os.PathSeparator))
	abs := filepath.Clean(t.TempDir())
	rel := filepath.Clean(filepath.Join("some", "relative", "dir"))
	names := []string{"child.txt", "réport😀.TXT", ".Env.TXT", "日本語"}
	for _, dir := range []string{".", abs, rel, root} {
		for _, wantName := range names {
			raw := append(utf16.Encode([]rune(wantName)), 0, 'x', 'y')
			full, name := joinChildPathUTF16(dir, raw)
			wantFull := joinChildPath(dir, winUTF16ToString(raw))
			if full != wantFull || name != wantName {
				t.Fatalf("joinChildPathUTF16(%q,%q)=(%q,%q) want (%q,%q)", dir, wantName, full, name, wantFull, wantName)
			}
		}
	}
	full, name := joinChildPathUTF16(abs, []uint16{0, 'a'})
	if full != joinChildPath(abs, "") || name != "" {
		t.Fatalf("empty UTF-16 name produced (%q,%q)", full, name)
	}
}

func TestPendingSlabMaterializesExactEntries(t *testing.T) {
	var slab pendingEntries
	const n = 5000
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("File_%05d.TXT", i)
		if i%3 == 0 {
			name = "." + name
		}
		full := joinChildPath("/tmp/sonar-slab", name)
		slab.append(pendingEntry{
			path:       full,
			name:       pathNameSuffix(full, name),
			symlink:    "target",
			modTime:    time.Unix(int64(i), int64(i*1000)),
			addedTime:  time.Unix(int64(i)+1, 0),
			size:       int64(i * 7),
			mode:       0o644,
			cloudState: provider.CloudOnly,
			isDir:      i%2 == 0,
		})
	}
	if slab.len() != n {
		t.Fatalf("slab.len()=%d want %d", slab.len(), n)
	}
	entries := slab.entries()
	if len(entries) != n || cap(entries) != n {
		t.Fatalf("entries len=%d cap=%d want %d/%d", len(entries), cap(entries), n, n)
	}
	for i, got := range entries {
		name := fmt.Sprintf("File_%05d.TXT", i)
		if i%3 == 0 {
			name = "." + name
		}
		isDir := i%2 == 0
		ext := ".txt"
		mimeType := "text/plain"
		if isDir {
			ext = ""
			mimeType = "inode/directory"
		}
		want := provider.Entry{
			HostID:   provider.LocalHostID,
			Path:     joinChildPath("/tmp/sonar-slab", name),
			Name:     name,
			Ext:      ext,
			IsDir:    isDir,
			Size:     int64(i * 7),
			Mode:     0o644,
			ModTime:  time.Unix(int64(i), int64(i*1000)),
			MimeType: mimeType,
			IsHidden: i%3 == 0,
			Symlink:  "target",
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:  time.Unix(int64(i)+1, 0),
				CloudState: provider.CloudOnly,
			}),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("entries[%d]=%+v want %+v", i, got, want)
		}
		if got.Name != pathNameSuffix(got.Path, name) {
			t.Fatalf("entries[%d] name does not share path suffix: path=%q name=%q", i, got.Path, got.Name)
		}
	}
	var empty pendingEntries
	if got := empty.entries(); len(got) != 0 || cap(got) != 0 {
		t.Fatalf("empty slab entries len=%d cap=%d", len(got), cap(got))
	}
}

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
			!a.ModTime.Equal(b.ModTime) || !a.AddedTime().Equal(b.AddedTime()) ||
			a.MimeType != b.MimeType || a.IsHidden != b.IsHidden ||
			a.Symlink != b.Symlink || a.CloudState() != b.CloudState() {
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
			!a.ModTime.Equal(b.ModTime) || !a.AddedTime().Equal(b.AddedTime()) ||
			a.MimeType != b.MimeType || a.IsHidden != b.IsHidden ||
			a.Symlink != b.Symlink || a.CloudState() != b.CloudState() {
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

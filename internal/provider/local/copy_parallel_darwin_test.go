//go:build darwin

package local

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

func TestParallelCopyPreservesDarwinXAttrsAndTags(t *testing.T) {
	forceParallelCopy(t, 4)
	root := t.TempDir()
	src := filepath.Join(root, "tree")
	subDir := filepath.Join(src, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := []byte("parallel-xattr-marker")
	var files []string
	expected := make(map[string]string)
	for i := 0; i < 12; i++ {
		p := filepath.Join(src, fmt.Sprintf("file_%02d.txt", i))
		data := fmt.Sprintf("payload-%02d", i)
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
		expected[p] = data
	}
	subFile := filepath.Join(subDir, "inside.txt")
	if err := os.WriteFile(subFile, []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	files = append(files, subFile)
	expected[subFile] = "inside"
	for _, p := range files {
		if err := unix.Setxattr(p, "user.sonar.parallel", marker, 0); err != nil {
			t.Fatalf("Setxattr(%s): %v", p, err)
		}
	}
	if err := unix.Setxattr(subDir, "user.sonar.parallel.dir", marker, 0); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(src, "user.sonar.parallel.root", marker, 0); err != nil {
		t.Fatal(err)
	}

	p := New(nil)
	tags := []provider.NativeTag{{Name: "并行", Color: 4}, {Name: "Review", Color: 7}}
	if err := p.WriteNativeTags(context.Background(), files[0], tags); err != nil {
		t.Fatalf("WriteNativeTags: %v", err)
	}

	dst := filepath.Join(root, "copy")
	if err := p.Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("parallel copy: %v", err)
	}

	readXattr := func(target, name string) []byte {
		t.Helper()
		size, err := unix.Getxattr(target, name, nil)
		if err != nil {
			t.Fatalf("Getxattr(%s, %s): %v", target, name, err)
		}
		buf := make([]byte, size)
		if _, err := unix.Getxattr(target, name, buf); err != nil {
			t.Fatalf("Getxattr(%s, %s): %v", target, name, err)
		}
		return buf
	}
	for _, srcFile := range files {
		rel, err := filepath.Rel(src, srcFile)
		if err != nil {
			t.Fatal(err)
		}
		dstFile := filepath.Join(dst, rel)
		got, err := os.ReadFile(dstFile)
		if err != nil || string(got) != expected[srcFile] {
			t.Fatalf("%s content=%q err=%v, want %q", rel, got, err, expected[srcFile])
		}
		if got := readXattr(dstFile, "user.sonar.parallel"); !bytes.Equal(got, marker) {
			t.Fatalf("%s xattr=%q, want %q", rel, got, marker)
		}
	}
	if got := readXattr(filepath.Join(dst, "sub"), "user.sonar.parallel.dir"); !bytes.Equal(got, marker) {
		t.Fatalf("subdir xattr=%q", got)
	}
	if got := readXattr(dst, "user.sonar.parallel.root"); !bytes.Equal(got, marker) {
		t.Fatalf("root xattr=%q", got)
	}
	tagRel, err := filepath.Rel(src, files[0])
	if err != nil {
		t.Fatal(err)
	}
	copiedTags, err := p.ReadNativeTags(context.Background(), filepath.Join(dst, tagRel))
	if err != nil {
		t.Fatal(err)
	}
	if len(copiedTags) != len(tags) || copiedTags[0] != tags[0] || copiedTags[1] != tags[1] {
		t.Fatalf("copied tags=%+v, want %+v", copiedTags, tags)
	}
}

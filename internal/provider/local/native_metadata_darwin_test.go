//go:build darwin

package local

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

func TestDarwinSaveAndCopyPreserveFinderTagsAndFinderInfo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	tags := []provider.NativeTag{
		{Name: "客户 发票", Color: 4},
		{Name: "Review", Color: 7},
	}
	raw, err := nativetag.Encode(tags)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(path, finderTagsXAttr, raw, 0); err != nil {
		t.Fatal(err)
	}
	finderInfo := bytes.Repeat([]byte{0x5A}, 32)
	if err := unix.Setxattr(path, finderInfoXAttr, finderInfo, 0); err != nil {
		t.Fatal(err)
	}

	p := New(nil)
	if err := p.WriteFile(context.Background(), path, strings.NewReader("after-save"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	got, err := p.ReadNativeTags(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(tags) || got[0] != tags[0] || got[1] != tags[1] {
		t.Fatalf("tags after save = %+v, want %+v", got, tags)
	}
	info, err := unix.Getxattr(path, finderInfoXAttr, nil)
	if err != nil || info != len(finderInfo) {
		t.Fatalf("FinderInfo size after save = %d err=%v", info, err)
	}

	marker := []byte("xattr-marker")
	if err := unix.Setxattr(path, "user.sonar.test", marker, 0); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(dir, "user.sonar.dir", marker, 0); err != nil {
		t.Fatal(err)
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

	copyFile := filepath.Join(dir, "copy.txt")
	if err := p.Copy(context.Background(), path, copyFile); err != nil {
		t.Fatal(err)
	}
	if got := readXattr(copyFile, "user.sonar.test"); !bytes.Equal(got, marker) {
		t.Fatalf("generic xattr after file copy = %q", got)
	}
	copied, err := p.ReadNativeTags(context.Background(), copyFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 2 || copied[0] != tags[0] || copied[1] != tags[1] {
		t.Fatalf("tags after file copy = %+v", copied)
	}

	copyDir := filepath.Join(t.TempDir(), "tree-copy")
	if err := p.Copy(context.Background(), dir, copyDir); err != nil {
		t.Fatal(err)
	}
	copiedDir, err := p.ReadNativeTags(context.Background(), filepath.Join(copyDir, "note.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(copiedDir) != 2 || copiedDir[0] != tags[0] || copiedDir[1] != tags[1] {
		t.Fatalf("tags after directory copy = %+v", copiedDir)
	}
	if got := readXattr(copyDir, "user.sonar.dir"); !bytes.Equal(got, marker) {
		t.Fatalf("generic directory xattr after copy = %q", got)
	}
	if got := readXattr(filepath.Join(copyDir, "note.txt"), "user.sonar.test"); !bytes.Equal(got, marker) {
		t.Fatalf("generic nested file xattr after copy = %q", got)
	}
}

func TestDarwinCopyFallsBackWhenClonefileFails(t *testing.T) {
	origClone := cloneTreeFn
	defer func() { cloneTreeFn = origClone }()

	var called bool
	cloneTreeFn = func(src, dst string) (bool, error) {
		called = true
		if err := os.MkdirAll(dst, 0o700); err != nil {
			return false, err
		}
		if err := os.WriteFile(filepath.Join(dst, "partial-clone"), []byte("partial"), 0o600); err != nil {
			return false, err
		}
		return false, unix.ENOTSUP
	}

	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(src, "note.txt")
	if err := os.WriteFile(path, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := []byte("xattr-fallback")
	if err := unix.Setxattr(path, "user.sonar.fallback", marker, 0); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "copy")
	if err := New(nil).Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("copy with clonefile fallback: %v", err)
	}
	if !called {
		t.Fatal("clonefile fast path was not attempted")
	}
	if _, err := os.Lstat(filepath.Join(dst, "partial-clone")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial clone artifact leaked into destination: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "note.txt"))
	if err != nil || string(got) != "payload" {
		t.Fatalf("fallback content = %q err=%v", got, err)
	}
	size, err := unix.Getxattr(filepath.Join(dst, "note.txt"), "user.sonar.fallback", nil)
	if err != nil {
		t.Fatal(err)
	}
	copied := make([]byte, size)
	if _, err := unix.Getxattr(filepath.Join(dst, "note.txt"), "user.sonar.fallback", copied); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(copied, marker) {
		t.Fatalf("fallback xattr = %q, want %q", copied, marker)
	}
}

func TestDarwinMalformedFinderTagsStayReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "malformed.txt")
	if err := os.WriteFile(path, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := []byte("bplist00-truncated")
	if err := unix.Setxattr(path, finderTagsXAttr, bad, 0); err != nil {
		t.Fatal(err)
	}
	p := New(nil)
	if _, err := p.ReadNativeTags(context.Background(), path); err == nil {
		t.Fatal("expected malformed Finder tag xattr to be rejected")
	}
	if err := p.WriteFile(context.Background(), path, strings.NewReader("new"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	size, err := unix.Getxattr(path, finderTagsXAttr, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, size)
	if _, err := unix.Getxattr(path, finderTagsXAttr, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bad) {
		t.Fatalf("malformed xattr was overwritten: %q", got)
	}
}

//go:build windows

package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDeletePermanentClearsWindowsReadOnlyAttributeBeforeRemove(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tree, "readonly.txt")
	if err := os.WriteFile(file, []byte("readonly"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o666) })

	cfg := deleteTestConfig(2)
	cfg.remove = func(path string) error {
		if path == file {
			ptr, err := windows.UTF16PtrFromString(path)
			if err != nil {
				return err
			}
			attrs, err := windows.GetFileAttributes(ptr)
			if err != nil {
				return err
			}
			if attrs&windows.FILE_ATTRIBUTE_READONLY != 0 {
				return &os.PathError{Op: "remove", Path: path, Err: windows.ERROR_ACCESS_DENIED}
			}
		}
		return os.Remove(path)
	}
	if err := deletePermanentParallel(context.Background(), tree, cfg); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
}

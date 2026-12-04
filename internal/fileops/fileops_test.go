package fileops

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func TestFileOpsAndUndoStack(t *testing.T) {
	tmp := t.TempDir()
	trashDir := filepath.Join(tmp, ".trash-test")

	reg := provider.NewRegistry()
	reg.Register(local.New(func(path string) (string, error) {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return "", err
		}
		dst := filepath.Join(trashDir, filepath.Base(path))
		return dst, os.Rename(path, dst)
	}))

	mgr := New(reg)
	ctx := context.Background()

	// 1. Create file & undo
	f1 := filepath.Join(tmp, "draft.txt")
	if err := mgr.CreateFile(ctx, provider.LocalHostID, f1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f1); err != nil {
		t.Fatalf("expected file to exist: %v", err)
	}
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f1); !os.IsNotExist(err) {
		t.Fatalf("expected CreateFile undo to remove file")
	}

	// 2. Mkdir + Copy + Rename + Trash + Undo sequence
	dirA := filepath.Join(tmp, "folderA")
	if err := mgr.Mkdir(ctx, provider.LocalHostID, dirA); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(tmp, "note.md")
	if err := os.WriteFile(src, []byte("# hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(dirA, "note.md")
	if err := mgr.Copy(ctx, provider.LocalHostID, src, copied); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(dirA, "readme.md")
	if err := mgr.Rename(ctx, provider.LocalHostID, copied, renamed); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Trash(ctx, provider.LocalHostID, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamed); !os.IsNotExist(err) {
		t.Fatalf("expected trashed file to be removed from original path")
	}

	// Undo Trash -> file returns to renamed path
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamed); err != nil {
		t.Fatalf("expected undo trash to restore %s: %v", renamed, err)
	}

	// Undo Rename -> file returns to copied path
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("expected undo rename to restore %s: %v", copied, err)
	}

	// 3. BatchTrash + single-step compound Undo
	b1 := filepath.Join(tmp, "b1.txt")
	b2 := filepath.Join(tmp, "b2.txt")
	_ = os.WriteFile(b1, []byte("1"), 0o644)
	_ = os.WriteFile(b2, []byte("2"), 0o644)
	n, err := mgr.BatchTrash(ctx, provider.LocalHostID, []string{b1, b2})
	if err != nil || n != 2 {
		t.Fatalf("expected BatchTrash 2 items, got %d err=%v", n, err)
	}
	if _, err := os.Stat(b1); !os.IsNotExist(err) {
		t.Fatalf("expected b1 trashed")
	}
	if _, err := os.Stat(b2); !os.IsNotExist(err) {
		t.Fatalf("expected b2 trashed")
	}
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b1); err != nil {
		t.Fatalf("expected b1 restored on single undo: %v", err)
	}
	if _, err := os.Stat(b2); err != nil {
		t.Fatalf("expected b2 restored on single undo: %v", err)
	}
}

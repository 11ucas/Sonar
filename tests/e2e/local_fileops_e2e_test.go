//go:build e2e

package e2e_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
)

func TestE2ELocalFileOpsEngine(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	trashDir := filepath.Join(root, "trash")
	trashSeq := 0
	cfg := config.Default()
	cfg.Language = "en"
	cfg.IndexRoots = []string{work}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             filepath.Join(root, "sonar.db"),
		IdentityDir:        filepath.Join(root, "identity"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
		TrashFn: func(p string) (string, error) {
			if err := os.MkdirAll(trashDir, 0o755); err != nil {
				return "", err
			}
			trashSeq++
			dst := filepath.Join(trashDir, filepath.Base(p)+"_"+time.Now().Format("150405.000000")+"_"+string(rune('a'+trashSeq%26)))
			return dst, os.Rename(p, dst)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	// 0. Local ListDir keeps directories first and case-insensitive name order.
	sortDir := filepath.Join(work, "list-order")
	_ = os.MkdirAll(filepath.Join(sortDir, "zeta-dir"), 0o755)
	_ = os.MkdirAll(filepath.Join(sortDir, "Alpha-Dir"), 0o755)
	for _, name := range []string{"banana.txt", "Apple.txt", "cherry.txt"} {
		_ = os.WriteFile(filepath.Join(sortDir, name), []byte("x"), 0o644)
	}
	localFS := eng.Registry.Local()
	entries, err := localFS.ListDir(ctx, sortDir)
	if err != nil {
		t.Fatalf("local ListDir: %v", err)
	}
	wantNames := []string{"Alpha-Dir", "zeta-dir", "Apple.txt", "banana.txt", "cherry.txt"}
	if len(entries) != len(wantNames) {
		t.Fatalf("local ListDir entries=%d want %d", len(entries), len(wantNames))
	}
	for i, name := range wantNames {
		if entries[i].Name != name {
			t.Fatalf("local ListDir[%d]=%q want %q", i, entries[i].Name, name)
		}
		if wantDir := i < 2; entries[i].IsDir != wantDir {
			t.Fatalf("local ListDir[%d] %q IsDir=%v want %v", i, name, entries[i].IsDir, wantDir)
		}
	}

	// 1. Safe rename does not overwrite existing files.
	a := filepath.Join(work, "a.txt")
	b := filepath.Join(work, "b.txt")
	_ = os.WriteFile(a, []byte("from-a"), 0o644)
	_ = os.WriteFile(b, []byte("from-b"), 0o644)
	if err := localFS.Rename(ctx, a, b); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("rename over existing = %v, want ErrConflict", err)
	}
	if got, _ := os.ReadFile(a); string(got) != "from-a" {
		t.Fatalf("source changed: %q", got)
	}
	if got, _ := os.ReadFile(b); string(got) != "from-b" {
		t.Fatalf("target overwritten: %q", got)
	}

	// 2. Async directory copy preserves mtime, permissions and symlinks.
	srcDir := filepath.Join(work, "tree")
	dstDir := filepath.Join(work, "tree-copy")
	_ = os.MkdirAll(filepath.Join(srcDir, "sub"), 0o755)
	file := filepath.Join(srcDir, "sub", "note.txt")
	_ = os.WriteFile(file, []byte("payload"), 0o644)
	_ = os.Chmod(file, 0o640)
	oldTime := time.Date(2020, 2, 3, 4, 5, 6, 0, time.UTC)
	_ = os.Chtimes(file, oldTime, oldTime)
	haveSymlink := true
	srcLinkTarget := ""
	if err := os.Symlink("sub/note.txt", filepath.Join(srcDir, "link")); err != nil {
		haveSymlink = false
	} else {
		srcLinkTarget, _ = os.Readlink(filepath.Join(srcDir, "link"))
	}
	jobID, err := eng.FileOps.StartBatchCopy(provider.LocalHostID, []fileops.MovePair{{Src: srcDir, Dst: dstDir}}, "E2E copy")
	if err != nil {
		t.Fatal(err)
	}
	copyCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	jv, err := eng.FileOps.WaitJob(copyCtx, jobID)
	cancel()
	if err != nil || jv.Status != fileops.JobCompleted {
		t.Fatalf("copy job = %+v err=%v", jv, err)
	}
	copiedFile := filepath.Join(dstDir, "sub", "note.txt")
	if got, err := os.ReadFile(copiedFile); err != nil || string(got) != "payload" {
		t.Fatalf("copied file = %q err=%v", string(got), err)
	}
	fi, err := os.Stat(copiedFile)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(oldTime) {
		t.Fatalf("copied mtime = %v, want %v", fi.ModTime(), oldTime)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("copied mode = %o, want 640", fi.Mode().Perm())
	}
	if haveSymlink {
		if target, err := os.Readlink(filepath.Join(dstDir, "link")); err != nil || target != srcLinkTarget {
			t.Fatalf("copied symlink = %q, want %q err=%v", target, srcLinkTarget, err)
		}
	}

	// 3. Async move with overwrite and undo restores source and replaced target.
	moveSrc := filepath.Join(work, "move.txt")
	moveDst := filepath.Join(work, "move-dst.txt")
	_ = os.WriteFile(moveSrc, []byte("new-move"), 0o644)
	_ = os.WriteFile(moveDst, []byte("old-target"), 0o644)
	jobID, err = eng.FileOps.StartBatchMove(provider.LocalHostID, []fileops.MovePair{{Src: moveSrc, Dst: moveDst, Overwrite: true}}, "E2E move")
	if err != nil {
		t.Fatal(err)
	}
	moveCtx, cancelMove := context.WithTimeout(ctx, 20*time.Second)
	jv, err = eng.FileOps.WaitJob(moveCtx, jobID)
	cancelMove()
	if err != nil || jv.Status != fileops.JobCompleted {
		t.Fatalf("move job = %+v err=%v", jv, err)
	}
	if got, _ := os.ReadFile(moveDst); string(got) != "new-move" {
		t.Fatalf("moved content = %q", got)
	}
	if _, err := eng.FileOps.Undo(ctx); err != nil {
		t.Fatalf("undo move: %v", err)
	}
	if got, _ := os.ReadFile(moveSrc); string(got) != "new-move" {
		t.Fatalf("undo source = %q", got)
	}
	if got, _ := os.ReadFile(moveDst); string(got) != "old-target" {
		t.Fatalf("undo restored target = %q", got)
	}

	// 4. Permanent delete removes a nested local tree.
	permDir := filepath.Join(work, "permanent")
	if err := os.MkdirAll(filepath.Join(permDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(permDir, "nested", "file.txt"), []byte("delete"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := localFS.DeletePermanent(ctx, permDir); err != nil {
		t.Fatalf("permanent delete: %v", err)
	}
	if _, err := os.Lstat(permDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("permanently deleted directory still exists: %v", err)
	}
}

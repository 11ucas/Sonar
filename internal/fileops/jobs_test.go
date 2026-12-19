package fileops

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func newAsyncTestManager(t *testing.T, tmp string) (*Manager, string) {
	t.Helper()
	trashDir := filepath.Join(tmp, ".trash-test")
	seq := 0
	reg := provider.NewRegistry()
	reg.Register(local.New(func(path string) (string, error) {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return "", err
		}
		seq++
		dst := filepath.Join(trashDir, filepath.Base(path)+"-"+time.Now().Format("150405.000000000"))
		return dst, os.Rename(path, dst)
	}))
	return New(reg), trashDir
}

func TestAsyncBatchCopyWithOverwriteProgressAndUndo(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := newAsyncTestManager(t, tmp)
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	src := filepath.Join(srcDir, "report.txt")
	dst := filepath.Join(dstDir, "report.txt")
	_ = os.WriteFile(src, []byte("new-content"), 0o640)
	_ = os.WriteFile(dst, []byte("old-content"), 0o644)

	id, err := mgr.StartBatchCopy(provider.LocalHostID, []MovePair{{Src: src, Dst: dst, Overwrite: true}}, "Copy report")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jv, err := mgr.WaitJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if jv.Status != JobCompleted || jv.DoneItems != 1 || jv.TotalBytes != int64(len("new-content")) || jv.CopiedBytes != jv.TotalBytes {
		t.Fatalf("job = %+v", jv)
	}
	if got, _ := os.ReadFile(dst); string(got) != "new-content" {
		t.Fatalf("copied content = %q", got)
	}
	// Undo removes copy and restores overwritten target from Trash.
	if _, err := mgr.Undo(context.Background()); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "old-content" {
		t.Fatalf("restored target = %q", got)
	}
}

func TestAsyncBatchCopyCancelCleansPartialAndTemp(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := newAsyncTestManager(t, tmp)
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	payload := strings.Repeat("z", 24<<20)
	src := filepath.Join(srcDir, "big.bin")
	dst := filepath.Join(dstDir, "big.bin")
	if err := os.WriteFile(src, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := mgr.StartBatchCopy(provider.LocalHostID, []MovePair{{Src: src, Dst: dst}}, "Copy big")
	if err != nil {
		t.Fatal(err)
	}
	// Cancel as soon as progress is observed so the copy is still in flight.
	deadline := time.Now().Add(5 * time.Second)
	canceled := false
	for time.Now().Before(deadline) {
		jv, ok := mgr.Job(id)
		if !ok {
			t.Fatal("job missing")
		}
		if jv.Status.IsTerminal() {
			break
		}
		if jv.CopiedBytes > 0 || jv.Status == JobRunning {
			if jv.CopiedBytes > 0 && jv.CopiedBytes < int64(len(payload)) {
				_ = mgr.CancelJob(id)
				canceled = true
				break
			}
		}
	}
	if !canceled {
		// Fast machine: still exercise cancellation explicitly by starting over.
		_ = mgr.CancelJob(id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jv, err := mgr.WaitJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if jv.Status == JobCompleted {
		t.Skip("copy completed before cancellation on this filesystem")
	}
	if jv.Status != JobCanceled {
		t.Fatalf("job status = %s, want canceled (%+v)", jv.Status, jv)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial final destination left behind: %v", err)
	}
	entries, _ := os.ReadDir(dstDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sonar-") {
			t.Fatalf("temp artifact left behind: %s", e.Name())
		}
	}
	if got, _ := os.ReadFile(src); len(got) != len(payload) {
		t.Fatalf("source damaged after cancel: len=%d", len(got))
	}
}

func TestAsyncBatchCopyPauseResume(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := newAsyncTestManager(t, tmp)
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	payload := strings.Repeat("p", 24<<20)
	src := filepath.Join(srcDir, "big.bin")
	dst := filepath.Join(dstDir, "big.bin")
	_ = os.WriteFile(src, []byte(payload), 0o644)
	id, err := mgr.StartBatchCopy(provider.LocalHostID, []MovePair{{Src: src, Dst: dst}}, "Copy big")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		jv, ok := mgr.Job(id)
		if !ok {
			t.Fatal("job missing")
		}
		if jv.Status.IsTerminal() {
			t.Skip("copy completed before pause on this filesystem")
		}
		if jv.CopiedBytes > 0 && jv.CopiedBytes < int64(len(payload)) {
			_ = mgr.PauseJob(id)
			break
		}
	}
	pauseDeadline := time.Now().Add(5 * time.Second)
	var paused JobView
	for time.Now().Before(pauseDeadline) {
		jv, _ := mgr.Job(id)
		if jv.Status == JobPaused {
			paused = jv
			break
		}
		if jv.Status.IsTerminal() {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if paused.Status != JobPaused {
		jv, _ := mgr.Job(id)
		if jv.Status == JobCompleted {
			t.Skip("copy completed before pause on this filesystem")
		}
		t.Fatalf("job did not pause: %+v", jv)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial destination left after pause: %v", err)
	}
	if err := mgr.ResumeJob(id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	jv, err := mgr.WaitJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if jv.Status != JobCompleted {
		t.Fatalf("resumed job = %+v", jv)
	}
	if got, _ := os.ReadFile(dst); len(got) != len(payload) {
		t.Fatalf("resumed copy len = %d", len(got))
	}
}

func TestAsyncBatchMovePartialFailureSummaryAndUndo(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := newAsyncTestManager(t, tmp)
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	okSrc := filepath.Join(srcDir, "ok.txt")
	okDst := filepath.Join(dstDir, "ok.txt")
	_ = os.WriteFile(okSrc, []byte("ok"), 0o644)
	badSrc := filepath.Join(srcDir, "missing.txt")
	badDst := filepath.Join(dstDir, "missing.txt")
	id, err := mgr.StartBatchMove(provider.LocalHostID, []MovePair{
		{Src: okSrc, Dst: okDst},
		{Src: badSrc, Dst: badDst},
	}, "Move 2 items")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jv, err := mgr.WaitJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if jv.Status != JobFailed || jv.DoneItems != 1 || jv.FailedItems != 1 {
		t.Fatalf("partial move job = %+v", jv)
	}
	if !strings.Contains(jv.ErrorMsg, "1 of 2 failed") {
		t.Fatalf("partial error summary = %q", jv.ErrorMsg)
	}
	if got, _ := os.ReadFile(okDst); string(got) != "ok" {
		t.Fatalf("completed move missing: %q", got)
	}
	if _, err := os.Stat(okSrc); !os.IsNotExist(err) {
		t.Fatalf("completed move source still exists")
	}
	if _, err := os.Stat(badSrc); !os.IsNotExist(err) {
		t.Fatalf("missing source should not appear")
	}
	if _, err := mgr.Undo(context.Background()); err != nil {
		t.Fatalf("undo partial move: %v", err)
	}
	if got, _ := os.ReadFile(okSrc); string(got) != "ok" {
		t.Fatalf("undo partial move content = %q", got)
	}
}

func TestAsyncBatchCopyDirectoryFidelity(t *testing.T) {
	tmp := t.TempDir()
	mgr, _ := newAsyncTestManager(t, tmp)
	srcDir := filepath.Join(tmp, "tree")
	dstDir := filepath.Join(tmp, "copy")
	_ = os.MkdirAll(filepath.Join(srcDir, "sub"), 0o750)
	_ = os.WriteFile(filepath.Join(srcDir, "sub", "a.txt"), []byte("alpha"), 0o640)
	haveLink := os.Symlink("a.txt", filepath.Join(srcDir, "sub", "link")) == nil
	oldTime := time.Date(2019, 3, 4, 5, 6, 7, 0, time.UTC)
	_ = os.Chtimes(filepath.Join(srcDir, "sub", "a.txt"), oldTime, oldTime)

	id, err := mgr.StartBatchCopy(provider.LocalHostID, []MovePair{{Src: srcDir, Dst: dstDir}}, "Copy tree")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jv, err := mgr.WaitJob(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if jv.Status != JobCompleted {
		t.Fatalf("tree copy job = %+v", jv)
	}
	fi, err := os.Stat(filepath.Join(dstDir, "sub", "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(oldTime) {
		t.Fatalf("tree copy mtime = %v, want %v", fi.ModTime(), oldTime)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Fatalf("tree copy mode=%o", fi.Mode().Perm())
	}
	if haveLink {
		if target, err := os.Readlink(filepath.Join(dstDir, "sub", "link")); err != nil || target != "a.txt" {
			t.Fatalf("tree copy symlink = %q err=%v", target, err)
		}
	}
}

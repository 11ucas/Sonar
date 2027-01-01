package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func deleteTestConfig(workers int) deleteConfig {
	cfg := defaultDeleteConfig()
	cfg.workers = workers
	cfg.retryBudget = 0
	cfg.retryDelays = nil
	return cfg
}

func TestDeletePermanentReadOnlyFile(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tree, "readonly.txt")
	if err := os.WriteFile(file, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o666) })

	if err := New(nil).DeletePermanent(context.Background(), tree); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tree still exists after delete: %v", err)
	}
}

func TestDeletePermanentDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	outsideSub := filepath.Join(outside, "sub")
	if err := os.MkdirAll(outsideSub, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(outsideSub, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "inside", "remove.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	createDeleteTestDirLink(t, outside, filepath.Join(tree, "outside-link"))
	createDeleteTestDirLink(t, tree, filepath.Join(tree, "self-link"))

	fileLink := filepath.Join(tree, "file-link")
	haveFileLink := false
	if err := os.Symlink(sentinel, fileLink); err == nil {
		haveFileLink = true
	} else if runtime.GOOS != "windows" {
		t.Fatalf("create file symlink: %v", err)
	}

	if err := New(nil).DeletePermanent(context.Background(), tree); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tree still exists after delete: %v", err)
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "outside" {
		t.Fatalf("symlink target changed: %q err=%v", got, err)
	}
	if haveFileLink {
		if _, err := os.Lstat(fileLink); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("file symlink still exists: %v", err)
		}
	}

	topLink := filepath.Join(root, "top-link")
	createDeleteTestDirLink(t, outside, topLink)
	if err := New(nil).DeletePermanent(context.Background(), topLink); err != nil {
		t.Fatalf("DeletePermanent top-level link: %v", err)
	}
	if _, err := os.Lstat(topLink); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("top-level link still exists: %v", err)
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "outside" {
		t.Fatalf("top-level link deleted target: %q err=%v", got, err)
	}
}

func createDeleteTestDirLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	} else if runtime.GOOS != "windows" {
		t.Fatalf("create symlink %s -> %s: %v", link, target, err)
	}
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("create symlink or junction unavailable: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

func TestDeletePermanentNestedDirectories(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	deep := filepath.Join(tree, "a", "b", "c")
	if err := os.MkdirAll(filepath.Join(deep, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		path := filepath.Join(deep, fmt.Sprintf("file-%02d.txt", i))
		if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := New(nil).DeletePermanent(context.Background(), tree); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nested tree still exists: %v", err)
	}
}

func TestDeletePermanentMissingPaths(t *testing.T) {
	root := t.TempDir()
	p := New(nil)
	for _, path := range []string{
		filepath.Join(root, "missing"),
		filepath.Join(root, "missing", "child"),
	} {
		if err := p.DeletePermanent(context.Background(), path); err != nil {
			t.Fatalf("DeletePermanent(%q) = %v, want nil", path, err)
		}
	}

	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := deleteTestConfig(2)
	cfg.remove = func(path string) error {
		return &os.PathError{Op: "remove", Path: path, Err: os.ErrNotExist}
	}
	if err := deletePermanentParallel(context.Background(), tree, cfg); err != nil {
		t.Fatalf("missing entries during delete = %v, want nil", err)
	}
}

func TestDeletePermanentCancellation(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tree, "file.txt")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := New(nil).DeletePermanent(ctx, tree)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("DeletePermanent canceled = %v, want context.Canceled", err)
	}
	if _, err := os.Lstat(file); err != nil {
		t.Fatalf("canceled delete changed tree: %v", err)
	}
}

func TestDeletePermanentCancellationStopsDispatchedWork(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	const files = 64
	for i := 0; i < files; i++ {
		if err := os.WriteFile(filepath.Join(tree, fmt.Sprintf("file-%02d.txt", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cfg := deleteTestConfig(4)
	var calls atomic.Int32
	cfg.remove = func(path string) error {
		if calls.Add(1) == 1 {
			cancel()
		}
		return os.Remove(path)
	}
	err := deletePermanentParallel(ctx, tree, cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("delete error = %v, want context.Canceled", err)
	}
	if got := calls.Load(); got > int32(cfg.workers) {
		t.Fatalf("remove calls after cancellation = %d, want <= %d", got, cfg.workers)
	}
	if _, err := os.Lstat(tree); err != nil {
		t.Fatalf("canceled tree was removed: %v", err)
	}
}

func TestDeletePermanentAggregatesPermissionFailures(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	failures := []string{
		filepath.Join(tree, "one", "a.txt"),
		filepath.Join(tree, "two", "b.txt"),
	}
	for _, path := range failures {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	okFile := filepath.Join(tree, "ok.txt")
	if err := os.WriteFile(okFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	failSet := make(map[string]struct{}, len(failures))
	for _, path := range failures {
		failSet[path] = struct{}{}
	}

	cfg := deleteTestConfig(4)
	cfg.remove = func(path string) error {
		if _, fail := failSet[path]; fail {
			return &os.PathError{Op: "remove", Path: path, Err: os.ErrPermission}
		}
		return os.Remove(path)
	}
	err := deletePermanentParallel(context.Background(), tree, cfg)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("aggregate error = %v, want permission error", err)
	}
	var unwrapper interface{ Unwrap() []error }
	if !errors.As(err, &unwrapper) || len(unwrapper.Unwrap()) != len(failures) {
		t.Fatalf("aggregate error = %v, want %d joined failures", err, len(failures))
	}
	for _, path := range failures {
		if !strings.Contains(err.Error(), path) {
			t.Fatalf("aggregate error %q does not mention %q", err, path)
		}
	}
	if _, err := os.Lstat(okFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("independent file was not deleted: %v", err)
	}
	if _, err := os.Lstat(tree); err != nil {
		t.Fatalf("tree with failed children was removed: %v", err)
	}
}

func TestDeletePermanentRetriesTransientFailure(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tree, "busy.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := deleteTestConfig(2)
	cfg.retryBudget = 50 * time.Millisecond
	cfg.retryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	var attempts atomic.Int32
	cfg.remove = func(path string) error {
		if path == file && attempts.Add(1) < 3 {
			return &os.PathError{Op: "remove", Path: path, Err: os.ErrPermission}
		}
		return os.Remove(path)
	}
	if err := deletePermanentParallel(context.Background(), tree, cfg); err != nil {
		t.Fatalf("DeletePermanent with retry: %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("attempts = %d, want 3", got)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tree still exists: %v", err)
	}
}

func TestDeleteRetryBudgetIsSharedAndBounded(t *testing.T) {
	budget := newDeleteRetryBudget(10 * time.Millisecond)
	if !budget.reserve(6 * time.Millisecond) {
		t.Fatal("first reservation should fit")
	}
	if budget.reserve(6 * time.Millisecond) {
		t.Fatal("second reservation exceeded shared budget")
	}
	if !budget.reserve(4 * time.Millisecond) {
		t.Fatal("remaining budget should be reservable")
	}
	if budget.reserve(time.Millisecond) {
		t.Fatal("exhausted budget allowed another retry")
	}
}

func TestDeletePermanentStopsRetryingAfterSharedBudget(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "denied.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := deleteTestConfig(1)
	cfg.retryBudget = 5 * time.Millisecond
	cfg.retryDelays = []time.Duration{3 * time.Millisecond, 3 * time.Millisecond, 3 * time.Millisecond}
	var attempts atomic.Int32
	cfg.remove = func(path string) error {
		attempts.Add(1)
		return &os.PathError{Op: "remove", Path: path, Err: os.ErrPermission}
	}
	err := deletePermanentParallel(context.Background(), tree, cfg)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("error = %v, want permission error", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want initial try plus one bounded retry", got)
	}
}

func TestDeletePermanentWorkerPoolIsBounded(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	const files = 48
	for i := 0; i < files; i++ {
		if err := os.WriteFile(filepath.Join(tree, fmt.Sprintf("file-%02d.txt", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := deleteTestConfig(4)
	var active atomic.Int32
	var maxActive atomic.Int32
	cfg.remove = func(path string) error {
		current := active.Add(1)
		for {
			seen := maxActive.Load()
			if current <= seen || maxActive.CompareAndSwap(seen, current) {
				break
			}
		}
		time.Sleep(2 * time.Millisecond)
		err := os.Remove(path)
		active.Add(-1)
		return err
	}
	if err := deletePermanentParallel(context.Background(), tree, cfg); err != nil {
		t.Fatalf("DeletePermanent: %v", err)
	}
	if got := maxActive.Load(); got < 2 || got > int32(cfg.workers) {
		t.Fatalf("max concurrent workers = %d, want 2..%d", got, cfg.workers)
	}
}

func TestDeletePermanentFallsBackToRemoveAllOnScanError(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "sub", "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := deleteTestConfig(4)
	cfg.openDir = func(string) (*os.File, error) {
		return nil, &os.PathError{Op: "open", Path: tree, Err: os.ErrPermission}
	}
	if err := deletePermanentParallel(context.Background(), tree, cfg); err != nil {
		t.Fatalf("fallback DeletePermanent: %v", err)
	}
	if _, err := os.Lstat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fallback left tree behind: %v", err)
	}
}

func TestDeleteTaskClearsReadOnlyBeforeRemove(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(tree, "readonly.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := deleteTestConfig(2)
	var events []string
	cfg.clearReadOnly = func(path string) error {
		if path != file {
			return nil
		}
		events = append(events, "clear")
		return nil
	}
	cfg.remove = func(path string) error {
		if path == file {
			events = append(events, "remove")
		}
		return nil
	}
	runner := newDeleteRunner(context.Background(), tree, cfg)
	task := deleteTask{path: file, meta: deleteItemMeta{kind: deleteItemFile, readOnly: true}}
	if err := runner.deleteTask(task); err != nil {
		t.Fatalf("deleteTask: %v", err)
	}
	if len(events) != 2 || events[0] != "clear" || events[1] != "remove" {
		t.Fatalf("delete order = %v, want [clear remove]", events)
	}
}

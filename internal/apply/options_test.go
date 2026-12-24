package apply

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func TestApplySkipBackupsOperationSourceAndForceCopy(t *testing.T) {
	env := newTestEnv(t)
	// One overwrite and one new file.
	writeFile(t, filepath.Join(env.left, "doc.txt"), "source-v1")
	writeFile(t, filepath.Join(env.right, "doc.txt"), "stale-target")
	writeFile(t, filepath.Join(env.left, "sub", "new.txt"), "new")

	plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{})
	opts := env.opts("sync-batch")
	opts.SkipBackups = true
	opts.OperationSource = store.OperationSourceSync

	res, err := Apply(context.Background(), env.resolver, plan, opts)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := readFile(t, filepath.Join(env.right, "doc.txt")); got != "source-v1" {
		t.Fatalf("overwrite failed: %q", got)
	}
	if got := readFile(t, filepath.Join(env.right, "sub", "new.txt")); got != "new" {
		t.Fatalf("create failed: %q", got)
	}
	if _, err := os.Stat(env.backup); !os.IsNotExist(err) {
		t.Fatalf("skip backups must not create backup dir, err=%v", err)
	}
	logs := batchLogs(t, env.store, "sync-batch")
	if len(logs) != 2 {
		t.Fatalf("expected 2 operation logs, got %d", len(logs))
	}
	var sawOverwrite bool
	for _, rec := range logs {
		if rec.Source != store.OperationSourceSync {
			t.Fatalf("expected sync source, got %+v", rec)
		}
		if rec.ClientName != "apply" {
			t.Fatalf("unexpected client name: %+v", rec)
		}
		meta := metaOf(t, rec)
		if meta.BackupPath != "" || meta.BackupSHA256 != "" {
			t.Fatalf("skip backups must not record backup: %+v", meta)
		}
		if meta.Kind == "overwrite" {
			sawOverwrite = true
		}
	}
	if !sawOverwrite {
		t.Fatalf("expected an overwrite log, got %+v", logs)
	}
	var overwrite, created ActionResult
	for _, ar := range res.Actions {
		if ar.Status != StatusSuccess {
			t.Fatalf("unexpected action status: %+v", ar)
		}
		if ar.Action.RelPath == "doc.txt" {
			overwrite = ar
		} else {
			created = ar
		}
	}
	if overwrite.Undoable || overwrite.UndoState != "unreversible" {
		t.Fatalf("overwrite without backup must be non-undoable: %+v", overwrite)
	}
	if created.Backup != nil {
		t.Fatalf("new copy must not have a backup: %+v", created.Backup)
	}

	// ForceCopy: copying identical content still rewrites the target.
	right := filepath.Join(env.root, "force-right")
	if err := os.MkdirAll(right, 0o755); err != nil {
		t.Fatal(err)
	}
	srcPath := filepath.Join(env.left, "same.txt")
	dstPath := filepath.Join(right, "same.txt")
	writeFile(t, srcPath, "same-bytes")
	writeFile(t, dstPath, "same-bytes")
	old := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(dstPath, old, old); err != nil {
		t.Fatal(err)
	}
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	dstInfo, err := os.Stat(dstPath)
	if err != nil {
		t.Fatal(err)
	}
	srcEntry := provider.Entry{HostID: provider.LocalHostID, Path: srcPath, Name: "same.txt", Size: srcInfo.Size(), ModTime: srcInfo.ModTime()}
	dstEntry := provider.Entry{HostID: provider.LocalHostID, Path: dstPath, Name: "same.txt", Size: dstInfo.Size(), ModTime: dstInfo.ModTime()}
	forcePlan := &Plan{
		Direction: LeftToRight,
		Left:      compare.Side{HostID: provider.LocalHostID, Path: env.left},
		Right:     compare.Side{HostID: provider.LocalHostID, Path: right},
		Actions: []Action{{
			ID: "same.txt", Kind: ActionCopy, RelPath: "same.txt",
			SourceHostID: provider.LocalHostID, SourcePath: srcPath,
			TargetHostID: provider.LocalHostID, TargetPath: dstPath,
			Source: &Snapshot{Entry: &srcEntry},
			Target: &Snapshot{Entry: &dstEntry},
		}},
	}
	forceOpts := env.opts("force-batch")
	forceOpts.SkipBackups = true
	forceOpts.ForceCopy = true
	forceRes, err := Apply(context.Background(), env.resolver, forcePlan, forceOpts)
	if err != nil {
		t.Fatalf("force apply: %v", err)
	}
	if len(forceRes.Actions) != 1 || forceRes.Actions[0].Status != StatusSuccess {
		t.Fatalf("expected forced copy success, got %+v", forceRes.Actions)
	}
	after, err := os.Stat(dstPath)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(srcInfo.ModTime()) {
		t.Fatalf("ForceCopy should rewrite target to source mtime, got %v want %v", after.ModTime(), srcInfo.ModTime())
	}
	if len(batchLogs(t, env.store, "force-batch")) != 1 {
		t.Fatal("forced copy must be logged")
	}
}

func TestIsNotExistMatchesRemoteErrors(t *testing.T) {
	for _, err := range []error{
		os.ErrNotExist,
		errors.New("remote HTTP 404: lstat /x/a.txt: no such file or directory"),
		errors.New("object does not exist"),
		errors.New("key not found"),
	} {
		if !isNotExist(err) {
			t.Fatalf("expected not-exist match for %v", err)
		}
	}
	for _, err := range []error{nil, errors.New("permission denied"), errors.New("connection refused")} {
		if isNotExist(err) {
			t.Fatalf("unexpected not-exist match for %v", err)
		}
	}
}

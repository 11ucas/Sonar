package apply

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
)

func findResult(t *testing.T, res *Result, rel string) *ActionResult {
	t.Helper()
	for i := range res.Actions {
		if res.Actions[i].Action.RelPath == rel {
			return &res.Actions[i]
		}
	}
	t.Fatalf("missing action result for %q: %+v", rel, res.Actions)
	return nil
}

func testPartFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.Contains(d.Name(), ".sonar.part") {
			out = append(out, p)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

func TestApplyCopyOverwriteDeleteAndRollbackMetadata(t *testing.T) {
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.left, "a.txt"), "alpha")
	writeFile(t, filepath.Join(env.left, "over.txt"), "new-over")
	writeFile(t, filepath.Join(env.left, "sub", "deep.txt"), "deep")
	writeFile(t, filepath.Join(env.right, "over.txt"), "old-over")
	writeFile(t, filepath.Join(env.right, "extra.txt"), "extra")

	plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{DeleteExtras: true})
	if plan.Summary.Copy != 3 || plan.Summary.Delete != 1 || plan.Summary.Blocked != 0 || plan.Summary.Weak != 0 {
		t.Fatalf("plan summary = %+v", plan.Summary)
	}
	res, err := Apply(context.Background(), env.resolver, plan, env.opts("batch-1"))
	if err != nil {
		t.Fatalf("apply error: %v", err)
	}
	if res.Status != BatchCompleted || res.Summary.Success != 4 || res.Summary.Failed != 0 ||
		res.Summary.Logged != 4 || res.Summary.Undoable != 4 || res.Summary.BytesCopied == 0 {
		t.Fatalf("result = %+v summary=%+v", res, res.Summary)
	}
	if got := readFile(t, filepath.Join(env.right, "a.txt")); got != "alpha" {
		t.Fatalf("a.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(env.right, "over.txt")); got != "new-over" {
		t.Fatalf("over.txt = %q", got)
	}
	if got := readFile(t, filepath.Join(env.right, "sub", "deep.txt")); got != "deep" {
		t.Fatalf("deep.txt = %q", got)
	}
	if _, err := os.Stat(filepath.Join(env.right, "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("extra.txt should be deleted, err=%v", err)
	}
	if parts := testPartFiles(t, env.right); len(parts) != 0 {
		t.Fatalf("leftover part files: %v", parts)
	}

	overRes := findResult(t, res, "over.txt")
	if overRes.Backup == nil {
		t.Fatal("overwrite result missing backup")
	}
	overBackup := overRes.Backup
	if overBackup.OriginalPath != filepath.Join(env.right, "over.txt") || overBackup.Size != int64(len("old-over")) {
		t.Fatalf("overwrite backup = %+v", overBackup)
	}
	if got := readFile(t, overBackup.BackupPath); got != "old-over" {
		t.Fatalf("overwrite backup content = %q", got)
	}
	sum := sha256.Sum256([]byte("old-over"))
	if overBackup.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("backup sha = %q", overBackup.SHA256)
	}
	extraRes := findResult(t, res, "extra.txt")
	if extraRes.Backup == nil {
		t.Fatal("delete result missing backup")
	}
	if got := readFile(t, extraRes.Backup.BackupPath); got != "extra" {
		t.Fatalf("delete backup content = %q", got)
	}
	if findResult(t, res, "a.txt").Backup != nil {
		t.Fatal("new copy should not have a backup")
	}

	logs := batchLogs(t, env.store, "batch-1")
	if len(logs) != 4 {
		t.Fatalf("batch logs = %d, want 4", len(logs))
	}
	byAction := make(map[string]store.OperationRecord, len(logs))
	for _, rec := range logs {
		meta := metaOf(t, rec)
		byAction[meta.ActionID] = rec
		if meta.BatchID != "batch-1" || meta.Status != string(StatusSuccess) {
			t.Fatalf("unexpected meta for %s: %+v", meta.ActionID, meta)
		}
		if rec.Result != string(StatusSuccess) || !rec.Undoable || rec.UndoState != "available" ||
			rec.ClientName != "apply" || rec.BatchID != "batch-1" {
			t.Fatalf("unexpected log record for %s: %+v", meta.ActionID, rec)
		}
	}
	checkLog := func(id, kind, source, action, risk string, wantBackup bool) {
		t.Helper()
		rec, ok := byAction[id]
		if !ok {
			t.Fatalf("missing log for %q", id)
		}
		meta := metaOf(t, rec)
		if meta.Kind != kind || rec.Source != source || rec.Action != action || rec.RiskLevel != risk {
			t.Fatalf("log %s = meta.kind=%s source=%s action=%s risk=%s; want %s/%s/%s/%s",
				id, meta.Kind, rec.Source, rec.Action, rec.RiskLevel, kind, source, action, risk)
		}
		if wantBackup != (meta.BackupPath != "") || wantBackup != (rec.Undoable && meta.BackupSHA256 != "") {
			t.Fatalf("log %s backup mismatch meta=%+v", id, meta)
		}
		if meta.BackupPath != "" && !strings.HasPrefix(meta.BackupPath, filepath.Join(env.backup, "batch-1")) {
			t.Fatalf("backup path %q not under injectable BackupDir", meta.BackupPath)
		}
	}
	checkLog("a.txt", "copy", store.OperationSourceTransfer, "copy", "L1", false)
	checkLog("sub/deep.txt", "copy", store.OperationSourceTransfer, "copy", "L1", false)
	checkLog("over.txt", "overwrite", store.OperationSourceTransfer, "overwrite", "L2", true)
	checkLog("extra.txt", "delete", store.OperationSourceFileops, "delete", "L2", true)

	overRec := byAction["over.txt"]
	overMeta := metaOf(t, overRec)
	if !overMeta.Overwrite || overMeta.Created || !overMeta.ChecksumVerified ||
		overMeta.BackupPath != overBackup.BackupPath || overMeta.TargetPath != filepath.Join(env.right, "over.txt") ||
		overMeta.SourcePath != filepath.Join(env.left, "over.txt") {
		t.Fatalf("overwrite meta = %+v", overMeta)
	}
	if overRec.ID != overRes.OperationID {
		t.Fatalf("operation id mismatch rec=%d result=%d", overRec.ID, overRes.OperationID)
	}
	extraRec := byAction["extra.txt"]
	extraMeta := metaOf(t, extraRec)
	if extraMeta.Created || extraMeta.Overwrite || extraMeta.BackupPath != extraRes.Backup.BackupPath ||
		extraMeta.TargetPath != filepath.Join(env.right, "extra.txt") {
		t.Fatalf("delete meta = %+v", extraMeta)
	}
	aRec := byAction["a.txt"]
	aMeta := metaOf(t, aRec)
	if !aMeta.Created || aMeta.Overwrite || !aMeta.ChecksumVerified || aMeta.BackupPath != "" {
		t.Fatalf("copy meta = %+v", aMeta)
	}
}

func TestApplyIdempotentCopyAndDelete(t *testing.T) {
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.left, "only.txt"), "payload")
	writeFile(t, filepath.Join(env.right, "extra.txt"), "extra")
	plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{DeleteExtras: true})

	first, err := Apply(context.Background(), env.resolver, plan, env.opts("idem-1"))
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if first.Status != BatchCompleted || first.Summary.Success != 2 {
		t.Fatalf("first result = %+v summary=%+v", first, first.Summary)
	}
	if got := readFile(t, filepath.Join(env.right, "only.txt")); got != "payload" {
		t.Fatalf("only.txt = %q", got)
	}

	second, err := Apply(context.Background(), env.resolver, plan, env.opts("idem-2"))
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if second.Status != BatchCompleted || second.Summary.Success != 0 || second.Summary.Skipped != 2 ||
		second.Summary.Failed != 0 {
		t.Fatalf("second result = %+v summary=%+v", second, second.Summary)
	}
	for _, r := range second.Actions {
		if r.Status != StatusSkipped || !strings.Contains(r.Reason, "already applied") {
			t.Fatalf("second action %s = status=%s reason=%q", r.Action.RelPath, r.Status, r.Reason)
		}
		if r.Undoable || r.OperationID == 0 {
			t.Fatalf("skipped action metadata = %+v", r)
		}
	}
	if _, err := os.Stat(filepath.Join(env.backup, "idem-2")); !os.IsNotExist(err) {
		t.Fatalf("idempotent run should not create backups, err=%v", err)
	}
	logs := batchLogs(t, env.store, "idem-2")
	if len(logs) != 2 {
		t.Fatalf("idem-2 logs = %d", len(logs))
	}
	for _, rec := range logs {
		if rec.Result != string(StatusSkipped) || rec.Undoable || rec.UndoState != "unreversible" {
			t.Fatalf("idem-2 log = %+v", rec)
		}
	}
}

func TestApplyConflictWeakAndPreconditionBlocks(t *testing.T) {
	t.Run("conflict blocked then action force overrides", func(t *testing.T) {
		env := newTestEnv(t)
		writeFile(t, filepath.Join(env.left, "f.txt"), "new-content")
		writeFile(t, filepath.Join(env.right, "f.txt"), "old-content")
		plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{})
		if len(plan.Actions) != 1 || plan.Actions[0].Kind != ActionCopy {
			t.Fatalf("plan = %+v", plan.Actions)
		}
		plan.Actions[0].Conflict = true
		plan.Actions[0].Blocked = true
		plan.Actions[0].BlockReason = "both sides changed from baseline"

		blocked, err := Apply(context.Background(), env.resolver, plan, env.opts("conflict-block"))
		if err != nil {
			t.Fatalf("blocked apply error: %v", err)
		}
		if blocked.Actions[0].Status != StatusSkipped || !strings.Contains(blocked.Actions[0].Reason, "blocked") {
			t.Fatalf("blocked result = %+v", blocked.Actions[0])
		}
		if got := readFile(t, filepath.Join(env.right, "f.txt")); got != "old-content" {
			t.Fatalf("target overwritten despite conflict block: %q", got)
		}
		logs := batchLogs(t, env.store, "conflict-block")
		if len(logs) != 1 || logs[0].Result != string(StatusSkipped) || logs[0].Undoable {
			t.Fatalf("blocked logs = %+v", logs)
		}
		if meta := metaOf(t, logs[0]); meta.Partial || meta.Kind != "overwrite" {
			t.Fatalf("blocked meta = %+v", meta)
		}

		plan.Actions[0].Force = true
		forced, err := Apply(context.Background(), env.resolver, plan, env.opts("conflict-force"))
		if err != nil {
			t.Fatalf("forced apply error: %v", err)
		}
		if got := readFile(t, filepath.Join(env.right, "f.txt")); forced.Actions[0].Status != StatusSuccess || got != "new-content" {
			t.Fatalf("forced result = %+v content=%q", forced.Actions[0], got)
		}
		if forced.Actions[0].Backup == nil || readFile(t, forced.Actions[0].Backup.BackupPath) != "old-content" {
			t.Fatalf("forced backup = %+v", forced.Actions[0].Backup)
		}
	})

	t.Run("weak comparison blocked by default and allowed with AllowWeak", func(t *testing.T) {
		env := newTestEnv(t)
		writeFile(t, filepath.Join(env.left, "w.txt"), "new-longer-content")
		writeFile(t, filepath.Join(env.right, "w.txt"), "old")
		cmpOpts := compare.Options{Recursive: true, Concurrency: 1, Hash: false}
		plan, _ := env.planLocal(t, cmpOpts, PlanOptions{})
		if len(plan.Actions) != 1 || !plan.Actions[0].Weak || !plan.Actions[0].Blocked {
			t.Fatalf("weak plan action = %+v", plan.Actions)
		}
		blocked, err := Apply(context.Background(), env.resolver, plan, env.opts("weak-block"))
		if err != nil {
			t.Fatalf("weak blocked apply error: %v", err)
		}
		if blocked.Actions[0].Status != StatusSkipped || !strings.Contains(blocked.Actions[0].Reason, "blocked") {
			t.Fatalf("weak blocked action = %+v", blocked.Actions[0])
		}
		if got := readFile(t, filepath.Join(env.right, "w.txt")); got != "old" {
			t.Fatalf("weak blocked overwrote target: %q", got)
		}
		opts := env.opts("weak-allow")
		opts.AllowWeak = true
		allowed, err := Apply(context.Background(), env.resolver, plan, opts)
		if err != nil {
			t.Fatalf("weak allowed apply error: %v", err)
		}
		if allowed.Actions[0].Status != StatusSuccess || readFile(t, filepath.Join(env.right, "w.txt")) != "new-longer-content" {
			t.Fatalf("weak allowed action = %+v", allowed.Actions[0])
		}
	})

	t.Run("target changed after plan is conflict and not overwritten", func(t *testing.T) {
		env := newTestEnv(t)
		writeFile(t, filepath.Join(env.left, "t.txt"), "source-new")
		writeFile(t, filepath.Join(env.right, "t.txt"), "old-target")
		plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{})
		writeFile(t, filepath.Join(env.right, "t.txt"), "changed-after-plan-longer")
		res, err := Apply(context.Background(), env.resolver, plan, env.opts("pre-target"))
		if err != nil {
			t.Fatalf("conflict apply should not return failure: %v", err)
		}
		r := res.Actions[0]
		if r.Status != StatusConflict || !strings.Contains(r.Reason, "target") {
			t.Fatalf("target drift action = %+v", r)
		}
		if got := readFile(t, filepath.Join(env.right, "t.txt")); got != "changed-after-plan-longer" {
			t.Fatalf("drifting target overwritten: %q", got)
		}
		if _, err := os.Stat(filepath.Join(env.backup, "pre-target")); !os.IsNotExist(err) {
			t.Fatalf("conflict run should not back up, err=%v", err)
		}
		logs := batchLogs(t, env.store, "pre-target")
		if len(logs) != 1 || logs[0].Result != string(StatusConflict) || logs[0].Undoable {
			t.Fatalf("conflict log = %+v", logs)
		}
		if meta := metaOf(t, logs[0]); meta.Status != string(StatusConflict) || meta.Partial {
			t.Fatalf("conflict meta = %+v", meta)
		}
	})

	t.Run("source changed after plan is conflict and not overwritten", func(t *testing.T) {
		env := newTestEnv(t)
		writeFile(t, filepath.Join(env.left, "s.txt"), "source-old")
		writeFile(t, filepath.Join(env.right, "s.txt"), "target-old")
		plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{})
		writeFile(t, filepath.Join(env.left, "s.txt"), "source-changed-longer")
		res, err := Apply(context.Background(), env.resolver, plan, env.opts("pre-source"))
		if err != nil {
			t.Fatalf("conflict apply error: %v", err)
		}
		if res.Actions[0].Status != StatusConflict || !strings.Contains(res.Actions[0].Reason, "source") {
			t.Fatalf("source drift action = %+v", res.Actions[0])
		}
		if got := readFile(t, filepath.Join(env.right, "s.txt")); got != "target-old" {
			t.Fatalf("target overwritten on source drift: %q", got)
		}
	})

	t.Run("disabled action is skipped", func(t *testing.T) {
		env := newTestEnv(t)
		writeFile(t, filepath.Join(env.left, "d.txt"), "data")
		plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{})
		plan.Actions[0].Disabled = true
		res, err := Apply(context.Background(), env.resolver, plan, env.opts("disabled"))
		if err != nil {
			t.Fatalf("disabled apply error: %v", err)
		}
		if res.Actions[0].Status != StatusSkipped || res.Actions[0].Reason != "disabled" {
			t.Fatalf("disabled action = %+v", res.Actions[0])
		}
		if _, err := os.Stat(filepath.Join(env.right, "d.txt")); !os.IsNotExist(err) {
			t.Fatalf("disabled action created target, err=%v", err)
		}
	})
}

func TestApplyPartialFailureAndRetryExhaustion(t *testing.T) {
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.left, "bad.txt"), "bad-data")
	writeFile(t, filepath.Join(env.left, "good.txt"), "good-data")
	wrap := &failingReadProvider{Provider: env.local, host: provider.LocalHostID, failSubstr: "bad.txt"}
	resolver := resolverFunc(func(id provider.HostID) (provider.FileProvider, error) {
		if id == provider.LocalHostID {
			return wrap, nil
		}
		return nil, fmt.Errorf("unknown host %s", id)
	})
	plan, _, err := CompareAndPlan(context.Background(), resolver,
		compare.Side{HostID: provider.LocalHostID, Path: env.left},
		compare.Side{HostID: provider.LocalHostID, Path: env.right},
		LeftToRight, compare.DefaultOptions(), PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Actions) != 2 {
		t.Fatalf("plan actions = %d", len(plan.Actions))
	}
	opts := env.opts("partial")
	res, err := Apply(context.Background(), resolver, plan, opts)
	if err == nil || !strings.Contains(err.Error(), "bad.txt") {
		t.Fatalf("partial apply err = %v, want bad.txt failure", err)
	}
	if res.Status != BatchPartial || res.Summary.Success != 1 || res.Summary.Failed != 1 || res.Summary.Canceled != 0 {
		t.Fatalf("partial result = %+v summary=%+v", res, res.Summary)
	}
	bad := findResult(t, res, "bad.txt")
	if bad.Status != StatusFailed || !bad.Undoable || bad.UndoState != "available" {
		t.Fatalf("bad result = %+v", bad)
	}
	good := findResult(t, res, "good.txt")
	if good.Status != StatusSuccess || !good.ChecksumVerified {
		t.Fatalf("good result = %+v", good)
	}
	if calls := wrap.failCalls.Load(); calls < int64(transfer.MaxRetries+1) {
		t.Fatalf("bad source OpenRead attempts = %d, want >= %d", calls, transfer.MaxRetries+1)
	}
	if got := readFile(t, filepath.Join(env.right, "good.txt")); got != "good-data" {
		t.Fatalf("good target = %q", got)
	}
	if _, err := os.Stat(filepath.Join(env.right, "bad.txt")); !os.IsNotExist(err) {
		t.Fatalf("failed copy should not leave final target, err=%v", err)
	}
	if parts := testPartFiles(t, env.right); len(parts) != 0 {
		t.Fatalf("failed copy left part files: %v", parts)
	}
	logs := batchLogs(t, env.store, "partial")
	if len(logs) != 2 {
		t.Fatalf("partial logs = %d", len(logs))
	}
	var badLog, goodLog store.OperationRecord
	for _, rec := range logs {
		meta := metaOf(t, rec)
		switch meta.ActionID {
		case "bad.txt":
			badLog = rec
			if rec.Result != string(StatusFailed) || !rec.Undoable || !meta.Partial || meta.Created != true {
				t.Fatalf("bad log = %+v meta=%+v", rec, meta)
			}
		case "good.txt":
			goodLog = rec
			if rec.Result != string(StatusSuccess) || !rec.Undoable || meta.Partial || !meta.ChecksumVerified {
				t.Fatalf("good log = %+v meta=%+v", rec, meta)
			}
		}
	}
	if badLog.ID == 0 || goodLog.ID == 0 {
		t.Fatalf("missing logs: bad=%d good=%d", badLog.ID, goodLog.ID)
	}
}

func TestApplyStopOnErrorSkipsRemaining(t *testing.T) {
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.left, "a-bad.txt"), "bad")
	writeFile(t, filepath.Join(env.left, "z-good.txt"), "good")
	wrap := &failingReadProvider{Provider: env.local, host: provider.LocalHostID, failSubstr: "a-bad.txt"}
	resolver := resolverFunc(func(id provider.HostID) (provider.FileProvider, error) {
		return wrap, nil
	})
	plan, _, err := CompareAndPlan(context.Background(), resolver,
		compare.Side{HostID: provider.LocalHostID, Path: env.left},
		compare.Side{HostID: provider.LocalHostID, Path: env.right},
		LeftToRight, compare.DefaultOptions(), PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	opts := env.opts("stop-on-error")
	opts.Concurrency = 1
	opts.StopOnError = true
	res, err := Apply(context.Background(), resolver, plan, opts)
	if err == nil {
		t.Fatal("expected failure error")
	}
	if res.Summary.Failed != 1 || res.Summary.Skipped != 1 || res.Summary.Success != 0 {
		t.Fatalf("stop-on-error summary = %+v", res.Summary)
	}
	if _, err := os.Stat(filepath.Join(env.right, "z-good.txt")); !os.IsNotExist(err) {
		t.Fatalf("stopped action should not execute, err=%v", err)
	}
}

func TestApplyChecksumRetrySuccessAndExhaustion(t *testing.T) {
	// Success after one internally retried checksum mismatch.
	{
		t.Setenv("HOME", t.TempDir())
		root := t.TempDir()
		leftRoot := filepath.Join(root, "left")
		if err := os.MkdirAll(filepath.Join(leftRoot, "sync"), 0o755); err != nil {
			t.Fatal(err)
		}
		payload := bytes.Repeat([]byte("checksum-payload-"), 256)
		if err := os.WriteFile(filepath.Join(leftRoot, "sync", "file.bin"), payload, 0o644); err != nil {
			t.Fatal(err)
		}
		fake := newFakeRemoteProvider(t, "remote-dest")
		fake.setCorruptRemaining(1)
		lp := local.New(nil)
		reg := provider.NewRegistry()
		reg.Register(lp)
		reg.Register(fake)
		resolver := compare.FromRegistry(reg)
		plan, _, err := CompareAndPlan(context.Background(), resolver,
			compare.Side{HostID: provider.LocalHostID, Path: leftRoot},
			compare.Side{HostID: fake.HostID(), Path: "/"},
			LeftToRight, compare.DefaultOptions(), PlanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		st, err := store.Open(filepath.Join(root, "ops.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		opts := Options{
			Recorder: st, BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"),
			RetryDelay: time.Millisecond, Concurrency: 1, BatchID: "checksum-ok",
		}
		res, err := Apply(context.Background(), resolver, plan, opts)
		if err != nil {
			t.Fatalf("apply after one corrupt commit: %v", err)
		}
		if res.Status != BatchCompleted || res.Actions[0].Status != StatusSuccess || !res.Actions[0].ChecksumVerified {
			t.Fatalf("result = %+v action=%+v", res, res.Actions[0])
		}
		if fake.commitCount() != 2 {
			t.Fatalf("commits = %d, want 2 (one corrupt, one good)", fake.commitCount())
		}
		got, err := os.ReadFile(fake.hostPath("/sync/file.bin"))
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("remote target mismatch: len=%d err=%v", len(got), err)
		}
		logs := batchLogs(t, st, "checksum-ok")
		if len(logs) != 1 || logs[0].Result != string(StatusSuccess) {
			t.Fatalf("checksum-ok logs = %+v", logs)
		}
		meta := metaOf(t, logs[0])
		if !meta.ChecksumVerified || meta.Partial || meta.Kind != "copy" || meta.Attempts != 1 {
			t.Fatalf("checksum-ok meta = %+v", meta)
		}
	}

	// Exhausted retries: every commit corrupt -> transfer retries MaxRetries
	// times then Apply reports failure, never silent success.
	{
		root := t.TempDir()
		leftRoot := filepath.Join(root, "left")
		if err := os.MkdirAll(filepath.Join(leftRoot, "sync"), 0o755); err != nil {
			t.Fatal(err)
		}
		payload := bytes.Repeat([]byte("checksum-payload-"), 256)
		if err := os.WriteFile(filepath.Join(leftRoot, "sync", "file.bin"), payload, 0o644); err != nil {
			t.Fatal(err)
		}
		fake := newFakeRemoteProvider(t, "remote-dest")
		fake.setCorruptRemaining(-1)
		lp := local.New(nil)
		reg := provider.NewRegistry()
		reg.Register(lp)
		reg.Register(fake)
		resolver := compare.FromRegistry(reg)
		plan, _, err := CompareAndPlan(context.Background(), resolver,
			compare.Side{HostID: provider.LocalHostID, Path: leftRoot},
			compare.Side{HostID: fake.HostID(), Path: "/"},
			LeftToRight, compare.DefaultOptions(), PlanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		st, err := store.Open(filepath.Join(root, "ops.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		opts := Options{
			Recorder: st, BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"),
			RetryDelay: time.Millisecond, Concurrency: 1, BatchID: "checksum-bad",
		}
		res, err := Apply(context.Background(), resolver, plan, opts)
		if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("exhausted apply err = %v, want checksum mismatch", err)
		}
		if res.Status != BatchFailed || res.Actions[0].Status != StatusFailed || res.Actions[0].ChecksumVerified {
			t.Fatalf("exhausted result = %+v action=%+v", res, res.Actions[0])
		}
		if fake.commitCount() != transfer.MaxRetries+1 {
			t.Fatalf("commits = %d, want %d", fake.commitCount(), transfer.MaxRetries+1)
		}
		if !res.Actions[0].Undoable || res.Actions[0].UndoState != "available" {
			t.Fatalf("failed action rollback metadata = %+v", res.Actions[0])
		}
		logs := batchLogs(t, st, "checksum-bad")
		if len(logs) != 1 || logs[0].Result != string(StatusFailed) || !logs[0].Undoable {
			t.Fatalf("checksum-bad logs = %+v", logs)
		}
		meta := metaOf(t, logs[0])
		if !meta.Partial || meta.Created != true || meta.BackupPath != "" {
			t.Fatalf("checksum-bad meta = %+v", meta)
		}
		if _, err := os.Stat(fake.hostPath("/sync/file.bin")); err != nil {
			t.Fatalf("corrupted target should still exist and be recorded as partial: %v", err)
		}
	}
}

func TestApplyPlanHashVerificationRetryAndExhaustion(t *testing.T) {
	setup := func(t *testing.T) (*hashLiarProvider, compare.Resolver, *Plan, *store.Store, string, *local.Provider, string) {
		t.Helper()
		root := t.TempDir()
		leftRoot := filepath.Join(root, "left")
		rightRoot := filepath.Join(root, "right")
		if err := os.MkdirAll(leftRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(rightRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(leftRoot, "doc.txt"), "new-content")
		writeFile(t, filepath.Join(rightRoot, "doc.txt"), "old-content")
		lp := local.New(nil)
		liar := &hashLiarProvider{Provider: lp, host: "right-liar", target: filepath.Join(rightRoot, "doc.txt")}
		resolver := resolverFunc(func(id provider.HostID) (provider.FileProvider, error) {
			switch id {
			case provider.LocalHostID:
				return lp, nil
			case liar.host:
				return liar, nil
			default:
				return nil, fmt.Errorf("unknown host %s", id)
			}
		})
		plan, _, err := CompareAndPlan(context.Background(), resolver,
			compare.Side{HostID: provider.LocalHostID, Path: leftRoot},
			compare.Side{HostID: liar.host, Path: rightRoot},
			LeftToRight, compare.DefaultOptions(), PlanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Actions) != 1 || plan.Actions[0].Kind != ActionCopy {
			t.Fatalf("plan = %+v", plan.Actions)
		}
		st, err := store.Open(filepath.Join(root, "ops.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.Close() })
		return liar, resolver, plan, st, root, lp, rightRoot
	}

	t.Run("verification mismatch retries then succeeds", func(t *testing.T) {
		liar, resolver, plan, st, root, _, rightRoot := setup(t)
		liar.resetCalls(2, 1) // validation call #1 ok; post-copy verify #2 lies; retry #3 ok
		opts := Options{
			Recorder: st, BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"),
			RetryDelay: time.Millisecond, Concurrency: 1, BatchID: "verify-retry",
		}
		res, err := Apply(context.Background(), resolver, plan, opts)
		if err != nil {
			t.Fatalf("apply retry after verify mismatch: %v", err)
		}
		if res.Actions[0].Status != StatusSuccess || !res.Actions[0].ChecksumVerified || res.Actions[0].Attempts != 2 {
			t.Fatalf("retry action = %+v", res.Actions[0])
		}
		if got := readFile(t, filepath.Join(rightRoot, "doc.txt")); got != "new-content" {
			t.Fatalf("target = %q", got)
		}
		logs := batchLogs(t, st, "verify-retry")
		if len(logs) != 1 || logs[0].Result != string(StatusSuccess) {
			t.Fatalf("retry logs = %+v", logs)
		}
		if meta := metaOf(t, logs[0]); meta.Attempts != 2 || !meta.ChecksumVerified {
			t.Fatalf("retry meta = %+v", meta)
		}
	})

	t.Run("verification mismatch exhausted reports failure", func(t *testing.T) {
		liar, resolver, plan, st, root, _, rightRoot := setup(t)
		liar.resetCalls(2, -1) // validation ok, every post-copy verify lies
		opts := Options{
			Recorder: st, BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"),
			RetryDelay: time.Millisecond, Concurrency: 1, BatchID: "verify-bad", VerifyRetries: 2,
		}
		res, err := Apply(context.Background(), resolver, plan, opts)
		if err == nil || !strings.Contains(err.Error(), "content hash verification failed") {
			t.Fatalf("verify exhausted err = %v", err)
		}
		if res.Actions[0].Status != StatusFailed || res.Actions[0].ChecksumVerified || res.Actions[0].Attempts != 3 {
			t.Fatalf("verify exhausted action = %+v", res.Actions[0])
		}
		if res.Actions[0].Backup == nil || readFile(t, res.Actions[0].Backup.BackupPath) != "old-content" {
			t.Fatalf("backup should preserve original target: %+v", res.Actions[0].Backup)
		}
		if got := readFile(t, filepath.Join(rightRoot, "doc.txt")); got != "new-content" {
			t.Fatalf("target content = %q", got)
		}
		logs := batchLogs(t, st, "verify-bad")
		if len(logs) != 1 || logs[0].Result != string(StatusFailed) || !logs[0].Undoable {
			t.Fatalf("verify bad logs = %+v", logs)
		}
		meta := metaOf(t, logs[0])
		if !meta.Partial || meta.Kind != "overwrite" || meta.BackupPath == "" {
			t.Fatalf("verify bad meta = %+v", meta)
		}
	})
}

func TestApplyCancelCleansPartialAndLogs(t *testing.T) {
	root := t.TempDir()
	rightRoot := filepath.Join(root, "right")
	if err := os.MkdirAll(rightRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("slow-cancel-data-"), 512)
	slow := newSlowSourceProvider("slow", "/slow/big.bin", data)
	lp := local.New(nil)
	resolver := resolverFunc(func(id provider.HostID) (provider.FileProvider, error) {
		switch id {
		case slow.HostID():
			return slow, nil
		case provider.LocalHostID:
			return lp, nil
		default:
			return nil, fmt.Errorf("unknown host %s", id)
		}
	})
	targetPath := filepath.Join(rightRoot, "big.bin")
	srcEntry := slow.entry
	plan := &Plan{
		Direction: LeftToRight,
		Left:      compare.Side{HostID: slow.HostID(), Path: "/slow"},
		Right:     compare.Side{HostID: provider.LocalHostID, Path: rightRoot},
		Actions: []Action{{
			ID: "big.bin", Kind: ActionCopy, RelPath: "big.bin",
			SourceHostID: slow.HostID(), SourcePath: "/slow/big.bin",
			TargetHostID: provider.LocalHostID, TargetPath: targetPath,
			Source: &Snapshot{Entry: &srcEntry},
		}},
	}
	st, err := store.Open(filepath.Join(root, "ops.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	opts := Options{
		Recorder: st, BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"),
		RetryDelay: time.Millisecond, Concurrency: 1, BatchID: "cancel-batch",
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		res *Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := Apply(ctx, resolver, plan, opts)
		done <- outcome{res, err}
	}()
	select {
	case <-slow.opened:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for copy read to start")
	}
	cancel()
	var out outcome
	select {
	case out = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for canceled apply to finish")
	}
	if out.err == nil || !errors.Is(out.err, context.Canceled) {
		t.Fatalf("canceled apply err = %v", out.err)
	}
	if out.res == nil || out.res.Status != BatchCanceled {
		t.Fatalf("canceled result = %+v", out.res)
	}
	act := out.res.Actions[0]
	if act.Status != StatusCanceled || !act.Undoable {
		t.Fatalf("canceled action = %+v", act)
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Fatalf("canceled copy created final target, err=%v", err)
	}
	if parts := testPartFiles(t, rightRoot); len(parts) != 0 {
		t.Fatalf("canceled copy left part files: %v", parts)
	}
	logs := batchLogs(t, st, "cancel-batch")
	if len(logs) != 1 || logs[0].Result != string(StatusCanceled) || !logs[0].Undoable {
		t.Fatalf("canceled logs = %+v", logs)
	}
	meta := metaOf(t, logs[0])
	if !meta.Partial || meta.Created != true || meta.Kind != "copy" {
		t.Fatalf("canceled meta = %+v", meta)
	}
}

func TestApplyRequiresRecorderAndDoesNotIgnoreLogErrors(t *testing.T) {
	env := newTestEnv(t)
	writeFile(t, filepath.Join(env.left, "f.txt"), "data")
	plan, _ := env.planLocal(t, compare.DefaultOptions(), PlanOptions{})

	opts := env.opts("no-recorder")
	opts.Recorder = nil
	if _, err := Apply(context.Background(), env.resolver, plan, opts); !errors.Is(err, ErrRecorderRequired) {
		t.Fatalf("nil recorder err = %v, want ErrRecorderRequired", err)
	}
	if _, err := os.Stat(filepath.Join(env.right, "f.txt")); !os.IsNotExist(err) {
		t.Fatalf("nil recorder must refuse before mutation, err=%v", err)
	}

	opts = env.opts("log-fail")
	opts.Recorder = failingRecorder{}
	res, err := Apply(context.Background(), env.resolver, plan, opts)
	if err == nil || !strings.Contains(err.Error(), "record operation") {
		t.Fatalf("log failure err = %v", err)
	}
	if res == nil || res.Actions[0].Status != StatusSuccess || res.Actions[0].OperationID != 0 ||
		res.Actions[0].LogError == "" {
		t.Fatalf("log failure result = %+v", res)
	}
	if got := readFile(t, filepath.Join(env.right, "f.txt")); got != "data" {
		t.Fatalf("copy should still have executed: %q", got)
	}
}

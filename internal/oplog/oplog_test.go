package oplog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
)

type remoteLocalProvider struct {
	*local.Provider
	id provider.HostID
}

func (p *remoteLocalProvider) HostID() provider.HostID { return p.id }

type testEnv struct {
	tmp       string
	trashDir  string
	dbPath    string
	store     *store.Store
	reg       *provider.Registry
	svc       *Service
	fops      *fileops.Manager
	backupDir string
}

func newTestEnv(t *testing.T, dbPath string) *testEnv {
	t.Helper()
	tmp := t.TempDir()
	if dbPath == "" {
		dbPath = filepath.Join(tmp, "sonar.db")
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	trashDir := filepath.Join(tmp, "trash")
	seq := 0
	reg := provider.NewRegistry()
	reg.Register(local.New(func(path string) (string, error) {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return "", err
		}
		seq++
		dst := filepath.Join(trashDir, filepath.Base(path)+"-"+time.Now().Format("150405.000000000")+"-"+string(rune('a'+seq%26)))
		return dst, os.Rename(path, dst)
	}))
	backupDir := filepath.Join(tmp, "backups")
	svc := New(Options{Store: st, Registry: reg, BackupDir: backupDir})
	fops := fileops.New(reg)
	fops.SetOperationRecorder(svc)
	return &testEnv{
		tmp: tmp, trashDir: trashDir, dbPath: dbPath, store: st, reg: reg,
		svc: svc, fops: fops, backupDir: backupDir,
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func listOps(t *testing.T, svc *Service, filter store.OperationFilter) []store.OperationRecord {
	t.Helper()
	if filter.Limit == 0 {
		filter.Limit = 50
	}
	recs, err := svc.List(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func findOp(t *testing.T, svc *Service, filter store.OperationFilter) store.OperationRecord {
	t.Helper()
	recs := listOps(t, svc, filter)
	if len(recs) == 0 {
		t.Fatalf("no operation matched %+v", filter)
	}
	return recs[0]
}

func TestFileOpsRollbackAndPersistence(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")

	// rename rollback
	src := filepath.Join(env.tmp, "a.txt")
	dst := filepath.Join(env.tmp, "b.txt")
	writeFile(t, src, "alpha")
	if err := env.fops.Rename(ctx, provider.LocalHostID, src, dst); err != nil {
		t.Fatal(err)
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "rename"})
	if !rec.Undoable || rec.UndoState != StateAvailable {
		t.Fatalf("rename record = %+v", rec)
	}
	res, err := env.svc.RollbackOperation(ctx, rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != RollbackStatusUndone || res.Undone != 1 {
		t.Fatalf("rollback result = %+v", res)
	}
	if readFile(t, src) != "alpha" {
		t.Fatal("rename rollback did not restore source content")
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dst should be absent after rollback: %v", err)
	}
	updated, ok, err := env.svc.Get(ctx, rec.ID)
	if err != nil || !ok || updated.UndoState != StateUndone {
		t.Fatalf("updated record = %+v ok=%v err=%v", updated, ok, err)
	}
	rbLog, ok, err := env.svc.Get(ctx, res.Items[0].RollbackLogID)
	if err != nil || !ok || rbLog.Action != ActionRollback || rbLog.UndoOf != rec.ID {
		t.Fatalf("rollback log = %+v ok=%v err=%v", rbLog, ok, err)
	}
	if _, err := env.svc.RollbackOperation(ctx, rec.ID); !errors.Is(err, ErrAlreadyUndone) {
		t.Fatalf("second rollback err = %v, want ErrAlreadyUndone", err)
	}

	// move rollback
	moveSrc := filepath.Join(env.tmp, "move-me.txt")
	moveDir := filepath.Join(env.tmp, "moved")
	writeFile(t, moveSrc, "move-content")
	if err := os.MkdirAll(moveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	moveDst, err := env.fops.Move(ctx, provider.LocalHostID, moveSrc, moveDir)
	if err != nil {
		t.Fatal(err)
	}
	moveRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "move"})
	if _, err := env.svc.RollbackOperation(ctx, moveRec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, moveSrc) != "move-content" {
		t.Fatal("move rollback did not restore source")
	}
	if _, err := os.Stat(moveDst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("move destination still exists: %v", err)
	}

	// copy rollback
	copySrc := filepath.Join(env.tmp, "copy-src.txt")
	copyDst := filepath.Join(env.tmp, "copy-dst.txt")
	writeFile(t, copySrc, "copy-content")
	if err := env.fops.Copy(ctx, provider.LocalHostID, copySrc, copyDst); err != nil {
		t.Fatal(err)
	}
	copyRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "copy"})
	if _, err := env.svc.RollbackOperation(ctx, copyRec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyDst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("copied dst still exists: %v", err)
	}
	if readFile(t, copySrc) != "copy-content" {
		t.Fatal("copy rollback modified source")
	}

	// trash rollback restores original and clears trash record
	trashSrc := filepath.Join(env.tmp, "trash-me.txt")
	writeFile(t, trashSrc, "trash-content")
	if err := env.fops.Trash(ctx, provider.LocalHostID, trashSrc); err != nil {
		t.Fatal(err)
	}
	trashRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "trash"})
	if !trashRec.Undoable {
		t.Fatalf("trash record should be undoable: %+v", trashRec)
	}
	if _, err := env.svc.RollbackOperation(ctx, trashRec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, trashSrc) != "trash-content" {
		t.Fatal("trash rollback did not restore original content")
	}
	trashRows, err := env.store.ListTrashRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(trashRows) != 0 {
		t.Fatalf("trash records not cleared: %+v", trashRows)
	}

	// persistence across restart: create a move, close store, reopen and rollback.
	persistSrc := filepath.Join(env.tmp, "persist-src.txt")
	persistDir := filepath.Join(env.tmp, "persist-dir")
	writeFile(t, persistSrc, "persist")
	if err := os.MkdirAll(persistDir, 0o755); err != nil {
		t.Fatal(err)
	}
	persistDst, err := env.fops.Move(ctx, provider.LocalHostID, persistSrc, persistDir)
	if err != nil {
		t.Fatal(err)
	}
	persistRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "move"})
	if err := env.store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(env.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	svc2 := New(Options{Store: reopened, Registry: env.reg, BackupDir: env.backupDir})
	got, ok, err := svc2.Get(ctx, persistRec.ID)
	if err != nil || !ok || got.Action != "move" {
		t.Fatalf("reopened op = %+v ok=%v err=%v", got, ok, err)
	}
	if _, err := svc2.RollbackOperation(ctx, persistRec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, persistSrc) != "persist" {
		t.Fatal("persisted move rollback did not restore source")
	}
	if _, err := os.Stat(persistDst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("persisted move dst still exists: %v", err)
	}
}

func TestOverwriteAndBatchRollbackPartialFailure(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")

	srcDir := filepath.Join(env.tmp, "src")
	dstDir := filepath.Join(env.tmp, "dst")
	src := filepath.Join(srcDir, "report.txt")
	dst := filepath.Join(dstDir, "report.txt")
	writeFile(t, src, "new-content")
	writeFile(t, dst, "old-content")
	moved, err := env.fops.BatchMove(ctx, provider.LocalHostID, []fileops.MovePair{{Src: src, Dst: dst, Overwrite: true}}, "Move report")
	if err != nil || moved != 1 {
		t.Fatalf("BatchMove moved=%d err=%v", moved, err)
	}
	if readFile(t, dst) != "new-content" {
		t.Fatal("overwrite did not replace destination")
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "overwrite"})
	if !rec.Undoable || rec.BatchID == "" {
		t.Fatalf("overwrite record = %+v", rec)
	}
	res, err := env.svc.RollbackBatch(ctx, rec.BatchID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != RollbackStatusUndone {
		t.Fatalf("batch overwrite rollback = %+v", res)
	}
	if readFile(t, src) != "new-content" {
		t.Fatal("overwrite rollback did not restore moved source")
	}
	if readFile(t, dst) != "old-content" {
		t.Fatal("overwrite rollback did not restore original destination")
	}

	// Copy overwrite rollback restores old destination and leaves source intact.
	cSrc := filepath.Join(env.tmp, "copy-new.txt")
	cDst := filepath.Join(env.tmp, "copy-old.txt")
	writeFile(t, cSrc, "newer")
	writeFile(t, cDst, "existing")
	if err := env.fops.Copy(ctx, provider.LocalHostID, cSrc, cDst); err != nil {
		t.Fatal(err)
	}
	if readFile(t, cDst) != "newer" {
		t.Fatal("copy overwrite failed")
	}
	copyRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "overwrite"})
	if _, err := env.svc.RollbackOperation(ctx, copyRec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, cDst) != "existing" {
		t.Fatal("copy overwrite rollback did not restore old destination")
	}
	if readFile(t, cSrc) != "newer" {
		t.Fatal("copy overwrite rollback touched source")
	}

	// Batch move partial failure: sabotage one original path, verify other item
	// rolls back and the remaining item is reported, then retry after fixing.
	src1 := filepath.Join(env.tmp, "batch-src-1.txt")
	src2 := filepath.Join(env.tmp, "batch-src-2.txt")
	dst1 := filepath.Join(env.tmp, "batch-dst-1.txt")
	dst2 := filepath.Join(env.tmp, "batch-dst-2.txt")
	writeFile(t, src1, "one")
	writeFile(t, src2, "two")
	if _, err := env.fops.BatchMove(ctx, provider.LocalHostID, []fileops.MovePair{
		{Src: src1, Dst: dst1},
		{Src: src2, Dst: dst2},
	}, "Move two"); err != nil {
		t.Fatal(err)
	}
	moveRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "move"})
	if moveRec.BatchID == "" {
		t.Fatalf("batch move record missing batch id: %+v", moveRec)
	}
	// Sabotage src1 so rolling back dst1 -> src1 fails with conflict.
	writeFile(t, src1, "blocker")
	res, err = env.svc.RollbackBatch(ctx, moveRec.BatchID)
	if !errors.Is(err, ErrRollbackIncomplete) || res.Status != RollbackStatusPartial {
		t.Fatalf("partial rollback status=%s err=%v result=%+v", res.Status, err, res)
	}
	if len(res.Remaining) == 0 || res.Remaining[0].Path != dst1 || !strings.Contains(res.Remaining[0].Reason, src1) {
		t.Fatalf("expected remaining item for %s (conflict at %s), got %+v", dst1, src1, res.Remaining)
	}
	// Other item rolled back.
	if readFile(t, src2) != "two" {
		t.Fatal("unaffected batch item was not rolled back")
	}
	if _, err := os.Stat(dst2); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unaffected batch destination still exists: %v", err)
	}
	// Failed item is marked rollback_failed and its new content remains intact.
	failedOp := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "move", BatchID: moveRec.BatchID})
	// findOp is newest-first; verify at least one record is rollback_failed.
	failedFound := failedOp.UndoState == StateRollbackFailed
	for _, r := range listOps(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, BatchID: moveRec.BatchID}) {
		if r.UndoState == StateRollbackFailed {
			failedFound = true
		}
	}
	if !failedFound {
		t.Fatal("failed batch item was not marked rollback_failed")
	}
	if readFile(t, dst1) != "one" {
		t.Fatal("failed item destination should remain until conflict cleared")
	}
	// Remove blocker and retry batch rollback; only the remaining item should be undone.
	if err := os.Remove(src1); err != nil {
		t.Fatal(err)
	}
	res, err = env.svc.RollbackBatch(ctx, moveRec.BatchID)
	if err != nil {
		t.Fatalf("retry rollback: %v result=%+v", err, res)
	}
	if readFile(t, src1) != "one" {
		t.Fatal("retried batch rollback did not restore remaining item")
	}
	if _, err := os.Stat(dst1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retried batch rollback left destination: %v", err)
	}
}

func TestIrreversibleOperationsAreNotFalselyUndone(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")
	const remoteID provider.HostID = "remote-test"
	remote := &remoteLocalProvider{Provider: local.New(nil), id: remoteID}
	env.reg.Register(remote)

	src := filepath.Join(env.tmp, "remote-src.txt")
	dst := filepath.Join(env.tmp, "remote-dst.txt")
	writeFile(t, src, "new")
	writeFile(t, dst, "old")
	if err := env.fops.Copy(ctx, remoteID, src, dst); err != nil {
		t.Fatal(err)
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "overwrite"})
	if rec.Undoable || rec.UndoState != StateUnreversible || rec.Reason == "" {
		t.Fatalf("remote overwrite should be explicitly non-undoable: %+v", rec)
	}
	res, err := env.svc.RollbackOperation(ctx, rec.ID)
	if !errors.Is(err, ErrNotUndoable) || res.Status != RollbackStatusUnreversible {
		t.Fatalf("remote overwrite rollback res=%+v err=%v", res, err)
	}
	if readFile(t, dst) != "new" {
		t.Fatal("unreversible rollback must not modify destination")
	}
	if readFile(t, src) != "new" {
		t.Fatal("unreversible rollback must not modify source")
	}
	after, ok, err := env.svc.Get(ctx, rec.ID)
	if err != nil || !ok || after.UndoState != StateUnreversible {
		t.Fatalf("unreversible state changed: %+v ok=%v err=%v", after, ok, err)
	}

	// Remote permanent delete cannot be snapshotted and must not pretend to undo.
	delPath := filepath.Join(env.tmp, "remote-delete.txt")
	writeFile(t, delPath, "bye")
	if err := env.fops.DeletePermanent(ctx, remoteID, delPath); err != nil {
		t.Fatal(err)
	}
	delRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: fileops.OperationActionDeletePermanent})
	if delRec.Undoable || delRec.UndoState != StateUnreversible || !strings.Contains(delRec.Reason, "no recoverable snapshot") {
		t.Fatalf("remote permanent delete record = %+v", delRec)
	}
	res, err = env.svc.RollbackOperation(ctx, delRec.ID)
	if !errors.Is(err, ErrNotUndoable) || res.Status != RollbackStatusUnreversible {
		t.Fatalf("remote delete rollback res=%+v err=%v", res, err)
	}
	if _, err := os.Stat(delPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file unexpectedly reappeared: %v", err)
	}
}

func waitTask(t *testing.T, mgr *transfer.Manager, id string, done <-chan transfer.TaskView) transfer.TaskView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	select {
	case tv := <-done:
		return tv
	case <-ctx.Done():
		cur, _ := mgr.Get(id)
		t.Fatalf("transfer %s did not finish: %+v", id, cur)
		return transfer.TaskView{}
	}
}

func TestTransferRollbackOverwriteAndPartialFailure(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")
	mgr := transfer.NewManager(env.reg, env.store, transfer.Options{CacheDir: filepath.Join(env.tmp, "cache")})
	mgr.SetOperationRecorder(env.svc)
	defer mgr.Close()

	src1 := filepath.Join(env.tmp, "t-src-1.txt")
	src2 := filepath.Join(env.tmp, "t-src-2.txt")
	destDir := filepath.Join(env.tmp, "t-dest")
	writeFile(t, src1, "transfer-one")
	writeFile(t, src2, "transfer-two")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	done := make(chan transfer.TaskView, 1)
	tv, err := mgr.Enqueue(transfer.EnqueueRequest{
		SourceHostID:   provider.LocalHostID,
		DestHostID:     provider.LocalHostID,
		SourcePaths:    []string{src1, src2},
		DestDir:        destDir,
		ConflictPolicy: transfer.ConflictOverwrite,
		DisplayName:    "Rollback transfer",
		OnComplete:     func(v transfer.TaskView) { done <- v },
	})
	if err != nil {
		t.Fatal(err)
	}
	tv = waitTask(t, mgr, tv.ID, done)
	if tv.Status != transfer.StatusCompleted {
		t.Fatalf("transfer status = %s err=%s", tv.Status, tv.ErrorMsg)
	}
	dst1 := filepath.Join(destDir, "t-src-1.txt")
	dst2 := filepath.Join(destDir, "t-src-2.txt")
	if readFile(t, dst1) != "transfer-one" || readFile(t, dst2) != "transfer-two" {
		t.Fatal("transfer destinations missing content")
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceTransfer, Action: ActionTransfer, BatchID: tv.ID})
	if !rec.Undoable || rec.UndoState != StateAvailable {
		t.Fatalf("transfer record = %+v", rec)
	}
	if _, err := env.svc.RollbackOperation(ctx, rec.ID); err != nil {
		t.Fatalf("transfer rollback: %v", err)
	}
	if _, err := os.Stat(dst1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("transfer dst1 not removed: %v", err)
	}
	if _, err := os.Stat(dst2); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("transfer dst2 not removed: %v", err)
	}
	if readFile(t, src1) != "transfer-one" || readFile(t, src2) != "transfer-two" {
		t.Fatal("transfer rollback changed sources")
	}

	// Transfer overwrite restores the pre-existing destination content.
	owSrc := filepath.Join(env.tmp, "ow-src.txt")
	owDst := filepath.Join(destDir, "ow-src.txt")
	writeFile(t, owSrc, "new-transfer-content")
	writeFile(t, owDst, "old-destination-content")
	done2 := make(chan transfer.TaskView, 1)
	tv2, err := mgr.Enqueue(transfer.EnqueueRequest{
		SourceHostID:   provider.LocalHostID,
		DestHostID:     provider.LocalHostID,
		SourcePaths:    []string{owSrc},
		DestDir:        destDir,
		ConflictPolicy: transfer.ConflictOverwrite,
		DisplayName:    "Overwrite transfer",
		OnComplete:     func(v transfer.TaskView) { done2 <- v },
	})
	if err != nil {
		t.Fatal(err)
	}
	tv2 = waitTask(t, mgr, tv2.ID, done2)
	if tv2.Status != transfer.StatusCompleted {
		t.Fatalf("overwrite transfer status=%s err=%s", tv2.Status, tv2.ErrorMsg)
	}
	if readFile(t, owDst) != "new-transfer-content" {
		t.Fatal("overwrite transfer did not replace destination")
	}
	owRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceTransfer, Action: ActionTransfer, BatchID: tv2.ID})
	if !owRec.Undoable {
		t.Fatalf("overwrite transfer should be undoable via backup: %+v", owRec)
	}
	if _, err := env.svc.RollbackOperation(ctx, owRec.ID); err != nil {
		t.Fatalf("overwrite transfer rollback: %v", err)
	}
	if readFile(t, owDst) != "old-destination-content" {
		t.Fatal("overwrite transfer rollback did not restore old destination")
	}
	if readFile(t, owSrc) != "new-transfer-content" {
		t.Fatal("overwrite transfer rollback changed source")
	}

	// Partial failure: modify one destination after transfer; rollback removes the
	// other file, reports the modified file as remaining, and can be retried.
	pSrc1 := filepath.Join(env.tmp, "p-src-1.txt")
	pSrc2 := filepath.Join(env.tmp, "p-src-2.txt")
	pDest := filepath.Join(env.tmp, "p-dest")
	writeFile(t, pSrc1, "part-one")
	writeFile(t, pSrc2, "part-two")
	if err := os.MkdirAll(pDest, 0o755); err != nil {
		t.Fatal(err)
	}
	done3 := make(chan transfer.TaskView, 1)
	tv3, err := mgr.Enqueue(transfer.EnqueueRequest{
		SourceHostID:   provider.LocalHostID,
		DestHostID:     provider.LocalHostID,
		SourcePaths:    []string{pSrc1, pSrc2},
		DestDir:        pDest,
		ConflictPolicy: transfer.ConflictOverwrite,
		DisplayName:    "Partial transfer",
		OnComplete:     func(v transfer.TaskView) { done3 <- v },
	})
	if err != nil {
		t.Fatal(err)
	}
	tv3 = waitTask(t, mgr, tv3.ID, done3)
	if tv3.Status != transfer.StatusCompleted {
		t.Fatalf("partial transfer status=%s err=%s", tv3.Status, tv3.ErrorMsg)
	}
	pDst1 := filepath.Join(pDest, "p-src-1.txt")
	pDst2 := filepath.Join(pDest, "p-src-2.txt")
	writeFile(t, pDst1, "modified-after-transfer")
	pRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceTransfer, Action: ActionTransfer, BatchID: tv3.ID})
	res, err := env.svc.RollbackOperation(ctx, pRec.ID)
	if !errors.Is(err, ErrRollbackIncomplete) || res.Status != RollbackStatusPartial {
		t.Fatalf("partial transfer rollback status=%s err=%v res=%+v", res.Status, err, res)
	}
	if len(res.Remaining) != 1 || res.Remaining[0].Path != pDst1 {
		t.Fatalf("expected modified transfer file remaining, got %+v", res.Remaining)
	}
	// The untouched sibling was rolled back.
	if _, err := os.Stat(pDst2); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("sibling destination should be removed: %v", err)
	}
	if readFile(t, pDst1) != "modified-after-transfer" {
		t.Fatal("modified destination must not be deleted")
	}
	after, ok, err := env.svc.Get(ctx, pRec.ID)
	if err != nil || !ok || after.UndoState != StateRollbackFailed {
		t.Fatalf("failed transfer rollback state = %+v ok=%v err=%v", after, ok, err)
	}
	// Restore expected content (same size as transferred) and retry; only the
	// remaining item should be retried.
	writeFile(t, pDst1, "part-one")
	res, err = env.svc.RollbackOperation(ctx, pRec.ID)
	if err != nil {
		t.Fatalf("retry transfer rollback: %v result=%+v", err, res)
	}
	if res.Status != RollbackStatusUndone {
		t.Fatalf("retry transfer result = %+v", res)
	}
	if _, err := os.Stat(pDst1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retry transfer rollback left file: %v", err)
	}
}

func TestRetentionPruneRemovesRecordsAndBackups(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")
	src := filepath.Join(env.tmp, "prune-src.txt")
	dst := filepath.Join(env.tmp, "prune-dst.txt")
	writeFile(t, src, "new")
	writeFile(t, dst, "old")
	if err := env.fops.Copy(ctx, provider.LocalHostID, src, dst); err != nil {
		t.Fatal(err)
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: "overwrite"})
	meta := parseRecordMeta(rec.MetaJSON)
	if meta.BackupPath == "" {
		t.Fatalf("expected backup path in meta: %s", rec.MetaJSON)
	}
	bp, err := env.svc.backupPath(meta.BackupPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(bp); err != nil {
		t.Fatalf("backup missing before prune: %v", err)
	}
	pr, err := env.svc.PruneBefore(ctx, time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if pr.RemovedRecords == 0 || pr.RemovedBackups == 0 {
		t.Fatalf("prune result = %+v", pr)
	}
	if _, ok, err := env.svc.Get(ctx, rec.ID); err != nil || ok {
		t.Fatalf("record should be pruned, ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(bp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backup should be pruned: %v", err)
	}
}

func TestLocalPermanentDeleteAndCreateFileRollback(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")

	perm := filepath.Join(env.tmp, "perm.txt")
	writeFile(t, perm, "keep-me")
	if err := env.fops.DeletePermanent(ctx, provider.LocalHostID, perm); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(perm); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("permanent delete left file: %v", err)
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: fileops.OperationActionDeletePermanent})
	if !rec.Undoable {
		t.Fatalf("local permanent delete should snapshot for rollback: %+v", rec)
	}
	if _, err := env.svc.RollbackOperation(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, perm) != "keep-me" {
		t.Fatal("permanent delete rollback did not restore content")
	}

	created := filepath.Join(env.tmp, "created.txt")
	if err := env.fops.CreateFile(ctx, provider.LocalHostID, created); err != nil {
		t.Fatal(err)
	}
	createRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: fileops.OperationActionCreateFile})
	if _, err := env.svc.RollbackOperation(ctx, createRec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(created); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("create_file rollback left file: %v", err)
	}

	// CreateFile over an existing file snapshots and restores original content.
	existing := filepath.Join(env.tmp, "existing.txt")
	writeFile(t, existing, "original")
	if err := env.fops.CreateFile(ctx, provider.LocalHostID, existing); err != nil {
		t.Fatal(err)
	}
	if readFile(t, existing) != "" {
		t.Fatal("CreateFile should truncate existing file")
	}
	owRec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: fileops.OperationActionOverwrite})
	if _, err := env.svc.RollbackOperation(ctx, owRec.ID); err != nil {
		t.Fatal(err)
	}
	if readFile(t, existing) != "original" {
		t.Fatal("CreateFile overwrite rollback did not restore original content")
	}
}

func TestAsyncJobOverwriteRollback(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t, "")
	src := filepath.Join(env.tmp, "job-src.txt")
	dst := filepath.Join(env.tmp, "job-dst.txt")
	writeFile(t, src, "job-new")
	writeFile(t, dst, "job-old")
	id, err := env.fops.StartBatchMove(provider.LocalHostID, []fileops.MovePair{{Src: src, Dst: dst, Overwrite: true}}, "Job move")
	if err != nil {
		t.Fatal(err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	jv, err := env.fops.WaitJob(waitCtx, id)
	if err != nil || jv.Status != fileops.JobCompleted {
		t.Fatalf("job = %+v err=%v", jv, err)
	}
	if readFile(t, dst) != "job-new" {
		t.Fatal("job move did not replace destination")
	}
	rec := findOp(t, env.svc, store.OperationFilter{Source: store.OperationSourceFileops, Action: fileops.OperationActionOverwrite})
	if rec.BatchID == "" || !rec.Undoable {
		t.Fatalf("async overwrite op = %+v", rec)
	}
	res, err := env.svc.RollbackBatch(ctx, rec.BatchID)
	if err != nil || res.Status != RollbackStatusUndone {
		t.Fatalf("async overwrite rollback res=%+v err=%v", res, err)
	}
	if readFile(t, src) != "job-new" {
		t.Fatal("async overwrite rollback did not restore source")
	}
	if readFile(t, dst) != "job-old" {
		t.Fatal("async overwrite rollback did not restore old destination")
	}
}

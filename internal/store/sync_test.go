package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestSyncStoreRetentionScopeReadsAndDelete(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UnixMilli()
	cfg := SyncConfigRecord{
		ID: "cfg1", SourcePath: "/source", TargetHostID: "t1", TargetHostName: "Target",
		TargetKind: "daemon", TargetPath: "/target", TargetDisplayPath: "/target",
		Mode: "realtime", DailyTime: "02:00", Enabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.UpsertSyncConfig(ctx, cfg, false); err != nil {
		t.Fatal(err)
	}
	// An old record outside the 30-day TTL is pruned immediately on insert.
	old := SyncHistoryRecord{
		ConfigID: "cfg1", SourcePath: "/source/old.txt", RelPath: "old.txt", FileName: "old.txt",
		TargetHostID: "t1", TargetHostName: "Target", TargetDisplayPath: "/target",
		Status: SyncStatusSuccess, CompletedAt: now - int64((31 * 24 * time.Hour).Milliseconds()),
	}
	state := SyncFileStateRecord{ConfigID: "cfg1", RelPath: "old.txt", SourcePath: "/source/old.txt", LastAttemptAt: now, LastSuccessAt: now}
	if err := st.RecordSyncSuccess(ctx, state, old); err != nil {
		t.Fatal(err)
	}
	if rows, err := st.ListSyncHistory(ctx, "cfg1", "", false, 100); err != nil || len(rows) != 0 {
		t.Fatalf("expected expired history row pruned, rows=%+v err=%v", rows, err)
	}

	// Failure incident semantics: first failure unread; read clears; repeated failure keeps read;
	// success ends incident; a later failure becomes unread again.
	failState := SyncFileStateRecord{ConfigID: "cfg1", RelPath: "sub/a.txt", SourcePath: "/source/sub/a.txt", LastAttemptAt: now}
	hist := SyncHistoryRecord{ConfigID: "cfg1", SourcePath: "/source/sub/a.txt", RelPath: "sub/a.txt", FileName: "a.txt", TargetHostName: "Target", TargetDisplayPath: "/target", Status: SyncStatusFailed, Error: "disk error"}
	unread, err := st.RecordSyncFailure(ctx, failState, hist)
	if err != nil || !unread {
		t.Fatalf("first failure should be unread: unread=%v err=%v", unread, err)
	}
	affected, err := st.MarkSyncReadByPath(ctx, "/source/sub", true)
	if err != nil || len(affected) != 1 {
		t.Fatalf("path read affected=%+v err=%v", affected, err)
	}
	unread, err = st.RecordSyncFailure(ctx, failState, hist)
	if err != nil || unread {
		t.Fatalf("same incident retry failure must remain read: unread=%v err=%v", unread, err)
	}
	successState := SyncFileStateRecord{ConfigID: "cfg1", RelPath: "sub/a.txt", SourcePath: "/source/sub/a.txt", LastAttemptAt: now + 1, LastSuccessAt: now + 1}
	okHist := SyncHistoryRecord{ConfigID: "cfg1", SourcePath: "/source/sub/a.txt", RelPath: "sub/a.txt", FileName: "a.txt", TargetHostName: "Target", TargetDisplayPath: "/target"}
	if err := st.RecordSyncSuccess(ctx, successState, okHist); err != nil {
		t.Fatal(err)
	}
	stA, ok, err := st.GetSyncState(ctx, "cfg1", "sub/a.txt")
	if err != nil || !ok || stA.FailureEvent || stA.LastStatus != SyncStatusSuccess {
		t.Fatalf("unexpected state after success: %+v ok=%v err=%v", stA, ok, err)
	}
	failState.LastAttemptAt = now + 2
	unread, err = st.RecordSyncFailure(ctx, failState, hist)
	if err != nil || !unread {
		t.Fatalf("failure after success should start a new unread incident: unread=%v err=%v", unread, err)
	}
	if affected, err := st.MarkSyncReadByConfig(ctx, "cfg1"); err != nil || len(affected) != 1 {
		t.Fatalf("config read affected=%+v err=%v", affected, err)
	}

	// Cap at 5000 history rows per config.
	base := time.Now().UnixMilli()
	for i := 0; i < SyncHistoryMax+5; i++ {
		h := SyncHistoryRecord{
			ConfigID: "cfg1", SourcePath: "/source/sub/a.txt", RelPath: "sub/a.txt",
			FileName: fmt.Sprintf("f%d.txt", i), TargetHostName: "Target", TargetDisplayPath: "/target",
			CompletedAt: base + int64(i),
		}
		state := SyncFileStateRecord{ConfigID: "cfg1", RelPath: "sub/a.txt", SourcePath: "/source/sub/a.txt", LastAttemptAt: base + int64(i), LastSuccessAt: base + int64(i)}
		if err := st.RecordSyncSuccess(ctx, state, h); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := st.ListSyncHistory(ctx, "cfg1", "", false, SyncHistoryMax+10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != SyncHistoryMax {
		t.Fatalf("expected history capped at %d, got %d", SyncHistoryMax, len(rows))
	}
	if rows[0].FileName != fmt.Sprintf("f%d.txt", SyncHistoryMax+4) {
		t.Fatalf("expected newest row first, got %q", rows[0].FileName)
	}

	// Upsert with resetData clears states and history but keeps config.
	if err := st.UpsertSyncConfig(ctx, cfg, true); err != nil {
		t.Fatal(err)
	}
	if rows, _ := st.ListSyncHistory(ctx, "cfg1", "", false, 100); len(rows) != 0 {
		t.Fatalf("resetData should clear history, got %d", len(rows))
	}
	if states, _ := st.ListSyncStates(ctx, "cfg1"); len(states) != 0 {
		t.Fatalf("resetData should clear states, got %d", len(states))
	}
	// Delete removes everything for the config.
	_ = st.RecordSyncSuccess(ctx, successState, okHist)
	if err := st.DeleteSyncConfig(ctx, "cfg1"); err != nil {
		t.Fatal(err)
	}
	if cfgs, _ := st.ListSyncConfigs(ctx); len(cfgs) != 0 {
		t.Fatalf("config should be deleted, got %+v", cfgs)
	}
	if rows, _ := st.ListSyncHistory(ctx, "cfg1", "", false, 100); len(rows) != 0 {
		t.Fatalf("history should be deleted")
	}
}

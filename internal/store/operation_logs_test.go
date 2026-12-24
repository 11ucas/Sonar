package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "operations.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestOperationInsertListRoundTripAndOrdering(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	base := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	sources := []string{
		OperationSourceExec,
		OperationSourceMCP,
		OperationSourceTransfer,
		OperationSourceFileops,
		OperationSourceSync,
		OperationSourceFileops,
	}
	ids := make([]int64, 0, len(sources))
	for i, src := range sources {
		id, err := st.InsertOperation(ctx, OperationRecord{
			Timestamp:     base.Add(time.Duration(i) * time.Second),
			Source:        src,
			HostID:        "local",
			Path:          fmt.Sprintf("/Users/me/Docs/file-%d.txt", i),
			Action:        "move",
			ParamsSummary: fmt.Sprintf("from=/a/%d to=/b/%d", i, i),
			Result:        "success",
			Reason:        "ok",
			RiskLevel:     "L1",
			ClientName:    "claude-code",
			DurationMs:    int64(i),
			BatchID:       "batch-1",
			Undoable:      i%2 == 0,
			UndoOf:        int64(100 + i),
			UndoState:     "available",
			MetaJSON:      `{"bytes":42}`,
		})
		if err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
		if id == 0 {
			t.Fatal("insert returned zero id")
		}
		ids = append(ids, id)
	}

	all, err := st.ListOperations(ctx, OperationFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(sources) {
		t.Fatalf("rows = %d, want %d", len(all), len(sources))
	}
	for i := 1; i < len(all); i++ {
		if !all[i-1].Timestamp.After(all[i].Timestamp) {
			t.Fatalf("not newest-first at %d: %v then %v", i, all[i-1].Timestamp, all[i].Timestamp)
		}
	}
	newest := all[0]
	if newest.Source != OperationSourceFileops || newest.Path != "/Users/me/Docs/file-5.txt" ||
		newest.Action != "move" || newest.ParamsSummary != "from=/a/5 to=/b/5" ||
		newest.Result != "success" || newest.Reason != "ok" || newest.RiskLevel != "L1" ||
		newest.ClientName != "claude-code" || newest.DurationMs != 5 || newest.BatchID != "batch-1" ||
		newest.Undoable || newest.UndoOf != 105 || newest.UndoState != "available" ||
		newest.MetaJSON != `{"bytes":42}` || newest.ID != ids[5] {
		t.Fatalf("roundtrip mismatch: %+v", newest)
	}
	if !newest.Timestamp.Equal(base.Add(5 * time.Second)) {
		t.Fatalf("timestamp = %v", newest.Timestamp)
	}

	got, ok, err := st.GetOperation(ctx, ids[1])
	if err != nil || !ok || got.Source != OperationSourceMCP || got.Undoable {
		t.Fatalf("GetOperation = %+v, ok=%v, err=%v", got, ok, err)
	}
	if _, ok, err := st.GetOperation(ctx, 999999); err != nil || ok {
		t.Fatalf("missing GetOperation ok=%v err=%v", ok, err)
	}
	if _, ok, err := st.GetOperation(ctx, 0); err != nil || ok {
		t.Fatalf("zero id GetOperation ok=%v err=%v", ok, err)
	}
}

func TestOperationInsertDefaultsAndValidation(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	id, err := st.InsertOperation(ctx, OperationRecord{Source: " MCP ", Action: " sonar_search "})
	if err != nil || id == 0 {
		t.Fatalf("insert = %d, %v", id, err)
	}
	rec, ok, err := st.GetOperation(ctx, id)
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if rec.Timestamp.IsZero() || rec.Source != OperationSourceMCP || rec.Action != "sonar_search" ||
		rec.RiskLevel != "L0" || rec.MetaJSON != "{}" || rec.Undoable || rec.UndoOf != 0 {
		t.Fatalf("defaults not applied: %+v", rec)
	}

	for _, bad := range []string{"", "unknown", "desktop"} {
		if _, err := st.InsertOperation(ctx, OperationRecord{Source: bad, Action: "x"}); !errors.Is(err, ErrInvalidOperationSource) {
			t.Errorf("source %q err = %v, want ErrInvalidOperationSource", bad, err)
		}
	}
	if _, err := st.InsertOperation(ctx, OperationRecord{Source: OperationSourceExec, Action: "  "}); !errors.Is(err, ErrInvalidOperationAction) {
		t.Errorf("empty action err = %v, want ErrInvalidOperationAction", err)
	}
	var nilStore *Store
	if id, err := nilStore.InsertOperation(ctx, OperationRecord{Source: OperationSourceExec, Action: "x"}); err != nil || id != 0 {
		t.Fatalf("nil store insert = %d, %v", id, err)
	}
	if recs, err := nilStore.ListOperations(ctx, OperationFilter{}); err != nil || recs != nil {
		t.Fatalf("nil store list = %+v, %v", recs, err)
	}
	if err := nilStore.PruneOperations(ctx, 0); err != nil {
		t.Fatalf("nil store prune: %v", err)
	}
}

func TestOperationFiltersPaginationAndBatch(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	base := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	seed := []OperationRecord{
		{Timestamp: base, Source: OperationSourceExec, HostID: "local", Path: "/tmp/a", Action: "exec", Result: "success", BatchID: "b1"},
		{Timestamp: base.Add(time.Second), Source: OperationSourceExec, HostID: "ssh-prod", Path: "/srv/data_100%", Action: "exec", Result: "denied", BatchID: ""},
		{Timestamp: base.Add(2 * time.Second), Source: OperationSourceMCP, HostID: "local", Path: "/Users/me/Docs/a.md", Action: "read_file", Result: "allowed", BatchID: "b1"},
		{Timestamp: base.Add(3 * time.Second), Source: OperationSourceTransfer, HostID: "ssh-prod", Path: "/srv/app/x", Action: "copy", Result: "success", BatchID: "b2"},
		{Timestamp: base.Add(4 * time.Second), Source: OperationSourceFileops, HostID: "local", Path: "/Users/me/Docs/a.md", Action: "trash", Result: "success", BatchID: "b2"},
		{Timestamp: base.Add(5 * time.Second), Source: OperationSourceSync, HostID: "local", Path: "/Users/me/Backup/a.md", Action: "sync", Result: "failed", BatchID: ""},
	}
	for i := range seed {
		if _, err := st.InsertOperation(ctx, seed[i]); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}

	cases := []struct {
		name   string
		filter OperationFilter
		want   int
		first  string
	}{
		{"source", OperationFilter{Source: "exec"}, 2, "exec"},
		{"host", OperationFilter{HostID: "local"}, 4, "sync"},
		{"action", OperationFilter{Action: "read_file"}, 1, "read_file"},
		{"result", OperationFilter{Result: "success"}, 3, "trash"},
		{"batch", OperationFilter{BatchID: "b2"}, 2, "trash"},
		{"path prefix", OperationFilter{PathPrefix: "/Users/me/Docs/"}, 2, "trash"},
		{"path prefix escaped", OperationFilter{PathPrefix: "/srv/data_100%"}, 1, "exec"},
		{"since", OperationFilter{Since: base.Add(4 * time.Second)}, 2, "sync"},
		{"until", OperationFilter{Until: base.Add(time.Second)}, 2, "exec"},
		{"combined", OperationFilter{Source: "fileops", HostID: "local", Result: "success"}, 1, "trash"},
		{"limit", OperationFilter{Limit: 2}, 2, "sync"},
		{"offset", OperationFilter{Limit: 2, Offset: 2}, 2, "copy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := st.ListOperations(ctx, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tc.want {
				t.Fatalf("rows = %d, want %d: %+v", len(got), tc.want, got)
			}
			if got[0].Action != tc.first {
				t.Fatalf("first action = %q, want %q", got[0].Action, tc.first)
			}
		})
	}
	if got, err := st.ListOperations(ctx, OperationFilter{Limit: 10000}); err != nil || len(got) != len(seed) {
		t.Fatalf("oversized limit = %d rows, err %v", len(got), err)
	}
	if got, err := st.ListOperations(ctx, OperationFilter{Offset: -5, Limit: -1}); err != nil || len(got) != len(seed) {
		t.Fatalf("negative offset/limit = %d rows, err %v", len(got), err)
	}
	if _, err := st.InsertOperation(ctx, OperationRecord{Source: "bad", Action: "x"}); !errors.Is(err, ErrInvalidOperationSource) {
		t.Fatal(err)
	}
	if _, err := st.ListOperations(ctx, OperationFilter{Source: "bad"}); err != nil {
		t.Fatalf("unknown source filter should return empty without error: %v", err)
	}

	batch, err := st.ListOperationsByBatch(ctx, "b2")
	if err != nil {
		t.Fatal(err)
	}
	if len(batch) != 2 || batch[0].Action != "copy" || batch[1].Action != "trash" {
		t.Fatalf("batch order = %+v, want oldest-first", batch)
	}
	if empty, err := st.ListOperationsByBatch(ctx, "missing"); err != nil || len(empty) != 0 {
		t.Fatalf("missing batch = %+v, %v", empty, err)
	}
	if empty, err := st.ListOperationsByBatch(ctx, " "); err != nil || len(empty) != 0 {
		t.Fatalf("blank batch = %+v, %v", empty, err)
	}
}

func TestOperationUndoStateAndPruning(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	base := time.Date(2026, 12, 25, 13, 0, 0, 0, time.UTC)
	ids := make([]int64, 0, 6)
	for i := 0; i < 6; i++ {
		src := OperationSourceFileops
		if i%2 == 0 {
			src = OperationSourceMCP
		}
		id, err := st.InsertOperation(ctx, OperationRecord{
			Timestamp: base.Add(time.Duration(i) * time.Second),
			Source:    src,
			Action:    "op",
			Path:      fmt.Sprintf("/p/%d", i),
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}

	ok, err := st.SetOperationUndoState(ctx, ids[1], "undone")
	if err != nil || !ok {
		t.Fatalf("SetOperationUndoState ok=%v err=%v", ok, err)
	}
	rec, _, _ := st.GetOperation(ctx, ids[1])
	if rec.UndoState != "undone" {
		t.Fatalf("undo state = %q", rec.UndoState)
	}
	if ok, err := st.SetOperationUndoState(ctx, 999999, "undone"); err != nil || ok {
		t.Fatalf("missing undo state ok=%v err=%v", ok, err)
	}

	if err := st.PruneOperations(ctx, 2); err != nil {
		t.Fatal(err)
	}
	got, err := st.ListOperations(ctx, OperationFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "/p/5" || got[1].Path != "/p/4" {
		t.Fatalf("prune kept wrong rows: %+v", got)
	}

	// PruneMCPAuditLogs only prunes source=mcp rows.
	if _, err := st.InsertOperation(ctx, OperationRecord{Timestamp: base.Add(10 * time.Second), Source: OperationSourceExec, Action: "exec"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneMCPAuditLogs(ctx, 0); err != nil {
		t.Fatal(err)
	}
	got, err = st.ListOperations(ctx, OperationFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Source != OperationSourceExec || got[1].Source != OperationSourceFileops {
		t.Fatalf("mcp-only prune touched other sources: %+v", got)
	}

	removed, err := st.PruneOperationsBefore(ctx, base.Add(6*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("PruneOperationsBefore removed %d, want 1", removed)
	}
	if got, _ := st.ListOperations(ctx, OperationFilter{}); len(got) != 1 || got[0].Source != OperationSourceExec {
		t.Fatalf("remaining rows = %+v", got)
	}

	if err := st.PruneOperations(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.ListOperations(ctx, OperationFilter{}); len(got) != 0 {
		t.Fatalf("clear left rows: %+v", got)
	}
}

func TestOperationLogSchemaAndV10Migration(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy-v10.db")
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id TEXT NOT NULL DEFAULT 'local',
			path TEXT NOT NULL,
			parent_path TEXT NOT NULL,
			name TEXT NOT NULL,
			ext TEXT NOT NULL DEFAULT '',
			is_dir INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT 0,
			mtime_ns INTEGER NOT NULL DEFAULT 0,
			ctime_ns INTEGER NOT NULL DEFAULT 0,
			mime_type TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			indexed_at INTEGER NOT NULL,
			category_id TEXT NOT NULL DEFAULT '',
			UNIQUE(host_id, path)
		);`,
		`INSERT INTO files(host_id, path, parent_path, name, ext, indexed_at) VALUES ('local', '/legacy/a.txt', '/legacy', 'a.txt', '.txt', 1);`,
		`PRAGMA user_version = 10;`,
	} {
		if _, err := rawDB.Exec(q); err != nil {
			rawDB.Close()
			t.Fatalf("seed v10 db on %q: %v", q, err)
		}
	}
	if err := rawDB.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open v10 database: %v", err)
	}
	var version int
	if err := st.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != currentSchemaVersion {
		t.Fatalf("user_version = %d, want %d", version, currentSchemaVersion)
	}
	var fileCount int
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&fileCount); err != nil || fileCount != 1 {
		t.Fatalf("migration lost files: count=%d err=%v", fileCount, err)
	}
	for _, object := range []struct{ kind, name string }{
		{"table", "operation_logs"},
		{"index", "idx_operation_logs_ts"},
		{"index", "idx_operation_logs_source_ts"},
		{"index", "idx_operation_logs_host_ts"},
		{"index", "idx_operation_logs_batch"},
		{"index", "idx_operation_logs_undo_of"},
		{"view", "mcp_audit_logs"},
	} {
		var count int
		if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = ? AND name = ?`, object.kind, object.name).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("expected %s %q after migration", object.kind, object.name)
		}
	}

	if _, err := st.InsertMCPAuditLog(ctx, MCPAuditRecord{
		ToolName: "sonar_read_file", Decision: "allow", Path: "/Users/me/a.txt", HostID: "local",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertOperation(ctx, OperationRecord{Source: OperationSourceExec, Action: "exec"}); err != nil {
		t.Fatal(err)
	}
	var viewCount int
	if err := st.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM mcp_audit_logs`).Scan(&viewCount); err != nil {
		t.Fatal(err)
	}
	if viewCount != 1 {
		t.Fatalf("mcp_audit_logs view rows = %d, want 1", viewCount)
	}
	var toolName, decision string
	if err := st.readDB.QueryRowContext(ctx, `SELECT tool_name, decision FROM mcp_audit_logs`).Scan(&toolName, &decision); err != nil {
		t.Fatal(err)
	}
	if toolName != "sonar_read_file" || decision != "allow" {
		t.Fatalf("view row = %q/%q", toolName, decision)
	}

	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	recs, err := st2.ListMCPAuditLogs(ctx, 10)
	if err != nil || len(recs) != 1 {
		t.Fatalf("reopen lost MCP audit rows: %+v, %v", recs, err)
	}
	ops, err := st2.ListOperations(ctx, OperationFilter{Source: OperationSourceExec})
	if err != nil || len(ops) != 1 {
		t.Fatalf("reopen lost exec operation rows: %+v, %v", ops, err)
	}
}

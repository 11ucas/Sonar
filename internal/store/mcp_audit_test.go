package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestMCPAuditInsertListPruneOrdering(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 6; i++ {
		if _, err := st.InsertMCPAuditLog(ctx, MCPAuditRecord{
			Timestamp:  base.Add(time.Duration(i) * time.Second),
			ClientName: "claude-code",
			ToolName:   "sonar_read_file",
			RiskLevel:  "L1",
			HostID:     "local",
			Path:       fmt.Sprintf("/Users/me/Docs/file-%d.txt", i),
			Decision:   "allow",
			Reason:     "inside allowlisted root",
			DurationMs: int64(i),
			MetaJSON:   `{"bytes":42}`,
		}); err != nil {
			t.Fatal(err)
		}
	}

	all, err := st.ListMCPAuditLogs(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 6 {
		t.Fatalf("default limit returned %d rows, want 6", len(all))
	}
	if count, err := st.CountMCPAuditLogs(ctx); err != nil || count != 6 {
		t.Fatalf("CountMCPAuditLogs = %d, err %v; want 6", count, err)
	}
	for i := 1; i < len(all); i++ {
		if !all[i-1].Timestamp.After(all[i].Timestamp) {
			t.Fatalf("records are not newest-first at %d: %v then %v", i, all[i-1].Timestamp, all[i].Timestamp)
		}
	}
	newest := all[0]
	if newest.Path != "/Users/me/Docs/file-5.txt" || newest.Decision != "allow" ||
		newest.ClientName != "claude-code" || newest.ToolName != "sonar_read_file" ||
		newest.RiskLevel != "L1" || newest.HostID != "local" ||
		newest.Reason != "inside allowlisted root" || newest.DurationMs != 5 ||
		newest.MetaJSON != `{"bytes":42}` || newest.ID == 0 {
		t.Fatalf("roundtrip mismatch: %+v", newest)
	}
	if !newest.Timestamp.Equal(base.Add(5 * time.Second)) {
		t.Fatalf("timestamp = %v, want %v", newest.Timestamp, base.Add(5*time.Second))
	}

	limited, err := st.ListMCPAuditLogs(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 2 || limited[0].Path != "/Users/me/Docs/file-5.txt" || limited[1].Path != "/Users/me/Docs/file-4.txt" {
		t.Fatalf("limit not applied: %+v", limited)
	}
	if clamped, err := st.ListMCPAuditLogs(ctx, 10000); err != nil || len(clamped) != 6 {
		t.Fatalf("oversized limit = %d rows, err %v", len(clamped), err)
	}

	if err := st.PruneMCPAuditLogs(ctx, 2); err != nil {
		t.Fatal(err)
	}
	pruned, err := st.ListMCPAuditLogs(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pruned) != 2 {
		t.Fatalf("prune kept %d rows, want 2", len(pruned))
	}
	if pruned[0].Path != "/Users/me/Docs/file-5.txt" || pruned[1].Path != "/Users/me/Docs/file-4.txt" {
		t.Fatalf("prune kept the wrong rows: %+v", pruned)
	}

	if err := st.PruneMCPAuditLogs(ctx, 0); err != nil {
		t.Fatal(err)
	}
	empty, err := st.ListMCPAuditLogs(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected empty audit log, got %+v", empty)
	}
}

func TestMCPAuditLogDefaults(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "mcp-defaults.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	id, err := st.InsertMCPAuditLog(ctx, MCPAuditRecord{ToolName: "sonar_search", Decision: "deny"})
	if err != nil || id == 0 {
		t.Fatalf("insert = %d, %v", id, err)
	}
	recs, err := st.ListMCPAuditLogs(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("rows = %+v", recs)
	}
	rec := recs[0]
	if rec.Timestamp.IsZero() || rec.RiskLevel != "L0" || rec.MetaJSON != "{}" {
		t.Fatalf("defaults not applied: %+v", rec)
	}
	if rec.ClientName != "" || rec.HostID != "" || rec.Path != "" || rec.Reason != "" || rec.DurationMs != 0 {
		t.Fatalf("unexpected non-zero payload: %+v", rec)
	}
}

// TestMCPAuditV10ToV11Migration simulates an existing v10 database created by
// the previous release and verifies the v11 upgrade keeps every table intact.
func TestMCPAuditV10ToV11Migration(t *testing.T) {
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
		`CREATE TABLE categories (id TEXT PRIMARY KEY, name TEXT NOT NULL, icon TEXT NOT NULL DEFAULT '', is_builtin INTEGER NOT NULL DEFAULT 1, sort_order INTEGER NOT NULL DEFAULT 0);`,
		`CREATE TABLE file_ai_meta (
			file_id INTEGER PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
			category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
			summary TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL,
			confidence REAL NOT NULL DEFAULT 1.0,
			is_locked INTEGER NOT NULL DEFAULT 0,
			classified_at INTEGER NOT NULL
		);`,
		`CREATE TABLE file_tags (file_id INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE, tag TEXT NOT NULL, PRIMARY KEY (file_id, tag));`,
		`CREATE TABLE file_native_tags (
			file_id INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			tag_name TEXT NOT NULL,
			tag_key TEXT NOT NULL,
			color INTEGER NOT NULL DEFAULT 0,
			ordinal INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (file_id, tag_key)
		);`,
		`CREATE TABLE ai_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			file_id INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			status TEXT NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			UNIQUE(file_id)
		);`,
		`CREATE VIRTUAL TABLE content_fts USING fts5(
			host_id UNINDEXED, path UNINDEXED, title, body, tags, tokenize = 'unicode61'
		);`,
		`CREATE TABLE schema_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`CREATE TABLE recent_opens (host_id TEXT NOT NULL, path TEXT NOT NULL, opened_at INTEGER NOT NULL, PRIMARY KEY (host_id, path));`,
		`INSERT INTO files(id, host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, ctime_ns, indexed_at, category_id)
			VALUES (1, 'local', '/Users/me/notes.md', '/Users/me', 'notes.md', '.md', 0, 10, 1, 1, 1, '');`,
		`INSERT INTO recent_opens(host_id, path, opened_at) VALUES ('local', '/Users/me/notes.md', 12345);`,
		`PRAGMA user_version = 10;`,
	} {
		if _, err := rawDB.Exec(q); err != nil {
			rawDB.Close()
			t.Fatalf("seed v10 db failed on %q: %v", q, err)
		}
	}
	if err := rawDB.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open v10 database: %v", err)
	}
	defer st.Close()

	var version int
	if err := st.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != currentSchemaVersion {
		t.Fatalf("user_version = %d, want %d", version, currentSchemaVersion)
	}

	var fileCount, recentCount int
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&fileCount); err != nil {
		t.Fatal(err)
	}
	if err := st.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM recent_opens`).Scan(&recentCount); err != nil {
		t.Fatal(err)
	}
	if fileCount != 1 || recentCount != 1 {
		t.Fatalf("upgrade lost data: files=%d recent=%d", fileCount, recentCount)
	}

	id, err := st.InsertMCPAuditLog(ctx, MCPAuditRecord{
		Timestamp: time.Now(),
		ToolName:  "sonar_list_dir",
		Decision:  "allow",
	})
	if err != nil || id == 0 {
		t.Fatalf("insert after migration = %d, %v", id, err)
	}

	// Reopening a migrated database must stay a no-op.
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
		t.Fatalf("reopen lost audit rows: %+v, %v", recs, err)
	}
}

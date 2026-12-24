package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSavedPlanStoreCRUDRunAndPreserve(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rec := SavedPlanRecord{
		ID: "plan-1", Name: "Backup photos",
		LeftHostID: "local", LeftPath: "/left", RightHostID: "s3", RightPath: "bucket/photos",
		Direction: "left-to-right", DeleteExtras: true,
		IncludeRulesJSON: `[{"type":"glob","pattern":"*.jpg"}]`, ExcludeRulesJSON: "[]",
		AllowWeak: true, AllowConflicts: false, CompareHash: true, VerifyRetries: 2,
		ScheduleMode: "daily", DailyTime: "03:30", Enabled: true,
		CreatedAt: 1000, UpdatedAt: 1000,
	}
	if err := st.CreateSavedPlan(ctx, rec); err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.GetSavedPlan(ctx, "plan-1")
	if err != nil || !ok {
		t.Fatalf("get failed ok=%v err=%v", ok, err)
	}
	if got.Name != rec.Name || got.LeftHostID != "local" || got.LeftPath != "/left" ||
		got.RightHostID != "s3" || got.RightPath != "bucket/photos" ||
		got.Direction != "left-to-right" || !got.DeleteExtras || !got.AllowWeak || got.AllowConflicts ||
		!got.CompareHash || got.VerifyRetries != 2 || got.ScheduleMode != "daily" ||
		got.DailyTime != "03:30" || !got.Enabled || got.CreatedAt != 1000 || got.UpdatedAt != 1000 {
		t.Fatalf("unexpected saved plan record: %+v", got)
	}
	if got.LastStatus != "" || got.LastRunAt != 0 || got.LastSummaryJSON != "{}" {
		t.Fatalf("new plan should start without run result: %+v", got)
	}

	if err := st.RecordSavedPlanRun(ctx, SavedPlanRunRecord{
		PlanID: "plan-1", RunAt: 2000, Status: "partial", BatchID: "batch-9",
		Error: "one copy failed", SummaryJSON: `{"success":2,"failed":1}`,
	}); err != nil {
		t.Fatal(err)
	}

	// Editing configuration must preserve the last run result and CreatedAt.
	rec.Name = "Backup photos v2"
	rec.DeleteExtras = false
	rec.Enabled = false
	rec.UpdatedAt = 3000
	if err := st.UpdateSavedPlan(ctx, rec); err != nil {
		t.Fatal(err)
	}
	got, _, err = st.GetSavedPlan(ctx, "plan-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Backup photos v2" || got.DeleteExtras || got.Enabled || got.UpdatedAt != 3000 || got.CreatedAt != 1000 {
		t.Fatalf("update did not apply config: %+v", got)
	}
	if got.LastRunAt != 2000 || got.LastStatus != "partial" || got.LastBatchID != "batch-9" ||
		got.LastError != "one copy failed" || got.LastSummaryJSON != `{"success":2,"failed":1}` {
		t.Fatalf("update cleared last run result: %+v", got)
	}

	second := SavedPlanRecord{ID: "plan-2", Name: "Second", LeftHostID: "local", LeftPath: "/a", RightHostID: "local", RightPath: "/b", CreatedAt: 1500}
	if err := st.CreateSavedPlan(ctx, second); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListSavedPlans(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "plan-1" || list[1].ID != "plan-2" {
		t.Fatalf("list = %+v err=%v", list, err)
	}

	if err := st.DeleteSavedPlan(ctx, "plan-1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.GetSavedPlan(ctx, "plan-1"); err != nil || ok {
		t.Fatalf("deleted plan still present ok=%v err=%v", ok, err)
	}
	if err := st.RecordSavedPlanRun(ctx, SavedPlanRunRecord{PlanID: "missing", Status: "failed"}); err == nil {
		t.Fatal("recording a run for a missing plan should fail")
	}
	if err := st.UpdateSavedPlan(ctx, SavedPlanRecord{ID: "missing", Name: "x"}); err == nil {
		t.Fatal("updating a missing plan should fail")
	}
}

func TestSavedPlansMigrationFromV11KeepsExistingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v11.db")
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id TEXT NOT NULL DEFAULT 'local',
			path TEXT NOT NULL, parent_path TEXT NOT NULL, name TEXT NOT NULL,
			ext TEXT NOT NULL DEFAULT '', is_dir INTEGER NOT NULL DEFAULT 0,
			size INTEGER NOT NULL DEFAULT 0, mtime_ns INTEGER NOT NULL DEFAULT 0,
			ctime_ns INTEGER NOT NULL DEFAULT 0, mime_type TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '', indexed_at INTEGER NOT NULL,
			category_id TEXT NOT NULL DEFAULT '', UNIQUE(host_id, path));`,
		`INSERT INTO files(host_id, path, parent_path, name, ext, indexed_at) VALUES ('local', '/old/a.txt', '/old', 'a.txt', '.txt', 1);`,
		`PRAGMA user_version = 11;`,
	} {
		if _, err := raw.Exec(q); err != nil {
			raw.Close()
			t.Fatalf("seed v11 db: %v", err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open v11 database: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	var version, files int
	if err := st.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != currentSchemaVersion {
		t.Fatalf("user_version = %d, want %d", version, currentSchemaVersion)
	}
	if err := st.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM files").Scan(&files); err != nil || files != 1 {
		t.Fatalf("existing files lost: files=%d err=%v", files, err)
	}
	// The new saved_plans table exists and works after upgrading an old DB.
	if err := st.CreateSavedPlan(ctx, SavedPlanRecord{ID: "p", Name: "Migrated", LeftHostID: "local", LeftPath: "/a", RightHostID: "local", RightPath: "/b"}); err != nil {
		t.Fatalf("create saved plan after migration: %v", err)
	}
	if got, ok, err := st.GetSavedPlan(ctx, "p"); err != nil || !ok || got.CompareHash {
		t.Fatalf("saved plan after migration = %+v ok=%v err=%v", got, ok, err)
	}
}

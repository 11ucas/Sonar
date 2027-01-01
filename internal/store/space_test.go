package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateSpaceItemsDropsManagedAndExpiryColumns(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "index.db")
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE space_items (
			id         TEXT PRIMARY KEY,
			host_id    TEXT NOT NULL,
			path       TEXT NOT NULL,
			name       TEXT NOT NULL,
			is_dir     INTEGER NOT NULL DEFAULT 0,
			kind       TEXT NOT NULL DEFAULT 'ref',
			added_at   INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			UNIQUE(host_id, path, kind)
		);`,
		`CREATE INDEX idx_space_items_added ON space_items(added_at DESC);`,
		`CREATE INDEX idx_space_items_expires ON space_items(expires_at);`,
		`INSERT INTO space_items(id, host_id, path, name, is_dir, kind, added_at, expires_at)
			VALUES('ref-1', 'local', '/tmp/keep.txt', 'keep.txt', 0, 'ref', 100, 9999999999999999999);`,
		`INSERT INTO space_items(id, host_id, path, name, is_dir, kind, added_at, expires_at)
			VALUES('managed-1', 'local', '/data/space/archives/a.zip', 'a.zip', 0, 'managed', 200, 9999999999999999999);`,
		`PRAGMA user_version = 13;`,
	}
	for _, stmt := range stmts {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt[:30], err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	items, err := st.ListSpaceItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "ref-1" || items[0].Path != "/tmp/keep.txt" {
		t.Fatalf("migrated items = %+v, want only ref-1", items)
	}
	// Duplicate host+path is now ignored without a kind column.
	ok, err := st.InsertSpaceItem(ctx, SpaceRecord{ID: "ref-2", HostID: "local", Path: "/tmp/keep.txt", Name: "keep.txt", AddedAt: 300})
	if err != nil || ok {
		t.Fatalf("duplicate insert = %v, %v; want ignored", ok, err)
	}
	var version int
	if err := st.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != currentSchemaVersion {
		t.Fatalf("user_version = %d (%v), want %d", version, err, currentSchemaVersion)
	}
	rows, err := st.db.Query("PRAGMA table_info(space_items)")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if name == "kind" || name == "expires_at" {
			t.Fatalf("legacy column %q should be removed", name)
		}
	}
}

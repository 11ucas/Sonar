package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestNativeTagPaginationSortFilterAndUpdates(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	recs := make([]FileRecord, 0, 230)
	for i := 0; i < 230; i++ {
		name := fmt.Sprintf("file_%03d.go", i)
		if i == 225 {
			name = "special_100%_match.go"
		}
		recs = append(recs, FileRecord{
			HostID:          "local",
			Path:            fmt.Sprintf("/repo/%s", name),
			ParentPath:      "/repo",
			Name:            name,
			Ext:             ".go",
			Size:            int64((i + 1) * 10),
			ModTimeNs:       int64(1700000000000000000 + int64(i)*1000),
			IndexedAt:       now,
			NativeTagsKnown: true,
			NativeTags:      []provider.NativeTag{{Name: "Focus", Color: 4}},
		})
	}
	if err := st.UpsertFiles(ctx, recs); err != nil {
		t.Fatal(err)
	}

	p1, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", SortBy: NativeTagSortName, Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.Records) != 100 || !p1.HasMore {
		t.Fatalf("page 1: got len=%d hasMore=%v, want 100, true", len(p1.Records), p1.HasMore)
	}
	if p1.Records[0].Name != "file_000.go" || p1.Records[99].Name != "file_099.go" {
		t.Fatalf("unexpected page 1 bounds: first=%s last=%s", p1.Records[0].Name, p1.Records[99].Name)
	}
	if got := p1.Records[0].NativeTags; !p1.Records[0].NativeTagsKnown || len(got) != 1 || got[0].Name != "Focus" {
		t.Fatalf("expected Finder tag Focus, got known=%v tags=%+v", p1.Records[0].NativeTagsKnown, got)
	}

	p3, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", SortBy: NativeTagSortName, Offset: 200, Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p3.Records) != 30 || p3.HasMore {
		t.Fatalf("page 3: got len=%d hasMore=%v, want 30, false", len(p3.Records), p3.HasMore)
	}

	bySize, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", SortBy: NativeTagSortSize, SortDesc: true, Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if bySize.Records[0].Name != "file_229.go" || bySize.Records[0].Size != 2300 {
		t.Fatalf("expected largest file_229.go first, got %+v", bySize.Records[0])
	}

	byMod, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", SortBy: NativeTagSortModified, SortDesc: true, Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if byMod.Records[0].Name != "file_229.go" {
		t.Fatalf("expected newest file_229.go first, got %+v", byMod.Records[0])
	}

	filtered, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", Filter: "100%", SortBy: NativeTagSortName, Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Records) != 1 || filtered.Records[0].Name != "special_100%_match.go" || filtered.HasMore {
		t.Fatalf("expected exact 100%% match, got %+v", filtered)
	}

	if ok, err := st.ReplaceNativeTagsByPath(ctx, "local", "/repo/file_000.go", []provider.NativeTag{{Name: "Work Docs", Color: 1}}); err != nil || !ok {
		t.Fatalf("replace native tags: ok=%v err=%v", ok, err)
	}
	moved, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "work docs", SortBy: NativeTagSortName, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Records) != 1 || moved.Records[0].Name != "file_000.go" {
		t.Fatalf("expected file_000.go in Work Docs, got %+v", moved.Records)
	}
	oldTag, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", SortBy: NativeTagSortName, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range oldTag.Records {
		if record.Name == "file_000.go" {
			t.Fatalf("file_000.go remained in Focus: %+v", record)
		}
	}

	rows, err := st.readDB.QueryContext(ctx, `
		EXPLAIN QUERY PLAN
		SELECT f.id FROM files f
		INNER JOIN file_native_tags nt ON nt.file_id = f.id
		WHERE f.host_id = ? AND nt.tag_key = ?
		LIMIT 100
	`, "local", "focus")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var planLines []string
	for rows.Next() {
		var a, b, c int
		var detail string
		if err := rows.Scan(&a, &b, &c, &detail); err == nil {
			planLines = append(planLines, detail)
		}
	}
	if plan := strings.Join(planLines, " | "); !strings.Contains(plan, "idx_file_native_tags_key") {
		t.Fatalf("expected query plan to use idx_file_native_tags_key, got: %s", plan)
	}
}

var legacyAIObjects = []struct {
	kind string
	name string
}{
	{"table", "file_ai_meta"},
	{"table", "file_tags"},
	{"table", "ai_jobs"},
	{"table", "categories"},
	{"trigger", "trg_file_ai_meta_insert"},
	{"trigger", "trg_file_ai_meta_update"},
	{"trigger", "trg_file_ai_meta_delete"},
	{"index", "idx_file_ai_category"},
	{"index", "idx_file_tags_tag"},
	{"index", "idx_files_cat_mtime"},
	{"index", "idx_files_cat_name"},
	{"index", "idx_files_cat_size"},
	{"index", "idx_files_host_cat_mtime"},
	{"index", "idx_files_host_cat_name"},
	{"index", "idx_files_host_cat_size"},
}

var legacyAIColumns = []struct {
	table  string
	column string
}{
	{"files", "category_id"},
	{"content_fts", "tags"},
}

func assertNoLegacyAIObjects(t *testing.T, st *Store) {
	t.Helper()
	for _, object := range legacyAIObjects {
		var count int
		if err := st.db.QueryRow(
			`SELECT COUNT(*) FROM sqlite_master WHERE type = ? AND name = ?`, object.kind, object.name,
		).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("legacy AI %s %q still exists", object.kind, object.name)
		}
	}
	for _, column := range legacyAIColumns {
		has, err := st.hasColumn(column.table, column.column)
		if err != nil {
			t.Fatal(err)
		}
		if has {
			t.Fatalf("legacy AI column %s.%s still exists", column.table, column.column)
		}
	}
}

func TestFreshSchemaV11HasNoLegacyAIObjects(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var version int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 11 {
		t.Fatalf("user_version = %d, want 11", version)
	}
	assertNoLegacyAIObjects(t, st)

	var ftsSQL string
	if err := st.db.QueryRow(
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'content_fts'`,
	).Scan(&ftsSQL); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"host_id", "path", "title", "body"} {
		if !strings.Contains(ftsSQL, column) {
			t.Fatalf("content_fts schema is missing %q: %s", column, ftsSQL)
		}
	}
	if strings.Contains(ftsSQL, "tags") {
		t.Fatalf("content_fts schema still contains tags: %s", ftsSQL)
	}
}

func TestMigrateDropLegacyAIPreservesUserData(t *testing.T) {
	for _, version := range []int{3, 4, 5, 10} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			ctx := context.Background()
			dbPath := filepath.Join(t.TempDir(), fmt.Sprintf("legacy-v%d.db", version))
			seedLegacyAIDatabase(t, dbPath, version)

			st, err := Open(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()

			assertMigratedLegacyAIData(t, ctx, st, version)
			assertNoLegacyAIObjects(t, st)

			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			st, err = Open(dbPath)
			if err != nil {
				t.Fatalf("reopen migrated database: %v", err)
			}
			defer st.Close()
			if err := st.migrateDropLegacyAI(11); err != nil {
				t.Fatalf("repeat migration: %v", err)
			}
			assertMigratedLegacyAIData(t, ctx, st, version)
			assertNoLegacyAIObjects(t, st)
		})
	}
}

func TestMigrateDropLegacyAIUnknownHistoricalVersion(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy-direct.db")
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			path TEXT NOT NULL,
			category_id TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE file_native_tags (
			file_id INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			tag_key TEXT NOT NULL
		);`,
		`CREATE TABLE file_ai_meta (file_id INTEGER PRIMARY KEY, category_id TEXT NOT NULL DEFAULT '');`,
		`CREATE TABLE file_tags (file_id INTEGER NOT NULL, tag TEXT NOT NULL);`,
		`CREATE TABLE ai_jobs (id INTEGER PRIMARY KEY);`,
		`CREATE TABLE categories (id TEXT PRIMARY KEY);`,
		`CREATE VIRTUAL TABLE content_fts USING fts5(host_id UNINDEXED, path UNINDEXED, title, body, tags);`,
		`CREATE INDEX idx_files_cat_name ON files(category_id, path);`,
		`CREATE INDEX idx_file_native_tags_key ON file_native_tags(tag_key, file_id);`,
		`CREATE TRIGGER trg_file_ai_meta_insert AFTER INSERT ON file_ai_meta BEGIN
			UPDATE files SET category_id = NEW.category_id WHERE id = NEW.file_id;
		END;`,
		`INSERT INTO files(id, path, category_id) VALUES(1, '/keep/me.md', 'legacy');`,
		`INSERT INTO file_native_tags(file_id, tag_key) VALUES(1, 'focus');`,
		`INSERT INTO content_fts(host_id, path, title, body, tags)
			VALUES('local', '/keep/me.md', 'keep', 'kept_body_token', 'legacy');`,
		`PRAGMA user_version = 10;`,
	} {
		if _, err := raw.Exec(stmt); err != nil {
			raw.Close()
			t.Fatalf("seed direct migration database failed on %q: %v", stmt, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err = sql.Open("sqlite", "file:"+dbPath+sqliteWriteParams)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	st := &Store{db: raw, readDB: raw}
	if err := st.migrateDropLegacyAI(10); err != nil {
		t.Fatalf("direct migration: %v", err)
	}
	var files, nativeTags int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM files WHERE path = '/keep/me.md'`).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if err := raw.QueryRow(`SELECT COUNT(*) FROM file_native_tags WHERE file_id = 1 AND tag_key = 'focus'`).Scan(&nativeTags); err != nil {
		t.Fatal(err)
	}
	if files != 1 || nativeTags != 1 {
		t.Fatalf("direct migration lost files or Finder tags: files=%d native_tags=%d", files, nativeTags)
	}
	hits, err := st.SearchContent(ctx, "kept_body_token", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "/keep/me.md" {
		t.Fatalf("direct migration lost content FTS rows: %+v", hits)
	}
	var userVersion int
	if err := raw.QueryRow(`PRAGMA user_version`).Scan(&userVersion); err != nil {
		t.Fatal(err)
	}
	if userVersion != 10 {
		t.Fatalf("migration helper changed user_version to %d", userVersion)
	}
	if err := st.migrateDropLegacyAI(10); err != nil {
		t.Fatalf("repeat direct migration: %v", err)
	}
	assertNoLegacyAIObjects(t, st)
}

func seedLegacyAIDatabase(t *testing.T, dbPath string, version int) {
	t.Helper()
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()

	fileColumns := `id INTEGER PRIMARY KEY AUTOINCREMENT,
		host_id TEXT NOT NULL DEFAULT 'local',
		path TEXT NOT NULL,
		parent_path TEXT NOT NULL,
		name TEXT NOT NULL,
		ext TEXT NOT NULL DEFAULT '',
		is_dir INTEGER NOT NULL DEFAULT 0,
		size INTEGER NOT NULL DEFAULT 0,
		mtime_ns INTEGER NOT NULL DEFAULT 0,
		mime_type TEXT NOT NULL DEFAULT '',
		content_hash TEXT NOT NULL DEFAULT '',
		indexed_at INTEGER NOT NULL,
		category_id TEXT NOT NULL DEFAULT '',
		UNIQUE(host_id, path)`
	if version >= 4 {
		fileColumns = strings.Replace(fileColumns, "mtime_ns INTEGER NOT NULL DEFAULT 0,",
			"mtime_ns INTEGER NOT NULL DEFAULT 0,\n\t\tctime_ns INTEGER NOT NULL DEFAULT 0,", 1)
	}
	statements := []string{
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE files (` + fileColumns + `);`,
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
		`CREATE TABLE hosts (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			kind TEXT NOT NULL,
			endpoint TEXT NOT NULL,
			fingerprint TEXT NOT NULL DEFAULT '',
			last_seen_at INTEGER NOT NULL DEFAULT 0,
			config_json TEXT NOT NULL DEFAULT '{}'
		);`,
		`CREATE VIRTUAL TABLE content_fts USING fts5(
			host_id UNINDEXED, path UNINDEXED, title, body, tags, tokenize = 'unicode61'
		);`,
		`CREATE INDEX idx_file_ai_category ON file_ai_meta(category_id);`,
		`CREATE INDEX idx_file_tags_tag ON file_tags(tag);`,
		`CREATE INDEX idx_file_native_tags_key ON file_native_tags(tag_key, file_id);`,
		`CREATE INDEX idx_files_cat_mtime ON files(category_id, mtime_ns DESC, id DESC) WHERE category_id != '';`,
		`CREATE INDEX idx_files_cat_name ON files(category_id, name COLLATE NOCASE ASC, id ASC) WHERE category_id != '';`,
		`CREATE INDEX idx_files_cat_size ON files(category_id, size DESC, id DESC) WHERE category_id != '';`,
		`CREATE INDEX idx_files_host_cat_mtime ON files(host_id, category_id, mtime_ns DESC, id DESC) WHERE category_id != '';`,
		`CREATE INDEX idx_files_host_cat_name ON files(host_id, category_id, name COLLATE NOCASE ASC, id ASC) WHERE category_id != '';`,
		`CREATE INDEX idx_files_host_cat_size ON files(host_id, category_id, size DESC, id DESC) WHERE category_id != '';`,
		`CREATE TRIGGER trg_file_ai_meta_insert
		 AFTER INSERT ON file_ai_meta
		 WHEN NEW.category_id IS NOT NULL AND NEW.category_id != ''
		 BEGIN UPDATE files SET category_id = NEW.category_id WHERE id = NEW.file_id; END;`,
		`CREATE TRIGGER trg_file_ai_meta_update
		 AFTER UPDATE OF category_id ON file_ai_meta
		 WHEN COALESCE(OLD.category_id, '') != COALESCE(NEW.category_id, '')
		 BEGIN UPDATE files SET category_id = COALESCE(NEW.category_id, '') WHERE id = NEW.file_id; END;`,
		`CREATE TRIGGER trg_file_ai_meta_delete
		 AFTER DELETE ON file_ai_meta
		 WHEN OLD.category_id IS NOT NULL AND OLD.category_id != ''
		 BEGIN UPDATE files SET category_id = '' WHERE id = OLD.file_id; END;`,
		`INSERT INTO files(id, host_id, path, parent_path, name, ext, size, mtime_ns, indexed_at, category_id)
		 VALUES(1, 'local', '/legacy/main.go', '/legacy', 'main.go', '.go', 512, 1000, 1, 'code');`,
		`INSERT INTO files(id, host_id, path, parent_path, name, ext, size, mtime_ns, indexed_at, category_id)
		 VALUES(2, 'remote-1', '/srv/offline/report.md', '/srv/offline', 'report.md', '.md', 256, 2000, 1, 'work_docs');`,
		`INSERT INTO categories VALUES ('code', 'Code Projects', 'code', 1, 30), ('work_docs', 'Work Docs', 'doc', 1, 20);`,
		`INSERT INTO file_ai_meta(file_id, category_id, summary, source, confidence, is_locked, classified_at) VALUES
			(1, 'code', 'legacy summary', 'ai', 0.9, 1, 1),
			(2, 'work_docs', 'offline summary', 'rule', 1.0, 0, 1);`,
		`INSERT INTO file_tags(file_id, tag) VALUES (1, 'legacy-ai'), (2, 'legacy-remote');`,
		`INSERT INTO file_native_tags(file_id, tag_name, tag_key, color, ordinal) VALUES
			(1, 'Focus', 'focus', 4, 0),
			(1, 'Work Docs', 'work docs', 1, 1),
			(2, 'Archive', 'archive', 2, 0);`,
		`INSERT INTO ai_jobs(file_id, status, attempts, last_error, updated_at) VALUES (1, 'pending', 0, '', 1);`,
		`INSERT INTO hosts(id, name, kind, endpoint, fingerprint, last_seen_at, config_json) VALUES
			('remote-1', 'Offline Server', 'ssh', 'example.test:22', 'fp', 123, '{}');`,
		`INSERT INTO content_fts(host_id, path, title, body, tags) VALUES
			('local', '/legacy/main.go', 'main.go', 'preserved_searchable_body', 'legacy-ai'),
			('remote-1', '/srv/offline/report.md', 'report.md', 'offline_snapshot_body', 'legacy-remote');`,
	}
	for _, stmt := range statements {
		if _, err := raw.Exec(stmt); err != nil {
			t.Fatalf("seed v%d database failed on %q: %v", version, stmt, err)
		}
	}
	if _, err := raw.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, version)); err != nil {
		t.Fatal(err)
	}
}

func assertMigratedLegacyAIData(t *testing.T, ctx context.Context, st *Store, version int) {
	t.Helper()
	var userVersion int
	if err := st.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&userVersion); err != nil {
		t.Fatal(err)
	}
	if userVersion != 11 {
		t.Fatalf("user_version = %d, want 11", userVersion)
	}

	tags, err := st.ListNativeTagsForHost(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0].Key != "focus" || tags[1].Key != "work docs" {
		t.Fatalf("unexpected Finder tags after v%d migration: %+v", version, tags)
	}
	page, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "focus", SortBy: NativeTagSortName, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 1 || page.Records[0].Path != "/legacy/main.go" {
		t.Fatalf("expected Finder-tagged record after v%d migration, got %+v", version, page.Records)
	}
	if got := page.Records[0].NativeTags; !page.Records[0].NativeTagsKnown || len(got) != 2 || got[0].Name != "Focus" {
		t.Fatalf("expected Finder tags on migrated record, got known=%v tags=%+v", page.Records[0].NativeTagsKnown, got)
	}
	hits, err := st.SearchKnownFiles(ctx, "local", "focus", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "/legacy/main.go" {
		t.Fatalf("#tag search after v%d migration = %+v", version, hits)
	}

	contentHits, err := st.SearchContent(ctx, "preserved_searchable_body", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(contentHits) != 1 || contentHits[0].Path != "/legacy/main.go" {
		t.Fatalf("content search after v%d migration = %+v", version, contentHits)
	}
	if snippet := contentHits[0].Snippet; !strings.Contains(snippet, "[preserved_searchable_body]") {
		t.Fatalf("content snippet after v%d migration = %q", version, snippet)
	}
	remoteHits, err := st.SearchContent(ctx, "offline_snapshot_body", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(remoteHits) != 1 || remoteHits[0].HostID != "remote-1" {
		t.Fatalf("remote content after v%d migration = %+v", version, remoteHits)
	}

	hosts, err := st.ListHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || hosts[0].ID != "remote-1" || hosts[0].Name != "Offline Server" {
		t.Fatalf("remote hosts after v%d migration = %+v", version, hosts)
	}
	remotePage, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "remote-1", TagKey: "archive", Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(remotePage.Records) != 1 || remotePage.Records[0].Path != "/srv/offline/report.md" {
		t.Fatalf("remote snapshot after v%d migration = %+v", version, remotePage.Records)
	}
}

func TestSearchKnownFilesUsesOnlyFinderNativeTags(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "known.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	if err := st.UpsertFiles(ctx, []FileRecord{
		{HostID: "local", Path: "/docs/Budget.md", ParentPath: "/docs", Name: "Budget.md", Ext: ".md", IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Finance", Color: 4}}},
		{HostID: "local", Path: "/docs/Notes.md", ParentPath: "/docs", Name: "Notes.md", Ext: ".md", IndexedAt: now,
			NativeTagsKnown: true},
	}); err != nil {
		t.Fatal(err)
	}
	hits, err := st.SearchKnownFiles(ctx, "local", "fin", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "/docs/Budget.md" {
		t.Fatalf("partial native tag search = %+v", hits)
	}
	hits, err = st.SearchKnownFiles(ctx, "local", "finance", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "/docs/Budget.md" {
		t.Fatalf("exact native tag search = %+v", hits)
	}
}

func TestSearchContentSnippetUsesBodyColumn(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "content.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const (
		hostID = "local"
		path   = "/docs/report.md"
	)
	if err := st.UpsertContentFTS(ctx, hostID, path, "Quarterly report", "body_token"); err != nil {
		t.Fatal(err)
	}
	hits, err := st.SearchContent(ctx, "body_token", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != path {
		t.Fatalf("body search = %+v", hits)
	}
	if !strings.Contains(hits[0].Snippet, "[body_token]") {
		t.Fatalf("expected body snippet, got %q", hits[0].Snippet)
	}
}

func TestWALConcurrentReadsDuringWrites(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "wal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if st.readDB == st.db {
		t.Fatalf("expected separate readDB pool for file-backed WAL database")
	}

	now := time.Now().Unix()
	var wg sync.WaitGroup
	errCh := make(chan error, 8)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for b := 0; b < 5; b++ {
			batch := make([]FileRecord, 0, 50)
			for i := 0; i < 50; i++ {
				n := b*50 + i
				batch = append(batch, FileRecord{
					HostID: "local", Path: fmt.Sprintf("/wal/f_%04d.go", n), ParentPath: "/wal",
					Name: fmt.Sprintf("f_%04d.go", n), Ext: ".go", Size: int64(n), ModTimeNs: int64(n), IndexedAt: now,
					NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Focus", Color: 4}},
				})
			}
			if err := st.UpsertFiles(ctx, batch); err != nil {
				errCh <- err
				return
			}
		}
	}()

	for r := 0; r < 3; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
					HostID: "local", TagKey: "focus", Limit: 25,
				}); err != nil {
					errCh <- err
					return
				}
				if _, err := st.ListNativeTagsForHost(ctx, "local"); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent WAL read/write error: %v", err)
	}
}

func TestOpenSetsSchemaVersionAndReopensWithoutWrites(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "fastopen.db")

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var ver int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		st.Close()
		t.Fatal(err)
	}
	if ver != currentSchemaVersion {
		st.Close()
		t.Fatalf("expected user_version=%d, got %d", currentSchemaVersion, ver)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	tags, err := st2.ListNativeTagsForHost(context.Background(), "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 0 {
		t.Fatalf("expected no inherited Finder tags, got %+v", tags)
	}
}

func TestNativeTagIndexCountsColorsAndPaging(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "native.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	recs := []FileRecord{
		{HostID: "mac", Path: "/mac/a.go", ParentPath: "/mac", Name: "a.go", Ext: ".go", Size: 1, ModTimeNs: 100, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Focus", Color: 4}}},
		{HostID: "mac", Path: "/mac/b.go", ParentPath: "/mac", Name: "b.go", Ext: ".go", Size: 2, ModTimeNs: 200, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Focus", Color: 4}, {Name: "Tie", Color: 4}}},
		{HostID: "mac", Path: "/mac/c.md", ParentPath: "/mac", Name: "c.md", Ext: ".md", Size: 3, ModTimeNs: 300, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Focus", Color: 1}, {Name: "Tie", Color: 1}}},
	}
	if err := st.UpsertFiles(ctx, recs); err != nil {
		t.Fatal(err)
	}

	tags, err := st.ListNativeTagsForHost(ctx, "mac")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0].Key != "focus" || tags[0].Count != 3 || !tags[0].Mixed {
		t.Fatalf("unexpected tag summaries: %+v", tags)
	}
	if tags[1].Key != "tie" || tags[1].Count != 2 || !tags[1].Mixed {
		t.Fatalf("unexpected tie summary: %+v", tags[1])
	}

	color, ok, err := st.NativeTagColorForHost(ctx, "mac", "focus")
	if err != nil || !ok || color != 4 {
		t.Fatalf("dominant color = %d, ok=%v, err=%v; want 4", color, ok, err)
	}
	color, ok, err = st.NativeTagColorForHost(ctx, "mac", "tie")
	if err != nil || !ok || color != 1 {
		t.Fatalf("tie color = %d, ok=%v, err=%v; want lowest color 1", color, ok, err)
	}

	page1, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "mac", TagKey: "focus", SortBy: NativeTagSortName, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page1.Records) != 2 || !page1.HasMore || page1.Records[0].Name != "a.go" {
		t.Fatalf("unexpected first page: %+v", page1)
	}
	if !page1.Records[0].NativeTagsKnown || len(page1.Records[0].NativeTags) != 1 {
		t.Fatalf("expected native tags on page record: %+v", page1.Records[0])
	}
	page2, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "mac", TagKey: "focus", SortBy: NativeTagSortName, Offset: 2, Limit: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Records) != 1 || page2.HasMore || page2.Records[0].Name != "c.md" {
		t.Fatalf("unexpected second page: %+v", page2)
	}
	filtered, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "mac", TagKey: "focus", Filter: "b.", Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Records) != 1 || filtered.Records[0].Name != "b.go" {
		t.Fatalf("unexpected filtered page: %+v", filtered)
	}

	if _, err := st.SyncNativeTags(ctx, "mac", []FileRecord{{
		HostID: "mac", Path: "/mac/a.go", NativeTagsKnown: true,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.NativeTagColorForHost(ctx, "mac", "focus"); err != nil || !ok {
		t.Fatalf("focus should still exist on b/c: ok=%v err=%v", ok, err)
	}
	if _, err := st.SyncNativeTags(ctx, "mac", []FileRecord{
		{HostID: "mac", Path: "/mac/b.go", NativeTagsKnown: true},
		{HostID: "mac", Path: "/mac/c.md", NativeTagsKnown: true},
	}); err != nil {
		t.Fatal(err)
	}
	tags, err = st.ListNativeTagsForHost(ctx, "mac")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 0 {
		t.Fatalf("expected zero-count tags to disappear, got %+v", tags)
	}
}

func TestLegacyV3MigrationMarksNativeTagBackfill(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "v3.db")
	raw, err := sql.Open("sqlite", dbPath)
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
			mime_type TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			indexed_at INTEGER NOT NULL,
			category_id TEXT NOT NULL DEFAULT '',
			UNIQUE(host_id, path)
		);`,
		`INSERT INTO files(host_id, path, parent_path, name, ext, size, mtime_ns, indexed_at)
		 VALUES('local', '/old/file.txt', '/old', 'file.txt', '.txt', 4, 100, 1);`,
		`PRAGMA user_version = 3;`,
	} {
		if _, err := raw.Exec(q); err != nil {
			raw.Close()
			t.Fatalf("seed v3 db failed on %q: %v", q, err)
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
	if !st.NativeTagBackfillRequired(ctx) {
		t.Fatal("expected v3 migration to require a native tag backfill")
	}
	if err := st.CompleteNativeTagBackfill(ctx); err != nil {
		t.Fatal(err)
	}
	if st.NativeTagBackfillRequired(ctx) {
		t.Fatal("expected backfill marker to clear")
	}

	fresh, err := Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if fresh.NativeTagBackfillRequired(ctx) {
		t.Fatal("fresh database must not require native tag backfill")
	}
}

func TestNativeTagHostScopingAndParentPathFilter(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "hosts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	if err := st.UpsertFiles(ctx, []FileRecord{
		{HostID: "local", Path: "/work/alpha/adr.md", ParentPath: "/work/alpha", Name: "adr.md", Ext: ".md", Size: 100, ModTimeNs: 100, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work Docs", Color: 4}}},
		{HostID: "local", Path: "/work/beta/adr.md", ParentPath: "/work/beta", Name: "adr.md", Ext: ".md", Size: 100, ModTimeNs: 200, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work Docs", Color: 4}}},
		{HostID: "remote-1", Path: "/srv/alpha/adr.md", ParentPath: "/srv/alpha", Name: "adr.md", Ext: ".md", Size: 100, ModTimeNs: 300, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work Docs", Color: 4}}},
	}); err != nil {
		t.Fatal(err)
	}

	localTags, err := st.ListNativeTagsForHost(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(localTags) != 1 || localTags[0].Count != 2 {
		t.Fatalf("expected 2 local Work Docs entries, got %+v", localTags)
	}

	remotePage, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "remote-1", TagKey: "work docs", Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(remotePage.Records) != 1 || remotePage.Records[0].HostID != "remote-1" {
		t.Fatalf("expected 1 remote-1 entry, got %+v", remotePage.Records)
	}

	betaOnly, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "local", TagKey: "work docs", Filter: "beta", Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(betaOnly.Records) != 1 || betaOnly.Records[0].Path != "/work/beta/adr.md" {
		t.Fatalf("expected parent-path filter 'beta' to match /work/beta/adr.md, got %+v", betaOnly.Records)
	}
}

func TestDeletePathPOSIXAndWindowsSubtrees(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	records := []FileRecord{
		{HostID: "local", Path: "/Users/alice/Library/Mobile Documents/com~apple~CloudDocs/a.txt", ParentPath: "/Users/alice/Library/Mobile Documents/com~apple~CloudDocs", Name: "a.txt", IndexedAt: 1},
		{HostID: "local", Path: "/Users/alice/Library/Mobile Documents Extra/keep.txt", ParentPath: "/Users/alice/Library/Mobile Documents Extra", Name: "keep.txt", IndexedAt: 1},
		{HostID: "local", Path: `C:\Users\alice\Library\Mobile Documents\com~apple~CloudDocs\b.txt`, ParentPath: `C:\Users\alice\Library\Mobile Documents\com~apple~CloudDocs`, Name: "b.txt", IndexedAt: 1},
		{HostID: "local", Path: `C:\Users\alice\Library\Mobile Documents Extra\keep.txt`, ParentPath: `C:\Users\alice\Library\Mobile Documents Extra`, Name: "keep.txt", IndexedAt: 1},
	}
	if err := st.UpsertFiles(ctx, records); err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if err := st.UpsertContentFTS(ctx, r.HostID, r.Path, r.Name, "body"); err != nil {
			t.Fatal(err)
		}
		if err := st.RecordVisit(ctx, r.HostID, r.Path); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.DeletePath(ctx, "local", "/Users/alice/Library/Mobile Documents"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeletePath(ctx, "local", `C:\Users\alice\Library\Mobile Documents`); err != nil {
		t.Fatal(err)
	}

	for _, gone := range []string{records[0].Path, records[2].Path} {
		if _, ok, err := st.GetFileByPath(ctx, "local", gone); err != nil || ok {
			t.Fatalf("expected %q deleted, ok=%v err=%v", gone, ok, err)
		}
	}
	for _, kept := range []string{records[1].Path, records[3].Path} {
		if _, ok, err := st.GetFileByPath(ctx, "local", kept); err != nil || !ok {
			t.Fatalf("expected sibling prefix %q kept, ok=%v err=%v", kept, ok, err)
		}
	}
}

func TestDeletePathTreatsSQLWildcardCharactersLiterally(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for _, tc := range []struct {
		name string
		root string
		gone []string
		kept []string
	}{
		{
			name: "posix",
			root: "/repo/foo_bar%",
			gone: []string{
				"/repo/foo_bar%/a.txt",
				"/repo/foo_bar%/nested/b.txt",
				"/repo/foo_bar%/itself",
				"/repo/foo_bar%/sibling.txt",
				"/repo/foo_bar%/sibling/a.txt",
			},
			kept: []string{
				"/repo/fooXbarZ/a.txt",
				"/repo/fooZbarQ/a.txt",
			},
		},
		{
			name: "windows",
			root: `C:\repo\foo_bar%`,
			gone: []string{
				`C:\repo\foo_bar%\a.txt`,
				`C:\repo\foo_bar%\nested\b.txt`,
				`C:\repo\foo_bar%\itself`,
				`C:\repo\foo_bar%\sibling.txt`,
				`C:\repo\foo_bar%\sibling\a.txt`,
			},
			kept: []string{
				`C:\repo\fooXbarZ\a.txt`,
				`C:\repo\fooZbarQ\a.txt`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records := make([]FileRecord, 0, len(tc.gone)+len(tc.kept))
			for _, p := range append(append([]string{}, tc.gone...), tc.kept...) {
				records = append(records, FileRecord{
					HostID: "local", Path: p, ParentPath: filepath.Dir(p), Name: filepath.Base(p), IndexedAt: 1,
				})
			}
			if err := st.UpsertFiles(ctx, records); err != nil {
				t.Fatal(err)
			}
			defer func() {
				_ = st.DeletePathsBatch(ctx, "local", append(append([]string{}, tc.gone...), tc.kept...))
			}()

			if err := st.DeletePath(ctx, "local", tc.root); err != nil {
				t.Fatal(err)
			}
			for _, p := range tc.gone {
				if _, ok, err := st.GetFileByPath(ctx, "local", p); err != nil || ok {
					t.Fatalf("expected %q deleted, ok=%v err=%v", p, ok, err)
				}
			}
			for _, p := range tc.kept {
				if _, ok, err := st.GetFileByPath(ctx, "local", p); err != nil || !ok {
					t.Fatalf("expected %q kept, ok=%v err=%v", p, ok, err)
				}
			}
		})
	}
}

func TestPruneStaleHandlesPOSIXAndWindowsSubtrees(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	const oldScan, newScan = int64(10), int64(20)
	records := []FileRecord{
		{HostID: "local", Path: "/repo/a.txt", Name: "a.txt", IndexedAt: oldScan},
		{HostID: "local", Path: "/repo/sub/b.txt", Name: "b.txt", IndexedAt: oldScan},
		{HostID: "local", Path: "/repo/sub/c.txt", Name: "c.txt", IndexedAt: newScan},
		{HostID: "local", Path: "/repo/other/d.txt", Name: "d.txt", IndexedAt: oldScan},
		{HostID: "local", Path: "/repoX/e.txt", Name: "e.txt", IndexedAt: oldScan},
		{HostID: "local", Path: `/repo\f.txt`, Name: "f.txt", IndexedAt: oldScan},
		{HostID: "local", Path: `/repo\sub\g.txt`, Name: "g.txt", IndexedAt: oldScan},
		{HostID: "local", Path: `/repo\sub\h.txt`, Name: "h.txt", IndexedAt: newScan},
		{HostID: "local", Path: `C:\repo\i.txt`, Name: "i.txt", IndexedAt: oldScan},
		{HostID: "local", Path: `C:\repo\sub\j.txt`, Name: "j.txt", IndexedAt: oldScan},
		{HostID: "local", Path: `C:\repo\sub\k.txt`, Name: "k.txt", IndexedAt: newScan},
		{HostID: "local", Path: `C:\repoX\l.txt`, Name: "l.txt", IndexedAt: oldScan},
	}
	if err := st.UpsertFiles(ctx, records); err != nil {
		t.Fatal(err)
	}

	for _, root := range []string{"/repo", `/repo\`, `C:\repo`} {
		if err := st.PruneStale(ctx, "local", root, newScan); err != nil {
			t.Fatalf("PruneStale(%q): %v", root, err)
		}
	}

	gone := []string{
		"/repo/a.txt", "/repo/sub/b.txt", "/repo/other/d.txt", `/repo\f.txt`, `/repo\sub\g.txt`,
		`C:\repo\i.txt`, `C:\repo\sub\j.txt`,
	}
	kept := []string{
		"/repo/sub/c.txt", "/repoX/e.txt", `/repo\sub\h.txt`, `C:\repo\sub\k.txt`, `C:\repoX\l.txt`,
	}
	for _, p := range gone {
		if _, ok, err := st.GetFileByPath(ctx, "local", p); err != nil || ok {
			t.Fatalf("expected stale %q pruned, ok=%v err=%v", p, ok, err)
		}
	}
	for _, p := range kept {
		if _, ok, err := st.GetFileByPath(ctx, "local", p); err != nil || !ok {
			t.Fatalf("expected %q kept, ok=%v err=%v", p, ok, err)
		}
	}
}

func TestListFileFingerprintsHandlesPOSIXAndWindowsSubtrees(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		root string
		want map[string]int64
	}{
		{name: "posix", root: "/repo", want: map[string]int64{"/repo/a.txt": 1, "/repo/sub/b.txt": 2, "/repo/sub": 0}},
		{name: "windows", root: `C:\repo`, want: map[string]int64{`C:\repo\e.txt`: 5, `C:\repo\sub\f.txt`: 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()

			records := []FileRecord{
				{HostID: "local", Path: "/repo/a.txt", Name: "a.txt", Size: 1, IndexedAt: 1},
				{HostID: "local", Path: "/repo/sub/b.txt", Name: "b.txt", Size: 2, IndexedAt: 1},
				{HostID: "local", Path: "/repo/sub", Name: "sub", IsDir: true, IndexedAt: 1},
				{HostID: "local", Path: "/repoX/c.txt", Name: "c.txt", Size: 3, IndexedAt: 1},
				{HostID: "local", Path: `C:\repo\e.txt`, Name: "e.txt", Size: 5, IndexedAt: 1},
				{HostID: "local", Path: `C:\repo\sub\f.txt`, Name: "f.txt", Size: 6, IndexedAt: 1},
				{HostID: "local", Path: `C:\repoX\g.txt`, Name: "g.txt", Size: 7, IndexedAt: 1},
				{HostID: "other", Path: "/repo/h.txt", Name: "h.txt", Size: 8, IndexedAt: 1},
			}
			if err := st.UpsertFiles(ctx, records); err != nil {
				t.Fatal(err)
			}

			got, err := st.ListFileFingerprints(ctx, "local", tc.root)
			if err != nil {
				t.Fatalf("ListFileFingerprints(%q): %v", tc.root, err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("ListFileFingerprints(%q) returned %d entries, want %d: %+v", tc.root, len(got), len(tc.want), got)
			}
			for p, size := range tc.want {
				fp, ok := got[p]
				if !ok {
					t.Fatalf("ListFileFingerprints(%q) missing %q: %+v", tc.root, p, got)
				}
				if size != 0 && fp.Size != size {
					t.Fatalf("ListFileFingerprints(%q)[%q].Size = %d, want %d", tc.root, p, fp.Size, size)
				}
			}
		})
	}
}

func TestListFilesUnderPrefixHandlesPOSIXAndWindowsSubtrees(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	records := []FileRecord{
		{HostID: "local", Path: "/repo/a.txt", Name: "a.txt", ModTimeNs: 1, IndexedAt: 1},
		{HostID: "local", Path: "/repo/sub/b.txt", Name: "b.txt", ModTimeNs: 2, IndexedAt: 2},
		{HostID: "local", Path: "/repo/sub", Name: "sub", IsDir: true, ModTimeNs: 1, IndexedAt: 1},
		{HostID: "local", Path: "/repoX/c.txt", Name: "c.txt", ModTimeNs: 3, IndexedAt: 3},
		{HostID: "local", Path: "/repo/foo_bar%/d.txt", Name: "d.txt", ModTimeNs: 4, IndexedAt: 4},
		{HostID: "local", Path: "/repo/fooXbarZ/e.txt", Name: "e.txt", ModTimeNs: 5, IndexedAt: 5},
		{HostID: "local", Path: `C:\repo\g.txt`, Name: "g.txt", ModTimeNs: 7, IndexedAt: 7},
		{HostID: "local", Path: `C:\repo\sub\h.txt`, Name: "h.txt", ModTimeNs: 8, IndexedAt: 8},
		{HostID: "local", Path: `C:\repoX\i.txt`, Name: "i.txt", ModTimeNs: 9, IndexedAt: 9},
		{HostID: "other", Path: "/repo/j.txt", Name: "j.txt", ModTimeNs: 10, IndexedAt: 10},
	}
	if err := st.UpsertFiles(ctx, records); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		root string
		want []string
	}{
		{"/repo", []string{"/repo/fooXbarZ/e.txt", "/repo/foo_bar%/d.txt", "/repo/sub/b.txt", "/repo/a.txt"}},
		{"/repo/foo_bar%", []string{"/repo/foo_bar%/d.txt"}},
		{`C:\repo`, []string{`C:\repo\sub\h.txt`, `C:\repo\g.txt`}},
		{`C:\repo\`, []string{`C:\repo\sub\h.txt`, `C:\repo\g.txt`}},
	} {
		got, err := st.ListFilesUnderPrefix(ctx, "local", tc.root, 100)
		if err != nil {
			t.Fatalf("ListFilesUnderPrefix(%q): %v", tc.root, err)
		}
		paths := make([]string, len(got))
		for i, rec := range got {
			paths[i] = rec.Path
		}
		if strings.Join(paths, "\n") != strings.Join(tc.want, "\n") {
			t.Fatalf("ListFilesUnderPrefix(%q) = %v, want %v", tc.root, paths, tc.want)
		}
	}
}

func TestSQLiteConnectionsUseSmallPageCache(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for name, db := range map[string]interface {
		QueryRow(string, ...any) *sql.Row
	}{"write": st.db, "read": st.readDB} {
		var cacheSize int
		if err := db.QueryRow("PRAGMA cache_size").Scan(&cacheSize); err != nil {
			t.Fatalf("%s PRAGMA cache_size: %v", name, err)
		}
		if cacheSize != -2000 {
			t.Fatalf("%s cache_size = %d, want -2000 (2 MiB)", name, cacheSize)
		}
	}
	if got := st.readDB.Stats().MaxOpenConnections; got != 2 {
		t.Fatalf("read pool max connections = %d, want 2", got)
	}
}

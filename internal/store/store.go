package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
)

// FileRecord mirrors a row in the `files` table.
type FileRecord struct {
	ID          int64
	HostID      string
	Path        string
	ParentPath  string
	Name        string
	Ext         string
	IsDir       bool
	Size        int64
	ModTimeNs   int64
	MimeType    string
	ContentHash string
	CtimeNs     int64
	IndexedAt   int64
	NativeTags  []provider.NativeTag
	// NativeTagsKnown distinguishes an authoritative empty tag list from "not observed".
	NativeTagsKnown bool
}

// FrecencyRecord holds frequency+recency visit metrics for a path.
type FrecencyRecord struct {
	HostID      string
	Path        string
	Score       float64
	VisitCount  int
	LastVisitAt int64
}

// ContentHit represents an FTS5 full-text match.
type ContentHit struct {
	HostID  string
	Path    string
	Title   string
	Snippet string
	Rank    float64
}

// Store wraps the SQLite index database.
// For file-backed databases in WAL mode, writes serialize through db while reads
// run concurrently on readDB so UI queries never stall behind background indexing.
type Store struct {
	db     *sql.DB
	readDB *sql.DB
}

// FileFingerprint holds lightweight change-detection metadata for incremental directory scans.
type FileFingerprint struct {
	Size      int64
	ModTimeNs int64
	CtimeNs   int64
	IsDir     bool
}

// NativeTagSummary is one case-insensitive Finder tag group for a host.
type NativeTagSummary struct {
	Key   string
	Name  string
	Color uint8
	Mixed bool
	Count int
}

type NativeTagPageOptions struct {
	HostID   string
	TagKey   string
	Filter   string
	SortBy   NativeTagSort
	SortDesc bool
	Offset   int
	Limit    int
}

type NativeTagPageResult struct {
	Records []FileRecord
	HasMore bool
}

// NativeTagSort identifies the sort column for paginated Finder tag queries.
type NativeTagSort int

const (
	NativeTagSortName NativeTagSort = iota
	NativeTagSortSize
	NativeTagSortModified
)

const currentSchemaVersion = 14

// Open creates or opens the SQLite index database at dbPath and runs schema migrations.
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, err
		}
	}
	dsn := dbPath
	if dbPath != ":memory:" {
		// Avoid forcing PRAGMA journal_mode(WAL) on every connection open when already migrated,
		// because journal_mode(WAL) acquires a write lock and can block behind checkpoints or other readers.
		dsn = "file:" + dbPath + sqliteWriteParams
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &Store{db: db, readDB: db}
	if err := s.migrate(dbPath != ":memory:"); err != nil {
		db.Close()
		return nil, err
	}

	if dbPath != ":memory:" {
		readDSN := "file:" + dbPath + sqliteReadParams
		rdb, err := sql.Open("sqlite", readDSN)
		if err != nil {
			db.Close()
			return nil, err
		}
		rdb.SetMaxOpenConns(2)
		rdb.SetMaxIdleConns(2)
		s.readDB = rdb
	}
	return s, nil
}

func (s *Store) Close() error {
	var rErr error
	if s.readDB != nil && s.readDB != s.db {
		rErr = s.readDB.Close()
	}
	wErr := s.db.Close()
	if wErr != nil {
		return wErr
	}
	return rErr
}

func (s *Store) migrate(fileBacked bool) error {
	var userVer int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&userVer); err == nil && userVer >= currentSchemaVersion {
		return nil
	}

	if fileBacked {
		if _, err := s.db.Exec(`PRAGMA journal_mode = WAL;`); err != nil {
			return fmt.Errorf("enable WAL mode: %w", err)
		}
	}

	stmts := []string{
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS files (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			host_id       TEXT NOT NULL DEFAULT 'local',
			path          TEXT NOT NULL,
			parent_path   TEXT NOT NULL,
			name          TEXT NOT NULL,
			ext           TEXT NOT NULL DEFAULT '',
			is_dir        INTEGER NOT NULL DEFAULT 0,
			size          INTEGER NOT NULL DEFAULT 0,
			mtime_ns      INTEGER NOT NULL DEFAULT 0,
			ctime_ns      INTEGER NOT NULL DEFAULT 0,
			mime_type     TEXT NOT NULL DEFAULT '',
			content_hash  TEXT NOT NULL DEFAULT '',
			indexed_at    INTEGER NOT NULL,
			category_id   TEXT NOT NULL DEFAULT '',
			UNIQUE(host_id, path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_files_parent ON files(host_id, parent_path);`,
		`CREATE INDEX IF NOT EXISTS idx_files_ext ON files(host_id, ext);`,
		`CREATE TABLE IF NOT EXISTS frecency (
			host_id       TEXT NOT NULL DEFAULT 'local',
			path          TEXT NOT NULL,
			score         REAL NOT NULL DEFAULT 0,
			visit_count   INTEGER NOT NULL DEFAULT 0,
			last_visit_at INTEGER NOT NULL,
			PRIMARY KEY (host_id, path)
		);`,
		`CREATE TABLE IF NOT EXISTS categories (
			id            TEXT PRIMARY KEY,
			name          TEXT NOT NULL,
			icon          TEXT NOT NULL DEFAULT '',
			is_builtin    INTEGER NOT NULL DEFAULT 1,
			sort_order    INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS file_ai_meta (
			file_id       INTEGER PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
			category_id   TEXT REFERENCES categories(id) ON DELETE SET NULL,
			summary       TEXT NOT NULL DEFAULT '',
			source        TEXT NOT NULL,
			confidence    REAL NOT NULL DEFAULT 1.0,
			is_locked     INTEGER NOT NULL DEFAULT 0,
			classified_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_file_ai_category ON file_ai_meta(category_id);`,
		`CREATE TABLE IF NOT EXISTS file_tags (
			file_id       INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			tag           TEXT NOT NULL,
			PRIMARY KEY (file_id, tag)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_file_tags_tag ON file_tags(tag);`,
		`CREATE TABLE IF NOT EXISTS file_native_tags (
			file_id       INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			tag_name      TEXT NOT NULL,
			tag_key       TEXT NOT NULL,
			color         INTEGER NOT NULL DEFAULT 0,
			ordinal       INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (file_id, tag_key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_file_native_tags_key ON file_native_tags(tag_key, file_id);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS content_fts USING fts5(
			host_id UNINDEXED,
			path UNINDEXED,
			title,
			body,
			tags,
			tokenize = 'unicode61'
		);`,
		`CREATE TABLE IF NOT EXISTS hosts (
			id            TEXT PRIMARY KEY,
			name          TEXT NOT NULL,
			kind          TEXT NOT NULL,
			endpoint      TEXT NOT NULL,
			fingerprint   TEXT NOT NULL DEFAULT '',
			last_seen_at  INTEGER NOT NULL DEFAULT 0,
			config_json   TEXT NOT NULL DEFAULT '{}'
		);`,
		`CREATE TABLE IF NOT EXISTS schema_meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS ai_jobs (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			file_id       INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			status        TEXT NOT NULL DEFAULT 'pending',
			attempts      INTEGER NOT NULL DEFAULT 0,
			last_error    TEXT NOT NULL DEFAULT '',
			updated_at    INTEGER NOT NULL,
			UNIQUE(file_id)
		);`,
		`CREATE TABLE IF NOT EXISTS transfers (
			id                TEXT PRIMARY KEY,
			direction         TEXT NOT NULL,
			source_host_id    TEXT NOT NULL,
			dest_host_id      TEXT NOT NULL,
			source_host_name  TEXT NOT NULL DEFAULT '',
			dest_host_name    TEXT NOT NULL DEFAULT '',
			display_name      TEXT NOT NULL,
			source_paths_json TEXT NOT NULL DEFAULT '[]',
			dest_dir          TEXT NOT NULL,
			status            TEXT NOT NULL,
			phase             TEXT NOT NULL DEFAULT '',
			archive_mode      INTEGER NOT NULL DEFAULT 0,
			total_files       INTEGER NOT NULL DEFAULT 0,
			completed_files   INTEGER NOT NULL DEFAULT 0,
			skipped_symlinks  INTEGER NOT NULL DEFAULT 0,
			total_bytes       INTEGER NOT NULL DEFAULT 0,
			transferred_bytes INTEGER NOT NULL DEFAULT 0,
			conflict_policy   TEXT NOT NULL DEFAULT 'overwrite',
			error_msg         TEXT NOT NULL DEFAULT '',
			checkpoint_json   TEXT NOT NULL DEFAULT '{}',
			created_at        INTEGER NOT NULL,
			updated_at        INTEGER NOT NULL,
			completed_at      INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_transfers_updated ON transfers(updated_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_transfers_hosts ON transfers(source_host_id, dest_host_id, updated_at DESC);`,
		`CREATE TABLE IF NOT EXISTS transfer_items (
			id                INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id           TEXT NOT NULL REFERENCES transfers(id) ON DELETE CASCADE,
			rel_path          TEXT NOT NULL,
			source_path       TEXT NOT NULL,
			dest_path         TEXT NOT NULL,
			is_dir            INTEGER NOT NULL DEFAULT 0,
			size              INTEGER NOT NULL DEFAULT 0,
			mode              INTEGER NOT NULL DEFAULT 0,
			mod_time_ns       INTEGER NOT NULL DEFAULT 0,
			source_etag       TEXT NOT NULL DEFAULT '',
			transferred_bytes INTEGER NOT NULL DEFAULT 0,
			status            TEXT NOT NULL DEFAULT 'pending',
			error_msg         TEXT NOT NULL DEFAULT '',
			checkpoint_json   TEXT NOT NULL DEFAULT '{}',
			UNIQUE(task_id, rel_path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_transfer_items_task ON transfer_items(task_id, status);`,
		`CREATE TABLE IF NOT EXISTS recent_opens (
			host_id   TEXT NOT NULL,
			path      TEXT NOT NULL,
			opened_at INTEGER NOT NULL,
			PRIMARY KEY (host_id, path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_recent_opens_time ON recent_opens(host_id, opened_at DESC);`,
		`CREATE TABLE IF NOT EXISTS space_items (
			id         TEXT PRIMARY KEY,
			host_id    TEXT NOT NULL,
			path       TEXT NOT NULL,
			name       TEXT NOT NULL,
			is_dir     INTEGER NOT NULL DEFAULT 0,
			added_at   INTEGER NOT NULL,
			UNIQUE(host_id, path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_space_items_added ON space_items(added_at DESC);`,
		`CREATE TABLE IF NOT EXISTS trash_records (
			trash_path    TEXT PRIMARY KEY,
			original_path TEXT NOT NULL,
			deleted_at    INTEGER NOT NULL DEFAULT 0,
			size          INTEGER NOT NULL DEFAULT 0,
			is_dir        INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS sync_configs (
			id                  TEXT PRIMARY KEY,
			source_path         TEXT NOT NULL UNIQUE,
			target_host_id      TEXT NOT NULL,
			target_host_name    TEXT NOT NULL DEFAULT '',
			target_kind         TEXT NOT NULL DEFAULT '',
			target_path         TEXT NOT NULL,
			target_display_path TEXT NOT NULL DEFAULT '',
			mode                TEXT NOT NULL DEFAULT 'realtime',
			daily_time          TEXT NOT NULL DEFAULT '02:00',
			include_rules_json  TEXT NOT NULL DEFAULT '[]',
			ignore_rules_json   TEXT NOT NULL DEFAULT '[]',
			enabled             INTEGER NOT NULL DEFAULT 1,
			created_at          INTEGER NOT NULL,
			updated_at          INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS sync_file_states (
			config_id        TEXT NOT NULL REFERENCES sync_configs(id) ON DELETE CASCADE,
			rel_path         TEXT NOT NULL,
			source_path      TEXT NOT NULL,
			last_status      TEXT NOT NULL DEFAULT '',
			last_error       TEXT NOT NULL DEFAULT '',
			last_attempt_at  INTEGER NOT NULL DEFAULT 0,
			last_success_at  INTEGER NOT NULL DEFAULT 0,
			source_size      INTEGER NOT NULL DEFAULT 0,
			source_mtime_ns  INTEGER NOT NULL DEFAULT 0,
			target_size      INTEGER NOT NULL DEFAULT 0,
			target_mtime_ns  INTEGER NOT NULL DEFAULT 0,
			failure_event    INTEGER NOT NULL DEFAULT 0,
			failure_unread   INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (config_id, rel_path)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_sync_states_path ON sync_file_states(source_path, failure_unread);`,
		`CREATE TABLE IF NOT EXISTS sync_history (
			id                  INTEGER PRIMARY KEY AUTOINCREMENT,
			config_id           TEXT NOT NULL,
			source_path         TEXT NOT NULL,
			rel_path            TEXT NOT NULL,
			file_name           TEXT NOT NULL,
			target_host_id      TEXT NOT NULL DEFAULT '',
			target_host_name    TEXT NOT NULL DEFAULT '',
			target_kind         TEXT NOT NULL DEFAULT '',
			target_display_path TEXT NOT NULL DEFAULT '',
			status              TEXT NOT NULL,
			error               TEXT NOT NULL DEFAULT '',
			completed_at        INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_sync_history_config ON sync_history(config_id, completed_at DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_sync_history_source ON sync_history(source_path, completed_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_sync_history_completed ON sync_history(completed_at DESC);`,
		`CREATE TABLE IF NOT EXISTS saved_plans (
			id                     TEXT PRIMARY KEY,
			name                   TEXT NOT NULL,
			left_host_id           TEXT NOT NULL,
			left_path              TEXT NOT NULL,
			right_host_id          TEXT NOT NULL,
			right_path             TEXT NOT NULL,
			direction              TEXT NOT NULL DEFAULT 'left-to-right',
			delete_extras          INTEGER NOT NULL DEFAULT 0,
			include_rules_json     TEXT NOT NULL DEFAULT '[]',
			exclude_rules_json     TEXT NOT NULL DEFAULT '[]',
			allow_weak             INTEGER NOT NULL DEFAULT 0,
			allow_conflicts        INTEGER NOT NULL DEFAULT 0,
			compare_hash           INTEGER NOT NULL DEFAULT 1,
			verify_retries         INTEGER NOT NULL DEFAULT 1,
			schedule_mode          TEXT NOT NULL DEFAULT 'manual',
			daily_time             TEXT NOT NULL DEFAULT '02:00',
			enabled                INTEGER NOT NULL DEFAULT 0,
			last_run_at            INTEGER NOT NULL DEFAULT 0,
			last_status            TEXT NOT NULL DEFAULT '',
			last_batch_id          TEXT NOT NULL DEFAULT '',
			last_error             TEXT NOT NULL DEFAULT '',
			last_summary_json      TEXT NOT NULL DEFAULT '{}',
			created_at             INTEGER NOT NULL,
			updated_at             INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_saved_plans_created ON saved_plans(created_at ASC, id ASC);`,
		`CREATE TABLE IF NOT EXISTS operation_logs (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			ts_ns          INTEGER NOT NULL,
			source         TEXT NOT NULL,
			host_id        TEXT NOT NULL DEFAULT '',
			path           TEXT NOT NULL DEFAULT '',
			action         TEXT NOT NULL,
			params_summary TEXT NOT NULL DEFAULT '',
			result         TEXT NOT NULL DEFAULT '',
			reason         TEXT NOT NULL DEFAULT '',
			risk_level     TEXT NOT NULL DEFAULT 'L0',
			client_name    TEXT NOT NULL DEFAULT '',
			duration_ms    INTEGER NOT NULL DEFAULT 0,
			batch_id       TEXT NOT NULL DEFAULT '',
			undoable       INTEGER NOT NULL DEFAULT 0,
			undo_of        INTEGER NOT NULL DEFAULT 0,
			undo_state     TEXT NOT NULL DEFAULT '',
			meta_json      TEXT NOT NULL DEFAULT '{}'
		);`,
		`CREATE INDEX IF NOT EXISTS idx_operation_logs_ts ON operation_logs(ts_ns DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_operation_logs_source_ts ON operation_logs(source, ts_ns DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_operation_logs_host_ts ON operation_logs(host_id, ts_ns DESC, id DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_operation_logs_batch ON operation_logs(batch_id, ts_ns ASC, id ASC);`,
		`CREATE INDEX IF NOT EXISTS idx_operation_logs_undo_of ON operation_logs(undo_of);`,
		`CREATE VIEW IF NOT EXISTS mcp_audit_logs AS
			SELECT id, ts_ns, client_name, action AS tool_name, risk_level, host_id, path,
			       result AS decision, reason, duration_ms, meta_json
			FROM operation_logs
			WHERE source = 'mcp';`,
	}

	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate failed on %q: %w", stmt[:min(48, len(stmt))], err)
		}
	}

	if err := s.migrateCategoryIndexes(); err != nil {
		return err
	}
	if err := s.migrateNativeTags(userVer); err != nil {
		return err
	}
	if err := s.migrateRetireAI(userVer); err != nil {
		return err
	}
	if err := s.migrateSemanticIndex(userVer); err != nil {
		return err
	}
	if err := s.migrateSpaceRefOnly(); err != nil {
		return err
	}
	if _, err := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, currentSchemaVersion)); err != nil {
		return fmt.Errorf("set user_version: %w", err)
	}
	return nil
}

// migrateSpaceRefOnly removes legacy managed archive rows and the old
// expiry/kind columns when upgrading a pre-1.0 staging space table.
func (s *Store) migrateSpaceRefOnly() error {
	rows, err := s.db.Query(`PRAGMA table_info(space_items)`)
	if err != nil {
		return err
	}
	hasKind := false
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "kind" {
			hasKind = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !hasKind {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmts := []string{
		`CREATE TABLE space_items_new (
			id         TEXT PRIMARY KEY,
			host_id    TEXT NOT NULL,
			path       TEXT NOT NULL,
			name       TEXT NOT NULL,
			is_dir     INTEGER NOT NULL DEFAULT 0,
			added_at   INTEGER NOT NULL,
			UNIQUE(host_id, path)
		);`,
		`INSERT OR IGNORE INTO space_items_new(id, host_id, path, name, is_dir, added_at)
			SELECT id, host_id, path, name, is_dir, added_at FROM space_items WHERE kind = 'ref' ORDER BY added_at DESC;`,
		`DROP TABLE space_items;`,
		`ALTER TABLE space_items_new RENAME TO space_items;`,
		`CREATE INDEX IF NOT EXISTS idx_space_items_added ON space_items(added_at DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) migrateNativeTags(fromVer int) error {
	hasCtime, err := s.hasColumn("files", "ctime_ns")
	if err != nil {
		return err
	}
	if !hasCtime {
		if _, err := s.db.Exec(`ALTER TABLE files ADD COLUMN ctime_ns INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add files.ctime_ns: %w", err)
		}
	}
	if fromVer > 0 && fromVer < 4 {
		var files int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&files); err != nil {
			return fmt.Errorf("count files for native tag backfill: %w", err)
		}
		if files > 0 {
			if _, err := s.db.Exec(`INSERT OR REPLACE INTO schema_meta(key, value) VALUES('native_tags_backfill', 'pending')`); err != nil {
				return fmt.Errorf("mark native tag backfill: %w", err)
			}
		}
	}
	return nil
}

// migrateRetireAI removes all legacy AI classification data once when upgrading
// from a pre-v5 database. The empty compatibility tables and columns stay in
// place for one stable release so older Alpha builds can still open the file.
func (s *Store) migrateRetireAI(fromVer int) error {
	if fromVer >= 5 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DELETE FROM file_ai_meta`,
		`DELETE FROM file_tags`,
		`DELETE FROM ai_jobs`,
		`DELETE FROM categories`,
		`UPDATE files SET category_id = ''`,
		`DELETE FROM content_fts`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("retire AI classification: %w", err)
		}
	}
	return tx.Commit()
}

// NativeTagBackfillRequired reports whether the v3 -> v4 migration still needs
// one full scan that reads Finder tags for pre-existing indexed files.
func (s *Store) NativeTagBackfillRequired(ctx context.Context) bool {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM schema_meta WHERE key = 'native_tags_backfill'`).Scan(&value)
	return err == nil && value == "pending"
}

// CompleteNativeTagBackfill clears the migration marker after a full scan.
func (s *Store) CompleteNativeTagBackfill(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO schema_meta(key, value) VALUES('native_tags_backfill', 'complete')`)
	return err
}

func (s *Store) hasColumn(table, col string) (bool, error) {
	rows, err := s.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == col {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) migrateCategoryIndexes() error {
	hasCat, err := s.hasColumn("files", "category_id")
	if err != nil {
		return err
	}
	if !hasCat {
		if _, err := s.db.Exec(`ALTER TABLE files ADD COLUMN category_id TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("add files.category_id: %w", err)
		}
		if _, err := s.db.Exec(`
			UPDATE files
			SET category_id = COALESCE((SELECT m.category_id FROM file_ai_meta m WHERE m.file_id = files.id), '')
			WHERE id IN (SELECT file_id FROM file_ai_meta WHERE category_id IS NOT NULL AND category_id != '')
		`); err != nil {
			return fmt.Errorf("backfill files.category_id: %w", err)
		}
	}

	postStmts := []string{
		`CREATE TRIGGER IF NOT EXISTS trg_file_ai_meta_insert
		 AFTER INSERT ON file_ai_meta
		 WHEN NEW.category_id IS NOT NULL AND NEW.category_id != ''
		 BEGIN
		     UPDATE files SET category_id = NEW.category_id WHERE id = NEW.file_id;
		 END;`,
		`CREATE TRIGGER IF NOT EXISTS trg_file_ai_meta_update
		 AFTER UPDATE OF category_id ON file_ai_meta
		 WHEN COALESCE(OLD.category_id, '') != COALESCE(NEW.category_id, '')
		 BEGIN
		     UPDATE files SET category_id = COALESCE(NEW.category_id, '') WHERE id = NEW.file_id;
		 END;`,
		`CREATE TRIGGER IF NOT EXISTS trg_file_ai_meta_delete
		 AFTER DELETE ON file_ai_meta
		 WHEN OLD.category_id IS NOT NULL AND OLD.category_id != ''
		 BEGIN
		     UPDATE files SET category_id = '' WHERE id = OLD.file_id;
		 END;`,
		`CREATE INDEX IF NOT EXISTS idx_files_cat_mtime ON files(category_id, mtime_ns DESC, id DESC) WHERE category_id != '';`,
		`CREATE INDEX IF NOT EXISTS idx_files_cat_name ON files(category_id, name COLLATE NOCASE ASC, id ASC) WHERE category_id != '';`,
		`CREATE INDEX IF NOT EXISTS idx_files_cat_size ON files(category_id, size DESC, id DESC) WHERE category_id != '';`,
		`CREATE INDEX IF NOT EXISTS idx_files_host_cat_mtime ON files(host_id, category_id, mtime_ns DESC, id DESC) WHERE category_id != '';`,
		`CREATE INDEX IF NOT EXISTS idx_files_host_cat_name ON files(host_id, category_id, name COLLATE NOCASE ASC, id ASC) WHERE category_id != '';`,
		`CREATE INDEX IF NOT EXISTS idx_files_host_cat_size ON files(host_id, category_id, size DESC, id DESC) WHERE category_id != '';`,
	}
	for _, stmt := range postStmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate category index failed on %q: %w", stmt[:min(48, len(stmt))], err)
		}
	}

	return nil
}

// UpsertFiles inserts or updates a batch of file metadata records in one transaction.
func (s *Store) UpsertFiles(ctx context.Context, records []FileRecord) error {
	if len(records) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	fileStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO files(host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, ctime_ns, mime_type, content_hash, indexed_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host_id, path) DO UPDATE SET
			parent_path = excluded.parent_path,
			name = excluded.name,
			ext = excluded.ext,
			is_dir = excluded.is_dir,
			size = excluded.size,
			mtime_ns = excluded.mtime_ns,
			ctime_ns = excluded.ctime_ns,
			mime_type = excluded.mime_type,
			indexed_at = excluded.indexed_at
		RETURNING id
	`)
	if err != nil {
		return err
	}
	defer fileStmt.Close()

	clearNativeStmt, err := tx.PrepareContext(ctx, `DELETE FROM file_native_tags WHERE file_id = ?`)
	if err != nil {
		return err
	}
	defer clearNativeStmt.Close()
	nativeStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO file_native_tags(file_id, tag_name, tag_key, color, ordinal)
		VALUES(?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer nativeStmt.Close()

	for _, r := range records {
		if r.NativeTagsKnown {
			if err := nativetag.Validate(r.NativeTags); err != nil {
				return fmt.Errorf("invalid native tags for %s: %w", r.Path, err)
			}
		}
		isDir := 0
		if r.IsDir {
			isDir = 1
		}
		var fileID int64
		if err := fileStmt.QueryRowContext(
			ctx,
			r.HostID, r.Path, r.ParentPath, r.Name, r.Ext, isDir, r.Size, r.ModTimeNs, r.CtimeNs, r.MimeType, r.ContentHash, r.IndexedAt,
		).Scan(&fileID); err != nil {
			return err
		}
		if r.NativeTagsKnown {
			if _, err := clearNativeStmt.ExecContext(ctx, fileID); err != nil {
				return err
			}
			for i, tag := range r.NativeTags {
				name := strings.TrimSpace(tag.Name)
				if _, err := nativeStmt.ExecContext(ctx, fileID, name, nativetag.Key(name), int(tag.Color), i); err != nil {
					return err
				}
			}
		}
	}

	return tx.Commit()
}

// EnsureFile ensures a file row exists in SQLite and returns its file_id.
func (s *Store) EnsureFile(ctx context.Context, r FileRecord) (int64, error) {
	isDir := 0
	if r.IsDir {
		isDir = 1
	}
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO files(host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, ctime_ns, mime_type, content_hash, indexed_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host_id, path) DO UPDATE SET
			size = excluded.size,
			mtime_ns = excluded.mtime_ns,
			ctime_ns = excluded.ctime_ns,
			indexed_at = excluded.indexed_at
		RETURNING id
	`, r.HostID, r.Path, r.ParentPath, r.Name, r.Ext, isDir, r.Size, r.ModTimeNs, r.CtimeNs, r.MimeType, r.ContentHash, r.IndexedAt).Scan(&id)
	return id, err
}

// GetFileByPath looks up a single file record along with its Finder tags.
func (s *Store) GetFileByPath(ctx context.Context, hostID, path string) (FileRecord, bool, error) {
	var r FileRecord
	var isDir int
	err := s.readDB.QueryRowContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash
		FROM files f
		WHERE f.host_id = ? AND f.path = ?
	`, hostID, path).Scan(
		&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash,
	)
	if err == sql.ErrNoRows {
		return FileRecord{}, false, nil
	}
	if err != nil {
		return FileRecord{}, false, err
	}
	r.IsDir = isDir == 1
	tagMap, err := s.loadNativeTagsForIDs(ctx, []int64{r.ID})
	if err != nil {
		return FileRecord{}, false, err
	}
	r.NativeTags = tagMap[r.ID]
	r.NativeTagsKnown = true
	return r, true, nil
}

func (s *Store) loadNativeTagsForIDs(ctx context.Context, ids []int64) (map[int64][]provider.NativeTag, error) {
	out := make(map[int64][]provider.NativeTag, len(ids))
	for start := 0; start < len(ids); start += 400 {
		end := min(start+400, len(ids))
		chunk := ids[start:end]
		if len(chunk) == 0 {
			continue
		}
		placeholders := strings.TrimRight(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := s.readDB.QueryContext(ctx, `
			SELECT file_id, tag_name, color
			FROM file_native_tags
			WHERE file_id IN (`+placeholders+`)
			ORDER BY file_id, ordinal
		`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var fid int64
			var tag provider.NativeTag
			if err := rows.Scan(&fid, &tag.Name, &tag.Color); err != nil {
				rows.Close()
				return nil, err
			}
			out[fid] = append(out[fid], tag)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// UpdateFileContentHash saves the extracted content hash to skip unchanged files on future scans.
func (s *Store) UpdateFileContentHash(ctx context.Context, fileID int64, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET content_hash = ? WHERE id = ?`, hash, fileID)
	return err
}

func hasWindowsVolume(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func cleanWindowsIndexPath(p string) string {
	slash := strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(slash, "//") {
		cleaned := path.Clean("/" + strings.TrimLeft(slash, "/"))
		if cleaned == "/" {
			return `\\`
		}
		return `\` + strings.ReplaceAll(cleaned, "/", `\`)
	}
	if hasWindowsVolume(slash) {
		vol := slash[:2]
		rest := slash[2:]
		if rest == "" || rest == "/" {
			return vol + `\`
		}
		cleaned := path.Clean("/" + strings.TrimLeft(rest, "/"))
		if cleaned == "/" {
			return vol + `\`
		}
		return vol + strings.ReplaceAll(cleaned, "/", `\`)
	}
	return strings.ReplaceAll(path.Clean(slash), "/", `\`)
}

// cleanIndexPath cleans a path stored in the index without assuming the host OS
// matches the process OS. Windows paths (drive letters or backslashes) keep
// Windows separators; POSIX remote paths keep forward slashes even when the
// process itself runs on Windows.
func cleanIndexPath(p string) string {
	if hasWindowsVolume(p) || strings.ContainsRune(p, '\\') {
		return cleanWindowsIndexPath(p)
	}
	return path.Clean(p)
}

const subtreeWhere = `host_id = ? AND (path = ? OR substr(path, 1, length(?)) = ? OR substr(path, 1, length(?)) = ?)`
const windowsSubtreeWhere = `host_id = ? AND (lower(path) = lower(?) OR substr(lower(path), 1, length(?)) = lower(?) OR substr(lower(path), 1, length(?)) = lower(?))`

// subtreeArgs returns the SQL arguments for a literal path plus its "/" and "\"
// child prefixes. substr matching keeps "_" and "%" literal, unlike LIKE.
func subtreeArgs(hostID, clean string) []any {
	trimmed := strings.TrimRight(clean, `/\`)
	slashPrefix := trimmed + "/"
	backslashPrefix := trimmed + `\`
	return []any{hostID, clean, slashPrefix, slashPrefix, backslashPrefix, backslashPrefix}
}

func subtreeQuery(clean string) string {
	if hasWindowsVolume(clean) || strings.ContainsRune(clean, '\\') {
		return windowsSubtreeWhere
	}
	return subtreeWhere
}

// DeletePath removes a file or directory subtree from the index, full-text table, and frecency cache.
func (s *Store) DeletePath(ctx context.Context, hostID, path string) error {
	clean := cleanIndexPath(path)
	where := subtreeQuery(clean)
	args := subtreeArgs(hostID, clean)
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE `+where, args...)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM content_fts WHERE `+where, args...)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM semantic_chunks WHERE `+where, args...)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM semantic_files WHERE `+where, args...)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM frecency WHERE `+where, args...)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM recent_opens WHERE `+where, args...)
	return err
}

// PruneStale removes entries under root whose indexed_at is older than scanStart.
func (s *Store) PruneStale(ctx context.Context, hostID, root string, scanStart int64) error {
	clean := cleanIndexPath(root)
	args := append(subtreeArgs(hostID, clean), scanStart)
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE `+subtreeQuery(clean)+` AND indexed_at < ?`, args...)
	return err
}

// ListFileFingerprints returns existing size/mtime/is_dir metadata for all indexed paths under root.
// Used by the indexer for diff-based incremental scans that avoid rewriting unchanged rows.
func (s *Store) ListFileFingerprints(ctx context.Context, hostID, root string) (map[string]FileFingerprint, error) {
	clean := cleanIndexPath(root)
	args := subtreeArgs(hostID, clean)
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT path, size, mtime_ns, ctime_ns, is_dir
		FROM files
		WHERE `+subtreeQuery(clean), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]FileFingerprint)
	for rows.Next() {
		var p string
		var fp FileFingerprint
		var isDir int
		if err := rows.Scan(&p, &fp.Size, &fp.ModTimeNs, &fp.CtimeNs, &isDir); err != nil {
			return nil, err
		}
		fp.IsDir = isDir == 1
		out[p] = fp
	}
	return out, rows.Err()
}

// DeletePathsBatch removes a list of exact file/directory paths in batched transactions.
func (s *Store) DeletePathsBatch(ctx context.Context, hostID string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	const batchSize = 500
	for start := 0; start < len(paths); start += batchSize {
		end := min(start+batchSize, len(paths))
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		delFile, err := tx.PrepareContext(ctx, `DELETE FROM files WHERE host_id = ? AND path = ?`)
		if err != nil {
			tx.Rollback()
			return err
		}
		delFTS, err := tx.PrepareContext(ctx, `DELETE FROM content_fts WHERE host_id = ? AND path = ?`)
		if err != nil {
			delFile.Close()
			tx.Rollback()
			return err
		}
		delSemanticChunks, err := tx.PrepareContext(ctx, `DELETE FROM semantic_chunks WHERE host_id = ? AND path = ?`)
		if err != nil {
			delFile.Close()
			delFTS.Close()
			tx.Rollback()
			return err
		}
		delSemanticFiles, err := tx.PrepareContext(ctx, `DELETE FROM semantic_files WHERE host_id = ? AND path = ?`)
		if err != nil {
			delFile.Close()
			delFTS.Close()
			delSemanticChunks.Close()
			tx.Rollback()
			return err
		}
		for _, p := range paths[start:end] {
			if _, err := delFile.ExecContext(ctx, hostID, p); err != nil {
				delFile.Close()
				delFTS.Close()
				delSemanticChunks.Close()
				delSemanticFiles.Close()
				tx.Rollback()
				return err
			}
			_, _ = delFTS.ExecContext(ctx, hostID, p)
			_, _ = delSemanticChunks.ExecContext(ctx, hostID, p)
			_, _ = delSemanticFiles.ExecContext(ctx, hostID, p)
		}
		delFile.Close()
		delFTS.Close()
		delSemanticChunks.Close()
		delSemanticFiles.Close()
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// LoadAllPaths loads all indexed files for building the fast in-memory fuzzy search index.
func (s *Store) LoadAllPaths(ctx context.Context) ([]FileRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash
		FROM files f
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FileRecord
	idToIdx := make(map[int64]int)
	for rows.Next() {
		var r FileRecord
		var isDir int
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash); err != nil {
			return nil, err
		}
		r.IsDir = isDir == 1
		r.NativeTagsKnown = true
		idToIdx[r.ID] = len(out)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	nativeRows, err := s.readDB.QueryContext(ctx, `
		SELECT file_id, tag_name, color
		FROM file_native_tags
		ORDER BY file_id, ordinal
	`)
	if err != nil {
		return nil, err
	}
	defer nativeRows.Close()
	for nativeRows.Next() {
		var fid int64
		var tag provider.NativeTag
		if err := nativeRows.Scan(&fid, &tag.Name, &tag.Color); err != nil {
			return nil, err
		}
		if idx, ok := idToIdx[fid]; ok {
			out[idx].NativeTags = append(out[idx].NativeTags, tag)
		}
	}
	return out, nativeRows.Err()
}

// ListFilesUnderPrefix returns non-directory files under a root directory for content extraction.
func (s *Store) ListFilesUnderPrefix(ctx context.Context, hostID, rootDir string, limit int) ([]FileRecord, error) {
	if limit <= 0 {
		limit = 2000
	}
	clean := strings.TrimRight(cleanIndexPath(rootDir), `/\`)
	slashPrefix := clean + "/"
	backslashPrefix := clean + `\`
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash
		FROM files f
		WHERE f.host_id = ? AND f.is_dir = 0
			AND (substr(f.path, 1, length(?)) = ? OR substr(f.path, 1, length(?)) = ?)
		ORDER BY f.mtime_ns DESC
		LIMIT ?
	`, hostID, slashPrefix, slashPrefix, backslashPrefix, backslashPrefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FileRecord
	for rows.Next() {
		var r FileRecord
		var isDir int
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash); err != nil {
			return nil, err
		}
		r.IsDir = isDir == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// RecordVisit bumps the frecency score for a visited directory or file.
func (s *Store) RecordVisit(ctx context.Context, hostID, path string) error {
	now := time.Now().Unix()
	var prevScore float64
	var prevCount int
	var lastVisit int64
	err := s.db.QueryRowContext(ctx, `SELECT score, visit_count, last_visit_at FROM frecency WHERE host_id = ? AND path = ?`, hostID, path).
		Scan(&prevScore, &prevCount, &lastVisit)
	if err == sql.ErrNoRows {
		_, err = s.db.ExecContext(ctx, `INSERT INTO frecency(host_id, path, score, visit_count, last_visit_at) VALUES(?, ?, 1.0, 1, ?)`, hostID, path, now)
		return err
	}
	if err != nil {
		return err
	}
	days := float64(max(0, now-lastVisit)) / 86400.0
	decayed := prevScore * math.Pow(0.5, days/7.0)
	newScore := decayed + 1.0
	_, err = s.db.ExecContext(ctx, `UPDATE frecency SET score = ?, visit_count = ?, last_visit_at = ? WHERE host_id = ? AND path = ?`,
		newScore, prevCount+1, now, hostID, path)
	return err
}

// LoadFrecency returns a map of "hostID\x00path" -> decayed frecency score.
func (s *Store) LoadFrecency(ctx context.Context) (map[string]float64, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT host_id, path, score, last_visit_at FROM frecency`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().Unix()
	out := make(map[string]float64)
	for rows.Next() {
		var hostID, path string
		var score float64
		var lastVisit int64
		if err := rows.Scan(&hostID, &path, &score, &lastVisit); err != nil {
			return nil, err
		}
		days := float64(max(0, now-lastVisit)) / 86400.0
		out[hostID+"\x00"+path] = score * math.Pow(0.5, days/7.0)
	}
	return out, rows.Err()
}

// ListNativeTagsForHost returns live Finder tag counts from the current host index.
func (s *Store) ListNativeTagsForHost(ctx context.Context, hostID string) ([]NativeTagSummary, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT nt.tag_key, MIN(nt.tag_name), MIN(nt.color), COUNT(DISTINCT nt.color), COUNT(DISTINCT f.id)
		FROM file_native_tags nt
		INNER JOIN files f ON f.id = nt.file_id
		WHERE f.host_id = ?
		GROUP BY nt.tag_key
		ORDER BY MIN(nt.tag_name) COLLATE NOCASE ASC
	`, hostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NativeTagSummary
	for rows.Next() {
		var item NativeTagSummary
		var colorCount int
		if err := rows.Scan(&item.Key, &item.Name, &item.Color, &colorCount, &item.Count); err != nil {
			return nil, err
		}
		item.Mixed = colorCount > 1
		out = append(out, item)
	}
	return out, rows.Err()
}

// NativeTagColorForHost returns the most common color used for a tag on a host.
// Ties resolve to the lowest Finder color number, as required for deterministic edits.
func (s *Store) NativeTagColorForHost(ctx context.Context, hostID, tagKey string) (uint8, bool, error) {
	var color uint8
	err := s.readDB.QueryRowContext(ctx, `
		SELECT nt.color
		FROM file_native_tags nt
		INNER JOIN files f ON f.id = nt.file_id
		WHERE f.host_id = ? AND nt.tag_key = ?
		GROUP BY nt.color
		ORDER BY COUNT(*) DESC, nt.color ASC
		LIMIT 1
	`, hostID, strings.ToLower(strings.TrimSpace(tagKey))).Scan(&color)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return color, true, nil
}

// FilesByNativeTagPage returns one page of items carrying a Finder tag on a host.
func (s *Store) FilesByNativeTagPage(ctx context.Context, opts NativeTagPageOptions) (NativeTagPageResult, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := max(opts.Offset, 0)
	orderClause := `f.name COLLATE NOCASE ASC, f.id ASC`
	switch opts.SortBy {
	case NativeTagSortSize:
		orderClause = `f.size ASC, f.id ASC`
		if opts.SortDesc {
			orderClause = `f.size DESC, f.id DESC`
		}
	case NativeTagSortModified:
		orderClause = `f.mtime_ns ASC, f.id ASC`
		if opts.SortDesc {
			orderClause = `f.mtime_ns DESC, f.id DESC`
		}
	default:
		if opts.SortDesc {
			orderClause = `f.name COLLATE NOCASE DESC, f.id DESC`
		}
	}

	where := `f.host_id = ? AND nt.tag_key = ?`
	args := []any{opts.HostID, strings.ToLower(strings.TrimSpace(opts.TagKey))}
	if q := strings.TrimSpace(opts.Filter); q != "" {
		pattern := "%" + escapeLikePattern(q) + "%"
		where += ` AND (f.name LIKE ? ESCAPE '\' OR f.parent_path LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	args = append(args, limit+1, offset)
	query := fmt.Sprintf(`
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash
		FROM files f
		INNER JOIN file_native_tags nt ON nt.file_id = f.id
		WHERE %s
		ORDER BY %s
		LIMIT ? OFFSET ?
	`, where, orderClause)
	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return NativeTagPageResult{}, err
	}
	defer rows.Close()
	var out []FileRecord
	for rows.Next() {
		var r FileRecord
		var isDir int
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash); err != nil {
			return NativeTagPageResult{}, err
		}
		r.IsDir = isDir == 1
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return NativeTagPageResult{}, err
	}
	ids := make([]int64, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	nativeMap, err := s.loadNativeTagsForIDs(ctx, ids)
	if err != nil {
		return NativeTagPageResult{}, err
	}
	for i := range out {
		out[i].NativeTags = nativeMap[out[i].ID]
		out[i].NativeTagsKnown = true
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return NativeTagPageResult{Records: out, HasMore: hasMore}, nil
}

// SyncNativeTags remembers known tagged items and refreshes their Finder tags.
// It batch-loads currently tagged rows in one read pass and only opens a write
// transaction when a tag actually changed; the common all-untagged directory
// costs no writes and no per-file SQL queries.
func (s *Store) SyncNativeTags(ctx context.Context, hostID string, records []FileRecord) ([]FileRecord, error) {
	if len(records) == 0 {
		return nil, nil
	}
	known := make([]FileRecord, 0, len(records))
	for _, r := range records {
		if !r.NativeTagsKnown {
			continue
		}
		if err := nativetag.Validate(r.NativeTags); err != nil {
			return nil, fmt.Errorf("invalid native tags for %s: %w", r.Path, err)
		}
		known = append(known, r)
	}
	if len(known) == 0 {
		return nil, nil
	}

	// Load current tags only for files that already have at least one tag row.
	existingTags := make(map[string][]provider.NativeTag)
	existingIDs := make(map[string]int64)
	seenPath := make(map[string]struct{}, len(known))
	paths := make([]string, 0, len(known))
	for _, r := range known {
		if _, ok := seenPath[r.Path]; ok {
			continue
		}
		seenPath[r.Path] = struct{}{}
		paths = append(paths, r.Path)
	}
	const tagQueryChunk = 500
	for start := 0; start < len(paths); start += tagQueryChunk {
		end := start + tagQueryChunk
		if end > len(paths) {
			end = len(paths)
		}
		chunk := paths[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, 0, len(chunk)+1)
		args = append(args, hostID)
		for i, p := range chunk {
			placeholders[i] = "?"
			args = append(args, p)
		}
		query := "SELECT f.id, f.path, t.tag_name, t.color FROM files f JOIN file_native_tags t ON t.file_id = f.id WHERE f.host_id = ? AND f.path IN (" + strings.Join(placeholders, ",") + ") ORDER BY f.id, t.ordinal"
		rows, err := s.readDB.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var fid int64
			var path string
			var tagName sql.NullString
			var color sql.NullInt64
			if err := rows.Scan(&fid, &path, &tagName, &color); err != nil {
				rows.Close()
				return nil, err
			}
			if !tagName.Valid {
				continue
			}
			existingIDs[path] = fid
			existingTags[path] = append(existingTags[path], provider.NativeTag{Name: tagName.String, Color: uint8(color.Int64)})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}

	var (
		tx           *sql.Tx
		rememberStmt *sql.Stmt
		clearStmt    *sql.Stmt
		insertStmt   *sql.Stmt
		changedPaths []string
	)
	cleanup := func() {
		if rememberStmt != nil {
			_ = rememberStmt.Close()
		}
		if clearStmt != nil {
			_ = clearStmt.Close()
		}
		if insertStmt != nil {
			_ = insertStmt.Close()
		}
		if tx != nil {
			_ = tx.Rollback()
		}
	}
	ensureTx := func() error {
		if tx != nil {
			return nil
		}
		var err error
		tx, err = s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		rememberStmt, err = tx.PrepareContext(ctx, "INSERT INTO files(host_id, path, parent_path, name, is_dir, size, indexed_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(host_id, path) DO UPDATE SET path = excluded.path RETURNING id")
		if err != nil {
			return err
		}
		clearStmt, err = tx.PrepareContext(ctx, "DELETE FROM file_native_tags WHERE file_id = ?")
		if err != nil {
			return err
		}
		insertStmt, err = tx.PrepareContext(ctx, "INSERT INTO file_native_tags(file_id, tag_name, tag_key, color, ordinal) VALUES(?, ?, ?, ?, ?)")
		return err
	}
	for _, r := range known {
		current := existingTags[r.Path]
		if nativeTagsEqual(current, r.NativeTags) {
			continue
		}
		if len(r.NativeTags) == 0 {
			fid, ok := existingIDs[r.Path]
			if !ok {
				continue
			}
			if err := ensureTx(); err != nil {
				cleanup()
				return nil, err
			}
			if _, err := clearStmt.ExecContext(ctx, fid); err != nil {
				cleanup()
				return nil, err
			}
			delete(existingTags, r.Path)
			changedPaths = append(changedPaths, r.Path)
			continue
		}
		if err := ensureTx(); err != nil {
			cleanup()
			return nil, err
		}
		var fileID int64
		if fid, ok := existingIDs[r.Path]; ok {
			fileID = fid
		} else {
			if err := rememberStmt.QueryRowContext(ctx, hostID, r.Path, filepath.Dir(r.Path), r.Name, r.IsDir, r.Size, time.Now().Unix()).Scan(&fileID); err != nil {
				cleanup()
				return nil, err
			}
			existingIDs[r.Path] = fileID
		}
		if _, err := clearStmt.ExecContext(ctx, fileID); err != nil {
			cleanup()
			return nil, err
		}
		for i, tag := range r.NativeTags {
			name := strings.TrimSpace(tag.Name)
			if _, err := insertStmt.ExecContext(ctx, fileID, name, nativetag.Key(name), int(tag.Color), i); err != nil {
				cleanup()
				return nil, err
			}
		}
		existingTags[r.Path] = append([]provider.NativeTag(nil), r.NativeTags...)
		changedPaths = append(changedPaths, r.Path)
	}
	if tx == nil {
		return nil, nil
	}
	if err := rememberStmt.Close(); err != nil {
		cleanup()
		return nil, err
	}
	rememberStmt = nil
	if err := clearStmt.Close(); err != nil {
		cleanup()
		return nil, err
	}
	clearStmt = nil
	if err := insertStmt.Close(); err != nil {
		cleanup()
		return nil, err
	}
	insertStmt = nil
	if err := tx.Commit(); err != nil {
		cleanup()
		return nil, err
	}
	tx = nil
	out := make([]FileRecord, 0, len(changedPaths))
	for _, path := range changedPaths {
		if rec, ok, err := s.GetFileByPath(ctx, hostID, path); err == nil && ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

func nativeTagsEqual(a, b []provider.NativeTag) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ReplaceNativeTagsByPath updates Finder tags for a single indexed path.
func (s *Store) ReplaceNativeTagsByPath(ctx context.Context, hostID, path string, tags []provider.NativeTag) (bool, error) {
	if err := nativetag.Validate(tags); err != nil {
		return false, err
	}
	var fileID int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM files WHERE host_id = ? AND path = ?`, hostID, path).Scan(&fileID); err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_native_tags WHERE file_id = ?`, fileID); err != nil {
		return false, err
	}
	for i, tag := range tags {
		name := strings.TrimSpace(tag.Name)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO file_native_tags(file_id, tag_name, tag_key, color, ordinal)
			VALUES(?, ?, ?, ?, ?)
		`, fileID, name, nativetag.Key(name), int(tag.Color), i); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// UpsertContentFTS updates the full-text index entry for a file.
func (s *Store) UpsertContentFTS(ctx context.Context, hostID, path, title, body string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_fts WHERE host_id = ? AND path = ?`, hostID, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_fts(host_id, path, title, body) VALUES(?, ?, ?, ?)`, hostID, path, title, body); err != nil {
		return err
	}
	return tx.Commit()
}

// SearchContent queries the FTS5 content table.
func (s *Store) SearchContent(ctx context.Context, query string, limit int) ([]ContentHit, error) {
	if limit <= 0 {
		limit = 50
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	scopedQuery := "{title body} : (" + q + ")"
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT host_id, path, title, snippet(content_fts, 3, '[', ']', '...', 12), bm25(content_fts)
		FROM content_fts
		WHERE content_fts MATCH ?
		ORDER BY bm25(content_fts)
		LIMIT ?
	`, scopedQuery, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hits []ContentHit
	for rows.Next() {
		var h ContentHit
		if err := rows.Scan(&h.HostID, &h.Path, &h.Title, &h.Snippet, &h.Rank); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// HostRecord mirrors a row in the `hosts` table for persisted remote daemons and SSH servers.
type HostRecord struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"` // "daemon" | "ssh"
	Endpoint    string `json:"endpoint"`
	Fingerprint string `json:"fingerprint"`
	LastSeenAt  int64  `json:"lastSeenAt"`
	ConfigJSON  string `json:"configJson"`
}

// UpsertHost saves or updates a remote host configuration.
func (s *Store) UpsertHost(ctx context.Context, h HostRecord) error {
	if h.ConfigJSON == "" {
		h.ConfigJSON = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO hosts(id, name, kind, endpoint, fingerprint, last_seen_at, config_json)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			kind = excluded.kind,
			endpoint = excluded.endpoint,
			fingerprint = excluded.fingerprint,
			last_seen_at = excluded.last_seen_at,
			config_json = excluded.config_json
	`, h.ID, h.Name, h.Kind, h.Endpoint, h.Fingerprint, h.LastSeenAt, h.ConfigJSON)
	return err
}

// ListHosts returns all persisted remote hosts.
func (s *Store) ListHosts(ctx context.Context) ([]HostRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT id, name, kind, endpoint, fingerprint, last_seen_at, config_json FROM hosts ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HostRecord
	for rows.Next() {
		var h HostRecord
		if err := rows.Scan(&h.ID, &h.Name, &h.Kind, &h.Endpoint, &h.Fingerprint, &h.LastSeenAt, &h.ConfigJSON); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// DeleteHost removes a remote host and its cached offline metadata snapshot.
func (s *Store) DeleteHost(ctx context.Context, hostID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE host_id = ?`, hostID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_fts WHERE host_id = ?`, hostID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_chunks WHERE host_id = ?`, hostID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM semantic_files WHERE host_id = ?`, hostID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM hosts WHERE id = ?`, hostID); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceHostSnapshot replaces the cached offline metadata snapshot for a remote host in one transaction.
func (s *Store) ReplaceHostSnapshot(ctx context.Context, hostID string, records []FileRecord) error {
	if hostID == "" || hostID == "local" {
		return fmt.Errorf("refusing to replace snapshot for host %q", hostID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE host_id = ?`, hostID); err != nil {
		return err
	}
	fileStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO files(host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, ctime_ns, mime_type, content_hash, indexed_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?)
		RETURNING id
	`)
	if err != nil {
		return err
	}
	defer fileStmt.Close()

	nativeStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO file_native_tags(file_id, tag_name, tag_key, color, ordinal)
		VALUES(?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer nativeStmt.Close()

	now := time.Now().Unix()
	for _, r := range records {
		if err := nativetag.Validate(r.NativeTags); err != nil {
			return fmt.Errorf("invalid native tags for %s: %w", r.Path, err)
		}
		isDir := 0
		if r.IsDir {
			isDir = 1
		}
		var fid int64
		if err := fileStmt.QueryRowContext(ctx, hostID, r.Path, r.ParentPath, r.Name, r.Ext, isDir, r.Size, r.ModTimeNs, r.CtimeNs, r.MimeType, now).Scan(&fid); err != nil {
			return err
		}
		for i, tag := range r.NativeTags {
			name := strings.TrimSpace(tag.Name)
			if _, err := nativeStmt.ExecContext(ctx, fid, name, nativetag.Key(name), int(tag.Color), i); err != nil {
				return err
			}
		}
	}
	_, _ = tx.ExecContext(ctx, `UPDATE hosts SET last_seen_at = ? WHERE id = ?`, now, hostID)
	return tx.Commit()
}

// TotalFiles returns the count of indexed entries for a host.
func (s *Store) TotalFiles(ctx context.Context, hostID string) int {
	var n int
	_ = s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE host_id = ?`, hostID).Scan(&n)
	return n
}

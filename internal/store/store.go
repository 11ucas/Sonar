package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
)

// FileRecord mirrors a row in the `files` table joined with optional AI metadata.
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
	CategoryID  string
	Summary     string
	AISource    string
	IsLocked    bool
	Tags        []string
	NativeTags  []provider.NativeTag
	// NativeTagsKnown distinguishes an authoritative empty tag list from "not observed".
	NativeTagsKnown bool
}

// AIMeta holds classification metadata for a single file.
type AIMeta struct {
	FileID       int64
	CategoryID   string
	Summary      string
	Source       string // "rule" | "local_llm" | "cloud_llm" | "manual"
	Confidence   float64
	IsLocked     bool
	Tags         []string
	ClassifiedAt int64
}

// AIJob represents a queued file awaiting background classification.
type AIJob struct {
	JobID      int64
	FileID     int64
	HostID     string
	Path       string
	Name       string
	Ext        string
	Size       int64
	ModTimeNs  int64
	Attempts   int
	IsLocked   bool
	CategoryID string
}

// AIQueueStats summarizes the background AI job queue state.
type AIQueueStats struct {
	Pending int
	Running int
	Done    int
	Failed  int
	Skipped int
}

// Category represents a sidebar AI/rule category with its item count.
type Category struct {
	ID        string
	Name      string
	Icon      string
	IsBuiltin bool
	SortOrder int
	Count     int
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
	SortBy   CategorySort
	SortDesc bool
	Offset   int
	Limit    int
}

type NativeTagPageResult struct {
	Records []FileRecord
	HasMore bool
}

// CategorySort identifies the sort column for paginated AI category queries.
type CategorySort int

const (
	CategorySortName CategorySort = iota
	CategorySortSize
	CategorySortModified
)

// CategoryPageOptions configures a paginated, indexed category file query.
type CategoryPageOptions struct {
	HostID     string
	CategoryID string
	Filter     string
	SortBy     CategorySort
	SortDesc   bool
	Offset     int
	Limit      int
}

// CategoryPageResult holds one page of category files and whether more pages exist.
type CategoryPageResult struct {
	Records []FileRecord
	HasMore bool
}

const currentSchemaVersion = 5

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
		rdb.SetMaxOpenConns(4)
		rdb.SetMaxIdleConns(4)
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
	}

	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate failed on %q: %w", stmt[:min(48, len(stmt))], err)
		}
	}

	if err := s.migrateCategoryIndexes(userVer); err != nil {
		return err
	}
	if err := s.migrateNativeTags(userVer); err != nil {
		return err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	for _, cat := range BuiltinCategories() {
		_, err := tx.Exec(
			`INSERT OR IGNORE INTO categories(id, name, icon, is_builtin, sort_order) VALUES(?, ?, ?, 1, ?)`,
			cat.ID, cat.Name, cat.Icon, cat.SortOrder,
		)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := s.db.Exec(fmt.Sprintf(`PRAGMA user_version = %d;`, currentSchemaVersion)); err != nil {
		return fmt.Errorf("set user_version: %w", err)
	}
	return nil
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

func (s *Store) migrateCategoryIndexes(fromVer int) error {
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

	// v3 cleanup: strip auto-rule categories from hidden/worktree/cache/dependency noise paths
	// while preserving user-locked manual overrides and LLM classifications.
	if fromVer > 0 && fromVer < 3 {
		if _, err := s.db.Exec(`
			DELETE FROM file_ai_meta
			WHERE is_locked = 0 AND source = 'rule' AND file_id IN (
				SELECT id FROM files
				WHERE path LIKE '%/.%'
				   OR path LIKE '%/worktrees/%'
				   OR path LIKE '%/node_modules/%'
				   OR path LIKE '%/vendor/%'
				   OR path LIKE '%/bower_components/%'
				   OR path LIKE '%/site-packages/%'
				   OR path LIKE '%/go/pkg/mod/%'
				   OR path LIKE '%/Library/%'
				   OR path LIKE '%/Caches/%'
				   OR path LIKE '%/CachedData/%'
				   OR path LIKE '%/DerivedData/%'
				   OR path LIKE '%/Pods/%'
				   OR path LIKE '%/Trash/%'
				   OR path LIKE '%/__pycache__/%'
			)
		`); err != nil {
			return fmt.Errorf("prune noisy rule categories: %w", err)
		}
	}
	return nil
}

// UpsertFiles inserts or updates a batch of file metadata records in one transaction,
// applying lightweight deterministic rule-based categories for immediate UX.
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

	aiStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO file_ai_meta(file_id, category_id, summary, source, confidence, is_locked, classified_at)
		VALUES(?, ?, '', 'rule', 0.85, 0, ?)
		ON CONFLICT(file_id) DO UPDATE SET
			category_id = excluded.category_id,
			classified_at = excluded.classified_at
		WHERE file_ai_meta.is_locked = 0 AND file_ai_meta.source = 'rule'
	`)
	if err != nil {
		return err
	}
	defer aiStmt.Close()

	tagStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO file_tags(file_id, tag) VALUES(?, ?)`)
	if err != nil {
		return err
	}
	defer tagStmt.Close()

	clearRuleAIStmt, err := tx.PrepareContext(ctx, `DELETE FROM file_ai_meta WHERE file_id = ? AND is_locked = 0 AND source = 'rule'`)
	if err != nil {
		return err
	}
	defer clearRuleAIStmt.Close()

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

	now := time.Now().Unix()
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
		if !r.IsDir {
			if catID, tag := classifyByRulePath(r.Path, r.Name, r.Ext); catID != "" {
				_, _ = aiStmt.ExecContext(ctx, fileID, catID, now)
				if tag != "" {
					_, _ = tagStmt.ExecContext(ctx, fileID, tag)
				}
			} else if isExcludedFromRuleCategory(r.Path) {
				_, _ = clearRuleAIStmt.ExecContext(ctx, fileID)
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

// GetFileByPath looks up a single file record along with its AI metadata and tags.
func (s *Store) GetFileByPath(ctx context.Context, hostID, path string) (FileRecord, bool, error) {
	var r FileRecord
	var isDir, isLocked int
	var tagsCSV string
	err := s.readDB.QueryRowContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash,
		       COALESCE(m.category_id, ''), COALESCE(m.summary, ''), COALESCE(m.source, ''), COALESCE(m.is_locked, 0),
		       COALESCE((SELECT GROUP_CONCAT(t.tag, ',') FROM file_tags t WHERE t.file_id = f.id), '')
		FROM files f
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
		WHERE f.host_id = ? AND f.path = ?
	`, hostID, path).Scan(
		&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash,
		&r.CategoryID, &r.Summary, &r.AISource, &isLocked, &tagsCSV,
	)
	if err == sql.ErrNoRows {
		return FileRecord{}, false, nil
	}
	if err != nil {
		return FileRecord{}, false, err
	}
	r.IsDir = isDir == 1
	r.IsLocked = isLocked == 1
	if tagsCSV != "" {
		r.Tags = strings.Split(tagsCSV, ",")
	}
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

// GetFileAIMeta retrieves the AI metadata for a host+path.
func (s *Store) GetFileAIMeta(ctx context.Context, hostID, path string) (AIMeta, bool, error) {
	var m AIMeta
	var locked int
	var tagsCSV string
	err := s.readDB.QueryRowContext(ctx, `
		SELECT m.file_id, COALESCE(m.category_id, ''), m.summary, m.source, m.confidence, m.is_locked, m.classified_at,
		       COALESCE((SELECT GROUP_CONCAT(t.tag, ',') FROM file_tags t WHERE t.file_id = m.file_id), '')
		FROM files f
		INNER JOIN file_ai_meta m ON m.file_id = f.id
		WHERE f.host_id = ? AND f.path = ?
	`, hostID, path).Scan(&m.FileID, &m.CategoryID, &m.Summary, &m.Source, &m.Confidence, &locked, &m.ClassifiedAt, &tagsCSV)
	if err == sql.ErrNoRows {
		return AIMeta{}, false, nil
	}
	if err != nil {
		return AIMeta{}, false, err
	}
	m.IsLocked = locked == 1
	if tagsCSV != "" {
		m.Tags = strings.Split(tagsCSV, ",")
	}
	return m, true, nil
}

// UpsertAIMeta writes AI/rule/manual classification for a file.
// If the existing record has is_locked = 1 and forceLock == false, the update is ignored to protect manual overrides.
func (s *Store) UpsertAIMeta(ctx context.Context, meta AIMeta, forceLock bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if !forceLock {
		var locked int
		err := tx.QueryRowContext(ctx, `SELECT is_locked FROM file_ai_meta WHERE file_id = ?`, meta.FileID).Scan(&locked)
		if err == nil && locked == 1 {
			return nil // respect manual lock
		}
	}

	now := meta.ClassifiedAt
	if now == 0 {
		now = time.Now().Unix()
	}
	lockedInt := 0
	if meta.IsLocked || forceLock {
		lockedInt = 1
	}

	var catParam any = nil
	if meta.CategoryID != "" {
		catParam = meta.CategoryID
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO file_ai_meta(file_id, category_id, summary, source, confidence, is_locked, classified_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(file_id) DO UPDATE SET
			category_id = excluded.category_id,
			summary = excluded.summary,
			source = excluded.source,
			confidence = excluded.confidence,
			is_locked = excluded.is_locked,
			classified_at = excluded.classified_at
	`, meta.FileID, catParam, meta.Summary, meta.Source, meta.Confidence, lockedInt, now)
	if err != nil {
		return err
	}

	if meta.Tags != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_tags WHERE file_id = ?`, meta.FileID); err != nil {
			return err
		}
		for _, tag := range meta.Tags {
			clean := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(tag), "#"))
			if clean == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO file_tags(file_id, tag) VALUES(?, ?)`, meta.FileID, clean); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// SetManualCategory sets a user-chosen category on a path and locks it against automatic overwrites.
func (s *Store) SetManualCategory(ctx context.Context, hostID, path, categoryID string) error {
	rec, ok, err := s.GetFileByPath(ctx, hostID, path)
	if err != nil {
		return err
	}
	var fileID int64
	if !ok {
		info, statErr := os.Stat(path)
		if statErr != nil {
			return statErr
		}
		fileID, err = s.EnsureFile(ctx, FileRecord{
			HostID:     hostID,
			Path:       path,
			ParentPath: filepath.Dir(path),
			Name:       filepath.Base(path),
			Ext:        strings.ToLower(filepath.Ext(path)),
			IsDir:      info.IsDir(),
			Size:       info.Size(),
			ModTimeNs:  info.ModTime().UnixNano(),
			IndexedAt:  time.Now().Unix(),
		})
		if err != nil {
			return err
		}
	} else {
		fileID = rec.ID
	}

	return s.UpsertAIMeta(ctx, AIMeta{
		FileID:     fileID,
		CategoryID: categoryID,
		Summary:    rec.Summary,
		Source:     "manual",
		Confidence: 1.0,
		IsLocked:   true,
	}, true)
}

// UnlockAIMeta clears the manual lock so the file can be re-classified automatically.
func (s *Store) UnlockAIMeta(ctx context.Context, hostID, path string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE file_ai_meta SET is_locked = 0
		WHERE file_id = (SELECT id FROM files WHERE host_id = ? AND path = ?)
	`, hostID, path)
	return err
}

// UpdateFileContentHash saves the extracted content hash to skip unchanged files on future scans.
func (s *Store) UpdateFileContentHash(ctx context.Context, fileID int64, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET content_hash = ? WHERE id = ?`, hash, fileID)
	return err
}

// EnqueueAIJob inserts or resets a pending AI classification job for fileID.
func (s *Store) EnqueueAIJob(ctx context.Context, fileID int64) error {
	now := time.Now().Unix()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ai_jobs(file_id, status, attempts, last_error, updated_at)
		VALUES(?, 'pending', 0, '', ?)
		ON CONFLICT(file_id) DO UPDATE SET
			status = 'pending',
			last_error = '',
			updated_at = excluded.updated_at
		WHERE ai_jobs.status != 'running'
	`, fileID, now)
	return err
}

// ClaimPendingAIJobs atomically marks up to limit pending jobs as 'running' and returns them.
func (s *Store) ClaimPendingAIJobs(ctx context.Context, limit int) ([]AIJob, error) {
	if limit <= 0 {
		limit = 4
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT j.id, f.id, f.host_id, f.path, f.name, f.ext, f.size, f.mtime_ns, j.attempts,
		       COALESCE(m.is_locked, 0), COALESCE(m.category_id, '')
		FROM ai_jobs j
		INNER JOIN files f ON f.id = j.file_id
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
		WHERE j.status = 'pending' AND f.is_dir = 0
		ORDER BY j.updated_at ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	var jobs []AIJob
	for rows.Next() {
		var jb AIJob
		var locked int
		if err := rows.Scan(&jb.JobID, &jb.FileID, &jb.HostID, &jb.Path, &jb.Name, &jb.Ext, &jb.Size, &jb.ModTimeNs, &jb.Attempts, &locked, &jb.CategoryID); err != nil {
			rows.Close()
			return nil, err
		}
		jb.IsLocked = locked == 1
		jobs = append(jobs, jb)
	}
	rows.Close()

	now := time.Now().Unix()
	for _, jb := range jobs {
		if _, err := tx.ExecContext(ctx, `UPDATE ai_jobs SET status = 'running', attempts = attempts + 1, updated_at = ? WHERE id = ?`, now, jb.JobID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return jobs, nil
}

// CompleteAIJob updates a job's terminal status ('done' | 'failed' | 'skipped').
func (s *Store) CompleteAIJob(ctx context.Context, jobID int64, status, lastErr string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE ai_jobs SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`,
		status, lastErr, time.Now().Unix(), jobID)
	return err
}

// AIQueueStats returns counts per job status.
func (s *Store) AIQueueStats(ctx context.Context) AIQueueStats {
	var st AIQueueStats
	rows, err := s.readDB.QueryContext(ctx, `SELECT status, COUNT(*) FROM ai_jobs GROUP BY status`)
	if err != nil {
		return st
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var cnt int
		if err := rows.Scan(&status, &cnt); err == nil {
			switch status {
			case "pending":
				st.Pending = cnt
			case "running":
				st.Running = cnt
			case "done":
				st.Done = cnt
			case "failed":
				st.Failed = cnt
			case "skipped":
				st.Skipped = cnt
			}
		}
	}
	return st
}

// UpsertCategory creates or updates a custom or built-in category.
func (s *Store) UpsertCategory(ctx context.Context, cat Category) error {
	builtin := 0
	if cat.IsBuiltin {
		builtin = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO categories(id, name, icon, is_builtin, sort_order)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name = excluded.name, icon = excluded.icon, sort_order = excluded.sort_order
	`, cat.ID, cat.Name, cat.Icon, builtin, cat.SortOrder)
	return err
}

// DeletePath removes a file or directory subtree from the index, full-text table, and frecency cache.
func (s *Store) DeletePath(ctx context.Context, hostID, path string) error {
	clean := filepath.Clean(path)
	trimmed := strings.TrimRight(clean, `/\`)
	slashPrefix := trimmed + "/"
	backslashPrefix := trimmed + `\`
	const where = `host_id = ? AND (path = ? OR substr(path, 1, length(?)) = ? OR substr(path, 1, length(?)) = ?)`
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE `+where, hostID, clean, slashPrefix, slashPrefix, backslashPrefix, backslashPrefix)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM content_fts WHERE `+where, hostID, clean, slashPrefix, slashPrefix, backslashPrefix, backslashPrefix)
	_, _ = s.db.ExecContext(ctx, `DELETE FROM frecency WHERE `+where, hostID, clean, slashPrefix, slashPrefix, backslashPrefix, backslashPrefix)
	return err
}

// PruneStale removes entries under root whose indexed_at is older than scanStart.
func (s *Store) PruneStale(ctx context.Context, hostID, root string, scanStart int64) error {
	prefix := strings.TrimRight(root, "/") + "/%"
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE host_id = ? AND (path = ? OR path LIKE ?) AND indexed_at < ?`, hostID, root, prefix, scanStart)
	return err
}

// ListFileFingerprints returns existing size/mtime/is_dir metadata for all indexed paths under root.
// Used by the indexer for diff-based incremental scans that avoid rewriting unchanged rows.
func (s *Store) ListFileFingerprints(ctx context.Context, hostID, root string) (map[string]FileFingerprint, error) {
	clean := filepath.Clean(root)
	prefix := strings.TrimRight(clean, "/") + "/%"
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT path, size, mtime_ns, ctime_ns, is_dir
		FROM files
		WHERE host_id = ? AND (path = ? OR path LIKE ?)
	`, hostID, clean, prefix)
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
		for _, p := range paths[start:end] {
			if _, err := delFile.ExecContext(ctx, hostID, p); err != nil {
				delFile.Close()
				delFTS.Close()
				tx.Rollback()
				return err
			}
			_, _ = delFTS.ExecContext(ctx, hostID, p)
		}
		delFile.Close()
		delFTS.Close()
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// LoadAllPaths loads all indexed files for building the fast in-memory fuzzy search index.
func (s *Store) LoadAllPaths(ctx context.Context) ([]FileRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash,
		       f.category_id, COALESCE(m.summary, ''), COALESCE(m.source, ''), COALESCE(m.is_locked, 0)
		FROM files f
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FileRecord
	idToIdx := make(map[int64]int)
	for rows.Next() {
		var r FileRecord
		var isDir, isLocked int
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash,
			&r.CategoryID, &r.Summary, &r.AISource, &isLocked); err != nil {
			return nil, err
		}
		r.IsDir = isDir == 1
		r.IsLocked = isLocked == 1
		r.NativeTagsKnown = true
		idToIdx[r.ID] = len(out)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tagRows, err := s.readDB.QueryContext(ctx, `SELECT file_id, tag FROM file_tags`)
	if err != nil {
		return out, nil
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var fid int64
		var tag string
		if err := tagRows.Scan(&fid, &tag); err == nil {
			if idx, ok := idToIdx[fid]; ok {
				out[idx].Tags = append(out[idx].Tags, tag)
			}
		}
	}
	if err := tagRows.Err(); err != nil {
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

// ListFilesUnderPrefix returns non-directory files under a root directory for content extraction / classification.
func (s *Store) ListFilesUnderPrefix(ctx context.Context, hostID, rootDir string, limit int) ([]FileRecord, error) {
	if limit <= 0 {
		limit = 2000
	}
	clean := strings.TrimRight(filepath.Clean(rootDir), "/")
	prefix := clean + "/%"
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash,
		       f.category_id, COALESCE(m.summary, ''), COALESCE(m.source, ''), COALESCE(m.is_locked, 0),
		       COALESCE((SELECT GROUP_CONCAT(t.tag, ',') FROM file_tags t WHERE t.file_id = f.id), '')
		FROM files f
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
		WHERE f.host_id = ? AND f.is_dir = 0 AND f.path LIKE ?
		ORDER BY f.mtime_ns DESC
		LIMIT ?
	`, hostID, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FileRecord
	for rows.Next() {
		var r FileRecord
		var isDir, isLocked int
		var tagsCSV string
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash,
			&r.CategoryID, &r.Summary, &r.AISource, &isLocked, &tagsCSV); err != nil {
			return nil, err
		}
		r.IsDir = isDir == 1
		r.IsLocked = isLocked == 1
		if tagsCSV != "" {
			r.Tags = strings.Split(tagsCSV, ",")
		}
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

// BuiltinCategories returns the default sidebar categories without touching SQLite,
// allowing the UI to render immediately before live counts finish loading.
func BuiltinCategories() []Category {
	return []Category{
		{ID: "work_docs", Name: "Work Docs", Icon: "file-text", IsBuiltin: true, SortOrder: 10},
		{ID: "finance", Name: "Invoices", Icon: "receipt", IsBuiltin: true, SortOrder: 20},
		{ID: "code", Name: "Code Projects", Icon: "code", IsBuiltin: true, SortOrder: 30},
		{ID: "media", Name: "Media & Images", Icon: "image", IsBuiltin: true, SortOrder: 40},
		{ID: "archives", Name: "Archives", Icon: "archive", IsBuiltin: true, SortOrder: 50},
	}
}

// ListCategories returns all categories with live file counts across all hosts.
func (s *Store) ListCategories(ctx context.Context) ([]Category, error) {
	return s.ListCategoriesForHost(ctx, "")
}

// ListCategoriesForHost returns all categories with live file counts scoped to hostID
// (or across all hosts when hostID is empty).
func (s *Store) ListCategoriesForHost(ctx context.Context, hostID string) ([]Category, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if hostID != "" {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT c.id, c.name, c.icon, c.is_builtin, c.sort_order, COALESCE(fc.cnt, 0)
			FROM categories c
			LEFT JOIN (
				SELECT category_id, COUNT(*) AS cnt
				FROM files
				WHERE host_id = ? AND category_id != ''
				GROUP BY category_id
			) fc ON fc.category_id = c.id
			ORDER BY c.sort_order ASC, c.name ASC
		`, hostID)
	} else {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT c.id, c.name, c.icon, c.is_builtin, c.sort_order, COALESCE(fc.cnt, 0)
			FROM categories c
			LEFT JOIN (
				SELECT category_id, COUNT(*) AS cnt
				FROM files
				WHERE category_id != ''
				GROUP BY category_id
			) fc ON fc.category_id = c.id
			ORDER BY c.sort_order ASC, c.name ASC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Category
	for rows.Next() {
		var c Category
		var builtin int
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon, &builtin, &c.SortOrder, &c.Count); err != nil {
			return nil, err
		}
		c.IsBuiltin = builtin == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// FilesByCategory returns files assigned to a given category ID, newest first.
func (s *Store) FilesByCategory(ctx context.Context, categoryID string, limit int) ([]FileRecord, error) {
	if limit <= 0 {
		limit = 500
	}
	res, err := s.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: categoryID,
		SortBy:     CategorySortModified,
		SortDesc:   true,
		Offset:     0,
		Limit:      limit,
	})
	if err != nil {
		return nil, err
	}
	return res.Records, nil
}

// FilesByCategoryPage returns a single indexed page of files in a category,
// avoiding full-category joins, GROUP BY temp B-trees, and full sorts.
func (s *Store) FilesByCategoryPage(ctx context.Context, opts CategoryPageOptions) (CategoryPageResult, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 100
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}

	var orderClause string
	switch opts.SortBy {
	case CategorySortSize:
		if opts.SortDesc {
			orderClause = `f.size DESC, f.id DESC`
		} else {
			orderClause = `f.size ASC, f.id ASC`
		}
	case CategorySortModified:
		if opts.SortDesc {
			orderClause = `f.mtime_ns DESC, f.id DESC`
		} else {
			orderClause = `f.mtime_ns ASC, f.id ASC`
		}
	default:
		if opts.SortDesc {
			orderClause = `f.name COLLATE NOCASE DESC, f.id DESC`
		} else {
			orderClause = `f.name COLLATE NOCASE ASC, f.id ASC`
		}
	}

	whereClause := `f.category_id != '' AND f.category_id = ?`
	args := make([]any, 0, 6)
	if opts.HostID != "" {
		whereClause = `f.host_id = ? AND f.category_id != '' AND f.category_id = ?`
		args = append(args, opts.HostID)
	}
	args = append(args, opts.CategoryID)
	if q := strings.TrimSpace(opts.Filter); q != "" {
		pattern := "%" + escapeLikePattern(q) + "%"
		whereClause += ` AND (f.name LIKE ? ESCAPE '\' OR f.parent_path LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	args = append(args, limit+1, offset)

	query := fmt.Sprintf(`
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash,
		       f.category_id, COALESCE(m.summary, ''), COALESCE(m.source, ''), COALESCE(m.is_locked, 0),
		       COALESCE((SELECT GROUP_CONCAT(t.tag, ',') FROM file_tags t WHERE t.file_id = f.id), '')
		FROM files f
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
		WHERE %s
		ORDER BY %s
		LIMIT ? OFFSET ?
	`, whereClause, orderClause)

	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return CategoryPageResult{}, err
	}
	defer rows.Close()

	out := make([]FileRecord, 0, min(limit, 128))
	for rows.Next() {
		var r FileRecord
		var isDir, isLocked int
		var tagsCSV string
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash,
			&r.CategoryID, &r.Summary, &r.AISource, &isLocked, &tagsCSV); err != nil {
			return CategoryPageResult{}, err
		}
		r.IsDir = isDir == 1
		r.IsLocked = isLocked == 1
		if tagsCSV != "" {
			r.Tags = strings.Split(tagsCSV, ",")
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return CategoryPageResult{}, err
	}
	ids := make([]int64, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	nativeMap, err := s.loadNativeTagsForIDs(ctx, ids)
	if err != nil {
		return CategoryPageResult{}, err
	}
	for i := range out {
		out[i].NativeTags = nativeMap[out[i].ID]
		out[i].NativeTagsKnown = true
	}

	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return CategoryPageResult{
		Records: out,
		HasMore: hasMore,
	}, nil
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
	case CategorySortSize:
		orderClause = `f.size ASC, f.id ASC`
		if opts.SortDesc {
			orderClause = `f.size DESC, f.id DESC`
		}
	case CategorySortModified:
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
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.ctime_ns, f.mime_type, f.content_hash,
		       f.category_id, COALESCE(m.summary, ''), COALESCE(m.source, ''), COALESCE(m.is_locked, 0),
		       COALESCE((SELECT GROUP_CONCAT(t.tag, ',') FROM file_tags t WHERE t.file_id = f.id), '')
		FROM files f
		INNER JOIN file_native_tags nt ON nt.file_id = f.id
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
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
		var isDir, isLocked int
		var tagsCSV string
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.CtimeNs, &r.MimeType, &r.ContentHash,
			&r.CategoryID, &r.Summary, &r.AISource, &isLocked, &tagsCSV); err != nil {
			return NativeTagPageResult{}, err
		}
		r.IsDir = isDir == 1
		r.IsLocked = isLocked == 1
		if tagsCSV != "" {
			r.Tags = strings.Split(tagsCSV, ",")
		}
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
func (s *Store) SyncNativeTags(ctx context.Context, hostID string, records []FileRecord) ([]FileRecord, error) {
	if len(records) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	findStmt, err := tx.PrepareContext(ctx, `SELECT id FROM files WHERE host_id = ? AND path = ?`)
	if err != nil {
		return nil, err
	}
	defer findStmt.Close()
	rememberStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO files(host_id, path, parent_path, name, is_dir, size, indexed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host_id, path) DO UPDATE SET path = excluded.path
		RETURNING id
	`)
	if err != nil {
		return nil, err
	}
	defer rememberStmt.Close()
	clearStmt, err := tx.PrepareContext(ctx, `DELETE FROM file_native_tags WHERE file_id = ?`)
	if err != nil {
		return nil, err
	}
	defer clearStmt.Close()
	insertStmt, err := tx.PrepareContext(ctx, `
		INSERT INTO file_native_tags(file_id, tag_name, tag_key, color, ordinal)
		VALUES(?, ?, ?, ?, ?)
	`)
	if err != nil {
		return nil, err
	}
	defer insertStmt.Close()
	readStmt, err := tx.PrepareContext(ctx, `
		SELECT tag_name, color
		FROM file_native_tags
		WHERE file_id = ?
		ORDER BY ordinal
	`)
	if err != nil {
		return nil, err
	}
	defer readStmt.Close()
	var changedPaths []string
	for _, r := range records {
		if !r.NativeTagsKnown {
			continue
		}
		if err := nativetag.Validate(r.NativeTags); err != nil {
			return nil, fmt.Errorf("invalid native tags for %s: %w", r.Path, err)
		}
		var fileID int64
		err := findStmt.QueryRowContext(ctx, hostID, r.Path).Scan(&fileID)
		if err == sql.ErrNoRows && len(r.NativeTags) > 0 {
			err = rememberStmt.QueryRowContext(ctx, hostID, r.Path, filepath.Dir(r.Path), r.Name, r.IsDir, r.Size, time.Now().Unix()).Scan(&fileID)
		}
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		current := make([]provider.NativeTag, 0, len(r.NativeTags))
		tagRows, err := readStmt.QueryContext(ctx, fileID)
		if err != nil {
			return nil, err
		}
		for tagRows.Next() {
			var tag provider.NativeTag
			if err := tagRows.Scan(&tag.Name, &tag.Color); err != nil {
				tagRows.Close()
				return nil, err
			}
			current = append(current, tag)
		}
		if err := tagRows.Err(); err != nil {
			tagRows.Close()
			return nil, err
		}
		tagRows.Close()
		if nativeTagsEqual(current, r.NativeTags) {
			continue
		}
		if _, err := clearStmt.ExecContext(ctx, fileID); err != nil {
			return nil, err
		}
		for i, tag := range r.NativeTags {
			name := strings.TrimSpace(tag.Name)
			if _, err := insertStmt.ExecContext(ctx, fileID, name, nativetag.Key(name), int(tag.Color), i); err != nil {
				return nil, err
			}
		}
		changedPaths = append(changedPaths, r.Path)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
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
func (s *Store) UpsertContentFTS(ctx context.Context, hostID, path, title, body, tags string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_fts WHERE host_id = ? AND path = ?`, hostID, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO content_fts(host_id, path, title, body, tags) VALUES(?, ?, ?, ?, ?)`, hostID, path, title, body, tags); err != nil {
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
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT host_id, path, title, snippet(content_fts, 3, '[', ']', '...', 12), bm25(content_fts)
		FROM content_fts
		WHERE content_fts MATCH ?
		ORDER BY bm25(content_fts)
		LIMIT ?
	`, q, limit)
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

	aiStmt, err := tx.PrepareContext(ctx, `
		INSERT OR REPLACE INTO file_ai_meta(file_id, category_id, summary, source, confidence, is_locked, classified_at)
		VALUES(?, ?, ?, 'snapshot', 0.9, 0, ?)
	`)
	if err != nil {
		return err
	}
	defer aiStmt.Close()

	tagStmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO file_tags(file_id, tag) VALUES(?, ?)`)
	if err != nil {
		return err
	}
	defer tagStmt.Close()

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
		if r.CategoryID != "" {
			_, _ = aiStmt.ExecContext(ctx, fid, r.CategoryID, r.Summary, now)
		}
		for _, tag := range r.Tags {
			if tag != "" {
				_, _ = tagStmt.ExecContext(ctx, fid, tag)
			}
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

// RuleClassify returns the deterministic rule-based category ID and tag for a filename/extension.
func RuleClassify(name, ext string) (categoryID, tag string) {
	return classifyByRule(name, ext)
}

// RuleClassifyPath returns the deterministic rule-based category ID and tag for a file path,
// excluding hidden directories/files, worktrees, and cache/dependency folders from auto-categorization.
func RuleClassifyPath(path, name, ext string) (categoryID, tag string) {
	return classifyByRulePath(path, name, ext)
}

func classifyByRulePath(path, name, ext string) (categoryID, tag string) {
	if isExcludedFromRuleCategory(path) {
		return "", ""
	}
	return classifyByRule(name, ext)
}

// isExcludedFromRuleCategory reports whether a path lies inside hidden, worktree, cache,
// or package/dependency directories that should not pollute AI smart categories.
func isExcludedFromRuleCategory(path string) bool {
	if path == "" {
		return false
	}
	slash := filepath.ToSlash(path)
	if strings.Contains(slash, "/go/pkg/mod/") {
		return true
	}
	for _, seg := range strings.Split(slash, "/") {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		if strings.HasPrefix(seg, ".") {
			return true
		}
		switch seg {
		case "worktrees", "node_modules", "vendor", "bower_components",
			"site-packages", "Library", "Caches", "CachedData",
			"DerivedData", "Pods", "Trash", "__pycache__":
			return true
		}
	}
	return false
}

// classifyByRule is the zero-cost deterministic pre-classifier used during indexing.
func classifyByRule(name, ext string) (categoryID, tag string) {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "invoice") || strings.Contains(lower, "receipt") || strings.Contains(lower, "发票") || strings.Contains(lower, "报销") {
		return "finance", "invoice"
	}
	switch ext {
	case ".go", ".rs", ".py", ".ts", ".tsx", ".js", ".jsx", ".c", ".h", ".cpp", ".java", ".rb", ".sh", ".sql", ".json", ".yaml", ".yml", ".toml", ".mod", ".sum":
		return "code", "code"
	case ".md", ".markdown", ".txt", ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".csv", ".tsv":
		return "work_docs", "docs"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".heic", ".mp4", ".mov", ".mkv", ".mp3", ".wav", ".flac":
		if strings.Contains(lower, "screenshot") || strings.Contains(lower, "截屏") || strings.Contains(lower, "screen shot") {
			return "media", "screenshot"
		}
		return "media", "media"
	case ".zip", ".tar", ".gz", ".tgz", ".bz2", ".xz", ".7z", ".rar", ".dmg", ".pkg", ".deb", ".rpm", ".appimage":
		return "archives", "archive"
	}
	return "", ""
}

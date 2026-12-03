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

	_ "modernc.org/sqlite"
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
	IndexedAt   int64
	CategoryID  string
	Tags        []string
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

// Store wraps the pure-Go SQLite index database.
type Store struct {
	db *sql.DB
}

// Open creates or opens the SQLite index database at dbPath and runs schema migrations.
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, err
		}
	}
	dsn := dbPath
	if dbPath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)", dbPath)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite works best with a single writer connection in WAL mode.
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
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
			mime_type     TEXT NOT NULL DEFAULT '',
			content_hash  TEXT NOT NULL DEFAULT '',
			indexed_at    INTEGER NOT NULL,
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
		`CREATE TABLE IF NOT EXISTS ai_jobs (
			id            INTEGER PRIMARY KEY AUTOINCREMENT,
			file_id       INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
			status        TEXT NOT NULL DEFAULT 'pending',
			attempts      INTEGER NOT NULL DEFAULT 0,
			last_error    TEXT NOT NULL DEFAULT '',
			updated_at    INTEGER NOT NULL,
			UNIQUE(file_id)
		);`,
	}

	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate failed on %q: %w", stmt[:min(48, len(stmt))], err)
		}
	}

	// Seed default built-in categories.
	builtins := []Category{
		{ID: "work_docs", Name: "Work Docs", Icon: "file-text", IsBuiltin: true, SortOrder: 10},
		{ID: "finance", Name: "Invoices", Icon: "receipt", IsBuiltin: true, SortOrder: 20},
		{ID: "code", Name: "Code Projects", Icon: "code", IsBuiltin: true, SortOrder: 30},
		{ID: "media", Name: "Media & Images", Icon: "image", IsBuiltin: true, SortOrder: 40},
		{ID: "archives", Name: "Archives", Icon: "archive", IsBuiltin: true, SortOrder: 50},
	}
	for _, cat := range builtins {
		_, err := s.db.Exec(
			`INSERT OR IGNORE INTO categories(id, name, icon, is_builtin, sort_order) VALUES(?, ?, ?, 1, ?)`,
			cat.ID, cat.Name, cat.Icon, cat.SortOrder,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// UpsertFiles inserts or updates a batch of file metadata records in one transaction,
// applying lightweight deterministic rule-based categories for immediate v0.1 UX.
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
		INSERT INTO files(host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, mime_type, content_hash, indexed_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host_id, path) DO UPDATE SET
			parent_path = excluded.parent_path,
			name = excluded.name,
			ext = excluded.ext,
			is_dir = excluded.is_dir,
			size = excluded.size,
			mtime_ns = excluded.mtime_ns,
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

	now := time.Now().Unix()
	for _, r := range records {
		isDir := 0
		if r.IsDir {
			isDir = 1
		}
		var fileID int64
		if err := fileStmt.QueryRowContext(
			ctx,
			r.HostID, r.Path, r.ParentPath, r.Name, r.Ext, isDir, r.Size, r.ModTimeNs, r.MimeType, r.ContentHash, r.IndexedAt,
		).Scan(&fileID); err != nil {
			return err
		}
		if !r.IsDir {
			if catID, tag := classifyByRule(r.Name, r.Ext); catID != "" {
				_, _ = aiStmt.ExecContext(ctx, fileID, catID, now)
				if tag != "" {
					_, _ = tagStmt.ExecContext(ctx, fileID, tag)
				}
			}
		}
	}

	return tx.Commit()
}

// DeletePath removes a file or directory subtree from the index.
func (s *Store) DeletePath(ctx context.Context, hostID, path string) error {
	prefix := strings.TrimRight(path, "/") + "/%"
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE host_id = ? AND (path = ? OR path LIKE ?)`, hostID, path, prefix)
	return err
}

// PruneStale removes entries under root whose indexed_at is older than scanStart.
func (s *Store) PruneStale(ctx context.Context, hostID, root string, scanStart int64) error {
	prefix := strings.TrimRight(root, "/") + "/%"
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE host_id = ? AND (path = ? OR path LIKE ?) AND indexed_at < ?`, hostID, root, prefix, scanStart)
	return err
}

// LoadAllPaths loads all indexed files for building the fast in-memory fuzzy search index.
func (s *Store) LoadAllPaths(ctx context.Context) ([]FileRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.mime_type,
		       COALESCE(m.category_id, ''), COALESCE(GROUP_CONCAT(t.tag, ','), '')
		FROM files f
		LEFT JOIN file_ai_meta m ON m.file_id = f.id
		LEFT JOIN file_tags t ON t.file_id = f.id
		GROUP BY f.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FileRecord
	for rows.Next() {
		var r FileRecord
		var isDir int
		var tagsCSV string
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.MimeType, &r.CategoryID, &tagsCSV); err != nil {
			return nil, err
		}
		r.IsDir = isDir == 1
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
	// Exponential decay with 7-day half-life.
	days := float64(max(0, now-lastVisit)) / 86400.0
	decayed := prevScore * math.Pow(0.5, days/7.0)
	newScore := decayed + 1.0
	_, err = s.db.ExecContext(ctx, `UPDATE frecency SET score = ?, visit_count = ?, last_visit_at = ? WHERE host_id = ? AND path = ?`,
		newScore, prevCount+1, now, hostID, path)
	return err
}

// LoadFrecency returns a map of "hostID\x00path" -> decayed frecency score.
func (s *Store) LoadFrecency(ctx context.Context) (map[string]float64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT host_id, path, score, last_visit_at FROM frecency`)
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

// ListCategories returns all categories with live file counts.
func (s *Store) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.name, c.icon, c.is_builtin, c.sort_order, COUNT(m.file_id)
		FROM categories c
		LEFT JOIN file_ai_meta m ON m.category_id = c.id
		GROUP BY c.id
		ORDER BY c.sort_order ASC, c.name ASC
	`)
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

// FilesByCategory returns files assigned to a given category ID.
func (s *Store) FilesByCategory(ctx context.Context, categoryID string, limit int) ([]FileRecord, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.host_id, f.path, f.parent_path, f.name, f.ext, f.is_dir, f.size, f.mtime_ns, f.mime_type,
		       COALESCE(m.category_id, ''), COALESCE(GROUP_CONCAT(t.tag, ','), '')
		FROM files f
		INNER JOIN file_ai_meta m ON m.file_id = f.id
		LEFT JOIN file_tags t ON t.file_id = f.id
		WHERE m.category_id = ?
		GROUP BY f.id
		ORDER BY f.mtime_ns DESC
		LIMIT ?
	`, categoryID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []FileRecord
	for rows.Next() {
		var r FileRecord
		var isDir int
		var tagsCSV string
		if err := rows.Scan(&r.ID, &r.HostID, &r.Path, &r.ParentPath, &r.Name, &r.Ext, &isDir, &r.Size, &r.ModTimeNs, &r.MimeType, &r.CategoryID, &tagsCSV); err != nil {
			return nil, err
		}
		r.IsDir = isDir == 1
		if tagsCSV != "" {
			r.Tags = strings.Split(tagsCSV, ",")
		}
		out = append(out, r)
	}
	return out, rows.Err()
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
	rows, err := s.db.QueryContext(ctx, `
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

// TotalFiles returns the count of indexed entries for a host.
func (s *Store) TotalFiles(ctx context.Context, hostID string) int {
	var n int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE host_id = ?`, hostID).Scan(&n)
	return n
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

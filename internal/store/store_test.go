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
)

func TestCategoryPaginationSortFilterAndTriggers(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "index.db")
	st, err := Open(dbPath)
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
			HostID:     "local",
			Path:       fmt.Sprintf("/repo/%s", name),
			ParentPath: "/repo",
			Name:       name,
			Ext:        ".go",
			IsDir:      false,
			Size:       int64((i + 1) * 10),
			ModTimeNs:  int64(1700000000000000000 + int64(i)*1000),
			IndexedAt:  now,
		})
	}
	if err := st.UpsertFiles(ctx, recs); err != nil {
		t.Fatal(err)
	}

	// Verify page 1 (name ASC, limit 100)
	p1, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "code",
		SortBy:     CategorySortName,
		SortDesc:   false,
		Offset:     0,
		Limit:      100,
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
	if len(p1.Records[0].Tags) != 1 || p1.Records[0].Tags[0] != "code" {
		t.Fatalf("expected #code tag, got %+v", p1.Records[0].Tags)
	}

	// Verify page 3 (last partial page)
	p3, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "code",
		SortBy:     CategorySortName,
		SortDesc:   false,
		Offset:     200,
		Limit:      100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p3.Records) != 30 || p3.HasMore {
		t.Fatalf("page 3: got len=%d hasMore=%v, want 30, false", len(p3.Records), p3.HasMore)
	}

	// Verify global Size DESC sorting
	bySize, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "code",
		SortBy:     CategorySortSize,
		SortDesc:   true,
		Offset:     0,
		Limit:      5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if bySize.Records[0].Name != "file_229.go" || bySize.Records[0].Size != 2300 {
		t.Fatalf("expected largest file_229.go first, got %+v", bySize.Records[0])
	}

	// Verify global Modified DESC sorting
	byMod, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "code",
		SortBy:     CategorySortModified,
		SortDesc:   true,
		Offset:     0,
		Limit:      5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if byMod.Records[0].Name != "file_229.go" {
		t.Fatalf("expected newest file_229.go first, got %+v", byMod.Records[0])
	}

	// Verify filter with escaped LIKE special character (%)
	filtered, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "code",
		Filter:     "100%",
		SortBy:     CategorySortName,
		Offset:     0,
		Limit:      50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Records) != 1 || filtered.Records[0].Name != "special_100%_match.go" || filtered.HasMore {
		t.Fatalf("expected exact 100%% match, got %+v", filtered)
	}

	// Verify manual category reassignment trigger updates files.category_id immediately
	if err := st.SetManualCategory(ctx, "local", "/repo/file_000.go", "work_docs"); err != nil {
		t.Fatal(err)
	}
	docs, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "work_docs",
		SortBy:     CategorySortName,
		Limit:      10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(docs.Records) != 1 || docs.Records[0].Name != "file_000.go" {
		t.Fatalf("expected file_000.go moved to work_docs via trigger, got %+v", docs.Records)
	}

	// Verify query planner uses our partial composite index (no full-table scan or temp B-tree)
	rows, err := st.readDB.QueryContext(ctx, `
		EXPLAIN QUERY PLAN
		SELECT f.id FROM files f
		WHERE f.category_id != '' AND f.category_id = ?
		ORDER BY f.name COLLATE NOCASE ASC, f.id ASC
		LIMIT 100 OFFSET 0
	`, "code")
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
	planText := strings.Join(planLines, " | ")
	if !strings.Contains(planText, "idx_files_cat_name") {
		t.Fatalf("expected query plan to use idx_files_cat_name, got: %s", planText)
	}
	if strings.Contains(planText, "USE TEMP B-TREE") {
		t.Fatalf("expected query plan without temp B-tree sort, got: %s", planText)
	}
}

func TestLegacyMigrationBackfillsFilesCategoryID(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "legacy.db")

	// Simulate an older DB created before files.category_id existed.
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
			mime_type TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			indexed_at INTEGER NOT NULL,
			UNIQUE(host_id, path)
		);`,
		`CREATE TABLE categories (id TEXT PRIMARY KEY, name TEXT NOT NULL, icon TEXT NOT NULL DEFAULT '', is_builtin INTEGER NOT NULL DEFAULT 1, sort_order INTEGER NOT NULL DEFAULT 0);`,
		`INSERT INTO categories VALUES ('code', 'Code Projects', 'code', 1, 30);`,
		`CREATE TABLE file_ai_meta (
			file_id INTEGER PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
			category_id TEXT REFERENCES categories(id) ON DELETE SET NULL,
			summary TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL,
			confidence REAL NOT NULL DEFAULT 1.0,
			is_locked INTEGER NOT NULL DEFAULT 0,
			classified_at INTEGER NOT NULL
		);`,
		`INSERT INTO files(id, host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, indexed_at) VALUES (1, 'local', '/legacy/main.go', '/legacy', 'main.go', '.go', 0, 512, 1000, 1);`,
		`INSERT INTO file_ai_meta(file_id, category_id, source, classified_at) VALUES (1, 'code', 'rule', 1);`,
	} {
		if _, err := rawDB.Exec(q); err != nil {
			rawDB.Close()
			t.Fatalf("seed legacy db failed on %q: %v", q, err)
		}
	}
	rawDB.Close()

	// Opening with Store must migrate, backfill files.category_id, and serve paginated queries.
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	page, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		CategoryID: "code",
		SortBy:     CategorySortName,
		Limit:      10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 1 || page.Records[0].Path != "/legacy/main.go" {
		t.Fatalf("expected backfilled legacy record, got %+v", page.Records)
	}
}

func TestWALConcurrentReadsDuringWrites(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "wal.db")
	st, err := Open(dbPath)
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

	// Writer goroutine performing batched upserts
	wg.Add(1)
	go func() {
		defer wg.Done()
		for b := 0; b < 5; b++ {
			batch := make([]FileRecord, 0, 50)
			for i := 0; i < 50; i++ {
				n := b*50 + i
				batch = append(batch, FileRecord{
					HostID:     "local",
					Path:       fmt.Sprintf("/wal/f_%04d.go", n),
					ParentPath: "/wal",
					Name:       fmt.Sprintf("f_%04d.go", n),
					Ext:        ".go",
					Size:       int64(n),
					ModTimeNs:  int64(n),
					IndexedAt:  now,
				})
			}
			if err := st.UpsertFiles(ctx, batch); err != nil {
				errCh <- err
				return
			}
		}
	}()

	// Concurrent reader goroutines querying categories & pages simultaneously
	for r := 0; r < 3; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
					CategoryID: "code",
					Limit:      25,
				}); err != nil {
					errCh <- err
					return
				}
				if _, err := st.ListCategories(ctx); err != nil {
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

	// Reopening an already-migrated DB should hit the user_version fast path.
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	cats, err := st2.ListCategories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != len(BuiltinCategories()) {
		t.Fatalf("expected %d builtin categories, got %d", len(BuiltinCategories()), len(cats))
	}
}

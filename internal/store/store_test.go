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
		HostID: "mac", TagKey: "focus", SortBy: CategorySortName, Limit: 2,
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
	if len(page1.Records[0].Tags) != 1 || page1.Records[0].Tags[0] != "code" {
		t.Fatalf("expected AI/rule tags to stay separate, got %+v", page1.Records[0].Tags)
	}
	page2, err := st.FilesByNativeTagPage(ctx, NativeTagPageOptions{
		HostID: "mac", TagKey: "focus", SortBy: CategorySortName, Offset: 2, Limit: 2,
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
	raw.Close()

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

func TestRuleClassifyExcludesHiddenWorktreeAndCachePaths(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "noise.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	recs := []FileRecord{
		{HostID: "local", Path: "/Users/alice/projects/gymhub/docs/0002-runtime-soft-quota.md", ParentPath: "/Users/alice/projects/gymhub/docs", Name: "0002-runtime-soft-quota.md", Ext: ".md", Size: 2800, ModTimeNs: 100, IndexedAt: now},
		{HostID: "local", Path: "/Users/alice/.codex/worktrees/wt1/gymhub/docs/0002-runtime-soft-quota.md", ParentPath: "/Users/alice/.codex/worktrees/wt1/gymhub/docs", Name: "0002-runtime-soft-quota.md", Ext: ".md", Size: 2800, ModTimeNs: 200, IndexedAt: now},
		{HostID: "local", Path: "/Users/alice/worktrees/wt2/gymhub/docs/0002-runtime-soft-quota.md", ParentPath: "/Users/alice/worktrees/wt2/gymhub/docs", Name: "0002-runtime-soft-quota.md", Ext: ".md", Size: 2800, ModTimeNs: 300, IndexedAt: now},
		{HostID: "local", Path: "/Users/alice/projects/app/vendor/pkg/README.md", ParentPath: "/Users/alice/projects/app/vendor/pkg", Name: "README.md", Ext: ".md", Size: 100, ModTimeNs: 400, IndexedAt: now},
		{HostID: "local", Path: "/Users/alice/go/pkg/mod/foo@v1/README.md", ParentPath: "/Users/alice/go/pkg/mod/foo@v1", Name: "README.md", Ext: ".md", Size: 100, ModTimeNs: 500, IndexedAt: now},
		{HostID: "local", Path: "/Users/alice/docs/.hidden-note.md", ParentPath: "/Users/alice/docs", Name: ".hidden-note.md", Ext: ".md", Size: 100, ModTimeNs: 600, IndexedAt: now},
	}
	if err := st.UpsertFiles(ctx, recs); err != nil {
		t.Fatal(err)
	}

	page, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		HostID:     "local",
		CategoryID: "work_docs",
		Limit:      20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 1 || page.Records[0].Path != recs[0].Path {
		t.Fatalf("expected only primary repo doc in work_docs, got %+v", page.Records)
	}

	// Manual user lock on a hidden path must still be honored.
	if err := st.SetManualCategory(ctx, "local", recs[5].Path, "work_docs"); err != nil {
		t.Fatal(err)
	}
	page2, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		HostID:     "local",
		CategoryID: "work_docs",
		Limit:      20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Records) != 2 {
		t.Fatalf("expected locked hidden doc to appear after manual assignment, got %d", len(page2.Records))
	}
}

func TestMigrationV3PrunesNoisyRuleCategoriesAndPreservesLocked(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "v2.db")

	// Open fresh DB then downgrade user_version to 2 and inject noisy rule rows directly.
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO files(id, host_id, path, parent_path, name, ext, is_dir, size, mtime_ns, indexed_at, category_id) VALUES
			(1, 'local', '/Users/alice/projects/gymhub/docs/adr.md', '/Users/alice/projects/gymhub/docs', 'adr.md', '.md', 0, 100, 10, 1, 'work_docs'),
			(2, 'local', '/Users/alice/.codex/worktrees/a/docs/adr.md', '/Users/alice/.codex/worktrees/a/docs', 'adr.md', '.md', 0, 100, 20, 1, 'work_docs'),
			(3, 'local', '/Users/alice/worktrees/b/docs/adr.md', '/Users/alice/worktrees/b/docs', 'adr.md', '.md', 0, 100, 30, 1, 'work_docs'),
			(4, 'local', '/Users/alice/.codex/pinned.md', '/Users/alice/.codex', 'pinned.md', '.md', 0, 100, 40, 1, 'work_docs');`,
		`INSERT INTO file_ai_meta(file_id, category_id, source, is_locked, classified_at) VALUES
			(1, 'work_docs', 'rule', 0, 1),
			(2, 'work_docs', 'rule', 0, 1),
			(3, 'work_docs', 'rule', 0, 1),
			(4, 'work_docs', 'manual', 1, 1);`,
		`PRAGMA user_version = 2;`,
	} {
		if _, err := st.db.Exec(q); err != nil {
			st.Close()
			t.Fatalf("seed v2 db failed: %v", err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	page, err := st2.FilesByCategoryPage(ctx, CategoryPageOptions{
		HostID:     "local",
		CategoryID: "work_docs",
		SortBy:     CategorySortName,
		Limit:      20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 2 {
		t.Fatalf("expected 2 records (normal + manual locked) after v3 migration, got %d: %+v", len(page.Records), page.Records)
	}
	if page.Records[0].Path != "/Users/alice/projects/gymhub/docs/adr.md" || page.Records[1].Path != "/Users/alice/.codex/pinned.md" {
		t.Fatalf("unexpected remaining records after v3 migration: %+v", page.Records)
	}
}

func TestCategoryHostScopingAndParentPathFilter(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "hosts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now().Unix()
	if err := st.UpsertFiles(ctx, []FileRecord{
		{HostID: "local", Path: "/work/alpha/adr.md", ParentPath: "/work/alpha", Name: "adr.md", Ext: ".md", Size: 100, ModTimeNs: 100, IndexedAt: now},
		{HostID: "local", Path: "/work/beta/adr.md", ParentPath: "/work/beta", Name: "adr.md", Ext: ".md", Size: 100, ModTimeNs: 200, IndexedAt: now},
		{HostID: "remote-1", Path: "/srv/alpha/adr.md", ParentPath: "/srv/alpha", Name: "adr.md", Ext: ".md", Size: 100, ModTimeNs: 300, IndexedAt: now},
	}); err != nil {
		t.Fatal(err)
	}

	localCats, err := st.ListCategoriesForHost(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	var localDocs int
	for _, c := range localCats {
		if c.ID == "work_docs" {
			localDocs = c.Count
		}
	}
	if localDocs != 2 {
		t.Fatalf("expected 2 local work_docs, got %d", localDocs)
	}

	remotePage, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		HostID:     "remote-1",
		CategoryID: "work_docs",
		Limit:      10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(remotePage.Records) != 1 || remotePage.Records[0].HostID != "remote-1" {
		t.Fatalf("expected 1 remote-1 work_docs entry, got %+v", remotePage.Records)
	}

	// Filtering by parent folder name finds only the matching copy.
	betaOnly, err := st.FilesByCategoryPage(ctx, CategoryPageOptions{
		HostID:     "local",
		CategoryID: "work_docs",
		Filter:     "beta",
		Limit:      10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(betaOnly.Records) != 1 || betaOnly.Records[0].Path != "/work/beta/adr.md" {
		t.Fatalf("expected parent-path filter 'beta' to match /work/beta/adr.md, got %+v", betaOnly.Records)
	}

	// Verify host-scoped query uses idx_files_host_cat_name without temp B-tree sort.
	rows, err := st.readDB.QueryContext(ctx, `
		EXPLAIN QUERY PLAN
		SELECT f.id FROM files f
		WHERE f.host_id = ? AND f.category_id != '' AND f.category_id = ?
		ORDER BY f.name COLLATE NOCASE ASC, f.id ASC
		LIMIT 100 OFFSET 0
	`, "local", "work_docs")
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
	if !strings.Contains(planText, "idx_files_host_cat_name") {
		t.Fatalf("expected query plan to use idx_files_host_cat_name, got: %s", planText)
	}
	if strings.Contains(planText, "USE TEMP B-TREE") {
		t.Fatalf("expected query plan without temp B-tree sort, got: %s", planText)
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
		if err := st.UpsertContentFTS(ctx, r.HostID, r.Path, r.Name, "body", ""); err != nil {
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

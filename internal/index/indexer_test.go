package index

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func TestScanAllIncrementalDiffAndIgnorePrefixes(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed files + an ignored subdir
	f1 := filepath.Join(root, "alpha.go")
	f2 := filepath.Join(root, "beta.md")
	ignoredDir := filepath.Join(root, "internal_data")
	if err := os.MkdirAll(ignoredDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ignoredFile := filepath.Join(ignoredDir, "sonar.db")
	for _, p := range []string{f1, f2, ignoredFile} {
		if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var updateCalls atomic.Int32
	var statusCalls atomic.Int32
	idx := New(st, []string{root}, []string{".git"}, func() {
		updateCalls.Add(1)
	})
	idx.SetOnStatusChanged(func() {
		statusCalls.Add(1)
	})
	idx.SetIgnorePrefixes(ignoredDir)

	// 1st scan: indexes root + alpha.go + beta.md, skips ignoredDir, fires onUpdated once (not twice!).
	idx.ScanAll(ctx)
	if updateCalls.Load() != 1 {
		t.Fatalf("expected 1 onUpdated call after initial scan, got %d", updateCalls.Load())
	}
	if statusCalls.Load() != 2 {
		t.Fatalf("expected 2 onStatusChanged calls (start+finish), got %d", statusCalls.Load())
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", f1); !ok {
		t.Fatalf("expected alpha.go to be indexed")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", ignoredFile); ok {
		t.Fatalf("expected ignored prefix file to be excluded from index")
	}

	// 2nd scan with no filesystem changes: skips unchanged rows and does NOT fire heavy onUpdated!
	idx.ScanAll(ctx)
	if updateCalls.Load() != 1 {
		t.Fatalf("expected 0 extra onUpdated calls when nothing changed, got total=%d", updateCalls.Load())
	}

	// Delete beta.md and create gamma.py -> 3rd scan updates only changed paths and fires onUpdated.
	if err := os.Remove(f2); err != nil {
		t.Fatal(err)
	}
	f3 := filepath.Join(root, "gamma.py")
	if err := os.WriteFile(f3, []byte("print(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	idx.ScanAll(ctx)
	if updateCalls.Load() != 2 {
		t.Fatalf("expected onUpdated after file add/delete, got %d", updateCalls.Load())
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", f2); ok {
		t.Fatalf("expected deleted beta.md to be pruned from index")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", f3); !ok {
		t.Fatalf("expected new gamma.py to be indexed")
	}
}

func TestShouldIgnorePathHandlesDualSeparatorsAndCase(t *testing.T) {
	idx := New(nil, nil, nil, nil)
	idx.SetIgnorePrefixes(`C:\Users\alice\AppData\Local\Sonar`)

	for _, p := range []string{
		`C:\Users\alice\AppData\Local\Sonar\index.db`,
		`C:\Users\alice\AppData\Local\Sonar`,
		`c:\users\alice\appdata\local\sonar\index.db`,
	} {
		if !idx.shouldIgnorePath(p, filepath.Base(p)) {
			t.Fatalf("expected %q to be ignored", p)
		}
	}
	for _, p := range []string{
		`C:\Users\alice\AppData\Local\SonarExtra\index.db`,
		`C:\Users\alice\AppData\Local\Sonar2`,
	} {
		if idx.shouldIgnorePath(p, filepath.Base(p)) {
			t.Fatalf("expected %q to be kept", p)
		}
	}
}

func TestIgnorePrefixOnPOSIXIsCaseSensitive(t *testing.T) {
	idx := New(nil, nil, nil, nil)
	idx.SetIgnorePrefixes("/home/alice/Sonar")
	if !idx.shouldIgnorePath("/home/alice/Sonar/index.db", "index.db") {
		t.Fatal("expected exact POSIX prefix to be ignored")
	}
	if idx.shouldIgnorePath("/home/alice/sonar/index.db", "index.db") {
		t.Fatal("POSIX prefix matching must remain case-sensitive")
	}
}

func TestScanAllSkipsLinkedGitWorktreesAndGoPkgMod(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Primary repo (.git is a directory) -> should be indexed.
	primaryRepo := filepath.Join(root, "projects", "gymhub")
	if err := os.MkdirAll(filepath.Join(primaryRepo, ".git", "worktrees", "wt1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(primaryRepo, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	primaryDoc := filepath.Join(primaryRepo, "docs", "adr", "0002-runtime-soft-quota.md")
	if err := os.WriteFile(primaryDoc, []byte("# ADR"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Submodule inside repo (.git file points into /.git/modules/) -> should still be indexed.
	subMod := filepath.Join(primaryRepo, "submod")
	if err := os.MkdirAll(subMod, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subMod, ".git"), []byte("gitdir: ../.git/modules/submod\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	subDoc := filepath.Join(subMod, "README.md")
	if err := os.WriteFile(subDoc, []byte("# submod"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Linked git worktree (.git file points into /.git/worktrees/) -> must be skipped!
	wtDir := filepath.Join(root, "gymhub_wt_20260924")
	if err := os.MkdirAll(filepath.Join(wtDir, "docs", "adr"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtGitFile := "gitdir: " + filepath.Join(primaryRepo, ".git", "worktrees", "wt1") + "\n"
	if err := os.WriteFile(filepath.Join(wtDir, ".git"), []byte(wtGitFile), 0o644); err != nil {
		t.Fatal(err)
	}
	wtDoc := filepath.Join(wtDir, "docs", "adr", "0002-runtime-soft-quota.md")
	if err := os.WriteFile(wtDoc, []byte("# ADR copy"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Go module cache under go/pkg/mod -> must be skipped!
	goModDir := filepath.Join(root, "go", "pkg", "mod", "example.com@v1.0.0")
	if err := os.MkdirAll(goModDir, 0o755); err != nil {
		t.Fatal(err)
	}
	goModDoc := filepath.Join(goModDir, "README.md")
	if err := os.WriteFile(goModDoc, []byte("# mod"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Seed a stale DB row from an older scan inside the worktree to verify ScanAll prunes it.
	if err := st.UpsertFiles(ctx, []store.FileRecord{{
		HostID:     "local",
		Path:       wtDoc,
		ParentPath: filepath.Dir(wtDoc),
		Name:       filepath.Base(wtDoc),
		Ext:        ".md",
		Size:       10,
		ModTimeNs:  1000,
		IndexedAt:  1,
	}}); err != nil {
		t.Fatal(err)
	}

	idx := New(st, []string{root}, []string{".git"}, nil)
	idx.ScanAll(ctx)

	if _, ok, _ := st.GetFileByPath(ctx, "local", primaryDoc); !ok {
		t.Fatalf("expected primary repo doc to be indexed")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", subDoc); !ok {
		t.Fatalf("expected git submodule doc to be indexed")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", wtDoc); ok {
		t.Fatalf("expected linked git worktree doc to be excluded and pruned")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", goModDoc); ok {
		t.Fatalf("expected go/pkg/mod doc to be excluded")
	}
}

func TestScanAllBackfillsNativeTagsAndRefreshesCTimeOnlyChanges(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "native-index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	path := filepath.Join(root, "note.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var tagName atomic.Value
	tagName.Store("Alpha")
	idx := New(st, []string{root}, nil, nil)
	idx.SetNativeTagReader(func(string) ([]provider.NativeTag, error) {
		calls.Add(1)
		return []provider.NativeTag{{Name: tagName.Load().(string), Color: 4}}, nil
	})

	idx.ScanAll(ctx)
	rec, ok, err := st.GetFileByPath(ctx, "local", path)
	if err != nil || !ok {
		t.Fatalf("initial file lookup: ok=%v err=%v", ok, err)
	}
	if len(rec.NativeTags) != 1 || rec.NativeTags[0].Name != "Alpha" {
		t.Fatalf("initial native tags = %+v", rec.NativeTags)
	}

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT OR REPLACE INTO schema_meta(key, value) VALUES('native_tags_backfill', 'pending')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()
	calls.Store(0)
	tagName.Store("Backfilled")
	idx.ScanAll(ctx)
	if calls.Load() == 0 {
		t.Fatal("expected backfill scan to re-read Finder tags for unchanged files")
	}
	rec, ok, err = st.GetFileByPath(ctx, "local", path)
	if err != nil || !ok {
		t.Fatalf("backfill file lookup: ok=%v err=%v", ok, err)
	}
	if len(rec.NativeTags) != 1 || rec.NativeTags[0].Name != "Backfilled" {
		t.Fatalf("backfilled native tags = %+v", rec.NativeTags)
	}
	if st.NativeTagBackfillRequired(ctx) {
		t.Fatal("expected completed backfill marker")
	}

	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	beforeCTime := fileCTimeNs(before)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fileCTimeNs(after) == beforeCTime {
		t.Skip("filesystem did not expose a ctime-only change")
	}
	calls.Store(0)
	tagName.Store("AfterChmod")
	idx.ScanAll(ctx)
	if calls.Load() == 0 {
		t.Fatal("expected ctime-only change to re-read Finder tags")
	}
	rec, ok, err = st.GetFileByPath(ctx, "local", path)
	if err != nil || !ok {
		t.Fatalf("ctime file lookup: ok=%v err=%v", ok, err)
	}
	if len(rec.NativeTags) != 1 || rec.NativeTags[0].Name != "AfterChmod" {
		t.Fatalf("ctime-refreshed native tags = %+v", rec.NativeTags)
	}
}

func TestScanAllRespectsMaxEntriesCapAndSkipsStalePruningWhenTruncated(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Pre-populate an existing indexed file inside root that would be visited late.
	lastFile := filepath.Join(root, "e.txt")
	if err := st.UpsertFiles(ctx, []store.FileRecord{{
		HostID: "local", Path: lastFile, ParentPath: root, Name: "e.txt", Ext: ".txt", Size: 5, IndexedAt: 1,
	}}); err != nil {
		t.Fatal(err)
	}

	idx := New(st, []string{root}, nil, nil)
	idx.SetMaxEntries(3) // root + 2 files -> truncated before reaching e.txt
	idx.ScanAll(ctx)

	status := idx.Status()
	if !status.Truncated {
		t.Fatalf("expected Truncated=true when scan hits maxEntries cap, got %+v", status)
	}
	// Truncated walk must not prune unvisited entries.
	if _, ok, err := st.GetFileByPath(ctx, "local", lastFile); err != nil || !ok {
		t.Fatalf("truncated scan must not prune unvisited entry %q: ok=%v err=%v", lastFile, ok, err)
	}

	// Raising the cap completes cleanly and clears Truncated.
	idx.SetMaxEntries(100)
	idx.ScanAll(ctx)
	if idx.Status().Truncated {
		t.Fatalf("expected Truncated=false after uncapped scan, got %+v", idx.Status())
	}
	if total := st.TotalFiles(ctx, "local"); total < 6 {
		t.Fatalf("expected root + 5 files indexed, got %d", total)
	}
}

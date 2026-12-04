package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/store"
)

func TestScanAllRespectsGitignoreExcludeAndSonarignore(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	writeFile := func(rel, content string) string {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return full
	}

	// Git repository with .gitignore, nested .gitignore, and .git/info/exclude.
	writeFile("repo/.git/info/exclude", "local_scratch/\n")
	writeFile("repo/.gitignore", `
# Comments and blank lines
generated/
*.log
!important.log
/root_only_out
sub/cache_dir/
**/third_party_deps/
docs_gen/**
`)
	writeFile("repo/packages/web/.gitignore", `
.local_build/
!keep.log
`)

	// Files that MUST be indexed:
	keepMain := writeFile("repo/main.go", "package main")
	keepImportantLog := writeFile("repo/important.log", "keep")
	keepSubLog := writeFile("repo/packages/web/keep.log", "keep in subdir")
	keepNestedRootOnly := writeFile("repo/nested/root_only_out/readme.md", "not anchored at root")
	keepDocsGenDirFile := writeFile("repo/docs/guide.md", "# guide")

	// Files that MUST be ignored via .gitignore / .git/info/exclude:
	ignGenerated := writeFile("repo/generated/0002-runtime-soft-quota.md", "gen")
	ignDebugLog := writeFile("repo/debug.log", "noise")
	ignRootOnly := writeFile("repo/root_only_out/artifact.md", "ignored")
	ignSubCache := writeFile("repo/sub/cache_dir/doc.md", "ignored")
	ignThirdParty := writeFile("repo/packages/web/third_party_deps/pkg/README.md", "ignored")
	ignDocsGen := writeFile("repo/docs_gen/a/b/page.md", "ignored")
	ignWebBuild := writeFile("repo/packages/web/.local_build/out.js", "ignored")
	ignExclude := writeFile("repo/local_scratch/tmp.md", "ignored")

	// Sibling non-git folder: .gitignore must NOT leak from repo OR apply without .git,
	// while .sonarignore MUST apply anywhere.
	writeFile("plain_folder/.gitignore", "should_not_ignore_without_git/\n")
	writeFile("plain_folder/.sonarignore", "sonar_ignored/\n")
	keepPlainLog := writeFile("plain_folder/app.log", "sibling repo rules must not leak")
	keepPlainNoGit := writeFile("plain_folder/should_not_ignore_without_git/note.md", "kept")
	ignSonar := writeFile("plain_folder/sonar_ignored/secret.md", "ignored by .sonarignore")

	// Seed a stale previously-indexed row inside an ignored folder to verify ScanAll prunes it.
	if err := st.UpsertFiles(ctx, []store.FileRecord{{
		HostID:     "local",
		Path:       ignGenerated,
		ParentPath: filepath.Dir(ignGenerated),
		Name:       filepath.Base(ignGenerated),
		Ext:        ".md",
		Size:       3,
		ModTimeNs:  1000,
		IndexedAt:  1,
	}}); err != nil {
		t.Fatal(err)
	}

	idx := New(st, []string{root}, []string{".git"}, nil)
	idx.ScanAll(ctx)

	for _, want := range []string{
		keepMain,
		keepImportantLog,
		keepSubLog,
		keepNestedRootOnly,
		keepDocsGenDirFile,
		keepPlainLog,
		keepPlainNoGit,
	} {
		if _, ok, _ := st.GetFileByPath(ctx, "local", want); !ok {
			t.Fatalf("expected path to be indexed: %s", want)
		}
	}

	for _, skip := range []string{
		ignGenerated,
		ignDebugLog,
		ignRootOnly,
		ignSubCache,
		ignThirdParty,
		ignDocsGen,
		ignWebBuild,
		ignExclude,
		ignSonar,
	} {
		if _, ok, _ := st.GetFileByPath(ctx, "local", skip); ok {
			t.Fatalf("expected path to be ignored/pruned: %s", skip)
		}
	}
}

func TestIsIgnoredByRepoRulesForWatcherEvents(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("custom_deps/\n*.tmp\n!keep.tmp\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !isIgnoredByRepoRules(root, filepath.Join(repo, "custom_deps", "pkg", "index.js"), false) {
		t.Fatalf("expected file under gitignored directory to be ignored")
	}
	if !isIgnoredByRepoRules(root, filepath.Join(repo, "a.tmp"), false) {
		t.Fatalf("expected *.tmp file to be ignored")
	}
	if isIgnoredByRepoRules(root, filepath.Join(repo, "keep.tmp"), false) {
		t.Fatalf("expected negated !keep.tmp file NOT to be ignored")
	}
	if isIgnoredByRepoRules(root, filepath.Join(repo, "src", "main.go"), false) {
		t.Fatalf("expected normal source file NOT to be ignored")
	}
}

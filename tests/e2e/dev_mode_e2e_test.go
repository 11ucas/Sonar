//go:build e2e

package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func runE2EGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func TestE2EDevModeSidebarChangesAndFolderPreview(t *testing.T) {
	repo := t.TempDir()
	runE2EGit(t, repo, "init", "-b", "main")
	runE2EGit(t, repo, "config", "user.name", "Sonar E2E")
	runE2EGit(t, repo, "config", "user.email", "e2e@example.com")
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Sonar E2E\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "src", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runE2EGit(t, repo, "add", ".")
	runE2EGit(t, repo, "commit", "-m", "init")

	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Sonar E2E changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "untracked.txt"), []byte("hello e2e diff\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{repo}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := mainwin.NewApp(eng, repo)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("Changes") || !tt.HasText("Pull Requests") {
		t.Fatalf("expected Dev Mode sidebar sections, got %v", tt.Texts())
	}
	if !tt.HasText("Pull requests are only available for GitHub repositories") {
		t.Fatalf("expected PR unavailable hint for non-GitHub repo, got %v", tt.Texts())
	}

	// Clicking Changes opens the read-only diff tab.
	if err := tt.Click("Changes"); err != nil {
		t.Fatalf("click Changes: %v", err)
	}
	tt.Frame()
	if !tt.HasText("untracked.txt") || !tt.HasText("hello e2e diff") {
		t.Fatalf("expected Changes diff content, got %v", tt.Texts())
	}

	// Double-click src opens folder preview without navigating away from the repo root.
	if err := tt.Click("src"); err != nil {
		t.Fatalf("first click src: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	if err := tt.Click("src"); err != nil {
		t.Fatalf("second click src: %v", err)
	}
	tt.Frame()
	if !tt.HasText("untracked.txt") {
		t.Fatalf("expected to remain in repo root after double-clicking folder, got %v", tt.Texts())
	}
	if !tt.HasText("General") || !tt.HasText("Permissions") {
		t.Fatalf("expected folder metadata preview tab, got %v", tt.Texts())
	}
}

package mainwin

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func initMainwinGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "Alice")
	run("config", "user.email", "alice@example.com")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Sonar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "init repo")
	return dir
}

func TestGitProjectModeLocksAndRestoresState(t *testing.T) {
	plainDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(plainDir, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	repoDir := initMainwinGitRepo(t)

	app, _ := newTestAppForTree(t, plainDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	tab := app.curTab()
	if app.isGitProjectMode(tab) {
		t.Fatalf("expected plainDir not to be in Git Project mode")
	}
	if tab.ShowPreview || tab.ShowHidden || app.curViewMode() != ViewList {
		t.Fatalf("unexpected initial plain state: preview=%v hidden=%v mode=%v", tab.ShowPreview, tab.ShowHidden, app.curViewMode())
	}

	// Navigate into Git repo -> locks ViewTree, ShowHidden=true, ShowPreview=true.
	app.navigateTo(tab, provider.LocalHostID, repoDir, "")
	tt.Frame()

	if !app.isGitProjectMode(tab) {
		t.Fatalf("expected Git Project mode to be active")
	}
	if app.curViewMode() != ViewTree || !app.tabShowHidden(tab) || !tab.ShowPreview {
		t.Fatalf("expected locked Tree+Hidden+Preview, got mode=%v hidden=%v preview=%v",
			app.curViewMode(), app.tabShowHidden(tab), tab.ShowPreview)
	}

	// Shortcuts and programmatic toggles should not unlock ViewMode, ShowHidden, or ShowPreview.
	app.SetViewModeForTab(tab, ViewList)
	app.toggleTabShowHidden(tab)
	app.setTabPreviewOpen(tab, false)
	tt.Frame()

	if app.curViewMode() != ViewTree || !app.tabShowHidden(tab) || !tab.ShowPreview {
		t.Fatalf("expected Git Project mode to block modifications, got mode=%v hidden=%v preview=%v",
			app.curViewMode(), app.tabShowHidden(tab), tab.ShowPreview)
	}

	// View switcher buttons must not be rendered; Worktree & Branch pills must be rendered.
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.list_view")); ok {
		t.Fatalf("expected list view switcher button to be hidden in Git Project mode")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("git.worktree_tip")); !ok {
		t.Fatalf("expected worktree pill button in Git Project mode")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("git.branch_tip")); !ok {
		t.Fatalf("expected branch pill button in Git Project mode")
	}

	// Clicking a folder in Tree Mode must not auto-open a preview tab for the folder.
	subDir := filepath.Join(repoDir, "src")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.navigateTo(tab, provider.LocalHostID, repoDir, "")
	tt.Frame()
	if err := tt.Click("src"); err != nil {
		t.Fatalf("failed to click src folder: %v", err)
	}
	tt.Frame()
	if tab.PreviewRoot != nil && tab.PreviewRoot.totalTabCount() > 0 {
		t.Fatalf("expected clicking folder in Git Project mode not to open folder preview, got %d preview tabs", tab.PreviewRoot.totalTabCount())
	}

	// Navigate back to plainDir -> restores previous ViewList, ShowHidden=false, ShowPreview=false.
	app.navigateTo(tab, provider.LocalHostID, plainDir, "")
	tt.Frame()

	if app.isGitProjectMode(tab) {
		t.Fatalf("expected Git Project mode to be inactive in plainDir")
	}
	if app.curViewMode() != ViewList || app.tabShowHidden(tab) || tab.ShowPreview {
		t.Fatalf("expected previous state restored, got mode=%v hidden=%v preview=%v",
			app.curViewMode(), app.tabShowHidden(tab), tab.ShowPreview)
	}
}

func TestGitProjectWorktreeAndBranchPopovers(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	tab := app.curTab()
	if !tab.GitStatus.IsRepo || tab.GitStatus.CurrentBranch != "main" {
		t.Fatalf("expected GitStatus inspected on main, got %+v", tab.GitStatus)
	}

	// Open worktree popover by clicking worktree pill.
	wtInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("git.worktree_tip"))
	if !ok {
		t.Fatalf("expected worktree pill")
	}
	tt.ClickAt(wtInfo.Bounds.X+wtInfo.Bounds.W/2, wtInfo.Bounds.Y+wtInfo.Bounds.H/2)
	tt.Frame()
	if !tab.GitWorktreeMenuOpen {
		t.Fatalf("expected worktree popover to open")
	}
	if !tt.HasText(app.t("git.worktree_main_label")) {
		t.Fatalf("expected main worktree row in popover")
	}

	// Close the worktree popover before opening the branch row underneath it.
	tab.GitWorktreeMenuOpen = false
	tt.Frame()

	// Open branch popover by clicking branch row.
	brInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("git.branch_tip"))
	if !ok {
		t.Fatalf("expected branch pill")
	}
	tt.ClickAt(brInfo.Bounds.X+brInfo.Bounds.W/2, brInfo.Bounds.Y+brInfo.Bounds.H/2)
	tt.Frame()
	if tab.GitWorktreeMenuOpen || !tab.GitBranchMenuOpen {
		t.Fatalf("expected branch popover open and worktree popover closed")
	}
	if !tt.HasText(app.t("git.branch_local")) {
		t.Fatalf("expected Local Branches section")
	}

	// Create and switch to a new branch via gitCreateBranch.
	app.gitCreateBranch(tab, "feat/popover-test")
	tt.Frame()
	if tab.GitStatus.CurrentBranch != "feat/popover-test" || tab.GitStatus.IsMainBranch {
		t.Fatalf("expected switched to non-main branch feat/popover-test, got %+v", tab.GitStatus)
	}
}

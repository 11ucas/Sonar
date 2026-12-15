package gitops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "Test User")
	run("config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "initial commit")
	return dir
}

func TestInspectAndBranchWorkflow(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)

	st, err := Inspect(ctx, dir)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if !st.IsRepo {
		t.Fatalf("expected IsRepo=true")
	}
	if st.CurrentBranch != "main" {
		t.Fatalf("expected CurrentBranch=main, got %q", st.CurrentBranch)
	}
	if !st.IsMainBranch {
		t.Fatalf("expected IsMainBranch=true")
	}
	if st.Dirty {
		t.Fatalf("expected Dirty=false on clean repo")
	}
	if len(st.Worktrees) != 1 || !st.Worktrees[0].IsMain || !st.Worktrees[0].IsCurrent {
		t.Fatalf("unexpected worktrees: %+v", st.Worktrees)
	}
	if len(st.LocalBranches) != 1 || st.LocalBranches[0].Name != "main" || !st.LocalBranches[0].IsCurrent {
		t.Fatalf("unexpected local branches: %+v", st.LocalBranches)
	}
	if st.LocalBranches[0].Author != "Test User" || st.LocalBranches[0].Subject != "initial commit" {
		t.Fatalf("unexpected branch metadata: %+v", st.LocalBranches[0])
	}

	// Untracked file should mark repo dirty.
	if err := os.WriteFile(filepath.Join(dir, "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err = Inspect(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Dirty {
		t.Fatalf("expected Dirty=true with untracked file")
	}
	_ = os.Remove(filepath.Join(dir, "dirty.txt"))

	// Create and checkout a new branch.
	if err := CreateAndCheckoutBranch(ctx, dir, "feat/test"); err != nil {
		t.Fatalf("CreateAndCheckoutBranch failed: %v", err)
	}
	st, err = Inspect(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.CurrentBranch != "feat/test" || st.IsMainBranch {
		t.Fatalf("expected feat/test non-main branch, got %q (main=%v)", st.CurrentBranch, st.IsMainBranch)
	}

	// Switch back to main and delete feat/test.
	if err := CheckoutBranch(ctx, dir, Branch{Name: "main"}); err != nil {
		t.Fatalf("CheckoutBranch main failed: %v", err)
	}
	if err := DeleteLocalBranch(ctx, dir, "feat/test", false); err != nil {
		t.Fatalf("DeleteLocalBranch failed: %v", err)
	}
	st, err = Inspect(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.LocalBranches) != 1 {
		t.Fatalf("expected 1 local branch after delete, got %d", len(st.LocalBranches))
	}

	// Create a new worktree.
	wtPath, err := CreateWorktree(ctx, dir, "wt-feature", "main")
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Fatalf("expected worktree directory to exist at %s: %v", wtPath, err)
	}
	stWT, err := Inspect(ctx, wtPath)
	if err != nil {
		t.Fatalf("Inspect worktree failed: %v", err)
	}
	if stWT.CurrentWorktreeName != "wt-feature" {
		t.Fatalf("expected CurrentWorktreeName=wt-feature, got %q", stWT.CurrentWorktreeName)
	}
	if len(stWT.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees, got %d", len(stWT.Worktrees))
	}
}

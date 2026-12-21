package gitops

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestParseGitHubRemote(t *testing.T) {
	cases := []struct {
		raw   string
		owner string
		repo  string
		ok    bool
	}{
		{"git@github.com:11ucas/Sonar.git", "11ucas", "Sonar", true},
		{"https://github.com/11ucas/Sonar.git", "11ucas", "Sonar", true},
		{"https://github.com/11ucas/Sonar", "11ucas", "Sonar", true},
		{"ssh://git@github.com/11ucas/Sonar.git", "11ucas", "Sonar", true},
		{"git@gitlab.com:11ucas/Sonar.git", "", "", false},
		{"https://example.com/a/b.git", "", "", false},
		{"", "", "", false},
	}
	for _, tc := range cases {
		owner, repo, ok := ParseGitHubRemote(tc.raw)
		if ok != tc.ok || owner != tc.owner || repo != tc.repo {
			t.Fatalf("ParseGitHubRemote(%q) = %q,%q,%v; want %q,%q,%v", tc.raw, owner, repo, ok, tc.owner, tc.repo, tc.ok)
		}
	}
}

func TestParsePRListJSONStatusPriority(t *testing.T) {
	data := []byte(`[
		{"number":1,"title":"Draft PR","url":"https://github.com/o/r/pull/1","isDraft":true,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN"},
		{"number":2,"title":"Failing","url":"https://github.com/o/r/pull/2","isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"FAILURE"}]},
		{"number":3,"title":"Pending","url":"https://github.com/o/r/pull/3","isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","statusCheckRollup":[{"__typename":"StatusContext","state":"PENDING"}]},
		{"number":4,"title":"Changes","url":"https://github.com/o/r/pull/4","isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","reviewDecision":"CHANGES_REQUESTED"},
		{"number":5,"title":"Conflicts","url":"https://github.com/o/r/pull/5","isDraft":false,"mergeable":"CONFLICTING","mergeStateStatus":"DIRTY"},
		{"number":6,"title":"Blocked","url":"https://github.com/o/r/pull/6","isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED"},
		{"number":7,"title":"Ready","url":"https://github.com/o/r/pull/7","isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]},
		{"number":8,"title":"Open","url":"https://github.com/o/r/pull/8","isDraft":false,"mergeable":"UNKNOWN","mergeStateStatus":"UNKNOWN"}
	]`)
	prs, err := parsePRListJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []PullRequestStatus{
		PRStatusDraft, PRStatusChecksFailing, PRStatusChecksPending, PRStatusChangesRequest,
		PRStatusConflicts, PRStatusBlocked, PRStatusReadyToMerge, PRStatusOpen,
	}
	if len(prs) != len(want) {
		t.Fatalf("got %d PRs, want %d", len(prs), len(want))
	}
	for i, w := range want {
		if prs[i].Status != w {
			t.Fatalf("PR %d status = %q, want %q", i+1, prs[i].Status, w)
		}
	}
}

func TestInspectPullRequestsErrorsAndList(t *testing.T) {
	ctx := context.Background()
	dir := initTestRepo(t)
	runGitTest(t, dir, "remote", "add", "origin", "git@github.com:11ucas/Sonar.git")
	runGitTest(t, dir, "checkout", "-b", "feat/pr-test")

	origRunner, origLook := ghRunner, ghLookPath
	defer func() { ghRunner, ghLookPath = origRunner, origLook }()

	// Missing gh.
	ghLookPath = func() (string, error) { return "", errors.New("not found") }
	if _, err := InspectPullRequests(ctx, dir); !errors.Is(err, ErrGhMissing) {
		t.Fatalf("expected ErrGhMissing, got %v", err)
	}

	// Unauthenticated gh.
	ghLookPath = func() (string, error) { return "/usr/bin/gh", nil }
	ghRunner = func(ctx context.Context, dir string, args ...string) (string, string, error) {
		return "", "To get started with GitHub CLI, please run: gh auth login", errors.New("exit status 1")
	}
	if _, err := InspectPullRequests(ctx, dir); !errors.Is(err, ErrGhNotAuthenticated) {
		t.Fatalf("expected ErrGhNotAuthenticated, got %v", err)
	}

	// Successful list.
	var gotArgs []string
	ghRunner = func(ctx context.Context, dir string, args ...string) (string, string, error) {
		gotArgs = args
		return `[{"number":9,"title":"Dev Mode","url":"https://github.com/11ucas/Sonar/pull/9","isDraft":false,"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN"}]`, "", nil
	}
	prs, err := InspectPullRequests(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 1 || prs[0].Number != 9 || prs[0].Status != PRStatusReadyToMerge {
		t.Fatalf("unexpected PRs: %+v", prs)
	}
	joined := ""
	for _, a := range gotArgs {
		joined += a + " "
	}
	if !strings.Contains(joined, "pr list") || !strings.Contains(joined, "--head feat/pr-test") {
		t.Fatalf("unexpected gh args: %v", gotArgs)
	}

	// Non-GitHub remote.
	runGitTest(t, dir, "remote", "set-url", "origin", "https://gitlab.com/a/b.git")
	if _, err := InspectPullRequests(ctx, dir); !errors.Is(err, ErrNoGitHubRemote) {
		t.Fatalf("expected ErrNoGitHubRemote, got %v", err)
	}

	// Non-repo directory.
	if _, err := InspectPullRequests(ctx, t.TempDir()); err == nil {
		t.Fatalf("expected error for non-repo directory")
	}
}

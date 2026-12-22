package gitops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

// PullRequestStatus is the summarized review/merge state shown in Dev Mode.
type PullRequestStatus string

const (
	PRStatusDraft          PullRequestStatus = "draft"
	PRStatusChecksFailing  PullRequestStatus = "checks_failing"
	PRStatusChecksPending  PullRequestStatus = "checks_pending"
	PRStatusChangesRequest PullRequestStatus = "changes_requested"
	PRStatusConflicts      PullRequestStatus = "conflicts"
	PRStatusBlocked        PullRequestStatus = "blocked"
	PRStatusReadyToMerge   PullRequestStatus = "ready_to_merge"
	PRStatusOpen           PullRequestStatus = "open"
)

// PullRequest is a single open pull request associated with the current branch.
type PullRequest struct {
	Number int
	Title  string
	URL    string
	Status PullRequestStatus
}

var (
	ErrNoGitHubRemote     = errors.New("not a GitHub repository")
	ErrGhMissing          = errors.New("GitHub CLI (gh) is not installed")
	ErrGhNotAuthenticated = errors.New("GitHub CLI is not authenticated")
)

// ParseGitHubRemote extracts owner and repo from a GitHub remote URL.
func ParseGitHubRemote(raw string) (owner, repo string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	var host, path string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", "", false
		}
		host = u.Hostname()
		path = strings.TrimPrefix(u.Path, "/")
	} else if idx := strings.Index(raw, ":"); idx > 0 && strings.Contains(raw[:idx], "@") {
		// scp-like git@github.com:owner/repo.git
		hostPart := raw[:idx]
		if at := strings.LastIndex(hostPart, "@"); at >= 0 {
			hostPart = hostPart[at+1:]
		}
		host = hostPart
		path = raw[idx+1:]
	} else {
		return "", "", false
	}
	if !strings.EqualFold(host, "github.com") && !strings.EqualFold(host, "www.github.com") {
		return "", "", false
	}
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// ghRunner is a test seam for executing gh.
var ghRunner = func(ctx context.Context, dir string, args ...string) (stdout, stderr string, err error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = dir
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return out.String(), errBuf.String(), err
}

// ghLookPath is a test seam for locating gh.
var ghLookPath = func() (string, error) { return exec.LookPath("gh") }

// InspectPullRequests returns open pull requests for the current branch.
// It only supports GitHub remotes and uses the local gh CLI.
func InspectPullRequests(ctx context.Context, dir string) ([]PullRequest, error) {
	top, err := repoTopLevel(ctx, dir)
	if err != nil {
		return nil, err
	}
	remoteOut, err := runGit(ctx, top, "remote", "get-url", "origin")
	if err != nil {
		return nil, ErrNoGitHubRemote
	}
	owner, repo, ok := ParseGitHubRemote(remoteOut)
	if !ok {
		return nil, ErrNoGitHubRemote
	}
	branchOut, err := runGit(ctx, top, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return nil, err
	}
	branch := strings.TrimSpace(branchOut)
	if branch == "" || branch == "HEAD" {
		return nil, nil
	}
	if _, err := ghLookPath(); err != nil {
		return nil, ErrGhMissing
	}
	repoArg := owner + "/" + repo
	args := []string{
		"pr", "list",
		"--repo", repoArg,
		"--head", branch,
		"--state", "open",
		"--limit", "20",
		"--json", "number,title,url,isDraft,mergeable,mergeStateStatus,reviewDecision,statusCheckRollup",
	}
	stdout, stderr, err := ghRunner(ctx, top, args...)
	if err != nil {
		lower := strings.ToLower(stderr + " " + err.Error())
		if strings.Contains(lower, "auth login") || strings.Contains(lower, "not logged into") || strings.Contains(lower, "authentication") || strings.Contains(lower, "no oauth token") || strings.Contains(lower, "bad credentials") {
			return nil, ErrGhNotAuthenticated
		}
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("gh pr list: %s", msg)
	}
	prs, err := parsePRListJSON([]byte(stdout))
	if err != nil {
		return nil, err
	}
	return prs, nil
}

type rawPR struct {
	Number            int        `json:"number"`
	Title             string     `json:"title"`
	URL               string     `json:"url"`
	IsDraft           bool       `json:"isDraft"`
	Mergeable         string     `json:"mergeable"`
	MergeStateStatus  string     `json:"mergeStateStatus"`
	ReviewDecision    string     `json:"reviewDecision"`
	StatusCheckRollup []rawCheck `json:"statusCheckRollup"`
}

type rawCheck struct {
	TypeName   string `json:"__typename"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

func parsePRListJSON(data []byte) ([]PullRequest, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var raw []rawPR
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, fmt.Errorf("parse gh pr list output: %w", err)
	}
	out := make([]PullRequest, 0, len(raw))
	for _, r := range raw {
		out = append(out, PullRequest{
			Number: r.Number,
			Title:  r.Title,
			URL:    r.URL,
			Status: computePRStatus(r),
		})
	}
	return out, nil
}

func computePRStatus(p rawPR) PullRequestStatus {
	if p.IsDraft {
		return PRStatusDraft
	}
	failing, pending := false, false
	for _, c := range p.StatusCheckRollup {
		state := strings.ToUpper(strings.TrimSpace(c.State))
		if state != "" {
			switch state {
			case "FAILURE", "ERROR":
				failing = true
			case "PENDING", "EXPECTED":
				pending = true
			}
			continue
		}
		status := strings.ToUpper(strings.TrimSpace(c.Status))
		conclusion := strings.ToUpper(strings.TrimSpace(c.Conclusion))
		switch conclusion {
		case "FAILURE", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE", "CANCELLED":
			failing = true
		}
		if status != "" && status != "COMPLETED" {
			pending = true
		}
	}
	if failing {
		return PRStatusChecksFailing
	}
	if pending {
		return PRStatusChecksPending
	}
	if strings.EqualFold(p.ReviewDecision, "CHANGES_REQUESTED") {
		return PRStatusChangesRequest
	}
	if strings.EqualFold(p.Mergeable, "CONFLICTING") || strings.EqualFold(p.MergeStateStatus, "DIRTY") {
		return PRStatusConflicts
	}
	if strings.EqualFold(p.MergeStateStatus, "BLOCKED") {
		return PRStatusBlocked
	}
	if strings.EqualFold(p.Mergeable, "MERGEABLE") && (strings.EqualFold(p.MergeStateStatus, "CLEAN") || strings.EqualFold(p.MergeStateStatus, "HAS_HOOKS")) {
		return PRStatusReadyToMerge
	}
	return PRStatusOpen
}

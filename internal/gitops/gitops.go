package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Worktree represents a single git worktree entry.
type Worktree struct {
	Path      string
	Head      string
	Branch    string
	IsMain    bool
	IsCurrent bool
	Display   string
}

// Branch represents a local or remote git branch with its latest commit metadata.
type Branch struct {
	Name       string
	ShortName  string
	Remote     string
	IsRemote   bool
	IsCurrent  bool
	Author     string
	CommitTime time.Time
	Subject    string
}

// RepoStatus holds the inspected git state for a directory.
type RepoStatus struct {
	IsRepo              bool
	CurrentBranch       string
	DefaultBranch       string
	IsMainBranch        bool
	Dirty               bool
	CurrentWorktreeName string
	Worktrees           []Worktree
	LocalBranches       []Branch
	RemoteBranches      []Branch
}

// Inspect gathers current branch, dirty status, worktrees, and branches for dir.
func Inspect(ctx context.Context, dir string) (RepoStatus, error) {
	var st RepoStatus
	if dir == "" {
		return st, errors.New("empty directory")
	}

	topOut, err := runGit(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return st, err
	}
	_ = topOut
	st.IsRepo = true

	// Current branch (or detached HEAD short SHA).
	branchOut, err := runGit(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err == nil {
		b := strings.TrimSpace(branchOut)
		if b == "HEAD" {
			if shaOut, shaErr := runGit(ctx, dir, "rev-parse", "--short", "HEAD"); shaErr == nil {
				b = strings.TrimSpace(shaOut)
			}
		}
		st.CurrentBranch = b
	}

	// Dirty check (includes untracked files).
	statusOut, err := runGit(ctx, dir, "status", "--porcelain")
	if err == nil {
		st.Dirty = strings.TrimSpace(statusOut) != ""
	}

	// Default branch from origin/HEAD.
	if headOut, err := runGit(ctx, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "--short"); err == nil {
		ref := strings.TrimSpace(headOut)
		if idx := strings.IndexByte(ref, '/'); idx >= 0 && idx+1 < len(ref) {
			st.DefaultBranch = ref[idx+1:]
		} else if ref != "" {
			st.DefaultBranch = ref
		}
	}

	// Worktrees.
	if wtOut, err := runGit(ctx, dir, "worktree", "list", "--porcelain"); err == nil {
		st.Worktrees = parseWorktrees(wtOut, dir)
		for _, wt := range st.Worktrees {
			if wt.IsCurrent {
				if wt.IsMain {
					st.CurrentWorktreeName = "main worktree"
				} else {
					st.CurrentWorktreeName = filepath.Base(wt.Path)
				}
				break
			}
		}
	}
	if st.CurrentWorktreeName == "" {
		st.CurrentWorktreeName = "main worktree"
	}

	// Branches (local + remote).
	const sep = "\x1f"
	fmtArg := "--format=%(refname)" + sep + "%(HEAD)" + sep + "%(authorname)" + sep + "%(committerdate:unix)" + sep + "%(contents:subject)"
	if refOut, err := runGit(ctx, dir, "for-each-ref", "--sort=-committerdate", fmtArg, "refs/heads", "refs/remotes"); err == nil {
		st.LocalBranches, st.RemoteBranches = parseBranches(refOut, sep, st.CurrentBranch)
	}

	// Fallback default branch detection if origin/HEAD was absent.
	if st.DefaultBranch == "" {
		hasMain, hasMaster := false, false
		for _, b := range st.LocalBranches {
			if b.Name == "main" {
				hasMain = true
			} else if b.Name == "master" {
				hasMaster = true
			}
		}
		if hasMain {
			st.DefaultBranch = "main"
		} else if hasMaster {
			st.DefaultBranch = "master"
		}
	}

	if st.CurrentBranch != "" {
		if st.DefaultBranch != "" {
			st.IsMainBranch = st.CurrentBranch == st.DefaultBranch
		} else {
			st.IsMainBranch = st.CurrentBranch == "main" || st.CurrentBranch == "master"
		}
	}

	return st, nil
}

// CreateWorktree creates a new linked worktree under <mainRepo>.worktrees/<sanitizedName>
// based on baseRef, and returns the created worktree path.
func CreateWorktree(ctx context.Context, dir, name, baseRef string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("worktree name is required")
	}
	baseRef = strings.TrimSpace(baseRef)
	if baseRef == "" {
		baseRef = "HEAD"
	}

	wtOut, err := runGit(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	wts := parseWorktrees(wtOut, dir)
	mainPath := dir
	for _, wt := range wts {
		if wt.IsMain && wt.Path != "" {
			mainPath = wt.Path
			break
		}
	}

	folderName := strings.NewReplacer("/", "-", "\\", "-", " ", "-").Replace(name)
	parent := filepath.Dir(mainPath)
	repoBase := filepath.Base(mainPath)
	targetPath := filepath.Join(parent, repoBase+".worktrees", folderName)

	if _, err := runGit(ctx, dir, "worktree", "add", "-b", name, targetPath, baseRef); err != nil {
		return "", err
	}
	return targetPath, nil
}

// CheckoutBranch switches to a local branch, or creates/switches to a local tracking branch for a remote branch.
func CheckoutBranch(ctx context.Context, dir string, b Branch) error {
	if !b.IsRemote {
		_, err := runGit(ctx, dir, "checkout", b.Name)
		return err
	}
	// If local branch with ShortName already exists, check it out directly.
	if b.ShortName != "" {
		if _, err := runGit(ctx, dir, "show-ref", "--verify", "--quiet", "refs/heads/"+b.ShortName); err == nil {
			_, err := runGit(ctx, dir, "checkout", b.ShortName)
			return err
		}
	}
	_, err := runGit(ctx, dir, "checkout", "--track", b.Name)
	return err
}

// CreateAndCheckoutBranch creates a new local branch from HEAD and switches to it.
func CreateAndCheckoutBranch(ctx context.Context, dir, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("branch name is required")
	}
	_, err := runGit(ctx, dir, "checkout", "-b", name)
	return err
}

// DeleteLocalBranch deletes a local branch. When force is true, uses -D; otherwise -d.
func DeleteLocalBranch(ctx context.Context, dir, name string, force bool) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("branch name is required")
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := runGit(ctx, dir, "branch", flag, name)
	return err
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

func parseWorktrees(out, curDir string) []Worktree {
	curClean := canonicalPath(curDir)
	blocks := strings.Split(strings.TrimSpace(out), "\n\n")
	wts := make([]Worktree, 0, len(blocks))
	for i, blk := range blocks {
		blk = strings.TrimSpace(blk)
		if blk == "" {
			continue
		}
		var wt Worktree
		wt.IsMain = i == 0
		for _, line := range strings.Split(blk, "\n") {
			switch {
			case strings.HasPrefix(line, "worktree "):
				wt.Path = strings.TrimPrefix(line, "worktree ")
			case strings.HasPrefix(line, "HEAD "):
				sha := strings.TrimPrefix(line, "HEAD ")
				if len(sha) > 7 {
					sha = sha[:7]
				}
				wt.Head = sha
			case strings.HasPrefix(line, "branch "):
				ref := strings.TrimPrefix(line, "branch ")
				wt.Branch = strings.TrimPrefix(ref, "refs/heads/")
			case line == "detached":
				if wt.Branch == "" {
					wt.Branch = "detached"
				}
			}
		}
		if wt.Path == "" {
			continue
		}
		wt.IsCurrent = canonicalPath(wt.Path) == curClean
		if wt.IsMain {
			wt.Display = "main worktree"
		} else {
			wt.Display = filepath.Base(wt.Path)
		}
		wts = append(wts, wt)
	}
	return wts
}

func parseBranches(out, sep, curBranch string) (local, remote []Branch) {
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, sep, 5)
		if len(parts) < 5 {
			continue
		}
		refname, headMark, author, unixStr, subject := parts[0], parts[1], parts[2], parts[3], parts[4]
		var commitTime time.Time
		if sec, err := strconv.ParseInt(strings.TrimSpace(unixStr), 10, 64); err == nil && sec > 0 {
			commitTime = time.Unix(sec, 0)
		}

		if strings.HasPrefix(refname, "refs/heads/") {
			name := strings.TrimPrefix(refname, "refs/heads/")
			local = append(local, Branch{
				Name:       name,
				ShortName:  name,
				IsCurrent:  strings.TrimSpace(headMark) == "*" || name == curBranch,
				Author:     author,
				CommitTime: commitTime,
				Subject:    subject,
			})
		} else if strings.HasPrefix(refname, "refs/remotes/") {
			name := strings.TrimPrefix(refname, "refs/remotes/")
			if strings.HasSuffix(name, "/HEAD") {
				continue
			}
			rem := ""
			short := name
			if idx := strings.IndexByte(name, '/'); idx >= 0 {
				rem = name[:idx]
				short = name[idx+1:]
			}
			remote = append(remote, Branch{
				Name:       name,
				ShortName:  short,
				Remote:     rem,
				IsRemote:   true,
				Author:     author,
				CommitTime: commitTime,
				Subject:    subject,
			})
		}
	}
	return local, remote
}

func canonicalPath(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	return clean
}

package apply

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
)

// BuildPlan converts a Compare result into a reviewable Plan for dir. It is a
// pure transformation: no provider calls or writes happen here. Every compare
// item produces exactly one Action (copy/delete/skip) so callers can inspect,
// remove or disable individual entries before applying.
func BuildPlan(result *compare.Result, dir Direction, opts PlanOptions) (*Plan, error) {
	if result == nil {
		return nil, fmt.Errorf("%w: nil compare result", ErrInvalidPlan)
	}
	if !dir.Valid() {
		return nil, fmt.Errorf("%w: invalid direction %q", ErrInvalidPlan, dir)
	}
	plan := &Plan{
		Direction: dir,
		Left:      result.Left,
		Right:     result.Right,
		Actions:   make([]Action, 0, len(result.Items)),
	}
	left := sideView{host: result.Left.HostID, root: result.Left.Path}
	right := sideView{host: result.Right.HostID, root: result.Right.Path}
	if dir == LeftToRight {
		left.role, right.role = sourceRole, targetRole
	} else {
		right.role, left.role = sourceRole, targetRole
	}

	for _, item := range result.Items {
		a := buildAction(item, opts, left, right)
		plan.Actions = append(plan.Actions, a)
		plan.Summary.Total++
		if a.Blocked {
			plan.Summary.Blocked++
		}
		if a.Weak {
			plan.Summary.Weak++
		}
		if a.Conflict {
			plan.Summary.Conflict++
		}
		switch a.Kind {
		case ActionCopy:
			plan.Summary.Copy++
		case ActionDelete:
			plan.Summary.Delete++
		default:
			plan.Summary.Skip++
		}
	}
	return plan, nil
}

// CompareAndPlan runs Compare and immediately builds a Plan from its result.
func CompareAndPlan(
	ctx context.Context,
	resolver compare.Resolver,
	left, right compare.Side,
	dir Direction,
	compareOpts compare.Options,
	planOpts PlanOptions,
) (*Plan, *compare.Result, error) {
	res, err := compare.Compare(ctx, resolver, left, right, compareOpts)
	if err != nil {
		return nil, nil, err
	}
	plan, err := BuildPlan(res, dir, planOpts)
	if err != nil {
		return nil, res, err
	}
	return plan, res, nil
}

type sideRole uint8

const (
	noRole sideRole = iota
	sourceRole
	targetRole
)

type sideView struct {
	host  provider.HostID
	root  string
	role  sideRole
	entry *provider.Entry
	hash  *provider.HashResult
}

func buildAction(item compare.Item, opts PlanOptions, left, right sideView) Action {
	left.entry, left.hash = item.Left, item.LeftHash
	right.entry, right.hash = item.Right, item.RightHash
	src, target := left, right
	if left.role != sourceRole {
		src, target = right, left
	}

	rel := item.RelPath
	if rel == "" {
		rel = "."
	}
	a := Action{
		ID:           rel,
		RelPath:      rel,
		Reason:       item.Reason,
		Confidence:   item.Confidence,
		SourceHostID: src.host,
		TargetHostID: target.host,
		SourcePath:   actionPath(src, rel),
		TargetPath:   actionPath(target, rel),
	}
	a.Source = snapshot(src.entry, src.hash)
	a.Target = snapshot(target.entry, target.hash)

	switch {
	case item.Category == compare.TypeMismatch:
		a.Kind = ActionSkip
		a.Blocked = true
		a.BlockReason = "type mismatch between file and directory is not supported"
		a.Conflict = true
		if a.Reason == "" {
			a.Reason = "type mismatch"
		}
		return a
	case item.Category == compare.Identical || item.Category == compare.IdenticalWeak:
		a.Kind = ActionSkip
		if a.Reason == "" {
			if item.Category == compare.IdenticalWeak {
				a.Reason = "already identical (weak comparison)"
			} else {
				a.Reason = "already identical"
			}
		}
		return a
	}

	switch {
	case src.entry != nil && target.entry != nil:
		// Modified / conflict / type-coherent pair. Copy source over target.
		a.Kind = ActionCopy
		a.Conflict = item.Category == compare.Conflict
		a.Weak = isWeak(item, src.hash, target.hash)
		a.Blocked, a.BlockReason = blockFor(a.Conflict, a.Weak, opts)
		if a.Reason == "" {
			if a.Weak {
				a.Reason = "content differs (weak comparison)"
			} else {
				a.Reason = "content differs"
			}
		}
	case src.entry != nil && target.entry == nil:
		a.Kind = ActionCopy
		a.Conflict = item.Category == compare.Conflict
		a.Weak = isWeak(item, src.hash, nil)
		a.Blocked, a.BlockReason = blockFor(a.Conflict, a.Weak, opts)
		if a.Reason == "" {
			a.Reason = "only on source side"
		}
	case src.entry == nil && target.entry != nil:
		a.Conflict = item.Category == compare.Conflict
		a.Weak = isWeak(item, nil, target.hash)
		if opts.DeleteExtras {
			a.Kind = ActionDelete
			a.Blocked, a.BlockReason = blockFor(a.Conflict, a.Weak, opts)
			if a.Reason == "" {
				a.Reason = "extra item on target"
			}
		} else {
			a.Kind = ActionSkip
			if a.Reason == "" {
				a.Reason = "extra item on target; delete disabled"
			}
		}
	default:
		a.Kind = ActionSkip
		a.Blocked = true
		a.BlockReason = "item missing from both sides"
		if a.Reason == "" {
			a.Reason = "missing item"
		}
	}
	return a
}

func actionPath(side sideView, rel string) string {
	if side.entry != nil && side.entry.Path != "" {
		return side.entry.Path
	}
	return joinGenericPath(side.host, side.root, rel)
}

func joinGenericPath(host provider.HostID, root, rel string) string {
	if rel == "" || rel == "." {
		return root
	}
	if host == provider.LocalHostID {
		return filepath.Join(root, filepath.FromSlash(rel))
	}
	if root == "" {
		return rel
	}
	if root == "/" {
		return "/" + strings.TrimPrefix(rel, "/")
	}
	return path.Join(root, rel)
}

func isWeak(item compare.Item, srcHash, targetHash *provider.HashResult) bool {
	if item.Confidence == "" {
		// Unknown confidence with any weak/missing hash degrades to weak.
		if srcHash != nil && !srcHash.Strong() {
			return true
		}
		if targetHash != nil && !targetHash.Strong() {
			return true
		}
		return false
	}
	if item.Confidence != provider.HashConfidenceStrong {
		return true
	}
	return (srcHash != nil && !srcHash.Strong()) || (targetHash != nil && !targetHash.Strong())
}

func blockFor(conflict, weak bool, opts PlanOptions) (bool, string) {
	var reasons []string
	if conflict && !opts.AllowConflicts {
		reasons = append(reasons, "conflict requires explicit allow (AllowConflicts or Force)")
	}
	if weak && !opts.AllowWeak {
		reasons = append(reasons, "weak comparison confidence requires explicit allow (AllowWeak or Force)")
	}
	if len(reasons) == 0 {
		return false, ""
	}
	return true, strings.Join(reasons, "; ")
}

func snapshot(entry *provider.Entry, hash *provider.HashResult) *Snapshot {
	if entry == nil && hash == nil {
		return nil
	}
	return &Snapshot{Entry: cloneEntry(entry), Hash: cloneHash(hash)}
}

func cloneEntry(entry *provider.Entry) *provider.Entry {
	if entry == nil {
		return nil
	}
	c := *entry
	if entry.NativeTags != nil {
		c.NativeTags = append([]provider.NativeTag(nil), entry.NativeTags...)
	}
	return &c
}

func cloneHash(hash *provider.HashResult) *provider.HashResult {
	if hash == nil {
		return nil
	}
	c := *hash
	return &c
}

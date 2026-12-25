package sonarsync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/store"

	"github.com/11ucas/sonar/internal/provider"
)

// applyFunc matches apply.Apply so tests can wrap or observe execution.
type applyFunc func(context.Context, compare.Resolver, *apply.Plan, apply.Options) (*apply.Result, error)

func (m *Manager) applyPlan(ctx context.Context, resolver compare.Resolver, plan *apply.Plan, opts apply.Options) (*apply.Result, error) {
	if m != nil && m.applyOverride != nil {
		return m.applyOverride(ctx, resolver, plan, opts)
	}
	return apply.Apply(ctx, resolver, plan, opts)
}

// applyFile copies one scanned source file to its sync target through the
// shared Apply engine. Sync keeps its own scan/state/scheduling logic; Apply
// provides precondition re-checks, transfer with checksum verification and
// operation_logs auditing.
func (r *runner) applyFile(ctx context.Context, dp provider.FileProvider, task fileTask) (uploadOutcome, error) {
	var out uploadOutcome
	info, err := os.Stat(task.Abs)
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() {
		return out, fmt.Errorf("源文件不是普通文件")
	}
	sourcePath := filepath.Clean(task.Abs)
	sourceEntry := provider.Entry{
		HostID:  provider.LocalHostID,
		Path:    sourcePath,
		Name:    task.Base,
		IsDir:   false,
		Size:    info.Size(),
		Mode:    uint32(info.Mode().Perm()),
		ModTime: info.ModTime(),
	}

	targetPath, err := targetPathFor(dp, r.cfg.TargetPath, task.Rel)
	if err != nil {
		return out, err
	}
	var targetSnap *apply.Snapshot
	if ent, statErr := dp.Stat(ctx, targetPath); statErr == nil {
		e := ent
		if e.Path == "" {
			e.Path = targetPath
		}
		targetSnap = &apply.Snapshot{Entry: &e}
	} else if !isNotExistError(statErr) {
		return out, statErr
	}

	plan := &apply.Plan{
		Direction: apply.LeftToRight,
		Left:      compare.Side{HostID: provider.LocalHostID, Path: r.cfg.SourcePath},
		Right:     compare.Side{HostID: r.cfg.TargetHostID, Path: r.cfg.TargetPath},
		Actions: []apply.Action{{
			ID:           task.Rel,
			Kind:         apply.ActionCopy,
			RelPath:      task.Rel,
			SourceHostID: provider.LocalHostID,
			SourcePath:   sourcePath,
			TargetHostID: r.cfg.TargetHostID,
			TargetPath:   targetPath,
			Source:       &apply.Snapshot{Entry: &sourceEntry},
			Target:       targetSnap,
		}},
	}
	opts := apply.Options{
		Recorder:        r.m.st,
		Concurrency:     1,
		OperationSource: store.OperationSourceSync,
		// Sync is additive and overwrites in place without retaining rollback
		// copies; Match/Ignore already selected this exact file so always copy.
		SkipBackups:        true,
		ForceCopy:          true,
		SkipChecksumVerify: true,
	}

	res, applyErr := r.m.applyPlan(ctx, compare.FromRegistry(r.m.reg), plan, opts)
	if res == nil || len(res.Actions) == 0 {
		if applyErr != nil {
			return out, applyErr
		}
		return out, errors.New("apply: empty result")
	}
	ar := res.Actions[0]
	switch ar.Status {
	case apply.StatusSuccess:
		// Apply re-checks preconditions and verifies the copied bytes against
		// the source digest. The state keeps the snapshot metadata from before
		// Apply, so a source edit that lands right after verification is picked
		// up by the next scan/verify cycle instead of being recorded as synced.
		statCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		ent, statErr := dp.Stat(statCtx, targetPath)
		cancel()
		if statErr != nil {
			return out, fmt.Errorf("同步后无法读取目标文件: %w", statErr)
		}
		out.SourceSize = info.Size()
		out.SourceMtimeNs = info.ModTime().UnixNano()
		out.Target = ent
		return out, nil
	case apply.StatusCanceled:
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, actionError(ar)
	default:
		return out, actionError(ar)
	}
}

func actionError(ar apply.ActionResult) error {
	msg := ar.Error
	if msg == "" {
		msg = ar.Reason
	}
	if msg == "" {
		msg = string(ar.Status)
	}
	switch ar.Status {
	case apply.StatusConflict:
		return fmt.Errorf("同步目标冲突: %s", msg)
	case apply.StatusSkipped:
		return fmt.Errorf("同步已跳过: %s", msg)
	default:
		return errors.New(msg)
	}
}

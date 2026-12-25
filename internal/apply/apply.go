package apply

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
)

// DefaultConcurrency bounds simultaneous copy/delete actions.
const DefaultConcurrency = 4

// DefaultVerifyRetries is the number of extra copy attempts after a planned
// content-hash verification mismatch.
const DefaultVerifyRetries = 1

// Options configures one Apply call.
type Options struct {
	// Recorder persists operation_logs rows. It is required: Apply refuses to
	// run mutating actions without a recorder so partial writes cannot go
	// unrecorded. *store.Store satisfies OperationRecorder.
	Recorder OperationRecorder
	// BackupDir is the local directory where pre-overwrite/pre-delete backups
	// are stored under <BackupDir>/<batchID>/. Defaults to
	// <config.DataDir()>/apply-backups.
	BackupDir string
	// BatchID optionally overrides the generated batch identifier.
	BatchID string
	// Concurrency bounds concurrent copy/delete actions (default 4).
	Concurrency int
	// BandwidthLimitBytesPerSec caps transfer throughput for copies (0 = unlimited).
	BandwidthLimitBytesPerSec int64
	// RetryDelay is the base delay for transfer retries (zero uses manager default).
	RetryDelay time.Duration
	// CacheDir is the transfer staging cache directory.
	CacheDir string
	// VerifyRetries is the number of extra copy attempts after a planned
	// content-hash verification mismatch (default 1 extra attempt).
	VerifyRetries int
	// SkipChecksumVerify disables transfer SHA-256 verification and the
	// plan-level destination hash check. Sync sets this to preserve its legacy
	// write path without extra hash round-trips against remote targets.
	SkipChecksumVerify bool
	// Force overrides Blocked actions globally.
	Force bool
	// AllowWeak allows weak-confidence actions even if Blocked.
	AllowWeak bool
	// AllowConflicts allows conflict actions even if Blocked.
	AllowConflicts bool
	// StopOnError skips remaining unstarted actions after a failure.
	StopOnError bool
	// Timeout bounds the whole Apply batch when positive (in addition to ctx).
	Timeout time.Duration
	// OperationSource overrides operation_logs.source for recorded actions.
	// Empty keeps the default (transfer for copies, fileops for deletes).
	OperationSource string
	// SkipBackups disables local rollback backups before overwriting or
	// deleting targets. Overwrites and deletes then become non-undoable.
	SkipBackups bool
	// ForceCopy disables the idempotency skip for copy actions whose target
	// already matches the source, so the file is always rewritten.
	ForceCopy bool
}

// Engine binds a provider resolver to Apply options.
type Engine struct {
	Resolver compare.Resolver
	Options  Options
}

// NewEngine creates an Apply engine.
func NewEngine(resolver compare.Resolver, opts Options) *Engine {
	return &Engine{Resolver: resolver, Options: opts}
}

// Apply executes plan using the engine's resolver and options.
func (e *Engine) Apply(ctx context.Context, plan *Plan) (*Result, error) {
	if e == nil {
		return nil, fmt.Errorf("%w: nil engine", ErrInvalidPlan)
	}
	return Apply(ctx, e.Resolver, plan, e.Options)
}

type stagedAction struct {
	kind           ActionKind
	sourceProvider provider.FileProvider
	targetProvider provider.FileProvider
	sourceEntry    provider.Entry
	targetEntry    provider.Entry
	sourceHash     provider.HashResult
	targetHash     provider.HashResult
	hasSource      bool
	targetExists   bool
	overwrite      bool
	created        bool
	backup         *BackupInfo
	started        bool
	bytesCopied    int64
}

type batchRun struct {
	ctx         context.Context
	opts        Options
	batchID     string
	resolver    compare.Resolver
	reg         *provider.Registry
	providers   map[provider.HostID]provider.FileProvider
	plan        *Plan
	results     []ActionResult
	stages      []*stagedAction
	starts      []time.Time
	transferMgr *transfer.Manager
	failedFlag  atomic.Bool
}

// Apply runs plan in two phases: (1) re-check every planned precondition and
// create rollback backups for overwrites/deletes, then (2) execute copy/delete
// actions through the provider abstraction. Every copy/delete action outcome
// is recorded in operation_logs under a shared batch_id.
func Apply(ctx context.Context, resolver compare.Resolver, plan *Plan, opts Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if resolver == nil {
		return nil, fmt.Errorf("%w: nil resolver", ErrInvalidPlan)
	}
	if plan == nil {
		return nil, fmt.Errorf("%w: nil plan", ErrInvalidPlan)
	}
	if !plan.Direction.Valid() {
		return nil, fmt.Errorf("%w: invalid direction %q", ErrInvalidPlan, plan.Direction)
	}
	if opts.Recorder == nil {
		return nil, ErrRecorderRequired
	}
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = DefaultConcurrency
	}
	if opts.VerifyRetries <= 0 {
		opts.VerifyRetries = DefaultVerifyRetries
	}
	if strings.TrimSpace(opts.BackupDir) == "" {
		opts.BackupDir = filepath.Join(config.DataDir(), "apply-backups")
	}
	if strings.TrimSpace(opts.CacheDir) == "" {
		opts.CacheDir = filepath.Join(config.DataDir(), "transfers")
	}
	batchID := strings.TrimSpace(opts.BatchID)
	if batchID == "" {
		batchID = newBatchID()
	}

	startedAt := time.Now()
	res := &Result{
		BatchID:   batchID,
		Direction: plan.Direction,
		Actions:   make([]ActionResult, len(plan.Actions)),
		StartedAt: startedAt,
	}
	byHost := make(map[provider.HostID]provider.FileProvider)
	reg := provider.NewRegistry()
	resolveHost := func(id provider.HostID) error {
		if id == "" {
			return nil
		}
		if _, ok := byHost[id]; ok {
			return nil
		}
		p, err := resolver.Resolve(id)
		if err != nil {
			return fmt.Errorf("apply: resolve host %q: %w", id, err)
		}
		if p == nil {
			return fmt.Errorf("apply: host %q resolved to nil provider", id)
		}
		byHost[id] = p
		reg.Register(p)
		return nil
	}
	if err := resolveHost(plan.Left.HostID); err != nil {
		return nil, err
	}
	if err := resolveHost(plan.Right.HostID); err != nil {
		return nil, err
	}
	for _, a := range plan.Actions {
		if a.Kind != ActionCopy && a.Kind != ActionDelete {
			continue
		}
		if err := resolveHost(a.SourceHostID); err != nil {
			return nil, err
		}
		if err := resolveHost(a.TargetHostID); err != nil {
			return nil, err
		}
	}

	run := &batchRun{
		ctx:       ctx,
		opts:      opts,
		batchID:   batchID,
		resolver:  resolver,
		reg:       reg,
		providers: byHost,
		plan:      plan,
		results:   res.Actions,
		stages:    make([]*stagedAction, len(plan.Actions)),
		starts:    make([]time.Time, len(plan.Actions)),
	}

	for i := range plan.Actions {
		run.results[i].Action = plan.Actions[i]
		run.starts[i] = startedAt
		run.stages[i] = &stagedAction{kind: plan.Actions[i].Kind}
	}

	// Resolve canonical provider paths for copy/delete actions (important for
	// PathResolver providers such as S3 and for the absent side of copy/delete).
	for i := range run.results {
		act := &run.results[i].Action
		if act.Kind != ActionCopy && act.Kind != ActionDelete {
			continue
		}
		if err := resolveActionPaths(act, plan, byHost); err != nil {
			run.finish(i, StatusFailed, "", "resolve action path: "+err.Error())
		}
	}

	// Phase 1a: re-check preconditions. Conflicts/inconsistencies are skipped
	// and never overwrite target state.
	seenTargets := make(map[string]int, len(run.results))
	for i := range run.results {
		res := &run.results[i]
		if res.Status != "" {
			continue
		}
		run.validateAction(i, seenTargets)
	}

	// Phase 1b: back up existing targets for every action about to overwrite or
	// delete. A backup failure fails the action before any destructive write.
	if !opts.SkipBackups {
		for i := range run.results {
			res := &run.results[i]
			if res.Status != "" {
				continue
			}
			if ctx.Err() != nil {
				run.finish(i, StatusCanceled, "batch canceled before backup", ctx.Err().Error())
				continue
			}
			st := run.stages[i]
			if st == nil || (st.kind != ActionCopy && st.kind != ActionDelete) {
				continue
			}
			if !st.targetExists {
				continue
			}
			backup, err := createBackup(ctx, opts.BackupDir, batchID, i, res.Action.RelPath,
				st.targetProvider, res.Action.TargetHostID, res.Action.TargetPath, st.targetEntry)
			if err != nil {
				if ctx.Err() != nil {
					run.finish(i, StatusCanceled, "batch canceled during backup", ctx.Err().Error())
				} else {
					run.finish(i, StatusFailed, "", "backup failed: "+err.Error())
				}
				continue
			}
			st.backup = backup
			res.Backup = backup
		}
	}

	// Phase 2: execute staged actions through a worker pool. The transfer
	// manager enforces its own concurrency cap as well.
	var execList []int
	for i := range run.results {
		if run.results[i].Status == "" && run.stages[i] != nil &&
			(run.stages[i].kind == ActionCopy || run.stages[i].kind == ActionDelete) {
			execList = append(execList, i)
		}
	}
	if len(execList) > 0 {
		var copyNeeded bool
		for _, idx := range execList {
			if run.stages[idx].kind == ActionCopy {
				copyNeeded = true
				break
			}
		}
		if copyNeeded {
			run.transferMgr = transfer.NewManager(reg, nil, transfer.Options{
				CacheDir:                  opts.CacheDir,
				MaxConcurrentTasks:        opts.Concurrency,
				MaxSubFileWorkers:         1,
				RetryBaseDelay:            opts.RetryDelay,
				BandwidthLimitBytesPerSec: opts.BandwidthLimitBytesPerSec,
				VerifyChecksum:            !opts.SkipChecksumVerify,
			})
			defer run.transferMgr.Close()
		}

		workers := opts.Concurrency
		if workers > len(execList) {
			workers = len(execList)
		}
		if workers < 1 {
			workers = 1
		}
		jobs := make(chan int, len(execList))
		for _, idx := range execList {
			jobs <- idx
		}
		close(jobs)

		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					if ctx.Err() != nil {
						run.finish(idx, StatusCanceled, "batch canceled before start", ctx.Err().Error())
						continue
					}
					if opts.StopOnError && run.failedFlag.Load() {
						run.finish(idx, StatusSkipped, "skipped after earlier failure", "")
						continue
					}
					run.execute(idx)
				}
			}()
		}
		wg.Wait()
	}

	// Any remaining pending action was never started for some reason.
	for i := range run.results {
		if run.results[i].Status == "" {
			run.finish(i, StatusCanceled, "action not executed", "action not executed")
		}
	}

	completedAt := time.Now()
	res.CompletedAt = completedAt
	res.Duration = completedAt.Sub(startedAt)
	run.fillSummary(res)

	var errs []error
	for i := range res.Actions {
		r := &res.Actions[i]
		if r.Status == StatusFailed {
			label := r.Action.RelPath
			if label == "" {
				label = r.Action.ID
			}
			msg := r.Error
			if msg == "" {
				msg = r.Reason
			}
			errs = append(errs, fmt.Errorf("apply: %s (%s): %s", label, r.Action.Kind, msg))
		}
		if r.LogError != "" {
			label := r.Action.RelPath
			if label == "" {
				label = r.Action.ID
			}
			errs = append(errs, fmt.Errorf("apply: record operation for %s: %s", label, r.LogError))
		}
	}
	if ctx.Err() != nil {
		errs = append([]error{ctx.Err()}, errs...)
	}
	return res, errors.Join(errs...)
}

func (b *batchRun) validateAction(i int, seenTargets map[string]int) {
	res := &b.results[i]
	act := &res.Action
	st := b.stages[i]

	if act.Disabled {
		b.finish(i, StatusSkipped, "disabled", "")
		return
	}
	if act.Kind == ActionSkip {
		reason := act.Reason
		if reason == "" {
			reason = "skip"
		}
		b.finish(i, StatusSkipped, reason, "")
		return
	}
	if act.Kind != ActionCopy && act.Kind != ActionDelete {
		b.finish(i, StatusFailed, "", fmt.Sprintf("unknown action kind %q", act.Kind))
		return
	}
	if act.Blocked && !blockOverride(act, b.opts) {
		reason := "blocked"
		if act.BlockReason != "" {
			reason += ": " + act.BlockReason
		}
		b.finish(i, StatusSkipped, reason, "")
		return
	}
	if act.SourceHostID == "" || act.TargetHostID == "" {
		b.finish(i, StatusFailed, "", "action is missing source or target host")
		return
	}
	if st != nil {
		st.sourceProvider = b.providers[act.SourceHostID]
		st.targetProvider = b.providers[act.TargetHostID]
	}
	if act.Kind == ActionCopy && st.sourceProvider == nil {
		b.finish(i, StatusFailed, "", fmt.Sprintf("source host %q not resolved", act.SourceHostID))
		return
	}
	if st.targetProvider == nil {
		b.finish(i, StatusFailed, "", fmt.Sprintf("target host %q not resolved", act.TargetHostID))
		return
	}
	if act.SourcePath == "" || act.TargetPath == "" {
		b.finish(i, StatusFailed, "", "action is missing source or target path")
		return
	}

	targetKey := providerPathKey(st.targetProvider, act.TargetHostID, act.TargetPath)
	if prev, exists := seenTargets[targetKey]; exists {
		b.finish(i, StatusConflict, fmt.Sprintf("duplicate target path (already planned by action %q)", b.results[prev].Action.ID), "")
		return
	}
	seenTargets[targetKey] = i

	if act.Kind == ActionCopy {
		if st.sourceProvider.HostID() == st.targetProvider.HostID() && sameProviderPath(st.sourceProvider, act.SourcePath, act.TargetPath) {
			b.finish(i, StatusFailed, "", "source and target are the same path")
			return
		}
		b.validateCopy(i)
		return
	}
	b.validateDelete(i)
}

func (b *batchRun) validateCopy(i int) {
	res := &b.results[i]
	act := &res.Action
	st := b.stages[i]
	sp, tp := st.sourceProvider, st.targetProvider

	srcEntry, srcExists, err := statMaybeMissing(b.ctx, sp, act.SourcePath)
	if err != nil {
		b.finish(i, StatusFailed, "", "stat source: "+err.Error())
		return
	}
	if !srcExists {
		b.finish(i, StatusConflict, "source no longer exists", "")
		return
	}
	if srcEntry.IsDir {
		b.finish(i, StatusConflict, "source is a directory; copy unsupported", "")
		return
	}
	if act.Source == nil || act.Source.Entry == nil {
		b.finish(i, StatusConflict, "missing plan-time source precondition", "")
		return
	}
	srcHash, err := hashPath(b.ctx, sp, act.SourcePath, srcEntry)
	if err != nil {
		b.finish(i, StatusFailed, "", "hash source: "+err.Error())
		return
	}
	if reason := preconditionMismatch(act.Source, srcEntry, srcHash); reason != "" {
		b.finish(i, StatusConflict, "source "+reason, "")
		return
	}
	st.sourceEntry = srcEntry
	st.sourceHash = srcHash
	st.hasSource = true

	tgtEntry, tgtExists, err := statMaybeMissing(b.ctx, tp, act.TargetPath)
	if err != nil {
		b.finish(i, StatusFailed, "", "stat target: "+err.Error())
		return
	}
	var tgtHash provider.HashResult
	if tgtExists {
		if tgtEntry.IsDir {
			b.finish(i, StatusConflict, "target is a directory", "")
			return
		}
		tgtHash, err = hashPath(b.ctx, tp, act.TargetPath, tgtEntry)
		if err != nil {
			b.finish(i, StatusFailed, "", "hash target: "+err.Error())
			return
		}
		st.targetEntry = tgtEntry
		st.targetHash = tgtHash
		st.targetExists = true
		// Idempotency: repeated apply of an already-completed copy skips when
		// the current target already matches the current source content.
		if !b.opts.ForceCopy && equivalentEntries(srcEntry, srcHash, tgtEntry, tgtHash) {
			b.finish(i, StatusSkipped, "already applied: target already matches source", "")
			return
		}
	}

	if act.Target == nil || act.Target.Entry == nil {
		if tgtExists {
			b.finish(i, StatusConflict, "target appeared since plan", "")
			return
		}
		st.created = true
		st.overwrite = false
		return
	}
	if !tgtExists {
		b.finish(i, StatusConflict, "target disappeared since plan", "")
		return
	}
	if reason := preconditionMismatch(act.Target, tgtEntry, tgtHash); reason != "" {
		b.finish(i, StatusConflict, "target "+reason, "")
		return
	}
	st.overwrite = true
	st.created = false
}

func (b *batchRun) validateDelete(i int) {
	res := &b.results[i]
	act := &res.Action
	st := b.stages[i]
	sp, tp := st.sourceProvider, st.targetProvider

	// Refuse to delete if the source side now has the item (precondition drift).
	if sp != nil && act.SourcePath != "" {
		_, srcExists, err := statMaybeMissing(b.ctx, sp, act.SourcePath)
		if err != nil {
			b.finish(i, StatusFailed, "", "stat source side: "+err.Error())
			return
		}
		if srcExists {
			b.finish(i, StatusConflict, "source side now exists; refusing to delete target", "")
			return
		}
	}

	tgtEntry, tgtExists, err := statMaybeMissing(b.ctx, tp, act.TargetPath)
	if err != nil {
		b.finish(i, StatusFailed, "", "stat target: "+err.Error())
		return
	}
	if !tgtExists {
		b.finish(i, StatusSkipped, "already applied: target already absent", "")
		return
	}
	if tgtEntry.IsDir {
		b.finish(i, StatusConflict, "refusing to delete a directory", "")
		return
	}
	if act.Target == nil || act.Target.Entry == nil {
		b.finish(i, StatusConflict, "missing plan-time target precondition", "")
		return
	}
	tgtHash, err := hashPath(b.ctx, tp, act.TargetPath, tgtEntry)
	if err != nil {
		b.finish(i, StatusFailed, "", "hash target: "+err.Error())
		return
	}
	if reason := preconditionMismatch(act.Target, tgtEntry, tgtHash); reason != "" {
		b.finish(i, StatusConflict, "target "+reason, "")
		return
	}
	st.targetEntry = tgtEntry
	st.targetHash = tgtHash
	st.targetExists = true
}

func (b *batchRun) execute(i int) {
	res := &b.results[i]
	st := b.stages[i]
	b.starts[i] = time.Now()
	st.started = true
	switch st.kind {
	case ActionCopy:
		status, reason, errMsg, attempts, verified, bytes := b.runCopy(i)
		res.Attempts = attempts
		res.ChecksumVerified = verified
		st.bytesCopied = bytes
		b.finish(i, status, reason, errMsg)
	case ActionDelete:
		err := st.targetProvider.DeletePermanent(b.ctx, res.Action.TargetPath)
		res.Attempts = 1
		switch {
		case err != nil && (b.ctx.Err() != nil || errors.Is(err, context.Canceled)):
			b.finish(i, StatusCanceled, "delete canceled", err.Error())
		case err != nil:
			b.finish(i, StatusFailed, "", "delete failed: "+err.Error())
		default:
			b.finish(i, StatusSuccess, "", "")
		}
	default:
		b.finish(i, StatusFailed, "", "action is not executable")
	}
}

func (b *batchRun) runCopy(i int) (status ActionStatus, reason, errMsg string, attempts int, verified bool, bytes int64) {
	maxAttempts := 1 + b.opts.VerifyRetries
	var lastVerifyErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attempts = attempt
		if b.ctx.Err() != nil {
			return StatusCanceled, "copy canceled", b.ctx.Err().Error(), attempts, false, 0
		}
		view, err := b.copyOnce(i)
		if err != nil {
			if b.ctx.Err() != nil {
				return StatusCanceled, "copy canceled", b.ctx.Err().Error(), attempts, false, 0
			}
			return StatusFailed, "", "enqueue transfer: " + err.Error(), attempts, false, 0
		}
		switch view.Status {
		case transfer.StatusCompleted:
			if !view.ChecksumVerified && !b.opts.SkipChecksumVerify {
				return StatusFailed, "", "copy completed without checksum verification", attempts, false, view.TransferredBytes
			}
			okVerify, err := b.verifyDestination(i)
			if okVerify {
				return StatusSuccess, "", "", attempts, true, view.TransferredBytes
			}
			lastVerifyErr = err
			if attempt == maxAttempts {
				return StatusFailed, "", fmt.Sprintf("content hash verification failed after %d attempt(s): %v", attempts, lastVerifyErr), attempts, false, view.TransferredBytes
			}
			continue
		case transfer.StatusCanceled:
			if b.ctx.Err() != nil {
				return StatusCanceled, "copy canceled", b.ctx.Err().Error(), attempts, false, view.TransferredBytes
			}
			return StatusCanceled, "copy canceled", view.ErrorMsg, attempts, false, view.TransferredBytes
		case transfer.StatusPaused:
			return StatusCanceled, "copy canceled", "transfer paused unexpectedly", attempts, false, view.TransferredBytes
		case transfer.StatusFailed:
			if b.ctx.Err() != nil {
				return StatusCanceled, "copy canceled", b.ctx.Err().Error(), attempts, false, view.TransferredBytes
			}
			msg := view.ErrorMsg
			if msg == "" {
				msg = "transfer failed"
			}
			return StatusFailed, "", "copy failed: " + msg, attempts, false, view.TransferredBytes
		default:
			return StatusFailed, "", fmt.Sprintf("unexpected transfer status %q", view.Status), attempts, false, view.TransferredBytes
		}
	}
	return StatusFailed, "", fmt.Sprintf("content hash verification failed: %v", lastVerifyErr), attempts, false, 0
}

func (b *batchRun) copyOnce(i int) (transfer.TaskView, error) {
	act := &b.results[i].Action
	st := b.stages[i]
	tp := st.targetProvider
	destDir := parentDirForProvider(tp, act.TargetPath)
	destBase := baseNameForProvider(tp, act.TargetPath)
	done := make(chan transfer.TaskView, 1)
	req := transfer.EnqueueRequest{
		SourceHostID:      act.SourceHostID,
		DestHostID:        act.TargetHostID,
		SourcePaths:       []string{act.SourcePath},
		DestDir:           destDir,
		ConflictPolicy:    transfer.ConflictOverwrite,
		DisplayName:       "apply: " + act.RelPath,
		RootNameOverrides: map[string]string{act.SourcePath: destBase},
		OnComplete: func(v transfer.TaskView) {
			select {
			case done <- v:
			default:
			}
		},
	}
	tv, err := b.transferMgr.Enqueue(req)
	if err != nil {
		return transfer.TaskView{}, err
	}
	var view transfer.TaskView
	select {
	case view = <-done:
	case <-b.ctx.Done():
		_ = b.transferMgr.Cancel(tv.ID)
		view = <-done
	}
	b.cleanupTransferTask(view.ID, view.Status)
	return view, nil
}

func (b *batchRun) cleanupTransferTask(id string, status transfer.Status) {
	if b.transferMgr == nil || id == "" {
		return
	}
	if status == transfer.StatusFailed || status == transfer.StatusPaused {
		_ = b.transferMgr.Cancel(id)
	}
	_ = b.transferMgr.DeleteRecord(id)
}

func (b *batchRun) verifyDestination(i int) (bool, error) {
	if b.opts.SkipChecksumVerify {
		return true, nil
	}
	act := &b.results[i].Action
	st := b.stages[i]
	expected := st.sourceHash
	if !expected.Strong() && act.Source != nil && act.Source.Hash != nil && act.Source.Hash.Strong() {
		expected = *act.Source.Hash
	}
	if !expected.Strong() {
		// Transfer manager already verified source/destination SHA-256.
		return true, nil
	}
	dstHash, err := provider.HashFile(b.ctx, st.targetProvider, act.TargetPath)
	if err != nil {
		return false, fmt.Errorf("hash destination: %w", err)
	}
	if !dstHash.Strong() {
		// Provider lacks strong hashing; rely on transfer's SHA-256 check.
		return true, nil
	}
	cmp := provider.CompareHashResults(expected, dstHash)
	if cmp.Confidence != provider.HashConfidenceStrong || !cmp.Equal {
		return false, fmt.Errorf("destination digest %s does not match planned source digest %s",
			shortDigest(dstHash.Digest), shortDigest(expected.Digest))
	}
	return true, nil
}

func (b *batchRun) finish(i int, status ActionStatus, reason, errMsg string) {
	res := &b.results[i]
	if res.Status != "" {
		return
	}
	res.Status = status
	res.Reason = reason
	res.Error = errMsg
	if res.Duration == 0 {
		if !b.starts[i].IsZero() {
			res.Duration = time.Since(b.starts[i])
			if res.Duration < 0 {
				res.Duration = 0
			}
		}
	}
	st := b.stages[i]
	kind := res.Action.Kind
	if kind == ActionCopy || kind == ActionDelete {
		undoable := true
		if b.opts.SkipBackups {
			// Without a backup an overwrite or delete cannot be reversed.
			if kind == ActionDelete || (kind == ActionCopy && res.Action.Target != nil && res.Action.Target.Entry != nil) {
				undoable = false
			}
		}
		if status == StatusSuccess {
			res.Undoable = undoable
		} else if (status == StatusFailed || status == StatusCanceled) && st != nil && st.started {
			res.Undoable = undoable
		}
		if res.Undoable {
			res.UndoState = "available"
		} else {
			res.UndoState = "unreversible"
		}
	} else {
		res.Undoable = false
		res.UndoState = "unreversible"
	}
	if status == StatusFailed {
		b.failedFlag.Store(true)
	}
	b.logAction(i)
}

func (b *batchRun) fillSummary(res *Result) {
	var s ResultSummary
	s.Total = len(res.Actions)
	for i := range res.Actions {
		r := &res.Actions[i]
		switch r.Status {
		case StatusSuccess:
			s.Success++
		case StatusSkipped:
			s.Skipped++
		case StatusConflict:
			s.Conflict++
		case StatusFailed:
			s.Failed++
		case StatusCanceled:
			s.Canceled++
		}
		if r.OperationID > 0 {
			s.Logged++
		}
		if r.Undoable {
			s.Undoable++
		}
		if st := b.stages[i]; st != nil {
			s.BytesCopied += st.bytesCopied
		}
	}
	res.Summary = s
	switch {
	case b.ctx.Err() != nil || s.Canceled > 0:
		res.Status = BatchCanceled
	case s.Failed > 0 && (s.Success > 0 || s.Skipped > 0 || s.Conflict > 0):
		res.Status = BatchPartial
	case s.Failed > 0:
		res.Status = BatchFailed
	default:
		res.Status = BatchCompleted
	}
}

func (b *batchRun) logAction(i int) {
	res := &b.results[i]
	act := &res.Action
	if act.Kind != ActionCopy && act.Kind != ActionDelete {
		return
	}
	st := b.stages[i]
	plannedOverwrite := act.Kind == ActionCopy && act.Target != nil && act.Target.Entry != nil
	kind := string(act.Kind)
	if act.Kind == ActionCopy && plannedOverwrite {
		kind = "overwrite"
	}

	meta := OperationMeta{
		BatchID:          b.batchID,
		ActionID:         act.ID,
		RelPath:          act.RelPath,
		Kind:             kind,
		Status:           string(res.Status),
		Overwrite:        plannedOverwrite,
		Created:          act.Kind == ActionCopy && !plannedOverwrite,
		SourceHostID:     string(act.SourceHostID),
		SourcePath:       act.SourcePath,
		TargetHostID:     string(act.TargetHostID),
		TargetPath:       act.TargetPath,
		ChecksumVerified: res.ChecksumVerified,
		Attempts:         res.Attempts,
		Partial:          (res.Status == StatusFailed || res.Status == StatusCanceled) && st != nil && st.started,
	}
	if act.Source != nil {
		if act.Source.Entry != nil {
			meta.SourceSize = act.Source.Entry.Size
			meta.SourceModTime = act.Source.Entry.ModTime
		}
		meta.SourceHash = cloneHash(act.Source.Hash)
	}
	if act.Target != nil {
		if act.Target.Entry != nil {
			meta.TargetSize = act.Target.Entry.Size
			meta.TargetModTime = act.Target.Entry.ModTime
		}
		meta.TargetHash = cloneHash(act.Target.Hash)
	}
	if st != nil {
		if st.hasSource {
			meta.SourceSize = st.sourceEntry.Size
			meta.SourceModTime = st.sourceEntry.ModTime
			h := st.sourceHash
			meta.SourceHash = &h
		}
		if st.targetExists {
			meta.TargetSize = st.targetEntry.Size
			meta.TargetModTime = st.targetEntry.ModTime
			h := st.targetHash
			meta.TargetHash = &h
		}
	}
	if res.Backup != nil {
		meta.BackupPath = res.Backup.BackupPath
		meta.BackupSHA256 = res.Backup.SHA256
		meta.BackupSize = res.Backup.Size
		meta.BackupModTime = res.Backup.ModTime
	}
	meta.Reason = res.Reason
	if res.Error != "" {
		meta.Reason = res.Error
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		res.LogError = err.Error()
		return
	}

	source := store.OperationSourceFileops
	if act.Kind == ActionCopy {
		source = store.OperationSourceTransfer
	}
	if override := strings.TrimSpace(b.opts.OperationSource); override != "" {
		source = override
	}
	risk := "L1"
	if kind == "overwrite" || kind == "delete" {
		risk = "L2"
	}
	params := ""
	if act.Kind == ActionCopy {
		params = fmt.Sprintf("%s %s:%s -> %s:%s", kind, act.SourceHostID, act.SourcePath, act.TargetHostID, act.TargetPath)
	} else {
		params = fmt.Sprintf("delete %s:%s", act.TargetHostID, act.TargetPath)
	}
	reason := res.Reason
	if res.Error != "" {
		reason = res.Error
	}
	rec := store.OperationRecord{
		Timestamp:     time.Now(),
		Source:        source,
		HostID:        string(act.TargetHostID),
		Path:          act.TargetPath,
		Action:        kind,
		ParamsSummary: params,
		Result:        string(res.Status),
		Reason:        reason,
		RiskLevel:     risk,
		ClientName:    "apply",
		DurationMs:    res.Duration.Milliseconds(),
		BatchID:       b.batchID,
		Undoable:      res.Undoable,
		UndoState:     res.UndoState,
		MetaJSON:      string(metaJSON),
	}
	baseCtx := context.Background()
	if b.ctx != nil {
		baseCtx = context.WithoutCancel(b.ctx)
	}
	logCtx, cancel := context.WithTimeout(baseCtx, 5*time.Second)
	defer cancel()
	id, err := b.opts.Recorder.InsertOperation(logCtx, rec)
	if err != nil {
		res.LogError = err.Error()
		return
	}
	res.OperationID = id
}

func resolveActionPaths(act *Action, plan *Plan, providers map[provider.HostID]provider.FileProvider) error {
	srcHost, srcRoot, tgtHost, tgtRoot := plan.Left.HostID, plan.Left.Path, plan.Right.HostID, plan.Right.Path
	if plan.Direction == RightToLeft {
		srcHost, srcRoot, tgtHost, tgtRoot = plan.Right.HostID, plan.Right.Path, plan.Left.HostID, plan.Left.Path
	}
	resolve := func(host provider.HostID, rootHost provider.HostID, root string, rel string, snap *Snapshot, current *string) error {
		if snap != nil && snap.Entry != nil && snap.Entry.Path != "" {
			*current = snap.Entry.Path
			return nil
		}
		if host == "" || host != rootHost {
			return nil
		}
		p := providers[host]
		if p == nil {
			return nil
		}
		joined, err := joinRelPath(p, root, rel, false)
		if err != nil {
			return err
		}
		*current = joined
		return nil
	}
	if err := resolve(act.SourceHostID, srcHost, srcRoot, act.RelPath, act.Source, &act.SourcePath); err != nil {
		return err
	}
	return resolve(act.TargetHostID, tgtHost, tgtRoot, act.RelPath, act.Target, &act.TargetPath)
}

func joinRelPath(p provider.FileProvider, root, rel string, isDir bool) (string, error) {
	rel = strings.Trim(strings.ReplaceAll(rel, "\\", "/"), "/")
	if rel == "" || rel == "." {
		return root, nil
	}
	parts := strings.Split(rel, "/")
	cur := root
	pr, hasPR := p.(provider.PathResolver)
	for i, part := range parts {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", fmt.Errorf("path escapes root: %q", rel)
		}
		partIsDir := i < len(parts)-1 || isDir
		if hasPR {
			next, err := pr.JoinChild(cur, part, partIsDir)
			if err != nil {
				return "", err
			}
			cur = next
			continue
		}
		if p != nil && p.HostID() == provider.LocalHostID {
			cur = filepath.Join(cur, part)
			continue
		}
		if cur == "/" || cur == "" {
			cur = "/" + part
		} else {
			cur = path.Join(cur, part)
		}
	}
	return cur, nil
}

func createBackup(ctx context.Context, backupDir, batchID string, seq int, rel string,
	p provider.FileProvider, hostID provider.HostID, originalPath string, entry provider.Entry) (*BackupInfo, error) {
	if p == nil {
		return nil, errors.New("nil target provider")
	}
	dir := filepath.Join(backupDir, batchID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := backupFileName(seq, rel)
	backupPath := filepath.Join(dir, name)
	f, err := os.OpenFile(backupPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(backupPath)
		}
	}()
	rc, _, err := p.OpenRead(ctx, originalPath, provider.ReadRange{})
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	n, copyErr := copyWithContext(ctx, f, rc, h)
	closeErr := rc.Close()
	if copyErr != nil {
		return nil, copyErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	cleanup = false
	return &BackupInfo{
		HostID:       hostID,
		OriginalPath: originalPath,
		BackupPath:   backupPath,
		Size:         n,
		ModTime:      entry.ModTime,
		SHA256:       hex.EncodeToString(h.Sum(nil)),
	}, nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader, h hash.Hash) (int64, error) {
	buf := make([]byte, 128*1024)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := h.Write(buf[:n]); werr != nil {
				return total, werr
			}
			nw, werr := dst.Write(buf[:n])
			if nw > 0 {
				total += int64(nw)
			}
			if werr != nil {
				return total, werr
			}
			if nw != n {
				return total, io.ErrShortWrite
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return total, nil
			}
			return total, rerr
		}
	}
}

func backupFileName(seq int, rel string) string {
	base := path.Base(strings.ReplaceAll(rel, "\\", "/"))
	var b strings.Builder
	for _, r := range base {
		switch {
		case r == '/' || r == '\\' || r == 0 || r < 32:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	name := b.String()
	if name == "" || name == "." || name == ".." {
		name = "item"
	}
	if len(name) > 120 {
		name = name[:120]
	}
	return fmt.Sprintf("%04d-%s.bak", seq+1, name)
}

func statMaybeMissing(ctx context.Context, p provider.FileProvider, path string) (provider.Entry, bool, error) {
	if p == nil {
		return provider.Entry{}, false, errors.New("nil provider")
	}
	entry, err := p.Stat(ctx, path)
	if err != nil {
		if isNotExist(err) {
			return provider.Entry{}, false, nil
		}
		return provider.Entry{}, false, err
	}
	return entry, true, nil
}

func isNotExist(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) || os.IsNotExist(err) {
		return true
	}
	// Remote providers (daemon/SSH/S3) surface missing paths as transport
	// errors carrying the remote OS message rather than wrapping os.ErrNotExist.
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "not exist") || strings.Contains(s, "no such file") || strings.Contains(s, "not found") ||
		strings.Contains(s, "cannot find the file") || strings.Contains(s, "cannot find the path") || strings.Contains(s, "system cannot find")
}

func hashPath(ctx context.Context, p provider.FileProvider, path string, entry provider.Entry) (provider.HashResult, error) {
	if entry.IsDir {
		return provider.WeakHash(entry, "directory has no content hash"), nil
	}
	return provider.HashFile(ctx, p, path)
}

func preconditionMismatch(snap *Snapshot, cur provider.Entry, curHash provider.HashResult) string {
	if snap == nil || snap.Entry == nil {
		return "missing plan-time precondition"
	}
	p := snap.Entry
	if p.IsDir != cur.IsDir {
		return "entry type changed"
	}
	if p.Size != cur.Size {
		return fmt.Sprintf("size changed from %d to %d", p.Size, cur.Size)
	}
	if !p.ModTime.IsZero() && !cur.ModTime.IsZero() && !p.ModTime.Equal(cur.ModTime) {
		return fmt.Sprintf("mtime changed from %s to %s", p.ModTime, cur.ModTime)
	}
	if snap.Hash != nil && snap.Hash.Strong() && curHash.Strong() {
		cmp := provider.CompareHashResults(*snap.Hash, curHash)
		if cmp.Confidence != provider.HashConfidenceStrong || !cmp.Equal {
			return fmt.Sprintf("content hash changed (%s -> %s)", shortDigest(snap.Hash.Digest), shortDigest(curHash.Digest))
		}
	}
	return ""
}

func equivalentEntries(srcEntry provider.Entry, srcHash provider.HashResult, tgtEntry provider.Entry, tgtHash provider.HashResult) bool {
	if srcEntry.IsDir || tgtEntry.IsDir {
		return false
	}
	if srcHash.Strong() && tgtHash.Strong() {
		cmp := provider.CompareHashResults(srcHash, tgtHash)
		return cmp.Confidence == provider.HashConfidenceStrong && cmp.Equal
	}
	return srcEntry.Size == tgtEntry.Size && srcEntry.ModTime.Unix() == tgtEntry.ModTime.Unix()
}

func blockOverride(act *Action, opts Options) bool {
	if act.Force || opts.Force {
		return true
	}
	if act.Conflict && opts.AllowConflicts {
		return true
	}
	if act.Weak && opts.AllowWeak {
		return true
	}
	return false
}

func providerPathKey(p provider.FileProvider, host provider.HostID, raw string) string {
	clean := raw
	if p != nil && p.HostID() == provider.LocalHostID {
		clean = filepath.Clean(raw)
	} else {
		clean = path.Clean(strings.ReplaceAll(raw, "\\", "/"))
	}
	return string(host) + "\x00" + clean
}

func sameProviderPath(p provider.FileProvider, a, b string) bool {
	if p != nil && p.HostID() == provider.LocalHostID {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return path.Clean(strings.ReplaceAll(a, "\\", "/")) == path.Clean(strings.ReplaceAll(b, "\\", "/"))
}

func parentDirForProvider(p provider.FileProvider, rawPath string) string {
	if p != nil && p.HostID() == provider.LocalHostID {
		return filepath.Dir(rawPath)
	}
	if providerIsWindows(p) || strings.Contains(rawPath, "\\") {
		trimmed := strings.TrimRight(rawPath, "\\/")
		idx := strings.LastIndexAny(trimmed, "\\/")
		if idx <= 0 {
			return trimmed
		}
		parent := trimmed[:idx]
		if len(parent) == 2 && parent[1] == ':' {
			parent += "\\"
		}
		return parent
	}
	return path.Dir(strings.TrimSuffix(rawPath, "/"))
}

func baseNameForProvider(p provider.FileProvider, rawPath string) string {
	if pr, ok := p.(provider.PathResolver); ok && pr != nil {
		return pr.BaseName(rawPath)
	}
	if p != nil && p.HostID() == provider.LocalHostID {
		return filepath.Base(rawPath)
	}
	if providerIsWindows(p) || strings.Contains(rawPath, "\\") {
		trimmed := strings.TrimRight(rawPath, "\\/")
		if trimmed == "" {
			return ""
		}
		idx := strings.LastIndexAny(trimmed, "\\/")
		if idx >= 0 {
			return trimmed[idx+1:]
		}
		return trimmed
	}
	return path.Base(strings.TrimSuffix(rawPath, "/"))
}

func providerIsWindows(p provider.FileProvider) bool {
	if p == nil {
		return false
	}
	if hp, ok := p.(provider.HostFavoritesProvider); ok {
		return strings.EqualFold(hp.HostOS(), "windows")
	}
	return false
}

func shortDigest(d string) string {
	if len(d) > 12 {
		return d[:12]
	}
	return d
}

func newBatchID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "apply-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("apply-%d", time.Now().UnixNano())
}

package oplog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

const (
	ActionTransfer = "transfer"
	ActionRollback = "rollback"

	StateAvailable      = "available"
	StateUndone         = "undone"
	StateUnreversible   = "unreversible"
	StateRollbackFailed = "rollback_failed"

	ResultSuccess = "success"
	ResultFailed  = "failed"
	ResultSkipped = "skipped"

	RollbackStatusUndone        = "undone"
	RollbackStatusPartial       = "partial"
	RollbackStatusFailed        = "failed"
	RollbackStatusUnreversible  = "unreversible"
	RollbackStatusAlreadyUndone = "already_undone"
)

// DefaultRetention is the default retention window for operation logs/backups.
const DefaultRetention = 30 * 24 * time.Hour

var (
	ErrOperationNotFound  = errors.New("oplog: operation not found")
	ErrNotUndoable        = errors.New("oplog: operation is not undoable")
	ErrAlreadyUndone      = errors.New("oplog: operation already undone")
	ErrRollbackIncomplete = errors.New("oplog: rollback incomplete")
	ErrNoBackup           = errors.New("oplog: rollback backup missing")
)

// Options configures the durable operation log/rollback Service.
type Options struct {
	Store     *store.Store
	Registry  *provider.Registry
	BackupDir string
	Retention time.Duration
}

// Service records durable operation metadata/backups and executes rollbacks
// against operation_logs rows. It is safe for concurrent use.
type Service struct {
	store     *store.Store
	reg       *provider.Registry
	backupDir string
	retention time.Duration
	local     *local.Provider
}

// New creates a rollback service. A zero Retention uses DefaultRetention.
func New(opts Options) *Service {
	backupDir := strings.TrimSpace(opts.BackupDir)
	if backupDir == "" {
		backupDir = filepath.Join(os.TempDir(), "sonar-oplog-backups")
	}
	retention := opts.Retention
	if retention == 0 {
		retention = DefaultRetention
	}
	return &Service{
		store:     opts.Store,
		reg:       opts.Registry,
		backupDir: filepath.Clean(backupDir),
		retention: retention,
		local:     local.New(nil),
	}
}

// BackupDir returns the directory holding rollback snapshots.
func (s *Service) BackupDir() string {
	if s == nil {
		return ""
	}
	return s.backupDir
}

// List exposes store.ListOperations through the service.
func (s *Service) List(ctx context.Context, filter store.OperationFilter) ([]store.OperationRecord, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	return s.store.ListOperations(ctx, filter)
}

// Count returns how many operation records match filter, ignoring pagination.
func (s *Service) Count(ctx context.Context, filter store.OperationFilter) (int, error) {
	if s == nil || s.store == nil {
		return 0, nil
	}
	return s.store.CountOperations(ctx, filter)
}

// Get returns one operation record by ID.
func (s *Service) Get(ctx context.Context, id int64) (store.OperationRecord, bool, error) {
	if s == nil || s.store == nil {
		return store.OperationRecord{}, false, nil
	}
	return s.store.GetOperation(ctx, id)
}

// ByBatch returns the records of a batch in execution order.
func (s *Service) ByBatch(ctx context.Context, batchID string) ([]store.OperationRecord, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	return s.store.ListOperationsByBatch(ctx, batchID)
}

// RemainingItem describes a rollback target that was not undone.
type RemainingItem struct {
	OperationID int64  `json:"operation_id,omitempty"`
	Path        string `json:"path,omitempty"`
	Action      string `json:"action,omitempty"`
	Reason      string `json:"reason,omitempty"`
	State       string `json:"state,omitempty"`
}

// ItemResult is the outcome for one operation record during rollback.
type ItemResult struct {
	OperationID   int64  `json:"operation_id"`
	BatchID       string `json:"batch_id,omitempty"`
	Action        string `json:"action,omitempty"`
	HostID        string `json:"host_id,omitempty"`
	Path          string `json:"path,omitempty"`
	Status        string `json:"status"`
	UndoState     string `json:"undo_state,omitempty"`
	Error         string `json:"error,omitempty"`
	RollbackLogID int64  `json:"rollback_log_id,omitempty"`
}

// RollbackResult is the detailed outcome of an operation or batch rollback.
type RollbackResult struct {
	OperationID int64           `json:"operation_id,omitempty"`
	BatchID     string          `json:"batch_id,omitempty"`
	Status      string          `json:"status"`
	Total       int             `json:"total"`
	Undone      int             `json:"undone"`
	Failed      int             `json:"failed"`
	Remaining   []RemainingItem `json:"remaining,omitempty"`
	Items       []ItemResult    `json:"items,omitempty"`
}

// RollbackOperation rolls back one operation record by ID.
func (s *Service) RollbackOperation(ctx context.Context, id int64) (RollbackResult, error) {
	res := RollbackResult{OperationID: id, Total: 1}
	if s == nil || s.store == nil {
		return res, errors.New("oplog: store unavailable")
	}
	rec, ok, err := s.store.GetOperation(ctx, id)
	if err != nil {
		return res, err
	}
	if !ok {
		return res, ErrOperationNotFound
	}
	rbBatch := newRandomID("rollback")
	item, remaining, rerr := s.rollbackRecord(ctx, rec, rbBatch)
	res.Items = []ItemResult{item}
	res.Remaining = remaining
	switch item.Status {
	case RollbackStatusUndone:
		res.Undone = 1
	case RollbackStatusPartial:
		res.Failed = 1
	case RollbackStatusFailed:
		res.Failed = 1
	}
	res.Status = item.Status
	return res, rerr
}

// RollbackBatch rolls back all operations in a batch in reverse execution
// order. Items that cannot be undone are reported explicitly in Remaining.
func (s *Service) RollbackBatch(ctx context.Context, batchID string) (RollbackResult, error) {
	batchID = strings.TrimSpace(batchID)
	res := RollbackResult{BatchID: batchID}
	if s == nil || s.store == nil {
		return res, errors.New("oplog: store unavailable")
	}
	if batchID == "" {
		return res, ErrOperationNotFound
	}
	recs, err := s.store.ListOperationsByBatch(ctx, batchID)
	if err != nil {
		return res, err
	}
	var targets []store.OperationRecord
	for _, rec := range recs {
		if rec.Action == ActionRollback {
			continue
		}
		targets = append(targets, rec)
	}
	if len(targets) == 0 {
		return res, ErrOperationNotFound
	}
	res.Total = len(targets)
	rbBatch := newRandomID("rollback")
	var newlyUndone, alreadyUndone, failed, unreversible int
	for i := len(targets) - 1; i >= 0; i-- {
		rec := targets[i]
		item, remaining, _ := s.rollbackRecord(ctx, rec, rbBatch)
		res.Items = append(res.Items, item)
		res.Remaining = append(res.Remaining, remaining...)
		switch item.Status {
		case RollbackStatusUndone:
			newlyUndone++
			res.Undone++
		case RollbackStatusAlreadyUndone:
			alreadyUndone++
			res.Undone++
		case RollbackStatusPartial:
			failed++
			res.Failed++
		case RollbackStatusFailed:
			failed++
			res.Failed++
		case RollbackStatusUnreversible:
			unreversible++
		}
	}
	if len(res.Remaining) == 0 {
		if newlyUndone > 0 || failed == 0 && unreversible == 0 {
			res.Status = RollbackStatusUndone
			if newlyUndone == 0 && alreadyUndone > 0 {
				res.Status = RollbackStatusAlreadyUndone
				return res, ErrAlreadyUndone
			}
			return res, nil
		}
	}
	if newlyUndone > 0 || alreadyUndone > 0 {
		if hasPartial(res.Items) || failed > 0 || unreversible > 0 {
			res.Status = RollbackStatusPartial
		} else {
			res.Status = RollbackStatusUndone
		}
	} else if hasPartial(res.Items) {
		res.Status = RollbackStatusPartial
	} else if unreversible == len(targets) || allRemainingUnreversible(res.Remaining) {
		res.Status = RollbackStatusUnreversible
	} else {
		res.Status = RollbackStatusFailed
	}
	if res.Status == RollbackStatusUnreversible {
		return res, ErrNotUndoable
	}
	return res, fmt.Errorf("%w: %d item(s) remaining", ErrRollbackIncomplete, len(res.Remaining))
}

func hasPartial(items []ItemResult) bool {
	for _, it := range items {
		if it.Status == RollbackStatusPartial {
			return true
		}
	}
	return false
}

func allRemainingUnreversible(rem []RemainingItem) bool {
	if len(rem) == 0 {
		return false
	}
	for _, r := range rem {
		if r.State != StateUnreversible {
			return false
		}
	}
	return true
}

// rollbackRecord attempts to undo one record and writes the rollback audit row.
func (s *Service) rollbackRecord(ctx context.Context, rec store.OperationRecord, rollbackBatchID string) (ItemResult, []RemainingItem, error) {
	res := ItemResult{
		OperationID: rec.ID,
		BatchID:     rec.BatchID,
		Action:      rec.Action,
		HostID:      rec.HostID,
		Path:        rec.Path,
		UndoState:   rec.UndoState,
	}
	if rec.Action == ActionRollback {
		reason := "rollback records cannot be rolled back"
		res.Status = RollbackStatusUnreversible
		res.Error = reason
		res.RollbackLogID = s.logRollback(ctx, rec, rollbackBatchID, ResultSkipped, reason, nil)
		return res, []RemainingItem{{OperationID: rec.ID, Path: rec.Path, Action: rec.Action, Reason: reason, State: StateUnreversible}}, ErrNotUndoable
	}
	if rec.UndoState == StateUndone {
		res.Status = RollbackStatusAlreadyUndone
		res.UndoState = StateUndone
		return res, nil, ErrAlreadyUndone
	}
	if !rec.Undoable || rec.UndoState == StateUnreversible {
		reason := strings.TrimSpace(rec.Reason)
		if reason == "" {
			reason = "operation is marked non-undoable"
		}
		res.Status = RollbackStatusUnreversible
		res.Error = reason
		res.UndoState = StateUnreversible
		res.RollbackLogID = s.logRollback(ctx, rec, rollbackBatchID, ResultSkipped, reason, nil)
		return res, []RemainingItem{{OperationID: rec.ID, Path: rec.Path, Action: rec.Action, Reason: reason, State: StateUnreversible}}, ErrNotUndoable
	}
	remaining, partial, err := s.execRollback(ctx, rec)
	if err == nil {
		_, _ = s.store.SetOperationUndoState(ctx, rec.ID, StateUndone)
		meta := parseRecordMeta(rec.MetaJSON)
		if rec.Action != ActionTransfer && meta.BackupPath != "" {
			s.removeBackup(meta.BackupPath)
		}
		res.Status = RollbackStatusUndone
		res.UndoState = StateUndone
		res.RollbackLogID = s.logRollback(ctx, rec, rollbackBatchID, ResultSuccess, "", nil)
		return res, nil, nil
	}
	_, _ = s.store.SetOperationUndoState(ctx, rec.ID, StateRollbackFailed)
	if len(remaining) == 0 {
		remaining = []RemainingItem{{
			OperationID: rec.ID,
			Path:        rec.Path,
			Action:      rec.Action,
			Reason:      err.Error(),
			State:       StateRollbackFailed,
		}}
	}
	res.UndoState = StateRollbackFailed
	res.Error = err.Error()
	res.RollbackLogID = s.logRollback(ctx, rec, rollbackBatchID, ResultFailed, err.Error(), remaining)
	if partial {
		res.Status = RollbackStatusPartial
	} else {
		res.Status = RollbackStatusFailed
	}
	return res, remaining, err
}

func (s *Service) logRollback(ctx context.Context, orig store.OperationRecord, rollbackBatchID, result, reason string, remaining []RemainingItem) int64 {
	if s == nil || s.store == nil {
		return 0
	}
	meta := map[string]any{
		"rollback_of":     orig.ID,
		"original_action": orig.Action,
		"status":          result,
	}
	if len(remaining) > 0 {
		meta["remaining"] = remaining
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte("{}")
	}
	id, insErr := s.store.InsertOperation(ctx, store.OperationRecord{
		Source:        orig.Source,
		HostID:        orig.HostID,
		Path:          orig.Path,
		Action:        ActionRollback,
		ParamsSummary: fmt.Sprintf("rollback #%d %s", orig.ID, orig.Action),
		Result:        result,
		Reason:        reason,
		BatchID:       rollbackBatchID,
		Undoable:      false,
		UndoOf:        orig.ID,
		UndoState:     StateUnreversible,
		MetaJSON:      string(metaJSON),
	})
	if insErr != nil {
		return 0
	}
	return id
}

// PruneResult reports rows/backups removed by retention cleanup.
type PruneResult struct {
	RemovedRecords int64 `json:"removed_records"`
	RemovedBackups int   `json:"removed_backups"`
}

// PruneBefore removes operation records older than before and cleans their
// backup snapshots. It also removes stale orphan backups older than before.
func (s *Service) PruneBefore(ctx context.Context, before time.Time) (PruneResult, error) {
	var res PruneResult
	if s == nil || s.store == nil || before.IsZero() {
		return res, nil
	}
	var old []store.OperationRecord
	offset := 0
	for {
		page, err := s.store.ListOperations(ctx, store.OperationFilter{
			Until:  before,
			Limit:  500,
			Offset: offset,
		})
		if err != nil {
			return res, err
		}
		for _, rec := range page {
			if rec.Timestamp.Before(before) {
				old = append(old, rec)
			}
		}
		if len(page) < 500 {
			break
		}
		offset += len(page)
	}
	if len(old) > 0 {
		removed, err := s.store.PruneOperationsBefore(ctx, before)
		if err != nil {
			return res, err
		}
		res.RemovedRecords = removed
		seen := map[string]bool{}
		for _, rec := range old {
			for _, id := range backupIDsFromMeta(rec.MetaJSON) {
				if seen[id] {
					continue
				}
				seen[id] = true
				p, err := s.backupPath(id)
				if err != nil {
					continue
				}
				if err := os.RemoveAll(p); err == nil {
					res.RemovedBackups++
				}
			}
		}
	}
	// Clean orphan backups (e.g. failed transfer preparation) not referenced by
	// any remaining record.
	referenced := map[string]bool{}
	offset = 0
	for {
		page, err := s.store.ListOperations(ctx, store.OperationFilter{Limit: 500, Offset: offset})
		if err != nil {
			break
		}
		for _, rec := range page {
			for _, id := range backupIDsFromMeta(rec.MetaJSON) {
				referenced[id] = true
			}
		}
		if len(page) < 500 {
			break
		}
		offset += len(page)
	}
	if entries, err := os.ReadDir(s.backupDir); err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if name == "state" {
				continue
			}
			if referenced[name] {
				continue
			}
			info, ierr := ent.Info()
			if ierr != nil || !info.ModTime().Before(before) {
				continue
			}
			if err := os.RemoveAll(filepath.Join(s.backupDir, name)); err == nil {
				res.RemovedBackups++
			}
		}
	}
	return res, nil
}

// Prune removes records/backups older than the configured retention window.
func (s *Service) Prune(ctx context.Context) (PruneResult, error) {
	if s == nil {
		return PruneResult{}, nil
	}
	if s.retention < 0 {
		return PruneResult{}, nil
	}
	return s.PruneBefore(ctx, time.Now().Add(-s.retention))
}

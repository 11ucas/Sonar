package oplog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
)

// PrepareTransferItem implements transfer.OperationRecorder. It snapshots an
// existing local destination before a transfer overwrites it.
func (s *Service) PrepareTransferItem(ctx context.Context, ev transfer.TransferItemOperation) (map[string]any, error) {
	if s == nil {
		return nil, nil
	}
	meta := map[string]any{"overwritten": true}
	if ev.DestHostID != provider.LocalHostID {
		return meta, nil
	}
	if _, err := os.Lstat(ev.DestPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{"overwritten": false}, nil
		}
		return nil, err
	}
	id, err := s.createLocalSnapshot(ctx, ev.DestPath)
	if err != nil {
		return nil, err
	}
	meta["backup_path"] = id
	return meta, nil
}

// RecordTransfer implements transfer.OperationRecorder.
func (s *Service) RecordTransfer(ctx context.Context, ev transfer.TransferOperationEvent) {
	if s == nil || s.store == nil {
		return
	}
	meta := recordMeta{
		TaskID:         ev.TaskID,
		Direction:      string(ev.Direction),
		SourceHostID:   string(ev.SourceHostID),
		DestHostID:     string(ev.DestHostID),
		DestDir:        ev.DestDir,
		ConflictPolicy: string(ev.ConflictPolicy),
		ArchiveMode:    ev.ArchiveMode,
		TransferStatus: string(ev.Status),
	}
	undoable := true
	reason := ""
	switch ev.Status {
	case transfer.StatusCompleted:
	case transfer.StatusFailed:
		undoable = false
		reason = "transfer failed"
		if strings.TrimSpace(ev.ErrorMsg) != "" {
			reason += ": " + strings.TrimSpace(ev.ErrorMsg)
		}
	default:
		undoable = false
		reason = "transfer " + string(ev.Status)
	}
	if ev.ArchiveMode {
		undoable = false
		if reason == "" {
			reason = "archive-mode transfer rollback is not supported"
		}
	}
	for _, it := range ev.Items {
		item := TransferItemMeta{
			RelPath:    it.RelPath,
			SourcePath: it.SourcePath,
			DestPath:   it.DestPath,
			IsDir:      it.IsDir,
			Size:       it.Size,
			Status:     it.Status,
			CreatedDir: it.CreatedDir,
		}
		if it.RollbackMeta != nil {
			item.Overwritten, _ = it.RollbackMeta["overwritten"].(bool)
			item.BackupPath, _ = it.RollbackMeta["backup_path"].(string)
		}
		if it.IsDir {
			if it.Status == string(transfer.ItemCompleted) && it.CreatedDir {
				item.Undoable = true
			} else if it.Status != string(transfer.ItemCompleted) {
				item.Reason = "directory was not completed"
			} else {
				item.Reason = "directory existed before transfer"
			}
		} else if it.Status == string(transfer.ItemCompleted) {
			if item.Overwritten && item.BackupPath == "" {
				item.Reason = "destination was overwritten without a recoverable backup"
				undoable = false
				if reason == "" {
					reason = item.Reason
				}
			} else {
				item.Undoable = true
			}
		} else {
			item.Reason = "file was not transferred"
		}
		meta.Items = append(meta.Items, item)
	}
	if undoable && ev.Status == transfer.StatusCompleted {
		hasTarget := false
		for _, it := range meta.Items {
			if it.Undoable {
				hasTarget = true
				break
			}
		}
		if !hasTarget {
			undoable = false
			reason = "no transferred files to roll back"
		}
	}
	state := StateAvailable
	if !undoable {
		state = StateUnreversible
	} else {
		reason = ""
	}
	result := ResultSuccess
	switch ev.Status {
	case transfer.StatusCompleted:
		result = ResultSuccess
	case transfer.StatusFailed:
		result = ResultFailed
	case transfer.StatusCanceled:
		result = "canceled"
	default:
		result = string(ev.Status)
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte("{}")
	}
	summary := fmt.Sprintf("%s %s -> %s (%d/%d files)", ev.Direction, ev.SourceHostID, ev.DestHostID, ev.CompletedFiles, ev.TotalFiles)
	if ev.DisplayName != "" {
		summary = ev.DisplayName + ": " + summary
	}
	var durationMs int64
	if !ev.CreatedAt.IsZero() && !ev.CompletedAt.IsZero() && ev.CompletedAt.After(ev.CreatedAt) {
		durationMs = ev.CompletedAt.Sub(ev.CreatedAt).Milliseconds()
	}
	_, _ = s.store.InsertOperation(ctx, store.OperationRecord{
		Source:        store.OperationSourceTransfer,
		HostID:        string(ev.DestHostID),
		Path:          ev.DestDir,
		Action:        ActionTransfer,
		ParamsSummary: summary,
		Result:        result,
		Reason:        reason,
		DurationMs:    durationMs,
		BatchID:       ev.TaskID,
		Undoable:      undoable,
		UndoState:     state,
		MetaJSON:      string(metaJSON),
	})
}

type transferRollbackState struct {
	Done map[string]bool `json:"done,omitempty"`
}

func (s *Service) transferStatePath(operationID int64) string {
	return filepath.Join(s.backupDir, "state", fmt.Sprintf("op-%d.json", operationID))
}

func (s *Service) loadTransferState(operationID int64) *transferRollbackState {
	st := &transferRollbackState{Done: make(map[string]bool)}
	b, err := os.ReadFile(s.transferStatePath(operationID))
	if err != nil {
		return st
	}
	if err := json.Unmarshal(b, st); err != nil {
		return &transferRollbackState{Done: make(map[string]bool)}
	}
	if st.Done == nil {
		st.Done = make(map[string]bool)
	}
	return st
}

func (s *Service) saveTransferState(operationID int64, st *transferRollbackState) {
	p := s.transferStatePath(operationID)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, p)
}

func (s *Service) clearTransferState(operationID int64) {
	_ = os.Remove(s.transferStatePath(operationID))
}

func (s *Service) execTransferRollback(ctx context.Context, rec store.OperationRecord, meta recordMeta) ([]RemainingItem, bool, error) {
	hostID := meta.DestHostID
	if hostID == "" {
		hostID = rec.HostID
	}
	p, err := s.providerFor(hostID)
	if err != nil {
		return nil, false, err
	}
	var files, dirs []TransferItemMeta
	for _, it := range meta.Items {
		if it.Status != string(transfer.ItemCompleted) || !it.Undoable {
			continue
		}
		if it.IsDir {
			if it.CreatedDir {
				dirs = append(dirs, it)
			}
		} else {
			files = append(files, it)
		}
	}
	if len(files) == 0 && len(dirs) == 0 {
		return nil, false, errors.New("oplog: transfer record has no rollback targets")
	}
	// Process directories deepest-first after files.
	sort.SliceStable(dirs, func(i, j int) bool {
		di := strings.Count(dirs[i].DestPath, "/") + strings.Count(dirs[i].DestPath, "\\")
		dj := strings.Count(dirs[j].DestPath, "/") + strings.Count(dirs[j].DestPath, "\\")
		return di > dj
	})
	state := s.loadTransferState(rec.ID)
	alreadyDone := 0
	for _, it := range files {
		if state.Done[it.DestPath] {
			alreadyDone++
		}
	}
	for _, it := range dirs {
		if state.Done[it.DestPath] {
			alreadyDone++
		}
	}
	var remaining []RemainingItem
	successNow := 0
	process := func(it TransferItemMeta, fn func() error) {
		if it.DestPath == "" {
			remaining = append(remaining, RemainingItem{OperationID: rec.ID, Path: it.RelPath, Action: rec.Action, Reason: "metadata missing destination path", State: StateRollbackFailed})
			return
		}
		if state.Done[it.DestPath] {
			return
		}
		if err := fn(); err != nil {
			remaining = append(remaining, RemainingItem{OperationID: rec.ID, Path: it.DestPath, Action: rec.Action, Reason: err.Error(), State: StateRollbackFailed})
			return
		}
		state.Done[it.DestPath] = true
		successNow++
		s.saveTransferState(rec.ID, state)
		if it.Overwritten && it.BackupPath != "" {
			s.removeBackup(it.BackupPath)
		}
	}
	for i := len(files) - 1; i >= 0; i-- {
		it := files[i]
		process(it, func() error {
			return s.rollbackTransferFile(ctx, p, it)
		})
	}
	for _, it := range dirs {
		it := it
		process(it, func() error {
			return s.rollbackTransferDir(ctx, p, it)
		})
	}
	total := len(files) + len(dirs)
	if len(remaining) == 0 {
		s.clearTransferState(rec.ID)
		return nil, false, nil
	}
	partial := successNow > 0 || alreadyDone > 0
	return remaining, partial, fmt.Errorf("%w: %d of %d transfer items failed", ErrRollbackIncomplete, len(remaining), total)
}

func (s *Service) rollbackTransferFile(ctx context.Context, p provider.FileProvider, it TransferItemMeta) error {
	ent, err := p.Stat(ctx, it.DestPath)
	exists := err == nil
	if err != nil && !isNotExist(err) {
		return fmt.Errorf("stat destination: %w", err)
	}
	if it.Overwritten && it.BackupPath != "" {
		bp, berr := s.backupPath(it.BackupPath)
		if berr != nil {
			return berr
		}
		if _, lerr := os.Lstat(bp); lerr != nil {
			return fmt.Errorf("%w: overwrite backup %s missing: %v", ErrNoBackup, it.BackupPath, lerr)
		}
		if exists {
			if ent.IsDir {
				return fmt.Errorf("destination is now a directory: %s", it.DestPath)
			}
			if ent.Size != it.Size {
				return fmt.Errorf("destination modified after transfer: %s (size %d, expected %d)", it.DestPath, ent.Size, it.Size)
			}
			if err := removeFilePath(ctx, p, it.DestPath); err != nil {
				return fmt.Errorf("remove transferred file: %w", err)
			}
		}
		if err := s.restoreLocalSnapshot(ctx, it.BackupPath, it.DestPath, false); err != nil {
			return fmt.Errorf("restore overwritten destination: %w", err)
		}
		return nil
	}
	if !exists {
		// Destination already absent: rollback goal is satisfied.
		return nil
	}
	if ent.IsDir {
		return fmt.Errorf("destination is now a directory: %s", it.DestPath)
	}
	if ent.Size != it.Size {
		return fmt.Errorf("destination modified after transfer: %s (size %d, expected %d)", it.DestPath, ent.Size, it.Size)
	}
	if err := removeFilePath(ctx, p, it.DestPath); err != nil {
		return fmt.Errorf("remove transferred file: %w", err)
	}
	return nil
}

func (s *Service) rollbackTransferDir(ctx context.Context, p provider.FileProvider, it TransferItemMeta) error {
	ent, err := p.Stat(ctx, it.DestPath)
	if err != nil {
		if isNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat destination directory: %w", err)
	}
	if !ent.IsDir {
		return fmt.Errorf("destination is no longer a directory: %s", it.DestPath)
	}
	entries, err := p.ListDir(ctx, it.DestPath)
	if err != nil {
		return fmt.Errorf("list destination directory: %w", err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("directory not empty: %s (%d entries)", it.DestPath, len(entries))
	}
	if err := removeEmptyDir(ctx, p, it.DestPath); err != nil {
		return fmt.Errorf("remove created directory: %w", err)
	}
	return nil
}

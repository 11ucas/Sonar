package oplog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// Prepare implements fileops.OperationRecorder. Before a destructive local
// overwrite/permanent delete it snapshots the existing path into BackupDir.
func (s *Service) Prepare(ctx context.Context, ev *fileops.OperationEvent) error {
	if s == nil || ev == nil {
		return nil
	}
	if ev.Meta == nil {
		ev.Meta = make(map[string]any)
	}
	if ev.HostID != provider.LocalHostID {
		return nil
	}
	target := ev.Path
	if target == "" {
		target = ev.DstPath
	}
	if target == "" {
		return nil
	}
	if _, err := os.Lstat(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	id, err := s.createLocalSnapshot(ctx, target)
	if err != nil {
		return err
	}
	ev.Meta["backup_path"] = id
	ev.Meta["overwritten"] = true
	return nil
}

// Record implements fileops.OperationRecorder.
func (s *Service) Record(ctx context.Context, ev fileops.OperationEvent) {
	if s == nil || s.store == nil {
		return
	}
	meta := ev.Meta
	if meta == nil {
		meta = make(map[string]any)
	}
	result := strings.TrimSpace(ev.Result)
	if result == "" {
		result = ResultSuccess
	}
	backup, _ := meta["backup_path"].(string)
	trashed, _ := meta["trashed_path"].(string)
	var undoable bool
	state := ev.UndoState
	reason := strings.TrimSpace(ev.Reason)
	if result != ResultSuccess {
		undoable = false
		state = StateUnreversible
		if reason == "" {
			reason = "operation failed"
		}
		s.removeBackup(backup)
	} else {
		switch ev.Action {
		case fileops.OperationActionMove, fileops.OperationActionRename,
			fileops.OperationActionCopy, fileops.OperationActionMkdir,
			fileops.OperationActionCreateFile:
			undoable = true
		case fileops.OperationActionTrash:
			undoable = trashed != ""
			if !undoable && reason == "" {
				reason = "provider did not return a recoverable trash location"
			}
		case fileops.OperationActionOverwrite:
			undoable = backup != "" || trashed != ""
			if !undoable && reason == "" {
				reason = "destination was overwritten without a recoverable backup"
			}
		case fileops.OperationActionDeletePermanent:
			undoable = backup != ""
			if !undoable && reason == "" {
				reason = fmt.Sprintf("permanent delete on host %q has no recoverable snapshot", ev.HostID)
			}
		default:
			undoable = ev.Undoable
			if !undoable && reason == "" {
				reason = "operation is not reversible"
			}
		}
		if undoable {
			state = StateAvailable
			reason = ""
		} else if state == "" || state == StateAvailable {
			state = StateUnreversible
		}
		if !undoable && reason == "" {
			reason = "operation is not reversible"
		}
	}
	if state == "" {
		state = StateUnreversible
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte("{}")
	}
	path := ev.Path
	if path == "" {
		path = ev.DstPath
	}
	if path == "" {
		path = ev.SrcPath
	}
	summary := fileOpSummary(ev.Action, ev.SrcPath, ev.DstPath, path)
	_, _ = s.store.InsertOperation(ctx, store.OperationRecord{
		Source:        store.OperationSourceFileops,
		HostID:        string(ev.HostID),
		Path:          path,
		Action:        ev.Action,
		ParamsSummary: summary,
		Result:        result,
		Reason:        reason,
		BatchID:       ev.BatchID,
		Undoable:      undoable,
		UndoState:     state,
		MetaJSON:      string(metaJSON),
	})
}

func fileOpSummary(action, src, dst, path string) string {
	switch {
	case src != "" && dst != "":
		return fmt.Sprintf("%s %s -> %s", action, src, dst)
	case dst != "":
		return fmt.Sprintf("%s %s", action, dst)
	case path != "":
		return fmt.Sprintf("%s %s", action, path)
	default:
		return action
	}
}

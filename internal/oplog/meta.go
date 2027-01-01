package oplog

import (
	"encoding/json"

	"github.com/11ucas/sonar/internal/store"
)

// recordMeta mirrors the rollback/audit metadata stored in operation_logs.meta_json.
type recordMeta struct {
	SrcPath        string             `json:"src_path,omitempty"`
	DstPath        string             `json:"dst_path,omitempty"`
	TrashedPath    string             `json:"trashed_path,omitempty"`
	BackupPath     string             `json:"backup_path,omitempty"`
	Overwritten    bool               `json:"overwritten,omitempty"`
	OverwriteOp    string             `json:"overwrite_op,omitempty"`
	CreatedDirs    []string           `json:"created_dirs,omitempty"`
	TaskID         string             `json:"task_id,omitempty"`
	Direction      string             `json:"direction,omitempty"`
	SourceHostID   string             `json:"source_host_id,omitempty"`
	DestHostID     string             `json:"dest_host_id,omitempty"`
	DestDir        string             `json:"dest_dir,omitempty"`
	ConflictPolicy string             `json:"conflict_policy,omitempty"`
	ArchiveMode    bool               `json:"archive_mode,omitempty"`
	TransferStatus string             `json:"transfer_status,omitempty"`
	Items          []TransferItemMeta `json:"items,omitempty"`
}

// TransferItemMeta is one transfer destination item snapshot persisted in meta_json.
type TransferItemMeta struct {
	RelPath     string `json:"rel_path,omitempty"`
	SourcePath  string `json:"source_path,omitempty"`
	DestPath    string `json:"dest_path"`
	IsDir       bool   `json:"is_dir,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Status      string `json:"status,omitempty"`
	CreatedDir  bool   `json:"created_dir,omitempty"`
	Overwritten bool   `json:"overwritten,omitempty"`
	BackupPath  string `json:"backup_path,omitempty"`
	Undoable    bool   `json:"undoable,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

func parseRecordMeta(raw string) recordMeta {
	var m recordMeta
	if raw != "" && raw != "{}" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	return m
}

func backupIDsFromMeta(raw string) []string {
	m := parseRecordMeta(raw)
	var out []string
	if m.BackupPath != "" {
		out = append(out, m.BackupPath)
	}
	for _, it := range m.Items {
		if it.BackupPath != "" {
			out = append(out, it.BackupPath)
		}
	}
	return out
}

func isRecordUndoable(rec store.OperationRecord) bool {
	if !rec.Undoable {
		return false
	}
	if rec.UndoState == StateUnreversible || rec.UndoState == StateUndone {
		return false
	}
	return true
}

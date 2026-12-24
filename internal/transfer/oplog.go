package transfer

import (
	"context"
	"encoding/json"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// TransferItemOperation describes one destination item about to be written.
type TransferItemOperation struct {
	TaskID       string
	Direction    Direction
	SourceHostID provider.HostID
	DestHostID   provider.HostID
	SourcePath   string
	DestPath     string
	RelPath      string
	IsDir        bool
	Overwrite    bool
}

// TransferOperationItem is a persisted item snapshot included in the durable
// transfer operation log metadata.
type TransferOperationItem struct {
	RelPath      string
	SourcePath   string
	DestPath     string
	IsDir        bool
	Size         int64
	Status       string
	CreatedDir   bool
	RollbackMeta map[string]any
}

// TransferOperationEvent is emitted once a transfer task reaches a terminal
// state (completed, failed, or canceled).
type TransferOperationEvent struct {
	TaskID           string
	Direction        Direction
	SourceHostID     provider.HostID
	DestHostID       provider.HostID
	DisplayName      string
	DestDir          string
	ConflictPolicy   ConflictPolicy
	ArchiveMode      bool
	Status           Status
	ErrorMsg         string
	TotalFiles       int
	CompletedFiles   int
	TotalBytes       int64
	TransferredBytes int64
	CreatedAt        time.Time
	CompletedAt      time.Time
	Items            []TransferOperationItem
}

// OperationRecorder receives durable operation events from the transfer
// Manager. PrepareTransferItem is called before overwriting an existing
// destination so the recorder can snapshot it. RecordTransfer persists the
// terminal task record. Implementations must be safe for concurrent use.
type OperationRecorder interface {
	PrepareTransferItem(ctx context.Context, ev TransferItemOperation) (map[string]any, error)
	RecordTransfer(ctx context.Context, ev TransferOperationEvent)
}

// SetOperationRecorder installs an optional durable operation recorder.
func (m *Manager) SetOperationRecorder(r OperationRecorder) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.opRecorder = r
	m.mu.Unlock()
}

func (m *Manager) operationRecorder() OperationRecorder {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.opRecorder
}

func (m *Manager) recordTransferOperation(rec store.TransferRecord, items []store.TransferItemRecord) {
	r := m.operationRecorder()
	if r == nil {
		return
	}
	ev := TransferOperationEvent{
		TaskID:           rec.ID,
		Direction:        Direction(rec.Direction),
		SourceHostID:     provider.HostID(rec.SourceHostID),
		DestHostID:       provider.HostID(rec.DestHostID),
		DisplayName:      rec.DisplayName,
		DestDir:          rec.DestDir,
		ConflictPolicy:   ConflictPolicy(rec.ConflictPolicy),
		ArchiveMode:      rec.ArchiveMode,
		Status:           Status(rec.Status),
		ErrorMsg:         rec.ErrorMsg,
		TotalFiles:       rec.TotalFiles,
		CompletedFiles:   rec.CompletedFiles,
		TotalBytes:       rec.TotalBytes,
		TransferredBytes: rec.TransferredBytes,
	}
	if rec.CreatedAt > 0 {
		ev.CreatedAt = time.UnixMilli(rec.CreatedAt)
	}
	if rec.CompletedAt > 0 {
		ev.CompletedAt = time.UnixMilli(rec.CompletedAt)
	}
	for _, it := range items {
		var cp ItemCheckpoint
		if it.CheckpointJSON != "" && it.CheckpointJSON != "{}" {
			_ = json.Unmarshal([]byte(it.CheckpointJSON), &cp)
		}
		ev.Items = append(ev.Items, TransferOperationItem{
			RelPath:      it.RelPath,
			SourcePath:   it.SourcePath,
			DestPath:     it.DestPath,
			IsDir:        it.IsDir,
			Size:         it.Size,
			Status:       it.Status,
			CreatedDir:   cp.CreatedDir,
			RollbackMeta: cp.RollbackMeta,
		})
	}
	r.RecordTransfer(context.Background(), ev)
}

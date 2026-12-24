package fileops

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// Durable operation action names written to operation_logs.
const (
	OperationActionRename          = "rename"
	OperationActionMove            = "move"
	OperationActionCopy            = "copy"
	OperationActionOverwrite       = "overwrite"
	OperationActionTrash           = "trash"
	OperationActionMkdir           = "mkdir"
	OperationActionCreateFile      = "create_file"
	OperationActionDeletePermanent = "delete_permanent"
)

// OperationEvent describes one durable file operation event emitted by the
// fileops Manager. Meta carries structured rollback metadata (source,
// destination, trash path, backup snapshot reference, etc.).
type OperationEvent struct {
	Action    string
	HostID    provider.HostID
	Path      string
	SrcPath   string
	DstPath   string
	BatchID   string
	Label     string
	Result    string // "success" | "failed"
	Reason    string
	Undoable  bool
	UndoState string
	Meta      map[string]any
}

// OperationRecorder receives durable operation events from fileops. Prepare is
// called before a destructive mutation (overwrite / permanent delete) so the
// recorder can snapshot existing content; Record persists the result. All
// methods must be safe for concurrent use. A nil recorder disables durable
// logging while preserving the existing in-memory undo behavior.
type OperationRecorder interface {
	Prepare(ctx context.Context, ev *OperationEvent) error
	Record(ctx context.Context, ev OperationEvent)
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

func (m *Manager) prepareOperation(ctx context.Context, ev *OperationEvent) error {
	r := m.operationRecorder()
	if r == nil {
		return nil
	}
	if ev.Meta == nil {
		ev.Meta = make(map[string]any)
	}
	return r.Prepare(ctx, ev)
}

func (m *Manager) recordOperation(ctx context.Context, ev OperationEvent) {
	if r := m.operationRecorder(); r != nil {
		r.Record(ctx, ev)
	}
}

func newOperationBatchID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("fileops-%d-%s", time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

package engine

import (
	"context"
	"errors"

	"github.com/11ucas/sonar/internal/oplog"
	"github.com/11ucas/sonar/internal/store"
)

var errOperationLogUnavailable = errors.New("engine: operation log unavailable")

// ListOperationLogs returns durable operation log records matching filter.
// It is nil-safe so embedders without an oplog service simply receive no rows.
func (e *Engine) ListOperationLogs(ctx context.Context, filter store.OperationFilter) ([]store.OperationRecord, error) {
	if e == nil || e.Oplog == nil {
		return nil, nil
	}
	return e.Oplog.List(ctx, filter)
}

// CountOperationLogs returns how many operation records match filter.
func (e *Engine) CountOperationLogs(ctx context.Context, filter store.OperationFilter) (int, error) {
	if e == nil || e.Oplog == nil {
		return 0, nil
	}
	return e.Oplog.Count(ctx, filter)
}

// GetOperationLog returns one operation log record by ID.
func (e *Engine) GetOperationLog(ctx context.Context, id int64) (store.OperationRecord, bool, error) {
	if e == nil || e.Oplog == nil {
		return store.OperationRecord{}, false, nil
	}
	return e.Oplog.Get(ctx, id)
}

// ListOperationBatch returns all operations in one batch in execution order.
func (e *Engine) ListOperationBatch(ctx context.Context, batchID string) ([]store.OperationRecord, error) {
	if e == nil || e.Oplog == nil {
		return nil, nil
	}
	return e.Oplog.ByBatch(ctx, batchID)
}

// RollbackOperationLog rolls back a single operation log record.
func (e *Engine) RollbackOperationLog(ctx context.Context, id int64) (oplog.RollbackResult, error) {
	if e == nil || e.Oplog == nil {
		return oplog.RollbackResult{OperationID: id, Total: 1}, errOperationLogUnavailable
	}
	return e.Oplog.RollbackOperation(ctx, id)
}

// RollbackOperationBatch rolls back every undoable operation in a batch.
func (e *Engine) RollbackOperationBatch(ctx context.Context, batchID string) (oplog.RollbackResult, error) {
	if e == nil || e.Oplog == nil {
		return oplog.RollbackResult{BatchID: batchID}, errOperationLogUnavailable
	}
	return e.Oplog.RollbackBatch(ctx, batchID)
}

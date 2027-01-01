package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Operation log sources. These are the only schema-backed sources for
// operation_logs; new consumers must reuse one of them rather than adding ad
// hoc tables.
const (
	OperationSourceExec     = "exec"
	OperationSourceMCP      = "mcp"
	OperationSourceTransfer = "transfer"
	OperationSourceFileops  = "fileops"
	OperationSourceSync     = "sync"
)

// Operation log list bounds.
const (
	defaultOperationLimit = 50
	maxOperationLimit     = 500
)

var (
	// ErrInvalidOperationSource reports a missing or unsupported source.
	ErrInvalidOperationSource = errors.New("store: invalid operation source")
	// ErrInvalidOperationAction reports a missing action.
	ErrInvalidOperationAction = errors.New("store: invalid operation action")
)

func validOperationSource(source string) bool {
	switch source {
	case OperationSourceExec, OperationSourceMCP, OperationSourceTransfer, OperationSourceFileops, OperationSourceSync:
		return true
	default:
		return false
	}
}

// OperationRecord mirrors one row in the shared operation_logs table. Every
// audited or undoable operation (MCP gateway call, exec command, transfer,
// fileops mutation, sync run) is stored here.
type OperationRecord struct {
	ID            int64
	Timestamp     time.Time
	Source        string // exec | mcp | transfer | fileops | sync
	HostID        string
	Path          string
	Action        string
	ParamsSummary string
	Result        string
	Reason        string
	RiskLevel     string
	ClientName    string
	DurationMs    int64
	BatchID       string
	Undoable      bool
	UndoOf        int64
	UndoState     string
	MetaJSON      string
}

// OperationFilter selects operation_logs rows for ListOperations. Zero values
// mean no filter; Limit defaults to 50 and is clamped to 500.
type OperationFilter struct {
	Source        string
	HostID        string
	ExcludeHostID string
	Action        string
	Result        string
	BatchID       string
	PathPrefix    string
	// Query matches a case-insensitive substring of the path or parameter summary.
	Query  string
	Since  time.Time
	Until  time.Time
	Limit  int
	Offset int
}

// InsertOperation appends one operation/audit record and returns its row ID.
// Source and Action are required and validated; empty metadata/risk fields
// receive safe defaults.
func (s *Store) InsertOperation(ctx context.Context, rec OperationRecord) (int64, error) {
	if s == nil {
		return 0, nil
	}
	source := strings.ToLower(strings.TrimSpace(rec.Source))
	if !validOperationSource(source) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidOperationSource, rec.Source)
	}
	action := strings.TrimSpace(rec.Action)
	if action == "" {
		return 0, ErrInvalidOperationAction
	}
	ts := rec.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	risk := strings.TrimSpace(rec.RiskLevel)
	if risk == "" {
		risk = "L0"
	}
	meta := strings.TrimSpace(rec.MetaJSON)
	if meta == "" {
		meta = "{}"
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO operation_logs(
			ts_ns, source, host_id, path, action, params_summary, result,
			reason, risk_level, client_name, duration_ms, batch_id,
			undoable, undo_of, undo_state, meta_json
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		ts.UnixNano(), source, strings.TrimSpace(rec.HostID), rec.Path, action,
		rec.ParamsSummary, strings.TrimSpace(rec.Result), strings.TrimSpace(rec.Reason),
		risk, strings.TrimSpace(rec.ClientName), rec.DurationMs,
		strings.TrimSpace(rec.BatchID), boolToInt(rec.Undoable), rec.UndoOf,
		strings.TrimSpace(rec.UndoState), meta,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// GetOperation returns one operation record by ID.
func (s *Store) GetOperation(ctx context.Context, id int64) (OperationRecord, bool, error) {
	if s == nil || id <= 0 {
		return OperationRecord{}, false, nil
	}
	row := s.readDB.QueryRowContext(ctx, `
		SELECT id, ts_ns, source, host_id, path, action, params_summary, result,
		       reason, risk_level, client_name, duration_ms, batch_id,
		       undoable, undo_of, undo_state, meta_json
		FROM operation_logs
		WHERE id = ?
	`, id)
	rec, err := scanOperationRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return OperationRecord{}, false, nil
	}
	if err != nil {
		return OperationRecord{}, false, err
	}
	return rec, true, nil
}

func operationWhere(filter OperationFilter) (string, []any) {
	var where []string
	var args []any
	if source := strings.ToLower(strings.TrimSpace(filter.Source)); source != "" {
		where = append(where, "source = ?")
		args = append(args, source)
	}
	if hostID := strings.TrimSpace(filter.HostID); hostID != "" {
		where = append(where, "host_id = ?")
		args = append(args, hostID)
	}
	if exclude := strings.TrimSpace(filter.ExcludeHostID); exclude != "" {
		where = append(where, "host_id <> ? AND host_id <> ''")
		args = append(args, exclude)
	}
	if action := strings.TrimSpace(filter.Action); action != "" {
		where = append(where, "action = ?")
		args = append(args, action)
	}
	if result := strings.TrimSpace(filter.Result); result != "" {
		where = append(where, "result = ?")
		args = append(args, result)
	}
	if batchID := strings.TrimSpace(filter.BatchID); batchID != "" {
		where = append(where, "batch_id = ?")
		args = append(args, batchID)
	}
	if prefix := filter.PathPrefix; prefix != "" {
		where = append(where, `path LIKE ? ESCAPE '\'`)
		args = append(args, escapeLike(prefix)+"%")
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		where = append(where, `(path LIKE ? ESCAPE '\' OR params_summary LIKE ? ESCAPE '\')`)
		pattern := "%" + escapeLike(q) + "%"
		args = append(args, pattern, pattern)
	}
	if !filter.Since.IsZero() {
		where = append(where, "ts_ns >= ?")
		args = append(args, filter.Since.UnixNano())
	}
	if !filter.Until.IsZero() {
		where = append(where, "ts_ns <= ?")
		args = append(args, filter.Until.UnixNano())
	}
	return strings.Join(where, " AND "), args
}

// CountOperations counts the records matching filter, ignoring Limit/Offset.
func (s *Store) CountOperations(ctx context.Context, filter OperationFilter) (int, error) {
	if s == nil {
		return 0, nil
	}
	whereSQL, args := operationWhere(filter)
	query := "SELECT COUNT(*) FROM operation_logs"
	if whereSQL != "" {
		query += " WHERE " + whereSQL
	}
	var total int
	if err := s.readDB.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

// ListOperations returns matching operation records, newest first.
func (s *Store) ListOperations(ctx context.Context, filter OperationFilter) ([]OperationRecord, error) {
	if s == nil {
		return nil, nil
	}
	limit := clampOperationLimit(filter.Limit)
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	whereSQL, args := operationWhere(filter)
	query := `
		SELECT id, ts_ns, source, host_id, path, action, params_summary, result,
		       reason, risk_level, client_name, duration_ms, batch_id,
		       undoable, undo_of, undo_state, meta_json
		FROM operation_logs`
	if whereSQL != "" {
		query += " WHERE " + whereSQL
	}
	query += " ORDER BY ts_ns DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OperationRecord, 0, limit)
	for rows.Next() {
		rec, err := scanOperationRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ListOperationsByBatch returns all records for a batch in execution order
// (oldest first) so rollback callers can walk them in reverse.
func (s *Store) ListOperationsByBatch(ctx context.Context, batchID string) ([]OperationRecord, error) {
	if s == nil {
		return nil, nil
	}
	batchID = strings.TrimSpace(batchID)
	if batchID == "" {
		return []OperationRecord{}, nil
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, ts_ns, source, host_id, path, action, params_summary, result,
		       reason, risk_level, client_name, duration_ms, batch_id,
		       undoable, undo_of, undo_state, meta_json
		FROM operation_logs
		WHERE batch_id = ?
		ORDER BY ts_ns ASC, id ASC
	`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OperationRecord, 0, 8)
	for rows.Next() {
		rec, err := scanOperationRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// SetOperationUndoState updates the undo_state of one record and reports
// whether a row matched.
func (s *Store) SetOperationUndoState(ctx context.Context, id int64, state string) (bool, error) {
	if s == nil || id <= 0 {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE operation_logs SET undo_state = ? WHERE id = ?`,
		strings.TrimSpace(state), id,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// PruneOperations keeps the most recent keep rows across all sources and
// deletes the rest. A non-positive keep value clears the operation log.
func (s *Store) PruneOperations(ctx context.Context, keep int) error {
	if s == nil {
		return nil
	}
	if keep <= 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM operation_logs`)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM operation_logs
		WHERE id NOT IN (
			SELECT id FROM operation_logs ORDER BY ts_ns DESC, id DESC LIMIT ?
		)
	`, keep)
	return err
}

// pruneOperationsBySource keeps the most recent keep rows for one source only.
func (s *Store) pruneOperationsBySource(ctx context.Context, source string, keep int) error {
	if s == nil {
		return nil
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if keep <= 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM operation_logs WHERE source = ?`, source)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM operation_logs
		WHERE source = ? AND id NOT IN (
			SELECT id FROM operation_logs WHERE source = ?
			ORDER BY ts_ns DESC, id DESC LIMIT ?
		)
	`, source, source, keep)
	return err
}

// PruneOperationsBefore deletes records older than before and returns the
// number of removed rows.
func (s *Store) PruneOperationsBefore(ctx context.Context, before time.Time) (int64, error) {
	if s == nil || before.IsZero() {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM operation_logs WHERE ts_ns < ?`,
		before.UnixNano(),
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func clampOperationLimit(limit int) int {
	if limit <= 0 {
		return defaultOperationLimit
	}
	if limit > maxOperationLimit {
		return maxOperationLimit
	}
	return limit
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "%", `\%`)
	value = strings.ReplaceAll(value, "_", `\_`)
	return value
}

type operationRowScanner interface {
	Scan(dest ...any) error
}

func scanOperationRecord(scanner operationRowScanner) (OperationRecord, error) {
	var rec OperationRecord
	var tsNS int64
	var undoable int
	if err := scanner.Scan(
		&rec.ID, &tsNS, &rec.Source, &rec.HostID, &rec.Path, &rec.Action,
		&rec.ParamsSummary, &rec.Result, &rec.Reason, &rec.RiskLevel,
		&rec.ClientName, &rec.DurationMs, &rec.BatchID, &undoable,
		&rec.UndoOf, &rec.UndoState, &rec.MetaJSON,
	); err != nil {
		return OperationRecord{}, err
	}
	rec.Timestamp = time.Unix(0, tsNS)
	rec.Undoable = undoable != 0
	return rec, nil
}

package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

const (
	SyncStatusSuccess = "success"
	SyncStatusFailed  = "failed"
	SyncHistoryMax    = 5000
	SyncHistoryTTL    = 30 * 24 * time.Hour
)

// SyncConfigRecord is one configured folder-sync task stored in SQLite.
type SyncConfigRecord struct {
	ID                string
	SourcePath        string
	TargetHostID      string
	TargetHostName    string
	TargetKind        string
	TargetPath        string
	TargetDisplayPath string
	Mode              string
	DailyTime         string
	IncludeRulesJSON  string
	IgnoreRulesJSON   string
	Enabled           bool
	CreatedAt         int64
	UpdatedAt         int64
}

// SyncFileStateRecord stores the durable latest result for one config+file pair.
type SyncFileStateRecord struct {
	ConfigID      string
	RelPath       string
	SourcePath    string
	LastStatus    string
	LastError     string
	LastAttemptAt int64
	LastSuccessAt int64
	SourceSize    int64
	SourceMtimeNs int64
	TargetSize    int64
	TargetMtimeNs int64
	FailureEvent  bool
	FailureUnread bool
}

// SyncHistoryRecord is one immutable completed sync attempt row.
type SyncHistoryRecord struct {
	ID                int64
	ConfigID          string
	SourcePath        string
	RelPath           string
	FileName          string
	TargetHostID      string
	TargetHostName    string
	TargetKind        string
	TargetDisplayPath string
	Status            string
	Error             string
	CompletedAt       int64
}

// SyncReadScope identifies states whose unread failure flag was cleared.
type SyncReadScope struct {
	ConfigID   string
	SourcePath string
}

func (s *Store) ListSyncConfigs(ctx context.Context) ([]SyncConfigRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, source_path, target_host_id, target_host_name, target_kind, target_path,
		       target_display_path, mode, daily_time, include_rules_json, ignore_rules_json,
		       enabled, created_at, updated_at
		FROM sync_configs ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SyncConfigRecord
	for rows.Next() {
		r, err := scanSyncConfig(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanSyncConfig(sc interface{ Scan(...any) error }) (SyncConfigRecord, error) {
	var r SyncConfigRecord
	var enabled int
	err := sc.Scan(&r.ID, &r.SourcePath, &r.TargetHostID, &r.TargetHostName, &r.TargetKind,
		&r.TargetPath, &r.TargetDisplayPath, &r.Mode, &r.DailyTime, &r.IncludeRulesJSON,
		&r.IgnoreRulesJSON, &enabled, &r.CreatedAt, &r.UpdatedAt)
	r.Enabled = enabled != 0
	return r, err
}

// UpsertSyncConfig inserts or updates a config. When resetData is true its
// history and per-file states are cleared in the same transaction.
func (s *Store) UpsertSyncConfig(ctx context.Context, r SyncConfigRecord, resetData bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	enabled := 0
	if r.Enabled {
		enabled = 1
	}
	if r.TargetDisplayPath == "" {
		r.TargetDisplayPath = r.TargetPath
	}
	if r.DailyTime == "" {
		r.DailyTime = "02:00"
	}
	if r.IncludeRulesJSON == "" {
		r.IncludeRulesJSON = "[]"
	}
	if r.IgnoreRulesJSON == "" {
		r.IgnoreRulesJSON = "[]"
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sync_configs (
			id, source_path, target_host_id, target_host_name, target_kind, target_path,
			target_display_path, mode, daily_time, include_rules_json, ignore_rules_json,
			enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			source_path = excluded.source_path,
			target_host_id = excluded.target_host_id,
			target_host_name = excluded.target_host_name,
			target_kind = excluded.target_kind,
			target_path = excluded.target_path,
			target_display_path = excluded.target_display_path,
			mode = excluded.mode,
			daily_time = excluded.daily_time,
			include_rules_json = excluded.include_rules_json,
			ignore_rules_json = excluded.ignore_rules_json,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, r.ID, r.SourcePath, r.TargetHostID, r.TargetHostName, r.TargetKind, r.TargetPath,
		r.TargetDisplayPath, r.Mode, r.DailyTime, r.IncludeRulesJSON, r.IgnoreRulesJSON,
		enabled, r.CreatedAt, r.UpdatedAt); err != nil {
		return err
	}
	if resetData {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sync_file_states WHERE config_id = ?`, r.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sync_history WHERE config_id = ?`, r.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteSyncConfig removes the config together with all its history and states.
func (s *Store) DeleteSyncConfig(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM sync_history WHERE config_id = ?`,
		`DELETE FROM sync_file_states WHERE config_id = ?`,
		`DELETE FROM sync_configs WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanSyncState(sc interface{ Scan(...any) error }) (SyncFileStateRecord, error) {
	var r SyncFileStateRecord
	var event, unread int
	err := sc.Scan(&r.ConfigID, &r.RelPath, &r.SourcePath, &r.LastStatus, &r.LastError,
		&r.LastAttemptAt, &r.LastSuccessAt, &r.SourceSize, &r.SourceMtimeNs, &r.TargetSize,
		&r.TargetMtimeNs, &event, &unread)
	r.FailureEvent = event != 0
	r.FailureUnread = unread != 0
	return r, err
}

func (s *Store) ListSyncStates(ctx context.Context, configID string) ([]SyncFileStateRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT config_id, rel_path, source_path, last_status, last_error, last_attempt_at,
		       last_success_at, source_size, source_mtime_ns, target_size, target_mtime_ns,
		       failure_event, failure_unread
		FROM sync_file_states WHERE config_id = ? ORDER BY rel_path ASC`, configID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SyncFileStateRecord
	for rows.Next() {
		r, err := scanSyncState(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetSyncState(ctx context.Context, configID, relPath string) (SyncFileStateRecord, bool, error) {
	row := s.readDB.QueryRowContext(ctx, `
		SELECT config_id, rel_path, source_path, last_status, last_error, last_attempt_at,
		       last_success_at, source_size, source_mtime_ns, target_size, target_mtime_ns,
		       failure_event, failure_unread
		FROM sync_file_states WHERE config_id = ? AND rel_path = ?`, configID, relPath)
	r, err := scanSyncState(row)
	if err == sql.ErrNoRows {
		return SyncFileStateRecord{}, false, nil
	}
	if err != nil {
		return SyncFileStateRecord{}, false, err
	}
	return r, true, nil
}

func upsertSyncStateTx(ctx context.Context, tx *sql.Tx, r SyncFileStateRecord) error {
	event, unread := 0, 0
	if r.FailureEvent {
		event = 1
	}
	if r.FailureUnread {
		unread = 1
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO sync_file_states (
			config_id, rel_path, source_path, last_status, last_error, last_attempt_at,
			last_success_at, source_size, source_mtime_ns, target_size, target_mtime_ns,
			failure_event, failure_unread
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(config_id, rel_path) DO UPDATE SET
			source_path = excluded.source_path,
			last_status = excluded.last_status,
			last_error = excluded.last_error,
			last_attempt_at = excluded.last_attempt_at,
			last_success_at = excluded.last_success_at,
			source_size = excluded.source_size,
			source_mtime_ns = excluded.source_mtime_ns,
			target_size = excluded.target_size,
			target_mtime_ns = excluded.target_mtime_ns,
			failure_event = excluded.failure_event,
			failure_unread = excluded.failure_unread
	`, r.ConfigID, r.RelPath, r.SourcePath, r.LastStatus, r.LastError, r.LastAttemptAt,
		r.LastSuccessAt, r.SourceSize, r.SourceMtimeNs, r.TargetSize, r.TargetMtimeNs, event, unread)
	return err
}

func insertSyncHistoryTx(ctx context.Context, tx *sql.Tx, r SyncHistoryRecord, now int64) error {
	if r.CompletedAt == 0 {
		r.CompletedAt = now
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sync_history (
			config_id, source_path, rel_path, file_name, target_host_id, target_host_name,
			target_kind, target_display_path, status, error, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, r.ConfigID, r.SourcePath, r.RelPath, r.FileName, r.TargetHostID, r.TargetHostName,
		r.TargetKind, r.TargetDisplayPath, r.Status, r.Error, r.CompletedAt); err != nil {
		return err
	}
	cutoff := time.Now().Add(-SyncHistoryTTL).UnixMilli()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sync_history WHERE config_id = ? AND completed_at < ?`, r.ConfigID, cutoff); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sync_history WHERE config_id = ?`, r.ConfigID).Scan(&count); err != nil {
		return err
	}
	if count > SyncHistoryMax {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM sync_history
			WHERE id IN (
				SELECT id FROM sync_history WHERE config_id = ?
				ORDER BY completed_at ASC, id ASC LIMIT ?
			)`, r.ConfigID, count-SyncHistoryMax)
		return err
	}
	return nil
}

// RecordSyncSuccess updates the durable latest result and appends a history row.
func (s *Store) RecordSyncSuccess(ctx context.Context, state SyncFileStateRecord, hist SyncHistoryRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state.FailureEvent = false
	state.FailureUnread = false
	state.LastStatus = SyncStatusSuccess
	state.LastError = ""
	if state.LastAttemptAt == 0 {
		state.LastAttemptAt = time.Now().UnixMilli()
	}
	if state.LastSuccessAt == 0 {
		state.LastSuccessAt = state.LastAttemptAt
	}
	if err := upsertSyncStateTx(ctx, tx, state); err != nil {
		return err
	}
	hist.Status = SyncStatusSuccess
	hist.Error = ""
	if hist.CompletedAt == 0 {
		hist.CompletedAt = state.LastAttemptAt
	}
	if err := insertSyncHistoryTx(ctx, tx, hist, state.LastAttemptAt); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordSyncFailure updates the latest failed result and appends a history row.
// A continuous failure incident only becomes unread again when the previous
// incident had ended (failure_event was false).
func (s *Store) RecordSyncFailure(ctx context.Context, state SyncFileStateRecord, hist SyncHistoryRecord) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var prevEvent, prevUnread int
	err = tx.QueryRowContext(ctx, `SELECT failure_event, failure_unread FROM sync_file_states WHERE config_id = ? AND rel_path = ?`, state.ConfigID, state.RelPath).Scan(&prevEvent, &prevUnread)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	if err == sql.ErrNoRows || prevEvent == 0 {
		state.FailureEvent = true
		state.FailureUnread = true
	} else {
		state.FailureEvent = true
		state.FailureUnread = prevUnread != 0
	}
	state.LastStatus = SyncStatusFailed
	if state.LastAttemptAt == 0 {
		state.LastAttemptAt = time.Now().UnixMilli()
	}
	if err := upsertSyncStateTx(ctx, tx, state); err != nil {
		return false, err
	}
	hist.Status = SyncStatusFailed
	if hist.CompletedAt == 0 {
		hist.CompletedAt = state.LastAttemptAt
	}
	if err := insertSyncHistoryTx(ctx, tx, hist, state.LastAttemptAt); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return state.FailureUnread, nil
}

// MarkSyncReadByConfig clears unread failure flags for one config and returns
// the affected source paths.
func (s *Store) MarkSyncReadByConfig(ctx context.Context, configID string) ([]SyncReadScope, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT config_id, source_path FROM sync_file_states WHERE config_id = ? AND failure_unread = 1`, configID)
	if err != nil {
		return nil, err
	}
	var out []SyncReadScope
	for rows.Next() {
		var sc SyncReadScope
		if err := rows.Scan(&sc.ConfigID, &sc.SourcePath); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sync_file_states SET failure_unread = 0 WHERE config_id = ? AND failure_unread = 1`, configID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func syncPathWithin(sourcePath, scope string, isDir bool) bool {
	if !isDir {
		return filepath.Clean(sourcePath) == filepath.Clean(scope)
	}
	cleanSource := filepath.Clean(sourcePath)
	cleanScope := filepath.Clean(scope)
	if cleanSource == cleanScope {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(cleanSource, cleanScope+sep) || (strings.HasSuffix(cleanScope, sep) && strings.HasPrefix(cleanSource, cleanScope))
}

// MarkSyncReadByPath clears unread failure flags for all configs affecting the
// given local file or folder scope.
func (s *Store) MarkSyncReadByPath(ctx context.Context, scope string, isDir bool) ([]SyncReadScope, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT config_id, rel_path, source_path FROM sync_file_states WHERE failure_unread = 1`)
	if err != nil {
		return nil, err
	}
	var affected []SyncReadScope
	type key struct{ cfg, rel string }
	var keys []key
	for rows.Next() {
		var cfg, rel, src string
		if err := rows.Scan(&cfg, &rel, &src); err != nil {
			rows.Close()
			return nil, err
		}
		if syncPathWithin(src, scope, isDir) {
			affected = append(affected, SyncReadScope{ConfigID: cfg, SourcePath: src})
			keys = append(keys, key{cfg, rel})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, k := range keys {
		if _, err := tx.ExecContext(ctx, `UPDATE sync_file_states SET failure_unread = 0 WHERE config_id = ? AND rel_path = ?`, k.cfg, k.rel); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return affected, nil
}

// ClearSyncStateIncidents resets the failure incident and unread flag for the
// listed relative paths (used when a file leaves the config's scope).
func (s *Store) ClearSyncStateIncidents(ctx context.Context, configID string, relPaths []string) error {
	if len(relPaths) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, rel := range relPaths {
		if _, err := tx.ExecContext(ctx, `UPDATE sync_file_states SET failure_event = 0, failure_unread = 0 WHERE config_id = ? AND rel_path = ?`, configID, rel); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListSyncHistory returns completed history rows newest first. If configID is
// non-empty the list is limited to that config. If pathScope is non-empty it is
// additionally limited to source paths inside that local file/folder scope.
func (s *Store) ListSyncHistory(ctx context.Context, configID, pathScope string, isDir bool, limit int) ([]SyncHistoryRecord, error) {
	if limit <= 0 {
		limit = SyncHistoryMax
	}
	var (
		rows *sql.Rows
		err  error
	)
	if configID != "" {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, config_id, source_path, rel_path, file_name, target_host_id, target_host_name,
			       target_kind, target_display_path, status, error, completed_at
			FROM sync_history WHERE config_id = ? ORDER BY completed_at DESC, id DESC LIMIT ?`, configID, SyncHistoryMax)
	} else {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, config_id, source_path, rel_path, file_name, target_host_id, target_host_name,
			       target_kind, target_display_path, status, error, completed_at
			FROM sync_history ORDER BY completed_at DESC, id DESC LIMIT ?`, SyncHistoryMax*4)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SyncHistoryRecord
	for rows.Next() {
		var r SyncHistoryRecord
		if err := rows.Scan(&r.ID, &r.ConfigID, &r.SourcePath, &r.RelPath, &r.FileName, &r.TargetHostID,
			&r.TargetHostName, &r.TargetKind, &r.TargetDisplayPath, &r.Status, &r.Error, &r.CompletedAt); err != nil {
			return nil, err
		}
		if pathScope != "" && !syncPathWithin(r.SourcePath, pathScope, isDir) {
			continue
		}
		out = append(out, r)
		if len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}

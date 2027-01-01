package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// TransferRecord mirrors a row in the `transfers` table.
type TransferRecord struct {
	ID               string
	Direction        string // "upload" | "download" | "remote_copy"
	SourceHostID     string
	DestHostID       string
	SourceHostName   string
	DestHostName     string
	DisplayName      string
	SourcePathsJSON  string
	DestDir          string
	Status           string // "queued"|"scanning"|"packing"|"running"|"extracting"|"paused"|"completed"|"failed"|"canceled"
	Phase            string // "scanning"|"packing"|"transferring"|"extracting"|"cleaning"
	ArchiveMode      bool
	TotalFiles       int
	CompletedFiles   int
	SkippedSymlinks  int
	TotalBytes       int64
	TransferredBytes int64
	ConflictPolicy   string // "overwrite" | "rename" | "skip"
	ErrorMsg         string
	CheckpointJSON   string
	CreatedAt        int64
	UpdatedAt        int64
	CompletedAt      int64
}

// TransferItemRecord mirrors a row in the `transfer_items` table.
type TransferItemRecord struct {
	ID               int64
	TaskID           string
	RelPath          string
	SourcePath       string
	DestPath         string
	IsDir            bool
	Size             int64
	Mode             uint32
	ModTimeNs        int64
	SourceETag       string
	TransferredBytes int64
	Status           string // "pending" | "running" | "completed" | "failed" | "skipped"
	ErrorMsg         string
	CheckpointJSON   string
}

// UpsertTransfer inserts or updates a transfer task row.
func (s *Store) UpsertTransfer(ctx context.Context, r TransferRecord) error {
	if r.CheckpointJSON == "" {
		r.CheckpointJSON = "{}"
	}
	if r.SourcePathsJSON == "" {
		r.SourcePathsJSON = "[]"
	}
	if r.ConflictPolicy == "" {
		r.ConflictPolicy = "overwrite"
	}
	archiveInt := 0
	if r.ArchiveMode {
		archiveInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO transfers (
			id, direction, source_host_id, dest_host_id, source_host_name, dest_host_name,
			display_name, source_paths_json, dest_dir, status, phase, archive_mode,
			total_files, completed_files, skipped_symlinks, total_bytes, transferred_bytes,
			conflict_policy, error_msg, checkpoint_json, created_at, updated_at, completed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			direction = excluded.direction,
			source_host_id = excluded.source_host_id,
			dest_host_id = excluded.dest_host_id,
			source_host_name = excluded.source_host_name,
			dest_host_name = excluded.dest_host_name,
			display_name = excluded.display_name,
			source_paths_json = excluded.source_paths_json,
			dest_dir = excluded.dest_dir,
			status = excluded.status,
			phase = excluded.phase,
			archive_mode = excluded.archive_mode,
			total_files = excluded.total_files,
			completed_files = excluded.completed_files,
			skipped_symlinks = excluded.skipped_symlinks,
			total_bytes = excluded.total_bytes,
			transferred_bytes = excluded.transferred_bytes,
			conflict_policy = excluded.conflict_policy,
			error_msg = excluded.error_msg,
			checkpoint_json = excluded.checkpoint_json,
			updated_at = excluded.updated_at,
			completed_at = excluded.completed_at
	`,
		r.ID, r.Direction, r.SourceHostID, r.DestHostID, r.SourceHostName, r.DestHostName,
		r.DisplayName, r.SourcePathsJSON, r.DestDir, r.Status, r.Phase, archiveInt,
		r.TotalFiles, r.CompletedFiles, r.SkippedSymlinks, r.TotalBytes, r.TransferredBytes,
		r.ConflictPolicy, r.ErrorMsg, r.CheckpointJSON, r.CreatedAt, r.UpdatedAt, r.CompletedAt,
	)
	return err
}

// GetTransfer returns a single transfer record by ID.
func (s *Store) GetTransfer(ctx context.Context, id string) (TransferRecord, bool, error) {
	row := s.readDB.QueryRowContext(ctx, `
		SELECT id, direction, source_host_id, dest_host_id, source_host_name, dest_host_name,
			display_name, source_paths_json, dest_dir, status, phase, archive_mode,
			total_files, completed_files, skipped_symlinks, total_bytes, transferred_bytes,
			conflict_policy, error_msg, checkpoint_json, created_at, updated_at, completed_at
		FROM transfers WHERE id = ?
	`, id)
	r, err := scanTransferRow(row)
	if err == sql.ErrNoRows {
		return TransferRecord{}, false, nil
	}
	if err != nil {
		return TransferRecord{}, false, err
	}
	return r, true, nil
}

// ListTransfers returns all transfers ordered by most recent first.
// If hostID != "", only transfers involving that host (as source or dest) are returned.
func (s *Store) ListTransfers(ctx context.Context, hostID string, limit int) ([]TransferRecord, error) {
	if limit <= 0 {
		limit = 600
	}
	var (
		rows *sql.Rows
		err  error
	)
	if hostID != "" {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, direction, source_host_id, dest_host_id, source_host_name, dest_host_name,
				display_name, source_paths_json, dest_dir, status, phase, archive_mode,
				total_files, completed_files, skipped_symlinks, total_bytes, transferred_bytes,
				conflict_policy, error_msg, checkpoint_json, created_at, updated_at, completed_at
			FROM transfers
			WHERE source_host_id = ? OR dest_host_id = ?
			ORDER BY created_at DESC
			LIMIT ?
		`, hostID, hostID, limit)
	} else {
		rows, err = s.readDB.QueryContext(ctx, `
			SELECT id, direction, source_host_id, dest_host_id, source_host_name, dest_host_name,
				display_name, source_paths_json, dest_dir, status, phase, archive_mode,
				total_files, completed_files, skipped_symlinks, total_bytes, transferred_bytes,
				conflict_policy, error_msg, checkpoint_json, created_at, updated_at, completed_at
			FROM transfers
			ORDER BY created_at DESC
			LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TransferRecord
	for rows.Next() {
		r, err := scanTransferRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteTransfer deletes a transfer task and cascades to its items.
func (s *Store) DeleteTransfer(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM transfers WHERE id = ?`, id)
	return err
}

// ClearCompletedTransfers deletes completed/canceled transfer records.
// If hostID != "", only clears records involving that host.
func (s *Store) ClearCompletedTransfers(ctx context.Context, hostID string) error {
	if hostID != "" {
		_, err := s.db.ExecContext(ctx, `
			DELETE FROM transfers
			WHERE status IN ('completed', 'canceled')
			  AND (source_host_id = ? OR dest_host_id = ?)
		`, hostID, hostID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM transfers WHERE status IN ('completed', 'canceled')`)
	return err
}

// ClearTerminalTransfers deletes all terminal transfer records
// (completed/canceled/failed), optionally scoped to hostID.
func (s *Store) ClearTerminalTransfers(ctx context.Context, hostID string) error {
	if hostID != "" {
		_, err := s.db.ExecContext(ctx, `
			DELETE FROM transfers
			WHERE status IN ('completed', 'canceled', 'failed')
			  AND (source_host_id = ? OR dest_host_id = ?)
		`, hostID, hostID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM transfers WHERE status IN ('completed', 'canceled', 'failed')`)
	return err
}

// ListTransferHistory returns persisted transfer records newest-first,
// optionally scoped to hostID, for queue history inspection.
func (s *Store) ListTransferHistory(ctx context.Context, hostID string, limit int) ([]TransferRecord, error) {
	return s.ListTransfers(ctx, hostID, limit)
}

// PauseInterruptedTransfers marks any non-terminal active transfer tasks as paused
// upon application startup so the user can manually resume them from checkpoints.
func (s *Store) PauseInterruptedTransfers(ctx context.Context) error {
	now := time.Now().UnixMilli()
	_, err := s.db.ExecContext(ctx, `
		UPDATE transfers
		SET status = 'paused', updated_at = ?
		WHERE status IN ('queued', 'scanning', 'packing', 'running', 'extracting')
	`, now)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE transfer_items
		SET status = 'pending'
		WHERE status = 'running'
	`)
	return err
}

// PruneTerminalTransfers keeps at most maxKeep completed/canceled/failed records
// (never evicting active or paused tasks).
func (s *Store) PruneTerminalTransfers(ctx context.Context, maxKeep int) error {
	if maxKeep <= 0 {
		maxKeep = 500
	}
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM transfers
		WHERE id IN (
			SELECT id FROM transfers
			WHERE status IN ('completed', 'canceled', 'failed')
			ORDER BY updated_at DESC
			LIMIT -1 OFFSET ?
		)
	`, maxKeep)
	return err
}

// ReplaceTransferItems atomically replaces the item list for a task.
func (s *Store) ReplaceTransferItems(ctx context.Context, taskID string, items []TransferItemRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM transfer_items WHERE task_id = ?`, taskID); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO transfer_items (
			task_id, rel_path, source_path, dest_path, is_dir, size, mode,
			mod_time_ns, source_etag, transferred_bytes, status, error_msg, checkpoint_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, it := range items {
		isDirInt := 0
		if it.IsDir {
			isDirInt = 1
		}
		cp := it.CheckpointJSON
		if cp == "" {
			cp = "{}"
		}
		st := it.Status
		if st == "" {
			st = "pending"
		}
		if _, err := stmt.ExecContext(ctx,
			taskID, it.RelPath, it.SourcePath, it.DestPath, isDirInt, it.Size, it.Mode,
			it.ModTimeNs, it.SourceETag, it.TransferredBytes, st, it.ErrorMsg, cp,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateTransferItem updates progress/status/checkpoint for a single transfer item.
func (s *Store) UpdateTransferItem(ctx context.Context, it TransferItemRecord) error {
	cp := it.CheckpointJSON
	if cp == "" {
		cp = "{}"
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE transfer_items
		SET dest_path = ?, size = ?, mode = ?, mod_time_ns = ?, source_etag = ?,
			transferred_bytes = ?, status = ?, error_msg = ?, checkpoint_json = ?
		WHERE task_id = ? AND rel_path = ?
	`,
		it.DestPath, it.Size, it.Mode, it.ModTimeNs, it.SourceETag,
		it.TransferredBytes, it.Status, it.ErrorMsg, cp,
		it.TaskID, it.RelPath,
	)
	return err
}

// ListTransferItems returns all items belonging to a transfer task.
func (s *Store) ListTransferItems(ctx context.Context, taskID string) ([]TransferItemRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, task_id, rel_path, source_path, dest_path, is_dir, size, mode,
			mod_time_ns, source_etag, transferred_bytes, status, error_msg, checkpoint_json
		FROM transfer_items
		WHERE task_id = ?
		ORDER BY is_dir DESC, rel_path ASC
	`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TransferItemRecord
	for rows.Next() {
		var it TransferItemRecord
		var isDir int
		if err := rows.Scan(
			&it.ID, &it.TaskID, &it.RelPath, &it.SourcePath, &it.DestPath, &isDir,
			&it.Size, &it.Mode, &it.ModTimeNs, &it.SourceETag, &it.TransferredBytes,
			&it.Status, &it.ErrorMsg, &it.CheckpointJSON,
		); err != nil {
			return nil, err
		}
		it.IsDir = isDir != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

// ListStaleTransferItems returns non-completed items belonging to transfers not updated
// since cutoffMs that carry a non-empty checkpoint (used for 7-day orphan cleanup).
func (s *Store) ListStaleTransferItems(ctx context.Context, cutoffMs int64) ([]struct {
	Task TransferRecord
	Item TransferItemRecord
}, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT
			t.id, t.direction, t.source_host_id, t.dest_host_id, t.source_host_name, t.dest_host_name,
			t.display_name, t.source_paths_json, t.dest_dir, t.status, t.phase, t.archive_mode,
			t.total_files, t.completed_files, t.skipped_symlinks, t.total_bytes, t.transferred_bytes,
			t.conflict_policy, t.error_msg, t.checkpoint_json, t.created_at, t.updated_at, t.completed_at,
			i.id, i.task_id, i.rel_path, i.source_path, i.dest_path, i.is_dir, i.size, i.mode,
			i.mod_time_ns, i.source_etag, i.transferred_bytes, i.status, i.error_msg, i.checkpoint_json
		FROM transfer_items i
		JOIN transfers t ON t.id = i.task_id
		WHERE t.updated_at < ?
		  AND i.status != 'completed'
		  AND i.checkpoint_json != ''
		  AND i.checkpoint_json != '{}'
	`, cutoffMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []struct {
		Task TransferRecord
		Item TransferItemRecord
	}
	for rows.Next() {
		var row struct {
			Task TransferRecord
			Item TransferItemRecord
		}
		var archiveInt, isDir int
		if err := rows.Scan(
			&row.Task.ID, &row.Task.Direction, &row.Task.SourceHostID, &row.Task.DestHostID,
			&row.Task.SourceHostName, &row.Task.DestHostName, &row.Task.DisplayName,
			&row.Task.SourcePathsJSON, &row.Task.DestDir, &row.Task.Status, &row.Task.Phase,
			&archiveInt, &row.Task.TotalFiles, &row.Task.CompletedFiles, &row.Task.SkippedSymlinks,
			&row.Task.TotalBytes, &row.Task.TransferredBytes, &row.Task.ConflictPolicy,
			&row.Task.ErrorMsg, &row.Task.CheckpointJSON, &row.Task.CreatedAt, &row.Task.UpdatedAt,
			&row.Task.CompletedAt,
			&row.Item.ID, &row.Item.TaskID, &row.Item.RelPath, &row.Item.SourcePath,
			&row.Item.DestPath, &isDir, &row.Item.Size, &row.Item.Mode, &row.Item.ModTimeNs,
			&row.Item.SourceETag, &row.Item.TransferredBytes, &row.Item.Status,
			&row.Item.ErrorMsg, &row.Item.CheckpointJSON,
		); err != nil {
			return nil, err
		}
		row.Task.ArchiveMode = archiveInt != 0
		row.Item.IsDir = isDir != 0
		out = append(out, row)
	}
	return out, rows.Err()
}

// GetMetaValue reads a key from schema_meta.
func (s *Store) GetMetaValue(ctx context.Context, key string) (string, bool, error) {
	var val string
	err := s.readDB.QueryRowContext(ctx, `SELECT value FROM schema_meta WHERE key = ?`, key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

// SetMetaValue writes a key-value pair into schema_meta.
func (s *Store) SetMetaValue(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO schema_meta(key, value) VALUES(?, ?)`, key, value)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTransferRow(sc rowScanner) (TransferRecord, error) {
	var r TransferRecord
	var archiveInt int
	err := sc.Scan(
		&r.ID, &r.Direction, &r.SourceHostID, &r.DestHostID, &r.SourceHostName, &r.DestHostName,
		&r.DisplayName, &r.SourcePathsJSON, &r.DestDir, &r.Status, &r.Phase, &archiveInt,
		&r.TotalFiles, &r.CompletedFiles, &r.SkippedSymlinks, &r.TotalBytes, &r.TransferredBytes,
		&r.ConflictPolicy, &r.ErrorMsg, &r.CheckpointJSON, &r.CreatedAt, &r.UpdatedAt, &r.CompletedAt,
	)
	if err != nil {
		return TransferRecord{}, fmt.Errorf("scan transfer: %w", err)
	}
	r.ArchiveMode = archiveInt != 0
	return r, nil
}

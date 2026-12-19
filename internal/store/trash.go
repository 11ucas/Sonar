package store

import (
	"context"
	"time"

	"github.com/11ucas/sonar/internal/trash"
)

// UpsertTrashRecord stores or replaces the original-location mapping for a trashed item.
func (s *Store) UpsertTrashRecord(ctx context.Context, rec trash.Record) error {
	isDir := 0
	if rec.IsDir {
		isDir = 1
	}
	var deletedAtNs int64
	if !rec.DeletedAt.IsZero() {
		deletedAtNs = rec.DeletedAt.UnixNano()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO trash_records(trash_path, original_path, deleted_at, size, is_dir)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(trash_path) DO UPDATE SET
			original_path = excluded.original_path,
			deleted_at = excluded.deleted_at,
			size = excluded.size,
			is_dir = excluded.is_dir
	`, rec.TrashPath, rec.OriginalPath, deletedAtNs, rec.Size, isDir)
	return err
}

// ListTrashRecords returns all persisted trash restore mappings.
func (s *Store) ListTrashRecords(ctx context.Context) ([]trash.Record, error) {
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT trash_path, original_path, deleted_at, size, is_dir
		FROM trash_records
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []trash.Record
	for rows.Next() {
		var rec trash.Record
		var deletedAtNs int64
		var isDir int
		if err := rows.Scan(&rec.TrashPath, &rec.OriginalPath, &deletedAtNs, &rec.Size, &isDir); err != nil {
			return nil, err
		}
		if deletedAtNs != 0 {
			rec.DeletedAt = time.Unix(0, deletedAtNs)
		}
		rec.IsDir = isDir == 1
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteTrashRecords removes persisted metadata for the given trash paths.
func (s *Store) DeleteTrashRecords(ctx context.Context, trashPaths []string) error {
	if len(trashPaths) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `DELETE FROM trash_records WHERE trash_path = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range trashPaths {
		if _, err := stmt.ExecContext(ctx, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearTrashRecords removes every persisted trash restore mapping.
func (s *Store) ClearTrashRecords(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM trash_records`)
	return err
}

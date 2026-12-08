package store

import (
	"context"
	"path/filepath"
	"strings"
	"time"
)

// RecentOpenRecord represents an explicitly opened file tracked by Sonar.
type RecentOpenRecord struct {
	HostID   string
	Path     string
	OpenedAt time.Time
}

// RecordFileOpen records or updates the last-opened timestamp (Unix nanoseconds)
// for a file on hostID. Existing newer timestamps are preserved.
func (s *Store) RecordFileOpen(ctx context.Context, hostID, path string, at time.Time) error {
	if s == nil || hostID == "" || strings.TrimSpace(path) == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now()
	}
	clean := filepath.Clean(path)
	ns := at.UnixNano()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO recent_opens(host_id, path, opened_at)
		VALUES(?, ?, ?)
		ON CONFLICT(host_id, path) DO UPDATE SET
			opened_at = MAX(recent_opens.opened_at, excluded.opened_at)
	`, hostID, clean, ns)
	return err
}

// ListRecentOpens returns recently opened file records on hostID with
// opened_at >= since, ordered newest-first.
func (s *Store) ListRecentOpens(ctx context.Context, hostID string, since time.Time, limit int) ([]RecentOpenRecord, error) {
	if s == nil || hostID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	sinceNs := int64(0)
	if !since.IsZero() {
		sinceNs = since.UnixNano()
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT host_id, path, opened_at
		FROM recent_opens
		WHERE host_id = ? AND opened_at >= ?
		ORDER BY opened_at DESC, path ASC
		LIMIT ?
	`, hostID, sinceNs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RecentOpenRecord
	for rows.Next() {
		var rec RecentOpenRecord
		var openedNs int64
		if err := rows.Scan(&rec.HostID, &rec.Path, &openedNs); err != nil {
			return nil, err
		}
		rec.OpenedAt = time.Unix(0, openedNs)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteRecentOpen removes a single tracked open record or directory subtree.
func (s *Store) DeleteRecentOpen(ctx context.Context, hostID, path string) error {
	if s == nil || hostID == "" || strings.TrimSpace(path) == "" {
		return nil
	}
	clean := filepath.Clean(path)
	trimmed := strings.TrimRight(clean, `/\`)
	slashPrefix := trimmed + "/"
	backslashPrefix := trimmed + `\`
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM recent_opens
		WHERE host_id = ? AND (path = ? OR substr(path, 1, length(?)) = ? OR substr(path, 1, length(?)) = ?)
	`, hostID, clean, slashPrefix, slashPrefix, backslashPrefix, backslashPrefix)
	return err
}

// RenameRecentOpen updates tracked open records after a file or directory is renamed/moved.
func (s *Store) RenameRecentOpen(ctx context.Context, hostID, oldPath, newPath string) error {
	if s == nil || hostID == "" || strings.TrimSpace(oldPath) == "" || strings.TrimSpace(newPath) == "" {
		return nil
	}
	oldClean := filepath.Clean(oldPath)
	newClean := filepath.Clean(newPath)
	if oldClean == newClean {
		return nil
	}
	var openedNs int64
	err := s.db.QueryRowContext(ctx, `SELECT opened_at FROM recent_opens WHERE host_id = ? AND path = ?`, hostID, oldClean).Scan(&openedNs)
	if err == nil {
		tx, txErr := s.db.BeginTx(ctx, nil)
		if txErr != nil {
			return txErr
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `DELETE FROM recent_opens WHERE host_id = ? AND path = ?`, hostID, oldClean); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO recent_opens(host_id, path, opened_at)
			VALUES(?, ?, ?)
			ON CONFLICT(host_id, path) DO UPDATE SET
				opened_at = MAX(recent_opens.opened_at, excluded.opened_at)
		`, hostID, newClean, openedNs); err != nil {
			return err
		}
		return tx.Commit()
	}
	return nil
}

// PruneRecentOpens deletes tracked open records strictly older than before.
func (s *Store) PruneRecentOpens(ctx context.Context, before time.Time) error {
	if s == nil || before.IsZero() {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM recent_opens WHERE opened_at < ?`, before.UnixNano())
	return err
}

package store

import (
	"context"
	"database/sql"
	"strings"
)

// Space kinds.
const (
	SpaceKindRef     = "ref"
	SpaceKindManaged = "managed"
)

// SpaceRecord mirrors a row in the space_items table. Times are Unix nanoseconds.
type SpaceRecord struct {
	ID        string
	HostID    string
	Path      string
	Name      string
	IsDir     bool
	Kind      string
	AddedAt   int64
	ExpiresAt int64
}

// InsertSpaceItem inserts a staging-space item, ignoring duplicates with the same
// host, path and kind. It reports whether a new row was created.
func (s *Store) InsertSpaceItem(ctx context.Context, rec SpaceRecord) (bool, error) {
	if s == nil {
		return false, nil
	}
	isDir := 0
	if rec.IsDir {
		isDir = 1
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO space_items(id, host_id, path, name, is_dir, kind, added_at, expires_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.HostID, rec.Path, rec.Name, isDir, rec.Kind, rec.AddedAt, rec.ExpiresAt)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListSpaceItems returns all staging-space items, newest first.
func (s *Store) ListSpaceItems(ctx context.Context) ([]SpaceRecord, error) {
	if s == nil {
		return nil, nil
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, host_id, path, name, is_dir, kind, added_at, expires_at
		FROM space_items
		ORDER BY added_at DESC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSpaceRecords(rows)
}

func scanSpaceRecords(rows *sql.Rows) ([]SpaceRecord, error) {
	var out []SpaceRecord
	for rows.Next() {
		var rec SpaceRecord
		var isDir int
		if err := rows.Scan(&rec.ID, &rec.HostID, &rec.Path, &rec.Name, &isDir, &rec.Kind, &rec.AddedAt, &rec.ExpiresAt); err != nil {
			return nil, err
		}
		rec.IsDir = isDir != 0
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteSpaceItems deletes the given item ids and returns the rows that existed.
func (s *Store) DeleteSpaceItems(ctx context.Context, ids []string) ([]SpaceRecord, error) {
	if s == nil || len(ids) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, host_id, path, name, is_dir, kind, added_at, expires_at
		FROM space_items WHERE id IN (`+placeholders+`)
	`, args...)
	if err != nil {
		return nil, err
	}
	deleted, err := scanSpaceRecords(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM space_items WHERE id IN (`+placeholders+`)`, args...); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return deleted, nil
}

// DeleteExpiredSpaceItems deletes items whose expiry is at or before nowNs.
func (s *Store) DeleteExpiredSpaceItems(ctx context.Context, nowNs int64) ([]SpaceRecord, error) {
	if s == nil {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT id, host_id, path, name, is_dir, kind, added_at, expires_at
		FROM space_items WHERE expires_at <= ?
	`, nowNs)
	if err != nil {
		return nil, err
	}
	deleted, err := scanSpaceRecords(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(deleted) == 0 {
		return nil, tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM space_items WHERE expires_at <= ?`, nowNs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return deleted, nil
}

// RemapSpaceRefs updates reference items after a move or rename on hostID.
// The moved path itself gets newName; descendant references keep their names.
// Colliding destination references are replaced by the moved item.
func (s *Store) RemapSpaceRefs(ctx context.Context, hostID, oldPath, newPath, newName string, isDir bool) error {
	if s == nil || hostID == "" || oldPath == "" || newPath == "" || oldPath == newPath {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `
		SELECT id, path, name FROM space_items
		WHERE host_id = ? AND kind = ? AND (path = ? OR substr(path, 1, ?) = ? OR substr(path, 1, ?) = ?)
	`, hostID, SpaceKindRef, oldPath, len(oldPath)+1, oldPath+"/", len(oldPath)+1, oldPath+`\`)
	if err != nil {
		return err
	}
	type row struct{ id, path, name string }
	var matched []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.path, &r.name); err != nil {
			rows.Close()
			return err
		}
		if r.path == oldPath || (isDir && (strings.HasPrefix(r.path, oldPath+"/") || strings.HasPrefix(r.path, oldPath+`\`))) {
			matched = append(matched, r)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range matched {
		target := newPath
		name := newName
		if r.path != oldPath {
			target = newPath + r.path[len(oldPath):]
			name = r.name
		}
		// Replace any existing reference at the destination path.
		if _, err := tx.ExecContext(ctx, `DELETE FROM space_items WHERE host_id = ? AND kind = ? AND path = ? AND id <> ?`, hostID, SpaceKindRef, target, r.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE space_items SET path = ?, name = ? WHERE id = ?`, target, name, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

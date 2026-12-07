package store

import (
	"context"
	"math"
	"strings"
	"time"
)

// SearchKnownFiles reads the user-facing catalog independently of the legacy
// path snapshot. Empty searches use the much smaller visit history.
func (s *Store) SearchKnownFiles(ctx context.Context, host, category string, exact, tags bool) ([]FileRecord, error) {
	if !tags {
		rows, err := s.readDB.QueryContext(ctx, `
			SELECT path FROM frecency WHERE host_id = ?
			ORDER BY score * pow(0.5, MAX(0, ? - last_visit_at) / 604800.0) DESC LIMIT 400
		`, host, time.Now().Unix())
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var records []FileRecord
		for rows.Next() {
			r := FileRecord{HostID: host}
			if err := rows.Scan(&r.Path); err != nil {
				return nil, err
			}
			records = append(records, r)
		}
		return records, rows.Err()
	}
	cmp := " = ?"
	value := category
	if !exact {
		cmp = " LIKE ? ESCAPE '\\'"
		value = "%" + escapeLikePattern(category) + "%"
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT f.id, f.path, f.name, f.is_dir, f.size, f.category_id,
		       COALESCE((SELECT GROUP_CONCAT(t.tag, ',') FROM file_tags t WHERE t.file_id = f.id), '')
		FROM files f WHERE f.host_id = ? AND (
			(f.category_id != '' AND LOWER(f.category_id)`+cmp+`) OR
			EXISTS(SELECT 1 FROM file_tags t WHERE t.file_id = f.id AND LOWER(t.tag)`+cmp+`) OR
			EXISTS(SELECT 1 FROM file_native_tags n WHERE n.file_id = f.id AND n.tag_key`+cmp+`)
		) ORDER BY f.id
	`, host, value, value, value)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []FileRecord
	var ids []int64
	for rows.Next() {
		r := FileRecord{HostID: host}
		var tagList string
		if err := rows.Scan(&r.ID, &r.Path, &r.Name, &r.IsDir, &r.Size, &r.CategoryID, &tagList); err != nil {
			return nil, err
		}
		if tagList != "" {
			r.Tags = strings.Split(tagList, ",")
		}
		records = append(records, r)
		ids = append(ids, r.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	native, err := s.loadNativeTagsForIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range records {
		records[i].NativeTags = native[records[i].ID]
	}
	return records, nil
}

func (s *Store) LoadCandidateFrecency(ctx context.Context, records []FileRecord) (map[string]float64, error) {
	out := make(map[string]float64)
	now := time.Now().Unix()
	for start := 0; start < len(records); start += 200 {
		batch := records[start:min(start+200, len(records))]
		args := make([]any, 0, 2*len(batch))
		for _, record := range batch {
			args = append(args, record.HostID, record.Path)
		}
		query := `SELECT host_id, path, score, last_visit_at FROM frecency WHERE (host_id, path) IN (VALUES ` +
			strings.TrimSuffix(strings.Repeat("(?,?),", len(batch)), ",") + ")"
		rows, err := s.readDB.QueryContext(ctx, query, args...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var host, path string
			var score float64
			var last int64
			if err := rows.Scan(&host, &path, &score, &last); err != nil {
				rows.Close()
				return out, err
			}
			out[host+"\x00"+path] = score * math.Pow(0.5, float64(max(0, now-last))/604800)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

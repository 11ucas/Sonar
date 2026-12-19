package trash

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Service combines a platform backend with the persisted restore mapping store.
type Service struct {
	backend Backend
	records RecordStore
}

// NewService builds a trash service for an explicit backend and record store.
func NewService(backend Backend, records RecordStore) *Service {
	return &Service{backend: backend, records: records}
}

// NewLocalService builds the default platform service for the current OS.
func NewLocalService(records RecordStore) *Service {
	return NewService(newLocalBackend(), records)
}

func normalizeRecordKey(p string) string {
	clean := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

// List enumerates trash items, merging persisted original-path metadata and
// sorting newest deleted items first.
func (s *Service) List(ctx context.Context) ([]Item, error) {
	if s == nil || s.backend == nil {
		return nil, nil
	}
	items, err := s.backend.List(ctx)
	if err != nil {
		return nil, err
	}
	var recByPath map[string]Record
	if s.records != nil && len(items) > 0 {
		if recs, recErr := s.records.ListTrashRecords(ctx); recErr == nil {
			recByPath = make(map[string]Record, len(recs))
			for _, rec := range recs {
				recByPath[normalizeRecordKey(rec.TrashPath)] = rec
			}
		}
	}
	for i := range items {
		it := &items[i]
		if strings.TrimSpace(it.TrashPath) == "" {
			continue
		}
		if it.ID == "" {
			it.ID = it.TrashPath
		}
		if it.Name == "" {
			if it.OriginalPath != "" {
				it.Name = filepath.Base(strings.ReplaceAll(it.OriginalPath, "\\", "/"))
			}
			if it.Name == "" {
				it.Name = filepath.Base(it.TrashPath)
			}
		}
		if rec, ok := recByPath[normalizeRecordKey(it.TrashPath)]; ok {
			if strings.TrimSpace(it.OriginalPath) == "" {
				it.OriginalPath = rec.OriginalPath
			}
			if it.DeletedAt.IsZero() {
				it.DeletedAt = rec.DeletedAt
			}
			if it.Size == 0 && rec.Size > 0 {
				it.Size = rec.Size
			}
			if rec.IsDir {
				it.IsDir = true
			}
		}
		if it.DeletedAt.IsZero() {
			if fi, statErr := os.Lstat(it.TrashPath); statErr == nil {
				it.DeletedAt = fi.ModTime()
			}
		}
		if strings.TrimSpace(it.OriginalPath) == "" {
			it.Restorable = false
			it.Reason = ReasonUnknownOrigin
		} else if it.Reason == ReasonMissingData || !pathExists(it.TrashPath) {
			it.Restorable = false
			if it.Reason == "" {
				it.Reason = ReasonMissingData
			}
		} else {
			it.Restorable = true
			it.Reason = ReasonNone
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].DeletedAt.Equal(items[j].DeletedAt) {
			return items[i].DeletedAt.After(items[j].DeletedAt)
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	return items, nil
}

// RecordTrashed persists the original location for an item just moved to trash.
func (s *Service) RecordTrashed(ctx context.Context, originalPath, trashedPath string) {
	if s == nil || s.records == nil {
		return
	}
	trashedPath = strings.TrimSpace(trashedPath)
	if trashedPath == "" {
		return
	}
	trashedPath = filepath.Clean(trashedPath)
	rec := Record{
		TrashPath:    trashedPath,
		OriginalPath: filepath.Clean(originalPath),
		DeletedAt:    time.Now(),
	}
	if fi, err := os.Lstat(trashedPath); err == nil {
		rec.Size = fi.Size()
		rec.IsDir = fi.IsDir()
	}
	_ = s.records.UpsertTrashRecord(ctx, rec)
}

func (s *Service) lookupRecord(ctx context.Context, trashPath string) (Record, bool) {
	if s == nil || s.records == nil || trashPath == "" {
		return Record{}, false
	}
	recs, err := s.records.ListTrashRecords(ctx)
	if err != nil {
		return Record{}, false
	}
	want := normalizeRecordKey(trashPath)
	for _, rec := range recs {
		if normalizeRecordKey(rec.TrashPath) == want {
			return rec, true
		}
	}
	return Record{}, false
}

// RestoreItems restores each item to its original location. Conflicting targets
// are renamed instead of overwritten, and missing original directories are recreated.
func (s *Service) RestoreItems(ctx context.Context, items []Item) []RestoreResult {
	results := make([]RestoreResult, 0, len(items))
	var restored []string
	for _, it := range items {
		res := s.restoreOne(ctx, it)
		if res.Err == nil && res.DestPath != "" {
			restored = append(restored, it.TrashPath)
		}
		results = append(results, res)
	}
	if len(restored) > 0 && s.records != nil {
		_ = s.records.DeleteTrashRecords(ctx, restored)
	}
	return results
}

func (s *Service) restoreOne(ctx context.Context, it Item) RestoreResult {
	res := RestoreResult{Item: it}
	if err := ctx.Err(); err != nil {
		res.Err = err
		return res
	}
	if strings.TrimSpace(it.TrashPath) == "" || !pathExists(it.TrashPath) {
		res.Err = fmt.Errorf("%w: %s", ErrMissingData, it.Name)
		return res
	}
	if strings.TrimSpace(it.OriginalPath) == "" {
		if rec, ok := s.lookupRecord(ctx, it.TrashPath); ok {
			it.OriginalPath = rec.OriginalPath
			if it.DeletedAt.IsZero() {
				it.DeletedAt = rec.DeletedAt
			}
		}
	}
	res.Item = it
	if strings.TrimSpace(it.OriginalPath) == "" {
		res.Err = ErrNoOriginalPath
		return res
	}
	original := filepath.Clean(it.OriginalPath)
	parent := filepath.Dir(original)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		res.Err = fmt.Errorf("%w: %w", ErrOriginalUnavailable, err)
		return res
	}
	dest, renamed := UniqueRestorePath(original, it.IsDir)
	if err := movePath(it.TrashPath, dest); err != nil {
		res.Err = err
		return res
	}
	if strings.TrimSpace(it.InfoPath) != "" {
		_ = os.Remove(it.InfoPath)
	}
	res.DestPath = dest
	res.Renamed = renamed
	return res
}

// DeleteItems permanently deletes trashed data, metadata sidecars, and persisted records.
func (s *Service) DeleteItems(ctx context.Context, items []Item) error {
	var firstErr error
	var removedPaths []string
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		if strings.TrimSpace(it.TrashPath) != "" {
			if err := os.RemoveAll(it.TrashPath); err != nil && firstErr == nil {
				firstErr = err
			} else if err == nil {
				removedPaths = append(removedPaths, it.TrashPath)
			}
		}
		if strings.TrimSpace(it.InfoPath) != "" {
			if err := os.Remove(it.InfoPath); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
		}
	}
	if len(removedPaths) > 0 && s != nil && s.records != nil {
		_ = s.records.DeleteTrashRecords(ctx, removedPaths)
	}
	return firstErr
}

// Empty permanently removes every item currently in the trash.
func (s *Service) Empty(ctx context.Context) (int, error) {
	items, err := s.List(ctx)
	if err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}
	var firstErr error
	removed := 0
	var removedPaths []string
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		if strings.TrimSpace(it.TrashPath) != "" {
			if err := os.RemoveAll(it.TrashPath); err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				removed++
				removedPaths = append(removedPaths, it.TrashPath)
			}
		}
		if strings.TrimSpace(it.InfoPath) != "" {
			if err := os.Remove(it.InfoPath); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
		}
	}
	if s != nil && s.records != nil {
		if firstErr == nil {
			_ = s.records.ClearTrashRecords(ctx)
		} else if len(removedPaths) > 0 {
			_ = s.records.DeleteTrashRecords(ctx, removedPaths)
		}
	}
	return removed, firstErr
}

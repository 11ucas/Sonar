package ai

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

type ClassificationScan struct {
	Scanned    int
	Classified int
	Skipped    int
	Failed     int
}

// ClassifyDirectories enumerates the user's requested directories directly.
func (s *Service) ClassifyDirectories(ctx context.Context, roots []string) (ClassificationScan, error) {
	cfg := s.Config()
	if len(roots) == 0 {
		roots = cfg.ContentRoots
	}
	roots = s.filterRoots(roots)
	var result ClassificationScan
	if len(roots) == 0 {
		return result, nil
	}
	cats, err := s.store.ListCategories(ctx)
	if err != nil {
		return result, err
	}

	local := string(provider.LocalHostID)
	ignore := config.DefaultIgnoreNames()
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.lastRunAt = time.Now()
		s.mu.Unlock()
		s.notify()
	}()
	var walkErr error
	for _, root := range roots {
		root, err := filepath.Abs(root)
		if err != nil {
			walkErr = err
			continue
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				result.Failed++
				walkErr = err
				return nil
			}
			if entry.IsDir() {
				if s.isExcludedPath(path) {
					return filepath.SkipDir
				}
				if path != root && slices.Contains(ignore, entry.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if s.isExcludedPath(path) || !entry.Type().IsRegular() || icloud.IsCloudOnlyPath(path) {
				result.Skipped++
				return nil
			}
			result.Scanned++
			info, err := entry.Info()
			if err != nil {
				result.Failed++
				return nil
			}
			rec := store.FileRecord{HostID: local, Path: path, ParentPath: filepath.Dir(path), Name: entry.Name(),
				Ext: strings.ToLower(filepath.Ext(path)), Size: info.Size(), ModTimeNs: info.ModTime().UnixNano(), IndexedAt: time.Now().Unix()}
			rec.ID, err = s.store.EnsureFile(ctx, rec)
			if err != nil {
				result.Failed++
				return nil
			}
			meta, _, err := s.store.GetFileAIMeta(ctx, local, path)
			if err != nil || meta.IsLocked {
				result.Skipped++
				return nil
			}
			status, _ := s.classifyOne(ctx, cfg, cats, rec.ID, local, path, rec.Name, rec.Ext)
			switch status {
			case "done":
				result.Classified++
			case "failed":
				result.Failed++
			default:
				result.Skipped++
			}
			return nil
		})
		if err != nil {
			return result, err
		}
	}
	return result, walkErr
}

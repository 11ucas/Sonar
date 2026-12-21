package recent

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	walkMaxDepth   = 6
	walkMaxEntries = 25000
)

// collectDirectRootCandidates scans files directly under each root. Spotlight
// scopes for Added/Modified exclude the root itself (so ignored top-level
// directories like Library are never indexed), so these root-level files are
// handled with a cheap directory read instead.
func collectDirectRootCandidates(kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, isDarwin bool) []candidate {
	if kind != TabAdded && kind != TabModified {
		return nil
	}
	var out []candidate
	for _, rawRoot := range roots {
		root := filepath.Clean(rawRoot)
		if root == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if _, ignored := ignoreNames[name]; ignored {
				continue
			}
			if isDarwin && strings.HasSuffix(strings.ToLower(name), ".app") {
				continue
			}
			info, err := entry.Info()
			if err != nil || info.IsDir() {
				continue
			}
			path := filepath.Join(root, name)
			var ts time.Time
			switch kind {
			case TabAdded:
				ts = fileAddedOrBirthTime(path, info)
			case TabModified:
				ts = info.ModTime()
			}
			if ts.IsZero() || (!since.IsZero() && ts.Before(since)) {
				continue
			}
			out = append(out, candidate{
				Path:      path,
				Timestamp: ts,
			})
		}
	}
	return out
}

// walkRecentFiles performs a bounded directory walk over roots to collect files
// added or modified since `since`, respecting ignoreNames, hidden paths, and depth/entry budgets.
func walkRecentFiles(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	isDarwin := runtime.GOOS == "darwin"
	visited := 0
	var out []candidate

	for _, rawRoot := range roots {
		root := filepath.Clean(rawRoot)
		if root == "" {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if path == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if _, ignored := ignoreNames[name]; ignored {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if isDarwin && strings.HasSuffix(strings.ToLower(name), ".app") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return nil
			}
			depth := strings.Count(filepath.ToSlash(rel), "/") + 1
			if d.IsDir() {
				if depth > walkMaxDepth {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			visited++
			if visited > walkMaxEntries {
				return fs.SkipAll
			}
			info, infoErr := d.Info()
			if infoErr != nil || info.IsDir() {
				return nil
			}
			var ts time.Time
			switch kind {
			case TabAdded:
				ts = fileAddedOrBirthTime(path, info)
			case TabModified:
				ts = info.ModTime()
			default:
				return nil
			}
			if ts.IsZero() || (!since.IsZero() && ts.Before(since)) {
				return nil
			}
			out = append(out, candidate{
				Path:      path,
				Timestamp: ts,
			})
			return nil
		})
		if err != nil && err != fs.SkipAll && ctx.Err() != nil {
			return out, ctx.Err()
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.After(out[j].Timestamp)
		}
		return out[i].Path < out[j].Path
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

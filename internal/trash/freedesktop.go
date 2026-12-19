package trash

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FreeDesktopTrashInfo mirrors the fields of a FreeDesktop .trashinfo file.
type FreeDesktopTrashInfo struct {
	Path         string
	DeletionDate time.Time
}

// ParseTrashInfo parses a FreeDesktop trash info file body.
func ParseTrashInfo(data []byte) (FreeDesktopTrashInfo, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	section := ""
	var rawPath, rawDate string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = trimmed[1 : len(trimmed)-1]
			continue
		}
		if section != "Trash Info" {
			continue
		}
		key, value, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Path":
			rawPath = strings.TrimSpace(value)
		case "DeletionDate":
			rawDate = strings.TrimSpace(value)
		}
	}
	if rawPath == "" {
		return FreeDesktopTrashInfo{}, errors.New("trash: freeDesktop info missing Path")
	}
	decoded, err := url.PathUnescape(rawPath)
	if err != nil {
		return FreeDesktopTrashInfo{}, fmt.Errorf("trash: decode freeDesktop Path: %w", err)
	}
	var deletedAt time.Time
	if rawDate != "" {
		if t, parseErr := time.ParseInLocation("2006-01-02T15:04:05", rawDate, time.Local); parseErr == nil {
			deletedAt = t
		} else if t, parseErr := time.Parse(time.RFC3339, rawDate); parseErr == nil {
			deletedAt = t
		}
	}
	return FreeDesktopTrashInfo{Path: decoded, DeletionDate: deletedAt}, nil
}

// FormatTrashInfo renders a FreeDesktop trash info file with URL-escaped path.
func FormatTrashInfo(originalPath string, deletedAt time.Time) []byte {
	escaped := (&url.URL{Path: originalPath}).EscapedPath()
	if escaped == "" {
		escaped = url.PathEscape(originalPath)
	}
	if deletedAt.IsZero() {
		deletedAt = time.Now()
	}
	return []byte(fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", escaped, deletedAt.Format("2006-01-02T15:04:05")))
}

// FreeDesktopTrashRoot returns the FreeDesktop home Trash root directory (~/.local/share/Trash).
func FreeDesktopTrashRoot(homeDir string) string {
	dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if dataHome == "" {
		home := strings.TrimSpace(homeDir)
		if home == "" {
			home, _ = os.UserHomeDir()
		}
		if home == "" {
			return ""
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dataHome, "Trash")
}

// FreeDesktopBackend lists a FreeDesktop Trash root (home trash or a volume trash).
type FreeDesktopBackend struct {
	TrashRoot string
	TopDir    string
}

// NewFreeDesktopBackendForHome creates a backend for the home Trash directory.
func NewFreeDesktopBackendForHome(homeDir string) *FreeDesktopBackend {
	root := FreeDesktopTrashRoot(homeDir)
	if root == "" {
		return &FreeDesktopBackend{}
	}
	return &FreeDesktopBackend{TrashRoot: root}
}

// List enumerates info/*.trashinfo entries under the FreeDesktop Trash root.
func (b *FreeDesktopBackend) List(ctx context.Context) ([]Item, error) {
	if b == nil || strings.TrimSpace(b.TrashRoot) == "" {
		return nil, nil
	}
	infoDir := filepath.Join(b.TrashRoot, "info")
	filesDir := filepath.Join(b.TrashRoot, "files")
	entries, err := os.ReadDir(infoDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Item
	for _, de := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if de.IsDir() {
			continue
		}
		name, ok := strings.CutSuffix(de.Name(), ".trashinfo")
		if !ok || name == "" {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(infoDir, de.Name()))
		if readErr != nil {
			continue
		}
		info, parseErr := ParseTrashInfo(raw)
		if parseErr != nil {
			continue
		}
		dataPath := filepath.Join(filesDir, name)
		item := Item{
			ID:        name,
			TrashPath: dataPath,
			InfoPath:  filepath.Join(infoDir, de.Name()),
			DeletedAt: info.DeletionDate,
		}
		if filepath.IsAbs(info.Path) {
			item.OriginalPath = filepath.Clean(info.Path)
		} else if b.TopDir != "" {
			item.OriginalPath = filepath.Clean(filepath.Join(b.TopDir, info.Path))
		}
		if item.OriginalPath != "" {
			item.Name = filepath.Base(item.OriginalPath)
		}
		if item.Name == "" {
			item.Name = name
		}
		if fi, statErr := os.Lstat(dataPath); statErr != nil {
			item.Reason = ReasonMissingData
			item.Restorable = false
		} else {
			item.IsDir = fi.IsDir()
			item.Size = fi.Size()
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
	return out, nil
}

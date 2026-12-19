package trash

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// MacBackend lists the contents of ~/.Trash. macOS does not store original paths
// in the trash itself, so origin metadata is merged from the persisted RecordStore.
type MacBackend struct {
	TrashDir string
}

// List enumerates files and folders in the configured Trash directory.
func (b *MacBackend) List(ctx context.Context) ([]Item, error) {
	if b == nil || strings.TrimSpace(b.TrashDir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(b.TrashDir)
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
		name := de.Name()
		if name == ".DS_Store" || name == ".localized" {
			continue
		}
		full := filepath.Join(b.TrashDir, name)
		info, statErr := os.Lstat(full)
		if statErr != nil {
			continue
		}
		item := Item{
			ID:        name,
			Name:      name,
			TrashPath: full,
			IsDir:     info.IsDir(),
			Size:      info.Size(),
			DeletedAt: info.ModTime(),
			Reason:    ReasonUnknownOrigin,
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if target, linkErr := os.Stat(full); linkErr == nil {
				item.IsDir = target.IsDir()
				item.Size = target.Size()
			}
		}
		out = append(out, item)
	}
	return out, nil
}

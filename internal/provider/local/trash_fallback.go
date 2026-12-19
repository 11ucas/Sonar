package local

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
)

// uniqueTrashDestination returns a free destination path inside dir.
func uniqueTrashDestination(dir, base string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, base)
	if !pathExistsLocal(dst) {
		return dst, nil
	}
	for n := 1; ; n++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s_%d", base, time.Now().UnixNano()+int64(n)))
		if !pathExistsLocal(cand) {
			return cand, nil
		}
	}
}

func pathExistsLocal(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// moveToFreeDesktopTrash moves src into a FreeDesktop Trash root, writing a
// properly URL-escaped .trashinfo sidecar. When topDir is non-empty the stored
// Path is relative to that volume top directory (FreeDesktop spec).
func moveToFreeDesktopTrash(root, topDir, src string) (string, error) {
	if root == "" {
		return "", provider.ErrTrashUnavailable
	}
	filesDir := filepath.Join(root, "files")
	infoDir := filepath.Join(root, "info")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Base(src)
	dst, err := uniqueTrashDestination(filesDir, base)
	if err != nil {
		return "", err
	}
	recordedPath := src
	if topDir != "" {
		if rel, relErr := filepath.Rel(topDir, src); relErr == nil && rel != ".." && !filepath.IsAbs(rel) {
			recordedPath = rel
		}
	}
	infoPath := filepath.Join(infoDir, filepath.Base(dst)+".trashinfo")
	if err := os.WriteFile(infoPath, trash.FormatTrashInfo(recordedPath, time.Now()), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(src, dst); err != nil {
		_ = os.Remove(infoPath)
		return "", err
	}
	return dst, nil
}

func volumeTopDir(dir string) (string, bool) {
	dir = filepath.Clean(dir)
	dev, ok := pathDevice(dir)
	if !ok {
		return "", false
	}
	for dir != "/" && dir != "." {
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		pdev, ok := pathDevice(parent)
		if !ok {
			return "", false
		}
		if pdev != dev {
			return dir, true
		}
		dir = parent
	}
	return dir, true
}

func sonarUserTrashRoot() string {
	if cache, err := os.UserCacheDir(); err == nil && cache != "" {
		return filepath.Join(cache, "Sonar", "Trash")
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "Sonar", "Trash")
}

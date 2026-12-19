//go:build linux

package local

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
)

func isCrossDeviceErr(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

func pathDevice(p string) (uint64, bool) {
	var st syscall.Stat_t
	if err := syscall.Stat(p, &st); err != nil {
		return 0, false
	}
	return uint64(st.Dev), true
}

func fallbackTrash(src string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", provider.ErrTrashUnavailable
	}
	root := trash.FreeDesktopTrashRoot(home)
	dst, err := moveToFreeDesktopTrash(root, "", src)
	if err == nil || !isCrossDeviceErr(err) {
		return dst, err
	}
	if top, ok := volumeTopDir(filepath.Dir(src)); ok {
		if dst, ok := moveToLinuxVolumeTrash(top, src); ok {
			return dst, nil
		}
	}
	return "", fmt.Errorf("%w: %v", provider.ErrTrashCrossVolume, err)
}

func moveToLinuxVolumeTrash(top, src string) (string, bool) {
	uid := fmt.Sprintf("%d", os.Getuid())
	var candidates []string
	dotTrash := filepath.Join(top, ".Trash")
	if fi, err := os.Stat(dotTrash); err == nil && fi.IsDir() {
		candidates = append(candidates, filepath.Join(dotTrash, uid))
	}
	candidates = append(candidates, filepath.Join(top, ".Trash-"+uid))
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			continue
		}
		if dst, err := moveToFreeDesktopTrash(dir, top, src); err == nil {
			return dst, true
		}
	}
	return "", false
}

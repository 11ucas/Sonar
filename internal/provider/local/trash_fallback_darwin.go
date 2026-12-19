//go:build darwin

package local

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/11ucas/sonar/internal/provider"
)

func isCrossDeviceErr(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

func pathDevice(p string) (int32, bool) {
	var st syscall.Stat_t
	if err := syscall.Stat(p, &st); err != nil {
		return 0, false
	}
	return st.Dev, true
}

func fallbackTrash(src string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", provider.ErrTrashUnavailable
	}
	trashDir := filepath.Join(filepath.Clean(home), ".Trash")
	dst, err := uniqueTrashDestination(trashDir, filepath.Base(src))
	if err != nil {
		return "", err
	}
	if err := os.Rename(src, dst); err == nil {
		return dst, nil
	} else if !isCrossDeviceErr(err) {
		return "", err
	}
	if volDst, ok := moveToMacVolumeTrash(src); ok {
		return volDst, nil
	}
	return "", fmt.Errorf("%w: %v", provider.ErrTrashCrossVolume, err)
}

func moveToMacVolumeTrash(src string) (string, bool) {
	top, ok := volumeTopDir(filepath.Dir(src))
	if !ok || top == "/" {
		return "", false
	}
	dir := filepath.Join(top, ".Trashes", strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", false
	}
	dst, err := uniqueTrashDestination(dir, filepath.Base(src))
	if err != nil {
		return "", false
	}
	if err := os.Rename(src, dst); err != nil {
		return "", false
	}
	return dst, true
}

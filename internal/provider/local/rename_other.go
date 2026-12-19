//go:build !linux && !darwin && !windows

package local

import (
	"errors"
	"os"
	"syscall"
)

// renameExclusive emulates no-replace rename on platforms without an atomic
// exclusive rename primitive. The destination is pre-checked; the small race
// window is unavoidable on these platforms.
func renameExclusive(oldPath, newPath string) error {
	if _, err := os.Lstat(newPath); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(oldPath, newPath)
}

func renameReplace(oldPath, newPath string) error {
	return os.Rename(oldPath, newPath)
}

func isCrossDeviceError(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

//go:build linux

package local

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func renameExclusive(oldPath, newPath string) error {
	return unix.Renameat2(unix.AT_FDCWD, oldPath, unix.AT_FDCWD, newPath, unix.RENAME_NOREPLACE)
}

func renameReplace(oldPath, newPath string) error {
	return os.Rename(oldPath, newPath)
}

func isCrossDeviceError(err error) bool {
	return errors.Is(err, unix.EXDEV)
}

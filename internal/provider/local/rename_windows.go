//go:build windows

package local

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func renameExclusive(oldPath, newPath string) error {
	from, err := windows.UTF16PtrFromString(oldPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(newPath)
	if err != nil {
		return err
	}
	// Flags 0: MoveFileEx fails when the destination exists instead of replacing it.
	err = windows.MoveFileEx(from, to, 0)
	if err == nil {
		return nil
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) ||
		errors.Is(err, os.ErrExist) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if _, lerr := os.Lstat(newPath); lerr == nil {
			return os.ErrExist
		}
	}
	return err
}

func renameReplace(oldPath, newPath string) error {
	from, err := windows.UTF16PtrFromString(oldPath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(newPath)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING)
}

func isCrossDeviceError(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE)
}

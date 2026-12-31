//go:build windows

package local

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

func classifyDeleteFileInfo(info os.FileInfo) deleteItemMeta {
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		attrs := data.FileAttributes
		if attrs&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return deleteItemMeta{kind: deleteItemLink}
		}
		if attrs&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
			return deleteItemMeta{kind: deleteItemDir}
		}
		return deleteItemMeta{
			kind:     deleteItemFile,
			readOnly: attrs&syscall.FILE_ATTRIBUTE_READONLY != 0,
		}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return deleteItemMeta{kind: deleteItemLink}
	}
	if info.IsDir() {
		return deleteItemMeta{kind: deleteItemDir}
	}
	return deleteItemMeta{kind: deleteItemFile}
}

func classifyDeleteDirEntry(entry os.DirEntry) (deleteItemMeta, error) {
	info, err := entry.Info()
	if err != nil {
		return deleteItemMeta{}, err
	}
	return classifyDeleteFileInfo(info), nil
}

func clearDeleteReadOnly(path string) error {
	return os.Chmod(path, 0o666)
}

func isRetryableDeleteError(err error) bool {
	return errors.Is(err, os.ErrPermission) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

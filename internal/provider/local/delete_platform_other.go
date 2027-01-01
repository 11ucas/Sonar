//go:build !windows

package local

import (
	"errors"
	"os"
)

func classifyDeleteFileInfo(info os.FileInfo) deleteItemMeta {
	if info.Mode()&os.ModeSymlink != 0 {
		return deleteItemMeta{kind: deleteItemLink}
	}
	if info.IsDir() {
		return deleteItemMeta{kind: deleteItemDir}
	}
	return deleteItemMeta{kind: deleteItemFile}
}

func classifyDeleteDirEntry(entry os.DirEntry) (deleteItemMeta, error) {
	mode := entry.Type()
	if mode&os.ModeSymlink != 0 {
		return deleteItemMeta{kind: deleteItemLink}, nil
	}
	if mode.IsDir() {
		return deleteItemMeta{kind: deleteItemDir}, nil
	}
	return deleteItemMeta{kind: deleteItemFile}, nil
}

func clearDeleteReadOnly(string) error {
	return nil
}

func isRetryableDeleteError(err error) bool {
	return errors.Is(err, os.ErrPermission)
}

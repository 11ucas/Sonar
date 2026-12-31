//go:build darwin

package local

import (
	"context"
	"os"

	"golang.org/x/sys/unix"
)

var cloneTreeFn = func(src, dst string) (bool, error) {
	if err := unix.Clonefile(src, dst, 0); err != nil {
		return false, err
	}
	return true, nil
}

func platformCopyFileToNew(context.Context, string, string, os.FileInfo, *copyState, bool) (bool, error) {
	return false, nil
}

func copyFileContentPlatform(context.Context, *os.File, *os.File, int64, *copyState) (bool, int64, error) {
	return false, 0, nil
}

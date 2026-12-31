//go:build !linux && !darwin && !windows

package local

import (
	"context"
	"os"
)

var cloneTreeFn func(src, dst string) (bool, error)

func platformCopyFileToNew(context.Context, string, string, os.FileInfo, *copyState, bool) (bool, error) {
	return false, nil
}

func copyFileContentPlatform(context.Context, *os.File, *os.File, int64, *copyState) (bool, int64, error) {
	return false, 0, nil
}

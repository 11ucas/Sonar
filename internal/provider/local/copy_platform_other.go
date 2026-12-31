//go:build !darwin && !linux && !windows

package local

import (
	"context"
	"os"
)

func cloneTree(src, dst string) bool {
	return false
}

func platformCopyFile(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) (bool, bool, error) {
	return false, false, nil
}

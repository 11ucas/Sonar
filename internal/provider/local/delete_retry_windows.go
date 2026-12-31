//go:build windows

package local

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isRetryableDeleteError reports transient Windows delete failures caused by
// other processes still holding handles or scanning the entry.
func isRetryableDeleteError(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_DIR_NOT_EMPTY)
}

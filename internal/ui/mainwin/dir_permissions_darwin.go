//go:build darwin

package mainwin

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func newDirPermissionRequester() func(string) (dirPermissionRequestOutcome, error) {
	return requestDirPermissionAccess
}

func requestDirPermissionAccess(path string) (dirPermissionRequestOutcome, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		if isTCCDirPermissionError(err) {
			return dirPermissionRequestTCCDenied, err
		}
		return dirPermissionRequestFailed, err
	}
	defer f.Close()

	_, err = f.Readdirnames(1)
	if err == nil || errors.Is(err, io.EOF) {
		return dirPermissionRequestGranted, nil
	}
	if isTCCDirPermissionError(err) {
		return dirPermissionRequestTCCDenied, err
	}
	return dirPermissionRequestFailed, err
}

func dirPermissionVolumeScope(path string) bool {
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		var st unix.Statfs_t
		if err := unix.Statfs(current, &st); err == nil {
			return st.Flags&unix.MNT_LOCAL == 0 || st.Flags&unix.MNT_REMOVABLE != 0
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false
		}
	}
}

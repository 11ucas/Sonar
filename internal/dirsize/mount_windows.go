//go:build windows

package dirsize

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func isRemoteFilesystem(path string) bool {
	clean := filepath.Clean(path)
	if strings.HasPrefix(clean, `\\`) || strings.HasPrefix(clean, `//`) {
		return true
	}
	volume := filepath.VolumeName(clean)
	if volume == "" {
		return false
	}
	root := volume + `\`
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return true
	}
	return windows.GetDriveType(p) == windows.DRIVE_REMOTE
}

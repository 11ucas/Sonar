//go:build windows

package local

import (
	"errors"
	"fmt"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/windows"
)

func isCrossDeviceErr(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE)
}

func pathDevice(p string) (uint64, bool) {
	return 0, false
}

func fallbackTrash(src string) (string, error) {
	root := sonarUserTrashRoot()
	dst, err := moveToFreeDesktopTrash(root, "", src)
	if err == nil {
		return dst, nil
	}
	if isCrossDeviceErr(err) {
		return "", fmt.Errorf("%w: %v", provider.ErrTrashCrossVolume, err)
	}
	return "", err
}

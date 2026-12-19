//go:build !darwin && !linux && !windows

package local

import "github.com/11ucas/sonar/internal/provider"

func isCrossDeviceErr(error) bool { return false }

func pathDevice(string) (uint64, bool) { return 0, false }

func fallbackTrash(src string) (string, error) {
	return "", provider.ErrTrashUnavailable
}

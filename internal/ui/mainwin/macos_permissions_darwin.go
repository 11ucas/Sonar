//go:build darwin

package mainwin

import (
	"context"

	"github.com/egoist/mygo/plugins/permissionflow"
)

func newMacOSPermissionProvider() *macOSPermissionProvider {
	return &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) {
			status, err := permissionflow.Check(permissionflow.FullDiskAccess)
			return mapMacOSPermissionStatus(status), err
		},
		Guide: func(ctx context.Context) (macOSPermissionStatus, error) {
			status, err := permissionflow.Guide(ctx, permissionflow.FullDiskAccess, permissionflow.GuideOptions{})
			return mapMacOSPermissionStatus(status), err
		},
	}
}

func mapMacOSPermissionStatus(status permissionflow.Status) macOSPermissionStatus {
	switch status {
	case permissionflow.Granted:
		return macOSPermissionGranted
	case permissionflow.Denied, permissionflow.NotDetermined:
		return macOSPermissionDenied
	default:
		return macOSPermissionUnknown
	}
}

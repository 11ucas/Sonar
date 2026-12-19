//go:build !darwin

package locations

import "context"

// MountMacServer is only available on macOS.
func MountMacServer(context.Context, ServerTarget, string, string) (MacMountResult, error) {
	return MacMountResult{}, &NetworkError{Kind: NetworkErrUnsupportedPlatform, Detail: "macOS only"}
}

// UnmountMacVolume is only available on macOS.
func UnmountMacVolume(context.Context, string) error {
	return &NetworkError{Kind: NetworkErrUnsupportedPlatform, Detail: "macOS only"}
}

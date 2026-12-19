//go:build !darwin

package mainwin

import (
	"context"
	"errors"
)

func detectMacVolumesDarwin(context.Context) []macVolumeInfo {
	return nil
}

func ejectMacVolumeDarwin(context.Context, string) error {
	return errors.New("volume eject is only supported on macOS")
}

func ejectMacNetworkVolumeDarwin(context.Context, string) error {
	return errors.New("volume eject is only supported on macOS")
}

func watchMacVolumesDarwin(context.Context, func()) {}

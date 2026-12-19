//go:build windows

package local

import "golang.org/x/sys/windows"

func platformCrossDeviceError() error { return windows.ERROR_NOT_SAME_DEVICE }

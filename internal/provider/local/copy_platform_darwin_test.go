//go:build darwin

package local

import "golang.org/x/sys/unix"

func platformCrossDeviceError() error { return unix.EXDEV }

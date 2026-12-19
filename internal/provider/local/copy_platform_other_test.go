//go:build !darwin && !windows

package local

import "syscall"

func platformCrossDeviceError() error { return syscall.EXDEV }

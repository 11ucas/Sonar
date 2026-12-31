//go:build linux && (amd64 || arm64)

package local

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// fstatatNofollow performs lstat relative to dirfd using a caller-owned
// NUL-terminated name buffer, avoiding unix.Fstatat's per-call path
// allocation when listDirFast walks large directories.
func fstatatNofollow(dirfd int, name string, buf []byte) (unix.Stat_t, error) {
	var st unix.Stat_t
	if len(name)+1 > len(buf) {
		err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
		return st, err
	}
	b := buf[:len(name)+1]
	copy(b, name)
	b[len(name)] = 0
	_, _, errno := unix.Syscall6(
		unix.SYS_NEWFSTATAT,
		uintptr(dirfd),
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(unsafe.Pointer(&st)),
		unix.AT_SYMLINK_NOFOLLOW,
		0,
		0,
	)
	runtime.KeepAlive(b)
	if errno != 0 {
		return st, errno
	}
	return st, nil
}

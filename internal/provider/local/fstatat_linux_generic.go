//go:build linux && !(amd64 || arm64)

package local

import "golang.org/x/sys/unix"

func fstatatNofollow(dirfd int, name string, _ []byte) (unix.Stat_t, error) {
	var st unix.Stat_t
	err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	return st, err
}

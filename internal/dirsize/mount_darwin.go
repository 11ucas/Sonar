//go:build darwin

package dirsize

import "golang.org/x/sys/unix"

func isRemoteFilesystem(path string) bool {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return true
	}
	return st.Flags&unix.MNT_LOCAL == 0
}

//go:build linux

package recent

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func fileAddedOrBirthTime(path string, info os.FileInfo) time.Time {
	var stx unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &stx); err == nil {
		if stx.Mask&unix.STATX_BTIME != 0 && (stx.Btime.Sec != 0 || stx.Btime.Nsec != 0) {
			return time.Unix(stx.Btime.Sec, int64(stx.Btime.Nsec))
		}
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if st.Ctim.Sec != 0 || st.Ctim.Nsec != 0 {
			return time.Unix(int64(st.Ctim.Sec), int64(st.Ctim.Nsec))
		}
	}
	return info.ModTime()
}

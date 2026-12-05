//go:build darwin

package index

import (
	"os"
	"syscall"
)

func fileCTimeNs(info os.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ctimespec.Sec*1e9 + st.Ctimespec.Nsec
	}
	return info.ModTime().UnixNano()
}

//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package dirsize

import (
	"os"
	"syscall"
)

type fileID struct {
	dev uint64
	ino uint64
}

func fileIDOf(info os.FileInfo) (fileID, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileID{}, false
	}
	return fileID{dev: uint64(st.Dev), ino: uint64(st.Ino)}, true
}

func deviceOf(info os.FileInfo) (uint64, bool) {
	id, ok := fileIDOf(info)
	return id.dev, ok
}

func nlinkOf(info os.FileInfo) uint64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	return uint64(st.Nlink)
}

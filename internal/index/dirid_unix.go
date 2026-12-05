//go:build unix

package index

import (
	"os"
	"syscall"
)

type dirIdentity struct {
	dev uint64
	ino uint64
}

func physicalDirID(info os.FileInfo) (dirIdentity, bool) {
	if info == nil {
		return dirIdentity{}, false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return dirIdentity{}, false
	}
	return dirIdentity{dev: uint64(st.Dev), ino: uint64(st.Ino)}, true
}

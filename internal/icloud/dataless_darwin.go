//go:build darwin

package icloud

import (
	"os"
	"syscall"
)

// sfDataless matches macOS SF_DATALESS (0x40000000) in <sys/stat.h>, which marks
// APFS/FileProvider dataless cloud placeholders without reading file bytes.
const sfDataless uint32 = 0x40000000

func isDatalessFileInfo(info os.FileInfo) bool {
	if info == nil || info.IsDir() {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return false
	}
	return st.Flags&sfDataless != 0
}

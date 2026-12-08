//go:build windows

package recent

import (
	"os"
	"syscall"
	"time"
)

func fileAddedOrBirthTime(_ string, info os.FileInfo) time.Time {
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		if ns := data.CreationTime.Nanoseconds(); ns > 0 {
			return time.Unix(0, ns)
		}
	}
	return info.ModTime()
}

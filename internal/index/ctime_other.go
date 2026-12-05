//go:build !linux && !darwin

package index

import "os"

func fileCTimeNs(info os.FileInfo) int64 {
	return info.ModTime().UnixNano()
}

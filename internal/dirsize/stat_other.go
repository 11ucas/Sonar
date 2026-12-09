//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris

package dirsize

import "os"

type fileID struct{}

func fileIDOf(os.FileInfo) (fileID, bool) { return fileID{}, false }
func deviceOf(os.FileInfo) (uint64, bool) { return 0, false }
func nlinkOf(os.FileInfo) uint64          { return 0 }

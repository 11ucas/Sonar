//go:build !unix

package index

import "os"

type dirIdentity struct {
	dev uint64
	ino uint64
}

func physicalDirID(os.FileInfo) (dirIdentity, bool) {
	return dirIdentity{}, false
}

//go:build !windows

package local

import "os"

// On Unix, DirEntry.Info builds and stats a fresh parent/name string. The
// caller already has the full path, so stat that directly to avoid retaining
// another per-entry path allocation.
func dirEntryInfo(_ os.DirEntry, full string) (os.FileInfo, error) {
	return os.Lstat(full)
}

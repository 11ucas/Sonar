//go:build windows

package local

import "os"

// On Windows, os.ReadDir stores the metadata returned in the bulk
// GetFileInformationByHandleEx buffer on each DirEntry, so Info is free.
func dirEntryInfo(de os.DirEntry, _ string) (os.FileInfo, error) {
	return de.Info()
}

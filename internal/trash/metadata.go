package trash

import (
	"os"
	"path/filepath"
	"strings"
)

// DeleteTrashMetadata removes sidecar metadata associated with a trashed data
// path without touching the data itself. Used when Undo restores an item
// directly through the file provider.
func DeleteTrashMetadata(trashedPath string) {
	trashedPath = strings.TrimSpace(trashedPath)
	if trashedPath == "" {
		return
	}
	clean := filepath.Clean(trashedPath)
	base := filepath.Base(clean)
	parent := filepath.Dir(clean)

	// Windows Recycle Bin: $R... data paired with sibling $I... metadata.
	if len(base) >= 3 && base[0] == '$' && (base[1] == 'R' || base[1] == 'r') {
		infoName := "$I" + base[2:]
		infoPath := filepath.Join(parent, infoName)
		if _, err := os.Lstat(infoPath); err == nil {
			_ = os.Remove(infoPath)
		}
		return
	}

	// FreeDesktop Trash: <Trash>/files/<name> paired with <Trash>/info/<name>.trashinfo.
	if filepath.Base(parent) == "files" {
		trashRoot := filepath.Dir(parent)
		infoPath := filepath.Join(trashRoot, "info", base+".trashinfo")
		if fi, err := os.Stat(filepath.Join(trashRoot, "info")); err == nil && fi.IsDir() {
			_ = os.Remove(infoPath)
		}
	}
}

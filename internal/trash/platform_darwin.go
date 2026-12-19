//go:build darwin

package trash

import (
	"os"
	"path/filepath"
)

func newLocalBackend() Backend {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return &MacBackend{}
	}
	return &MacBackend{TrashDir: filepath.Join(filepath.Clean(home), ".Trash")}
}

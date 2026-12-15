//go:build linux

package locations

import (
	"os"
	"os/user"
)

func platformLocations(homeDir string) []Item {
	out := []Item{
		{
			Kind: KindRoot,
			ID:   "root",
			Path: "/",
		},
	}

	if data, err := os.ReadFile("/proc/self/mountinfo"); err == nil {
		out = append(out, ParseLinuxMountInfo(string(data), currentLinuxUserName())...)
	}

	if trashDir := ResolveLinuxTrashDir(os.Getenv("XDG_DATA_HOME"), homeDir); isExistingDir(trashDir) {
		out = append(out, Item{
			Kind: KindTrash,
			ID:   "trash",
			Path: trashDir,
		})
	}
	return out
}

func openSystemTrash() error {
	return nil
}

func currentLinuxUserName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return os.Getenv("USER")
}

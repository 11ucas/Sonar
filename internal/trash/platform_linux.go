//go:build linux

package trash

import "os"

func newLocalBackend() Backend {
	home, _ := os.UserHomeDir()
	return NewFreeDesktopBackendForHome(home)
}

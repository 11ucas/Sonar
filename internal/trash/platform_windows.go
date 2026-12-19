//go:build windows

package trash

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func newLocalBackend() Backend {
	fallbackRoot := ""
	if cache, err := os.UserCacheDir(); err == nil && cache != "" {
		fallbackRoot = filepath.Join(cache, "Sonar", "Trash")
	}
	return &WindowsBackend{
		VolumesFn:    listWindowsVolumes,
		SIDFn:        currentWindowsUserSID,
		FallbackRoot: fallbackRoot,
	}
}

func listWindowsVolumes() []string {
	n, err := windows.GetLogicalDriveStrings(0, nil)
	if err != nil || n == 0 {
		return nil
	}
	buf := make([]uint16, n+1)
	read, err := windows.GetLogicalDriveStrings(uint32(len(buf)), &buf[0])
	if err != nil || read == 0 {
		return nil
	}
	var out []string
	start := 0
	for i := 0; i < int(read) && i < len(buf); i++ {
		if buf[i] != 0 {
			continue
		}
		if i == start {
			break
		}
		out = append(out, windows.UTF16ToString(buf[start:i]))
		start = i + 1
	}
	return out
}

func currentWindowsUserSID() string {
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return ""
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil || user == nil || user.User.Sid == nil {
		return ""
	}
	sid := strings.TrimSpace(user.User.Sid.String())
	return sid
}

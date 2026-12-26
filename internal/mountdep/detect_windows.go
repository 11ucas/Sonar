//go:build windows

package mountdep

import (
	"context"
	"os"

	"golang.org/x/sys/windows/registry"
)

func detect(context.Context) Status {
	dir, version, found := readWinFspRegistry()
	return detectWinFsp("windows", dir, version, found, os.Stat, os.Getenv)
}

func readWinFspRegistry() (installDir, version string, found bool) {
	for _, path := range []string{`SOFTWARE\WinFsp`, `SOFTWARE\WOW6432Node\WinFsp`} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		dir, _, _ := key.GetStringValue("InstallDir")
		ver, _, _ := key.GetStringValue("Version")
		_ = key.Close()
		return dir, ver, true
	}
	return "", "", false
}

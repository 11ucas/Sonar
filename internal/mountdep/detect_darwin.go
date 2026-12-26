//go:build darwin

package mountdep

import (
	"context"
	"os/exec"
	"strings"
)

func detect(ctx context.Context) Status {
	out, _ := exec.CommandContext(ctx, "sw_vers", "-productVersion").Output()
	version := strings.TrimSpace(string(out))
	return detectFSKit("darwin", version, func() (bool, error) {
		list, err := exec.CommandContext(ctx, "systemextensionsctl", "list").Output()
		if err != nil {
			return false, err
		}
		return strings.Contains(string(list), FSKitExtensionBundleID), nil
	})
}

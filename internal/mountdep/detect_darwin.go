//go:build darwin

package mountdep

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func detect(ctx context.Context) Status {
	out, _ := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-productVersion").Output()
	version := strings.TrimSpace(string(out))
	return detectFSKit("darwin", version, func() (bool, error) {
		if helper, ok := findProbeHelper(); ok {
			probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			if output, err := exec.CommandContext(probeCtx, helper).Output(); err == nil {
				found, enabled := fsProbeModuleState(string(output), FSKitExtensionBundleID)
				if !found {
					return false, nil
				}
				return enabled, nil
			}
		}
		// Older packages without sonar-fskit-probe fall back to ExtensionKit's
		// plug-in registry.
		list, err := exec.CommandContext(ctx, "/usr/bin/pluginkit", "-m", "-v", "-p", "com.apple.fskit.fsmodule").Output()
		if err != nil {
			return false, err
		}
		return pluginEnabled(string(list), FSKitExtensionBundleID), nil
	})
}

func findProbeHelper() (string, bool) {
	if override := strings.TrimSpace(os.Getenv("SONAR_FSKIT_PROBE")); override != "" {
		if info, err := os.Stat(override); err == nil && !info.IsDir() {
			return override, true
		}
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "sonar-fskit-probe"))
	}
	candidates = append(candidates, "/Applications/Sonar.app/Contents/MacOS/sonar-fskit-probe")
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}

// fsProbeModuleState parses sonar-fskit-probe output:
//
//	bundleID<TAB>enabled|disabled<TAB>path
func fsProbeModuleState(output, bundleID string) (found, enabled bool) {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) < 2 || fields[0] != bundleID {
			continue
		}
		return true, fields[1] == "enabled"
	}
	return false, false
}

// pluginEnabled parses "pluginkit -m -v" output and reports whether bundleID
// is present and enabled. ExtensionKit marks enabled plug-ins with a leading "+".
func pluginEnabled(output, bundleID string) bool {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, bundleID) {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		return fields[0] == "+"
	}
	return false
}

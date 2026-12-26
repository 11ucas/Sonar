// Package mountdep detects native mount prerequisites on each platform.
package mountdep

import (
	"context"
	"os"
	"strconv"
	"strings"
)

const (
	// FSKitExtensionBundleID identifies the macOS 26+ FSKit app extension.
	FSKitExtensionBundleID = "com.11ucas.sonar.mountfs"
	// WinFspDownloadURL is the official WinFsp download page.
	WinFspDownloadURL = "https://winfsp.dev/rel/"
)

// Status reports availability of a platform's native mount dependency.
type Status struct {
	Platform   string `json:"platform"`
	Supported  bool   `json:"supported"`
	Ready      bool   `json:"ready"`
	Component  string `json:"component"`
	Version    string `json:"version,omitempty"`
	Detail     string `json:"detail,omitempty"`
	Action     string `json:"action,omitempty"`
	InstallURL string `json:"installUrl,omitempty"`
}

// Detect inspects the current platform for native mount support.
func Detect(ctx context.Context) Status {
	return detect(ctx)
}

func parseMajorVersion(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		raw = raw[:i]
	}
	n, _ := strconv.Atoi(raw)
	return n
}

func detectFUSE(platform string, lookPath func(string) (string, error), stat func(string) (os.FileInfo, error)) Status {
	status := Status{Platform: platform, Supported: true, Component: "FUSE3"}
	path, err := lookPath("fusermount3")
	if err != nil || path == "" {
		status.Detail = "fuse3 / fusermount3 was not found."
		status.Action = "Install fuse3 with your package manager (for example: sudo apt install fuse3)."
		return status
	}
	if _, err := stat("/dev/fuse"); err != nil {
		status.Detail = "/dev/fuse is unavailable even though fusermount3 is installed."
		status.Action = "Load the FUSE kernel module or ensure /dev/fuse is exposed to this user namespace."
		return status
	}
	status.Ready = true
	status.Detail = "fusermount3 available at " + path
	return status
}

func detectWinFsp(platform, installDir, version string, registryFound bool, stat func(string) (os.FileInfo, error), getenv func(string) string) Status {
	status := Status{Platform: platform, Supported: true, Component: "WinFsp", InstallURL: WinFspDownloadURL}
	status.Version = strings.TrimSpace(version)
	if registryFound && strings.TrimSpace(installDir) != "" {
		status.Ready = true
		status.Detail = "WinFsp is installed" + ifVersion(version)
		return status
	}
	candidates := []string{}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if root := strings.TrimSpace(getenv(env)); root != "" {
			for _, dll := range []string{"winfsp-x64.dll", "winfsp-a64.dll", "winfsp-x86.dll"} {
				candidates = append(candidates, root+`\WinFsp\bin\`+dll)
			}
		}
	}
	for _, candidate := range candidates {
		if _, err := stat(candidate); err == nil {
			status.Ready = true
			status.Detail = "WinFsp is installed at " + candidate
			return status
		}
	}
	status.Detail = "WinFsp is not installed."
	status.Action = "Open Settings → Mount, turn on disk mounting, and install official WinFsp when prompted."
	return status
}

func ifVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "."
	}
	return " (version " + v + ")."
}

func detectFSKit(platform, osVersion string, extensionEnabled func() (bool, error)) Status {
	status := Status{Platform: platform, Component: "FSKit", Version: strings.TrimSpace(osVersion)}
	major := parseMajorVersion(osVersion)
	if major < 26 {
		status.Detail = "Disk mounting requires macOS 26 or later (current: " + orUnknown(osVersion) + ")."
		status.Action = "Update macOS to 26 or later to use native disk mounts."
		return status
	}
	status.Supported = true
	if extensionEnabled == nil {
		status.Detail = "FSKit file system extension status is unavailable."
		status.Action = "Open System Settings → General → Login Items & Extensions → File System Extensions to enable Sonar Mount."
		return status
	}
	enabled, err := extensionEnabled()
	if err != nil {
		status.Detail = "Unable to inspect FSKit file system extension status."
		status.Action = "Open System Settings → General → Login Items & Extensions → File System Extensions to enable Sonar Mount."
		return status
	}
	if enabled {
		status.Ready = true
		status.Detail = "FSKit file system extension is enabled."
		return status
	}
	status.Detail = "FSKit file system extension is not enabled."
	status.Action = "Open System Settings → General → Login Items & Extensions → File System Extensions and enable Sonar Mount."
	return status
}

func orUnknown(v string) string {
	if strings.TrimSpace(v) == "" {
		return "unknown"
	}
	return strings.TrimSpace(v)
}

package osmenu

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Status describes OS native context menu / shell integration state.
type Status struct {
	Supported bool
	Managed   bool // true when Install/Uninstall can be toggled from Settings (Linux)
	Installed bool
	Detail    string
}

// CurrentStatus inspects whether the OS native "Send to Sonar" context menu is installed.
func CurrentStatus() Status {
	switch runtime.GOOS {
	case "darwin":
		return Status{
			Supported: true,
			Managed:   false,
			Installed: true,
			Detail:    "macOS Services (Info.plist NSServices)",
		}
	case "linux":
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return Status{Supported: true, Managed: true}
		}
		nautilusScript := nautilusScriptPath(home)
		dolphinMenu := dolphinServiceMenuPath(home)
		installed := fileExists(nautilusScript) || fileExists(dolphinMenu)
		return Status{
			Supported: true,
			Managed:   true,
			Installed: installed,
			Detail:    "Nautilus / Dolphin",
		}
	case "windows":
		return windowsCurrentStatus()
	default:
		return Status{Supported: false}
	}
}

// Install installs OS native context menu entries for Sonar.
// Manages Linux Nautilus/Dolphin entries and Windows Explorer/Open-with registry entries.
func Install() error {
	if runtime.GOOS == "windows" {
		return windowsInstall()
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	execBin, err := os.Executable()
	if err != nil || execBin == "" {
		execBin = "sonar"
	}
	escapedBin := shellQuote(execBin)

	// 1. GNOME Nautilus script (~/.local/share/nautilus/scripts/Send to Sonar)
	nautilusPath := nautilusScriptPath(home)
	if err := os.MkdirAll(filepath.Dir(nautilusPath), 0o755); err != nil {
		return err
	}
	nautilusContent := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
IFS=$'\n'
if [ -n "${NAUTILUS_SCRIPT_SELECTED_FILE_PATHS:-}" ]; then
  args=()
  for p in $NAUTILUS_SCRIPT_SELECTED_FILE_PATHS; do
    [ -n "$p" ] && args+=("$p")
  done
  if [ "${#args[@]}" -gt 0 ]; then
    exec %s send "${args[@]}"
  fi
fi
if [ "$#" -gt 0 ]; then
  exec %s send "$@"
fi
`, escapedBin, escapedBin)
	if err := os.WriteFile(nautilusPath, []byte(nautilusContent), 0o755); err != nil {
		return err
	}

	// 2. KDE Dolphin ServiceMenu (~/.local/share/kio/servicemenus/sonar-send.desktop)
	dolphinPath := dolphinServiceMenuPath(home)
	if err := os.MkdirAll(filepath.Dir(dolphinPath), 0o755); err != nil {
		return err
	}
	dolphinContent := fmt.Sprintf(`[Desktop Entry]
Type=Service
MimeType=all/all;
Actions=SendToSonar;
X-KDE-Priority=TopLevel

[Desktop Action SendToSonar]
Name=Send to Sonar
Name[zh_CN]=发送到 Sonar
Icon=sonar
Exec=%s send %%F
`, escapedBin)
	return os.WriteFile(dolphinPath, []byte(dolphinContent), 0o644)
}

// Uninstall removes user-installed OS context menu entries.
func Uninstall() error {
	if runtime.GOOS == "windows" {
		return windowsUninstall()
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	_ = os.Remove(nautilusScriptPath(home))
	_ = os.Remove(dolphinServiceMenuPath(home))
	return nil
}

// EnsureInstalled applies the default-on Windows shell integration when the
// user has not explicitly disabled it. It is a no-op on other platforms.
func EnsureInstalled() error {
	if runtime.GOOS == "windows" {
		return windowsEnsureInstalled()
	}
	return nil
}

func nautilusScriptPath(home string) string {
	return filepath.Join(home, ".local", "share", "nautilus", "scripts", "Send to Sonar")
}

func dolphinServiceMenuPath(home string) string {
	return filepath.Join(home, ".local", "share", "kio", "servicemenus", "sonar-send.desktop")
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

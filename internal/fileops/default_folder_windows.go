//go:build windows

package fileops

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func currentDefaultFolderStatusWindows() DefaultFolderStatus {
	return DefaultFolderStatus{
		Supported:       true,
		Settable:        false,
		CanOpenSettings: true,
		Registered:      windowsOpenWithRegistered(),
		CurrentHandler:  "Explorer",
	}
}

func setSonarAsDefaultFolderHandlerWindows() error {
	return errors.New("Windows does not allow apps to change the default folder handler programmatically; use Settings > Default apps")
}

func openDefaultFolderSettingsWindows() error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", "ms-settings:defaultapps")
	return cmd.Start()
}

func ensureWindowsOpenWithRegistered() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	if strings.EqualFold(filepath.Base(exePath), "sonar-cli.exe") {
		sibling := filepath.Join(filepath.Dir(exePath), WindowsAppExeName)
		if _, err := os.Stat(sibling); err == nil {
			exePath = sibling
		}
	}
	return applyWindowsOpenWithRegistry(exePath)
}

func windowsOpenWithRegistered() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\Applications\sonar.exe\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	value, _, err := k.GetStringValue("")
	return err == nil && strings.Contains(strings.ToLower(value), "sonar.exe")
}

func applyWindowsOpenWithRegistry(exePath string) error {
	entries := windowsOpenWithRegistryValues(exePath)
	if len(entries) == 0 {
		return errors.New("empty executable path")
	}
	for _, entry := range entries {
		path := `Software\Classes\` + entry.Key
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE|registry.CREATE_SUB_KEY)
		if err != nil {
			return err
		}
		setErr := k.SetStringValue(entry.Name, entry.Value)
		k.Close()
		if setErr != nil {
			return setErr
		}
	}
	return nil
}

func platformCurrentDefaultFolderStatus() DefaultFolderStatus {
	return currentDefaultFolderStatusWindows()
}
func platformSetSonarAsDefaultFolderHandler() error { return setSonarAsDefaultFolderHandlerWindows() }
func platformOpenDefaultFolderSettings() error      { return openDefaultFolderSettingsWindows() }
func platformEnsureOpenWithRegistered() error       { return ensureWindowsOpenWithRegistered() }

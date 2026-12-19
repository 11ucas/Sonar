//go:build linux && !android

package fileops

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const linuxFolderMIMEType = "inode/directory"

func currentDefaultFolderStatusLinux() DefaultFolderStatus {
	st := DefaultFolderStatus{Supported: true}
	if _, err := exec.LookPath("xdg-mime"); err == nil {
		st.Settable = true
	}
	out, err := exec.Command("xdg-mime", "query", "default", linuxFolderMIMEType).Output()
	if err != nil {
		return st
	}
	desktop := strings.TrimSpace(string(out))
	if desktop == "" {
		return st
	}
	st.CurrentHandler = linuxDesktopDisplayName(desktop)
	st.IsDefault = strings.EqualFold(desktop, SonarDesktopFile)
	return st
}

func linuxDefaultFolderApplicationDirs() []string {
	home, _ := os.UserHomeDir()
	return linuxApplicationDirs(home)
}

func linuxDesktopDisplayName(desktop string) string {
	if strings.EqualFold(desktop, SonarDesktopFile) {
		return "Sonar"
	}
	for _, dir := range linuxDefaultFolderApplicationDirs() {
		data, err := os.ReadFile(filepath.Join(dir, desktop))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "Name=") {
				if name := strings.TrimSpace(strings.TrimPrefix(line, "Name=")); name != "" {
					return name
				}
			}
		}
	}
	return strings.TrimSuffix(desktop, ".desktop")
}

func linuxDesktopEntryInstalled() bool {
	for _, dir := range linuxDefaultFolderApplicationDirs() {
		if info, err := os.Stat(filepath.Join(dir, SonarDesktopFile)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func setSonarAsDefaultFolderHandlerLinux() error {
	path, err := exec.LookPath("xdg-mime")
	if err != nil {
		return errors.New("xdg-mime is not available on this system")
	}
	if !linuxDesktopEntryInstalled() {
		return errors.New("sonar.desktop is not installed; run the Sonar Linux installer first")
	}
	cmd := exec.Command(path, "default", SonarDesktopFile, linuxFolderMIMEType)
	if out, err := cmd.CombinedOutput(); err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("xdg-mime failed: %v: %s", err, msg)
		}
		return fmt.Errorf("xdg-mime failed: %w", err)
	}
	return nil
}

func platformCurrentDefaultFolderStatus() DefaultFolderStatus {
	return currentDefaultFolderStatusLinux()
}
func platformSetSonarAsDefaultFolderHandler() error { return setSonarAsDefaultFolderHandlerLinux() }
func platformOpenDefaultFolderSettings() error      { return ErrDefaultFolderUnsupported }
func platformEnsureOpenWithRegistered() error       { return nil }

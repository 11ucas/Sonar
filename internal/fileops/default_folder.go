package fileops

import "errors"

const (
	// SonarBundleID is the macOS bundle identifier declared in Info.plist.
	SonarBundleID = "com.11ucas.sonar"
	// SonarDesktopFile is the Linux desktop entry installed by packaging.
	SonarDesktopFile = "sonar.desktop"
	// SonarFolderUTI is the macOS uniform type identifier for folders.
	SonarFolderUTI = "public.folder"
)

// ErrDefaultFolderUnsupported is returned when the platform has no default folder handler integration.
var ErrDefaultFolderUnsupported = errors.New("default folder handler is not supported on this platform")

// DefaultFolderStatus describes OS integration for opening folders and files with Sonar.
type DefaultFolderStatus struct {
	Supported       bool
	Settable        bool
	CanOpenSettings bool
	IsDefault       bool
	Registered      bool
	CurrentHandler  string
}

// CurrentDefaultFolderStatus returns the current OS folder handler state.
func CurrentDefaultFolderStatus() DefaultFolderStatus {
	return platformCurrentDefaultFolderStatus()
}

// SetSonarAsDefaultFolderHandler asks the OS to make Sonar the default folder handler.
func SetSonarAsDefaultFolderHandler() error {
	return platformSetSonarAsDefaultFolderHandler()
}

// OpenDefaultFolderSettings opens the OS default-app settings page when available.
func OpenDefaultFolderSettings() error {
	return platformOpenDefaultFolderSettings()
}

// EnsureOpenWithRegistered registers per-user shell "Open with" entries for Sonar
// on platforms where registration is runtime-managed (for example Windows portable builds).
func EnsureOpenWithRegistered() error {
	return platformEnsureOpenWithRegistered()
}

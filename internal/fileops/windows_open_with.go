package fileops

import "strings"

const (
	// WindowsFolderProgID is the per-user ProgID for opening folders with Sonar.
	WindowsFolderProgID = "Sonar.Folder"
	// WindowsFileProgID is the per-user ProgID for opening files with Sonar.
	WindowsFileProgID = "Sonar.File"
	// WindowsAppExeName is the executable name registered under Applications.
	WindowsAppExeName = "sonar.exe"
)

type windowsRegistryValue struct {
	Key   string
	Name  string
	Value string
}

func windowsOpenWithRegistryValues(exePath string) []windowsRegistryValue {
	exePath = strings.TrimSpace(exePath)
	if exePath == "" {
		return nil
	}
	icon := exePath + ",0"
	openCmd := "\"" + exePath + "\" \"%1\""
	return []windowsRegistryValue{
		{Key: WindowsFolderProgID, Value: "Sonar Folder"},
		{Key: WindowsFolderProgID + `\DefaultIcon`, Value: icon},
		{Key: WindowsFolderProgID + `\shell\open\command`, Value: openCmd},
		{Key: WindowsFolderProgID + `\Application`, Name: "ApplicationName", Value: "Sonar"},
		{Key: WindowsFolderProgID + `\Application`, Name: "ApplicationIcon", Value: icon},
		{Key: WindowsFileProgID, Value: "Sonar File"},
		{Key: WindowsFileProgID + `\DefaultIcon`, Value: icon},
		{Key: WindowsFileProgID + `\shell\open\command`, Value: openCmd},
		{Key: WindowsFileProgID + `\Application`, Name: "ApplicationName", Value: "Sonar"},
		{Key: WindowsFileProgID + `\Application`, Name: "ApplicationIcon", Value: icon},
		{Key: `Applications\` + WindowsAppExeName, Value: "Sonar"},
		{Key: `Applications\` + WindowsAppExeName, Name: "FriendlyAppName", Value: "Sonar"},
		{Key: `Applications\` + WindowsAppExeName + `\DefaultIcon`, Value: icon},
		{Key: `Applications\` + WindowsAppExeName + `\shell\open\command`, Value: openCmd},
		{Key: `Applications\` + WindowsAppExeName + `\SupportedTypes`, Name: "*", Value: ""},
		{Key: `Directory\OpenWithProgids`, Name: WindowsFolderProgID, Value: ""},
		{Key: `Folder\OpenWithProgids`, Name: WindowsFolderProgID, Value: ""},
		{Key: `*\OpenWithProgids`, Name: WindowsFileProgID, Value: ""},
		{Key: `AllFilesystemObjects\OpenWithProgids`, Name: WindowsFileProgID, Value: ""},
	}
}

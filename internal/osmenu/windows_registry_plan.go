package osmenu

import (
	"fmt"
	"strings"
)

// Windows shell integration keeps all state per-user under HKCU. The actual
// registry calls live in windows_registry_windows.go; this file describes the
// entries to write and the pure install/uninstall/status logic so it can be
// unit tested on every platform with an in-memory store.
const (
	windowsShellPrefKey   = `Software\Sonar\ShellIntegration`
	windowsShellPrefValue = "Enabled"
	windowsProgID         = "Sonar.File"
	windowsAppExeName     = "sonar.exe"
	windowsOpenWithKey    = `Software\Classes\*\OpenWithProgids`
)

type registryStore interface {
	SetString(key, name, value string) error
	SetDWORD(key, name string, value uint32) error
	DeleteKey(key string) error
	DeleteValue(key, name string) error
	GetString(key, name string) (string, bool)
	GetDWORD(key, name string) (uint32, bool)
}

type registryStringValue struct {
	Name  string
	Value string
}

type registryKeyEntry struct {
	Path   string
	Values []registryStringValue
}

type registryValueCheck struct {
	Key   string
	Name  string
	Value string
}

type windowsRegistryPlan struct {
	Exe                   string
	ProgID                string
	OpenWithKey           string
	OpenWithExtensionKeys []string
	Entries               []registryKeyEntry
	ShellKeys             []string
	CommandChecks         []registryValueCheck
}

// windowsSupportedTypes is the Open With cascade advertised by the per-user
// application registration. Right-click "Open with Sonar" still works for any
// file through the *\shell verb regardless of this list.
var windowsSupportedTypes = []string{
	".txt", ".md", ".json", ".xml", ".yaml", ".csv",
	".log", ".pdf", ".png", ".jpg", ".mp4", ".zip",
}

type windowsShellLabels struct {
	openIn   string
	openWith string
	send     string
	progID   string
	appDesc  string
}

func windowsShellLabelSet(chinese bool) windowsShellLabels {
	if chinese {
		return windowsShellLabels{
			openIn:   "在 Sonar 中打开",
			openWith: "用 Sonar 打开",
			send:     "发送到 Sonar",
			progID:   "Sonar 文件",
			appDesc:  "使用 Sonar 浏览和预览文件",
		}
	}
	return windowsShellLabels{
		openIn:   "Open in Sonar",
		openWith: "Open with Sonar",
		send:     "Send to Sonar",
		progID:   "Sonar File",
		appDesc:  "Browse and preview files with Sonar",
	}
}

func normalizeWindowsExe(exe string) string {
	exe = strings.TrimSpace(exe)
	if len(exe) >= 2 && exe[0] == '"' && exe[len(exe)-1] == '"' {
		exe = strings.TrimSpace(exe[1 : len(exe)-1])
	}
	if exe == "" {
		return windowsAppExeName
	}
	return exe
}

// windowsExeDir returns the parent directory of a Windows executable path
// without relying on filepath semantics of the host running the tests.
func windowsExeDir(exe string) string {
	exe = normalizeWindowsExe(exe)
	i := strings.LastIndexAny(exe, `\/`)
	if i < 0 {
		return ""
	}
	if i == 0 {
		return exe[:1]
	}
	return exe[:i]
}

// windowsBaseName returns the executable file name from a Windows path.
func windowsBaseName(exe string) string {
	exe = normalizeWindowsExe(exe)
	i := strings.LastIndexAny(exe, `\/`)
	if i < 0 {
		return exe
	}
	return exe[i+1:]
}

func windowsCommand(exe, args string) string {
	cmd := `"` + normalizeWindowsExe(exe) + `"`
	if args == "" {
		return cmd
	}
	return cmd + " " + args
}

func buildWindowsRegistryPlan(exe string, chinese bool) windowsRegistryPlan {
	exe = normalizeWindowsExe(exe)
	labels := windowsShellLabelSet(chinese)
	icon := exe + ",0"
	openFile := windowsCommand(exe, `"%1"`)
	openFolder := windowsCommand(exe, `"%1"`)
	openBackground := windowsCommand(exe, `"%V"`)
	sendFile := windowsCommand(exe, `send "%1"`)
	progIDKey := `Software\Classes\` + windowsProgID
	appKey := `Software\Classes\Applications\` + windowsAppExeName
	appPathKey := `Software\Microsoft\Windows\CurrentVersion\App Paths\` + windowsAppExeName

	entries := []registryKeyEntry{
		{
			Path: `Software\Classes\Directory\shell\SonarOpen`,
			Values: []registryStringValue{
				{Name: "", Value: labels.openIn},
				{Name: "Icon", Value: icon},
			},
		},
		{
			Path:   `Software\Classes\Directory\shell\SonarOpen\command`,
			Values: []registryStringValue{{Name: "", Value: openFolder}},
		},
		{
			Path: `Software\Classes\*\shell\SonarOpen`,
			Values: []registryStringValue{
				{Name: "", Value: labels.openWith},
				{Name: "Icon", Value: icon},
			},
		},
		{
			Path:   `Software\Classes\*\shell\SonarOpen\command`,
			Values: []registryStringValue{{Name: "", Value: openFile}},
		},
		{
			Path: `Software\Classes\*\shell\SonarSend`,
			Values: []registryStringValue{
				{Name: "", Value: labels.send},
				{Name: "Icon", Value: icon},
			},
		},
		{
			Path:   `Software\Classes\*\shell\SonarSend\command`,
			Values: []registryStringValue{{Name: "", Value: sendFile}},
		},
		{
			Path: `Software\Classes\Directory\Background\shell\SonarOpen`,
			Values: []registryStringValue{
				{Name: "", Value: labels.openIn},
				{Name: "Icon", Value: icon},
			},
		},
		{
			Path:   `Software\Classes\Directory\Background\shell\SonarOpen\command`,
			Values: []registryStringValue{{Name: "", Value: openBackground}},
		},
		{
			Path: progIDKey,
			Values: []registryStringValue{
				{Name: "", Value: labels.progID},
				{Name: "FriendlyAppName", Value: "Sonar"},
				{Name: "ApplicationName", Value: "Sonar"},
			},
		},
		{
			Path:   progIDKey + `\DefaultIcon`,
			Values: []registryStringValue{{Name: "", Value: icon}},
		},
		{
			Path:   progIDKey + `\shell\open\command`,
			Values: []registryStringValue{{Name: "", Value: openFile}},
		},
		{
			Path: appKey,
			Values: []registryStringValue{
				{Name: "", Value: "Sonar"},
				{Name: "FriendlyAppName", Value: "Sonar"},
				{Name: "ApplicationName", Value: "Sonar"},
				{Name: "ApplicationDescription", Value: labels.appDesc},
			},
		},
		{
			Path:   appKey + `\DefaultIcon`,
			Values: []registryStringValue{{Name: "", Value: icon}},
		},
		{
			Path:   appKey + `\shell\open\command`,
			Values: []registryStringValue{{Name: "", Value: openFile}},
		},
	}
	supportedTypeValues := make([]registryStringValue, 0, len(windowsSupportedTypes))
	openWithExtensionKeys := make([]string, 0, len(windowsSupportedTypes))
	for _, ext := range windowsSupportedTypes {
		supportedTypeValues = append(supportedTypeValues, registryStringValue{Name: ext, Value: ""})
		key := `Software\Classes\` + ext + `\OpenWithProgids`
		openWithExtensionKeys = append(openWithExtensionKeys, key)
		entries = append(entries, registryKeyEntry{
			Path:   key,
			Values: []registryStringValue{{Name: windowsProgID, Value: ""}},
		})
	}
	entries = append(entries, registryKeyEntry{
		Path:   appKey + `\SupportedTypes`,
		Values: supportedTypeValues,
	})
	appPathValues := []registryStringValue{{Name: "", Value: exe}}
	if dir := windowsExeDir(exe); dir != "" {
		appPathValues = append(appPathValues, registryStringValue{Name: "Path", Value: dir})
	}
	entries = append(entries, registryKeyEntry{Path: appPathKey, Values: appPathValues})

	shellKeys := []string{
		`Software\Classes\Directory\shell\SonarOpen`,
		`Software\Classes\*\shell\SonarOpen`,
		`Software\Classes\*\shell\SonarSend`,
		`Software\Classes\Directory\Background\shell\SonarOpen`,
		progIDKey,
		appKey,
		appPathKey,
	}

	commandChecks := []registryValueCheck{
		{Key: `Software\Classes\Directory\shell\SonarOpen\command`, Name: "", Value: openFolder},
		{Key: `Software\Classes\*\shell\SonarOpen\command`, Name: "", Value: openFile},
		{Key: `Software\Classes\*\shell\SonarSend\command`, Name: "", Value: sendFile},
		{Key: `Software\Classes\Directory\Background\shell\SonarOpen\command`, Name: "", Value: openBackground},
		{Key: progIDKey + `\shell\open\command`, Name: "", Value: openFile},
		{Key: appKey + `\shell\open\command`, Name: "", Value: openFile},
	}

	return windowsRegistryPlan{
		Exe:                   exe,
		ProgID:                windowsProgID,
		OpenWithKey:           windowsOpenWithKey,
		OpenWithExtensionKeys: openWithExtensionKeys,
		Entries:               entries,
		ShellKeys:             shellKeys,
		CommandChecks:         commandChecks,
	}
}

func windowsPlanInstalled(store registryStore, plan windowsRegistryPlan) bool {
	if store == nil {
		return false
	}
	for _, check := range plan.CommandChecks {
		got, ok := store.GetString(check.Key, check.Name)
		if !ok || !strings.EqualFold(got, check.Value) {
			return false
		}
	}
	_, ok := store.GetString(plan.OpenWithKey, plan.ProgID)
	return ok
}

func applyWindowsRegistryPlan(store registryStore, plan windowsRegistryPlan) error {
	for _, entry := range plan.Entries {
		for _, value := range entry.Values {
			if err := store.SetString(entry.Path, value.Name, value.Value); err != nil {
				return fmt.Errorf("write HKCU\\%s\\%s: %w", entry.Path, value.Name, err)
			}
		}
	}
	if err := store.SetString(plan.OpenWithKey, plan.ProgID, ""); err != nil {
		return fmt.Errorf("register OpenWithProgids: %w", err)
	}
	for _, key := range plan.OpenWithExtensionKeys {
		if err := store.SetString(key, plan.ProgID, ""); err != nil {
			return fmt.Errorf("register OpenWithProgids under %s: %w", key, err)
		}
	}
	if err := store.SetDWORD(windowsShellPrefKey, windowsShellPrefValue, 1); err != nil {
		return fmt.Errorf("write shell integration preference: %w", err)
	}
	return nil
}

func removeWindowsRegistryPlan(store registryStore, plan windowsRegistryPlan) error {
	var firstErr error
	for _, key := range plan.ShellKeys {
		if err := store.DeleteKey(key); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("delete HKCU\\%s: %w", key, err)
		}
	}
	if err := store.DeleteValue(plan.OpenWithKey, plan.ProgID); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("unregister OpenWithProgids: %w", err)
	}
	for _, key := range plan.OpenWithExtensionKeys {
		if err := store.DeleteValue(key, plan.ProgID); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("unregister OpenWithProgids under %s: %w", key, err)
		}
	}
	if err := store.SetDWORD(windowsShellPrefKey, windowsShellPrefValue, 0); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("write shell integration preference: %w", err)
	}
	return firstErr
}

func installWindowsShell(store registryStore, exe string, chinese bool) error {
	return applyWindowsRegistryPlan(store, buildWindowsRegistryPlan(exe, chinese))
}

func uninstallWindowsShell(store registryStore, exe string, chinese bool) error {
	return removeWindowsRegistryPlan(store, buildWindowsRegistryPlan(exe, chinese))
}

func windowsShellStatus(store registryStore, exe string, chinese bool) Status {
	plan := buildWindowsRegistryPlan(exe, chinese)
	return Status{
		Supported: true,
		Managed:   true,
		Installed: windowsPlanInstalled(store, plan),
		Detail:    "Windows Explorer context menu, Open with & Jump List",
	}
}

func ensureWindowsShell(store registryStore, exe string, chinese bool) error {
	enabled, hasPref := store.GetDWORD(windowsShellPrefKey, windowsShellPrefValue)
	if hasPref && enabled == 0 {
		return nil
	}
	plan := buildWindowsRegistryPlan(exe, chinese)
	if hasPref && enabled == 1 && windowsPlanInstalled(store, plan) {
		return nil
	}
	return applyWindowsRegistryPlan(store, plan)
}

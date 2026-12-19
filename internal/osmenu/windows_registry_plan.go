package osmenu

import (
	"fmt"
	"strings"
)

// Windows shell integration keeps context-menu state per-user under HKCU.
// Default association / Open with registration (Sonar.Folder, Sonar.File,
// Applicationssonar.exe and OpenWithProgids) is owned by internal/fileops
// (Issue #278); this package manages only the Explorer context-menu verbs and
// App Paths entry added by Issue #276.
const (
	windowsShellPrefKey   = `Software\Sonar\ShellIntegration`
	windowsShellPrefValue = "Enabled"
	windowsAppExeName     = "sonar.exe"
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
	Exe           string
	Entries       []registryKeyEntry
	ShellKeys     []string
	CommandChecks []registryValueCheck
}

type windowsShellLabels struct {
	openIn   string
	openWith string
	send     string
}

func windowsShellLabelSet(chinese bool) windowsShellLabels {
	if chinese {
		return windowsShellLabels{
			openIn:   "在 Sonar 中打开",
			openWith: "用 Sonar 打开",
			send:     "发送到 Sonar",
		}
	}
	return windowsShellLabels{
		openIn:   "Open in Sonar",
		openWith: "Open with Sonar",
		send:     "Send to Sonar",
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
	}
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
		appPathKey,
	}
	commandChecks := []registryValueCheck{
		{Key: `Software\Classes\Directory\shell\SonarOpen\command`, Name: "", Value: openFolder},
		{Key: `Software\Classes\*\shell\SonarOpen\command`, Name: "", Value: openFile},
		{Key: `Software\Classes\*\shell\SonarSend\command`, Name: "", Value: sendFile},
		{Key: `Software\Classes\Directory\Background\shell\SonarOpen\command`, Name: "", Value: openBackground},
	}

	return windowsRegistryPlan{
		Exe:           exe,
		Entries:       entries,
		ShellKeys:     shellKeys,
		CommandChecks: commandChecks,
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
	return true
}

func applyWindowsRegistryPlan(store registryStore, plan windowsRegistryPlan) error {
	for _, entry := range plan.Entries {
		for _, value := range entry.Values {
			if err := store.SetString(entry.Path, value.Name, value.Value); err != nil {
				return fmt.Errorf("write HKCU\\%s\\%s: %w", entry.Path, value.Name, err)
			}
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
		Detail:    "Windows Explorer context menu & Jump List",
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

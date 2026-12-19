package osmenu

import (
	"strings"
	"testing"
)

type fakeRegistryStore struct {
	strings map[string]map[string]string
	dwords  map[string]map[string]uint32
}

func newFakeRegistryStore() *fakeRegistryStore {
	return &fakeRegistryStore{
		strings: make(map[string]map[string]string),
		dwords:  make(map[string]map[string]uint32),
	}
}

func (s *fakeRegistryStore) SetString(key, name, value string) error {
	if s.strings[key] == nil {
		s.strings[key] = make(map[string]string)
	}
	s.strings[key][name] = value
	return nil
}

func (s *fakeRegistryStore) SetDWORD(key, name string, value uint32) error {
	if s.dwords[key] == nil {
		s.dwords[key] = make(map[string]uint32)
	}
	s.dwords[key][name] = value
	return nil
}

func (s *fakeRegistryStore) DeleteKey(key string) error {
	prefix := key + `\`
	for k := range s.strings {
		if k == key || strings.HasPrefix(k, prefix) {
			delete(s.strings, k)
		}
	}
	for k := range s.dwords {
		if k == key || strings.HasPrefix(k, prefix) {
			delete(s.dwords, k)
		}
	}
	return nil
}

func (s *fakeRegistryStore) DeleteValue(key, name string) error {
	if values := s.strings[key]; values != nil {
		delete(values, name)
	}
	return nil
}

func (s *fakeRegistryStore) GetString(key, name string) (string, bool) {
	values := s.strings[key]
	if values == nil {
		return "", false
	}
	value, ok := values[name]
	return value, ok
}

func (s *fakeRegistryStore) GetDWORD(key, name string) (uint32, bool) {
	values := s.dwords[key]
	if values == nil {
		return 0, false
	}
	value, ok := values[name]
	return value, ok
}

func lookupPlanValue(plan windowsRegistryPlan, key, name string) (string, bool) {
	for _, entry := range plan.Entries {
		if entry.Path != key {
			continue
		}
		for _, value := range entry.Values {
			if value.Name == name {
				return value.Value, true
			}
		}
	}
	return "", false
}

func TestWindowsRegistryPlanEntriesAndLocalization(t *testing.T) {
	exe := `C:\Users\Alice Smith\AppData\Local\Programs\Sonar\sonar.exe`
	plan := buildWindowsRegistryPlan(exe, false)

	if plan.Exe != exe {
		t.Fatalf("plan.Exe = %q, want %q", plan.Exe, exe)
	}
	icon := exe + ",0"
	openCmd := `"` + exe + `" "%1"`
	sendCmd := `"` + exe + `" send "%1"`
	bgCmd := `"` + exe + `" "%V"`

	checks := []struct {
		key, name, want string
	}{
		{`Software\Classes\Directory\shell\SonarOpen`, "", "Open in Sonar"},
		{`Software\Classes\Directory\shell\SonarOpen`, "Icon", icon},
		{`Software\Classes\Directory\shell\SonarOpen\command`, "", openCmd},
		{`Software\Classes\*\shell\SonarOpen`, "", "Open with Sonar"},
		{`Software\Classes\*\shell\SonarOpen`, "Icon", icon},
		{`Software\Classes\*\shell\SonarOpen\command`, "", openCmd},
		{`Software\Classes\*\shell\SonarSend`, "", "Send to Sonar"},
		{`Software\Classes\*\shell\SonarSend`, "Icon", icon},
		{`Software\Classes\*\shell\SonarSend\command`, "", sendCmd},
		{`Software\Classes\Directory\Background\shell\SonarOpen`, "", "Open in Sonar"},
		{`Software\Classes\Directory\Background\shell\SonarOpen`, "Icon", icon},
		{`Software\Classes\Directory\Background\shell\SonarOpen\command`, "", bgCmd},
		{`Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe`, "", exe},
		{`Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe`, "Path", `C:\Users\Alice Smith\AppData\Local\Programs\Sonar`},
	}
	for _, check := range checks {
		got, ok := lookupPlanValue(plan, check.key, check.name)
		if !ok {
			t.Errorf("missing plan value %s [%s]", check.key, check.name)
			continue
		}
		if got != check.want {
			t.Errorf("%s [%s] = %q, want %q", check.key, check.name, got, check.want)
		}
	}

	// Default association/Open with keys are owned by fileops (#278); the
	// context-menu plan must not overwrite them.
	for _, key := range []string{
		`Software\Classes\Sonar.File`,
		`Software\Classes\Sonar.Folder`,
		`Software\Classes\Applications\sonar.exe`,
		`Software\Classes\*\OpenWithProgids`,
	} {
		for _, entry := range plan.Entries {
			if entry.Path == key || strings.HasPrefix(entry.Path, key+`\`) {
				t.Errorf("context-menu plan must not write %s-owned key %s", "fileops", entry.Path)
			}
		}
	}

	zh := buildWindowsRegistryPlan(exe, true)
	zhChecks := []struct {
		key, name, want string
	}{
		{`Software\Classes\Directory\shell\SonarOpen`, "", "在 Sonar 中打开"},
		{`Software\Classes\*\shell\SonarOpen`, "", "用 Sonar 打开"},
		{`Software\Classes\*\shell\SonarSend`, "", "发送到 Sonar"},
		{`Software\Classes\Directory\Background\shell\SonarOpen`, "", "在 Sonar 中打开"},
	}
	for _, check := range zhChecks {
		got, ok := lookupPlanValue(zh, check.key, check.name)
		if !ok || got != check.want {
			t.Errorf("zh %s [%s] = %q (ok=%v), want %q", check.key, check.name, got, ok, check.want)
		}
	}
}

func TestWindowsRegistryPlanQuotesChineseAndUNCPaths(t *testing.T) {
	exe := `\\server\share\Sonar 中文\sonar.exe`
	plan := buildWindowsRegistryPlan(exe, true)
	wantOpen := `"` + exe + `" "%1"`
	if got, _ := lookupPlanValue(plan, `Software\Classes\*\shell\SonarOpen\command`, ""); got != wantOpen {
		t.Fatalf("open command = %q, want %q", got, wantOpen)
	}
	if got, _ := lookupPlanValue(plan, `Software\Classes\Directory\shell\SonarOpen`, "Icon"); got != exe+",0" {
		t.Fatalf("icon = %q, want %q", got, exe+",0")
	}
	if got, _ := lookupPlanValue(plan, `Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe`, "Path"); got != `\\server\share\Sonar 中文` {
		t.Fatalf("App Paths Path = %q", got)
	}
	if got := windowsBaseName(exe); got != "sonar.exe" {
		t.Fatalf("windowsBaseName(%q) = %q", exe, got)
	}
	if got := windowsExeDir(exe); got != `\\server\share\Sonar 中文` {
		t.Fatalf("windowsExeDir(%q) = %q", exe, got)
	}
	// Defaults and surrounding quotes are normalized before generating commands.
	quotedPlan := buildWindowsRegistryPlan(` "`+exe+`" `, false)
	if quotedPlan.Exe != exe {
		t.Fatalf("quoted exe normalized to %q, want %q", quotedPlan.Exe, exe)
	}
}

func seedOpenWithState(store *fakeRegistryStore) {
	// State owned by internal/fileops (Issue #278) that osmenu must preserve.
	_ = store.SetString(`Software\Classes\Sonar.Folder`, "", "Sonar Folder")
	_ = store.SetString(`Software\Classes\Sonar.File`, "", "Sonar File")
	_ = store.SetString(`Software\Classes\Sonar.File\DefaultIcon`, "", `C:\Program Files\Sonar\sonar.ico,0`)
	_ = store.SetString(`Software\Classes\Sonar.File\shell\open\command`, "", `"C:\Program Files\Sonar\sonar.exe" "%1"`)
	_ = store.SetString(`Software\Classes\Applications\sonar.exe`, "FriendlyAppName", "Sonar")
	_ = store.SetString(`Software\Classes\Applications\sonar.exe\shell\open\command`, "", `"C:\Program Files\Sonar\sonar.exe" "%1"`)
	_ = store.SetString(`Software\Classes\Applications\sonar.exe\SupportedTypes`, "*", "")
	_ = store.SetString(`Software\Classes\*\OpenWithProgids`, "Sonar.File", "")
}

func TestWindowsInstallUninstallStatusAndPreference(t *testing.T) {
	store := newFakeRegistryStore()
	exe := `C:\Users\张三\Programs\Sonar\sonar.exe`
	seedOpenWithState(store)
	// Pre-existing unrelated entries must survive install/uninstall.
	_ = store.SetString(`Software\Classes\Directory\shell\Other`, "", "Other")
	_ = store.SetString(`Software\Classes\.txt\OpenWithProgids`, "Other.App", "")
	_ = store.SetString(`Software\Sonar`, "InstallDir", `C:\Users\张三\Programs\Sonar`)

	status := windowsShellStatus(store, exe, true)
	if !status.Supported || !status.Managed || status.Installed {
		t.Fatalf("initial status = %+v", status)
	}

	if err := installWindowsShell(store, exe, true); err != nil {
		t.Fatalf("installWindowsShell: %v", err)
	}
	status = windowsShellStatus(store, exe, true)
	if !status.Installed {
		t.Fatalf("status after install = %+v, want installed", status)
	}
	if enabled, ok := store.GetDWORD(windowsShellPrefKey, windowsShellPrefValue); !ok || enabled != 1 {
		t.Fatalf("preference after install = %d (ok=%v), want 1", enabled, ok)
	}
	if got, ok := store.GetString(`Software\Classes\Directory\shell\SonarOpen`, ""); !ok || got != "在 Sonar 中打开" {
		t.Fatalf("folder verb label = %q (ok=%v)", got, ok)
	}
	if got, ok := store.GetString(`Software\Classes\*\shell\SonarSend\command`, ""); !ok || got != `"`+exe+`" send "%1"` {
		t.Fatalf("send command = %q (ok=%v)", got, ok)
	}
	if got, ok := store.GetString(`Software\Classes\Directory\Background\shell\SonarOpen\command`, ""); !ok || got != `"`+exe+`" "%V"` {
		t.Fatalf("background command = %q (ok=%v)", got, ok)
	}
	if got, ok := store.GetString(`Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe`, ""); !ok || got != exe {
		t.Fatalf("App Paths default = %q (ok=%v), want %q", got, ok, exe)
	}

	// Status ties installation to the current executable path.
	if st := windowsShellStatus(store, `C:\Old\sonar.exe`, true); st.Installed {
		t.Fatalf("status must be false for a different executable path: %+v", st)
	}

	if err := uninstallWindowsShell(store, exe, true); err != nil {
		t.Fatalf("uninstallWindowsShell: %v", err)
	}
	status = windowsShellStatus(store, exe, true)
	if status.Installed {
		t.Fatalf("status after uninstall = %+v, want not installed", status)
	}
	if enabled, ok := store.GetDWORD(windowsShellPrefKey, windowsShellPrefValue); !ok || enabled != 0 {
		t.Fatalf("preference after uninstall = %d (ok=%v), want 0", enabled, ok)
	}
	for _, check := range buildWindowsRegistryPlan(exe, true).CommandChecks {
		if _, ok := store.GetString(check.Key, check.Name); ok {
			t.Errorf("command key %s still present after uninstall", check.Key)
		}
	}
	if _, ok := store.GetString(`Software\Microsoft\Windows\CurrentVersion\App Paths\sonar.exe`, ""); ok {
		t.Error("App Paths entry still present after uninstall")
	}
	// #278 open-with keys must survive #276 uninstall/toggle changes.
	for _, check := range []struct {
		key, name, want string
	}{
		{`Software\Classes\Sonar.Folder`, "", "Sonar Folder"},
		{`Software\Classes\Sonar.File`, "", "Sonar File"},
		{`Software\Classes\Sonar.File\DefaultIcon`, "", `C:\Program Files\Sonar\sonar.ico,0`},
		{`Software\Classes\Applications\sonar.exe`, "FriendlyAppName", "Sonar"},
		{`Software\Classes\Applications\sonar.exe\SupportedTypes`, "*", ""},
		{`Software\Classes\*\OpenWithProgids`, "Sonar.File", ""},
	} {
		if got, ok := store.GetString(check.key, check.name); !ok || got != check.want {
			t.Errorf("fileops-owned %s [%s] = %q (ok=%v), want %q preserved", check.key, check.name, got, ok, check.want)
		}
	}
	// Unrelated entries and user configuration remain untouched.
	for _, key := range []string{
		`Software\Classes\Directory\shell\Other`,
		`Software\Sonar`,
	} {
		if len(store.strings[key]) == 0 {
			t.Errorf("unrelated key %s was removed by uninstall", key)
		}
	}
	if got, _ := store.GetString(`Software\Sonar`, "InstallDir"); got != `C:\Users\张三\Programs\Sonar` {
		t.Errorf("Software\\Sonar InstallDir changed: %q", got)
	}
}

func TestWindowsEnsureInstalledRespectsPreference(t *testing.T) {
	exe := `C:\Users\Alice\Programs\Sonar\sonar.exe`

	// Fresh portable start (no preference) defaults to installing.
	store := newFakeRegistryStore()
	if err := ensureWindowsShell(store, exe, false); err != nil {
		t.Fatalf("ensure fresh: %v", err)
	}
	if st := windowsShellStatus(store, exe, false); !st.Installed {
		t.Fatalf("fresh ensure did not install: %+v", st)
	}

	// Disabled preference is preserved even when #278 keeps Open with registered.
	disabled := newFakeRegistryStore()
	seedOpenWithState(disabled)
	_ = disabled.SetDWORD(windowsShellPrefKey, windowsShellPrefValue, 0)
	if st := windowsShellStatus(disabled, exe, false); st.Installed {
		t.Fatalf("open-with keys alone must not count as context menu installed: %+v", st)
	}
	if err := ensureWindowsShell(disabled, exe, false); err != nil {
		t.Fatalf("ensure disabled: %v", err)
	}
	if st := windowsShellStatus(disabled, exe, false); st.Installed {
		t.Fatalf("disabled preference was overridden: %+v", st)
	}
	if enabled, _ := disabled.GetDWORD(windowsShellPrefKey, windowsShellPrefValue); enabled != 0 {
		t.Fatalf("disabled preference changed to %d", enabled)
	}

	// Enabled preference with missing/outdated keys is repaired.
	repair := newFakeRegistryStore()
	_ = repair.SetDWORD(windowsShellPrefKey, windowsShellPrefValue, 1)
	_ = repair.SetString(`Software\Classes\Directory\shell\SonarOpen\command`, "", `"C:\Old\sonar.exe" "%1"`)
	if err := ensureWindowsShell(repair, exe, false); err != nil {
		t.Fatalf("ensure repair: %v", err)
	}
	if st := windowsShellStatus(repair, exe, false); !st.Installed {
		t.Fatalf("ensure did not repair stale paths: %+v", st)
	}
}

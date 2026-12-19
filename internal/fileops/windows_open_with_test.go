package fileops

import (
	"strings"
	"testing"
)

func TestWindowsOpenWithRegistryValues(t *testing.T) {
	exe := `C:\Program Files\Sonar\sonar.exe`
	entries := windowsOpenWithRegistryValues(exe)
	if len(entries) == 0 {
		t.Fatal("expected registry values")
	}
	byKey := make(map[string]map[string]string)
	for _, entry := range entries {
		if byKey[entry.Key] == nil {
			byKey[entry.Key] = make(map[string]string)
		}
		byKey[entry.Key][entry.Name] = entry.Value
	}
	wantCommand := `"C:\Program Files\Sonar\sonar.exe" "%1"`
	for _, progID := range []string{WindowsFolderProgID, WindowsFileProgID} {
		if got := byKey[progID+`\shell\open\command`][""]; got != wantCommand {
			t.Fatalf("%s open command = %q, want %q", progID, got, wantCommand)
		}
		if got := byKey[progID+`\Application`]["ApplicationName"]; got != "Sonar" {
			t.Fatalf("%s ApplicationName = %q", progID, got)
		}
	}
	if got := byKey[`Applications\sonar.exe`]["FriendlyAppName"]; got != "Sonar" {
		t.Fatalf("FriendlyAppName = %q", got)
	}
	if got := byKey[`Applications\sonar.exe\shell\open\command`][""]; got != wantCommand {
		t.Fatalf("Applications open command = %q, want %q", got, wantCommand)
	}
	for _, check := range []struct {
		key  string
		name string
	}{
		{`Directory\OpenWithProgids`, WindowsFolderProgID},
		{`Folder\OpenWithProgids`, WindowsFolderProgID},
		{`*\OpenWithProgids`, WindowsFileProgID},
		{`AllFilesystemObjects\OpenWithProgids`, WindowsFileProgID},
	} {
		if _, ok := byKey[check.key][check.name]; !ok {
			t.Fatalf("missing OpenWithProgids value %s under %s", check.name, check.key)
		}
	}
	if _, ok := byKey[`Applications\sonar.exe\SupportedTypes`]["*"]; !ok {
		t.Fatal("missing Applications SupportedTypes wildcard")
	}
	if got := windowsOpenWithRegistryValues("  "); len(got) != 0 {
		t.Fatalf("blank exe path produced entries: %+v", got)
	}
	if !strings.Contains(wantCommand, `sonar.exe`) {
		t.Fatal("unexpected command fixture")
	}
}

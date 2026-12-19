package packaging

import (
	"os"
	"strings"
	"testing"
)

func TestMacOSInfoPlistDeclaresFolderAndFileOpenTypes(t *testing.T) {
	data, err := os.ReadFile("macos/Info.plist.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	plist := string(data)
	for _, want := range []string{
		"<key>CFBundleDocumentTypes</key>",
		"<string>public.folder</string>",
		"<string>public.data</string>",
		"<string>public.content</string>",
		"<key>LSHandlerRank</key>",
		"<string>Alternate</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Fatalf("Info.plist is missing %q", want)
		}
	}
	// Keep the existing macOS Services "Send to Sonar" integration intact.
	for _, want := range []string{
		"<key>NSServices</key>",
		"<string>Send to Sonar</string>",
		"<string>sendToSonar</string>",
		"<string>public.file-url</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Fatalf("Info.plist lost Services entry %q", want)
		}
	}
}

func desktopKeyValues(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok {
			out[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	return out
}

func TestLinuxDesktopEntryOpensFoldersAndFileURLs(t *testing.T) {
	entry := desktopKeyValues(t, "linux/sonar.desktop")
	if got := entry["Exec"]; got != "sonar %U" {
		t.Fatalf("desktop Exec = %q, want %q", got, "sonar %U")
	}
	if !strings.Contains(entry["MimeType"], "inode/directory") {
		t.Fatalf("desktop MimeType = %q, want inode/directory", entry["MimeType"])
	}
	if entry["Type"] != "Application" {
		t.Fatalf("desktop Type = %q, want Application", entry["Type"])
	}
}

func TestWindowsInstallerRegistersAndCleansOpenWithAssociations(t *testing.T) {
	data, err := os.ReadFile("windows/installer.nsi")
	if err != nil {
		t.Fatal(err)
	}
	script := string(data)
	for _, want := range []string{
		`Software\Classes\Sonar.Folder`,
		`Software\Classes\Sonar.File`,
		`Software\Classes\Applications\sonar.exe`,
		`Directory\OpenWithProgids`,
		`Folder\OpenWithProgids`,
		`*\OpenWithProgids`,
		`AllFilesystemObjects\OpenWithProgids`,
		`'"$INSTDIR\sonar.exe" "%1"'`,
		`DeleteRegKey HKCU "Software\Classes\Sonar.Folder"`,
		`DeleteRegKey HKCU "Software\Classes\Sonar.File"`,
		`DeleteRegKey HKCU "Software\Classes\Applications\sonar.exe"`,
		`DeleteRegValue HKCU "Software\Classes\Directory\OpenWithProgids" "Sonar.Folder"`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("installer.nsi is missing %q", want)
		}
	}
}

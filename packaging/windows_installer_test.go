package packaging

import (
	"os"
	"strings"
	"testing"
)

func readWindowsInstallerScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("windows/installer.nsi")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWindowsInstallerRegistersShellIntegration(t *testing.T) {
	nsi := readWindowsInstallerScript(t)

	requiredSnippets := []string{
		"Section \"$(SEC_SHELL)\" SecShell",
		"LangString SHELL_OPEN_IN 1033 \"Open in Sonar\"",
		"LangString SHELL_OPEN_IN 2052 \"在 Sonar 中打开\"",
		"LangString SHELL_OPEN_WITH 1033 \"Open with Sonar\"",
		"LangString SHELL_OPEN_WITH 2052 \"用 Sonar 打开\"",
		"LangString SHELL_SEND 1033 \"Send to Sonar\"",
		"LangString SHELL_SEND 2052 \"发送到 Sonar\"",
		"WriteRegStr HKCU \"Software\\Classes\\Directory\\shell\\SonarOpen\" \"\" \"$(SHELL_OPEN_IN)\"",
		"WriteRegStr HKCU \"Software\\Classes\\Directory\\shell\\SonarOpen\" \"Icon\" \"$INSTDIR\\sonar.exe,0\"",
		"WriteRegStr HKCU \"Software\\Classes\\Directory\\shell\\SonarOpen\\command\" \"\" '\"$INSTDIR\\sonar.exe\" \"%1\"'",
		"WriteRegStr HKCU \"Software\\Classes\\*\\shell\\SonarOpen\" \"\" \"$(SHELL_OPEN_WITH)\"",
		"WriteRegStr HKCU \"Software\\Classes\\*\\shell\\SonarOpen\\command\" \"\" '\"$INSTDIR\\sonar.exe\" \"%1\"'",
		"WriteRegStr HKCU \"Software\\Classes\\*\\shell\\SonarSend\" \"\" \"$(SHELL_SEND)\"",
		"WriteRegStr HKCU \"Software\\Classes\\*\\shell\\SonarSend\\command\" \"\" '\"$INSTDIR\\sonar.exe\" send \"%1\"'",
		"WriteRegStr HKCU \"Software\\Classes\\Directory\\Background\\shell\\SonarOpen\" \"\" \"$(SHELL_OPEN_IN)\"",
		"WriteRegStr HKCU \"Software\\Classes\\Directory\\Background\\shell\\SonarOpen\\command\" \"\" '\"$INSTDIR\\sonar.exe\" \"%V\"'",
		"WriteRegStr HKCU \"Software\\Microsoft\\Windows\\CurrentVersion\\App Paths\\sonar.exe\" \"\" \"$INSTDIR\\sonar.exe\"",
		"WriteRegStr HKCU \"Software\\Microsoft\\Windows\\CurrentVersion\\App Paths\\sonar.exe\" \"Path\" \"$INSTDIR\"",
		"WriteRegDWORD HKCU \"Software\\Sonar\\ShellIntegration\" \"Enabled\" 1",
		"!insertmacro MUI_DESCRIPTION_TEXT ${SecShell} \"$(SEC_SHELL_DESC)\"",
	}
	for _, want := range requiredSnippets {
		if !strings.Contains(nsi, want) {
			t.Errorf("installer.nsi missing %q", want)
		}
	}

	if got := strings.Count(nsi, "'\"$INSTDIR\\sonar.exe\" \"%1\"'"); got < 4 {
		t.Errorf("expected at least 4 quoted %%1 open commands, got %d", got)
	}

	// #278 owns default association / Open with registration (in SecMain).
	// SecShell must only own context-menu verbs and App Paths so it does not
	// overwrite the fileops registration or icon choices.
	start := strings.Index(nsi, "Section \"$(SEC_SHELL)\" SecShell")
	end := strings.Index(nsi[start:], "SectionEnd")
	if start < 0 || end < 0 {
		t.Fatal("cannot locate SecShell section")
	}
	shellSection := nsi[start : start+end]
	for _, forbidden := range []string{
		`Software\Classes\Sonar.File`,
		`Software\Classes\Applications\sonar.exe`,
		`Software\Classes\*\OpenWithProgids`,
	} {
		if strings.Contains(shellSection, forbidden) {
			t.Errorf("SecShell must not duplicate #278 registration %q", forbidden)
		}
	}
}

func TestWindowsInstallerCleansShellIntegrationAndRespectsPreference(t *testing.T) {
	nsi := readWindowsInstallerScript(t)

	cleanupLines := []string{
		"DeleteRegKey HKCU \"Software\\Classes\\Directory\\shell\\SonarOpen\"",
		"DeleteRegKey HKCU \"Software\\Classes\\*\\shell\\SonarOpen\"",
		"DeleteRegKey HKCU \"Software\\Classes\\*\\shell\\SonarSend\"",
		"DeleteRegKey HKCU \"Software\\Classes\\Directory\\Background\\shell\\SonarOpen\"",
		"DeleteRegKey HKCU \"Software\\Microsoft\\Windows\\CurrentVersion\\App Paths\\sonar.exe\"",
		"DeleteRegKey HKCU \"Software\\Classes\\Sonar.File\"",
		"DeleteRegKey HKCU \"Software\\Classes\\Applications\\sonar.exe\"",
		"DeleteRegValue HKCU \"Software\\Classes\\*\\OpenWithProgids\" \"Sonar.File\"",
	}
	for _, want := range cleanupLines {
		if !strings.Contains(nsi, want) {
			t.Errorf("installer.nsi missing uninstall cleanup %q", want)
		}
	}

	prefSnippets := []string{
		"ReadRegDWORD $0 HKCU \"Software\\Sonar\\ShellIntegration\" \"Enabled\"",
		"StrCmp $0 \"0\" shellDone",
		"ReadRegDWORD $R0 HKCU \"Software\\Sonar\\ShellIntegration\" \"Enabled\"",
		"SectionSetFlags ${SecShell} 0",
		"Function .onInstSuccess",
		"SectionGetFlags ${SecShell} $0",
		"WriteRegDWORD HKCU \"Software\\Sonar\\ShellIntegration\" \"Enabled\" 0",
	}
	for _, want := range prefSnippets {
		if !strings.Contains(nsi, want) {
			t.Errorf("installer.nsi missing preference handling %q", want)
		}
	}

	uninstallStart := strings.Index(nsi, "Section \"Uninstall\"")
	if uninstallStart < 0 {
		t.Fatal("installer.nsi has no Uninstall section")
	}
	uninstallEnd := strings.Index(nsi[uninstallStart:], "Function .onInit")
	if uninstallEnd < 0 {
		t.Fatal("installer.nsi has no Uninstall section end")
	}
	uninstall := nsi[uninstallStart : uninstallStart+uninstallEnd]
	for _, want := range cleanupLines {
		if !strings.Contains(uninstall, want) {
			t.Errorf("cleanup %q is not inside the Uninstall section", want)
		}
	}
	if strings.Contains(uninstall, "WriteRegDWORD HKCU \"Software\\Sonar\\ShellIntegration\" \"Enabled\" 1") {
		t.Error("Uninstall section must not re-enable shell integration")
	}
}

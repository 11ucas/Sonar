package osmenu

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOSMenuPathsShellQuoteAndFileExists(t *testing.T) {
	// Implementation uses filepath.Join; construct expectations the same way
	// so Linux/macOS keep POSIX paths and Windows matches its separators.
	if got, want := nautilusScriptPath("/Users/alice"), filepath.Join("/Users/alice", ".local", "share", "nautilus", "scripts", "Send to Sonar"); got != want {
		t.Fatalf("nautilusScriptPath = %q, want %q", got, want)
	}
	if got, want := dolphinServiceMenuPath("/Users/alice"), filepath.Join("/Users/alice", ".local", "share", "kio", "servicemenus", "sonar-send.desktop"); got != want {
		t.Fatalf("dolphinServiceMenuPath = %q, want %q", got, want)
	}

	quotes := map[string]string{
		"":               "''",
		"/usr/bin/sonar": "'/usr/bin/sonar'",
		"/tmp/a b":       "'/tmp/a b'",
		"it's":           `'it'\''s'`,
		"a'b'c":          `'a'\''b'\''c'`,
	}
	for in, want := range quotes {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}

	dir := t.TempDir()
	file := filepath.Join(dir, "entry")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !fileExists(file) {
		t.Fatal("expected regular file to exist")
	}
	if fileExists(dir) {
		t.Fatal("directory must not be treated as an installed menu file")
	}
	if fileExists(filepath.Join(dir, "missing")) || fileExists("") {
		t.Fatal("missing or empty paths must not exist")
	}
}

func TestCurrentStatusPlatformContract(t *testing.T) {
	st := CurrentStatus()
	switch runtime.GOOS {
	case "darwin":
		want := Status{
			Supported: true,
			Managed:   false,
			Installed: true,
			Detail:    "macOS Services (Info.plist NSServices)",
		}
		if st != want {
			t.Fatalf("darwin status = %+v, want %+v", st, want)
		}
	case "linux":
		if !st.Supported || !st.Managed || st.Detail != "Nautilus / Dolphin" {
			t.Fatalf("linux status = %+v, want supported+managed Nautilus / Dolphin", st)
		}
	case "windows":
		if !st.Supported || !st.Managed || st.Detail != "Windows Explorer context menu & Jump List" {
			t.Fatalf("windows status = %+v, want supported+managed Explorer context menu", st)
		}
	default:
		if st != (Status{}) {
			t.Fatalf("unsupported platform status = %+v, want zero", st)
		}
	}
}

func TestEnsureInstalledIsNoopOutsideWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows EnsureInstalled intentionally writes the per-user registry")
	}
	if err := EnsureInstalled(); err != nil {
		t.Fatalf("EnsureInstalled no-op failed: %v", err)
	}
}

package clientcfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func testOptions(t *testing.T) Options {
	t.Helper()
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	return Options{
		BinaryPath: filepath.FromSlash("/Applications/Sonar.app/Contents/MacOS/sonar"),
		HomeDir:    home,
		AppDataDir: filepath.Join(home, "AppData", "Roaming"),
		GOOS:       "darwin",
	}
}

func resolvedBinary(opts Options) string {
	return ResolveBinaryPath(opts.BinaryPath, opts.GOOS)
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%s is not valid JSON: %v\n%s", path, err, data)
	}
	return doc
}

func readTOML(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if _, err := toml.Decode(string(data), &doc); err != nil {
		t.Fatalf("%s is not valid TOML: %v\n%s", path, err, data)
	}
	return doc
}

func TestResolveBinaryPath(t *testing.T) {
	binPath := filepath.FromSlash("/usr/local/bin/sonar")
	wantAbs, err := filepath.Abs(binPath)
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}
	if got := ResolveBinaryPath("  "+binPath+"  ", "darwin"); got != wantAbs {
		t.Fatalf("ResolveBinaryPath = %q, want %q", got, wantAbs)
	}
	if got := ResolveBinaryPath("relative/sonar", "darwin"); !filepath.IsAbs(got) {
		t.Fatalf("relative path was not absolutized: %q", got)
	}
	got := ResolveBinaryPath("", "darwin")
	if got == "" {
		t.Skip("os.Executable unavailable in this environment")
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("executable path is not absolute: %q", got)
	}
}

func TestListClientsPathsAndSpecs(t *testing.T) {
	opts := testOptions(t)
	specs := ListClients(opts)
	if len(specs) != 4 {
		t.Fatalf("got %d specs, want 4", len(specs))
	}
	byID := map[ClientID]ClientSpec{}
	for _, spec := range specs {
		byID[spec.ID] = spec
		if spec.DisplayName == "" || spec.ConfigPath == "" {
			t.Fatalf("incomplete spec: %+v", spec)
		}
		if spec.Configured {
			t.Fatalf("%s reported configured on a empty home", spec.ID)
		}
		if !spec.SupportsAutoWrite {
			t.Fatalf("%s should support auto write", spec.ID)
		}
	}
	if got, want := byID[ClientClaudeCode].ConfigPath, filepath.Join(opts.HomeDir, ".claude.json"); got != want {
		t.Fatalf("claude code path = %q, want %q", got, want)
	}
	if got, want := byID[ClientCodexCLI].ConfigPath, filepath.Join(opts.HomeDir, ".codex", "config.toml"); got != want {
		t.Fatalf("codex path = %q, want %q", got, want)
	}
	if got, want := byID[ClientCursor].ConfigPath, filepath.Join(opts.HomeDir, ".cursor", "mcp.json"); got != want {
		t.Fatalf("cursor path = %q, want %q", got, want)
	}
	if got, want := byID[ClientClaudeDesktop].ConfigPath,
		filepath.Join(opts.HomeDir, "Library", "Application Support", "Claude", "claude_desktop_config.json"); got != want {
		t.Fatalf("claude desktop path = %q, want %q", got, want)
	}

	claudeCmd := byID[ClientClaudeCode].CLICommand
	if !strings.Contains(claudeCmd, "claude mcp add --transport stdio --scope user sonar --") ||
		!strings.Contains(claudeCmd, "mcp") {
		t.Fatalf("unexpected claude command: %q", claudeCmd)
	}
	codexCmd := byID[ClientCodexCLI].CLICommand
	if !strings.Contains(codexCmd, "codex mcp add sonar --") {
		t.Fatalf("unexpected codex command: %q", codexCmd)
	}
	if !strings.Contains(byID[ClientCodexCLI].Snippet, "[mcp_servers.sonar]") {
		t.Fatalf("unexpected codex snippet: %q", byID[ClientCodexCLI].Snippet)
	}
	if !strings.Contains(byID[ClientCursor].Snippet, `"mcpServers"`) {
		t.Fatalf("unexpected cursor snippet: %q", byID[ClientCursor].Snippet)
	}

	// Windows and Linux Claude Desktop paths.
	win := opts
	win.GOOS = "windows"
	winSpecs := ListClients(win)
	for _, spec := range winSpecs {
		if spec.ID == ClientClaudeDesktop {
			if want := filepath.Join(opts.AppDataDir, "Claude", "claude_desktop_config.json"); spec.ConfigPath != want {
				t.Fatalf("windows claude desktop path = %q, want %q", spec.ConfigPath, want)
			}
		}
	}
	linux := opts
	linux.GOOS = "linux"
	for _, spec := range ListClients(linux) {
		if spec.ID == ClientClaudeDesktop {
			if want := filepath.Join(opts.HomeDir, ".config", "Claude", "claude_desktop_config.json"); spec.ConfigPath != want {
				t.Fatalf("linux claude desktop path = %q, want %q", spec.ConfigPath, want)
			}
		}
	}
}

func TestShellQuoteHandlesSpaces(t *testing.T) {
	opts := testOptions(t)
	opts.BinaryPath = filepath.FromSlash("/Applications/Sonar App.app/sonar")
	quoted := `"` + resolvedBinary(opts) + `"`
	for _, spec := range ListClients(opts) {
		if spec.ID == ClientClaudeCode || spec.ID == ClientCodexCLI {
			if !strings.Contains(spec.CLICommand, quoted) {
				t.Fatalf("%s did not quote the binary: %q", spec.ID, spec.CLICommand)
			}
		}
	}
}

func TestInstallJSONPreservesExistingServers(t *testing.T) {
	for _, id := range []ClientID{ClientCursor, ClientClaudeDesktop, ClientClaudeCode} {
		t.Run(string(id), func(t *testing.T) {
			opts := testOptions(t)
			path, err := configPath(id, normalizedOptions(opts))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			existing := `{
  "theme": "dark",
  "mcpServers": {
    "other": {"command": "/opt/other", "args": ["serve"]},
    "sonar": {"command": "/old/sonar", "args": ["mcp"], "env": {"STALE": "1"}}
  },
  "unknownSection": {"keep": [1, 2, 3]}
}`
			if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
				t.Fatal(err)
			}

			gotPath, backup, err := Install(id, opts)
			if err != nil {
				t.Fatalf("Install: %v", err)
			}
			if gotPath != path {
				t.Fatalf("path = %q, want %q", gotPath, path)
			}
			if backup != path+".bak" {
				t.Fatalf("backup = %q, want %q", backup, path+".bak")
			}
			bak, err := os.ReadFile(backup)
			if err != nil || string(bak) != existing {
				t.Fatalf("backup content mismatch: %v\n%s", err, bak)
			}

			doc := readJSON(t, path)
			if doc["theme"] != "dark" {
				t.Fatalf("unrelated key lost: %+v", doc)
			}
			if unknown, ok := doc["unknownSection"].(map[string]any); !ok || len(unknown["keep"].([]any)) != 3 {
				t.Fatalf("unknown section damaged: %+v", doc["unknownSection"])
			}
			servers := doc["mcpServers"].(map[string]any)
			if _, ok := servers["other"]; !ok {
				t.Fatalf("other MCP server lost: %+v", servers)
			}
			sonar := servers["sonar"].(map[string]any)
			if want := resolvedBinary(opts); sonar["command"] != want {
				t.Fatalf("command = %v, want %q", sonar["command"], want)
			}
			args := sonar["args"].([]any)
			if len(args) != 1 || args[0] != "mcp" {
				t.Fatalf("args = %+v", args)
			}
			if _, ok := sonar["env"]; ok {
				t.Fatalf("stale sonar entry fields must be replaced: %+v", sonar)
			}
			if !IsConfigured(id, opts) {
				t.Fatalf("%s not reported configured after Install", id)
			}

			// Installing twice must be idempotent and keep exactly one entry.
			if _, _, err := Install(id, opts); err != nil {
				t.Fatalf("second Install: %v", err)
			}
			servers = readJSON(t, path)["mcpServers"].(map[string]any)
			if len(servers) != 2 {
				t.Fatalf("servers after reinstall = %+v", servers)
			}

			if err := Uninstall(id, opts); err != nil {
				t.Fatalf("Uninstall: %v", err)
			}
			doc = readJSON(t, path)
			if _, ok := doc["mcpServers"].(map[string]any)["sonar"]; ok {
				t.Fatalf("sonar entry not removed: %+v", doc)
			}
			if _, ok := doc["mcpServers"].(map[string]any)["other"]; !ok {
				t.Fatalf("other server removed by Uninstall: %+v", doc)
			}
			if doc["theme"] != "dark" {
				t.Fatalf("unrelated key lost by Uninstall: %+v", doc)
			}
			if IsConfigured(id, opts) {
				t.Fatalf("%s still reported configured after Uninstall", id)
			}
		})
	}
}

func TestInstallFreshFileAndUninstall(t *testing.T) {
	opts := testOptions(t)
	path, backup, err := Install(ClientCursor, opts)
	if err != nil {
		t.Fatal(err)
	}
	if backup != "" {
		t.Fatalf("fresh install created a backup at %q", backup)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("fresh install left a .bak file: %v", err)
	}
	servers := readJSON(t, path)["mcpServers"].(map[string]any)
	sonar := servers["sonar"].(map[string]any)
	if want := resolvedBinary(opts); sonar["command"] != want {
		t.Fatalf("command = %v, want %q", sonar["command"], want)
	}
	// Uninstall on a file we created removes just the entry and drops the
	// now-empty mcpServers object.
	if err := Uninstall(ClientCursor, opts); err != nil {
		t.Fatal(err)
	}
	if _, ok := readJSON(t, path)["mcpServers"]; ok {
		t.Fatal("empty mcpServers should be dropped")
	}
	// Uninstalling again is a no-op, as is uninstalling a missing file.
	if err := Uninstall(ClientCursor, opts); err != nil {
		t.Fatalf("second Uninstall: %v", err)
	}
	if err := Uninstall(ClientClaudeCode, opts); err != nil {
		t.Fatalf("Uninstall missing file: %v", err)
	}
}

func TestInstallTOMLPreservesExistingConfig(t *testing.T) {
	opts := testOptions(t)
	path, err := configPath(ClientCodexCLI, normalizedOptions(opts))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `model = "gpt-5-codex"
approval_policy = "on-request"

[mcp_servers.other]
command = "/opt/other"
args = ["serve"]

[mcp_servers.sonar]
command = "/old/sonar"
args = ["mcp"]
env = { STALE = "1" }

[profiles.fast]
model = "gpt-5-codex-mini"
`
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	gotPath, backup, err := Install(ClientCodexCLI, opts)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if gotPath != path || backup != path+".bak" {
		t.Fatalf("paths = %q, %q", gotPath, backup)
	}
	if bak, err := os.ReadFile(backup); err != nil || string(bak) != existing {
		t.Fatalf("backup mismatch: %v", err)
	}

	doc := readTOML(t, path)
	if doc["model"] != "gpt-5-codex" || doc["approval_policy"] != "on-request" {
		t.Fatalf("top-level keys lost: %+v", doc)
	}
	if _, ok := doc["profiles"].(map[string]any)["fast"]; !ok {
		t.Fatalf("profile table lost: %+v", doc["profiles"])
	}
	servers := doc["mcp_servers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatalf("other server lost: %+v", servers)
	}
	sonar := servers["sonar"].(map[string]any)
	if want := resolvedBinary(opts); sonar["command"] != want {
		t.Fatalf("command = %v, want %q", sonar["command"], want)
	}
	if args := sonar["args"].([]any); len(args) != 1 || args[0] != "mcp" {
		t.Fatalf("args = %+v", sonar["args"])
	}
	if _, ok := sonar["env"]; ok {
		t.Fatalf("stale env should be replaced: %+v", sonar)
	}
	if !IsConfigured(ClientCodexCLI, opts) {
		t.Fatal("codex not reported configured")
	}

	if err := Uninstall(ClientCodexCLI, opts); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	doc = readTOML(t, path)
	servers = doc["mcp_servers"].(map[string]any)
	if _, ok := servers["sonar"]; ok {
		t.Fatalf("sonar entry not removed: %+v", servers)
	}
	if _, ok := servers["other"]; !ok {
		t.Fatalf("other server removed: %+v", servers)
	}
	if _, ok := doc["profiles"].(map[string]any)["fast"]; !ok {
		t.Fatalf("profile table removed by Uninstall: %+v", doc)
	}
	if IsConfigured(ClientCodexCLI, opts) {
		t.Fatal("codex still configured after Uninstall")
	}
}

func TestInstallTOMLFreshFile(t *testing.T) {
	opts := testOptions(t)
	path, backup, err := Install(ClientCodexCLI, opts)
	if err != nil {
		t.Fatal(err)
	}
	if backup != "" {
		t.Fatalf("fresh install created backup %q", backup)
	}
	servers := readTOML(t, path)["mcp_servers"].(map[string]any)
	if servers["sonar"].(map[string]any)["command"] != resolvedBinary(opts) {
		t.Fatalf("unexpected sonar entry: %+v", servers["sonar"])
	}
}

func TestInstallRejectsCorruptConfig(t *testing.T) {
	opts := testOptions(t)
	for _, id := range []ClientID{ClientCursor, ClientCodexCLI} {
		path, err := configPath(id, normalizedOptions(opts))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("this is {{{ not valid"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Install(id, opts); err == nil {
			t.Fatalf("%s: expected parse error", id)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != "this is {{{ not valid" {
			t.Fatalf("%s: corrupt file was modified: %q, %v", id, data, err)
		}
		if IsConfigured(id, opts) {
			t.Fatalf("%s: corrupt file reported configured", id)
		}
	}
}

func TestInstallFallsBackToCurrentExecutable(t *testing.T) {
	opts := testOptions(t)
	opts.BinaryPath = ""
	path, _, err := Install(ClientCursor, opts)
	if err != nil {
		t.Fatalf("Install should fall back to the current executable: %v", err)
	}
	sonar := readJSON(t, path)["mcpServers"].(map[string]any)["sonar"].(map[string]any)
	command, _ := sonar["command"].(string)
	if command == "" || !filepath.IsAbs(command) {
		t.Fatalf("fallback command = %q, want an absolute path", command)
	}
}

func TestInstallPermissionsAndAtomicWrite(t *testing.T) {
	opts := testOptions(t)
	path, err := configPath(ClientCursor, normalizedOptions(opts))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Install(ClientCursor, opts); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Fatalf("leftover temp file %q", entry.Name())
		}
	}
}

func TestUnknownClient(t *testing.T) {
	opts := testOptions(t)
	if _, _, err := Install("vscode", opts); err == nil {
		t.Fatal("Install accepted an unknown client")
	}
	if err := Uninstall("vscode", opts); err == nil {
		t.Fatal("Uninstall accepted an unknown client")
	}
	if IsConfigured("vscode", opts) {
		t.Fatal("IsConfigured accepted an unknown client")
	}
}

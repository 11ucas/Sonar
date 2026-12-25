// Package clientcfg writes Sonar's MCP server entry into AI client
// configuration files (Claude Code, Codex CLI, Cursor, Claude Desktop).
//
// Every installer preserves unrelated keys and other MCP servers, backs up an
// existing file to "<path>.bak" and writes atomically via a temp file + rename.
package clientcfg

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

// ClientID identifies a supported AI client.
type ClientID string

const (
	ClientClaudeCode    ClientID = "claude_code"
	ClientCodexCLI      ClientID = "codex_cli"
	ClientCursor        ClientID = "cursor"
	ClientClaudeDesktop ClientID = "claude_desktop"
)

// serverName is the MCP server key Sonar writes into every client config.
const serverName = "sonar"

// Options supplies the environment used to resolve config paths.
type Options struct {
	// BinaryPath is the Sonar executable used as the MCP command. When empty,
	// ResolveBinaryPath falls back to the current executable.
	BinaryPath string
	HomeDir    string
	AppDataDir string
	GOOS       string
}

// ClientSpec describes one client and its live configuration status.
type ClientSpec struct {
	ID                ClientID
	DisplayName       string
	ConfigPath        string
	CLICommand        string
	Snippet           string
	Configured        bool
	SupportsAutoWrite bool
}

// ErrUnknownClient is returned for IDs outside ClientID's constant set.
var ErrUnknownClient = errors.New("mcp/clientcfg: unknown client")

// ResolveBinaryPath prefers exePath and falls back to the running executable.
// On Windows, POSIX-style paths such as "/Applications/Sonar.app/..." or
// "/usr/local/bin/sonar" are drive-relative and must be anchored to the
// current drive before calling filepath.Abs.
func ResolveBinaryPath(exePath, goos string) string {
	if p := strings.TrimSpace(exePath); p != "" {
		if goos == "windows" && strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") {
			if cwd, err := os.Getwd(); err == nil && len(cwd) >= 2 && cwd[1] == ':' {
				p = cwd[:2] + p
			}
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		return filepath.Clean(p)
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Clean(exe)
}

// normalizedOptions fills environment defaults into opts.
func normalizedOptions(opts Options) Options {
	if strings.TrimSpace(opts.GOOS) == "" {
		opts.GOOS = runtime.GOOS
	}
	if strings.TrimSpace(opts.HomeDir) == "" {
		opts.HomeDir, _ = os.UserHomeDir()
	}
	if strings.TrimSpace(opts.HomeDir) != "" {
		if abs, err := filepath.Abs(opts.HomeDir); err == nil {
			opts.HomeDir = abs
		}
		opts.HomeDir = filepath.Clean(opts.HomeDir)
	}
	if strings.TrimSpace(opts.AppDataDir) == "" && opts.GOOS == "windows" {
		opts.AppDataDir = os.Getenv("APPDATA")
	}
	if strings.TrimSpace(opts.AppDataDir) != "" {
		opts.AppDataDir = filepath.Clean(opts.AppDataDir)
	}
	opts.BinaryPath = ResolveBinaryPath(opts.BinaryPath, opts.GOOS)
	return opts
}

// configPath returns the client's configuration file location.
func configPath(id ClientID, opts Options) (string, error) {
	switch id {
	case ClientClaudeCode:
		return filepath.Join(opts.HomeDir, ".claude.json"), nil
	case ClientCodexCLI:
		return filepath.Join(opts.HomeDir, ".codex", "config.toml"), nil
	case ClientCursor:
		return filepath.Join(opts.HomeDir, ".cursor", "mcp.json"), nil
	case ClientClaudeDesktop:
		switch opts.GOOS {
		case "darwin":
			return filepath.Join(opts.HomeDir, "Library", "Application Support", "Claude", "claude_desktop_config.json"), nil
		case "windows":
			base := opts.AppDataDir
			if base == "" {
				base = filepath.Join(opts.HomeDir, "AppData", "Roaming")
			}
			return filepath.Join(base, "Claude", "claude_desktop_config.json"), nil
		default:
			return filepath.Join(opts.HomeDir, ".config", "Claude", "claude_desktop_config.json"), nil
		}
	default:
		return "", ErrUnknownClient
	}
}

func displayName(id ClientID) string {
	switch id {
	case ClientClaudeCode:
		return "Claude Code"
	case ClientCodexCLI:
		return "Codex CLI"
	case ClientCursor:
		return "Cursor"
	case ClientClaudeDesktop:
		return "Claude Desktop"
	default:
		return string(id)
	}
}

func cliCommand(id ClientID, binary string) string {
	quoted := shellQuote(binary)
	switch id {
	case ClientClaudeCode:
		return fmt.Sprintf("claude mcp add --transport stdio --scope user %s -- %s mcp", serverName, quoted)
	case ClientCodexCLI:
		return fmt.Sprintf("codex mcp add %s -- %s mcp", serverName, quoted)
	case ClientCursor:
		return "Add the snippet below to ~/.cursor/mcp.json (or run Cursor → Settings → MCP)"
	case ClientClaudeDesktop:
		return ""
	default:
		return ""
	}
}

func snippet(id ClientID, binary string) string {
	switch id {
	case ClientCodexCLI:
		return fmt.Sprintf("[mcp_servers.%s]\ncommand = %q\nargs = [\"mcp\"]\n", serverName, binary)
	default:
		return fmt.Sprintf(`{
  "mcpServers": {
    "%s": {
      "command": %q,
      "args": ["mcp"]
    }
  }
}`, serverName, binary)
	}
}

func shellQuote(path string) string {
	// On POSIX shells backslashes are escape characters; on Windows cmd/PowerShell
	// they are path separators and must be kept verbatim inside double quotes.
	if runtime.GOOS == "windows" {
		return `"` + strings.ReplaceAll(path, `"`, `""`) + `"`
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(path) + `"`
}

// ListClients returns specs for every supported client with live Configured
// status read from disk.
func ListClients(opts Options) []ClientSpec {
	opts = normalizedOptions(opts)
	ids := []ClientID{ClientClaudeCode, ClientCodexCLI, ClientCursor, ClientClaudeDesktop}
	out := make([]ClientSpec, 0, len(ids))
	for _, id := range ids {
		path, err := configPath(id, opts)
		spec := ClientSpec{
			ID:                id,
			DisplayName:       displayName(id),
			ConfigPath:        path,
			CLICommand:        cliCommand(id, opts.BinaryPath),
			Snippet:           snippet(id, opts.BinaryPath),
			SupportsAutoWrite: err == nil,
		}
		if err == nil {
			spec.Configured = IsConfigured(id, opts)
		}
		out = append(out, spec)
	}
	return out
}

// IsConfigured reports whether the sonar server entry already exists.
func IsConfigured(id ClientID, opts Options) bool {
	opts = normalizedOptions(opts)
	path, err := configPath(id, opts)
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	if id == ClientCodexCLI {
		var doc map[string]any
		if _, err := toml.Decode(string(data), &doc); err != nil {
			return false
		}
		servers, _ := doc["mcp_servers"].(map[string]any)
		_, ok := servers[serverName]
		return ok
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return false
	}
	servers, _ := doc["mcpServers"].(map[string]any)
	_, ok := servers[serverName]
	return ok
}

// Install merges the sonar server entry into the client config and returns
// the config path plus the backup path (empty when no file existed).
func Install(id ClientID, opts Options) (configPathOut string, backupPath string, err error) {
	opts = normalizedOptions(opts)
	target, err := configPath(id, opts)
	if err != nil {
		return "", "", err
	}
	if opts.BinaryPath == "" {
		return "", "", errors.New("mcp/clientcfg: sonar binary path is unknown")
	}
	var updated []byte
	if id == ClientCodexCLI {
		updated, backupPath, err = installTOML(target, id, opts.BinaryPath)
	} else {
		updated, backupPath, err = installJSON(target, opts.BinaryPath)
	}
	if err != nil {
		return "", "", err
	}
	if err := writeAtomic(target, updated); err != nil {
		return "", "", err
	}
	return target, backupPath, nil
}

// Uninstall removes only the sonar entry, leaving all other configuration
// intact. Missing files and missing entries are not errors.
func Uninstall(id ClientID, opts Options) error {
	opts = normalizedOptions(opts)
	target, err := configPath(id, opts)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var updated []byte
	if id == ClientCodexCLI {
		updated, err = removeTOMLServer(data)
	} else {
		updated, err = removeJSONServer(data)
	}
	if err != nil {
		return err
	}
	if updated == nil {
		return nil
	}
	return writeAtomic(target, updated)
}

func installJSON(target, binary string) ([]byte, string, error) {
	doc := map[string]any{}
	backup := ""
	data, err := os.ReadFile(target)
	switch {
	case err == nil:
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, "", fmt.Errorf("parse %s: %w", target, err)
			}
		}
		backup, err = writeBackup(target, data)
		if err != nil {
			return nil, "", err
		}
	case os.IsNotExist(err):
		// Fresh install.
	default:
		return nil, "", err
	}
	servers, ok := doc["mcpServers"].(map[string]any)
	if !ok {
		servers = map[string]any{}
	}
	servers[serverName] = map[string]any{
		"command": binary,
		"args":    []any{"mcp"},
	}
	doc["mcpServers"] = servers
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, "", err
	}
	return append(out, '\n'), backup, nil
}

func removeJSONServer(data []byte) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	servers, ok := doc["mcpServers"].(map[string]any)
	if !ok {
		return nil, nil
	}
	if _, ok := servers[serverName]; !ok {
		return nil, nil
	}
	delete(servers, serverName)
	if len(servers) == 0 {
		delete(doc, "mcpServers")
	} else {
		doc["mcpServers"] = servers
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func installTOML(target string, id ClientID, binary string) ([]byte, string, error) {
	doc := map[string]any{}
	backup := ""
	data, err := os.ReadFile(target)
	switch {
	case err == nil:
		if len(strings.TrimSpace(string(data))) > 0 {
			if _, err := toml.Decode(string(data), &doc); err != nil {
				return nil, "", fmt.Errorf("parse %s: %w", target, err)
			}
		}
		backup, err = writeBackup(target, data)
		if err != nil {
			return nil, "", err
		}
	case os.IsNotExist(err):
		// Fresh install.
	default:
		return nil, "", err
	}
	servers, ok := doc["mcp_servers"].(map[string]any)
	if !ok {
		servers = map[string]any{}
	}
	servers[serverName] = map[string]any{
		"command": binary,
		"args":    []any{"mcp"},
	}
	doc["mcp_servers"] = servers
	out, err := encodeTOML(doc)
	if err != nil {
		return nil, "", err
	}
	return out, backup, nil
}

func removeTOMLServer(data []byte) ([]byte, error) {
	doc := map[string]any{}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return nil, err
	}
	servers, ok := doc["mcp_servers"].(map[string]any)
	if !ok {
		return nil, nil
	}
	if _, ok := servers[serverName]; !ok {
		return nil, nil
	}
	delete(servers, serverName)
	if len(servers) == 0 {
		delete(doc, "mcp_servers")
	} else {
		doc["mcp_servers"] = servers
	}
	return encodeTOML(doc)
}

func encodeTOML(doc map[string]any) ([]byte, error) {
	var sb strings.Builder
	if err := toml.NewEncoder(&sb).Encode(doc); err != nil {
		return nil, err
	}
	return []byte(sb.String()), nil
}

func writeBackup(target string, data []byte) (string, error) {
	backup := target + ".bak"
	if err := writeFileAtomic(backup, data); err != nil {
		return "", err
	}
	return backup, nil
}

func writeAtomic(target string, data []byte) error {
	return writeFileAtomic(target, data)
}

// writeFileAtomic writes data to a temp file in the target directory, syncs
// it and renames it into place so readers never observe a partial file.
func writeFileAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+"-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		cleanup()
		return err
	}
	return nil
}

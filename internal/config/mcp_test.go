package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestDefaultMCPConfigIsDisabled(t *testing.T) {
	cfg := Default()
	if cfg.MCP.Enabled {
		t.Fatal("MCP must default to disabled")
	}
	if cfg.MCP.Mode != MCPModeReadOnly {
		t.Fatalf("mode = %q, want %q", cfg.MCP.Mode, MCPModeReadOnly)
	}
	if cfg.MCP.HTTPEnabled || cfg.MCP.WeChatEnabled {
		t.Fatalf("HTTP/WeChat must default off: %+v", cfg.MCP)
	}
	if len(cfg.MCP.Hosts) != 0 {
		t.Fatalf("hosts must default empty, got %+v", cfg.MCP.Hosts)
	}
	if port := cfg.MCP.EffectiveHTTPPort(); port != 0 {
		t.Fatalf("effective port = %d, want 0 while HTTP is off", port)
	}
}

func TestNormalizeMCPConfig(t *testing.T) {
	localDocs := filepath.FromSlash("/Users/me/Docs/")
	localDocsClean := filepath.FromSlash("/Users/me/Docs")
	got := NormalizeMCPConfig(MCPConfig{
		Enabled:  true,
		Mode:     "  SAFE_WRITE ",
		HTTPPort: 70000,
		Hosts: []MCPHostRule{
			{HostID: " local ", Permission: "READ", AllowedRoots: []string{localDocs, localDocsClean, "~ /x"}},
			{HostID: "s3-bucket", Permission: "read_write", AllowedRoots: []string{"invoices//2026/./", "/invoices/2026"}},
			{HostID: "", Permission: "read"},
			{HostID: "ssh-prod", Permission: "banana"},
			{HostID: "local", Permission: "read_write", AllowedRoots: []string{localDocsClean}},
		},
		DenylistExceptions: []string{" ~/.ssh/config ", "~/.ssh/config", "   "},
	})
	if got.Mode != MCPModeSafeWrite {
		t.Fatalf("mode = %q, want safe_write", got.Mode)
	}
	if got.HTTPPort != 0 {
		t.Fatalf("invalid port must clamp to 0, got %d", got.HTTPPort)
	}
	if len(got.Hosts) != 3 {
		t.Fatalf("empty host IDs must be dropped, got %+v", got.Hosts)
	}
	local, ok := got.HostRule("local")
	if !ok {
		t.Fatal("local rule missing")
	}
	if local.Permission != MCPHostPermReadWrite {
		t.Fatalf("later duplicate rule must win, got %q", local.Permission)
	}
	if !reflect.DeepEqual(local.AllowedRoots, []string{localDocsClean}) {
		t.Fatalf("local roots = %#v", local.AllowedRoots)
	}
	s3, ok := got.HostRule("s3-bucket")
	if !ok {
		t.Fatal("s3 rule missing")
	}
	if !reflect.DeepEqual(s3.AllowedRoots, []string{"/invoices/2026"}) {
		t.Fatalf("remote roots = %#v, want POSIX cleaning", s3.AllowedRoots)
	}
	ssh, ok := got.HostRule("ssh-prod")
	if !ok || ssh.Permission != MCPHostPermDeny {
		t.Fatalf("invalid permission must normalize to deny: %+v", ssh)
	}
	if !reflect.DeepEqual(got.DenylistExceptions, []string{"~/.ssh/config"}) {
		t.Fatalf("exceptions = %#v", got.DenylistExceptions)
	}
}

func TestMCPConfigTOMLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	localProjects := filepath.FromSlash("/Users/me/Projects")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.MCP = MCPConfig{
		Enabled:       true,
		Mode:          MCPModeSafeWrite,
		HTTPEnabled:   true,
		HTTPPort:      19843,
		WeChatEnabled: true,
	}
	cfg.MCP.SetHostRule(MCPHostRule{HostID: "local", Permission: MCPHostPermReadWrite, AllowedRoots: []string{localProjects}})
	cfg.MCP.SetHostRule(MCPHostRule{HostID: "s3-media", Permission: MCPHostPermRead})
	cfg.MCP.DenylistExceptions = []string{"~/.ssh/config"}

	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[mcp]") {
		t.Fatalf("mcp section missing:\n%s", raw)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.MCP, cfg.MCP) {
		t.Fatalf("roundtrip mismatch:\n got %+v\nwant %+v", loaded.MCP, cfg.MCP)
	}
	if got := loaded.MCP.EffectiveHTTPPort(); got != 19843 {
		t.Fatalf("effective port = %d, want 19843", got)
	}
}

func TestLoadNormalizesMCPConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	localDocsClean := filepath.FromSlash("/Users/me/Docs")
	raw := []byte(`[mcp]
enabled = true
mode = "SAFE_WRITE"
http_enabled = true
http_port = 99999

[[mcp.hosts]]
host_id = " local "
permission = "read_write"
allowed_roots = ["/Users/me/Docs/", "/Users/me/Docs"]

[[mcp.hosts]]
host_id = "s3-x"
permission = "read"
allowed_roots = ["//invoices/./2026/"]
`)
	if err := os.WriteFile(filepath.Join(ConfigDir(), "config.toml"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MCP.Mode != MCPModeSafeWrite || cfg.MCP.HTTPPort != 0 {
		t.Fatalf("unexpected normalized mcp: %+v", cfg.MCP)
	}
	if len(cfg.MCP.Hosts) != 2 {
		t.Fatalf("hosts = %+v", cfg.MCP.Hosts)
	}
	if cfg.MCP.Hosts[0].HostID != "local" || !reflect.DeepEqual(cfg.MCP.Hosts[0].AllowedRoots, []string{localDocsClean}) {
		t.Fatalf("local rule not normalized: %+v", cfg.MCP.Hosts[0])
	}
	if !reflect.DeepEqual(cfg.MCP.Hosts[1].AllowedRoots, []string{"/invoices/2026"}) {
		t.Fatalf("remote rule not POSIX-normalized: %+v", cfg.MCP.Hosts[1])
	}
	if got := cfg.MCP.EffectiveHTTPPort(); got != DefaultMCPHTTPPort {
		t.Fatalf("effective port = %d, want default %d", got, DefaultMCPHTTPPort)
	}
}

func TestMCPConfigHostRuleHelpers(t *testing.T) {
	var cfg MCPConfig
	if _, ok := cfg.HostRule("local"); ok {
		t.Fatal("empty config must not report a rule")
	}
	localA := filepath.FromSlash("/a/")
	localAClean := filepath.FromSlash("/a")
	cfg.SetHostRule(MCPHostRule{HostID: "local", Permission: "read", AllowedRoots: []string{localA}})
	rule, ok := cfg.HostRule("local")
	if !ok || rule.Permission != MCPHostPermRead || !reflect.DeepEqual(rule.AllowedRoots, []string{localAClean}) {
		t.Fatalf("unexpected rule: %+v (ok=%v)", rule, ok)
	}
	cfg.SetHostRule(MCPHostRule{HostID: "local", Permission: "read_write"})
	cfg.SetHostRule(MCPHostRule{HostID: "ssh", Permission: "read"})
	if len(cfg.Hosts) != 2 {
		t.Fatalf("SetHostRule must replace in place, got %+v", cfg.Hosts)
	}
	rule, _ = cfg.HostRule("local")
	if rule.Permission != MCPHostPermReadWrite {
		t.Fatalf("replacement failed: %+v", rule)
	}
	// Setting an empty host ID must be a no-op.
	var nilCfg *MCPConfig
	nilCfg.SetHostRule(MCPHostRule{HostID: "x", Permission: "read"})
	cfg.SetHostRule(MCPHostRule{HostID: "  "})
	if len(cfg.Hosts) != 2 {
		t.Fatalf("empty host ID created a rule: %+v", cfg.Hosts)
	}
}

func TestMCPConfigUnknownKeysSurviveLoad(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`[mcp]
enabled = false

[mcp.future]
keep = "me"
`)
	path := filepath.Join(ConfigDir(), "config.toml")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Fatalf("Load with unknown mcp keys: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(raw) {
		t.Fatalf("Load rewrote config without an [ai] section:\n%s", data)
	}
	var decoded map[string]any
	if _, err := toml.Decode(string(data), &decoded); err != nil {
		t.Fatal(err)
	}
}

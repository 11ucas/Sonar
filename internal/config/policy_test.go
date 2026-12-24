package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultPolicyConfigIsSafe(t *testing.T) {
	cfg := Default()
	if cfg.Policy.Enabled {
		t.Fatal("shared policy must default disabled")
	}
	if cfg.Policy.Mode != PolicyModeReadOnly {
		t.Fatalf("policy mode = %q, want read_only", cfg.Policy.Mode)
	}
	if cfg.Policy.Exec.Enabled {
		t.Fatal("exec must default disabled")
	}
	if cfg.Policy.Exec.DangerousMode != ExecDangerousBlock {
		t.Fatalf("exec dangerous mode = %q, want block", cfg.Policy.Exec.DangerousMode)
	}
	if len(cfg.Policy.Hosts) != 0 {
		t.Fatalf("policy hosts must default empty: %+v", cfg.Policy.Hosts)
	}
}

func TestNormalizePolicyConfig(t *testing.T) {
	cfg := NormalizePolicyConfig(PolicyConfig{
		Enabled: true,
		Mode:    " SAFE_WRITE ",
		Hosts: []PolicyHostRule{
			{HostID: "local", Permission: "READ_WRITE", AllowedRoots: []string{"/tmp/a/", "/tmp/a"}},
			{HostID: "ssh-prod", Permission: "EXEC"},
			{HostID: "bad", Permission: "unknown"},
			{HostID: ""},
		},
		DenylistExceptions: []string{" ~/.ssh/config ", "~/.ssh/config", ""},
		Exec: ExecConfig{
			Enabled:         true,
			DangerousMode:   " CONFIRM ",
			AllowedCommands: []string{" git ", "git", "go", ""},
			DeniedPatterns:  []string{" rm * ", "rm *"},
		},
	})
	if cfg.Mode != PolicyModeSafeWrite {
		t.Fatalf("mode = %q", cfg.Mode)
	}
	if len(cfg.Hosts) != 3 {
		t.Fatalf("hosts = %+v", cfg.Hosts)
	}
	if rule, ok := cfg.HostRule("ssh-prod"); !ok || rule.Permission != PolicyHostPermExec {
		t.Fatalf("exec host rule = %+v, ok=%v", rule, ok)
	}
	if rule, ok := cfg.HostRule("bad"); !ok || rule.Permission != PolicyHostPermDeny {
		t.Fatalf("invalid permission must normalize to deny: %+v", rule)
	}
	if !reflect.DeepEqual(cfg.DenylistExceptions, []string{"~/.ssh/config"}) {
		t.Fatalf("exceptions = %#v", cfg.DenylistExceptions)
	}
	if cfg.Exec.DangerousMode != ExecDangerousConfirm {
		t.Fatalf("dangerous mode = %q", cfg.Exec.DangerousMode)
	}
	if !reflect.DeepEqual(cfg.Exec.AllowedCommands, []string{"git", "go"}) {
		t.Fatalf("allowed commands = %#v", cfg.Exec.AllowedCommands)
	}
	if !reflect.DeepEqual(cfg.Exec.DeniedPatterns, []string{"rm *"}) {
		t.Fatalf("denied patterns = %#v", cfg.Exec.DeniedPatterns)
	}
}

func TestPolicyConfigTOMLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Policy.Enabled = true
	cfg.Policy.Mode = PolicyModeSafeWrite
	cfg.Policy.SetHostRule(PolicyHostRule{HostID: "local", Permission: PolicyHostPermReadWrite, AllowedRoots: []string{filepath.FromSlash("/Users/me/Work")}})
	cfg.Policy.SetHostRule(PolicyHostRule{HostID: "ssh-prod", Permission: PolicyHostPermExec})
	cfg.Policy.DenylistExceptions = []string{"~/.ssh/config"}
	cfg.Policy.Exec = ExecConfig{
		Enabled:         true,
		DangerousMode:   ExecDangerousConfirm,
		AllowedCommands: []string{"git", "go"},
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[policy]") || !strings.Contains(string(raw), "[policy.exec]") {
		t.Fatalf("policy sections missing:\n%s", raw)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Policy, cfg.Policy) {
		t.Fatalf("policy roundtrip mismatch:\n got %+v\nwant %+v", reloaded.Policy, cfg.Policy)
	}
}

func TestLoadNormalizesLegacyPolicyConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`[policy]
enabled = true
mode = "BOGUS"
[[policy.hosts]]
host_id = " local "
permission = "EXEC"
`)
	if err := os.WriteFile(filepath.Join(ConfigDir(), "config.toml"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Policy.Mode != PolicyModeReadOnly {
		t.Fatalf("invalid mode normalized to %q", cfg.Policy.Mode)
	}
	rule, ok := cfg.Policy.HostRule("local")
	if !ok || rule.Permission != PolicyHostPermExec {
		t.Fatalf("local exec rule = %+v, ok=%v", rule, ok)
	}
	if cfg.Policy.Exec.Enabled || cfg.Policy.Exec.DangerousMode != ExecDangerousBlock {
		t.Fatalf("exec defaults not applied: %+v", cfg.Policy.Exec)
	}
}

package config

import (
	pathpkg "path"
	"path/filepath"
	"strings"
)

// Shared policy modes and host permissions. They are consumed by every
// protected feature (MCP file gateway, provider exec, apply/rollback, ...).
const (
	PolicyModeReadOnly  = "read_only"
	PolicyModeSafeWrite = "safe_write"
)

const (
	PolicyHostPermDeny      = "deny"
	PolicyHostPermRead      = "read"
	PolicyHostPermReadWrite = "read_write"
	// PolicyHostPermExec grants command execution on a host. It is deliberately
	// separate from read/write file permissions (least privilege).
	PolicyHostPermExec = "exec"
)

// Exec dangerous-command handling modes.
const (
	// ExecDangerousBlock rejects dangerous commands outright (safe default).
	ExecDangerousBlock = "block"
	// ExecDangerousConfirm returns a confirmation-required verdict so the UI or
	// caller can ask the user before running a dangerous command.
	ExecDangerousConfirm = "confirm"
)

// PolicyHostRule grants policy access to one host, optionally limited to a set
// of roots. Roots are absolute filesystem paths for "local" and POSIX paths
// for remote hosts.
type PolicyHostRule struct {
	HostID       string   `toml:"host_id" json:"hostId"`
	Permission   string   `toml:"permission" json:"permission"` // "deny" | "read" | "read_write" | "exec"
	AllowedRoots []string `toml:"allowed_roots,omitempty" json:"allowedRoots,omitempty"`
}

// ExecConfig configures command-execution guardrails. Execution is disabled by
// default and every host must be explicitly granted the "exec" permission.
type ExecConfig struct {
	Enabled bool `toml:"enabled" json:"enabled"`
	// DangerousMode is "block" (default) or "confirm".
	DangerousMode string `toml:"dangerous_mode,omitempty" json:"dangerousMode"`
	// AllowedCommands is an optional command allowlist. Entries match the
	// command basename or its glob pattern (for example "git", "go", "ls").
	// When empty every command is allowed except blocked patterns.
	AllowedCommands []string `toml:"allowed_commands,omitempty" json:"allowedCommands,omitempty"`
	// DeniedPatterns adds custom shell-glob patterns matched against the whole
	// command or its command basename.
	DeniedPatterns []string `toml:"denied_patterns,omitempty" json:"deniedPatterns,omitempty"`
}

// DefaultExecConfig returns safe command-execution defaults: disabled and
// dangerous commands blocked.
func DefaultExecConfig() ExecConfig {
	return ExecConfig{
		Enabled:       false,
		DangerousMode: ExecDangerousBlock,
	}
}

// NormalizeExecConfig returns a canonical copy of cfg.
func NormalizeExecConfig(cfg ExecConfig) ExecConfig {
	out := cfg
	switch strings.ToLower(strings.TrimSpace(cfg.DangerousMode)) {
	case ExecDangerousConfirm:
		out.DangerousMode = ExecDangerousConfirm
	default:
		out.DangerousMode = ExecDangerousBlock
	}
	out.AllowedCommands = normalizeTrimmedList(cfg.AllowedCommands)
	out.DeniedPatterns = normalizeTrimmedList(cfg.DeniedPatterns)
	return out
}

// PolicyConfig is the shared access/execution policy surface. It is used by
// the MCP gateway, provider exec, transfer, fileops and sync subsystems.
type PolicyConfig struct {
	Enabled            bool             `toml:"enabled" json:"enabled"`
	Mode               string           `toml:"mode,omitempty" json:"mode"` // "read_only" | "safe_write"
	Hosts              []PolicyHostRule `toml:"hosts,omitempty" json:"hosts,omitempty"`
	DenylistExceptions []string         `toml:"denylist_exceptions,omitempty" json:"denylistExceptions,omitempty"`
	Exec               ExecConfig       `toml:"exec,omitempty" json:"exec"`
}

// DefaultPolicyConfig returns the restrictive defaults: disabled, read-only,
// no hosts and exec disabled.
func DefaultPolicyConfig() PolicyConfig {
	return PolicyConfig{
		Enabled: false,
		Mode:    PolicyModeReadOnly,
		Exec:    DefaultExecConfig(),
	}
}

// NormalizePolicyConfig returns a canonical copy of cfg: valid mode,
// permissions and exec settings, unique host IDs and roots, cleaned roots and
// deduplicated exceptions.
func NormalizePolicyConfig(cfg PolicyConfig) PolicyConfig {
	out := cfg
	out.Mode = normalizePolicyMode(cfg.Mode)
	out.Hosts = normalizePolicyHosts(cfg.Hosts)
	out.DenylistExceptions = normalizePolicyExceptions(cfg.DenylistExceptions)
	out.Exec = NormalizeExecConfig(cfg.Exec)
	return out
}

func normalizePolicyMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case PolicyModeSafeWrite:
		return PolicyModeSafeWrite
	default:
		return PolicyModeReadOnly
	}
}

func normalizePolicyPermission(perm string) string {
	switch strings.ToLower(strings.TrimSpace(perm)) {
	case PolicyHostPermRead:
		return PolicyHostPermRead
	case PolicyHostPermReadWrite:
		return PolicyHostPermReadWrite
	case PolicyHostPermExec:
		return PolicyHostPermExec
	default:
		return PolicyHostPermDeny
	}
}

func normalizePolicyHosts(hosts []PolicyHostRule) []PolicyHostRule {
	if len(hosts) == 0 {
		return nil
	}
	out := make([]PolicyHostRule, 0, len(hosts))
	seen := make(map[string]int, len(hosts))
	for _, host := range hosts {
		hostID := strings.TrimSpace(host.HostID)
		if hostID == "" {
			continue
		}
		normalized := normalizePolicyHostRule(hostID, host)
		// Later duplicate entries win so the last persisted edit takes effect,
		// mirroring SetHostRule semantics.
		if idx, ok := seen[hostID]; ok {
			out[idx] = normalized
			continue
		}
		seen[hostID] = len(out)
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizePolicyHostRule(hostID string, host PolicyHostRule) PolicyHostRule {
	return PolicyHostRule{
		HostID:       hostID,
		Permission:   normalizePolicyPermission(host.Permission),
		AllowedRoots: normalizePolicyRoots(host.AllowedRoots, hostID == "local"),
	}
}

func normalizePolicyRoots(roots []string, local bool) []string {
	if len(roots) == 0 {
		return nil
	}
	out := make([]string, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	for _, root := range roots {
		clean := cleanPolicyPath(root, local)
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// normalizePolicyExceptions trims and deduplicates denylist exceptions. They
// are kept verbatim (except surrounding whitespace) because they may be path
// prefixes or glob patterns matched against both local and remote paths.
func normalizePolicyExceptions(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || strings.ContainsRune(value, 0) {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeTrimmedList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || strings.ContainsRune(value, 0) {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// cleanPolicyPath trims and canonicalizes one policy path using the host's
// path syntax: filesystem paths for local, POSIX paths for remote hosts.
func cleanPolicyPath(raw string, local bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.ContainsRune(raw, 0) {
		return ""
	}
	if local {
		return filepath.Clean(raw)
	}
	clean := pathpkg.Clean("/" + strings.TrimPrefix(strings.ReplaceAll(raw, "\\", "/"), "/"))
	if clean == "." {
		clean = "/"
	}
	return clean
}

// HostRule returns the configured rule for hostID.
func (c *PolicyConfig) HostRule(hostID string) (PolicyHostRule, bool) {
	if c == nil {
		return PolicyHostRule{}, false
	}
	hostID = strings.TrimSpace(hostID)
	for i := range c.Hosts {
		if c.Hosts[i].HostID == hostID {
			return c.Hosts[i], true
		}
	}
	return PolicyHostRule{}, false
}

// SetHostRule inserts or replaces the rule for rule.HostID.
func (c *PolicyConfig) SetHostRule(rule PolicyHostRule) {
	if c == nil {
		return
	}
	hostID := strings.TrimSpace(rule.HostID)
	if hostID == "" {
		return
	}
	normalized := normalizePolicyHostRule(hostID, rule)
	for i := range c.Hosts {
		if c.Hosts[i].HostID == hostID {
			c.Hosts[i] = normalized
			// Drop any leftover duplicates so HostRule stays deterministic.
			deduped := c.Hosts[:i+1]
			for _, existing := range c.Hosts[i+1:] {
				if existing.HostID != hostID {
					deduped = append(deduped, existing)
				}
			}
			c.Hosts = deduped
			return
		}
	}
	c.Hosts = append(c.Hosts, normalized)
}

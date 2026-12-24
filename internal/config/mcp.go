package config

import (
	pathpkg "path"
	"path/filepath"
	"strings"
)

// MCP access modes.
const (
	MCPModeReadOnly  = "read_only"
	MCPModeSafeWrite = "safe_write"
)

// Per-host MCP permissions.
const (
	MCPHostPermDeny      = "deny"
	MCPHostPermRead      = "read"
	MCPHostPermReadWrite = "read_write"
)

// DefaultMCPHTTPPort is the loopback port used by the MCP HTTP transport.
const DefaultMCPHTTPPort = 19842

// MCPHostRule grants an MCP client access to one host, optionally limited to
// a set of roots. Roots are absolute filesystem paths for "local" and POSIX
// paths for remote hosts.
type MCPHostRule struct {
	HostID       string   `toml:"host_id" json:"hostId"`
	Permission   string   `toml:"permission" json:"permission"` // "deny" | "read" | "read_write"
	AllowedRoots []string `toml:"allowed_roots,omitempty" json:"allowedRoots,omitempty"`
}

// MCPConfig configures the MCP Safe File Gateway. It is intentionally
// restrictive by default: disabled, read-only, loopback HTTP off.
type MCPConfig struct {
	Enabled            bool          `toml:"enabled" json:"enabled"`
	Mode               string        `toml:"mode,omitempty" json:"mode"` // "read_only" | "safe_write"
	HTTPEnabled        bool          `toml:"http_enabled,omitempty" json:"httpEnabled"`
	HTTPPort           int           `toml:"http_port,omitempty" json:"httpPort"`
	WeChatEnabled      bool          `toml:"wechat_enabled,omitempty" json:"wechatEnabled"`
	Hosts              []MCPHostRule `toml:"hosts,omitempty" json:"hosts,omitempty"`
	DenylistExceptions []string      `toml:"denylist_exceptions,omitempty" json:"denylistExceptions,omitempty"`
}

// DefaultMCPConfig returns the safe defaults for the MCP gateway.
func DefaultMCPConfig() MCPConfig {
	return MCPConfig{
		Enabled:       false,
		Mode:          MCPModeReadOnly,
		HTTPEnabled:   false,
		HTTPPort:      0,
		WeChatEnabled: false,
	}
}

// NormalizeMCPConfig returns a canonical copy of cfg: valid mode and
// permissions, unique host IDs and roots, cleaned roots, and a valid port.
func NormalizeMCPConfig(cfg MCPConfig) MCPConfig {
	out := cfg
	out.Mode = normalizeMCPMode(cfg.Mode)
	if cfg.HTTPPort < 0 || cfg.HTTPPort > 65535 {
		out.HTTPPort = 0
	}
	out.Hosts = normalizeMCPHosts(cfg.Hosts)
	out.DenylistExceptions = normalizeMCPExceptions(cfg.DenylistExceptions)
	return out
}

func normalizeMCPMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case MCPModeSafeWrite:
		return MCPModeSafeWrite
	default:
		return MCPModeReadOnly
	}
}

func normalizeMCPPermission(perm string) string {
	switch strings.ToLower(strings.TrimSpace(perm)) {
	case MCPHostPermRead:
		return MCPHostPermRead
	case MCPHostPermReadWrite:
		return MCPHostPermReadWrite
	default:
		return MCPHostPermDeny
	}
}

func normalizeMCPHosts(hosts []MCPHostRule) []MCPHostRule {
	if len(hosts) == 0 {
		return nil
	}
	out := make([]MCPHostRule, 0, len(hosts))
	seen := make(map[string]int, len(hosts))
	for _, host := range hosts {
		hostID := strings.TrimSpace(host.HostID)
		if hostID == "" {
			continue
		}
		normalized := normalizeMCPHostRule(hostID, host)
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

func normalizeMCPHostRule(hostID string, host MCPHostRule) MCPHostRule {
	rule := MCPHostRule{
		HostID:       hostID,
		Permission:   normalizeMCPPermission(host.Permission),
		AllowedRoots: normalizeMCPRoots(host.AllowedRoots, hostID == "local"),
	}
	return rule
}

func normalizeMCPRoots(roots []string, local bool) []string {
	if len(roots) == 0 {
		return nil
	}
	out := make([]string, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	for _, root := range roots {
		clean := cleanMCPPath(root, local)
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

// normalizeMCPExceptions trims and deduplicates denylist exceptions. They are
// kept verbatim (except surrounding whitespace) because they may be path
// prefixes or glob patterns and are matched against both local and remote paths.
func normalizeMCPExceptions(values []string) []string {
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

// cleanMCPPath trims and canonicalizes one MCP path using the host's path
// syntax: filesystem paths for local, POSIX paths for remote hosts.
func cleanMCPPath(raw string, local bool) string {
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
func (c *MCPConfig) HostRule(hostID string) (MCPHostRule, bool) {
	if c == nil {
		return MCPHostRule{}, false
	}
	hostID = strings.TrimSpace(hostID)
	for i := range c.Hosts {
		if c.Hosts[i].HostID == hostID {
			return c.Hosts[i], true
		}
	}
	return MCPHostRule{}, false
}

// SetHostRule inserts or replaces the rule for rule.HostID.
func (c *MCPConfig) SetHostRule(rule MCPHostRule) {
	if c == nil {
		return
	}
	hostID := strings.TrimSpace(rule.HostID)
	if hostID == "" {
		return
	}
	normalized := normalizeMCPHostRule(hostID, rule)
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

// EffectiveHTTPPort reports the port the HTTP transport should listen on.
// Zero means the transport is either disabled or has no valid port.
func (c *MCPConfig) EffectiveHTTPPort() int {
	if c == nil {
		return 0
	}
	if c.HTTPPort > 0 && c.HTTPPort <= 65535 {
		return c.HTTPPort
	}
	if c.HTTPEnabled {
		return DefaultMCPHTTPPort
	}
	return 0
}

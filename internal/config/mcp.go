package config

import "strings"

// MCP access modes (aliases of the shared policy modes).
const (
	MCPModeReadOnly  = PolicyModeReadOnly
	MCPModeSafeWrite = PolicyModeSafeWrite
)

// Per-host MCP permissions (aliases of the shared policy permissions).
const (
	MCPHostPermDeny      = PolicyHostPermDeny
	MCPHostPermRead      = PolicyHostPermRead
	MCPHostPermReadWrite = PolicyHostPermReadWrite
	MCPHostPermExec      = PolicyHostPermExec
)

// DefaultMCPHTTPPort is the loopback port used by the MCP HTTP transport.
const DefaultMCPHTTPPort = 19842

// MCPHostRule is the shared PolicyHostRule type kept under its MCP name for
// the file gateway branch.
type MCPHostRule = PolicyHostRule

// MCPConfig configures the MCP Safe File Gateway. The access policy fields
// mirror PolicyConfig so the gateway can reuse the shared policy guard while
// keeping its transport-specific switches.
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
	out.Mode = normalizePolicyMode(cfg.Mode)
	if cfg.HTTPPort < 0 || cfg.HTTPPort > 65535 {
		out.HTTPPort = 0
	}
	out.Hosts = normalizePolicyHosts(cfg.Hosts)
	out.DenylistExceptions = normalizePolicyExceptions(cfg.DenylistExceptions)
	return out
}

// Policy extracts the shared policy fields from the MCP config so the core
// policy guard can be reused.
func (c MCPConfig) Policy() PolicyConfig {
	return NormalizePolicyConfig(PolicyConfig{
		Enabled:            c.Enabled,
		Mode:               c.Mode,
		Hosts:              append([]PolicyHostRule(nil), c.Hosts...),
		DenylistExceptions: append([]string(nil), c.DenylistExceptions...),
	})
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

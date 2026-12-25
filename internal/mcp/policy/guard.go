// Package policy is the compatibility adapter used by the MCP file gateway
// branch. All policy decisions live in internal/policy; this package only
// adapts provider.HostID, search.Hit and MCP-specific switches (WeChat).
package policy

import (
	"errors"
	"runtime"
	"sync"

	"github.com/11ucas/sonar/internal/config"
	corepolicy "github.com/11ucas/sonar/internal/policy"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
)

// Sentinel errors returned by Guard checks. They alias the shared policy
// errors where the semantics are identical.
var (
	ErrMCPDisabled          = corepolicy.ErrDisabled
	ErrHostNotAllowed       = corepolicy.ErrHostNotAllowed
	ErrWriteNotAllowed      = corepolicy.ErrWriteNotAllowed
	ErrPathNotAllowed       = corepolicy.ErrPathNotAllowed
	ErrSensitivePathBlocked = corepolicy.ErrSensitivePathBlocked
	ErrWeChatNotAllowed     = errors.New("mcp: WeChat access is not enabled")
	ErrInvalidPath          = corepolicy.ErrInvalidPath
)

// GuardOptions supplies the environment the guard evaluates paths against.
// Empty HomeDir/ConfigDir/DataDir/GOOS fall back to the current process values.
type GuardOptions struct {
	Config    config.MCPConfig
	HomeDir   string
	ConfigDir string
	DataDir   string
	GOOS      string
}

// Guard is a concurrency-safe MCP policy adapter around internal/policy.
type Guard struct {
	mu      sync.RWMutex
	cfg     config.MCPConfig
	core    *corepolicy.Guard
	homeDir string
}

// NewGuard builds a guard from opts. The config is normalized, so invalid
// modes and permissions fall back to the safe defaults.
func NewGuard(opts GuardOptions) *Guard {
	cfg := config.NormalizeMCPConfig(opts.Config)
	core := corepolicy.NewGuard(corepolicy.GuardOptions{
		Config:    cfg.Policy(),
		HomeDir:   opts.HomeDir,
		ConfigDir: opts.ConfigDir,
		DataDir:   opts.DataDir,
		GOOS:      opts.GOOS,
	})
	return &Guard{
		cfg:     cfg,
		core:    core,
		homeDir: core.HomeDir(),
	}
}

// UpdateConfig replaces the live configuration after renormalizing it.
func (g *Guard) UpdateConfig(cfg config.MCPConfig) {
	if g == nil {
		return
	}
	normalized := config.NormalizeMCPConfig(cfg)
	g.mu.Lock()
	g.cfg = normalized
	g.mu.Unlock()
	if g.core != nil {
		g.core.UpdateConfig(normalized.Policy())
	}
}

// Config returns a deep copy of the active configuration.
func (g *Guard) Config() config.MCPConfig {
	if g == nil {
		return config.MCPConfig{}
	}
	g.mu.RLock()
	out := g.cfg
	g.mu.RUnlock()
	out.Hosts = make([]config.MCPHostRule, len(g.cfg.Hosts))
	for i, host := range g.cfg.Hosts {
		out.Hosts[i] = host
		out.Hosts[i].AllowedRoots = append([]string(nil), host.AllowedRoots...)
	}
	out.DenylistExceptions = append([]string(nil), g.cfg.DenylistExceptions...)
	return out
}

// Enabled reports whether the MCP gateway is turned on.
func (g *Guard) Enabled() bool {
	if g == nil || g.core == nil {
		return false
	}
	return g.core.Enabled()
}

// GOOS reports the operating system the guard evaluates paths for.
func (g *Guard) GOOS() string {
	if g == nil || g.core == nil {
		return runtime.GOOS
	}
	return g.core.GOOS()
}

// HomeDir reports the home directory used for "~" expansion and denylist
// matching.
func (g *Guard) HomeDir() string {
	if g == nil {
		return ""
	}
	return g.homeDir
}

// HostPermission returns the configured permission and allowed roots for a
// host. Hosts that are not explicitly configured are denied.
func (g *Guard) HostPermission(hostID provider.HostID) (string, []string) {
	if g == nil || g.core == nil {
		return config.MCPHostPermDeny, nil
	}
	return g.core.HostPermission(string(hostID))
}

// CheckHost verifies the gateway switch, the host permission and — for write
// requests — the safe-write mode.
func (g *Guard) CheckHost(hostID provider.HostID, write bool) error {
	if g == nil || g.core == nil {
		return ErrMCPDisabled
	}
	return g.core.CheckHost(string(hostID), write)
}

// CheckWeChat verifies that the WeChat bridge is explicitly enabled.
func (g *Guard) CheckWeChat() error {
	if g == nil {
		return ErrMCPDisabled
	}
	g.mu.RLock()
	enabled := g.cfg.Enabled
	wechat := g.cfg.WeChatEnabled
	g.mu.RUnlock()
	if !enabled {
		return ErrMCPDisabled
	}
	if !wechat {
		return ErrWeChatNotAllowed
	}
	return nil
}

// CheckPath validates one filesystem path for a host and returns its canonical
// form. Local paths are symlink-resolved; remote paths are POSIX-cleaned.
func (g *Guard) CheckPath(hostID provider.HostID, rawPath string, write bool) (string, error) {
	if g == nil || g.core == nil {
		return "", ErrMCPDisabled
	}
	return g.core.CheckPath(string(hostID), rawPath, write)
}

// FilterSearchHits drops hits whose paths fail a read check. Hits keep their
// original order so ranking is untouched.
func (g *Guard) FilterSearchHits(hits []search.Hit) []search.Hit {
	if g == nil || len(hits) == 0 {
		return nil
	}
	out := make([]search.Hit, 0, len(hits))
	for _, hit := range hits {
		if _, err := g.CheckPath(hit.HostID, hit.Path, false); err != nil {
			continue
		}
		out = append(out, hit)
	}
	return out
}

// SensitiveCategoriesSummary lists the protected categories for UI display.
func SensitiveCategoriesSummary() []string {
	return corepolicy.SensitiveCategoriesSummary()
}

// SensitiveCategoriesSummary lists the protected categories for UI display.
func (g *Guard) SensitiveCategoriesSummary() []string {
	return corepolicy.SensitiveCategoriesSummary()
}

// CheckCommand evaluates a shell command through the shared exec guard.
func (g *Guard) CheckCommand(hostID provider.HostID, command string) error {
	if g == nil || g.core == nil {
		return corepolicy.ErrExecDisabled
	}
	return g.core.CheckCommand(string(hostID), command)
}

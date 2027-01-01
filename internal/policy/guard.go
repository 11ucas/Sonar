// Package policy enforces Sonar's shared access and execution guardrails:
// host permissions, read-only vs safe-write modes, symlink-aware path
// allowlists, the hardcoded sensitive-path denylist, and dangerous-command
// interception for provider exec.
//
// The package depends only on the standard library and internal/config. It
// intentionally has no UI, provider, search or MCP protocol dependencies so
// MCP, exec, transfer, fileops and sync can all share one policy engine.
package policy

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/11ucas/sonar/internal/config"
)

// Sentinel errors returned by Guard checks. Callers map these to UI or tool
// responses; errors.Is works through wrapped path/command context.
var (
	ErrDisabled             = errors.New("policy: access is disabled")
	ErrHostNotAllowed       = errors.New("policy: host is not allowed")
	ErrWriteNotAllowed      = errors.New("policy: write access is not allowed")
	ErrPathNotAllowed       = errors.New("policy: path is outside the allowed roots")
	ErrSensitivePathBlocked = errors.New("policy: path is blocked by the sensitive path denylist")
	ErrInvalidPath          = errors.New("policy: invalid path")
	ErrExecDisabled         = errors.New("policy: command execution is disabled")
	ErrCommandNotAllowed    = errors.New("policy: command is not allowed")
	ErrDangerousCommand     = errors.New("policy: dangerous command is blocked")
	ErrCommandNeedsConfirm  = errors.New("policy: dangerous command requires confirmation")
	ErrInvalidCommand       = errors.New("policy: invalid command")
)

// GuardOptions supplies the environment the guard evaluates paths against.
// Empty HomeDir/ConfigDir/DataDir/GOOS fall back to the current process values.
type GuardOptions struct {
	Config    config.PolicyConfig
	HomeDir   string
	ConfigDir string
	DataDir   string
	GOOS      string
}

// Guard is a concurrency-safe policy evaluator.
type Guard struct {
	mu       sync.RWMutex
	cfg      config.PolicyConfig
	homeDir  string
	confDir  string
	dataDir  string
	goos     string
	homePath string
}

// NewGuard builds a guard from opts. The config is normalized, so invalid
// modes and permissions fall back to the safe defaults.
func NewGuard(opts GuardOptions) *Guard {
	goos := strings.TrimSpace(opts.GOOS)
	if goos == "" {
		goos = runtime.GOOS
	}
	home := strings.TrimSpace(opts.HomeDir)
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home != "" {
		if abs, err := filepath.Abs(home); err == nil {
			home = abs
		}
		home = filepath.Clean(home)
	}
	confDir := strings.TrimSpace(opts.ConfigDir)
	if confDir == "" {
		confDir = config.ConfigDir()
	}
	dataDir := strings.TrimSpace(opts.DataDir)
	if dataDir == "" {
		dataDir = config.DataDir()
	}
	g := &Guard{
		cfg:      config.NormalizePolicyConfig(opts.Config),
		homeDir:  home,
		confDir:  confDir,
		dataDir:  dataDir,
		goos:     goos,
		homePath: home,
	}
	if g.homeDir != "" {
		if resolved, err := resolveLocalPath(g.homeDir); err == nil {
			g.homePath = resolved
		}
	}
	return g
}

// UpdateConfig replaces the live configuration after renormalizing it.
func (g *Guard) UpdateConfig(cfg config.PolicyConfig) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.cfg = config.NormalizePolicyConfig(cfg)
	g.mu.Unlock()
}

// Config returns a deep copy of the active configuration.
func (g *Guard) Config() config.PolicyConfig {
	if g == nil {
		return config.PolicyConfig{}
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := g.cfg
	out.Hosts = make([]config.PolicyHostRule, len(g.cfg.Hosts))
	for i, host := range g.cfg.Hosts {
		out.Hosts[i] = host
		out.Hosts[i].AllowedRoots = append([]string(nil), host.AllowedRoots...)
	}
	out.DenylistExceptions = append([]string(nil), g.cfg.DenylistExceptions...)
	out.Exec.AllowedCommands = append([]string(nil), g.cfg.Exec.AllowedCommands...)
	out.Exec.DeniedPatterns = append([]string(nil), g.cfg.Exec.DeniedPatterns...)
	return out
}

// Enabled reports whether the shared policy gate is turned on.
func (g *Guard) Enabled() bool {
	if g == nil {
		return false
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.cfg.Enabled
}

// GOOS reports the operating system the guard evaluates paths for.
func (g *Guard) GOOS() string {
	if g == nil {
		return runtime.GOOS
	}
	return g.goos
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
func (g *Guard) HostPermission(hostID string) (string, []string) {
	if g == nil || strings.TrimSpace(hostID) == "" {
		return config.PolicyHostPermDeny, nil
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	rule, ok := g.cfg.HostRule(hostID)
	if !ok {
		return config.PolicyHostPermDeny, nil
	}
	return rule.Permission, append([]string(nil), rule.AllowedRoots...)
}

// CheckHost verifies the policy switch, the host permission and — for write
// requests — the safe-write mode.
func (g *Guard) CheckHost(hostID string, write bool) error {
	if g == nil {
		return ErrDisabled
	}
	g.mu.RLock()
	enabled := g.cfg.Enabled
	mode := g.cfg.Mode
	rule, ok := g.cfg.HostRule(strings.TrimSpace(hostID))
	g.mu.RUnlock()
	if !enabled {
		return ErrDisabled
	}
	if !ok || rule.Permission == config.PolicyHostPermDeny || strings.TrimSpace(hostID) == "" {
		return ErrHostNotAllowed
	}
	// The exec permission only grants command execution; it does not grant
	// filesystem read/write access.
	if rule.Permission == config.PolicyHostPermExec {
		return ErrHostNotAllowed
	}
	if write {
		if mode != config.PolicyModeSafeWrite || rule.Permission != config.PolicyHostPermReadWrite {
			return ErrWriteNotAllowed
		}
	}
	return nil
}

// CheckPath validates one filesystem path for a host and returns its canonical
// form. Local paths are symlink-resolved; remote paths are POSIX-cleaned.
func (g *Guard) CheckPath(hostID string, rawPath string, write bool) (string, error) {
	if g == nil {
		return "", ErrDisabled
	}
	if strings.ContainsRune(rawPath, 0) {
		return "", ErrInvalidPath
	}
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return "", ErrInvalidPath
	}
	if err := g.CheckHost(hostID, write); err != nil {
		return "", err
	}

	_, roots := g.HostPermission(hostID)
	cfg := g.Config()
	hostID = strings.TrimSpace(hostID)
	local := hostID == "local"

	var canonical string
	var err error
	if local {
		canonical, err = g.canonicalLocalPath(rawPath)
	} else {
		canonical, err = g.canonicalRemotePath(rawPath)
	}
	if err != nil {
		return "", err
	}

	if g.isControlPlanePath(canonical, local) {
		return "", ErrSensitivePathBlocked
	}
	if category, blocked := g.matchSensitive(canonical, local); blocked && !g.exceptionAllowed(cfg, category, canonical) {
		return "", ErrSensitivePathBlocked
	}
	if !g.withinRoots(canonical, roots, local) {
		return "", ErrPathNotAllowed
	}
	return canonical, nil
}

// FilterPaths keeps only paths that pass a read check, preserving order.
// It is a convenience wrapper for search and listing callers; the MCP wrapper
// provides the typed search.Hit adapter.
func (g *Guard) FilterPaths(hostID string, paths []string) []string {
	if g == nil || len(paths) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, err := g.CheckPath(hostID, p, false); err != nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

// canonicalLocalPath cleans, absolutizes and symlink-resolves a local path.
// Missing trailing segments are resolved against the longest existing
// ancestor so not-yet-created write targets are still checked in their real
// on-disk location.
func (g *Guard) canonicalLocalPath(raw string) (string, error) {
	expanded := expandHome(raw, g.homeDir)
	if !filepath.IsAbs(expanded) {
		if g.homeDir == "" {
			return "", ErrInvalidPath
		}
		// Relative paths are interpreted against the home directory, never
		// the process working directory, so clients cannot escape by
		// changing cwd.
		expanded = filepath.Join(g.homeDir, expanded)
	}
	clean := filepath.Clean(expanded)
	if clean == "." {
		return "", ErrInvalidPath
	}
	resolved, err := resolveLocalPath(clean)
	if err != nil {
		return "", err
	}
	resolved = filepath.Clean(resolved)
	if !filepath.IsAbs(resolved) {
		return "", ErrInvalidPath
	}
	return resolved, nil
}

func (g *Guard) canonicalRemotePath(raw string) (string, error) {
	clean := strings.ReplaceAll(raw, "\\", "/")
	if strings.ContainsRune(clean, 0) {
		return "", ErrInvalidPath
	}
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	clean = path.Clean(clean)
	if clean == "." {
		clean = "/"
	}
	return clean, nil
}

// withinRoots checks the directory-prefix allowlist with separator boundaries.
// Local hosts without roots deny everything; remote hosts without roots treat
// the bucket/host root as allowed once the host itself is enabled.
func (g *Guard) withinRoots(canonical string, roots []string, local bool) bool {
	if len(roots) == 0 {
		return !local
	}
	for _, root := range roots {
		if g.pathWithin(canonical, root, local) {
			return true
		}
	}
	return false
}

func (g *Guard) pathWithin(candidate, root string, local bool) bool {
	if local {
		root = expandHome(root, g.homeDir)
		if !filepath.IsAbs(root) {
			if g.homeDir == "" {
				return false
			}
			root = filepath.Join(g.homeDir, root)
		}
		root = filepath.Clean(root)
		if resolved, err := resolveLocalPath(root); err == nil {
			root = resolved
		}
		return sameOrInside(candidate, root, string(filepath.Separator), g.pathInsensitive())
	}
	root = strings.ReplaceAll(strings.TrimSpace(root), "\\", "/")
	if root == "" {
		return false
	}
	if !strings.HasPrefix(root, "/") {
		root = "/" + root
	}
	root = path.Clean(root)
	return sameOrInside(candidate, root, "/", false)
}

func sameOrInside(candidate, root, sep string, insensitive bool) bool {
	if candidate == "" || root == "" {
		return false
	}
	if insensitive {
		candidate = strings.ToLower(candidate)
		root = strings.ToLower(root)
	}
	root = strings.TrimSuffix(root, sep)
	if sep == "/" && root == "" {
		// POSIX root/empty root contains everything.
		return strings.HasPrefix(candidate, "/")
	}
	if root == "" {
		return false
	}
	if candidate == root {
		return true
	}
	return strings.HasPrefix(candidate, root+sep)
}

// pathInsensitive reports whether the guard's OS uses case-insensitive
// filesystem semantics by default.
func (g *Guard) pathInsensitive() bool {
	switch g.goos {
	case "darwin", "windows":
		return true
	default:
		return false
	}
}

func expandHome(raw, home string) string {
	raw = strings.TrimSpace(raw)
	if raw == "~" {
		return home
	}
	if strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, `~\`) {
		if home == "" {
			return raw
		}
		return filepath.Join(home, raw[2:])
	}
	return raw
}

// resolveLocalPath resolves symlinks, walking up to the longest existing
// ancestor when the target (or part of it) does not exist yet. A dangling
// symlink is reported as an error instead of being treated as a plain name,
// because writes through it would land outside the checked path.
func resolveLocalPath(p string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		// Permission errors and link loops must not fall back to an
		// unresolved path, which could hide a symlink escape.
		return "", err
	}
	cur := filepath.Clean(p)
	var segments []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, reverseSegments(segments)...)
			return filepath.Join(parts...), nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if info, err := os.Lstat(cur); err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				// Dangling link: refuse rather than resolve through it later.
				return "", ErrPathNotAllowed
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p), nil
		}
		segments = append(segments, filepath.Base(cur))
		cur = parent
	}
}

func reverseSegments(in []string) []string {
	out := make([]string, len(in))
	for i := range in {
		out[len(in)-1-i] = in[i]
	}
	return out
}

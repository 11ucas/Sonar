package policy

import (
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/config"
)

// Sensitive path categories. The keys are stable across releases because the
// audit log may store them; the labels are language-neutral UI strings that
// the UI layer may localize further.
const (
	categoryControlPlane  = "sonar_control_plane"
	categorySSHKeys       = "ssh_keys"
	categoryCloudCreds    = "cloud_credentials"
	categoryKeychains     = "keychains_vaults"
	categoryBrowserCreds  = "browser_credentials"
	categorySecretFiles   = "secret_files"
	categorySystemDirs    = "system_directories"
	categoryRemoteDotDirs = "remote_credential_dirs"
)

type sensitiveCategory struct {
	key   string
	label string
}

var sensitiveCategoryOrder = []sensitiveCategory{
	{categoryControlPlane, "Sonar config & data (never allowed)"},
	{categorySSHKeys, "SSH private keys & known_hosts"},
	{categoryCloudCreds, "Cloud & git hosting credentials"},
	{categoryKeychains, "Keychains & password managers"},
	{categoryBrowserCreds, "Browser passwords & cookies"},
	{categorySecretFiles, "Private keys, certificates & .env files"},
	{categorySystemDirs, "System directories"},
	{categoryRemoteDotDirs, "Remote host credential directories"},
}

// SensitiveCategoriesSummary lists the protected categories for UI display.
func SensitiveCategoriesSummary() []string {
	out := make([]string, 0, len(sensitiveCategoryOrder))
	for _, cat := range sensitiveCategoryOrder {
		out = append(out, cat.label)
	}
	return out
}

// SensitiveCategoriesSummary lists the protected categories for UI display.
func (g *Guard) SensitiveCategoriesSummary() []string {
	return SensitiveCategoriesSummary()
}

// controlPlanePaths returns the canonical Sonar config and data directories.
// They are symlink-resolved so a linked ~/.config/sonar cannot dodge the
// denylist.
func (g *Guard) controlPlanePaths() []string {
	var out []string
	for _, dir := range []string{g.confDir, g.dataDir, filepath.Join(g.confDir, "config.toml")} {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		dir = filepath.Clean(dir)
		if resolved, err := resolveLocalPath(dir); err == nil {
			dir = resolved
		}
		out = append(out, dir)
	}
	return out
}

// isControlPlanePath reports whether p is inside Sonar's own config or data
// directory. These paths can never be exempted by DenylistExceptions.
func (g *Guard) isControlPlanePath(p string, local bool) bool {
	if !local {
		return false
	}
	sep := string(filepath.Separator)
	for _, dir := range g.controlPlanePaths() {
		if sameOrInside(p, dir, sep, g.pathInsensitive()) {
			return true
		}
	}
	return false
}

// matchSensitive evaluates the hardcoded denylist. It returns the matched
// category and whether the path is blocked.
func (g *Guard) matchSensitive(p string, local bool) (string, bool) {
	if local {
		return g.matchLocalSensitive(p)
	}
	return g.matchRemoteSensitive(p)
}

// localSystemDirs are always blocked regardless of the allowlist. The bare
// "/Library" entry is deliberately included: on macOS it holds system-wide
// keychains and privileged support files rather than user documents.
var localSystemDirs = []string{"/System", "/Library", "/etc", "/private/etc", "/usr", "/bin", "/sbin"}

func (g *Guard) matchLocalSensitive(p string) (string, bool) {
	insensitive := g.pathInsensitive()
	norm := normalizeForMatch(p, insensitive)
	home := normalizeForMatch(g.homePath, insensitive)
	if home == "" {
		home = normalizeForMatch(g.homeDir, insensitive)
	}
	base := normalizedBase(norm)

	underHome := func(rel string) bool {
		if home == "" {
			return false
		}
		relPath := normalizeForMatch(rel, insensitive)
		return sameOrInside(norm, home+relPath, "/", false)
	}

	if hasPathSegment(norm, ".ssh", insensitive) {
		return categorySSHKeys, true
	}
	for _, segment := range []string{".aws", ".gnupg", ".kube", ".azure"} {
		if hasPathSegment(norm, segment, insensitive) {
			return categoryCloudCreds, true
		}
	}
	if hasPathSuffix(norm, "/.docker/config.json") ||
		base == ".npmrc" || base == ".pypirc" || base == ".netrc" || base == ".git-credentials" {
		return categoryCloudCreds, true
	}
	if underHome(".config/gcloud") || underHome(".config/gh/hosts.yml") {
		return categoryCloudCreds, true
	}

	if underHome("Library/Keychains") {
		return categoryKeychains, true
	}
	if strings.Contains(norm, "/library/group containers/") && strings.Contains(norm, "1password") {
		return categoryKeychains, true
	}
	if hasPathSubsequence(norm, "microsoft", "credentials") || hasPathSubsequence(norm, "microsoft", "protect") {
		return categoryKeychains, true
	}
	if strings.HasSuffix(base, ".kdbx") || strings.Contains(base, "bitwarden") {
		return categoryKeychains, true
	}

	if underHome("Library/Safari") {
		return categoryBrowserCreds, true
	}
	for _, browser := range []string{"chrome", "chromium", "edge", "brave", "bravesoftware"} {
		if strings.Contains(norm, "/"+browser+"/") && isBrowserSecretFile(base) {
			return categoryBrowserCreds, true
		}
	}
	if (strings.Contains(norm, "/mozilla/") || strings.Contains(norm, "/firefox/")) && isFirefoxSecretFile(base) {
		return categoryBrowserCreds, true
	}

	if isSecretBasename(base) {
		return categorySecretFiles, true
	}

	for _, system := range localSystemDirs {
		if sameOrInside(norm, normalizeForMatch(system, insensitive), "/", false) {
			return categorySystemDirs, true
		}
	}
	for _, drive := range []string{"c:/windows", "c:/program files", "c:/program files (x86)"} {
		if sameOrInside(norm, drive, "/", false) {
			return categorySystemDirs, true
		}
	}
	return "", false
}

func isBrowserSecretFile(base string) bool {
	return strings.HasPrefix(base, "login data") ||
		strings.HasPrefix(base, "cookies") ||
		base == "local state"
}

func isFirefoxSecretFile(base string) bool {
	switch base {
	case "logins.json", "key4.db", "key3.db", "cookies.sqlite":
		return true
	default:
		return false
	}
}

func (g *Guard) matchRemoteSensitive(p string) (string, bool) {
	norm := normalizeForMatch(p, false)
	base := normalizedBase(norm)
	for _, segment := range []string{".ssh", ".aws", ".gnupg", ".kube"} {
		if hasPathSegment(norm, segment, false) {
			return categoryRemoteDotDirs, true
		}
	}
	if isSecretBasename(base) {
		return categorySecretFiles, true
	}
	return "", false
}

// isSecretBasename matches the secret-file denylist. .env templates are
// explicitly allowed so agents can read scaffolding examples.
func isSecretBasename(base string) bool {
	if base == "" {
		return false
	}
	switch base {
	case ".env":
		return true
	case ".env.example", ".env.sample", ".env.template", ".env.example.local":
		return false
	}
	if strings.HasPrefix(base, ".env.") {
		switch strings.TrimPrefix(base, ".env.") {
		case "example", "sample", "template":
			return false
		}
		return true
	}
	for _, suffix := range []string{".pem", ".key", ".p12", ".pfx", ".kdbx"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	if base == "id_rsa" || base == "id_ed25519" ||
		strings.HasPrefix(base, "id_rsa.") || strings.HasPrefix(base, "id_ed25519.") {
		return true
	}
	if strings.HasPrefix(base, "id_dsa") || strings.HasPrefix(base, "id_ecdsa") {
		return true
	}
	return strings.Contains(base, "service-account") && strings.HasSuffix(base, ".json")
}

// exceptionAllowed reports whether a non-control-plane path is exempted by
// cfg.DenylistExceptions. Matching supports exact paths, path prefixes and
// shell-style globs.
func (g *Guard) exceptionAllowed(cfg config.PolicyConfig, category, p string) bool {
	if category == categoryControlPlane || category == "" {
		return false
	}
	insensitive := g.pathInsensitive()
	norm := normalizeForMatch(p, insensitive)
	base := normalizedBase(norm)
	for _, exception := range cfg.DenylistExceptions {
		exception = strings.TrimSpace(exception)
		if exception == "" {
			continue
		}
		expanded := expandHome(exception, g.homeDir)
		needle := normalizeForMatch(expanded, insensitive)
		if strings.ContainsAny(needle, "*?[") {
			pattern := strings.TrimPrefix(needle, "/")
			for _, candidate := range []string{strings.TrimPrefix(norm, "/"), base} {
				if ok, _ := filepath.Match(pattern, candidate); ok {
					return true
				}
			}
			continue
		}
		if sameOrInside(norm, needle, "/", false) {
			return true
		}
		if base == normalizedBase(needle) {
			return true
		}
	}
	return false
}

// hasPathSubsequence reports whether two lower-case components appear in order,
// allowing intermediate components (e.g. Microsoft/Credentials).
func hasPathSubsequence(p, first, second string) bool {
	parts := strings.Split(p, "/")
	for i := 0; i < len(parts); i++ {
		if parts[i] != first {
			continue
		}
		for _, part := range parts[i+1:] {
			if part == second {
				return true
			}
		}
	}
	return false
}

func normalizeForMatch(p string, lower bool) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") && !strings.Contains(p, ":") {
		p = "/" + p
	}
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		p = "/"
	}
	if lower {
		p = strings.ToLower(p)
	}
	return p
}

func normalizedBase(p string) string {
	trimmed := strings.TrimSuffix(p, "/")
	if trimmed == "" {
		return ""
	}
	if idx := strings.LastIndexByte(trimmed, '/'); idx >= 0 {
		return trimmed[idx+1:]
	}
	return trimmed
}

// hasPathSegment reports whether any path component equals segment. Callers
// pass insensitive=true on darwin/windows where the filesystem folds case.
func hasPathSegment(p, segment string, insensitive bool) bool {
	segment = strings.Trim(strings.ReplaceAll(segment, "\\", "/"), "/")
	if insensitive {
		segment = strings.ToLower(segment)
	}
	for _, part := range strings.Split(p, "/") {
		if insensitive {
			part = strings.ToLower(part)
		}
		if part == segment {
			return true
		}
	}
	return false
}

func hasPathSuffix(p, suffix string) bool {
	if suffix == "" {
		return false
	}
	if !strings.HasPrefix(suffix, "/") {
		suffix = "/" + suffix
	}
	return strings.HasSuffix(p, suffix)
}

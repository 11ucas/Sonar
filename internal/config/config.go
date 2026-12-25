package config

import (
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

// CLIAdapterConfig maps file extensions to a local CLI converter for previewing.
type CLIAdapterConfig struct {
	Name           string   `toml:"name"`
	Extensions     []string `toml:"extensions"`
	Command        []string `toml:"command"`
	OutputType     string   `toml:"output_type"` // text | html | image | json
	TimeoutMs      int      `toml:"timeout_ms"`
	MaxOutputBytes int64    `toml:"max_output_bytes"`
}

// Theme display modes.
const (
	ThemeSystem = "system" // Follow the operating system's light/dark appearance
	ThemeDark   = "dark"   // Always use dark monochrome theme
	ThemeLight  = "light"  // Always use light monochrome theme
)

// NormalizeThemeMode returns a valid theme mode, defaulting to ThemeSystem.
func NormalizeThemeMode(mode string) string {
	switch mode {
	case ThemeDark, ThemeLight, ThemeSystem:
		return mode
	default:
		return ThemeSystem
	}
}

// SearchIndexMode controls the lightweight path-only fallback index used on
// platforms without an OS system search backend (such as Linux desktops and
// headless Linux/NAS daemons).
const (
	SearchIndexAuto = "auto" // Enable path-only fallback index when no OS system search exists
	SearchIndexOff  = "off"  // Disable background path-only fallback index
)

// NormalizeSearchIndexMode returns a valid search index mode, defaulting to SearchIndexAuto.
func NormalizeSearchIndexMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case SearchIndexOff:
		return SearchIndexOff
	default:
		return SearchIndexAuto
	}
}

// Device switching behavior modes when selecting another device in the top-left selector.
const (
	DeviceSwitchAuto          = "auto"           // Current window if untouched at initial root; otherwise new window
	DeviceSwitchCurrentWindow = "current_window" // Always switch in the current window
	DeviceSwitchNewWindow     = "new_window"     // Always open the selected device in a new window
)

// NormalizeDeviceSwitchMode returns a valid device switch mode, defaulting to DeviceSwitchAuto.
func NormalizeDeviceSwitchMode(mode string) string {
	switch mode {
	case DeviceSwitchCurrentWindow, DeviceSwitchNewWindow, DeviceSwitchAuto:
		return mode
	default:
		return DeviceSwitchAuto
	}
}

// NormalizeTransferBandwidthLimitKBps clamps a configured global transfer
// bandwidth limit. Zero means unlimited (the default behavior).
func NormalizeTransferBandwidthLimitKBps(kbps int) int {
	if kbps < 0 {
		return 0
	}
	return kbps
}

// FavoriteConfig represents a persisted sidebar favorite directory entry.
type FavoriteConfig struct {
	Path  string `toml:"path"`
	Label string `toml:"label,omitempty"` // optional custom display name; empty uses built-in label or folder basename
	Kind  string `toml:"kind,omitempty"`  // "home"|"desktop"|"downloads"|"documents"|"pictures"|"applications"|"projects"|"custom"
}

// WorkspaceMemberConfig is a live reference to a file or folder on some host,
// plus the metadata cached when the member was added (used only while the host
// is unreachable or the path cannot be verified).
type WorkspaceMemberConfig struct {
	HostID  string `toml:"host_id"`
	Path    string `toml:"path"`
	Alias   string `toml:"alias,omitempty"` // reserved; empty uses the real file name
	Name    string `toml:"name,omitempty"`
	IsDir   bool   `toml:"is_dir,omitempty"`
	Ext     string `toml:"ext,omitempty"`
	Size    int64  `toml:"size,omitempty"`
	ModTime string `toml:"mod_time,omitempty"` // RFC3339, empty when unknown
}

// WorkspaceConfig is one user-defined workspace: a named, flat collection of
// live references into any configured host, shown as a virtual directory.
type WorkspaceConfig struct {
	ID      string                  `toml:"id"`
	Name    string                  `toml:"name"`
	Icon    string                  `toml:"icon,omitempty"`  // preset key, see workspace icon registry
	Color   string                  `toml:"color,omitempty"` // preset key, empty means none
	Version int                     `toml:"version,omitempty"`
	Members []WorkspaceMemberConfig `toml:"members,omitempty"`
}

// HostFavoritesConfig stores the sidebar favorite locations for one remote host.
// Paths are stored relative to the provider's root namespace (POSIX-style paths).
type HostFavoritesConfig struct {
	HostID      string           `toml:"host_id"`
	Initialized bool             `toml:"initialized,omitempty"`
	Items       []FavoriteConfig `toml:"items,omitempty"`
}

// DefaultConnectRelayURL is the hosted relay used when no override is configured.
const DefaultConnectRelayURL = "https://connect.mysonar.app"

// legacyConnectRelayURL is the retired hosted relay origin. Stored state from
// older releases is transparently migrated to DefaultConnectRelayURL.
const legacyConnectRelayURL = "https://sonar-connect.sonar-connect-relay.workers.dev"

// ConnectConfig configures the optional Cloudflare-backed Sonar Connect host.
type ConnectConfig struct {
	Enabled  bool   `toml:"enabled"`
	RelayURL string `toml:"relay_url,omitempty"`
}

// EffectiveRelayURL returns the configured relay or the hosted default.
func (c ConnectConfig) EffectiveRelayURL() string {
	return NormalizeConnectRelayURL(c.RelayURL)
}

// NormalizeConnectRelayOverride trims a user-supplied relay URL. Empty or
// either built-in relay origin means the current built-in relay, so the
// default address is never persisted in config.toml.
func NormalizeConnectRelayOverride(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" || raw == DefaultConnectRelayURL || strings.EqualFold(raw, legacyConnectRelayURL) {
		return ""
	}
	return raw
}

// MigrateConnectRelayURL rewrites the retired built-in relay origin to the
// current hosted relay while preserving custom relay overrides.
func MigrateConnectRelayURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if strings.EqualFold(trimmed, legacyConnectRelayURL) {
		return DefaultConnectRelayURL
	}
	return trimmed
}

// NormalizeConnectRelayURL trims user input and falls back to the hosted relay.
func NormalizeConnectRelayURL(raw string) string {
	raw = NormalizeConnectRelayOverride(raw)
	if raw == "" {
		return DefaultConnectRelayURL
	}
	return raw
}

// Config holds user-configurable runtime settings for Sonar.
type Config struct {
	Theme                 string                      `toml:"theme"`              // "system" | "dark" | "light"
	Language              string                      `toml:"language"`           // "auto" | "en" | "zh-CN"
	DeviceSwitchMode      string                      `toml:"device_switch_mode"` // "auto" | "current_window" | "new_window"
	ShowHidden            bool                        `toml:"show_hidden"`
	PreferredViewMode     string                      `toml:"preferred_view_mode,omitempty"`   // list | grid | tree | gallery
	LastNonGalleryMode    string                      `toml:"last_non_gallery_mode,omitempty"` // fallback when gallery is unavailable
	GitAutoTree           bool                        `toml:"git_auto_tree"`
	ImageAutoGrid         bool                        `toml:"image_auto_grid"`
	AutoFolderSize        bool                        `toml:"auto_folder_size"`
	AutoFolderSizeSet     bool                        `toml:"auto_folder_size_set,omitempty"`
	GitQuickOpenApp       string                      `toml:"git_quick_open_app"`
	DefaultApps           map[string]DefaultAppConfig `toml:"default_apps,omitempty"`
	GlobalShortcut        string                      `toml:"global_shortcut"` // e.g. "CmdOrCtrl+Shift+F"
	Shortcuts             map[string][]string         `toml:"shortcuts,omitempty"`
	SearchIndexMode       string                      `toml:"search_index_mode,omitempty"` // "auto" | "off"
	IndexRoots            []string                    `toml:"index_roots"`
	IgnoreNames           []string                    `toml:"ignore_names"`
	CLIAdapters           []CLIAdapterConfig          `toml:"cli_adapters"`
	TerminalCmd           string                      `toml:"terminal_cmd"`
	Favorites             []FavoriteConfig            `toml:"favorites,omitempty"`
	FavoritesInitialized  bool                        `toml:"favorites_initialized,omitempty"`
	HostFavorites         []HostFavoritesConfig       `toml:"host_favorites,omitempty"`
	SidebarLocationOrder  []string                    `toml:"sidebar_location_order,omitempty"`
	SidebarLocationPinned []string                    `toml:"sidebar_location_pinned,omitempty"`
	Workspaces            []WorkspaceConfig           `toml:"workspaces,omitempty"`
	MacOSFDAPrompted      bool                        `toml:"macos_fda_prompted,omitempty"`
	ICloudEnabled         bool                        `toml:"icloud_enabled,omitempty"`
	SpaceNotchEnabled     bool                        `toml:"space_notch_enabled"`
	AppResourcesEnabled   map[string]bool             `toml:"app_resources_enabled,omitempty"`
	Connect               ConnectConfig               `toml:"connect"`
	Policy                PolicyConfig                `toml:"policy"`
	MCP                   MCPConfig                   `toml:"mcp"`
	Semantic              SemanticConfig              `toml:"semantic" json:"semantic"`
	// TransferBandwidthLimitKBps caps global upload/download bandwidth in KiB/s.
	// 0 (default) disables throttling.
	TransferBandwidthLimitKBps int `toml:"transfer_bandwidth_limit_kbps,omitempty"`
	// TransferVerifyChecksum enables post-transfer SHA-256 verification (retry
	// then fail on mismatch). Default false keeps the legacy fast path.
	TransferVerifyChecksum bool               `toml:"transfer_verify_checksum,omitempty"`
	ToolActions            []ToolActionConfig `toml:"tool_actions,omitempty"`
}

// TransferBandwidthLimitBytesPerSec returns the configured global transfer limit in bytes/sec (0=unlimited).
func (c *Config) TransferBandwidthLimitBytesPerSec() int64 {
	if c == nil {
		return 0
	}
	return int64(NormalizeTransferBandwidthLimitKBps(c.TransferBandwidthLimitKBps)) * 1024
}

// DefaultIgnoreNames returns the built-in directory and file names excluded from indexing.
func DefaultIgnoreNames() []string {
	return []string{
		".git",
		".hg",
		".svn",
		".bzr",
		"node_modules",
		"bower_components",
		"jspm_packages",
		".pnp",
		"vendor",
		"Carthage",
		"target",
		"dist",
		"build",
		"_build",
		".output",
		"coverage",
		".nyc_output",
		"htmlcov",
		".hypothesis",
		"storybook-static",
		"playwright-report",
		"test-results",
		".next",
		".nuxt",
		".svelte-kit",
		".astro",
		".turbo",
		".nx",
		".vercel",
		".netlify",
		".expo",
		".docusaurus",
		".parcel-cache",
		".webpack",
		".angular",
		".dart_tool",
		".terragrunt-cache",
		".serverless",
		"cmake-build-debug",
		"cmake-build-release",
		"bazel-bin",
		"bazel-out",
		"bazel-testlogs",
		"zig-cache",
		"zig-out",
		"elm-stuff",
		".stack-work",
		"dist-newstyle",
		".cache",
		".local",
		".npm",
		".pnpm-store",
		".yarn",
		".bun",
		".cargo",
		".rustup",
		".go",
		".nvm",
		".pyenv",
		".asdf",
		".mise",
		".rbenv",
		".nodenv",
		".jenv",
		".sdkman",
		".conda",
		".miniconda3",
		".anaconda3",
		".mamba",
		".virtualenvs",
		".poetry",
		".uv",
		".pip",
		".pipx",
		".gradle",
		".m2",
		".sbt",
		".ivy2",
		".composer",
		".pub-cache",
		".nuget",
		".android",
		".cocoapods",
		".swiftpm",
		".terraform",
		".pulumi",
		".oh-my-zsh",
		".ollama",
		".docker",
		".colima",
		".orbstack",
		".claude",
		".codex",
		".gemini",
		".cursor",
		".antigravity",
		".conductor",
		".windsurf",
		".aider",
		".copilot",
		".continue",
		".vscode",
		".vscode-insiders",
		".vscode-server",
		".idea",
		".zed",
		".worktrees",
		"worktrees",
		".Trash",
		"Trash",
		"__pycache__",
		"site-packages",
		".venv",
		"venv",
		".tox",
		".pytest_cache",
		".mypy_cache",
		".ruff_cache",
		"Library",
		"Caches",
		"CachedData",
		"DerivedData",
		"Pods",
		".DS_Store",
		".Spotlight-V100",
		".fseventsd",
	}
}

func mergeDefaultIgnoreNames(existing []string) []string {
	seen := make(map[string]struct{}, len(existing)+96)
	out := make([]string, 0, len(existing)+96)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	for _, n := range existing {
		add(n)
	}
	for _, n := range DefaultIgnoreNames() {
		add(n)
	}
	return out
}

// Default returns sensible cross-platform defaults.
func Default() *Config {
	home, _ := os.UserHomeDir()
	roots := []string{}
	if home != "" {
		roots = append(roots, home)
	}
	shortcut := "Alt+Shift+Space"
	if runtime.GOOS == "darwin" {
		shortcut = "CmdOrCtrl+Shift+F"
	}
	return &Config{
		Theme:             ThemeSystem,
		Language:          "auto",
		DeviceSwitchMode:  DeviceSwitchAuto,
		ShowHidden:        false,
		GitAutoTree:       true,
		ImageAutoGrid:     true,
		SpaceNotchEnabled: true,
		AutoFolderSize:    false,
		GitQuickOpenApp:   GitQuickOpenVSCode,
		GlobalShortcut:    shortcut,
		SearchIndexMode:   SearchIndexAuto,
		IndexRoots:        roots,
		IgnoreNames:       DefaultIgnoreNames(),
		CLIAdapters:       []CLIAdapterConfig{},
		Policy:            DefaultPolicyConfig(),
		MCP:               DefaultMCPConfig(),
		Semantic:          DefaultSemanticConfig(),
	}
}

// ConfigDir returns the OS-appropriate config directory for Sonar.
func ConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "sonar")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "sonar")
}

// DataDir returns the OS-appropriate persistent data directory (SQLite DB, logs).
func DataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "sonar")
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "sonar")
	}
	return filepath.Join(home, ".local", "share", "sonar")
}

// PluginsDir returns the user third-party preview plugins directory.
func PluginsDir() string {
	return filepath.Join(ConfigDir(), "plugins")
}

// DBPath returns the path to the local SQLite index database.
func DBPath() string {
	return filepath.Join(DataDir(), "index.db")
}

// Load reads config.toml if present, falling back to defaults.
func Load() (*Config, error) {
	cfg := Default()
	path := filepath.Join(ConfigDir(), "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if _, err := toml.Decode(string(data), cfg); err != nil {
		return cfg, err
	}
	if err := removeLegacyAISection(path, data); err != nil {
		return cfg, err
	}
	cfg.Theme = NormalizeThemeMode(cfg.Theme)
	cfg.DeviceSwitchMode = NormalizeDeviceSwitchMode(cfg.DeviceSwitchMode)
	cfg.SearchIndexMode = NormalizeSearchIndexMode(cfg.SearchIndexMode)
	cfg.GitQuickOpenApp = NormalizeGitQuickOpenApp(cfg.GitQuickOpenApp)
	cfg.DefaultApps = NormalizeDefaultApps(cfg.DefaultApps)
	cfg.Connect.RelayURL = NormalizeConnectRelayOverride(cfg.Connect.RelayURL)
	cfg.Policy = NormalizePolicyConfig(cfg.Policy)
	cfg.MCP = NormalizeMCPConfig(cfg.MCP)
	cfg.Semantic = NormalizeSemanticConfig(cfg.Semantic)
	cfg.TransferBandwidthLimitKBps = NormalizeTransferBandwidthLimitKBps(cfg.TransferBandwidthLimitKBps)
	cfg.ToolActions = NormalizeToolActions(cfg.ToolActions)
	cfg.IgnoreNames = mergeDefaultIgnoreNames(cfg.IgnoreNames)
	// Older releases persisted auto_folder_size=true by default without asking.
	// Treat missing explicit-choice marker as the new default (off).
	if !cfg.AutoFolderSizeSet {
		cfg.AutoFolderSize = false
	}
	if len(cfg.Favorites) > 0 {
		cleaned := make([]FavoriteConfig, 0, len(cfg.Favorites))
		for _, fav := range cfg.Favorites {
			p := strings.TrimSpace(fav.Path)
			if p == "" {
				continue
			}
			fav.Path = filepath.Clean(p)
			fav.Label = strings.TrimSpace(fav.Label)
			fav.Kind = strings.TrimSpace(strings.ToLower(fav.Kind))
			cleaned = append(cleaned, fav)
		}
		cfg.Favorites = cleaned
	}
	if len(cfg.HostFavorites) > 0 {
		cleaned := make([]HostFavoritesConfig, 0, len(cfg.HostFavorites))
		seen := make(map[string]bool, len(cfg.HostFavorites))
		for _, hf := range cfg.HostFavorites {
			hostID := strings.TrimSpace(hf.HostID)
			if hostID == "" || seen[hostID] {
				continue
			}
			seen[hostID] = true
			items := make([]FavoriteConfig, 0, len(hf.Items))
			for _, fav := range hf.Items {
				p := strings.TrimSpace(fav.Path)
				if p == "" {
					continue
				}
				// Remote favorite paths are POSIX-style on every client OS.
				fav.Path = pathpkg.Clean(p)
				fav.Label = strings.TrimSpace(fav.Label)
				fav.Kind = strings.TrimSpace(strings.ToLower(fav.Kind))
				items = append(items, fav)
			}
			hf.HostID = hostID
			hf.Items = items
			if len(items) > 0 {
				hf.Initialized = true
			}
			cleaned = append(cleaned, hf)
		}
		cfg.HostFavorites = cleaned
	}
	cfg.SidebarLocationOrder = cleanSidebarLocationIDs(cfg.SidebarLocationOrder)
	cfg.SidebarLocationPinned = cleanSidebarLocationIDs(cfg.SidebarLocationPinned)
	cfg.Workspaces = CleanWorkspaceConfigs(cfg.Workspaces)
	return cfg, nil
}

func cleanSidebarLocationIDs(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// CleanWorkspaceConfigs trims workspace definitions loaded from disk: empty
// names/IDs and members without a host or path are dropped, member paths are
// cleaned, and duplicate members inside one workspace collapse to the first.
func CleanWorkspaceConfigs(in []WorkspaceConfig) []WorkspaceConfig {
	if len(in) == 0 {
		return in
	}
	out := make([]WorkspaceConfig, 0, len(in))
	seenIDs := make(map[string]struct{}, len(in))
	for _, ws := range in {
		ws.ID = strings.TrimSpace(ws.ID)
		ws.Name = strings.TrimSpace(ws.Name)
		ws.Icon = strings.TrimSpace(ws.Icon)
		ws.Color = strings.TrimSpace(ws.Color)
		if ws.ID == "" || ws.Name == "" {
			continue
		}
		if _, dup := seenIDs[ws.ID]; dup {
			continue
		}
		seenIDs[ws.ID] = struct{}{}
		seen := make(map[string]struct{}, len(ws.Members))
		members := make([]WorkspaceMemberConfig, 0, len(ws.Members))
		for _, m := range ws.Members {
			m.HostID = strings.TrimSpace(m.HostID)
			p := strings.TrimSpace(m.Path)
			if m.HostID == "" || p == "" {
				continue
			}
			m.Path = cleanWorkspaceMemberPath(m.HostID, p)
			m.Alias = strings.TrimSpace(m.Alias)
			m.Name = strings.TrimSpace(m.Name)
			m.Ext = strings.TrimSpace(m.Ext)
			key := m.HostID + "\x00" + m.Path
			if isWindowsWorkspacePath(m.Path) || (m.HostID == "local" && runtime.GOOS == "windows") {
				key = strings.ToLower(key)
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			members = append(members, m)
		}
		ws.Members = members
		out = append(out, ws)
	}
	return out
}

// cleanWorkspaceMemberPath normalizes a persisted member path using the
// conventions of its host: local paths follow the running OS, Windows-looking
// remote paths use backslashes, and other remote paths stay POSIX-style.
func cleanWorkspaceMemberPath(hostID, p string) string {
	if hostID == "local" {
		if isWindowsWorkspacePath(p) {
			return cleanWindowsWorkspacePath(p)
		}
		return filepath.Clean(p)
	}
	if isWindowsWorkspacePath(p) {
		return cleanWindowsWorkspacePath(p)
	}
	return pathpkg.Clean(p)
}

func isWindowsWorkspacePath(p string) bool {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return true
	}
	return strings.HasPrefix(p, `\\`)
}

func cleanWindowsWorkspacePath(raw string) string {
	isUNC := strings.HasPrefix(raw, `\\`) || strings.HasPrefix(raw, "//")
	slash := strings.ReplaceAll(raw, `\`, "/")
	if isUNC {
		trimmed := strings.TrimLeft(slash, "/")
		cleaned := pathpkg.Clean("/" + trimmed)
		if cleaned == "/" {
			return `\\`
		}
		return `\` + strings.ReplaceAll(cleaned, "/", `\`)
	}
	if len(slash) >= 2 && slash[1] == ':' && ((slash[0] >= 'a' && slash[0] <= 'z') || (slash[0] >= 'A' && slash[0] <= 'Z')) {
		vol := strings.ToUpper(slash[:1]) + ":"
		rest := slash[2:]
		if rest == "" || rest == "/" {
			return vol + `\`
		}
		cleaned := pathpkg.Clean("/" + strings.TrimLeft(rest, "/"))
		if cleaned == "/" {
			return vol + `\`
		}
		return vol + strings.ReplaceAll(cleaned, "/", `\`)
	}
	cleaned := pathpkg.Clean(slash)
	return strings.ReplaceAll(cleaned, "/", `\`)
}

func removeLegacyAISection(path string, data []byte) error {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return err
	}
	if _, ok := raw["ai"]; !ok {
		return nil
	}
	delete(raw, "ai")

	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config.toml-*")
	if err != nil {
		return fmt.Errorf("create cleaned config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return fmt.Errorf("set cleaned config permissions: %w", err)
	}
	if err := toml.NewEncoder(tmp).Encode(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("encode cleaned config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close cleaned config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace cleaned config: %w", err)
	}
	return nil
}

// Save writes the current config to config.toml.
func Save(cfg *Config) error {
	cfg.SearchIndexMode = NormalizeSearchIndexMode(cfg.SearchIndexMode)
	cfg.GitQuickOpenApp = NormalizeGitQuickOpenApp(cfg.GitQuickOpenApp)
	cfg.DefaultApps = NormalizeDefaultApps(cfg.DefaultApps)
	cfg.Connect.RelayURL = NormalizeConnectRelayOverride(cfg.Connect.RelayURL)
	cfg.Policy = NormalizePolicyConfig(cfg.Policy)
	cfg.MCP = NormalizeMCPConfig(cfg.MCP)
	cfg.Semantic = NormalizeSemanticConfig(cfg.Semantic)
	cfg.TransferBandwidthLimitKBps = NormalizeTransferBandwidthLimitKBps(cfg.TransferBandwidthLimitKBps)
	cfg.ToolActions = NormalizeToolActions(cfg.ToolActions)
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, "config.toml")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(cfg)
}

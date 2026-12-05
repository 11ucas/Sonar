package config

import (
	"os"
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

// AIConfig configures the rule pre-classifier, content extractor, and OpenAI-compatible LLM/VLM client.
type AIConfig struct {
	Enabled           bool     `toml:"enabled"`
	Provider          string   `toml:"provider"`            // "ollama" | "openai_compatible"
	BaseURL           string   `toml:"base_url"`            // e.g. "http://127.0.0.1:11434/v1"
	APIKey            string   `toml:"api_key"`             // optional; falls back to SONAR_AI_API_KEY
	Model             string   `toml:"model"`               // e.g. "qwen2.5:7b"
	PrivacyMode       string   `toml:"privacy_mode"`        // "local_only" | "hybrid"
	NeverUploadPaths  []string `toml:"never_upload_paths"`  // paths never sent to non-local endpoints
	ContentRoots      []string `toml:"content_roots"`       // directories eligible for content-layer extraction
	MaxContentBytes   int64    `toml:"max_content_bytes"`   // default 64KB
	MaxConcurrentJobs int      `toml:"max_concurrent_jobs"` // default 2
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

// FavoriteConfig represents a persisted sidebar favorite directory entry.
type FavoriteConfig struct {
	Path  string `toml:"path"`
	Label string `toml:"label,omitempty"` // optional custom display name; empty uses built-in label or folder basename
	Kind  string `toml:"kind,omitempty"`  // "home"|"desktop"|"downloads"|"documents"|"pictures"|"applications"|"projects"|"custom"
}

// DefaultConnectRelayURL is the hosted relay used when no override is configured.
const DefaultConnectRelayURL = "https://sonar-connect.sonar-connect-relay.workers.dev"

// ConnectConfig configures the optional Cloudflare-backed Sonar Connect host.
type ConnectConfig struct {
	Enabled  bool   `toml:"enabled"`
	RelayURL string `toml:"relay_url,omitempty"`
}

// EffectiveRelayURL returns the configured relay or the hosted default.
func (c ConnectConfig) EffectiveRelayURL() string {
	return NormalizeConnectRelayURL(c.RelayURL)
}

// NormalizeConnectRelayOverride trims a user-supplied relay URL. Empty means
// the built-in relay, so the default address is never persisted in config.toml.
func NormalizeConnectRelayOverride(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == DefaultConnectRelayURL {
		return ""
	}
	return raw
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
	Theme                string              `toml:"theme"`              // "system" | "dark" | "light"
	Language             string              `toml:"language"`           // "auto" | "en" | "zh-CN"
	DeviceSwitchMode     string              `toml:"device_switch_mode"` // "auto" | "current_window" | "new_window"
	VimMode              bool                `toml:"vim_mode"`
	ShowHidden           bool                `toml:"show_hidden"`
	GitAutoTree          bool                `toml:"git_auto_tree"`
	ImageAutoGrid        bool                `toml:"image_auto_grid"`
	GlobalShortcut       string              `toml:"global_shortcut"` // e.g. "CmdOrCtrl+Shift+F"
	Shortcuts            map[string][]string `toml:"shortcuts,omitempty"`
	IndexRoots           []string            `toml:"index_roots"`
	IgnoreNames          []string            `toml:"ignore_names"`
	CLIAdapters          []CLIAdapterConfig  `toml:"cli_adapters"`
	TerminalCmd          string              `toml:"terminal_cmd"`
	Favorites            []FavoriteConfig    `toml:"favorites,omitempty"`
	FavoritesInitialized bool                `toml:"favorites_initialized,omitempty"`
	MacOSFDAPrompted     bool                `toml:"macos_fda_prompted,omitempty"`
	AI                   AIConfig            `toml:"ai"`
	Connect              ConnectConfig       `toml:"connect"`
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
	contentRoots := []string{}
	if home != "" {
		roots = append(roots, home)
		for _, sub := range []string{"Documents", "Downloads", "Desktop"} {
			p := filepath.Join(home, sub)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				contentRoots = append(contentRoots, p)
			}
		}
		if runtime.GOOS == "darwin" {
			icloudDrive := filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
			if st, err := os.Stat(icloudDrive); err == nil && st.IsDir() {
				contentRoots = append(contentRoots, icloudDrive)
			}
		}
	}
	shortcut := "Alt+Shift+Space"
	if runtime.GOOS == "darwin" {
		shortcut = "CmdOrCtrl+Shift+F"
	}
	return &Config{
		Theme:            ThemeSystem,
		Language:         "auto",
		DeviceSwitchMode: DeviceSwitchAuto,
		VimMode:          false,
		ShowHidden:       false,
		GitAutoTree:      true,
		ImageAutoGrid:    true,
		GlobalShortcut:   shortcut,
		IndexRoots:       roots,
		IgnoreNames:      DefaultIgnoreNames(),
		CLIAdapters:      []CLIAdapterConfig{},
		AI: AIConfig{
			Enabled:     true,
			Provider:    "ollama",
			BaseURL:     "http://127.0.0.1:11434/v1",
			Model:       "qwen2.5:7b",
			PrivacyMode: "local_only",
			NeverUploadPaths: []string{
				"~/.ssh",
				"~/.gnupg",
				"~/.aws",
				"~/Documents/Keys",
				"~/Finance",
			},
			ContentRoots:      contentRoots,
			MaxContentBytes:   64 * 1024,
			MaxConcurrentJobs: 2,
		},
	}
}

// EffectiveAPIKey returns the configured API key or the SONAR_AI_API_KEY env var.
func (a AIConfig) EffectiveAPIKey() string {
	if a.APIKey != "" {
		return a.APIKey
	}
	return os.Getenv("SONAR_AI_API_KEY")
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
	if cfg.AI.MaxContentBytes <= 0 {
		cfg.AI.MaxContentBytes = 64 * 1024
	}
	if cfg.AI.MaxConcurrentJobs <= 0 {
		cfg.AI.MaxConcurrentJobs = 2
	}
	if cfg.AI.PrivacyMode == "" {
		cfg.AI.PrivacyMode = "local_only"
	}
	cfg.Theme = NormalizeThemeMode(cfg.Theme)
	cfg.DeviceSwitchMode = NormalizeDeviceSwitchMode(cfg.DeviceSwitchMode)
	cfg.Connect.RelayURL = NormalizeConnectRelayOverride(cfg.Connect.RelayURL)
	cfg.IgnoreNames = mergeDefaultIgnoreNames(cfg.IgnoreNames)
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
	return cfg, nil
}

// Save writes the current config to config.toml.
func Save(cfg *Config) error {
	cfg.Connect.RelayURL = NormalizeConnectRelayOverride(cfg.Connect.RelayURL)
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

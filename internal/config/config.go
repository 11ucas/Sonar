package config

import (
	"os"
	"path/filepath"
	"runtime"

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

// Config holds user-configurable runtime settings for Smart Finder.
type Config struct {
	Theme          string             `toml:"theme"`           // "dark" | "light"
	VimMode        bool               `toml:"vim_mode"`
	ShowHidden     bool               `toml:"show_hidden"`
	GlobalShortcut string             `toml:"global_shortcut"` // e.g. "CmdOrCtrl+Shift+F"
	IndexRoots     []string           `toml:"index_roots"`
	IgnoreNames    []string           `toml:"ignore_names"`
	CLIAdapters    []CLIAdapterConfig `toml:"cli_adapters"`
	TerminalCmd    string             `toml:"terminal_cmd"`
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
		shortcut = "Cmd+Shift+F"
	}
	return &Config{
		Theme:          "dark",
		VimMode:        false,
		ShowHidden:     false,
		GlobalShortcut: shortcut,
		IndexRoots:     roots,
		IgnoreNames: []string{
			".git",
			"node_modules",
			"target",
			"dist",
			"build",
			".cache",
			".npm",
			".cargo",
			".Trash",
			"Trash",
			"__pycache__",
			".venv",
			"Library",
		},
		CLIAdapters: []CLIAdapterConfig{},
	}
}

// ConfigDir returns the OS-appropriate config directory for Smart Finder.
func ConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "smart-finder")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "smart-finder")
}

// DataDir returns the OS-appropriate persistent data directory (SQLite DB, logs).
func DataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "smart-finder")
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "smart-finder")
	}
	return filepath.Join(home, ".local", "share", "smart-finder")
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
	return cfg, nil
}

// Save writes the current config to config.toml.
func Save(cfg *Config) error {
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

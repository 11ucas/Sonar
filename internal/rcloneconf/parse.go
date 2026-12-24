package rcloneconf

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Remote is one [section] from rclone.conf. Keys are stored lowercase.
type Remote struct {
	Name   string
	Values map[string]string
}

// Type returns the rclone backend type value (lowercase, trimmed).
func (r Remote) Type() string {
	return strings.ToLower(strings.TrimSpace(r.Values["type"]))
}

// Get returns the raw value for key (case-insensitive).
func (r Remote) Get(key string) string {
	return strings.TrimSpace(r.Values[strings.ToLower(strings.TrimSpace(key))])
}

// Field returns the first non-empty value among the supplied aliases.
func (r Remote) Field(keys ...string) string {
	for _, key := range keys {
		if value := r.Get(key); value != "" {
			return value
		}
	}
	return ""
}

// Config is a parsed rclone.conf file.
type Config struct {
	Remotes []Remote
}

// Parse parses INI-style rclone.conf content. Errors only include line numbers
// and structural descriptions, never values that could contain secrets.
func Parse(data string) (*Config, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	data = strings.ReplaceAll(data, "\r\n", "\n")
	data = strings.ReplaceAll(data, "\r", "\n")
	lines := strings.Split(data, "\n")
	cfg := &Config{}
	seen := map[string]bool{}
	var current *Remote
	for index, line := range lines {
		lineNo := index + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			if !strings.HasSuffix(trimmed, "]") {
				return nil, fmt.Errorf("rclone config line %d: unterminated section header", lineNo)
			}
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]"))
			if name == "" {
				return nil, fmt.Errorf("rclone config line %d: empty remote name", lineNo)
			}
			if strings.ContainsAny(name, "[]") {
				return nil, fmt.Errorf("rclone config line %d: invalid remote name", lineNo)
			}
			folded := strings.ToLower(name)
			if seen[folded] {
				return nil, fmt.Errorf("rclone config line %d: duplicate remote section %q", lineNo, name)
			}
			seen[folded] = true
			cfg.Remotes = append(cfg.Remotes, Remote{Name: name, Values: map[string]string{}})
			current = &cfg.Remotes[len(cfg.Remotes)-1]
			continue
		}
		if current == nil {
			return nil, fmt.Errorf("rclone config line %d: key/value outside a [remote] section", lineNo)
		}
		eq := strings.Index(trimmed, "=")
		if eq <= 0 {
			return nil, fmt.Errorf("rclone config line %d: expected key = value", lineNo)
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
		if key == "" {
			return nil, fmt.Errorf("rclone config line %d: empty key", lineNo)
		}
		current.Values[key] = strings.TrimSpace(trimmed[eq+1:])
	}
	return cfg, nil
}

// ParseFile reads and parses an rclone.conf path. A leading ~ is expanded.
func ParseFile(path string) (*Config, error) {
	path = ExpandPath(path)
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("rclone config path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read rclone config: %w", err)
	}
	return Parse(string(data))
}

// ExpandPath expands a leading ~/ using the current user's home directory.
func ExpandPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// DefaultConfigPath returns rclone's standard config location on this platform.
func DefaultConfigPath() string {
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			return filepath.Join(appData, "rclone", "rclone.conf")
		}
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "rclone", "rclone.conf")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "~/.config/rclone/rclone.conf"
	}
	return filepath.Join(home, ".config", "rclone", "rclone.conf")
}

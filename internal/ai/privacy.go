package ai

import (
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/config"
)

// IsLocalEndpoint reports whether baseURL points to a loopback or local LAN host.
func IsLocalEndpoint(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".local") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// ExpandHome resolves a leading "~" path prefix against the user's home directory.
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			if p == "~" {
				return filepath.Clean(home)
			}
			return filepath.Join(home, p[2:])
		}
	}
	return filepath.Clean(p)
}

// IsSensitivePath returns true if filePath resides inside any configured never_upload_paths subtree.
func IsSensitivePath(filePath string, neverUploadPaths []string) bool {
	cleanFile := filepath.Clean(filePath)
	for _, raw := range neverUploadPaths {
		blocked := ExpandHome(raw)
		if blocked == "" {
			continue
		}
		if cleanFile == blocked || strings.HasPrefix(cleanFile, blocked+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// AllowLLMCall enforces privacy_mode ("local_only" vs "hybrid") and never_upload_paths.
// Returns (allowed, sourceLabel, reasonIfDenied).
func AllowLLMCall(cfg config.AIConfig, filePath string) (bool, string, string) {
	if !cfg.Enabled || strings.TrimSpace(cfg.BaseURL) == "" || strings.TrimSpace(cfg.Model) == "" {
		return false, "", "AI endpoint or model not configured"
	}
	local := IsLocalEndpoint(cfg.BaseURL)
	if local {
		return true, "local_llm", ""
	}
	if strings.ToLower(cfg.PrivacyMode) != "hybrid" {
		return false, "", "blocked by local_only privacy mode"
	}
	if IsSensitivePath(filePath, cfg.NeverUploadPaths) {
		return false, "", "blocked by never_upload_paths privacy fence"
	}
	return true, "cloud_llm", ""
}

package engine

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
)

// appResourceCacheDir mirrors the desktop App Resources cache location so
// decoded WeChat images land in the same directory the UI already uses.
func appResourceCacheDir(platform, homeDir string) string {
	if strings.TrimSpace(homeDir) == "" {
		return ""
	}
	switch platform {
	case "darwin":
		return filepath.Join(homeDir, "Library", "Caches", "sonar", "wechat-resources")
	case "windows":
		return filepath.Join(homeDir, "AppData", "Local", "sonar", "wechat-resources")
	default:
		return filepath.Join(homeDir, ".cache", "sonar", "wechat-resources")
	}
}

// AppResourcesOptions returns the WeChat resource discovery/scan options for
// this engine, resolving the home directory and per-platform decoded cache dir.
func (e *Engine) AppResourcesOptions() appresources.Options {
	homeDir := ""
	if resolved, err := os.UserHomeDir(); err == nil {
		homeDir = strings.TrimSpace(resolved)
	}
	platform := runtime.GOOS
	return appresources.Options{
		Platform: platform,
		HomeDir:  homeDir,
		Env:      os.Getenv,
		CacheDir: appResourceCacheDir(platform, homeDir),
	}
}

// DetectWeChatResources performs the cheap sidebar-level WeChat detection
// without walking the full resource trees.
func (e *Engine) DetectWeChatResources() appresources.Discovery {
	if e == nil {
		return appresources.Discovery{}
	}
	return appresources.Detect(e.AppResourcesOptions())
}

// ScanWeChatResources lazily walks the discovered WeChat roots and returns the
// resources matching filter/query.
func (e *Engine) ScanWeChatResources(ctx context.Context, filter appresources.Filter, query string) appresources.ScanResult {
	if e == nil {
		return appresources.ScanResult{Fatal: true, Error: "engine unavailable"}
	}
	opts := e.AppResourcesOptions()
	disc := appresources.Detect(opts)
	res := appresources.Scan(ctx, opts, disc)
	if filter == "" {
		filter = appresources.FilterAll
	}
	res.Items = appresources.FilterItems(res.Items, filter, query)
	return res
}

// DecodeWeChatWXGF decodes a WXGF-backed WeChat .dat image to a full-resolution
// cached image file, returning the content path and its extension.
func (e *Engine) DecodeWeChatWXGF(ctx context.Context, sourcePath, accountID string, size int64, mod time.Time) (string, string, error) {
	opts := e.AppResourcesOptions()
	return appresources.DecodeWXGFFullImage(ctx, opts, sourcePath, accountID, size, mod)
}

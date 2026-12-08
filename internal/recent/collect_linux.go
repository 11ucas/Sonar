//go:build linux

package recent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func collectPlatformCandidates(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error) {
	if kind == TabOpened {
		xbelPath := linuxRecentlyUsedPath()
		if xbelPath == "" {
			return nil, nil
		}
		return parseXBELFile(xbelPath, since)
	}
	return walkRecentFiles(ctx, kind, roots, since, ignoreNames, limit)
}

func linuxRecentlyUsedPath() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		return filepath.Join(xdg, "recently-used.xbel")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "share", "recently-used.xbel")
	}
	return ""
}

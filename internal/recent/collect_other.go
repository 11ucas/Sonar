//go:build !darwin && !windows && !linux

package recent

import (
	"context"
	"time"
)

func collectPlatformCandidates(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error) {
	if kind == TabOpened {
		return nil, nil
	}
	return walkRecentFiles(ctx, kind, roots, since, ignoreNames, limit)
}

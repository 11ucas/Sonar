package mainwin

import (
	"context"

	"github.com/11ucas/sonar/internal/provider"
)

// SetLargeDirectoryLoadHandler registers a non-blocking hook invoked after a
// directory listing completes. The desktop app wires this to internal/memtrim.
func (a *App) SetLargeDirectoryLoadHandler(fn func(int)) {
	a.onLargeDirectoryLoad = fn
}

func (a *App) noteLargeDirectoryLoad(entryCount int) {
	if a != nil && a.onLargeDirectoryLoad != nil {
		a.onLargeDirectoryLoad(entryCount)
	}
}

// listDirectoryPage wraps the shared page lister so all directory load paths
// report their result count without changing loading or UI semantics.
func (a *App) listDirectoryPage(ctx context.Context, p provider.FileProvider, dir, token string) ([]provider.Entry, string, error) {
	entries, next, err := listDirectoryPage(ctx, p, dir, token)
	if err == nil {
		a.noteLargeDirectoryLoad(len(entries))
	}
	return entries, next, err
}

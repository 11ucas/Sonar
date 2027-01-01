package engine

import (
	"slices"

	"github.com/11ucas/sonar/internal/config"
)

// WorkspacesSnapshot returns a thread-safe copy of the persisted workspace
// definitions (deep-copied so callers may mutate freely).
func (e *Engine) WorkspacesSnapshot() []config.WorkspaceConfig {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.Config == nil {
		return nil
	}
	return cloneWorkspaces(e.Config.Workspaces)
}

// SetWorkspaces replaces the workspace definitions in memory atomically for
// concurrent readers across windows (paired with SetFavorites).
func (e *Engine) SetWorkspaces(items []config.WorkspaceConfig) {
	e.mu.Lock()
	if e.Config != nil {
		if items == nil {
			e.Config.Workspaces = nil
		} else {
			e.Config.Workspaces = cloneWorkspaces(items)
		}
	}
	e.mu.Unlock()
}

func cloneWorkspaces(in []config.WorkspaceConfig) []config.WorkspaceConfig {
	if in == nil {
		return nil
	}
	out := make([]config.WorkspaceConfig, len(in))
	for i, ws := range in {
		out[i] = ws
		out[i].Members = slices.Clone(ws.Members)
	}
	return out
}

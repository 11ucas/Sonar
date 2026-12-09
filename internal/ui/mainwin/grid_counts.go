package mainwin

import (
	"strconv"

	"github.com/11ucas/sonar/internal/provider"
)

// syncGridCountScopes publishes the local folders visible in a Grid view so
// their immediate-child counts can be refreshed in the background.
func (a *App) syncGridCountScopes() {
	if a == nil || a.gridCounts == nil {
		return
	}
	scopes := make(map[string][]string)
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || a.effectiveViewMode(t) != ViewGrid {
			continue
		}
		paths := make(map[string]struct{})
		for _, ent := range t.Filtered {
			if !ent.IsDir || ent.IsCloudOnly() || ent.HostID != provider.LocalHostID || ent.Path == "" {
				continue
			}
			paths[ent.Path] = struct{}{}
		}
		if len(paths) == 0 {
			continue
		}
		list := make([]string, 0, len(paths))
		for path := range paths {
			list = append(list, path)
		}
		scopes["grid:tab:"+strconv.FormatUint(t.ID, 10)] = list
	}
	a.gridCounts.SetScopes(scopes)
}

func (a *App) handleGridCountUpdate() {
	win := a.win
	if win == nil {
		return
	}
	win.Update(func() {
		win.Invalidate()
	})
}

// gridEntryMetaText returns the third line of a Grid tile. Files expose their
// size; local directories expose an asynchronously counted child total.
func (a *App) gridEntryMetaText(ent provider.Entry) string {
	if !ent.IsDir {
		return formatSize(ent.Size)
	}
	if ent.HostID != provider.LocalHostID || ent.IsCloudOnly() || a.gridCounts == nil {
		return ""
	}
	count, truncated, ok := a.gridCounts.Lookup(ent.Path)
	if !ok {
		return ""
	}
	if truncated {
		return a.tf("grid.item_count_truncated", formatCommas(int64(count)))
	}
	return a.tf("grid.item_count", count)
}

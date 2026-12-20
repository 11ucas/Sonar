package mainwin

import (
	"context"
	"fmt"

	"github.com/11ucas/sonar/internal/dirsize"
	"github.com/11ucas/sonar/internal/provider"
)

// AutoFolderSize reports whether background local folder size calculation is enabled.
func (a *App) AutoFolderSize() bool {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return false
	}
	return a.eng.Config.AutoFolderSize
}

// setAutoFolderSizeFromSettings handles the General settings switch. Enabling
// requires an explicit confirmation because recursive folder scans increase
// memory and battery use.
func (a *App) setAutoFolderSizeFromSettings(enabled bool) {
	if !enabled {
		a.SetAutoFolderSize(false)
		return
	}
	if a.AutoFolderSize() {
		return
	}
	a.confirmThen(&confirmRequest{
		title:   a.t("settings.auto_folder_size_warn_title"),
		message: a.t("settings.auto_folder_size_warn_message"),
		action:  a.t("settings.auto_folder_size_warn_action"),
		cancel:  a.t("dialog.cancel"),
	}, func(confirmed bool) {
		if confirmed {
			a.SetAutoFolderSize(true)
		}
	})
}

// SetAutoFolderSize persists the General setting and immediately updates visible views.
func (a *App) SetAutoFolderSize(enabled bool) {
	if a == nil || a.eng == nil || a.eng.Config == nil || a.eng.Config.AutoFolderSize == enabled {
		return
	}
	a.eng.Config.AutoFolderSize = enabled
	a.eng.Config.AutoFolderSizeSet = true
	if a.dirSizes != nil {
		a.dirSizes.SetEnabled(enabled)
	}
	a.syncDirSizeScopes()
	a.refreshDirSizeViews()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) scanDirectorySize(ctx context.Context, path string, budget dirsize.Budget) dirsize.Result {
	if a == nil || a.eng == nil || a.eng.Registry == nil {
		return dirsize.Result{Err: dirsize.ErrIncomplete}
	}
	p, ok := a.eng.Registry.Get(provider.LocalHostID)
	if !ok {
		return dirsize.Result{Err: dirsize.ErrIncomplete}
	}
	sizer, ok := p.(provider.DirectorySizer)
	if !ok {
		return dirsize.Result{Err: dirsize.ErrIncomplete}
	}
	result, err := sizer.DirectorySize(ctx, path, provider.DirectorySizeBudget{
		MaxEntries:  budget.MaxEntries,
		MaxDuration: budget.MaxDuration,
	})
	if err != nil {
		return dirsize.Result{Err: err}
	}
	return dirsize.Result{
		Bytes:    result.Bytes,
		Complete: result.Complete,
		Sizes:    result.Sizes,
	}
}

func (a *App) handleDirSizeUpdate() {
	win := a.win
	if win == nil {
		return
	}
	win.Update(func() {
		a.refreshDirSizeViews()
	})
}

func (a *App) refreshDirSizeViews() {
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.SortField != SortSize {
			continue
		}
		if t.CategoryID == "" {
			a.applyFilterAndSort(t)
			continue
		}
		a.sortEntries(t.Filtered, SortSize, t.SortDesc)
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

// syncDirSizeScopes publishes the local folder paths currently worth scanning.
// Grid and Recent views do not trigger bulk size scans, but selected/preview
// folders remain eligible so their metadata panels can show a size. Grid item
// counts are synced separately from the visible Grid scopes.
func (a *App) syncDirSizeScopes() {
	a.syncGridCountScopes()
	if a.dirSizes == nil {
		return
	}
	if !a.AutoFolderSize() {
		a.dirSizes.SetScopes(nil)
		return
	}

	scopes := make(map[string][]string)
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID {
			continue
		}
		paths := make(map[string]struct{})
		add := func(ent provider.Entry) {
			if ent.IsDir && ent.HostID == provider.LocalHostID && ent.Path != "" {
				paths[ent.Path] = struct{}{}
			}
		}

		if !t.recentView() && !t.appResourceView() && !(t.CategoryID == "" && a.effectiveViewMode(t) == ViewGrid) {
			if a.effectiveViewMode(t) == ViewTree && t.CategoryID == "" {
				for _, row := range t.TreeRows {
					if row.Kind == TreeRowEntry {
						add(row.Entry)
					}
				}
			} else {
				for _, ent := range t.Filtered {
					add(ent)
				}
			}
		}
		if t.ShowPreview {
			if ent, ok := a.selectedEntry(t); ok {
				add(ent)
			}
			if t.PreviewRoot != nil {
				t.PreviewRoot.walkPanes(func(pane *PreviewPane) {
					for _, pt := range pane.Tabs {
						if pt != nil {
							add(pt.Plan.Entry)
						}
					}
				})
			}
		}
		if len(paths) > 0 {
			list := make([]string, 0, len(paths))
			for path := range paths {
				list = append(list, path)
			}
			scopes[fmt.Sprintf("tab:%d", t.ID)] = list
		}
	}
	a.dirSizes.SetScopes(scopes)
}

func (a *App) invalidateDirSizes(paths ...string) {
	if a.dirSizes != nil {
		a.dirSizes.Invalidate(paths...)
	}
	if a.gridCounts != nil {
		a.gridCounts.Invalidate(paths...)
	}
}

// entryDisplaySize returns the size shown in list-like surfaces. Local folder
// sizes are available only after a complete background scan.
func (a *App) entryDisplaySize(ent provider.Entry) (int64, bool) {
	if !ent.IsDir {
		return ent.Size, true
	}
	if ent.HostID != provider.LocalHostID || a.dirSizes == nil || !a.AutoFolderSize() {
		return 0, false
	}
	return a.dirSizes.Lookup(ent.Path)
}

func (a *App) entryDisplaySizeText(ent provider.Entry) string {
	if size, ok := a.entryDisplaySize(ent); ok {
		return formatSize(size)
	}
	return "--"
}

func (a *App) selectedTotalSize(entries []provider.Entry) (int64, bool) {
	var total int64
	for _, ent := range entries {
		size, ok := a.entryDisplaySize(ent)
		if !ok {
			return 0, false
		}
		total += size
	}
	return total, true
}

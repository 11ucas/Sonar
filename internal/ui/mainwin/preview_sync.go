package mainwin

import (
	"context"

	"github.com/11ucas/sonar/internal/provider"
)

// syncPreview updates the focused directory tab's active preview pane ephemeral tab when file selection changes.
func (a *App) syncPreview() {
	a.syncPreviewForTab(a.curTab())
}

// clearEphemeralPreviewForTab removes any non-pinned (ephemeral) preview tab from
// dirTab's active preview pane without disturbing pinned preview tabs. If no tabs
// remain across the preview tree, it collapses the preview pane.
func (a *App) clearEphemeralPreviewForTab(dirTab *Tab) {
	if dirTab == nil || dirTab.PreviewRoot == nil {
		return
	}
	pane := a.activePreviewPaneFor(dirTab)
	if pane == nil {
		return
	}
	if idx, eph := pane.findEphemeralTab(); eph != nil {
		eph.destroyWebView()
		pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
		if pane.ActiveIdx >= len(pane.Tabs) {
			pane.ActiveIdx = max(0, len(pane.Tabs)-1)
		}
		if len(pane.Tabs) == 0 && dirTab.PreviewRoot.leafCount() > 1 {
			dirTab.PreviewRoot = collapseEmptyPane(dirTab.PreviewRoot, pane.ID)
			if dirTab.ActivePreviewPaneID == pane.ID {
				if first := dirTab.PreviewRoot.firstLeaf(); first != nil {
					dirTab.ActivePreviewPaneID = first.ID
				}
			}
		} else if dirTab.PreviewRoot.totalTabCount() == 0 {
			a.setTabPreviewOpen(dirTab, false)
		}
		a.syncTabAdaptivePreviewWidth(dirTab, 0)
	}
}

// syncPreviewForTab updates dirTab's active preview pane ephemeral tab when its selection changes.
func (a *App) syncPreviewForTab(dirTab *Tab) {
	if dirTab == nil {
		return
	}
	a.syncDirSizeScopes()
	if a.isGalleryActive(dirTab) {
		if !dirTab.galleryModeActive {
			dirTab.galleryModeActive = true
			a.ensureGalleryDefaultSelection(dirTab)
		}
		a.syncGalleryPreviewForTab(dirTab)
		return
	}
	dirTab.galleryModeActive = false
	if dirTab.GalleryPreview != nil && (dirTab.galleryPreviewLoading || !dirTab.galleryPreviewDue.IsZero() || dirTab.GalleryPreview.Path != "" || dirTab.GalleryPreview.WV != nil) {
		a.clearGalleryPreview(dirTab)
	}
	if !dirTab.ShowPreview {
		return
	}
	pane := a.activePreviewPaneFor(dirTab)
	if pane == nil {
		return
	}
	// If multi-column browsing has focused a deeper column (k >= 1), the active
	// preview is managed by the multi-column selection, not Column 0.
	if dirTab.MultiCol.Active && dirTab.MultiCol.FocusedCol > 0 {
		return
	}
	ent, ok := a.selectedEntry(dirTab)
	if !ok {
		dirTab.devChangesSelectionKey = ""
		a.clearEphemeralPreviewForTab(dirTab)
		return
	}
	if a.isGitProjectMode(dirTab) && ent.IsDir {
		dirTab.devChangesSelectionKey = devSelectionKeyForEntry(ent)
		return
	}
	if a.isColumnPreviewContainer(ent) {
		dirTab.devChangesSelectionKey = devSelectionKeyForEntry(ent)
		a.clearEphemeralPreviewForTab(dirTab)
		return
	}

	// While the Dev Mode Changes tab is active, background directory refreshes
	// must not steal focus back to the currently selected file.
	if act := pane.activeTab(); act != nil && act.IsChanges && a.isGitProjectMode(dirTab) {
		if devSelectionKeyForEntry(ent) == dirTab.devChangesSelectionKey {
			return
		}
	}

	// Same-pane deduplication: if this path is already open in the active pane, activate it.
	if idx, existing := pane.findTabByPath(ent.HostID, ent.Path); existing != nil {
		pane.ActiveIdx = idx
		if existing.needsWebView() && a.win != nil {
			a.ensureTabWebView(existing)
		}
		a.syncTabAdaptivePreviewWidth(dirTab, 0)
		return
	}

	// Reuse existing ephemeral preview tab in the active pane (no tab accumulation, no WebView churn).
	if idx, eph := pane.findEphemeralTab(); eph != nil {
		a.loadPreviewTabEntry(dirTab, eph, ent)
		pane.ActiveIdx = idx
		a.syncTabAdaptivePreviewWidth(dirTab, 0)
		return
	}

	// Otherwise append a fresh ephemeral tab.
	pt := a.newPreviewTab(false)
	a.loadPreviewTabEntry(dirTab, pt, ent)
	pane.Tabs = append(pane.Tabs, pt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	a.syncTabAdaptivePreviewWidth(dirTab, 0)
}

func (a *App) statEntryForPreview(hostID provider.HostID, path string) (provider.Entry, bool) {
	if path == "" {
		return provider.Entry{}, false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return provider.Entry{}, false
	}
	ent, err := p.Stat(context.Background(), path)
	if err != nil {
		return provider.Entry{}, false
	}
	return ent, true
}

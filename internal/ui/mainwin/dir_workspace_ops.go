package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func (a *App) allocDirID() uint64 {
	a.nextDirID++
	return a.nextDirID
}

func (a *App) ensureDirTree() {
	if a.dirRoot != nil {
		if a.dirRoot.findPane(a.activeDirPaneID) == nil {
			if first := a.dirRoot.firstLeaf(); first != nil {
				a.activeDirPaneID = first.ID
			}
		}
		return
	}
	first := a.newWorkspaceTab(a.initialHostID, a.initialDir)
	pane := &DirPane{
		ID:        a.allocDirID(),
		Tabs:      []*Tab{first},
		ActiveIdx: 0,
	}
	a.dirRoot = &DirSplitNode{
		ID:   a.allocDirID(),
		Pane: pane,
	}
	a.activeDirPaneID = pane.ID
}

func (a *App) activeDirPane() *DirPane {
	a.ensureDirTree()
	if p := a.dirRoot.findPane(a.activeDirPaneID); p != nil {
		return p
	}
	p := a.dirRoot.firstLeaf()
	if p != nil {
		a.activeDirPaneID = p.ID
	}
	return p
}

func (a *App) dirPaneCount() int {
	if a.dirRoot == nil {
		return 0
	}
	return a.dirRoot.leafCount()
}

func (a *App) allTabs() []*Tab {
	if a.dirRoot == nil {
		return nil
	}
	return a.dirRoot.allTabs()
}

func (a *App) visibleDirTabs() []*Tab {
	if a.dirRoot == nil {
		return nil
	}
	var out []*Tab
	a.dirRoot.walkPanes(func(dp *DirPane) {
		if act := dp.activeTab(); act != nil {
			out = append(out, act)
		}
	})
	return out
}

func (a *App) totalTabCount() int {
	count := 0
	if a.dirRoot != nil {
		a.dirRoot.walkPanes(func(dp *DirPane) {
			count += len(dp.Tabs)
		})
	}
	return count
}

func (a *App) newWorkspaceTab(hostID provider.HostID, dir string) *Tab {
	sortField := SortName
	sortDesc := false
	autoPreview := true
	if a.dirRoot != nil {
		if cur := a.curTab(); cur != nil {
			sortField = cur.SortField
			sortDesc = cur.SortDesc
			autoPreview = cur.AutoPreview
		}
	}
	t := &Tab{
		ID:           a.allocDirID(),
		HostID:       hostID,
		Dir:          dir,
		SelectedIdx:  -1,
		AnchorIdx:    -1,
		SortField:    sortField,
		SortDesc:     sortDesc,
		ShowHidden:   a.ShowHiddenDefault(),
		PreviewWidth: defaultPreviewWidth,
		ShowPreview:  false,
		AutoPreview:  autoPreview,
	}
	a.ensureTabPreviewTree(t)
	return t
}

func (a *App) setActiveDirPane(paneID uint64) {
	if paneID == 0 || a.dirRoot == nil {
		return
	}
	target := a.dirRoot.findPane(paneID)
	if target == nil {
		return
	}
	if a.activeDirPaneID == paneID {
		return
	}
	var previousHostID provider.HostID
	if prev := a.curTab(); prev != nil {
		previousHostID = prev.HostID
	}
	a.clearAllPendingAutoPreviews()
	a.activeDirPaneID = paneID
	cur := a.curTab()
	if cur != nil {
		a.showPreview = cur.ShowPreview
		if cur.HostID != previousHostID && cur.HostID != provider.LocalHostID {
			a.refreshRemoteHostMetadataAsync(cur.HostID)
		}
	}
	a.updateWindowTitle()
	a.ensureVisiblePreviewWebViews()
	a.refreshActiveDevTabOnFocusChange(cur)
}

func (a *App) focusPaneForTab(t *Tab) {
	if t == nil || a.dirRoot == nil {
		return
	}
	if pane, _ := a.dirRoot.findTabPtr(t); pane != nil {
		a.setActiveDirPane(pane.ID)
	}
}

func (a *App) paneIDForTab(t *Tab) uint64 {
	if t != nil && a.dirRoot != nil {
		if pane, _ := a.dirRoot.findTabPtr(t); pane != nil {
			return pane.ID
		}
	}
	return a.activeDirPaneID
}

func (a *App) switchDirTab(paneID uint64, idx int) {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil || idx < 0 || idx >= len(pane.Tabs) {
		return
	}
	var previousHostID provider.HostID
	if cur := a.curTab(); cur != nil {
		previousHostID = cur.HostID
	}
	changedTab := pane.ActiveIdx != idx
	changedPane := a.activeDirPaneID != pane.ID
	if changedTab {
		if prev := pane.activeTab(); prev != nil {
			prev.stopS3SearchPage()
		}
		a.clearAllPendingAutoPreviews()
		a.markWindowInteracted()
		a.marquee = marqueeState{}
	} else if changedPane {
		a.clearAllPendingAutoPreviews()
		a.markWindowInteracted()
	}
	pane.ActiveIdx = idx
	a.activeDirPaneID = pane.ID
	t := pane.activeTab()
	if t != nil {
		a.loadRestoredTab(t)
		pane.scrollReqTabID = t.ID
		a.showPreview = t.ShowPreview
		a.ensureTabPreviewTree(t)
		if t.HostID != previousHostID && t.HostID != provider.LocalHostID {
			a.refreshRemoteHostMetadataAsync(t.HostID)
		}
	}
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.ensureVisiblePreviewWebViews()
	if changedTab || changedPane {
		a.refreshActiveDevTabOnFocusChange(t)
	}
	if t != nil {
		a.continueS3Search(t)
	}
}

func (a *App) switchWorkspaceTab(idx int) {
	pane := a.activeDirPane()
	if pane == nil {
		return
	}
	a.switchDirTab(pane.ID, idx)
}

func (a *App) closeDirTab(paneID, tabID uint64) {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane, _, _ = a.dirRoot.findTabByID(tabID)
	}
	if pane == nil {
		return
	}
	_, closing := pane.findTabByID(tabID)
	if closing == nil {
		return
	}
	if a.totalTabCount() <= 1 && closing.Onboarding {
		return
	}
	if dirty := a.dirtyPreviewTabsInDirTab(closing); len(dirty) > 0 {
		a.confirmDiscardDirtyPreviewTabs(dirty, func() {
			a.closeDirTabNow(paneID, tabID)
		})
		return
	}
	a.closeDirTabNow(paneID, tabID)
}

func (a *App) closeDirTabNow(paneID, tabID uint64) {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane, _, _ = a.dirRoot.findTabByID(tabID)
	}
	if pane == nil {
		return
	}
	idx, closing := pane.findTabByID(tabID)
	if closing == nil {
		return
	}
	if a.totalTabCount() <= 1 {
		a.resetTabToOnboarding(closing)
		return
	}
	a.storeClosedTab(closing)

	var previousHostID provider.HostID
	if cur := a.curTab(); cur != nil {
		previousHostID = cur.HostID
	}
	a.markWindowInteracted()
	if a.dragHoverTab == closing {
		a.dragHoverTab = nil
		a.dragHoverSince = time.Time{}
	}
	if a.marquee.Tab == closing {
		a.marquee = marqueeState{}
	}
	closing.clearPendingAutoPreview()
	closing.resetDirLoading()
	closing.resetCategoryLoading()
	closing.resetTreeState()
	a.destroyTabPreviewWebViews(closing)

	pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
	if len(pane.Tabs) == 0 && a.dirRoot.leafCount() > 1 {
		neighbor := a.dirRoot.neighborPane(pane.ID)
		a.dirRoot = collapseEmptyDirPane(a.dirRoot, pane.ID)
		if a.activeDirPaneID == pane.ID || a.dirRoot.findPane(a.activeDirPaneID) == nil {
			if neighbor != nil && a.dirRoot.findPane(neighbor.ID) != nil {
				a.activeDirPaneID = neighbor.ID
			} else if first := a.dirRoot.firstLeaf(); first != nil {
				a.activeDirPaneID = first.ID
			}
		}
	} else {
		if pane.ActiveIdx >= len(pane.Tabs) {
			pane.ActiveIdx = max(0, len(pane.Tabs)-1)
		}
		if act := pane.activeTab(); act != nil {
			pane.scrollReqTabID = act.ID
		}
	}

	cur := a.curTab()
	if cur != nil {
		a.showPreview = cur.ShowPreview
		if cur.HostID != previousHostID && cur.HostID != provider.LocalHostID {
			a.refreshRemoteHostMetadataAsync(cur.HostID)
		}
	}
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.ensureVisiblePreviewWebViews()
	if cur != nil {
		a.continueS3Search(cur)
	}
}

func (a *App) closeWorkspaceTab(idx int) {
	pane := a.activeDirPane()
	if pane == nil || idx < 0 || idx >= len(pane.Tabs) {
		return
	}
	a.closeDirTab(pane.ID, pane.Tabs[idx].ID)
}

func (a *App) closeOtherDirTabs(paneID, keepTabID uint64) {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil || len(pane.Tabs) <= 1 {
		return
	}
	_, keep := pane.findTabByID(keepTabID)
	if keep == nil {
		return
	}
	a.markWindowInteracted()
	for _, t := range pane.Tabs {
		if t == keep {
			continue
		}
		if a.dragHoverTab == t {
			a.dragHoverTab = nil
			a.dragHoverSince = time.Time{}
		}
		if a.marquee.Tab == t {
			a.marquee = marqueeState{}
		}
		t.resetDirLoading()
		t.resetCategoryLoading()
		t.resetTreeState()
		a.destroyTabPreviewWebViews(t)
	}
	pane.Tabs = []*Tab{keep}
	pane.ActiveIdx = 0
	pane.scrollReqTabID = keep.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = keep.ShowPreview
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.ensureVisiblePreviewWebViews()
}

func (a *App) closeDirTabsToRight(paneID, tabID uint64) {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		return
	}
	idx, _ := pane.findTabByID(tabID)
	if idx < 0 || idx >= len(pane.Tabs)-1 {
		return
	}
	a.markWindowInteracted()
	for _, t := range pane.Tabs[idx+1:] {
		if a.dragHoverTab == t {
			a.dragHoverTab = nil
			a.dragHoverSince = time.Time{}
		}
		if a.marquee.Tab == t {
			a.marquee = marqueeState{}
		}
		t.resetDirLoading()
		t.resetCategoryLoading()
		t.resetTreeState()
		a.destroyTabPreviewWebViews(t)
	}
	pane.Tabs = pane.Tabs[:idx+1]
	if pane.ActiveIdx >= len(pane.Tabs) {
		pane.ActiveIdx = len(pane.Tabs) - 1
	}
	if act := pane.activeTab(); act != nil {
		pane.scrollReqTabID = act.ID
	}
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.ensureVisiblePreviewWebViews()
}

func (a *App) openNewTabInPane(paneID uint64) *Tab {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	cur := pane.activeTab()
	if cur == nil {
		cur = a.curTab()
	}
	if cur == nil {
		return nil
	}
	a.markWindowInteracted()
	a.clearAllPendingAutoPreviews()
	cur.stopS3SearchPage()
	t := a.newWorkspaceTab(cur.HostID, cur.Dir)
	t.SortField = cur.SortField
	t.SortDesc = cur.SortDesc
	t.AutoPreview = cur.AutoPreview
	t.ShowPreview = false
	pane.Tabs = append(pane.Tabs, t)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = t.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = t.ShowPreview
	a.loadDirInternal(t, t.HostID, t.Dir, "")
	a.updateWindowTitle()
	return t
}

func (a *App) cloneTabForSplit(src *Tab) *Tab {
	if src == nil {
		return nil
	}
	nt := a.newWorkspaceTab(src.HostID, src.Dir)
	nt.SortField = src.SortField
	nt.SortDesc = src.SortDesc
	nt.ViewMode = src.ViewMode
	nt.AutoPreview = src.AutoPreview
	nt.ShowPreview = false
	if src.workspaceView() {
		a.navigateWorkspace(nt, src.WorkspaceID, false)
		return nt
	}
	if src.WorkspaceCtxID != "" {
		nt.WorkspaceCtxID = src.WorkspaceCtxID
		nt.WorkspaceCtxName = src.WorkspaceCtxName
		nt.WorkspaceCtxRoot = src.WorkspaceCtxRoot
		nt.WorkspaceCtxHostID = src.WorkspaceCtxHostID
		nt.WorkspaceCtxLabel = src.WorkspaceCtxLabel
	}
	if src.recentView() {
		a.loadRecentInternal(nt, src.RecentTab)
		return nt
	}
	if src.appResourceView() {
		a.loadAppResourceInternal(nt)
		return nt
	}
	if src.nativeTagView() {
		a.navigateNativeTag(nt, store.NativeTagSummary{
			Key:   src.NativeTagKey,
			Name:  src.NativeTagName,
			Color: src.NativeTagColor,
			Mixed: src.NativeTagMixed,
		})
		return nt
	}
	a.loadDirInternal(nt, src.HostID, src.Dir, "")
	return nt
}

func (a *App) splitDirPaneWithTab(targetPaneID uint64, zone PreviewDropZone, newTab *Tab) *DirPane {
	if newTab == nil {
		return nil
	}
	a.ensureDirTree()
	pane := a.dirRoot.findPane(targetPaneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	if a.dirRoot.leafCount() >= maxDirPanes {
		a.statusNote = a.t("note.dir_max_splits")
		return nil
	}
	a.markWindowInteracted()
	newPane := &DirPane{
		ID:             a.allocDirID(),
		Tabs:           []*Tab{newTab},
		ActiveIdx:      0,
		scrollReqTabID: newTab.ID,
	}
	axis, before := dropZoneToSplit(zone)
	a.dirRoot = a.insertDirSplitNode(a.dirRoot, pane.ID, newPane, axis, before)
	a.demoteGalleryTabsForDirSplit()
	a.activeDirPaneID = newPane.ID
	a.showPreview = newTab.ShowPreview
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.syncPreviewForTab(newTab)
	a.ensureVisiblePreviewWebViews()
	return newPane
}

// splitDirTab clones the given directory tab (or focused tab when tabID==0) into a new split pane.
// SplitHorizontal creates a vertical divider (left | right); SplitVertical creates a horizontal divider (top / bottom).
func (a *App) splitDirTab(paneID, tabID uint64, axis SplitAxis) *DirPane {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	if a.dirRoot.leafCount() >= maxDirPanes {
		a.statusNote = a.t("note.dir_max_splits")
		return nil
	}
	var src *Tab
	if tabID != 0 {
		_, src = pane.findTabByID(tabID)
	} else {
		src = pane.activeTab()
	}
	if src == nil {
		return nil
	}
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	nt := a.cloneTabForSplit(src)
	return a.splitDirPaneWithTab(pane.ID, zone, nt)
}

// splitDirWithEntry splits targetPaneID (or focused pane when 0) and opens ent's folder in the new pane.
func (a *App) splitDirWithEntry(targetPaneID uint64, ent provider.Entry, axis SplitAxis) *DirPane {
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	return a.splitDirWithEntryAtZone(targetPaneID, ent, zone)
}

func (a *App) splitDirWithEntryAtZone(targetPaneID uint64, ent provider.Entry, zone PreviewDropZone) *DirPane {
	a.ensureDirTree()
	if a.dirRoot.leafCount() >= maxDirPanes {
		a.statusNote = a.t("note.dir_max_splits")
		return nil
	}
	targetDir := ent.Path
	selectFile := ""
	if !ent.IsDir {
		targetDir = dirPathForHost(ent.HostID, ent.Path)
		selectFile = ent.Path
	}
	cleanDir := cleanPathForHost(ent.HostID, targetDir)
	if a.shouldInterceptICloudPath(ent.HostID, cleanDir) {
		a.openICloudEnableModal(a.curTab(), cleanDir, selectFile, true)
		return nil
	}
	nt := a.newWorkspaceTab(ent.HostID, cleanDir)
	a.applyWorkspaceMemberContextForNewTab(nt, ent, cleanDir, selectFile)
	a.loadDirInternal(nt, ent.HostID, cleanDir, selectFile)
	return a.splitDirPaneWithTab(targetPaneID, zone, nt)
}

func (a *App) openNativeTagInNewTab(paneID uint64, hostID provider.HostID, summary store.NativeTagSummary) *Tab {
	if !a.eng.NativeTagIndexSupported(hostID) {
		return nil
	}
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	a.markWindowInteracted()
	nt := a.newWorkspaceTab(hostID, a.hostHomeDir(hostID))
	pane.Tabs = append(pane.Tabs, nt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = nt.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = nt.ShowPreview
	a.navigateNativeTag(nt, summary)
	a.updateWindowTitle()
	return nt
}

func (a *App) splitDirWithNativeTag(targetPaneID uint64, hostID provider.HostID, summary store.NativeTagSummary, axis SplitAxis) *DirPane {
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	return a.splitDirWithNativeTagAtZone(targetPaneID, hostID, summary, zone)
}

func (a *App) splitDirWithNativeTagAtZone(targetPaneID uint64, hostID provider.HostID, summary store.NativeTagSummary, zone PreviewDropZone) *DirPane {
	if !a.eng.NativeTagIndexSupported(hostID) {
		return nil
	}
	a.ensureDirTree()
	if a.dirRoot.leafCount() >= maxDirPanes {
		a.statusNote = a.t("note.dir_max_splits")
		return nil
	}
	nt := a.newWorkspaceTab(hostID, a.hostHomeDir(hostID))
	a.navigateNativeTag(nt, summary)
	return a.splitDirPaneWithTab(targetPaneID, zone, nt)
}

func (a *App) reorderDirTab(paneID uint64, srcIdx, insertIdx int) {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil || srcIdx < 0 || srcIdx >= len(pane.Tabs) {
		return
	}
	if insertIdx < 0 || insertIdx > len(pane.Tabs) {
		insertIdx = len(pane.Tabs)
	}
	if insertIdx == srcIdx || insertIdx == srcIdx+1 {
		return
	}
	a.markWindowInteracted()
	activeTabPtr := pane.activeTab()
	tab := pane.Tabs[srcIdx]
	pane.Tabs = append(pane.Tabs[:srcIdx], pane.Tabs[srcIdx+1:]...)
	if insertIdx > srcIdx {
		insertIdx--
	}
	if insertIdx < 0 {
		insertIdx = 0
	}
	if insertIdx > len(pane.Tabs) {
		insertIdx = len(pane.Tabs)
	}
	pane.Tabs = append(pane.Tabs, nil)
	copy(pane.Tabs[insertIdx+1:], pane.Tabs[insertIdx:])
	pane.Tabs[insertIdx] = tab
	if idx := pane.indexOfTab(activeTabPtr); idx >= 0 {
		pane.ActiveIdx = idx
	} else {
		pane.ActiveIdx = insertIdx
	}
}

func (a *App) moveDirTabToPane(srcPaneID, tabID, dstPaneID uint64, insertIdx int) {
	a.ensureDirTree()
	srcPane := a.dirRoot.findPane(srcPaneID)
	dstPane := a.dirRoot.findPane(dstPaneID)
	if srcPane == nil || dstPane == nil {
		return
	}
	srcIdx, tab := srcPane.findTabByID(tabID)
	if tab == nil {
		return
	}
	if srcPane.ID == dstPane.ID {
		a.reorderDirTab(srcPane.ID, srcIdx, insertIdx)
		a.setActiveDirPane(srcPane.ID)
		return
	}

	a.markWindowInteracted()
	srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
	if srcPane.ActiveIdx >= len(srcPane.Tabs) {
		srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
	}
	if insertIdx >= 0 && insertIdx <= len(dstPane.Tabs) {
		dstPane.Tabs = append(dstPane.Tabs, nil)
		copy(dstPane.Tabs[insertIdx+1:], dstPane.Tabs[insertIdx:])
		dstPane.Tabs[insertIdx] = tab
		dstPane.ActiveIdx = insertIdx
	} else {
		dstPane.Tabs = append(dstPane.Tabs, tab)
		dstPane.ActiveIdx = len(dstPane.Tabs) - 1
	}
	dstPane.scrollReqTabID = tab.ID
	if len(srcPane.Tabs) == 0 && a.dirRoot.leafCount() > 1 {
		a.dirRoot = collapseEmptyDirPane(a.dirRoot, srcPane.ID)
	}
	a.activeDirPaneID = dstPane.ID
	a.showPreview = tab.ShowPreview
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.ensureVisiblePreviewWebViews()
}

func (a *App) openEntryInNewTabInPane(paneID uint64, ent provider.Entry) {
	_ = a.openEntryInNewTabInPaneWithPreview(paneID, ent, false)
}

func (a *App) openEntryInNewTabInPaneWithPreview(paneID uint64, ent provider.Entry, previewFile bool) *Tab {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	a.markWindowInteracted()
	if cur := pane.activeTab(); cur != nil {
		cur.stopS3SearchPage()
	}
	targetDir := ent.Path
	selectFile := ""
	if !ent.IsDir {
		targetDir = dirPathForHost(ent.HostID, ent.Path)
		selectFile = ent.Path
	}
	cleanDir := cleanPathForHost(ent.HostID, targetDir)
	if a.shouldInterceptICloudPath(ent.HostID, cleanDir) {
		a.openICloudEnableModal(a.curTab(), cleanDir, selectFile, true)
		return nil
	}
	nt := a.newWorkspaceTab(ent.HostID, cleanDir)
	if previewFile && !ent.IsDir {
		nt.ShowPreview = true
	}
	pane.Tabs = append(pane.Tabs, nt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = nt.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = nt.ShowPreview
	a.applyWorkspaceMemberContextForNewTab(nt, ent, cleanDir, selectFile)
	a.loadDirInternal(nt, ent.HostID, cleanDir, selectFile)
	a.updateWindowTitle()
	return nt
}

func (a *App) insertDirSplitNode(node *DirSplitNode, targetPaneID uint64, newPane *DirPane, axis SplitAxis, insertBefore bool) *DirSplitNode {
	if node == nil {
		return nil
	}
	if node.isLeaf() {
		if node.Pane.ID != targetPaneID {
			return node
		}
		newLeaf := &DirSplitNode{
			ID:   a.allocDirID(),
			Pane: newPane,
		}
		first, second := node, newLeaf
		if insertBefore {
			first, second = newLeaf, node
		}
		return &DirSplitNode{
			ID:     a.allocDirID(),
			Axis:   axis,
			Ratio:  50,
			First:  first,
			Second: second,
		}
	}
	node.First = a.insertDirSplitNode(node.First, targetPaneID, newPane, axis, insertBefore)
	node.Second = a.insertDirSplitNode(node.Second, targetPaneID, newPane, axis, insertBefore)
	return node
}

func collapseEmptyDirPane(node *DirSplitNode, removePaneID uint64) *DirSplitNode {
	if node == nil {
		return nil
	}
	if node.isLeaf() {
		if node.Pane.ID == removePaneID {
			return nil
		}
		return node
	}
	node.First = collapseEmptyDirPane(node.First, removePaneID)
	node.Second = collapseEmptyDirPane(node.Second, removePaneID)
	if node.First == nil {
		return node.Second
	}
	if node.Second == nil {
		return node.First
	}
	return node
}

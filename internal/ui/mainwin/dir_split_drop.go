package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func (a *App) handleDropDirTab(payload DirTabDragPayload, dstPaneID uint64, zone PreviewDropZone, insertIdx int) {
	if payload.PaneID == 0 || payload.TabID == 0 {
		return
	}
	a.ensureDirTree()
	srcPane := a.dirRoot.findPane(payload.PaneID)
	dstPane := a.dirRoot.findPane(dstPaneID)
	if srcPane == nil || dstPane == nil {
		return
	}
	srcIdx, tab := srcPane.findTabByID(payload.TabID)
	if tab == nil {
		return
	}

	isSplitZone := zone == DropZoneLeft || zone == DropZoneRight || zone == DropZoneTop || zone == DropZoneBottom
	if !isSplitZone {
		a.moveDirTabToPane(srcPane.ID, tab.ID, dstPane.ID, insertIdx)
		return
	}

	// Single-tab pane dropped onto its own edge is a no-op.
	if srcPane.ID == dstPane.ID && len(srcPane.Tabs) <= 1 {
		return
	}
	effLeaves := a.dirRoot.leafCount()
	willCollapseSrc := srcPane.ID != dstPane.ID && len(srcPane.Tabs) == 1
	if willCollapseSrc {
		effLeaves--
	}
	if effLeaves >= maxDirPanes {
		a.statusNote = a.t("note.dir_max_splits")
		return
	}

	a.markWindowInteracted()
	srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
	if srcPane.ActiveIdx >= len(srcPane.Tabs) {
		srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
	}
	if willCollapseSrc {
		a.dirRoot = collapseEmptyDirPane(a.dirRoot, srcPane.ID)
	}
	newPane := &DirPane{
		ID:             a.allocDirID(),
		Tabs:           []*Tab{tab},
		ActiveIdx:      0,
		scrollReqTabID: tab.ID,
	}
	axis, before := dropZoneToSplit(zone)
	a.dirRoot = a.insertDirSplitNode(a.dirRoot, dstPane.ID, newPane, axis, before)
	a.demoteGalleryTabsForDirSplit()
	a.activeDirPaneID = newPane.ID
	a.showPreview = tab.ShowPreview
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.syncPreviewForTab(tab)
	a.ensureVisiblePreviewWebViews()
}

func (a *App) handleDropSidebarToPane(payload SidebarDragPayload, dstPaneID uint64, zone PreviewDropZone) {
	a.ensureDirTree()
	isSplitZone := zone == DropZoneLeft || zone == DropZoneRight || zone == DropZoneTop || zone == DropZoneBottom
	switch payload.Kind {
	case SidebarDragFavorite, SidebarDragICloud:
		ent := provider.Entry{
			HostID: payload.HostID,
			Path:   payload.Path,
			Name:   payload.Name,
			IsDir:  true,
		}
		if isSplitZone {
			a.splitDirWithEntryAtZone(dstPaneID, ent, zone)
			return
		}
		a.openEntryInNewTabInPane(dstPaneID, ent)
	case SidebarDragNativeTag:
		summary := store.NativeTagSummary{
			Key:   payload.TagKey,
			Name:  payload.TagName,
			Color: payload.TagColor,
			Mixed: payload.TagMixed,
		}
		if isSplitZone {
			a.splitDirWithNativeTagAtZone(dstPaneID, payload.HostID, summary, zone)
			return
		}
		a.openNativeTagInNewTab(dstPaneID, payload.HostID, summary)
	case SidebarDragRecent:
		if isSplitZone {
			a.splitDirWithRecentAtZone(dstPaneID, zone)
			return
		}
		a.openRecentInNewTab(dstPaneID, recent.TabOpened)
	}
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
	a.loadDirInternal(nt, ent.HostID, cleanDir, selectFile)
	a.updateWindowTitle()
	return nt
}

func (a *App) handleDropFolderToSplitPane(payload DragPayload, dstPaneID uint64, zone PreviewDropZone) {
	if !payload.IsDir || len(payload.Paths) != 1 {
		return
	}
	ent := provider.Entry{
		HostID: payload.HostID,
		Path:   payload.Paths[0],
		Name:   basePathForHost(payload.HostID, payload.Paths[0]),
		IsDir:  true,
	}
	a.splitDirWithEntryAtZone(dstPaneID, ent, zone)
}

func (a *App) openFolderPayloadAsTabInPane(payload DragPayload, dstPaneID uint64) {
	if !payload.IsDir || len(payload.Paths) != 1 {
		return
	}
	ent := provider.Entry{
		HostID: payload.HostID,
		Path:   payload.Paths[0],
		Name:   basePathForHost(payload.HostID, payload.Paths[0]),
		IsDir:  true,
	}
	a.openEntryInNewTabInPane(dstPaneID, ent)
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

// computeDirDropZone determines whether local pointer falls in an outer 22% split edge or center.
func computeDirDropZone(localX, localY, w, h float32, allowSplit bool) PreviewDropZone {
	if !allowSplit || w <= 0 || h <= 0 {
		return DropZoneCenter
	}
	nx := localX / w
	ny := localY / h
	if nx < 0 {
		nx = 0
	} else if nx > 1 {
		nx = 1
	}
	if ny < 0 {
		ny = 0
	} else if ny > 1 {
		ny = 1
	}

	dLeft := nx
	dRight := 1 - nx
	dTop := ny
	dBottom := 1 - ny

	minD := dLeft
	zone := DropZoneLeft
	if dRight < minD {
		minD = dRight
		zone = DropZoneRight
	}
	if dTop < minD {
		minD = dTop
		zone = DropZoneTop
	}
	if dBottom < minD {
		minD = dBottom
		zone = DropZoneBottom
	}

	if minD <= dirEdgeDropThreshold {
		return zone
	}
	return DropZoneCenter
}

// dirTabOverflowState reports whether a tab strip has left/right hidden overflow tabs.
func dirTabOverflowState(s ui.ScrollState) (hasLeft, hasRight bool) {
	if s.MaxX <= 1 {
		return false, false
	}
	return s.X > 1, s.X < s.MaxX-1
}

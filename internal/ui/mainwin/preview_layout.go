package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
)

func (a *App) filterDraggedPreviewFiles(payload DragPayload) []provider.Entry {
	var files []provider.Entry
	for _, p := range payload.Paths {
		ent, ok := a.statEntryForPreview(payload.HostID, p)
		if !ok {
			continue
		}
		files = append(files, ent)
	}
	return files
}

// openEntriesInPreviewPane opens one or more file entries as tabs in target pane (same-pane dedup).
func (a *App) openEntriesInPreviewPane(t *Tab, paneID uint64, entries []provider.Entry, pinned bool, insertIdx int) {
	if t == nil || len(entries) == 0 || a.isGalleryActive(t) {
		return
	}
	t.clearPendingAutoPreview()
	a.ensureTabPreviewTree(t)
	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		pane = a.activePreviewPaneFor(t)
	}
	if pane == nil {
		return
	}
	t.ActivePreviewPaneID = pane.ID

	pos := insertIdx
	for _, ent := range entries {
		if idx, existing := pane.findTabByPath(ent.HostID, ent.Path); existing != nil {
			if pinned {
				existing.Pinned = true
			}
			pane.ActiveIdx = idx
			if existing.needsWebView() && a.win != nil {
				a.ensureTabWebView(existing)
			}
			continue
		}
		pt := a.newPreviewTab(pinned)
		a.loadPreviewTabEntry(t, pt, ent)
		if pos >= 0 && pos <= len(pane.Tabs) {
			pane.Tabs = append(pane.Tabs, nil)
			copy(pane.Tabs[pos+1:], pane.Tabs[pos:])
			pane.Tabs[pos] = pt
			pane.ActiveIdx = pos
			pos++
		} else {
			pane.Tabs = append(pane.Tabs, pt)
			pane.ActiveIdx = len(pane.Tabs) - 1
		}
	}
	a.syncTabAdaptivePreviewWidth(t, 0)
}

// openFileInNewPreviewTab opens a single file, folder, or archive entry as a pinned tab
// in the current directory tab's focused preview pane.
func (a *App) openFileInNewPreviewTab(ent provider.Entry) {
	if ent.Path == "" {
		a.statusNote = a.t("note.preview_files_only")
		return
	}
	t := a.curTab()
	if a.isGalleryActive(t) {
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	pane := a.activePreviewPaneFor(t)
	a.openEntriesInPreviewPane(t, pane.ID, []provider.Entry{ent}, true, -1)
}

// splitEntryRight opens a single file, folder, or archive entry in a new right-hand
// preview split pane in the current directory tab.
func (a *App) splitEntryRight(ent provider.Entry) {
	if ent.Path == "" {
		a.statusNote = a.t("note.preview_files_only")
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	t := a.curTab()
	if a.isGalleryActive(t) {
		return
	}
	if t != nil {
		t.ShowPreview = true
		a.showPreview = true
	}
	pane := a.activePreviewPaneFor(t)
	a.splitPaneWithEntries(t, pane.ID, DropZoneRight, []provider.Entry{ent})
}

func (a *App) handleDropFilesToPreview(payload DragPayload, paneID uint64, zone PreviewDropZone, insertIdx int) {
	if payload.HasStaged() {
		return
	}
	files := a.filterDraggedPreviewFiles(payload)
	if len(files) == 0 {
		a.statusNote = a.t("note.preview_files_only")
		return
	}
	a.markWindowInteracted()
	for _, f := range files {
		a.recordExplicitFileOpen(f)
	}
	t := a.dirTabForPreviewPane(paneID)
	a.focusPaneForTab(t)
	switch zone {
	case DropZoneLeft, DropZoneRight, DropZoneTop, DropZoneBottom:
		a.splitPaneWithEntries(t, paneID, zone, files)
	default:
		a.openEntriesInPreviewPane(t, paneID, files, true, insertIdx)
	}
}

func (a *App) splitPaneWithEntries(t *Tab, targetPaneID uint64, zone PreviewDropZone, entries []provider.Entry) {
	if t == nil || len(entries) == 0 || a.isGalleryActive(t) {
		return
	}
	a.ensureTabPreviewTree(t)
	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	pane := t.PreviewRoot.findPane(targetPaneID)
	if pane == nil {
		pane = a.activePreviewPaneFor(t)
	}
	if pane == nil {
		return
	}
	if len(pane.Tabs) == 0 || t.PreviewRoot.leafCount() >= maxPreviewPanes {
		if len(pane.Tabs) > 0 && t.PreviewRoot.leafCount() >= maxPreviewPanes {
			a.statusNote = a.t("note.preview_max_splits")
		}
		a.openEntriesInPreviewPane(t, pane.ID, entries, true, -1)
		return
	}

	hadHoriz := t.PreviewRoot.hasAxis(SplitHorizontal)
	newPane := &PreviewPane{ID: a.allocPreviewID()}
	for _, ent := range entries {
		if idx, existing := newPane.findTabByPath(ent.HostID, ent.Path); existing != nil {
			newPane.ActiveIdx = idx
			continue
		}
		pt := a.newPreviewTab(true)
		a.loadPreviewTabEntry(t, pt, ent)
		newPane.Tabs = append(newPane.Tabs, pt)
		newPane.ActiveIdx = len(newPane.Tabs) - 1
	}

	axis, before := dropZoneToSplit(zone)
	t.PreviewRoot = a.insertSplitNode(t.PreviewRoot, pane.ID, newPane, axis, before)
	t.ActivePreviewPaneID = newPane.ID
	if axis == SplitHorizontal && !hadHoriz {
		a.autoExpandPreviewWidthForHorizontalSplit(t)
	} else {
		a.syncTabAdaptivePreviewWidth(t, 0)
	}
}

func (a *App) splitPreviewTab(paneID, tabID uint64, axis SplitAxis) {
	a.markWindowInteracted()
	t := a.dirTabForPreviewPane(paneID)
	if t == nil {
		return
	}
	if a.isGalleryActive(t) {
		return
	}
	a.focusPaneForTab(t)
	t.ShowPreview = true
	a.showPreview = true
	a.ensureTabPreviewTree(t)
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		pane = a.activePreviewPaneFor(t)
	}
	if pane == nil {
		return
	}
	var src *PreviewTab
	if tabID != 0 {
		_, src = pane.findTabByID(tabID)
	} else {
		src = pane.activeTab()
	}
	if src == nil || src.Path == "" || src.command != nil {
		return
	}
	if t.PreviewRoot.leafCount() >= maxPreviewPanes {
		a.statusNote = a.t("note.preview_max_splits")
		return
	}
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	ent := src.Plan.Entry
	if ent.Path == "" {
		ent.HostID = src.HostID
		ent.Path = src.Path
	}
	a.splitPaneWithEntries(t, pane.ID, zone, []provider.Entry{ent})
}

func (a *App) handleDropPreviewTab(payload PreviewTabDragPayload, dstPaneID uint64, zone PreviewDropZone, insertIdx int) {
	if payload.PaneID == 0 || payload.TabID == 0 {
		return
	}
	a.markWindowInteracted()
	t := a.dirTabForPreviewPane(dstPaneID)
	if t == nil {
		return
	}
	a.focusPaneForTab(t)
	a.ensureTabPreviewTree(t)
	srcPane := t.PreviewRoot.findPane(payload.PaneID)
	dstPane := t.PreviewRoot.findPane(dstPaneID)
	if srcPane == nil || dstPane == nil {
		return
	}
	srcIdx, tab := srcPane.findTabByID(payload.TabID)
	if tab == nil {
		return
	}

	isSplitZone := zone == DropZoneLeft || zone == DropZoneRight || zone == DropZoneTop || zone == DropZoneBottom
	if isSplitZone {
		if srcPane.ID == dstPane.ID && len(srcPane.Tabs) <= 1 {
			return
		}
		if len(dstPane.Tabs) == 0 {
			a.movePreviewTabToPane(t, srcPane, srcIdx, dstPane, -1)
			return
		}
		effLeaves := t.PreviewRoot.leafCount()
		willCollapseSrc := srcPane.ID != dstPane.ID && len(srcPane.Tabs) == 1
		if willCollapseSrc {
			effLeaves--
		}
		if effLeaves >= maxPreviewPanes {
			a.statusNote = a.t("note.preview_max_splits")
			a.movePreviewTabToPane(t, srcPane, srcIdx, dstPane, -1)
			return
		}

		hadHoriz := t.PreviewRoot.hasAxis(SplitHorizontal)
		srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
		if srcPane.ActiveIdx >= len(srcPane.Tabs) {
			srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
		}
		if willCollapseSrc {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, srcPane.ID)
		}

		tab.Pinned = true
		newPane := &PreviewPane{
			ID:        a.allocPreviewID(),
			Tabs:      []*PreviewTab{tab},
			ActiveIdx: 0,
		}
		axis, before := dropZoneToSplit(zone)
		t.PreviewRoot = a.insertSplitNode(t.PreviewRoot, dstPane.ID, newPane, axis, before)
		t.ActivePreviewPaneID = newPane.ID
		if axis == SplitHorizontal && !hadHoriz {
			a.autoExpandPreviewWidthForHorizontalSplit(t)
		} else {
			a.syncTabAdaptivePreviewWidth(t, 0)
		}
		if tab.needsWebView() && a.win != nil {
			a.ensureTabWebView(tab)
		}
		return
	}

	a.movePreviewTabToPane(t, srcPane, srcIdx, dstPane, insertIdx)
}

func (a *App) movePreviewTabToPane(t *Tab, srcPane *PreviewPane, srcIdx int, dstPane *PreviewPane, insertIdx int) {
	if t == nil || srcPane == nil || dstPane == nil || srcIdx < 0 || srcIdx >= len(srcPane.Tabs) {
		return
	}
	tab := srcPane.Tabs[srcIdx]

	// Same pane reorder
	if srcPane.ID == dstPane.ID {
		if insertIdx < 0 || insertIdx > len(srcPane.Tabs) {
			insertIdx = len(srcPane.Tabs)
		}
		if insertIdx == srcIdx || insertIdx == srcIdx+1 {
			srcPane.ActiveIdx = srcIdx
			t.ActivePreviewPaneID = srcPane.ID
			return
		}
		srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
		if insertIdx > srcIdx {
			insertIdx--
		}
		if insertIdx < 0 {
			insertIdx = 0
		}
		if insertIdx > len(srcPane.Tabs) {
			insertIdx = len(srcPane.Tabs)
		}
		srcPane.Tabs = append(srcPane.Tabs, nil)
		copy(srcPane.Tabs[insertIdx+1:], srcPane.Tabs[insertIdx:])
		srcPane.Tabs[insertIdx] = tab
		srcPane.ActiveIdx = insertIdx
		t.ActivePreviewPaneID = srcPane.ID
		return
	}

	// Cross-pane move: same-pane dedup in dstPane.
	if dupIdx, dup := dstPane.findTabByPath(tab.HostID, tab.Path); dup != nil {
		if tab.Pinned {
			dup.Pinned = true
		}
		dstPane.ActiveIdx = dupIdx
		t.ActivePreviewPaneID = dstPane.ID
		tab.destroyWebView()
		srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
		if srcPane.ActiveIdx >= len(srcPane.Tabs) {
			srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
		}
		if len(srcPane.Tabs) == 0 && t.PreviewRoot.leafCount() > 1 {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, srcPane.ID)
		}
		if dup.needsWebView() && a.win != nil {
			a.ensureTabWebView(dup)
		}
		return
	}

	// Detach from srcPane and insert into dstPane.
	srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
	if srcPane.ActiveIdx >= len(srcPane.Tabs) {
		srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
	}
	tab.Pinned = true
	if insertIdx >= 0 && insertIdx <= len(dstPane.Tabs) {
		dstPane.Tabs = append(dstPane.Tabs, nil)
		copy(dstPane.Tabs[insertIdx+1:], dstPane.Tabs[insertIdx:])
		dstPane.Tabs[insertIdx] = tab
		dstPane.ActiveIdx = insertIdx
	} else {
		dstPane.Tabs = append(dstPane.Tabs, tab)
		dstPane.ActiveIdx = len(dstPane.Tabs) - 1
	}
	t.ActivePreviewPaneID = dstPane.ID
	if len(srcPane.Tabs) == 0 && t.PreviewRoot.leafCount() > 1 {
		t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, srcPane.ID)
	}
	if tab.needsWebView() && a.win != nil {
		a.ensureTabWebView(tab)
	}
	a.syncTabAdaptivePreviewWidth(t, 0)
}

func (a *App) closePreviewTabIn(t *Tab, paneID, tabID uint64) {
	if t == nil || t.PreviewRoot == nil || a.isGalleryActive(t) {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	idx, tab := pane.findTabByID(tabID)
	if tab == nil {
		return
	}
	a.markWindowInteracted()
	tab.destroyWebView()
	pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
	if pane.ActiveIdx >= len(pane.Tabs) {
		pane.ActiveIdx = max(0, len(pane.Tabs)-1)
	}
	if len(pane.Tabs) == 0 && t.PreviewRoot.leafCount() > 1 {
		t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, pane.ID)
		if t.ActivePreviewPaneID == pane.ID {
			if first := t.PreviewRoot.firstLeaf(); first != nil {
				t.ActivePreviewPaneID = first.ID
			}
		}
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	if t.PreviewRoot.totalTabCount() == 0 {
		a.setTabPreviewOpen(t, false)
		return
	}
	if act := pane.activeTab(); act != nil && act.needsWebView() && a.win != nil {
		a.ensureTabWebView(act)
	}
	a.syncTabAdaptivePreviewWidth(t, 0)
}

func (a *App) closePreviewTab(paneID, tabID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	_, tab := pane.findTabByID(tabID)
	if tab == nil {
		return
	}
	if tab.Dirty {
		a.confirmDiscardDirtyPreviewTabs([]*PreviewTab{tab}, func() {
			a.closePreviewTabIn(t, paneID, tabID)
		})
		return
	}
	a.closePreviewTabIn(t, paneID, tabID)
}

func (a *App) closeActivePreviewTab() {
	t := a.curTab()
	if a.isGalleryActive(t) {
		return
	}
	pane := a.activePreviewPaneFor(t)
	if pane == nil {
		return
	}
	act := pane.activeTab()
	if act == nil {
		return
	}
	a.closePreviewTab(pane.ID, act.ID)
}

func (a *App) closeOtherPreviewTabs(paneID, keepTabID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	var others []*PreviewTab
	for _, pt := range pane.Tabs {
		if pt.ID != keepTabID {
			others = append(others, pt)
		}
	}
	a.confirmDiscardDirtyPreviewTabs(others, func() {
		t := a.dirTabForPreviewPane(paneID)
		if t == nil || t.PreviewRoot == nil {
			return
		}
		pane := t.PreviewRoot.findPane(paneID)
		if pane == nil {
			return
		}
		a.markWindowInteracted()
		var kept []*PreviewTab
		for _, pt := range pane.Tabs {
			if pt.ID == keepTabID {
				kept = append(kept, pt)
			} else {
				pt.destroyWebView()
			}
		}
		pane.Tabs = kept
		pane.ActiveIdx = 0
	})
}

func (a *App) closePreviewTabsToRight(paneID, tabID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	idx, _ := pane.findTabByID(tabID)
	if idx < 0 || idx >= len(pane.Tabs)-1 {
		return
	}
	affected := append([]*PreviewTab(nil), pane.Tabs[idx+1:]...)
	a.confirmDiscardDirtyPreviewTabs(affected, func() {
		t := a.dirTabForPreviewPane(paneID)
		if t == nil || t.PreviewRoot == nil {
			return
		}
		pane := t.PreviewRoot.findPane(paneID)
		if pane == nil {
			return
		}
		idx, _ := pane.findTabByID(tabID)
		if idx < 0 || idx >= len(pane.Tabs)-1 {
			return
		}
		a.markWindowInteracted()
		for _, pt := range pane.Tabs[idx+1:] {
			pt.destroyWebView()
		}
		pane.Tabs = pane.Tabs[:idx+1]
		if pane.ActiveIdx >= len(pane.Tabs) {
			pane.ActiveIdx = len(pane.Tabs) - 1
		}
	})
}

func (a *App) closeAllPreviewTabsInPane(paneID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	a.confirmDiscardDirtyPreviewTabs(append([]*PreviewTab(nil), pane.Tabs...), func() {
		t := a.dirTabForPreviewPane(paneID)
		if t == nil || t.PreviewRoot == nil {
			return
		}
		pane := t.PreviewRoot.findPane(paneID)
		if pane == nil {
			return
		}
		a.markWindowInteracted()
		for _, pt := range pane.Tabs {
			pt.destroyWebView()
		}
		pane.Tabs = nil
		pane.ActiveIdx = 0
		if t.PreviewRoot.leafCount() > 1 {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, pane.ID)
			if t.ActivePreviewPaneID == pane.ID {
				if first := t.PreviewRoot.firstLeaf(); first != nil {
					t.ActivePreviewPaneID = first.ID
				}
			}
		}
		if t.PreviewRoot.totalTabCount() == 0 {
			a.setTabPreviewOpen(t, false)
			return
		}
		a.syncTabAdaptivePreviewWidth(t, 0)
	})
}

func (a *App) pinPreviewTab(paneID, tabID uint64, pinned bool) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	_, tab := pane.findTabByID(tabID)
	if tab == nil {
		return
	}
	a.markWindowInteracted()
	if !pinned {
		for _, other := range pane.Tabs {
			if other.ID != tab.ID && !other.Pinned {
				other.Pinned = true
			}
		}
	}
	tab.Pinned = pinned
}

func (a *App) autoExpandPreviewWidthForHorizontalSplit(t *Tab) {
	if t == nil {
		return
	}
	if !t.PreviewWidthManual {
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	if t.PreviewWidth >= 640 {
		return
	}
	avail := a.estimateDirPaneWidth(t)
	if avail <= 0 {
		avail = 1280
	}
	target := avail * 0.58
	if target < 640 {
		target = 640
	}
	_, mainMin := a.previewSplitBounds()
	maxAllowed := avail - mainMin
	if maxAllowed < mainMin {
		maxAllowed = mainMin
	}
	if target > maxAllowed {
		target = maxAllowed
	}
	if target > t.PreviewWidth {
		t.PreviewWidth = target
	}
}

func dropZoneToSplit(zone PreviewDropZone) (SplitAxis, bool) {
	switch zone {
	case DropZoneLeft:
		return SplitHorizontal, true
	case DropZoneRight:
		return SplitHorizontal, false
	case DropZoneTop:
		return SplitVertical, true
	case DropZoneBottom:
		return SplitVertical, false
	default:
		return SplitHorizontal, false
	}
}

func (a *App) insertSplitNode(node *PreviewSplitNode, targetPaneID uint64, newPane *PreviewPane, axis SplitAxis, insertBefore bool) *PreviewSplitNode {
	if node == nil {
		return nil
	}
	if node.isLeaf() {
		if node.Pane.ID != targetPaneID {
			return node
		}
		newLeaf := &PreviewSplitNode{
			ID:   a.allocPreviewID(),
			Pane: newPane,
		}
		first, second := node, newLeaf
		if insertBefore {
			first, second = newLeaf, node
		}
		return &PreviewSplitNode{
			ID:     a.allocPreviewID(),
			Axis:   axis,
			Ratio:  50,
			First:  first,
			Second: second,
		}
	}
	node.First = a.insertSplitNode(node.First, targetPaneID, newPane, axis, insertBefore)
	node.Second = a.insertSplitNode(node.Second, targetPaneID, newPane, axis, insertBefore)
	return node
}

func collapseEmptyPane(node *PreviewSplitNode, removePaneID uint64) *PreviewSplitNode {
	if node == nil {
		return nil
	}
	if node.isLeaf() {
		if node.Pane.ID == removePaneID {
			return nil
		}
		return node
	}
	node.First = collapseEmptyPane(node.First, removePaneID)
	node.Second = collapseEmptyPane(node.Second, removePaneID)
	if node.First == nil {
		return node.Second
	}
	if node.Second == nil {
		return node.First
	}
	return node
}

// computePreviewDropZone determines which edge split zone (outer 25%) or center zone the local pointer falls in.
func computePreviewDropZone(localX, localY, w, h float32, allowSplit bool) PreviewDropZone {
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

	if minD <= edgeDropThreshold {
		return zone
	}
	return DropZoneCenter
}

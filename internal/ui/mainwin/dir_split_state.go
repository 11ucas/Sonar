package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

const (
	maxDirPanes                          = 4
	dirEdgeDropThreshold                 = 0.22
	dirFolderDragSplitHoverDelay         = 300 * time.Millisecond
	dirTabMinWidth               float32 = 96
	dirTabMaxWidth               float32 = 180
	dirTabScrollStep             float32 = 160
	dirTabScrollButtonWidth      float32 = 22
	dirTabFadeSolidWidth         float32 = 16
	dirTabFadeWidth              float32 = 34
	dirSplitMinWidth             float32 = 280
	dirSplitMinHeight            float32 = 160
)

// DirTabDragPayload carries a workspace/pane directory tab being dragged for reorder,
// cross-pane move, or split creation.
type DirTabDragPayload struct {
	PaneID uint64
	TabID  uint64
}

// SidebarDragKind identifies which kind of sidebar entry is being dragged.
type SidebarDragKind int

const (
	SidebarDragFavorite SidebarDragKind = iota
	SidebarDragICloud
	SidebarDragNativeTag
	SidebarDragRecent
)

// SidebarDragPayload carries a sidebar entry dragged onto a directory pane.
type SidebarDragPayload struct {
	Kind     SidebarDragKind
	HostID   provider.HostID
	Path     string
	Name     string
	TagKey   string
	TagName  string
	TagColor uint8
	TagMixed bool
}

// dirFolderHoverState tracks edge-hover timing when dragging a single folder
// over a directory pane's edge split zones so quick drags still perform file moves.
type dirFolderHoverState struct {
	PaneID uint64
	Zone   PreviewDropZone
	Since  time.Time
	Ready  bool
	Path   string
}

// DirPane is a leaf pane in the directory split tree holding one or more directory Tabs.
type DirPane struct {
	ID             uint64
	Tabs           []*Tab
	ActiveIdx      int
	focusRegion    ui.Handle
	tabScroll      ui.ScrollState
	scrollReqTabID uint64

	featureExpandedTabID uint64
	featureMorphTabID    uint64
	featureExpandedAt    time.Time
	featureExpandScrollX float32
	featureExpandLeft    float32
	featureExpandRight   float32
	tabDrag              dirTabDragState
	tabMotion            dirTabMotionState
}

type dirTabDragState struct {
	active       bool
	tabID        uint64
	startIdx     int
	targetIdx    int
	draggedWidth float32
	pressTabID   uint64
	pressWindowX float32
	lastDraggedX float32
	layoutRects  map[uint64]ui.Rect
	anim         map[uint64]*slotSpringAnim
	lastTick     time.Time
}

func (s *dirTabDragState) seedReturnToOrigin(tabID uint64, visualX float32) {
	if s.anim == nil {
		s.anim = make(map[uint64]*slotSpringAnim)
	}
	st := s.anim[tabID]
	if st == nil {
		st = &slotSpringAnim{}
		s.anim[tabID] = st
	}
	st.pos = visualX
	st.vel = 0
	st.target = 0
}

func (s *dirTabDragState) recordLayout(id uint64, r ui.Rect) {
	if r.W <= 0 {
		return
	}
	if s.layoutRects == nil {
		s.layoutRects = make(map[uint64]ui.Rect)
	}
	s.layoutRects[id] = r
}

func (s *dirTabDragState) beginFrame(c *ui.Context, tabs []*Tab) {
	advanceSlotSprings(s.anim, &s.lastTick, c.Now())

	if s.active {
		found := false
		if len(tabs) > 1 {
			for i, tab := range tabs {
				if tab.ID == s.tabID {
					s.startIdx = i
					found = true
					break
				}
			}
		}
		if !found {
			s.active = false
			s.tabID = 0
		}
	}
}

func (s *dirTabDragState) targetIndexForDrag(tabs []*Tab, srcIdx int, draggedX float32) int {
	if srcIdx < 0 || srcIdx >= len(tabs) {
		return srcIdx
	}
	srcRect := s.layoutRects[tabs[srcIdx].ID]
	if srcRect.W <= 0 {
		return srcIdx
	}
	dragCenterX := srcRect.X + srcRect.W/2 + draggedX
	target := srcIdx
	if draggedX > 0 {
		for target+1 < len(tabs) {
			nextRect := s.layoutRects[tabs[target+1].ID]
			if nextRect.W <= 0 || dragCenterX <= nextRect.X+nextRect.W/2 {
				break
			}
			target++
		}
	} else if draggedX < 0 {
		for target-1 >= 0 {
			prevRect := s.layoutRects[tabs[target-1].ID]
			if prevRect.W <= 0 || dragCenterX >= prevRect.X+prevRect.W/2 {
				break
			}
			target--
		}
	}
	return target
}

func (s *dirTabDragState) siblingTargetShift(idx int, gap float32) float32 {
	if !s.active || s.draggedWidth <= 0 {
		return 0
	}
	step := s.draggedWidth + gap
	if s.startIdx < s.targetIdx && idx > s.startIdx && idx <= s.targetIdx {
		return -step
	}
	if s.startIdx > s.targetIdx && idx >= s.targetIdx && idx < s.startIdx {
		return step
	}
	return 0
}

func (s *dirTabDragState) stepSlotAnim(c *ui.Context, id uint64, target float32) float32 {
	return stepSlotSpring(c, &s.anim, id, target)
}

func (s *dirTabDragState) seedReorderTransition(oldTabs, newTabs []*Tab, draggedID uint64, draggedVisualX, gap float32) {
	if len(oldTabs) == 0 || len(newTabs) == 0 {
		return
	}
	if s.anim == nil {
		s.anim = make(map[uint64]*slotSpringAnim)
	}
	oldX := make(map[uint64]float32, len(oldTabs))
	widths := make(map[uint64]float32, len(oldTabs))
	for _, t := range oldTabs {
		r := s.layoutRects[t.ID]
		oldX[t.ID] = r.X
		widths[t.ID] = r.W
	}
	startX := oldX[oldTabs[0].ID]
	x := startX
	for _, t := range newTabs {
		newX := x
		x += widths[t.ID] + gap
		var prevVisualX float32
		if t.ID == draggedID {
			prevVisualX = oldX[t.ID] + draggedVisualX
		} else {
			var curPos float32
			if prev := s.anim[t.ID]; prev != nil {
				curPos = prev.pos
			}
			prevVisualX = oldX[t.ID] + curPos
		}
		st := s.anim[t.ID]
		if st == nil {
			st = &slotSpringAnim{}
			s.anim[t.ID] = st
		}
		st.pos = prevVisualX - newX
		st.vel = 0
		st.target = 0
	}
}

func (p *DirPane) activeTab() *Tab {
	if p == nil || len(p.Tabs) == 0 {
		return nil
	}
	if p.ActiveIdx < 0 {
		p.ActiveIdx = 0
	}
	if p.ActiveIdx >= len(p.Tabs) {
		p.ActiveIdx = len(p.Tabs) - 1
	}
	return p.Tabs[p.ActiveIdx]
}

func (p *DirPane) findTabByID(id uint64) (int, *Tab) {
	if p == nil || id == 0 {
		return -1, nil
	}
	for i, t := range p.Tabs {
		if t != nil && t.ID == id {
			return i, t
		}
	}
	return -1, nil
}

func (p *DirPane) indexOfTab(target *Tab) int {
	if p == nil || target == nil {
		return -1
	}
	for i, t := range p.Tabs {
		if t == target {
			return i
		}
	}
	return -1
}

// DirSplitNode is a recursive binary split tree node for directory panes.
type DirSplitNode struct {
	ID     uint64
	Axis   SplitAxis
	Ratio  float32 // 0..100 percentage allocated to First
	First  *DirSplitNode
	Second *DirSplitNode
	Pane   *DirPane // non-nil => leaf
}

func (n *DirSplitNode) isLeaf() bool {
	return n != nil && n.Pane != nil
}

func (n *DirSplitNode) leafCount() int {
	if n == nil {
		return 0
	}
	if n.isLeaf() {
		return 1
	}
	return n.First.leafCount() + n.Second.leafCount()
}

func (n *DirSplitNode) findPane(id uint64) *DirPane {
	if n == nil || id == 0 {
		return nil
	}
	if n.isLeaf() {
		if n.Pane.ID == id {
			return n.Pane
		}
		return nil
	}
	if p := n.First.findPane(id); p != nil {
		return p
	}
	return n.Second.findPane(id)
}

func (n *DirSplitNode) firstLeaf() *DirPane {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return n.Pane
	}
	if p := n.First.firstLeaf(); p != nil {
		return p
	}
	return n.Second.firstLeaf()
}

func (n *DirSplitNode) findTabByID(tabID uint64) (*DirPane, int, *Tab) {
	if n == nil || tabID == 0 {
		return nil, -1, nil
	}
	if n.isLeaf() {
		if idx, t := n.Pane.findTabByID(tabID); t != nil {
			return n.Pane, idx, t
		}
		return nil, -1, nil
	}
	if p, idx, t := n.First.findTabByID(tabID); t != nil {
		return p, idx, t
	}
	return n.Second.findTabByID(tabID)
}

func (n *DirSplitNode) tabHorizontalRatio(tabID uint64) (float32, bool) {
	if n == nil || tabID == 0 {
		return 0, false
	}
	if n.isLeaf() {
		if _, t := n.Pane.findTabByID(tabID); t != nil {
			return 1, true
		}
		return 0, false
	}
	if r, ok := n.First.tabHorizontalRatio(tabID); ok {
		if n.Axis == SplitHorizontal {
			return r * (n.Ratio / 100), true
		}
		return r, true
	}
	if r, ok := n.Second.tabHorizontalRatio(tabID); ok {
		if n.Axis == SplitHorizontal {
			return r * ((100 - n.Ratio) / 100), true
		}
		return r, true
	}
	return 0, false
}

func (n *DirSplitNode) findTabPtr(target *Tab) (*DirPane, int) {
	if n == nil || target == nil {
		return nil, -1
	}
	if n.isLeaf() {
		if idx := n.Pane.indexOfTab(target); idx >= 0 {
			return n.Pane, idx
		}
		return nil, -1
	}
	if p, idx := n.First.findTabPtr(target); p != nil {
		return p, idx
	}
	return n.Second.findTabPtr(target)
}

func (n *DirSplitNode) hasAxis(axis SplitAxis) bool {
	if n == nil || n.isLeaf() {
		return false
	}
	return n.Axis == axis || n.First.hasAxis(axis) || n.Second.hasAxis(axis)
}

func (n *DirSplitNode) walkPanes(fn func(*DirPane)) {
	if n == nil {
		return
	}
	if n.isLeaf() {
		fn(n.Pane)
		return
	}
	n.First.walkPanes(fn)
	n.Second.walkPanes(fn)
}

func (n *DirSplitNode) walkTabs(fn func(*DirPane, *Tab)) {
	n.walkPanes(func(dp *DirPane) {
		for _, t := range dp.Tabs {
			if t != nil {
				fn(dp, t)
			}
		}
	})
}

func (n *DirSplitNode) allTabs() []*Tab {
	var out []*Tab
	n.walkTabs(func(_ *DirPane, t *Tab) {
		out = append(out, t)
	})
	return out
}

func (n *DirSplitNode) neighborPane(excludeID uint64) *DirPane {
	if n == nil {
		return nil
	}
	var panes []*DirPane
	n.walkPanes(func(dp *DirPane) {
		panes = append(panes, dp)
	})
	for i, dp := range panes {
		if dp.ID == excludeID {
			if i+1 < len(panes) {
				return panes[i+1]
			}
			if i > 0 {
				return panes[i-1]
			}
		}
	}
	for _, dp := range panes {
		if dp.ID != excludeID {
			return dp
		}
	}
	return nil
}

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
	if a.totalTabCount() <= 1 {
		return
	}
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
	if a.totalTabCount() <= 1 {
		return
	}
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

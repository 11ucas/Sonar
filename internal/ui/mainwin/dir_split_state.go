package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/provider"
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

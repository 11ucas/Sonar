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
	SidebarDragWorkspace
	SidebarDragLocation
)

// SidebarDragPayload carries a sidebar entry dragged onto a directory pane.
type SidebarDragPayload struct {
	Kind        SidebarDragKind
	HostID      provider.HostID
	Path        string
	Name        string
	TagKey      string
	TagName     string
	TagColor    uint8
	TagMixed    bool
	WorkspaceID string
	LocationID  string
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

// dirTabOverflowState reports whether a tab strip has left/right hidden overflow tabs.
func dirTabOverflowState(s ui.ScrollState) (hasLeft, hasRight bool) {
	if s.MaxX <= 1 {
		return false, false
	}
	return s.X > 1, s.X < s.MaxX-1
}

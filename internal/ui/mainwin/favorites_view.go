package mainwin

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	defaultFavRowStep = float32(32) // 30px sidebarRow height + 2px Column gap
)

type favoriteDragState struct {
	active            bool
	path              string
	startIdx          int
	targetIdx         int
	step              float32
	skipDraggablePath string
	dragOffsets       map[string]*ui.Point
	anim              map[string]*slotSpringAnim
	lastTick          time.Time
}

func (s *favoriteDragState) effectiveStep() float32 {
	if s.step > 0 {
		return s.step
	}
	return defaultFavRowStep
}

func (s *favoriteDragState) rowOffset(path string) *ui.Point {
	if s.dragOffsets == nil {
		s.dragOffsets = make(map[string]*ui.Point)
	}
	pt := s.dragOffsets[path]
	if pt == nil {
		pt = &ui.Point{}
		s.dragOffsets[path] = pt
	}
	return pt
}

func (s *favoriteDragState) beginFrame(c *ui.Context, favorites []favoriteItem) {
	advanceSlotSprings(s.anim, &s.lastTick, c.Now())

	if s.active {
		found := false
		if len(favorites) > 1 {
			for i, fav := range favorites {
				if fav.Path == s.path {
					s.startIdx = i
					found = true
					break
				}
			}
		}
		if !found {
			s.active = false
			s.path = ""
		}
	}
}

func (s *favoriteDragState) siblingTargetShift(idx int) float32 {
	if !s.active {
		return 0
	}
	step := s.effectiveStep()
	if s.startIdx < s.targetIdx && idx > s.startIdx && idx <= s.targetIdx {
		return -step
	}
	if s.startIdx > s.targetIdx && idx >= s.targetIdx && idx < s.startIdx {
		return step
	}
	return 0
}

func (s *favoriteDragState) stepSlotAnim(c *ui.Context, path string, target float32) float32 {
	return stepSlotSpring(c, &s.anim, path, target)
}

func (s *favoriteDragState) seedReorderTransition(oldOrder, newOrder []favoriteItem, draggedPath string, draggedVisualY, step float32) {
	if s.anim == nil {
		s.anim = make(map[string]*slotSpringAnim)
	}
	if step <= 0 {
		step = defaultFavRowStep
	}
	oldIdxByPath := make(map[string]int, len(oldOrder))
	for i, fav := range oldOrder {
		oldIdxByPath[fav.Path] = i
	}
	for newIdx, fav := range newOrder {
		oldIdx, ok := oldIdxByPath[fav.Path]
		if !ok {
			continue
		}
		var initY float32
		if fav.Path == draggedPath {
			initY = draggedVisualY - float32(newIdx-oldIdx)*step
		} else {
			var curPos float32
			if prev := s.anim[fav.Path]; prev != nil {
				curPos = prev.pos
			}
			initY = curPos + float32(oldIdx-newIdx)*step
		}
		st := s.anim[fav.Path]
		if st == nil {
			st = &slotSpringAnim{}
			s.anim[fav.Path] = st
		}
		st.pos = initY
		st.vel = 0
		st.target = 0
	}
}

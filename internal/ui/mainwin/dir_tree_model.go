package mainwin

import (
	"time"

	"github.com/egoist/mygo/ui"
)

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

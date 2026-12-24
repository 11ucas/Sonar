package mainwin

import (
	"maps"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

type marqueeItemRect struct {
	Path   string
	Idx    int
	Bounds ui.Rect
}

type marqueeState struct {
	Tracking     bool
	Active       bool
	Tab          *Tab
	ContainerID  uint64
	AnchorX      float32
	AnchorY      float32
	PressY       float32
	BaseSet      map[string]bool
	SeenItems    map[int]marqueeItemRect
	LastScrollAt time.Time
}

func normalizedMarqueeRect(x1, y1, x2, y2 float32) ui.Rect {
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	return ui.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

func rectsIntersect(a, b ui.Rect) bool {
	if a.W <= 0 || a.H <= 0 || b.W <= 0 || b.H <= 0 {
		return false
	}
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

// updateMarqueeSelection handles blank-area rubber-band (marquee) multi-selection
// and blank-area click-to-deselect for List, Tree, and Grid containers.
func (a *App) updateMarqueeSelection(c *ui.Context, t *Tab, container ui.Element, scroll *ui.ScrollState, items []marqueeItemRect, anyItemInteracted bool) {
	if t == nil {
		return
	}
	cb := container.Bounds()
	px, py, ptrOver := container.PointerPosition()
	pressed := container.Pressed()
	pointInAnyItem := func(x, y float32) bool {
		for _, it := range items {
			b := it.Bounds
			if b.W > 0 && b.H > 0 && x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H {
				return true
			}
		}
		return false
	}

	if !a.marquee.Tracking {
		if pressed && ptrOver && !anyItemInteracted && cb.W > 0 && cb.H > 0 {
			additive := c.Modifiers()&(ui.Cmd|ui.Ctrl|ui.Shift) != 0
			var baseSet map[string]bool
			if additive {
				baseSet = make(map[string]bool)
				for k, v := range t.SelectedSet {
					if v {
						baseSet[k] = true
					}
				}
				if len(baseSet) == 0 {
					if ent, ok := a.selectedEntry(t); ok {
						baseSet[ent.Path] = true
					}
				}
			}
			a.marquee = marqueeState{
				Tracking:    true,
				Tab:         t,
				ContainerID: container.ID(),
				AnchorX:     px,
				AnchorY:     py + scroll.Y,
				PressY:      py,
				BaseSet:     baseSet,
				SeenItems:   make(map[int]marqueeItemRect),
			}
		} else if !anyItemInteracted && !pointInAnyItem(cb.X+px, cb.Y+py) && container.Clicked() {
			a.handleDirBlankClick(t)
		}
		return
	}

	m := &a.marquee
	if m.Tab != t || m.ContainerID != container.ID() || container.PressCanceled() {
		a.marquee = marqueeState{}
		return
	}

	// Dragged follows the captured press beyond the viewport.
	if _, _, held := container.Dragged(); held {
		if !m.Active && (math.Abs(float64(px-m.AnchorX)) >= 4 || math.Abs(float64(py-m.PressY)) >= 4) {
			m.Active = true
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
		}

		if m.Active {
			endX := max(0, min(px, cb.W))
			endY := max(0, min(py, cb.H))
			selRect := normalizedMarqueeRect(m.AnchorX, m.AnchorY, endX, endY+scroll.Y)

			// Virtualized rows disappear as they scroll away. Keep the bounds
			// of rows the gesture has seen so it can also shrink on reversal.
			for _, it := range items {
				if rectsIntersect(cb, it.Bounds) {
					it.Bounds.X -= cb.X
					it.Bounds.Y += scroll.Y - cb.Y
					m.SeenItems[it.Idx] = it
				}
			}
			nextSet := make(map[string]bool, len(m.BaseSet))
			maps.Copy(nextSet, m.BaseSet)
			lastIdx := -1
			for _, it := range m.SeenItems {
				if rectsIntersect(selRect, it.Bounds) {
					key := it.Path
					if t.workspaceView() && it.Idx >= 0 && it.Idx < len(t.Filtered) {
						key = t.selectionKeyForTab(t.Filtered[it.Idx])
					}
					nextSet[key] = true
					lastIdx = max(lastIdx, it.Idx)
				}
			}
			if !maps.Equal(t.SelectedSet, nextSet) {
				c.AnimationFrame()
			}
			if len(nextSet) > 0 {
				t.SelectedSet = nextSet
				if lastIdx >= 0 {
					t.SelectedIdx = lastIdx
					t.AnchorIdx = lastIdx
				}
			} else {
				t.SelectedSet = nil
			}

			accent := a.palette.AccentInfo
			fill := accent.Alpha(0.16)
			anchorX, anchorY := m.AnchorX, m.AnchorY
			container.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				overlay := normalizedMarqueeRect(r.X+anchorX, r.Y+anchorY-scroll.Y, r.X+endX, r.Y+endY)
				pt.Clip(r, 0, func() {
					pt.Fill(overlay, fill, 3)
					pt.Stroke(overlay, accent, 3, 1)
				})
			})
			m.scrollAtEdge(c, container, scroll, py, cb.H)
		}
		return
	}

	// Pointer released
	wasActive := a.marquee.Active
	a.marquee = marqueeState{}
	if wasActive {
		if len(t.SelectedSet) == 1 {
			t.SelectedSet = nil
		} else if len(t.SelectedSet) == 0 {
			t.deselectAll()
		}
		a.syncPreviewForTab(t)
	} else if !anyItemInteracted && !pointInAnyItem(cb.X+px, cb.Y+py) && container.Clicked() {
		a.handleDirBlankClick(t)
	}
}

func (m *marqueeState) scrollAtEdge(c *ui.Context, container ui.Element, scroll *ui.ScrollState, y, height float32) {
	const (
		edgeSize = 28
		maxSpeed = 720 // DIPs per second
	)
	edge := min(float32(edgeSize), height/2)
	var speed float32
	switch {
	case y < edge && scroll.Y > 0:
		speed = -maxSpeed * min(1, (edge-y)/edge)
	case y > height-edge && scroll.Y < scroll.MaxY:
		speed = maxSpeed * min(1, (y-height+edge)/edge)
	default:
		m.LastScrollAt = time.Time{}
		return
	}

	now := c.Now()
	if !m.LastScrollAt.IsZero() && now.After(m.LastScrollAt) {
		elapsed := min(now.Sub(m.LastScrollAt), 32*time.Millisecond)
		scroll.Y = max(0, min(scroll.Y+speed*float32(elapsed.Seconds()), scroll.MaxY))
		// Apply the offset before the List lays out and writes back its position.
		container.TrackScroll(scroll)
	}
	m.LastScrollAt = now
	c.AnimationFrame()
}

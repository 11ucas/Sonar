package engine

import "slices"

// SidebarLocationsSnapshot returns thread-safe copies of the persisted
// Locations ordering and pinned IDs.
func (e *Engine) SidebarLocationsSnapshot() (order, pinned []string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.Config == nil {
		return nil, nil
	}
	return slices.Clone(e.Config.SidebarLocationOrder), slices.Clone(e.Config.SidebarLocationPinned)
}

// SetSidebarLocations replaces the persisted Locations ordering and pinned IDs.
func (e *Engine) SetSidebarLocations(order, pinned []string) {
	e.mu.Lock()
	if e.Config != nil {
		e.Config.SidebarLocationOrder = slices.Clone(order)
		e.Config.SidebarLocationPinned = slices.Clone(pinned)
	}
	e.mu.Unlock()
}

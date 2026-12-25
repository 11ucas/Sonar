package mainwin

import (
	"sort"

	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarICloudLocationID      = "icloud"
	sidebarAppResourceLocationID = "appres:wechat"
	sidebarTrashLocationID       = "trash"
	sidebarInAppTrashLocationID  = "trash:inapp"
	sidebarSpaceLocationID       = "space"
)

type sidebarLocationEntryKind int

const (
	sidebarLocationICloud sidebarLocationEntryKind = iota
	sidebarLocationVolume
	sidebarLocationPlatform
	sidebarLocationAppResource
	sidebarLocationTrash
	sidebarLocationInAppTrash
	sidebarLocationExternalTrash
	sidebarLocationRemote
	sidebarLocationSpace
)

type sidebarLocationEntry struct {
	ID       string
	Kind     sidebarLocationEntryKind
	Volume   macVolumeInfo
	Location locations.Item
	Host     provider.HostInfo
}

func sidebarVolumeLocationID(path string) string {
	return "volume:" + path
}

func sidebarPlatformLocationID(item locations.Item) string {
	return "loc:" + item.ID
}

func sidebarRemoteLocationID(hostID provider.HostID) string {
	return "remote:" + string(hostID)
}

func (a *App) sidebarLocationEntries() []sidebarLocationEntry {
	var entries []sidebarLocationEntry
	if a.showLocationsSection(nil) {
		if a.effectivePlatform() == "darwin" {
			if a.showICloudSection() {
				entries = append(entries, sidebarLocationEntry{ID: sidebarICloudLocationID, Kind: sidebarLocationICloud})
			}
			for _, vol := range a.macVolumes {
				entries = append(entries, sidebarLocationEntry{
					ID:     sidebarVolumeLocationID(vol.Path),
					Kind:   sidebarLocationVolume,
					Volume: vol,
				})
			}
			if a.appResourcesSectionVisible() {
				entries = append(entries, sidebarLocationEntry{ID: sidebarAppResourceLocationID, Kind: sidebarLocationAppResource})
			}
			if a.trashDir() != "" {
				entries = append(entries, sidebarLocationEntry{ID: sidebarTrashLocationID, Kind: sidebarLocationTrash})
			}
		} else {
			insertedAppResources := false
			for _, item := range a.platformLocations {
				loc := item
				if loc.Kind == locations.KindTrash && !insertedAppResources {
					if a.appResourcesSectionVisible() {
						entries = append(entries, sidebarLocationEntry{ID: sidebarAppResourceLocationID, Kind: sidebarLocationAppResource})
					}
					insertedAppResources = true
				}
				switch {
				case loc.Kind == locations.KindTrash && a.effectivePlatform() == "windows":
					entries = append(entries, sidebarLocationEntry{ID: sidebarInAppTrashLocationID, Kind: sidebarLocationInAppTrash, Location: loc})
				case loc.ExternalApp:
					entries = append(entries, sidebarLocationEntry{ID: sidebarPlatformLocationID(loc), Kind: sidebarLocationExternalTrash, Location: loc})
				case loc.Path != "":
					entries = append(entries, sidebarLocationEntry{ID: sidebarPlatformLocationID(loc), Kind: sidebarLocationPlatform, Location: loc})
				}
			}
			if !insertedAppResources && a.appResourcesSectionVisible() {
				entries = append(entries, sidebarLocationEntry{ID: sidebarAppResourceLocationID, Kind: sidebarLocationAppResource})
			}
		}
	}
	for _, host := range a.remoteSidebarHosts() {
		entries = append(entries, sidebarLocationEntry{
			ID:   sidebarRemoteLocationID(host.ID),
			Kind: sidebarLocationRemote,
			Host: host,
		})
	}
	entries = append(entries, sidebarLocationEntry{ID: sidebarSpaceLocationID, Kind: sidebarLocationSpace})
	return entries
}

func (a *App) sidebarLocationPrefs() (order, pinned []string) {
	if a.eng == nil {
		return nil, nil
	}
	return a.eng.SidebarLocationsSnapshot()
}

func (a *App) orderedSidebarLocationEntries(entries []sidebarLocationEntry) []sidebarLocationEntry {
	order, pinnedSlice := a.sidebarLocationPrefs()
	pinned := make(map[string]bool, len(pinnedSlice))
	for _, id := range pinnedSlice {
		pinned[id] = true
	}
	rank := make(map[string]int, len(order))
	for i, id := range order {
		if _, exists := rank[id]; !exists {
			rank[id] = i
		}
	}
	out := append([]sidebarLocationEntry(nil), entries...)
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := pinned[out[i].ID], pinned[out[j].ID]
		if pi != pj {
			return pi
		}
		ri, oki := rank[out[i].ID]
		rj, okj := rank[out[j].ID]
		if oki != okj {
			return oki
		}
		if oki && ri != rj {
			return ri < rj
		}
		return false
	})
	return out
}

func (a *App) isSidebarLocationPinned(id string) bool {
	if id == "" {
		return false
	}
	_, pinned := a.sidebarLocationPrefs()
	for _, item := range pinned {
		if item == id {
			return true
		}
	}
	return false
}

func (a *App) persistSidebarLocationPrefs(order, pinned []string) {
	if a.eng == nil {
		return
	}
	a.eng.SetSidebarLocations(order, pinned)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) sidebarOrderedLocationIDs() []string {
	entries := a.orderedSidebarLocationEntries(a.sidebarLocationEntries())
	ids := make([]string, len(entries))
	for i, entry := range entries {
		ids[i] = entry.ID
	}
	return ids
}

func (a *App) setSidebarLocationPinned(id string, pinned bool) {
	if id == "" || a.eng == nil {
		return
	}
	_, pinnedSlice := a.sidebarLocationPrefs()
	pinnedSet := make(map[string]bool, len(pinnedSlice)+1)
	for _, item := range pinnedSlice {
		pinnedSet[item] = true
	}
	if pinned {
		pinnedSet[id] = true
	} else {
		delete(pinnedSet, id)
	}
	ids := a.sidebarOrderedLocationIDs()
	has := false
	for _, item := range ids {
		if item == id {
			has = true
			break
		}
	}
	if !has {
		return
	}
	without := make([]string, 0, len(ids))
	for _, item := range ids {
		if item != id {
			without = append(without, item)
		}
	}
	var newOrder []string
	if pinned {
		newOrder = append([]string{id}, without...)
	} else {
		insertAt := 0
		for i, item := range without {
			if pinnedSet[item] {
				insertAt = i + 1
			}
		}
		newOrder = make([]string, 0, len(without)+1)
		newOrder = append(newOrder, without[:insertAt]...)
		newOrder = append(newOrder, id)
		newOrder = append(newOrder, without[insertAt:]...)
	}
	newPinned := make([]string, 0, len(pinnedSet))
	for _, item := range newOrder {
		if pinnedSet[item] {
			newPinned = append(newPinned, item)
		}
	}
	a.persistSidebarLocationPrefs(newOrder, newPinned)
}

func (a *App) reorderSidebarLocation(srcID, targetID string, after bool) {
	if srcID == "" || targetID == "" || srcID == targetID || a.eng == nil {
		return
	}
	ids := a.sidebarOrderedLocationIDs()
	srcIdx, targetIdx := -1, -1
	for i, id := range ids {
		if id == srcID {
			srcIdx = i
		}
		if id == targetID {
			targetIdx = i
		}
	}
	if srcIdx < 0 || targetIdx < 0 {
		return
	}
	_, pinnedSlice := a.sidebarLocationPrefs()
	pinnedSet := make(map[string]bool, len(pinnedSlice)+1)
	for _, id := range pinnedSlice {
		pinnedSet[id] = true
	}
	without := make([]string, 0, len(ids)-1)
	for _, id := range ids {
		if id != srcID {
			without = append(without, id)
		}
	}
	targetPos := -1
	for i, id := range without {
		if id == targetID {
			targetPos = i
			break
		}
	}
	if targetPos < 0 {
		return
	}
	insertAt := targetPos
	if after {
		insertAt++
	}
	pinnedRemaining := 0
	for _, id := range without {
		if pinnedSet[id] {
			pinnedRemaining++
		}
	}
	if pinnedSet[srcID] {
		if insertAt >= pinnedRemaining {
			delete(pinnedSet, srcID)
		}
	} else if insertAt < pinnedRemaining {
		pinnedSet[srcID] = true
	}
	newOrder := make([]string, 0, len(ids))
	newOrder = append(newOrder, without[:insertAt]...)
	newOrder = append(newOrder, srcID)
	newOrder = append(newOrder, without[insertAt:]...)
	newPinned := make([]string, 0, len(pinnedSet))
	for _, id := range newOrder {
		if pinnedSet[id] {
			newPinned = append(newPinned, id)
		}
	}
	a.persistSidebarLocationPrefs(newOrder, newPinned)
}

func (a *App) removeSidebarLocationID(id string) {
	if id == "" || a.eng == nil {
		return
	}
	order, pinned := a.sidebarLocationPrefs()
	filter := func(in []string) ([]string, bool) {
		out := make([]string, 0, len(in))
		changed := false
		for _, item := range in {
			if item == id {
				changed = true
				continue
			}
			out = append(out, item)
		}
		return out, changed
	}
	newOrder, changedOrder := filter(order)
	newPinned, changedPinned := filter(pinned)
	if !changedOrder && !changedPinned {
		return
	}
	a.persistSidebarLocationPrefs(newOrder, newPinned)
}

func (a *App) viewSidebarLocationEntry(c *ui.Context, t *Tab, entry sidebarLocationEntry) {
	switch entry.Kind {
	case sidebarLocationICloud:
		a.viewSidebarICloudRow(c, t)
	case sidebarLocationVolume:
		icon := theme.IconHardDrive
		switch entry.Volume.Kind {
		case macVolumeOptical:
			icon = theme.IconDisc
		case macVolumeNetwork:
			icon = theme.IconNetworkDrive
		}
		a.viewSidebarVolumeRow(c, t, entry.Volume, icon)
	case sidebarLocationPlatform:
		icon, iconColor := a.locationIconAndColor(entry.Location.Kind)
		a.viewSidebarLocationDirRow(c, t, entry.Location, icon, iconColor, a.locationDisplayLabel(entry.Location))
	case sidebarLocationAppResource:
		a.viewSidebarAppResourceRow(c, t)
	case sidebarLocationTrash:
		if td := a.trashDir(); td != "" {
			a.viewSidebarTrashRow(c, t, td)
		}
	case sidebarLocationInAppTrash:
		icon, iconColor := a.locationIconAndColor(entry.Location.Kind)
		a.viewSidebarInAppTrashRow(c, t, icon, iconColor, a.locationDisplayLabel(entry.Location))
	case sidebarLocationExternalTrash:
		icon, iconColor := a.locationIconAndColor(entry.Location.Kind)
		a.viewSidebarExternalTrashRow(c, entry.Location, icon, iconColor, a.locationDisplayLabel(entry.Location))
	case sidebarLocationRemote:
		a.viewSidebarRemoteHostRow(c, t, entry.Host)
	case sidebarLocationSpace:
		a.viewSidebarSpaceRow(c, t)
	}
}

func (a *App) appendSidebarPinnedMarker(c *ui.Context, row ui.Element, locationID string) {
	if !a.isSidebarLocationPinned(locationID) {
		return
	}
	p := a.palette
	tip := a.t("sidebar.location_pinned_tip")
	row.Children(func() {
		marker := ui.Box(c).Size(14, 14).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
			Role(ui.RoleText).Label(tip)
		a.glassTooltip(c, marker, tip)
		marker.Children(func() {
			ui.Icon(c, theme.IconPin).Size(11, 11).TextColor(p.TextMuted)
		})
	})
}

func (a *App) appendSidebarLocationPinMenuItem(m *ui.Menu, locationID string) {
	if m == nil || locationID == "" {
		return
	}
	if a.isSidebarLocationPinned(locationID) {
		if m.Item(a.t("sidebar.unpin_location")).Chosen() {
			a.setSidebarLocationPinned(locationID, false)
		}
		return
	}
	if m.Item(a.t("sidebar.pin_location")).Chosen() {
		a.setSidebarLocationPinned(locationID, true)
	}
}

func (a *App) attachSidebarLocationReorder(row ui.Element, targetID string) {
	if targetID == "" {
		return
	}
	p := a.palette
	if src, over := ui.DragOver[SidebarDragPayload](row); over && src.LocationID != "" && src.LocationID != targetID {
		row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
	}
	if src, ok := ui.Drop[SidebarDragPayload](row); ok && src.LocationID != "" && src.LocationID != targetID {
		after := false
		if _, py, ok := row.PointerPosition(); ok {
			if lb := row.LayoutBounds(); lb.H > 0 {
				after = py > lb.H/2
			}
		}
		a.reorderSidebarLocation(src.LocationID, targetID, after)
	}
}

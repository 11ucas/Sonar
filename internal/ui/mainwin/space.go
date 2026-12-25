package mainwin

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const spaceCategoryID = "space"

type spaceListRow struct {
	IsHeader bool
	GroupIdx int
	Count    int
	EntryIdx int
	Time     time.Time
}

func (t *Tab) spaceView() bool {
	return t != nil && t.CategoryID == spaceCategoryID
}

func spaceEntryKey(hostID provider.HostID, path string) string {
	return string(hostID) + "\x00" + path
}

// IsSpaceWindow reports whether this window was created as the dedicated
// Sonar Space window.
func (a *App) IsSpaceWindow() bool { return a != nil && a.spaceWindow }

// SetOpenSpaceWindowHandler configures the process-level opener for the shared
// Sonar Space window.
func (a *App) SetOpenSpaceWindowHandler(fn func()) {
	a.openSpaceWindowFn = fn
}

// SetSpaceAlreadyStagedHandler configures an optional callback invoked when a
// user tries to stage items that are already present in Sonar Space.
func (a *App) SetSpaceAlreadyStagedHandler(fn func()) {
	a.spaceAlreadyStagedFn = fn
}

func (a *App) notifySpaceAlreadyStaged() {
	if a != nil && a.spaceAlreadyStagedFn != nil {
		go a.spaceAlreadyStagedFn()
	}
}

// SpaceNotchEnabled reports whether the macOS notch drag-to-stage animation is enabled.
func (a *App) SpaceNotchEnabled() bool {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return true
	}
	return a.eng.Config.SpaceNotchEnabled
}

// SetSpaceNotchEnabled updates the macOS notch drag-to-stage animation preference,
// persists it, and notifies peer windows / the process-wide HUD controller.
func (a *App) SetSpaceNotchEnabled(enabled bool) {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.eng.Config.SpaceNotchEnabled == enabled {
		return
	}
	a.eng.Config.SpaceNotchEnabled = enabled
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

// SonarDragFormatString returns the MIME format used by cross-window and remote
// Sonar file drags so external drop targets such as the macOS notch HUD can
// accept them without importing mainwin.
func SonarDragFormatString() string {
	return string(sonarDragFormat)
}

// DecodeSonarDragRefs decodes raw sonarDragFormat bytes into staging-space refs.
func DecodeSonarDragRefs(raw []byte) ([]spacepkg.Ref, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var payload DragPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.HostID == "" || len(payload.Paths) == 0 {
		return nil, false
	}
	refs := make([]spacepkg.Ref, 0, len(payload.Paths))
	for _, p := range payload.Paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		refs = append(refs, spacepkg.Ref{
			HostID: payload.HostID,
			Path:   p,
			Name:   spaceBaseName(p),
			IsDir:  payload.IsDir,
		})
	}
	if len(refs) == 0 {
		return nil, false
	}
	return refs, true
}

// ShowSpaceView focuses an existing Space window and switches it back to the
// Sonar Space tab.
func (a *App) ShowSpaceView() {
	run := func() {
		t := a.curTab()
		if t == nil {
			return
		}
		if !t.spaceView() {
			a.loadSpaceInternal(t)
		} else {
			a.loadSpaceItems(t, false)
		}
		a.updateWindowTitle()
		a.syncPreviewForTab(t)
	}
	if a.win != nil {
		a.win.Update(run)
		a.win.Show()
		a.win.Focus()
		return
	}
	run()
}

func (a *App) requestOpenSpaceWindow() {
	a.markWindowInteracted()
	if a.openSpaceWindowFn != nil {
		a.openSpaceWindowFn()
		return
	}
	if t := a.curTab(); t != nil {
		a.loadSpaceInternal(t)
		a.updateWindowTitle()
	}
}

// prepareSpaceTab resets tab state to the Sonar Space virtual view without
// loading items, mirroring prepareRecentTab for WindowTarget startup.
func (a *App) prepareSpaceTab(t *Tab) {
	if t == nil {
		return
	}
	a.clearWorkspaceContext(t)
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	t.resetDirLoading()
	t.resetCategoryLoading()
	t.clearBrowsingResults()
	t.resetTreeState()
	t.HostID = provider.LocalHostID
	if t.Dir == "" {
		t.Dir = a.homeDir
	}
	t.CategoryID = spaceCategoryID
	t.CategoryLbl = a.t("sidebar.space")
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.clearAppResourceState()
	t.SpaceItems = nil
	t.SpaceGroups = nil
	t.SpaceRows = nil
	t.spaceEntryToRow = nil
	t.SpaceStatuses = nil
	t.spaceItemByEntry = nil
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.ErrMsg = ""
	t.DirAccess = nil
	a.clearDirTraits(t)
}

func (a *App) loadSpaceInternal(t *Tab) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	a.prepareSpaceTab(t)
	a.applyAutoViewMode(t)
	a.syncActiveDirWatches()
	a.loadSpaceItems(t, true)
}

func (a *App) loadSpaceItems(t *Tab, resetScroll bool) {
	if t == nil || !t.spaceView() {
		return
	}
	var prevKey string
	if !resetScroll {
		if ent, ok := a.selectedEntry(t); ok {
			prevKey = spaceEntryKey(ent.HostID, ent.Path)
		}
	}
	var (
		items []spacepkg.Item
		err   error
	)
	if a.eng != nil && a.eng.Space != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		items, err = a.eng.Space.List(ctx)
		cancel()
	}
	t.CategoryLoading = false
	t.CategoryLoadingMore = false
	t.CategoryHasMore = false
	t.spaceLastLoad = time.Now()
	if err != nil {
		t.ErrMsg = err.Error()
		items = nil
	} else {
		t.ErrMsg = ""
	}
	t.SpaceItems = items
	t.SpaceStatuses = a.spaceStatusesForItems(items)
	a.applySpaceFilterAndGroups(t, resetScroll)
	if !resetScroll && prevKey != "" {
		for i, ent := range t.Filtered {
			if spaceEntryKey(ent.HostID, ent.Path) == prevKey {
				t.SelectedIdx = i
				break
			}
		}
	}
	a.pruneSelectionSet(t)
	if t == a.curTab() {
		a.syncPreviewForTab(t)
	}
}

func (a *App) spaceStatusesForItems(items []spacepkg.Item) map[string]string {
	out := map[string]string{}
	if a.eng == nil || a.eng.Registry == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, it := range items {
		prov, ok := a.eng.Registry.Get(it.HostID)
		if !ok {
			out[it.ID] = "offline"
			continue
		}
		if it.HostID != provider.LocalHostID && !prov.Online() {
			out[it.ID] = "offline"
			continue
		}
		if it.HostID == provider.LocalHostID || it.Kind == spacepkg.KindManaged {
			if _, err := prov.Stat(ctx, it.Path); err != nil {
				out[it.ID] = "missing"
			}
		}
	}
	return out
}

func filterSpaceItems(items []spacepkg.Item, query string, hostName func(provider.HostID) string) []spacepkg.Item {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	tokens := strings.Fields(q)
	if len(tokens) == 0 {
		return items
	}
	out := make([]spacepkg.Item, 0, len(items))
	for _, it := range items {
		hay := strings.ToLower(it.Name + " " + it.Path + " " + string(it.HostID) + " " + hostName(it.HostID))
		matched := true
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) spaceHostName(hostID provider.HostID) string {
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok && p.DisplayName() != "" {
			return p.DisplayName()
		}
	}
	if hostID == provider.LocalHostID {
		return a.t("device.this_machine")
	}
	return string(hostID)
}

func (a *App) applySpaceFilterAndGroups(t *Tab, resetScroll bool) {
	if t == nil || !t.spaceView() {
		return
	}
	allItems := t.SpaceItems
	byEntry := make(map[string]spacepkg.Item, len(allItems))
	for _, it := range allItems {
		byEntry[spaceEntryKey(it.HostID, it.Path)] = it
	}
	t.spaceItemByEntry = byEntry
	filteredItems := filterSpaceItems(allItems, t.FilterText, a.spaceHostName)
	groups := spacepkg.GroupBursts(filteredItems, spacepkg.BurstGap)
	t.SpaceGroups = groups

	var flat []provider.Entry
	rows := make([]spaceListRow, 0, len(filteredItems)+len(groups))
	entryToRow := make(map[int]int, len(filteredItems))
	entryIdx := 0
	for gi, g := range groups {
		rows = append(rows, spaceListRow{IsHeader: true, GroupIdx: gi, Count: len(g.Items)})
		for _, it := range g.Items {
			flat = append(flat, it.Entry())
			entryToRow[entryIdx] = len(rows)
			rows = append(rows, spaceListRow{GroupIdx: gi, EntryIdx: entryIdx, Time: it.AddedAt})
			entryIdx++
		}
	}
	t.Entries = append([]provider.Entry(nil), flat...)
	t.Filtered = flat
	t.SpaceRows = rows
	t.spaceEntryToRow = entryToRow
	t.CategoryTotal = len(flat)
	if resetScroll {
		t.deselectAll()
		t.ListState = ui.ListState{}
		t.GridState = gridViewState{}
		t.gridScroll = ui.ScrollState{}
	} else if t.SelectedIdx >= len(t.Filtered) {
		if len(t.Filtered) == 0 {
			t.SelectedIdx = -1
			t.AnchorIdx = -1
		} else {
			t.SelectedIdx = len(t.Filtered) - 1
		}
	}
}

func (a *App) spaceListRowForEntry(t *Tab, entryIdx int) int {
	if t == nil || !t.spaceView() {
		return entryIdx
	}
	if idx, ok := t.spaceEntryToRow[entryIdx]; ok {
		return idx
	}
	return entryIdx
}

func (a *App) refreshSpaceTabsAfterChange(ev spacepkg.Event) {
	for _, tab := range a.allTabs() {
		if tab != nil && tab.spaceView() {
			a.loadSpaceItems(tab, false)
		}
	}
	if t := a.curTab(); t != nil && t.spaceView() {
		a.syncPreviewForTab(t)
	}
}

func (a *App) refreshSpaceTabsNow() {
	for _, tab := range a.allTabs() {
		if tab != nil && tab.spaceView() {
			a.loadSpaceItems(tab, false)
		}
	}
}

func (a *App) refreshVisibleSpaceTabsOnFocus() {
	for _, tab := range a.visibleDirTabs() {
		if tab != nil && tab.spaceView() {
			a.loadSpaceItems(tab, false)
		}
	}
}

// viewSidebarSpaceRow renders the always-available Sonar Space entry at the
// bottom of the Locations section.
func (a *App) viewSidebarSpaceRow(c *ui.Context, t *Tab) {
	p := a.palette
	locationID := sidebarSpaceLocationID
	label := a.t("sidebar.space")
	active := t != nil && t.spaceView()
	row := a.sidebarRow(c.Key("sidebar:space"), theme.IconSpace, p.TechBlue, label, 0, false, active, ui.Color{}).
		Drag(SidebarDragPayload{Kind: SidebarDragLocation, LocationID: locationID})
	a.attachSidebarLocationReorder(row, locationID)
	a.appendSidebarPinnedMarker(c, row, locationID)
	if payload, over := ui.DragOver[DragPayload](row); over && !payload.CopyOnly {
		row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok && !payload.CopyOnly {
		a.addSpaceFromDragPayload(payload)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("space.open")).Chosen() {
			a.requestOpenSpaceWindow()
		}
		m.Separator()
		a.appendSidebarLocationPinMenuItem(m, locationID)
	}, a.contextMenuOptions())
	if row.Clicked() {
		a.requestOpenSpaceWindow()
	}
}

func (a *App) addSpaceFromDragPayload(payload DragPayload) {
	if payload.HostID == "" || len(payload.Paths) == 0 {
		return
	}
	refs := make([]spacepkg.Ref, 0, len(payload.Paths))
	for _, p := range payload.Paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		name := spaceBaseName(p)
		isDir := payload.IsDir
		if a.eng != nil && a.eng.Registry != nil {
			if prov, ok := a.eng.Registry.Get(payload.HostID); ok {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				if ent, err := prov.Stat(ctx, p); err == nil {
					isDir = ent.IsDir
					if ent.Name != "" {
						name = ent.Name
					}
				}
				cancel()
			}
		}
		refs = append(refs, spacepkg.Ref{HostID: payload.HostID, Path: p, Name: name, IsDir: isDir})
	}
	a.addSpaceRefs(refs)
}

func spaceBaseName(p string) string {
	p = strings.TrimRight(p, "/\\")
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		if p[i+1:] != "" {
			return p[i+1:]
		}
	}
	return p
}

func (a *App) addSpaceEntries(ents []provider.Entry) {
	refs := make([]spacepkg.Ref, 0, len(ents))
	for _, e := range ents {
		name := e.Name
		if name == "" {
			name = spaceBaseName(e.Path)
		}
		refs = append(refs, spacepkg.Ref{HostID: e.HostID, Path: e.Path, Name: name, IsDir: e.IsDir})
	}
	a.addSpaceRefs(refs)
}

func (a *App) addSpaceRefs(refs []spacepkg.Ref) {
	if a.eng == nil || a.eng.Space == nil || len(refs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	res, err := a.eng.Space.AddRefs(ctx, refs)
	cancel()
	if err != nil {
		a.statusNote = a.tf("space.add_failed", err.Error())
		return
	}
	if len(res.Added) == 0 {
		a.statusNote = a.t("space.already_staged")
		a.notifySpaceAlreadyStaged()
	} else if len(res.Added) == 1 {
		a.statusNote = a.tf("space.added_one", res.Added[0].Name)
	} else {
		a.statusNote = a.tf("space.added_many", len(res.Added))
	}
	a.refreshSpaceTabsNow()
}

func (a *App) spaceRefPresence(ents []provider.Entry) (allIn bool, present map[string]bool) {
	present = map[string]bool{}
	if a.eng == nil || a.eng.Space == nil || len(ents) == 0 {
		return false, present
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	items, err := a.eng.Space.List(ctx)
	cancel()
	if err != nil {
		return false, present
	}
	for _, it := range items {
		if it.Kind == spacepkg.KindRef {
			present[spaceEntryKey(it.HostID, it.Path)] = true
		}
	}
	allIn = true
	for _, e := range ents {
		if !present[spaceEntryKey(e.HostID, e.Path)] {
			allIn = false
		}
	}
	return allIn, present
}

func (a *App) toggleSpaceForEntries(ents []provider.Entry) {
	if len(ents) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	allIn, present := a.spaceRefPresence(ents)
	if allIn {
		a.removeSpaceForEntries(ents)
		return
	}
	// Group by host and add only entries not already staged.
	byHost := map[provider.HostID][]spacepkg.Ref{}
	order := []provider.HostID{}
	for _, e := range ents {
		if present[spaceEntryKey(e.HostID, e.Path)] {
			continue
		}
		if _, seen := byHost[e.HostID]; !seen {
			order = append(order, e.HostID)
		}
		name := e.Name
		if name == "" {
			name = spaceBaseName(e.Path)
		}
		byHost[e.HostID] = append(byHost[e.HostID], spacepkg.Ref{HostID: e.HostID, Path: e.Path, Name: name, IsDir: e.IsDir})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	added := 0
	skipped := 0
	for _, host := range order {
		res, err := a.eng.Space.AddRefs(ctx, byHost[host])
		if err != nil {
			a.statusNote = a.tf("space.add_failed", err.Error())
			return
		}
		added += len(res.Added)
		skipped += res.Skipped
	}
	if added == 0 {
		a.statusNote = a.t("space.already_staged")
		a.notifySpaceAlreadyStaged()
	} else if added == 1 {
		a.statusNote = a.t("space.added_many_one")
	} else {
		a.statusNote = a.tf("space.added_many", added)
	}
	_ = skipped
	a.refreshSpaceTabsNow()
}

func (a *App) removeSpaceForEntries(ents []provider.Entry) {
	if len(ents) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	byHost := map[provider.HostID][]string{}
	for _, e := range ents {
		byHost[e.HostID] = append(byHost[e.HostID], e.Path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	removed := 0
	for host, paths := range byHost {
		items, err := a.eng.Space.RemoveRefsByHostPaths(ctx, host, paths)
		if err != nil {
			a.statusNote = a.tf("space.remove_failed", err.Error())
			return
		}
		removed += len(items)
	}
	if removed == 0 {
		a.statusNote = a.t("space.not_staged")
	} else if removed == 1 {
		a.statusNote = a.t("space.removed_one")
	} else {
		a.statusNote = a.tf("space.removed_many", removed)
	}
	a.refreshSpaceTabsNow()
}

func (a *App) spaceItemsForEntries(t *Tab, ents []provider.Entry) []spacepkg.Item {
	if t != nil && t.spaceView() && t.spaceItemByEntry != nil {
		out := make([]spacepkg.Item, 0, len(ents))
		for _, e := range ents {
			if it, ok := t.spaceItemByEntry[spaceEntryKey(e.HostID, e.Path)]; ok {
				out = append(out, it)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	out := make([]spacepkg.Item, 0, len(ents))
	for _, e := range ents {
		out = append(out, spacepkg.Item{
			HostID: e.HostID, Path: e.Path, Name: e.Name, IsDir: e.IsDir,
			Kind: spacepkg.KindRef, AddedAt: time.Now(), ExpiresAt: time.Now().Add(spacepkg.DefaultRetention),
		})
	}
	return out
}

func (a *App) selectedSpaceItems(t *Tab) []spacepkg.Item {
	ents := a.selectedEntries(t)
	return a.spaceItemsForEntries(t, ents)
}

func (a *App) ensureClipboard() *FileClipboard {
	if a.clipboard == nil {
		if a.eng != nil && a.eng.Clipboard != nil {
			a.clipboard = a.eng.Clipboard
		} else {
			a.clipboard = &FileClipboard{}
		}
	}
	return a.clipboard
}

func (a *App) clipboardEmpty() bool {
	if bridge := a.systemClipboardBridge(); bridge != nil {
		bridge.Refresh()
	}
	if a.clipboard != nil && !a.clipboard.Empty() {
		return false
	}
	if a.eng != nil && a.eng.Clipboard != nil && !a.eng.Clipboard.Empty() {
		return false
	}
	if bridge := a.systemClipboardBridge(); bridge != nil && len(bridge.System().Paths) > 0 {
		return false
	}
	return true
}

func (a *App) copySpaceItemsToClipboard(items []spacepkg.Item, cut bool) {
	if len(items) == 0 {
		return
	}
	a.markWindowInteracted()
	clItems := make([]fileops.ClipboardItem, 0, len(items))
	for _, it := range items {
		clItems = append(clItems, fileops.ClipboardItem{
			HostID: it.HostID, Path: it.Path, Name: it.Name, IsDir: it.IsDir, SpaceID: it.ID,
		})
	}
	cb := a.ensureClipboard()
	a.setClipboardEntries(cb, clItems, cut)
	if cut {
		if len(items) == 1 {
			a.statusNote = a.tf("note.cut_one", items[0].Name)
		} else {
			a.statusNote = a.tf("note.cut_many", len(items))
		}
	} else {
		if len(items) == 1 {
			a.statusNote = a.tf("note.copied_one", items[0].Name)
		} else {
			a.statusNote = a.tf("note.copied_many", len(items))
		}
	}
}

func (a *App) openSpaceItems(t *Tab, items []spacepkg.Item) {
	if len(items) == 0 {
		return
	}
	a.markWindowInteracted()
	for _, it := range items {
		ent := it.Entry()
		if ent.IsDir {
			if a.openWindowFn != nil {
				a.openWindowFn(NewDirectoryWindowTarget(ent.HostID, ent.Path))
				continue
			}
		}
		a.openEntry(t, ent)
	}
}

func (a *App) removeSpaceItems(items []spacepkg.Item) {
	if len(items) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	var managed *spacepkg.Item
	for i := range items {
		if items[i].Kind == spacepkg.KindManaged {
			managed = &items[i]
			break
		}
	}
	if managed != nil {
		itemsCopy := append([]spacepkg.Item(nil), items...)
		a.confirmThen(&confirmRequest{
			title:       a.t("space.remove_archive_title"),
			message:     a.tf("space.remove_archive_message", managed.Name),
			action:      a.t("space.remove_archive_action"),
			cancel:      a.t("dialog.cancel"),
			destructive: true,
		}, func(ok bool) {
			if ok {
				a.removeSpaceItemsNow(itemsCopy)
			}
		})
		return
	}
	a.removeSpaceItemsNow(items)
}

func (a *App) removeSpaceItemsNow(items []spacepkg.Item) {
	if len(items) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	removed, err := a.eng.Space.Remove(ctx, ids)
	cancel()
	if err != nil {
		a.statusNote = a.tf("space.remove_failed", err.Error())
		return
	}
	if len(removed) == 1 {
		a.statusNote = a.tf("space.removed_item", removed[0].Name)
	} else {
		a.statusNote = a.tf("space.removed_many", len(removed))
	}
	a.refreshSpaceTabsNow()
}

func (a *App) archiveSpaceItems(items []spacepkg.Item, format fileops.ArchiveFormat) {
	if len(items) == 0 || a.eng == nil || a.eng.SpaceArchive == nil {
		return
	}
	a.markWindowInteracted()
	if len(items) == 1 {
		a.statusNote = a.tf("space.archiving_one", items[0].Name)
	} else {
		a.statusNote = a.tf("space.archiving_many", len(items))
	}
	itemsCopy := append([]spacepkg.Item(nil), items...)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		it, err := a.eng.SpaceArchive.Archive(ctx, itemsCopy, format, spacepkg.ArchiveOptions{})
		a.runOnUI(func() {
			if err != nil {
				a.statusNote = a.tf("space.archive_failed", err.Error())
			} else {
				a.statusNote = a.tf("space.archived", it.Name)
			}
			a.refreshSpaceTabsNow()
		})
	}()
}

func (a *App) runOnUI(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *App) launchSpaceBatch(action spacepkg.BatchAction, items []spacepkg.Item, destHost provider.HostID, destDir string) {
	if len(items) == 0 || a.eng == nil || a.eng.SpaceOps == nil {
		return
	}
	a.markWindowInteracted()
	itemsCopy := append([]spacepkg.Item(nil), items...)
	if action == spacepkg.ActionDelete {
		a.launchSpaceBatchWithPolicies(action, itemsCopy, destHost, destDir, nil)
		return
	}
	go func() {
		reqs := make([]localConflictRequest, 0, len(itemsCopy))
		for _, it := range itemsCopy {
			name := it.Name
			if name == "" {
				name = filepath.Base(it.Path)
			}
			reqs = append(reqs, localConflictRequest{
				Src:      it.Path,
				Dst:      joinPathForHost(destHost, destDir, name),
				Name:     name,
				SrcIsDir: it.IsDir,
			})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		ready, conflicts, used := a.planLocalConflicts(ctx, destHost, destDir, reqs)
		cancel()
		a.runOnUI(func() {
			a.openLocalConflictPlan(destHost, destDir, "space", ready, conflicts, used, func(pairs []fileops.MovePair, skipped int) {
				if len(pairs) == 0 {
					if skipped > 0 {
						a.statusNote = a.tf("note.move_skipped_only", skipped)
					}
					return
				}
				policies := policiesFromResolved(itemsCopy, pairs, destHost, destDir)
				a.launchSpaceBatchWithPolicies(action, itemsCopy, destHost, destDir, policies)
			})
		})
	}()
}

func (a *App) launchSpaceBatchWithPolicies(action spacepkg.BatchAction, itemsCopy []spacepkg.Item, destHost provider.HostID, destDir string, policies map[string]transfer.ConflictPolicy) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		var (
			res spacepkg.BatchResult
			err error
		)
		switch action {
		case spacepkg.ActionMove:
			res, err = a.eng.SpaceOps.MoveItemsWithPolicies(ctx, itemsCopy, destHost, destDir, transfer.ConflictRename, policies)
		case spacepkg.ActionDelete:
			res, err = a.eng.SpaceOps.DeleteItems(ctx, itemsCopy, false)
		default:
			res, err = a.eng.SpaceOps.CopyItemsWithPolicies(ctx, itemsCopy, destHost, destDir, transfer.ConflictRename, policies)
		}
		a.runOnUI(func() {
			if err != nil {
				a.statusNote = a.tf("space.operation_failed", err.Error())
				return
			}
			done := res.CompletedCount()
			failed := res.FailedCount()
			skipped := len(res.Items) - done - failed
			if failed == 0 && skipped == 0 {
				switch action {
				case spacepkg.ActionMove:
					a.statusNote = a.tf("space.moved_many", done)
				case spacepkg.ActionDelete:
					a.statusNote = a.tf("space.deleted_many", done)
				default:
					a.statusNote = a.tf("space.sent_many", done)
				}
			} else {
				a.statusNote = a.tf("space.partial_result", done, failed+skipped)
				resCopy := res
				a.spaceResult = &resCopy
				a.spaceResultOpen = true
				switch action {
				case spacepkg.ActionMove:
					a.spaceResultTitle = a.t("space.move_result_title")
				case spacepkg.ActionDelete:
					a.spaceResultTitle = a.t("space.delete_result_title")
				default:
					a.spaceResultTitle = a.t("space.send_result_title")
				}
			}
			a.refreshSpaceTabsNow()
		})
	}()
}

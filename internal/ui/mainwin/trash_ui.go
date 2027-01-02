package mainwin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const trashHistoryEntry = "\x00trash"

func (t *Tab) trashView() bool {
	return t != nil && t.TrashView
}

func (a *App) trashRecordStore() trash.RecordStore {
	if a != nil && a.eng != nil && a.eng.Store != nil {
		return a.eng.Store
	}
	return nil
}

func (a *App) trashService() *trash.Service {
	if a == nil {
		return nil
	}
	if a.trashSvcFn != nil {
		return a.trashSvcFn()
	}
	records := a.trashRecordStore()
	switch a.effectivePlatform() {
	case "darwin":
		return trash.NewService(&trash.MacBackend{TrashDir: a.trashDir()}, records)
	case "linux":
		return trash.NewService(trash.NewFreeDesktopBackendForHome(a.homeDir), records)
	case "windows":
		if runtime.GOOS == "windows" {
			return trash.NewLocalService(records)
		}
		return trash.NewService(&trash.WindowsBackend{}, records)
	default:
		return trash.NewService(&trash.WindowsBackend{}, records)
	}
}

func (a *App) trashPlatformLabel() string {
	if a.effectivePlatform() == "windows" {
		return a.t("location.recycle_bin")
	}
	return a.t("sidebar.trash")
}

func (a *App) emptyTrashConfirmTitle() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.empty_confirm_title")
	}
	return a.t("trash.empty_confirm_title")
}

func (a *App) emptyTrashConfirmDesc() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.empty_confirm_desc")
	}
	return a.t("trash.empty_confirm_desc")
}

func (a *App) emptyTrashConfirmBtn() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.empty_confirm_btn")
	}
	return a.t("trash.empty_confirm_btn")
}

func (a *App) emptyTrashButtonLabel() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.empty_confirm_btn")
	}
	return a.t("sidebar.empty_trash_btn")
}

func (a *App) emptyTrashMenuLabel() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.empty_confirm_btn") + "..."
	}
	return a.t("menu.empty_trash")
}

func (a *App) deleteConfirmTitle() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.delete_confirm_title")
	}
	return a.t("trash.delete_confirm_title")
}

func (a *App) deleteConfirmDescSingle() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.delete_confirm_desc")
	}
	return a.t("trash.delete_confirm_desc")
}

func (a *App) deleteConfirmDescMulti() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.delete_confirm_desc_n")
	}
	return a.t("trash.delete_confirm_desc_n")
}

func (a *App) deleteConfirmBtn() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.delete_confirm_btn")
	}
	return a.t("trash.delete_confirm_btn")
}

func (a *App) trashHintLabel() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.banner_hint")
	}
	return a.t("trash.banner_hint")
}

func (a *App) trashEmptyLabel() string {
	if a.effectivePlatform() == "windows" {
		return a.t("recyclebin.banner_empty")
	}
	return a.t("trash.banner_empty")
}

func (a *App) trashHasItems() bool {
	switch a.effectivePlatform() {
	case "windows":
		if svc := a.trashService(); svc != nil {
			if items, err := svc.List(context.Background()); err == nil && len(items) > 0 {
				return true
			}
		}
		return false
	case "linux":
		td := a.trashDir()
		if detectTrashHasItems(td) {
			return true
		}
		if td != "" {
			if entries, err := os.ReadDir(filepath.Join(filepath.Dir(td), "info")); err == nil && len(entries) > 0 {
				return true
			}
		}
		return false
	default:
		return a.macTrashHasItems || detectTrashHasItems(a.trashDir())
	}
}

func (a *App) trashFailureNote(err error) string {
	switch {
	case errors.Is(err, provider.ErrTrashCrossVolume):
		return a.t("note.trash_cross_volume")
	case errors.Is(err, provider.ErrTrashUnavailable):
		return a.t("note.trash_unavailable")
	default:
		return a.tf("note.trash_failed", err.Error())
	}
}

func (a *App) isTrashDirListing(t *Tab) bool {
	return t != nil && t.CategoryID == "" && a.isTrashDir(t.HostID, t.Dir)
}

func (a *App) isTrashEntry(ent provider.Entry) bool {
	if ent.TrashManaged() {
		return true
	}
	return ent.HostID == provider.LocalHostID && a.isInTrash(ent.HostID, ent.Path)
}

// enrichTrashEntries decorates local trash directory entries with persisted
// original-path metadata and deletion timestamps.
func (a *App) enrichTrashEntries(hostID provider.HostID, dir string, entries []provider.Entry) {
	if hostID != provider.LocalHostID || len(entries) == 0 || !a.isTrashDir(hostID, dir) {
		return
	}
	svc := a.trashService()
	if svc == nil {
		return
	}
	items, err := svc.List(context.Background())
	if err != nil {
		return
	}
	byPath := make(map[string]trash.Item, len(items))
	for _, it := range items {
		byPath[filepath.Clean(it.TrashPath)] = it
	}
	for i := range entries {
		it, ok := byPath[filepath.Clean(entries[i].Path)]
		if !ok {
			continue
		}
		modTime := entries[i].ModTime
		entries[i].UpdateExtras(func(ex *provider.EntryExtras) {
			ex.TrashManaged = true
			ex.TrashOriginalPath = it.OriginalPath
			ex.TrashDeletedAt = it.DeletedAt
			ex.TrashRestorable = it.Restorable
			ex.TrashBlockReason = string(it.Reason)
			ex.TrashInfoPath = it.InfoPath
			if ex.TrashDeletedAt.IsZero() {
				ex.TrashDeletedAt = modTime
			}
			ex.AddedTime = ex.TrashDeletedAt
		})
	}
}

func entriesFromTrashItems(items []trash.Item) []provider.Entry {
	entries := make([]provider.Entry, 0, len(items))
	for _, it := range items {
		name := it.Name
		if name == "" {
			name = filepath.Base(it.TrashPath)
		}
		mimeType := "application/octet-stream"
		if it.IsDir {
			mimeType = "inode/directory"
		}
		entries = append(entries, provider.Entry{
			HostID:   provider.LocalHostID,
			Path:     it.TrashPath,
			Name:     name,
			IsDir:    it.IsDir,
			Size:     it.Size,
			ModTime:  it.DeletedAt,
			MimeType: mimeType,
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:         it.DeletedAt,
				TrashManaged:      true,
				TrashOriginalPath: it.OriginalPath,
				TrashDeletedAt:    it.DeletedAt,
				TrashRestorable:   it.Restorable,
				TrashBlockReason:  string(it.Reason),
				TrashInfoPath:     it.InfoPath,
			}),
		})
	}
	return entries
}

func trashItemFromEntry(ent provider.Entry) trash.Item {
	name := ent.Name
	if name == "" {
		name = filepath.Base(ent.Path)
	}
	return trash.Item{
		ID:           ent.Path,
		Name:         name,
		TrashPath:    ent.Path,
		InfoPath:     ent.TrashInfoPath(),
		OriginalPath: ent.TrashOriginalPath(),
		DeletedAt:    ent.TrashDeletedAt(),
		Size:         ent.Size,
		IsDir:        ent.IsDir,
		Restorable:   ent.TrashRestorable(),
		Reason:       trash.RestoreBlockReason(ent.TrashBlockReason()),
	}
}

func (a *App) prepareTrashTab(t *Tab, pushHistory bool) {
	if t == nil {
		return
	}
	a.clearWorkspaceContext(t)
	if pushHistory {
		if cur := tabCurrentHistoryEntry(t); cur != "" && !t.trashView() {
			t.BackStack = append(t.BackStack, cur)
			if len(t.BackStack) > 40 {
				t.BackStack = t.BackStack[1:]
			}
			t.ForwardStack = nil
		}
	}
	a.clearOnboardingState(t)
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	t.resetDirLoading()
	t.resetCategoryLoading()
	t.clearBrowsingResults()
	t.resetTreeState()
	t.HostID = provider.LocalHostID
	t.Dir = ""
	t.CategoryID = ""
	t.CategoryLbl = a.trashPlatformLabel()
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.clearAppResourceState()
	t.TrashView = true
	t.TrashItems = nil
	t.ViewMode = ViewList
	t.ListState = ui.ListState{}
	t.SelectedIdx = -1
	t.AnchorIdx = -1
	t.clearSelection()
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.ErrMsg = ""
	t.DirAccess = nil
	a.clearDirTraits(t)
}

func (a *App) navigateTrashView(t *Tab) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	if t.trashView() {
		a.loadTrashItems(t, true)
		return
	}
	a.prepareTrashTab(t, true)
	a.loadTrashItems(t, true)
	a.syncActiveDirWatches()
	a.syncPreviewForTab(t)
	a.updateWindowTitle()
}

func (a *App) loadTrashInternal(t *Tab) {
	if t == nil {
		return
	}
	a.prepareTrashTab(t, false)
	a.loadTrashItems(t, true)
	a.syncActiveDirWatches()
	a.syncPreviewForTab(t)
	a.updateWindowTitle()
}

func (a *App) loadTrashItems(t *Tab, resetScroll bool) {
	if t == nil || !t.trashView() {
		return
	}
	var prevSelected map[string]bool
	if !resetScroll && len(t.SelectedSet) > 0 {
		prevSelected = make(map[string]bool, len(t.SelectedSet))
		for p, v := range t.SelectedSet {
			if v {
				prevSelected[p] = true
			}
		}
	}
	svc := a.trashService()
	if svc == nil {
		t.ErrMsg = a.t("note.host_unavailable")
		return
	}
	items, err := svc.List(context.Background())
	if err != nil {
		t.ErrMsg = err.Error()
		t.TrashItems = nil
		t.Entries = nil
		t.Filtered = nil
		return
	}
	t.ErrMsg = ""
	t.TrashItems = items
	a.applyTrashFilterAndSort(t)
	if resetScroll {
		t.clearSelection()
		t.SelectedIdx = -1
		t.AnchorIdx = -1
	} else if len(prevSelected) > 0 {
		kept := make(map[string]bool)
		for _, ent := range t.Filtered {
			if prevSelected[ent.Path] {
				kept[ent.Path] = true
			}
		}
		if len(kept) > 0 {
			t.SelectedSet = kept
		} else {
			t.clearSelection()
		}
	}
}

func (a *App) applyTrashFilterAndSort(t *Tab) {
	if t == nil || !t.trashView() {
		return
	}
	all := entriesFromTrashItems(t.TrashItems)
	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	out := make([]provider.Entry, 0, len(all))
	for _, ent := range all {
		if q != "" && !strings.Contains(strings.ToLower(ent.Name), q) && !strings.Contains(strings.ToLower(ent.TrashOriginalPath()), q) {
			continue
		}
		out = append(out, ent)
	}
	// Trash items are always shown newest-deleted first, then by name.
	sortTrashEntries(out)
	t.Entries = all
	t.Filtered = out
}

func sortTrashEntries(entries []provider.Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if !entries[i].TrashDeletedAt().Equal(entries[j].TrashDeletedAt()) {
			return entries[i].TrashDeletedAt().After(entries[j].TrashDeletedAt())
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
}

func (a *App) setTrashFeedback(msg string) {
	a.statusNote = msg
	a.trashNotice = msg
}

func (a *App) trashRestoreErrorText(err error) string {
	switch {
	case errors.Is(err, trash.ErrNoOriginalPath):
		return a.t("trash.origin_unknown")
	case errors.Is(err, trash.ErrMissingData):
		return a.t("trash.error_missing_data")
	case errors.Is(err, trash.ErrOriginalUnavailable):
		return a.t("trash.error_origin_unavailable")
	default:
		if err == nil {
			return ""
		}
		return err.Error()
	}
}

func (a *App) restoreTrashEntries(t *Tab, ents []provider.Entry) {
	if len(ents) == 0 {
		return
	}
	items := make([]trash.Item, 0, len(ents))
	for _, ent := range ents {
		items = append(items, trashItemFromEntry(ent))
	}
	a.restoreTrashItems(t, items)
}

func (a *App) restoreAllTrash(t *Tab) {
	svc := a.trashService()
	if svc == nil {
		return
	}
	items, err := svc.List(context.Background())
	if err != nil {
		a.setTrashFeedback(a.tf("note.trash_restore_failed", err.Error()))
		return
	}
	if len(items) == 0 {
		return
	}
	a.restoreTrashItems(t, items)
}

func (a *App) restoreTrashItems(t *Tab, items []trash.Item) {
	if len(items) == 0 {
		return
	}
	a.markWindowInteracted()
	svc := a.trashService()
	if svc == nil {
		a.setTrashFeedback(a.tf("note.trash_restore_failed", a.t("note.host_unavailable")))
		return
	}
	results := svc.RestoreItems(context.Background(), items)
	okCount, failCount := 0, 0
	var firstErr error
	var successes []trash.RestoreResult
	for _, r := range results {
		if r.Err != nil {
			failCount++
			if firstErr == nil {
				firstErr = r.Err
			}
			continue
		}
		okCount++
		successes = append(successes, r)
	}
	if okCount > 0 {
		if t != nil {
			t.clearSelection()
		}
		a.pushTrashRestoreUndo(successes)
	}
	var msg string
	switch {
	case okCount > 0 && failCount == 0:
		if okCount == 1 {
			r := successes[0]
			name := r.Item.Name
			if name == "" {
				name = filepath.Base(r.DestPath)
			}
			if r.Renamed {
				msg = a.tf("note.trash_restored_renamed", name, r.DestPath)
			} else {
				msg = a.tf("note.trash_restored_one", name, r.DestPath)
			}
		} else {
			msg = a.tf("note.trash_restored_many", okCount)
		}
	case okCount > 0:
		msg = a.tf("note.trash_restore_partial", okCount, failCount, a.trashRestoreErrorText(firstErr))
	case len(results) == 1:
		name := results[0].Item.Name
		if name == "" {
			name = filepath.Base(results[0].Item.TrashPath)
		}
		if errors.Is(firstErr, trash.ErrNoOriginalPath) {
			msg = a.tf("note.trash_restore_unknown_origin", name)
		} else {
			msg = a.tf("note.trash_restore_failed", a.trashRestoreErrorText(firstErr))
		}
	default:
		msg = a.tf("note.trash_restore_failed_n", failCount, a.trashRestoreErrorText(firstErr))
	}
	a.setTrashFeedback(msg)
	if okCount > 0 {
		a.macTrashHasItems = detectTrashHasItems(a.trashDir())
		a.reloadVisibleTabs()
		a.refreshMultiColumnDirs(t)
	}
}

func (a *App) pushTrashRestoreUndo(results []trash.RestoreResult) {
	if a == nil || a.eng == nil || a.eng.FileOps == nil || len(results) == 0 {
		return
	}
	targets := make([]trash.RestoreResult, 0, len(results))
	for _, r := range results {
		if r.Err == nil && r.DestPath != "" {
			targets = append(targets, r)
		}
	}
	if len(targets) == 0 {
		return
	}
	label := "Put Back " + targets[0].Item.Name
	if len(targets) > 1 {
		label = fmt.Sprintf("Put Back %d items", len(targets))
	}
	svc := a.trashService()
	a.eng.FileOps.PushUndoAction(provider.LocalHostID, label, func(ctx context.Context) error {
		p, ok := a.eng.Registry.Get(provider.LocalHostID)
		if !ok {
			return errors.New("local provider unavailable")
		}
		var firstErr error
		for _, r := range targets {
			trashedPath, err := p.MoveToTrash(ctx, r.DestPath)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			if svc != nil && trashedPath != "" {
				svc.RecordTrashed(ctx, r.DestPath, trashedPath)
			}
		}
		return firstErr
	})
}

func (a *App) deleteTrashRecords(paths []string) {
	if a == nil || a.eng == nil || a.eng.Store == nil || len(paths) == 0 {
		return
	}
	_ = a.eng.Store.DeleteTrashRecords(context.Background(), paths)
}

func (a *App) clearTrashRecords() {
	if a == nil || a.eng == nil || a.eng.Store == nil {
		return
	}
	_ = a.eng.Store.ClearTrashRecords(context.Background())
}

func (a *App) buildTrashViewEntryMenu(m *ui.Menu, t *Tab, ent provider.Entry, selEnts []provider.Entry) {
	selCount := len(selEnts)
	multi := selCount > 1
	putLbl := a.t("menu.put_back")
	if multi {
		putLbl = a.tf("menu.put_back_n", selCount)
	}
	if m.Item(putLbl).Chosen() {
		a.restoreTrashEntries(t, selEnts)
	}
	m.Separator()
	delLbl := a.t("menu.delete_permanently")
	if multi {
		delLbl = a.tf("menu.delete_permanently_n", selCount)
	}
	if m.Item(delLbl).Danger().Chosen() {
		a.requestDeleteImmediately(t, selEnts)
	}
}

func (a *App) buildTrashViewDirMenu(m *ui.Menu, t *Tab) {
	hasItems := len(t.TrashItems) > 0
	if m.Item(a.t("trash.restore_all_btn")).Disabled(!hasItems).Chosen() {
		a.restoreAllTrash(t)
	}
	m.Separator()
	if m.Item(a.emptyTrashMenuLabel()).Danger().Disabled(!hasItems).Chosen() {
		a.requestEmptyTrash()
	}
}

func (a *App) viewSidebarInAppTrashRow(c *ui.Context, t *Tab, icon *ui.SVG, iconColor ui.Color, label string) {
	p := a.palette
	locationID := sidebarInAppTrashLocationID
	active := t != nil && t.trashView()
	row := a.sidebarRow(c.Key("sidebar:loc:trash-inapp"), icon, iconColor, label, 0, false, active, ui.Color{}).
		Drag(SidebarDragPayload{Kind: SidebarDragLocation, LocationID: locationID})
	a.attachSidebarLocationReorder(row, locationID)
	a.appendSidebarPinnedMarker(c, row, locationID)
	if payload, over := ui.DragOver[DragPayload](row); over && !payload.CopyOnly && payload.HostID == provider.LocalHostID && len(payload.Paths) > 0 {
		row.Border(1, p.AccentDanger).Background(p.BgHover)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok && !payload.CopyOnly && payload.HostID == provider.LocalHostID {
		a.trashDroppedPaths(t, payload.Paths)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.emptyTrashMenuLabel()).Danger().Disabled(!a.trashHasItems()).Chosen() {
			a.requestEmptyTrash()
		}
		m.Separator()
		a.appendSidebarLocationPinMenuItem(m, locationID)
	}, a.contextMenuOptions())
	if row.Clicked() {
		a.navigateTrashView(t)
	}
}

func (a *App) viewTrashListResults(c *ui.Context, t *Tab, _ *dirPaneDragState, topOffset float32) {
	p := a.palette
	if len(t.Filtered) == 0 {
		emptyBox := ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, theme.IconTrash).Size(28, 28).TextColor(p.TextMuted)
				hint := a.trashEmptyLabel()
				if strings.TrimSpace(t.FilterText) != "" {
					hint = a.t("trash.banner_empty")
				}
				ui.Text(c, hint).FontSize(13).TextColor(p.TextSecondary)
				if a.trashNotice != "" {
					ui.Text(c, a.trashNotice).FontSize(11.5).TextColor(p.TextMuted).TextAlign(ui.Center)
				}
			})
		})
		emptyBox.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		return
	}

	listCol := ui.Column(c.Key("trash:list-content")).Grow(1).FillWidth()
	listCol.Children(func() {
		header := a.stickyFileListHeader(c, "folder:column-header", topOffset)
		cols := fileListColumnsForWidth(a.fileListInnerWidth(header), fileListLeadingWidth(false), false, true)
		header.Children(func() {
			ui.Text(c, a.t("pane.col_name")).FontSize(11.5).TextColor(p.TextMuted).Grow(1).Shrink(1).MinWidth(0)
			if cols.Size {
				ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
			if cols.Time {
				ui.Text(c, a.t("pane.col_deleted")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})

		items := t.Filtered
		t.ListState.EndReached = nil
		var itemRects []marqueeItemRect
		var anyItemInteracted bool
		listEl := ui.List(c.Key("trash:list"), &t.ListState, len(items), func(i int) {
			ent := items[i]
			selected := t.isPathSelected(ent.Path, i)
			multiActive := len(t.SelectedSet) > 1
			row := ui.Row(c.Key("trash:row:" + ent.Path)).FillWidth().Height(44).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if hovered {
				row.Background(p.BgHover)
			}
			var pendingAction func()
			row.Children(func() {
				if multiActive {
					chk := ui.Box(c).Size(14, 14).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					if selected {
						chk.Background(p.TextPrimary).Children(func() {
							ui.Text(c, "✓").FontSize(9.5).FontWeight(700).TextColor(p.BgCanvas)
						})
					} else {
						chk.Border(1, p.BorderDefault)
					}
				}
				a.viewEntryRowIcon(c, ent)
				nameCol := a.entryNameColor(ent)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(nameCol).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						a.viewEntryInlineTag(c, t, ent)
					})
					subtitle := a.t("trash.origin_unknown")
					if origin := ent.TrashOriginalPath(); strings.TrimSpace(origin) != "" {
						subtitle = a.tf("trash.origin_prefix", origin)
					}
					ui.Text(c, subtitle).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if cols.Size {
					sizeTxt := "--"
					if size, ok := a.entryDisplaySize(ent); ok {
						sizeTxt = formatSize(size)
					}
					ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
				if cols.Time {
					ui.Text(c, a.tr.CalendarTime(ent.TrashDeletedAt(), time.Now())).FontSize(12).TextColor(p.TextMuted).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
			})
			if a.handleEntryClick(c, row, t, i, ent, menuOpen, nil, &pendingAction) {
				anyItemInteracted = true
			}
			if pendingAction != nil {
				pendingAction()
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		listEl.ClipInset(topOffset+fileListHeaderHeight, 0, 0, 0, 0)
		listEl.TrackScroll(&t.listScroll)
		if listEl.Pressed() {
			a.focusPaneForTab(t)
		}
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		a.updateMarqueeSelection(c, t, listEl, &t.listScroll, itemRects, anyItemInteracted)
	})
}

func (a *App) viewTrashFooterBar(c *ui.Context, t *Tab, hasItems bool, hint string, key string) {
	p := a.palette
	label := hint
	if a.trashNotice != "" {
		label = a.trashNotice
	}
	if key == "" {
		key = "trash-footer"
	}
	ui.Row(c.Key(key)).FillWidth().Padding(8, filePaneEdgeInset, 10, 0).AlignItems(ui.Center).Gap(8).
		Children(func() {
			ui.Icon(c, theme.IconTrash).Size(14, 14).TextColor(p.TextMuted)
			ui.Text(c, label).FontSize(12).TextColor(p.TextSecondary).Grow(1).SingleLine().TruncateMiddle()

			restoreBtn := ui.Row(c.Key(key + "-restore-all")).Height(26).PaddingX(10).Gap(5).
				AlignItems(ui.Center).Justify(ui.Center).Radius(6)
			if hasItems {
				restoreBtn.Cursor(ui.CursorPointer).Background(p.BgHover).Border(1, p.BorderDefault)
				if restoreBtn.Hovered() {
					restoreBtn.Background(p.BgActive)
				}
				restoreBtn.Children(func() {
					ui.Text(c, a.t("trash.restore_all_btn")).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
				if restoreBtn.Clicked() {
					a.restoreAllTrash(t)
				}
			} else {
				restoreBtn.Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					ui.Text(c, a.t("trash.restore_all_btn")).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
				})
			}

			emptyBtn := ui.Row(c.Key(key + "-empty")).Height(26).PaddingX(10).Gap(5).
				AlignItems(ui.Center).Justify(ui.Center).Radius(6)
			if hasItems {
				emptyBtn.Cursor(ui.CursorPointer).Background(p.BgHover).Border(1, p.BorderDefault)
				if emptyBtn.Hovered() {
					emptyBtn.Background(p.BgActive)
				}
				emptyBtn.Children(func() {
					ui.Text(c, a.emptyTrashButtonLabel()).FontSize(11.5).FontWeight(500).TextColor(p.AccentDanger).SingleLine()
				})
				if emptyBtn.Clicked() {
					a.macTrashHasItems = true
					a.requestEmptyTrash()
				}
			} else {
				emptyBtn.Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					ui.Text(c, a.emptyTrashButtonLabel()).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
				})
			}
		})
}

func (a *App) viewTrashViewFooter(c *ui.Context, t *Tab) {
	hasItems := len(t.Filtered) > 0 || len(t.TrashItems) > 0
	hint := a.trashHintLabel()
	if !hasItems {
		hint = a.trashEmptyLabel()
	}
	a.viewTrashFooterBar(c, t, hasItems, hint, "trash-footer")
}

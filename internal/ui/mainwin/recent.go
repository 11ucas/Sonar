package mainwin

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	recentCategoryID    = "recent"
	recentHistoryPrefix = "\x00recent:"
	recentFocusMinGap   = 500 * time.Millisecond
)

type recentListRow struct {
	IsHeader  bool
	Section   recent.SectionKind
	Count     int
	EntryIdx  int
	EventTime time.Time
}

func (t *Tab) recentView() bool {
	return t != nil && t.CategoryID == recentCategoryID
}

func encodeRecentHistory(tab recent.TabKind) string {
	return recentHistoryPrefix + tab.String()
}

func decodeRecentHistory(raw string) (recent.TabKind, bool) {
	if !strings.HasPrefix(raw, recentHistoryPrefix) {
		return recent.TabOpened, false
	}
	switch strings.TrimPrefix(raw, recentHistoryPrefix) {
	case "added":
		return recent.TabAdded, true
	case "modified":
		return recent.TabModified, true
	default:
		return recent.TabOpened, true
	}
}

const dirHistoryPrefix = "\x00dir:"

func encodeDirHistory(hostID provider.HostID, dir string) string {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	return dirHistoryPrefix + string(hostID) + "\x00" + dir
}

func decodeDirHistory(raw string) (provider.HostID, string, bool) {
	if !strings.HasPrefix(raw, dirHistoryPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, dirHistoryPrefix)
	idx := strings.IndexByte(rest, 0)
	if idx <= 0 {
		return "", "", false
	}
	return provider.HostID(rest[:idx]), rest[idx+1:], true
}

func tabCurrentHistoryEntry(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.Onboarding {
		return onboardingHistoryEntry
	}
	if t.trashView() {
		return trashHistoryEntry
	}
	if t.recentView() {
		return encodeRecentHistory(t.RecentTab)
	}
	if t.appResourceView() {
		return appResourceHistoryEntry
	}
	if t.workspaceView() {
		return encodeWorkspaceHistory(t.WorkspaceID)
	}
	if t.CategoryID == "" && t.Dir != "" {
		return encodeDirHistory(t.HostID, t.Dir)
	}
	return ""
}

func (a *App) recentNow() time.Time {
	if a != nil && a.recentNowFn != nil {
		return a.recentNowFn()
	}
	return time.Now()
}

func (a *App) recentSectionTitle(kind recent.SectionKind) string {
	switch kind {
	case recent.SectionJustNow:
		return a.t("recent.section_just_now")
	case recent.SectionToday:
		return a.t("recent.section_today")
	case recent.SectionThisWeek:
		return a.t("recent.section_this_week")
	default:
		return ""
	}
}

func (a *App) recentTimeColumnTitle(kind recent.TabKind) string {
	switch kind {
	case recent.TabAdded:
		return a.t("pane.col_added")
	case recent.TabModified:
		return a.t("pane.col_modified")
	default:
		return a.t("recent.col_opened")
	}
}

func (a *App) recordExplicitFileOpen(ent provider.Entry) {
	if a == nil || a.eng == nil || a.eng.Recent == nil {
		return
	}
	if ent.HostID != provider.LocalHostID || ent.IsDir || ent.Path == "" {
		return
	}
	if a.isLocalMacApp(ent) {
		return
	}
	a.eng.Recent.RecordOpenAsync(ent.HostID, ent.Path)
	if runtime.GOOS == "windows" {
		recordSystemRecentDocument(ent.Path)
	}
}

func (a *App) navigateRecent(t *Tab, subTab recent.TabKind, pushHistory bool) {
	if a.settingsOpen {
		a.CloseSettingsModal()
	}
	if t == nil {
		return
	}
	a.markWindowInteracted()
	if pushHistory {
		if cur := tabCurrentHistoryEntry(t); cur != "" && !t.recentView() {
			t.BackStack = append(t.BackStack, cur)
			if len(t.BackStack) > 40 {
				t.BackStack = t.BackStack[1:]
			}
			t.ForwardStack = nil
		}
	}
	a.loadRecentInternal(t, subTab)
	a.updateWindowTitle()
}

// prepareRecentTab resets tab state to the Recent virtual view without starting
// its asynchronous data load. Initial window seeding and navigation share it.
func (a *App) prepareRecentTab(t *Tab, subTab recent.TabKind) {
	if t == nil {
		return
	}
	a.clearOnboardingState(t)
	a.clearWorkspaceContext(t)
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	t.resetDirLoading()
	t.resetCategoryLoading()
	t.clearBrowsingResults()
	t.resetTreeState()
	t.HostID = provider.LocalHostID
	t.CategoryID = recentCategoryID
	t.CategoryLbl = a.t("sidebar.recent")
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.RecentTab = subTab
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.clearAppResourceState()
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.ErrMsg = ""
	t.DirAccess = nil
	a.clearDirTraits(t)
}

func (a *App) loadRecentInternal(t *Tab, subTab recent.TabKind) {
	if t == nil {
		return
	}
	a.prepareRecentTab(t, subTab)
	a.applyAutoViewMode(t)
	a.syncActiveDirWatches()
	a.loadRecentItems(t, true)
}

func (a *App) setRecentSubTab(t *Tab, subTab recent.TabKind) {
	if t == nil || !t.recentView() {
		return
	}
	if t.RecentTab == subTab && !t.CategoryLoading {
		return
	}
	a.markWindowInteracted()
	t.RecentTab = subTab
	// Keep t.FilterText intact when switching between sub-tabs in the same tab.
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.clearBrowsingResults()
	t.ErrMsg = ""
	a.loadRecentItems(t, true)
}

func (a *App) refreshVisibleRecentTabsOnFocus() {
	now := a.recentNow()
	for _, t := range a.visibleDirTabs() {
		if t == nil || !t.recentView() || t.CategoryLoading {
			continue
		}
		if !t.recentLastLoad.IsZero() && now.Sub(t.recentLastLoad) < recentFocusMinGap {
			continue
		}
		a.loadRecentItems(t, false)
	}
}

func (a *App) loadRecentItems(t *Tab, resetScroll bool) {
	a.loadRecentItemsMode(t, resetScroll, false)
}

func (a *App) loadRecentItemsFresh(t *Tab, resetScroll bool) {
	a.loadRecentItemsMode(t, resetScroll, true)
}

func (a *App) loadRecentItemsMode(t *Tab, resetScroll bool, fresh bool) {
	if t == nil || !t.recentView() {
		return
	}
	var prevPath string
	if !resetScroll {
		if ent, ok := a.selectedEntry(t); ok {
			prevPath = ent.Path
		}
	}

	t.resetCategoryLoading()
	t.CategoryLoading = true
	t.CategoryHasMore = false
	t.ErrMsg = ""
	a.delaySkeleton(&t.categorySkeleton, nil)

	gen := t.CategoryGen
	subTab := t.RecentTab

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.categoryCancel = cancel

	collectFn := func() ([]recent.Item, error) {
		if a.eng == nil || a.eng.Recent == nil {
			return nil, nil
		}
		if fresh {
			return a.eng.Recent.CollectFresh(ctx, subTab, recent.DefaultLimit)
		}
		return a.eng.Recent.Collect(ctx, subTab, recent.DefaultLimit)
	}

	applyResult := func(items []recent.Item, err error) {
		defer cancel()
		if t.CategoryGen != gen || !t.recentView() || t.RecentTab != subTab {
			return
		}
		t.categoryCancel = nil
		t.categorySkeleton.reset()
		t.CategoryLoading = false
		t.CategoryLoadingMore = false
		t.CategoryHasMore = false
		t.recentLastLoad = a.recentNow()

		if err != nil {
			if ctx.Err() == context.Canceled {
				return
			}
			t.ErrMsg = err.Error()
			t.RecentItems = nil
			t.RecentSections = nil
			t.RecentListRows = nil
			t.recentEntryToRow = nil
			t.Entries = nil
			t.Filtered = nil
			return
		}

		t.RecentItems = items
		a.applyRecentFilterAndSections(t, resetScroll)
		if !resetScroll && prevPath != "" {
			a.selectPathInTab(t, prevPath)
		}
		a.pruneSelectionSet(t)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
	}

	if a.recentLoadAsyncFn != nil {
		a.recentLoadAsyncFn(func() {
			items, err := collectFn()
			applyResult(items, err)
		})
		return
	}

	if a.win != nil {
		go func() {
			items, err := collectFn()
			if a.win != nil {
				a.win.Update(func() {
					applyResult(items, err)
				})
			} else {
				cancel()
			}
		}()
		return
	}

	items, err := collectFn()
	applyResult(items, err)
}

func (a *App) applyRecentFilterAndSections(t *Tab, resetScroll bool) {
	if t == nil || !t.recentView() {
		return
	}
	now := a.recentNow()
	allSections := recent.GroupItems(t.RecentItems, now)
	allEntries := make([]provider.Entry, 0, len(t.RecentItems))
	for _, sec := range allSections {
		for _, it := range sec.Items {
			allEntries = append(allEntries, it.Entry)
		}
	}
	t.Entries = allEntries

	filteredItems := recent.FilterItems(t.RecentItems, t.FilterText)
	sections := recent.GroupItems(filteredItems, now)
	t.RecentSections = sections

	flat := make([]provider.Entry, 0, len(filteredItems))
	rows := make([]recentListRow, 0, len(filteredItems)+len(sections))
	entryToRow := make(map[int]int, len(filteredItems))

	for _, sec := range sections {
		rows = append(rows, recentListRow{
			IsHeader: true,
			Section:  sec.Kind,
			Count:    len(sec.Items),
			EntryIdx: -1,
		})
		for _, it := range sec.Items {
			entryIdx := len(flat)
			flat = append(flat, it.Entry)
			entryToRow[entryIdx] = len(rows)
			rows = append(rows, recentListRow{
				IsHeader:  false,
				Section:   sec.Kind,
				EntryIdx:  entryIdx,
				EventTime: it.EventTime,
			})
		}
	}

	t.Filtered = flat
	t.RecentListRows = rows
	t.recentEntryToRow = entryToRow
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

func (a *App) recentListRowForEntry(t *Tab, entryIdx int) int {
	if t == nil {
		return entryIdx
	}
	if t.appResourceView() {
		if rowIdx, ok := t.appResourceEntryToRow[entryIdx]; ok {
			return rowIdx
		}
		return entryIdx
	}
	if !t.recentView() {
		return entryIdx
	}
	if rowIdx, ok := t.recentEntryToRow[entryIdx]; ok {
		return rowIdx
	}
	return entryIdx
}

func (a *App) openRecentInNewTab(paneID uint64, subTab recent.TabKind) *Tab {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	a.markWindowInteracted()
	nt := a.newWorkspaceTab(provider.LocalHostID, a.homeDir)
	nt.ViewMode = a.preferredViewMode
	if cur := pane.activeTab(); cur != nil {
		nt.AutoPreview = cur.AutoPreview
	}
	a.loadRecentInternal(nt, subTab)
	pane.Tabs = append(pane.Tabs, nt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = nt.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = nt.ShowPreview
	a.updateWindowTitle()
	a.syncActiveDirWatches()
	a.syncPreviewForTab(nt)
	a.ensureVisiblePreviewWebViews()
	return nt
}

func (a *App) splitDirWithRecent(targetPaneID uint64, axis SplitAxis) *DirPane {
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	return a.splitDirWithRecentAtZone(targetPaneID, zone)
}

func (a *App) splitDirWithRecentAtZone(targetPaneID uint64, zone PreviewDropZone) *DirPane {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(targetPaneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	nt := a.newWorkspaceTab(provider.LocalHostID, a.homeDir)
	nt.ViewMode = a.preferredViewMode
	if cur := pane.activeTab(); cur != nil {
		nt.AutoPreview = cur.AutoPreview
	}
	a.loadRecentInternal(nt, recent.TabOpened)
	return a.splitDirPaneWithTab(pane.ID, zone, nt)
}

func (a *App) viewSidebarRecentRow(c *ui.Context, t *Tab) {
	p := a.palette
	active := t != nil && t.recentView()
	label := a.t("sidebar.recent")
	row := a.sidebarRow(c.Key("sidebar:recent"), theme.IconClock, p.AccentInfo, label, 0, false, active, ui.Color{}).
		Drag(SidebarDragPayload{
			Kind:   SidebarDragRecent,
			HostID: provider.LocalHostID,
			Name:   label,
		})
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("menu.open_new_tab")).Chosen() {
			a.openRecentInNewTab(a.activeDirPaneID, recent.TabOpened)
		}
		a.appendOpenInNewWindowItem(m, NewRecentWindowTarget(recent.TabOpened))
		canSplit := a.dirPaneCount() < maxDirPanes
		if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
			a.splitDirWithRecent(a.activeDirPaneID, SplitHorizontal)
		}
		if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
			a.splitDirWithRecent(a.activeDirPaneID, SplitVertical)
		}
	}, a.contextMenuOptions())
	if row.Clicked() {
		a.navigateRecent(t, recent.TabOpened, true)
	}
}

type recentTabOption struct {
	kind     recent.TabKind
	labelKey string
	icon     *ui.SVG
	menuIcon func() ui.MenuIcon
}

var (
	recentMenuIconsOnce    sync.Once
	recentMenuOpenedIcon   *mygo.MenuIcon
	recentMenuAddedIcon    *mygo.MenuIcon
	recentMenuModifiedIcon *mygo.MenuIcon
)

func initRecentMenuIcons() {
	recentMenuIconsOnce.Do(func() {
		recentMenuOpenedIcon, _ = mygo.NewMenuIconSVG(theme.IconClock, true)
		recentMenuAddedIcon, _ = mygo.NewMenuIconSVG(theme.IconFilePlus, true)
		recentMenuModifiedIcon, _ = mygo.NewMenuIconSVG(theme.IconEdit, true)
	})
}

func recentMenuIconOpened() ui.MenuIcon {
	initRecentMenuIcons()
	if recentMenuOpenedIcon == nil {
		return nil
	}
	return recentMenuOpenedIcon
}

func recentMenuIconAdded() ui.MenuIcon {
	initRecentMenuIcons()
	if recentMenuAddedIcon == nil {
		return nil
	}
	return recentMenuAddedIcon
}

func recentMenuIconModified() ui.MenuIcon {
	initRecentMenuIcons()
	if recentMenuModifiedIcon == nil {
		return nil
	}
	return recentMenuModifiedIcon
}

var recentTabOptions = []recentTabOption{
	{kind: recent.TabOpened, labelKey: "recent.tab_opened", icon: theme.IconClock, menuIcon: recentMenuIconOpened},
	{kind: recent.TabAdded, labelKey: "recent.tab_added", icon: theme.IconFilePlus, menuIcon: recentMenuIconAdded},
	{kind: recent.TabModified, labelKey: "recent.tab_modified", icon: theme.IconEdit, menuIcon: recentMenuIconModified},
}

func recentTabOptionFor(kind recent.TabKind) recentTabOption {
	for _, opt := range recentTabOptions {
		if opt.kind == kind {
			return opt
		}
	}
	return recentTabOptions[0]
}

func (a *App) buildRecentSubTabMenu(m *ui.Menu, t *Tab) {
	for _, opt := range recentTabOptions {
		item := m.Item(a.t(opt.labelKey)).Icon(opt.menuIcon()).Radio(t.RecentTab == opt.kind)
		if item.Chosen() {
			a.focusPaneForTab(t)
			a.setRecentSubTab(t, opt.kind)
		}
	}
}

func (a *App) viewRecentSubTabCapsule(c *ui.Context, pane *DirPane, t *Tab, hidden bool) {
	p := a.palette
	prefs := c.Preferences()
	opt := recentTabOptionFor(t.RecentTab)
	label := a.t(opt.labelKey)

	btn := ui.Row(c.Key(fmt.Sprintf("recent-subtab-capsule:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).PaddingX(10).Radius(99).
		AlignItems(ui.Center).Gap(5)

	state := topbarControlDefault
	if !hidden {
		btn.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
		a.glassTooltip(c, btn, label)
		if t.RecentMenuOpen {
			state = topbarControlNeutralActive
		} else if btn.Hovered() {
			state = topbarControlHover
		}
	}
	style := topbarControlStyleFor(p, prefs, state)
	fg := btn.AnimateColor("recent-capsule-fg", style.foreground, hoverColorAnim)
	btn = a.styleTopbarGlassSurface(c, btn, style.surface, topbarControlGlassMaterialFor(p, state, !hidden), true)
	btn.Children(func() {
		ui.Icon(c, opt.icon).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
		a.viewAnimatedChevron(c, fmt.Sprintf("recent-subtab-chevron:%d", pane.ID), !hidden && t.RecentMenuOpen, 11, p.TextMuted)
	})
	if !hidden {
		opts := a.featureMenuButtonOptions()
		opts.Open = &t.RecentMenuOpen
		opts.At = ui.AnchorBottomEnd
		opts.Self = ui.AnchorTopEnd
		btn.PopoverMenuButton(func(m *ui.Menu) {
			a.buildRecentSubTabMenu(m, t)
		}, opts)
	}
}

func (a *App) viewRecentSectionHeader(c *ui.Context, key string, kind recent.SectionKind, count int, topPad float32) {
	p := a.palette
	label := fmt.Sprintf("%s · %d", a.recentSectionTitle(kind), count)
	ui.Row(c.Key(key)).FillWidth().Height(28+topPad).Padding(topPad, fileListRowPadX, 2, fileListRowPadX).
		AlignItems(ui.End).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) viewRecentListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, reveal bool) {
	p := a.palette

	listCol := ui.Column(c.Key("folder:list-content")).Grow(1).FillWidth()
	if reveal {
		listCol.Transition(contentRevealTransition)
	}
	listCol.Children(func() {
		// Non-clickable column header with locked descending sort indicator on the active time column.
		header := a.stickyFileListHeader(c, "folder:column-header", topOffset)
		cols := a.recentFileListColumns(header)
		header.Children(func() {
			ui.Text(c, a.t("pane.col_name")).FontSize(11.5).TextColor(p.TextMuted).Grow(1).Shrink(1).MinWidth(0)
			if cols.Size {
				ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
			if cols.Time {
				ui.Text(c, a.recentTimeColumnTitle(t.RecentTab)+" ↓").FontSize(11.5).TextColor(p.TextSecondary).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})

		rows := t.RecentListRows
		t.ListState.EndReached = nil
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false

		listEl := ui.List(c.Key("recent:sectioned-list"), &t.ListState, len(rows), func(rowIdx int) {
			r := rows[rowIdx]
			if r.IsHeader {
				topPad := float32(6)
				if rowIdx == 0 {
					topPad = 2
				}
				a.viewRecentSectionHeader(c, fmt.Sprintf("recent:sec:%d", r.Section), r.Section, r.Count, topPad)
				return
			}
			idx := r.EntryIdx
			if idx < 0 || idx >= len(t.Filtered) {
				return
			}
			ent := t.Filtered[idx]
			selected := t.isPathSelected(ent.Path, idx)
			multiActive := len(t.SelectedSet) > 1

			row := a.attachEntryDrag(
				ui.Row(c.Key("recent:row:"+ent.Path)).FillWidth().Height(44).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, idx,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: idx, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			a.glassTooltip(c, row, a.compactDisplayPath(ent.HostID, ent.Path))
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if hovered {
				row.Background(p.BgHover)
			}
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
				dispName := a.entryDisplayName(ent)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, dispName).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						a.viewEntryInlineTag(c, t, ent)
					})
					if parentDisp := a.compactParentPath(ent.HostID, ent.Path); parentDisp != "" {
						ui.Text(c, parentDisp).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					}
				})
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)
				if cols.Size {
					sizeTxt := "--"
					if size, ok := a.entryDisplaySize(ent); ok {
						sizeTxt = formatSize(size)
					}
					ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
				if cols.Time {
					ui.Text(c, a.tr.CalendarTime(r.EventTime, a.recentNow())).FontSize(12).TextColor(p.TextMuted).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
			})
			if a.handleEntryClick(c, row, t, idx, ent, menuOpen, nil, &pendingAction) {
				anyItemInteracted = true
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight+2, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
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
		if pendingAction != nil {
			pendingAction()
		}
	})
}

func (a *App) viewRecentGridResults(c *ui.Context, t *Tab, _ *dirPaneDragState, topOffset float32, gridHost ui.Element) {
	syncLoad := a.win == nil
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false

	scrollEl := ui.Scroll(c.Key("recent:sectioned-grid")).Grow(1).FillWidth().ScrollbarStyle(fileTreeScrollbarStyle())
	scrollEl.TrackScroll(&t.gridScroll)
	cols, colGap := a.gridColumnMetrics(t, gridHost, scrollEl.Bounds().W-filePaneEdgeInset)
	t.GridState.cols = cols

	scrollEl.Children(func() {
		ui.Column(c).FillWidth().Padding(4+topOffset, filePaneEdgeInset, filePaneBottomInset, 0).Gap(8).Children(func() {
			flatIdx := 0
			for secIdx, sec := range t.RecentSections {
				topPad := float32(8)
				if secIdx == 0 {
					topPad = 0
				}
				a.viewRecentSectionHeader(c, fmt.Sprintf("recent:grid-sec:%d", sec.Kind), sec.Kind, len(sec.Items), topPad)
				secItems := sec.Items
				startIdx := flatIdx
				ui.Grid(c.Key(fmt.Sprintf("recent:grid-group:%d", sec.Kind))).FillWidth().Columns(cols).GapX(colGap).GapY(gridColMinGap).JustifyItems(ui.Start).Children(func() {
					for offset := range secItems {
						idx := startIdx + offset
						if idx >= len(t.Filtered) {
							break
						}
						ent := t.Filtered[idx]
						a.viewGridTile(c, gridTileSpec{
							key:               "recent:grid:" + ent.Path,
							tab:               t,
							idx:               idx,
							ent:               ent,
							selected:          t.isPathSelected(ent.Path, idx),
							multiActive:       multiActive,
							pendingAction:     &pendingAction,
							itemRects:         &itemRects,
							anyItemInteracted: &anyItemInteracted,
							syncLoad:          syncLoad,
							tooltip:           true,
							fixedWidth:        gridItemMinWidth,
						})
					}
				})
				flatIdx += len(secItems)
			}
		})
	})

	if scrollEl.Pressed() {
		a.focusPaneForTab(t)
	}
	scrollEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, scrollEl, &t.gridScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

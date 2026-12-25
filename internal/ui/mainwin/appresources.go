package mainwin

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	appResourceCategoryID   = "appresources:wechat"
	appResourceHistoryEntry = "\x00appresources:wechat"
	appResourceFocusMinGap  = 500 * time.Millisecond
)

type appResourceSection struct {
	Key   string
	Title string
	Start int
	Count int
}

type appResourceListRow struct {
	IsHeader   bool
	SectionIdx int
	EntryIdx   int
}

func (t *Tab) appResourceView() bool {
	return t != nil && t.CategoryID == appResourceCategoryID
}

// readOnlyVirtualView reports virtual views that expose real local files for
// browsing/export only and must block destructive edits.
func (t *Tab) readOnlyVirtualView() bool {
	return t != nil && (t.recentView() || t.appResourceView())
}

func (t *Tab) clearAppResourceState() {
	if t == nil {
		return
	}
	t.AppResourceItems = nil
	t.AppResourceFilter = ""
	t.AppResourceSections = nil
	t.AppResourceListRows = nil
	t.appResourceEntryToRow = nil
	t.appResourceByPath = nil
	t.AppResourcePartial = false
	t.AppResourcePermissionBlocked = false
	t.AppResourceError = ""
	t.AppResourceLastLoad = time.Time{}
}

func (t *Tab) appResourceItem(path string) (appresources.Item, bool) {
	if t == nil || t.appResourceByPath == nil {
		return appresources.Item{}, false
	}
	it, ok := t.appResourceByPath[path]
	return it, ok
}

func (t *Tab) appResourceUnsupported(path string) bool {
	it, ok := t.appResourceItem(path)
	return ok && it.Encrypted
}

func (a *App) appResourceLabel() string {
	return a.t("app_resources.wechat")
}

func (a *App) appResourceCacheDir() string {
	if a == nil || strings.TrimSpace(a.homeDir) == "" {
		return ""
	}
	switch a.effectivePlatform() {
	case "darwin":
		return filepath.Join(a.homeDir, "Library", "Caches", "sonar", "wechat-resources")
	case "windows":
		return filepath.Join(a.homeDir, "AppData", "Local", "sonar", "wechat-resources")
	default:
		return filepath.Join(a.homeDir, ".cache", "sonar", "wechat-resources")
	}
}

func (a *App) appResourceOptions() appresources.Options {
	platform := a.effectivePlatform()
	return appresources.Options{
		Platform: platform,
		HomeDir:  a.homeDir,
		Env:      os.Getenv,
		CacheDir: a.appResourceCacheDir(),
	}
}

func (a *App) detectAppResourceDiscovery() appresources.Discovery {
	if a != nil && a.appResourceDetectFn != nil {
		return a.appResourceDetectFn()
	}
	if a == nil {
		return appresources.Discovery{}
	}
	return appresources.Detect(a.appResourceOptions())
}

func (a *App) appResourceAppEnabled(appID appresources.AppID) bool {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return false
	}
	return a.eng.Config.AppResourcesEnabled[string(appID)]
}

func (a *App) appResourceAnyEnabled() bool {
	return a.appResourceAppEnabled(appresources.AppWeChat)
}

func (a *App) refreshAppResourceDiscovery() {
	if a == nil {
		return
	}
	if !a.appResourceAnyEnabled() {
		a.appResourceDisc = appresources.Discovery{}
		return
	}
	a.appResourceDisc = a.detectAppResourceDiscovery()
}

func (a *App) setAppResourceAppEnabled(appID appresources.AppID, enabled bool) {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.appResourceAppEnabled(appID) == enabled {
		return
	}
	if a.eng.Config.AppResourcesEnabled == nil {
		a.eng.Config.AppResourcesEnabled = map[string]bool{}
	}
	if enabled {
		a.eng.Config.AppResourcesEnabled[string(appID)] = true
	} else {
		delete(a.eng.Config.AppResourcesEnabled, string(appID))
	}
	a.refreshAppResourceDiscovery()
	if enabled {
		a.rescanVisibleAppResourceTabs()
	}
	a.saveConfigAsync()
}

func (a *App) requestSetAppResourceAppEnabled(appID appresources.AppID, enabled bool) {
	if a == nil {
		return
	}
	if !enabled {
		a.setAppResourceAppEnabled(appID, false)
		if a.settingsOpen && a.settingsTab == SettingsTabAppResources {
			a.settingsAppResourceTab = appResourceSettingsTabDisabled
		}
		return
	}
	if a.appResourceAppEnabled(appID) {
		return
	}
	name := a.appResourceAppName(appID)
	a.confirmThen(&confirmRequest{
		title:   a.tf("settings.app_resources_confirm_title", name),
		message: a.tf("settings.app_resources_confirm_message", name),
		action:  a.t("settings.app_resources_confirm_action"),
		cancel:  a.t("dialog.cancel"),
	}, func(confirmed bool) {
		if !confirmed {
			return
		}
		a.setAppResourceAppEnabled(appID, true)
		if a.settingsOpen && a.settingsTab == SettingsTabAppResources {
			a.settingsAppResourceTab = appResourceSettingsTabEnabled
		}
	})
}

func (a *App) appResourcesSupportedPlatform() bool {
	if a == nil {
		return false
	}
	plat := a.effectivePlatform()
	return plat == "darwin" || plat == "windows"
}

func (a *App) appResourcesSectionVisible() bool {
	if !a.appResourcesSupportedPlatform() || !a.appResourceAnyEnabled() {
		return false
	}
	return a.appResourceDisc.Found()
}

func (a *App) anyTabAppResourceView() bool {
	for _, tab := range a.allTabs() {
		if tab != nil && tab.appResourceView() {
			return true
		}
	}
	return false
}

func (a *App) requestAppResourcePermission() {
	a.markWindowInteracted()
	if a.effectivePlatform() == "darwin" {
		a.macPermissionOpen = true
	}
}

func (a *App) refreshVisibleAppResourceTabsAfterPermissionGrant() {
	if a == nil {
		return
	}
	a.refreshAppResourceDiscovery()
	for _, tab := range a.allTabs() {
		if tab == nil || !tab.appResourceView() {
			continue
		}
		if tab.AppResourcePermissionBlocked || tab.AppResourceError != "" || tab.CategoryTotal == 0 {
			a.loadAppResourceItems(tab, false)
		}
	}
}

func (a *App) prepareAppResourceTab(t *Tab) {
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
	t.CategoryID = appResourceCategoryID
	t.CategoryLbl = a.appResourceLabel()
	t.TrashView = false
	t.TrashItems = nil
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.SpaceItems = nil
	t.SpaceGroups = nil
	t.SpaceRows = nil
	t.spaceEntryToRow = nil
	t.SpaceStatuses = nil
	t.spaceItemByEntry = nil
	t.clearAppResourceState()
	t.AppResourceFilter = appresources.FilterAll
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.ErrMsg = ""
	t.DirAccess = nil
	a.clearDirTraits(t)
}

func (a *App) navigateAppResource(t *Tab, pushHistory bool) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	if pushHistory {
		if cur := tabCurrentHistoryEntry(t); cur != "" && !t.appResourceView() {
			t.BackStack = append(t.BackStack, cur)
			if len(t.BackStack) > 40 {
				t.BackStack = t.BackStack[1:]
			}
			t.ForwardStack = nil
		}
	}
	a.loadAppResourceInternal(t)
	a.updateWindowTitle()
}

func (a *App) loadAppResourceInternal(t *Tab) {
	if t == nil {
		return
	}
	a.prepareAppResourceTab(t)
	a.applyAutoViewMode(t)
	a.syncActiveDirWatches()
	a.loadAppResourceItems(t, true)
}

func (a *App) refreshVisibleAppResourceTabsOnFocus() {
	if a == nil {
		return
	}
	now := a.recentNow()
	for _, t := range a.visibleDirTabs() {
		if t == nil || !t.appResourceView() || t.CategoryLoading {
			continue
		}
		if !t.AppResourceLastLoad.IsZero() && now.Sub(t.AppResourceLastLoad) < appResourceFocusMinGap {
			continue
		}
		a.loadAppResourceItems(t, false)
	}
}

func (a *App) rescanVisibleAppResourceTabs() {
	for _, t := range a.allTabs() {
		if t != nil && t.appResourceView() {
			a.loadAppResourceItems(t, false)
		}
	}
}

func (a *App) loadAppResourceItems(t *Tab, resetScroll bool) {
	if t == nil || !t.appResourceView() {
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
	t.AppResourceError = ""
	t.AppResourcePermissionBlocked = false
	a.delaySkeleton(&t.categorySkeleton, nil)

	gen := t.CategoryGen
	disc := a.detectAppResourceDiscovery()
	a.appResourceDisc = disc

	ctx, cancel := context.WithCancel(context.Background())
	t.categoryCancel = cancel

	scanFn := func() appresources.ScanResult {
		if a.appResourceScanFn != nil {
			return a.appResourceScanFn(ctx, disc)
		}
		return appresources.Scan(ctx, a.appResourceOptions(), disc)
	}

	applyResult := func(res appresources.ScanResult) {
		defer cancel()
		if t.CategoryGen != gen || !t.appResourceView() {
			return
		}
		t.categoryCancel = nil
		t.categorySkeleton.reset()
		t.CategoryLoading = false
		t.CategoryLoadingMore = false
		t.CategoryHasMore = false
		t.AppResourceLastLoad = a.recentNow()

		if res.PermissionDenied {
			a.appResourceDisc.PermissionDenied = true
		}
		if res.Fatal {
			t.AppResourceItems = nil
			t.appResourceByPath = nil
			t.Entries = nil
			t.Filtered = nil
			t.AppResourceSections = nil
			t.AppResourceListRows = nil
			t.appResourceEntryToRow = nil
			t.CategoryTotal = 0
			t.AppResourcePartial = false
			if res.PermissionDenied {
				t.AppResourcePermissionBlocked = true
			} else {
				msg := strings.TrimSpace(res.Error)
				if msg == "" {
					msg = a.t("app_resources.load_failed_desc")
				}
				t.AppResourceError = msg
			}
			t.deselectAll()
			return
		}

		t.AppResourceItems = res.Items
		t.AppResourcePartial = res.Partial
		t.appResourceByPath = make(map[string]appresources.Item, len(res.Items))
		for _, it := range res.Items {
			t.appResourceByPath[appResourceEntryPath(it)] = it
		}
		a.applyAppResourceFilterAndSections(t, resetScroll)
		if !resetScroll && prevPath != "" {
			a.selectPathInTab(t, prevPath)
		}
		a.pruneSelectionSet(t)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
	}

	if a.appResourceLoadAsyncFn != nil {
		a.appResourceLoadAsyncFn(func() {
			res := scanFn()
			applyResult(res)
		})
		return
	}
	if a.win != nil {
		go func() {
			res := scanFn()
			if a.win != nil {
				a.win.Update(func() {
					applyResult(res)
				})
			} else {
				cancel()
			}
		}()
		return
	}
	res := scanFn()
	applyResult(res)
}

func appResourceEntryPath(it appresources.Item) string {
	if strings.TrimSpace(it.ContentPath) != "" {
		return it.ContentPath
	}
	return it.Path
}

// appResourceEntryExt converts the dotted-less appresources.Item.Ext into the
// leading-dot form provider.Entry expects so image thumbnails and icons match
// regular files.
func appResourceEntryExt(ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if ext == "" {
		return ""
	}
	return "." + ext
}

func appResourceEntryMime(ext string) string {
	ext = appResourceEntryExt(ext)
	if ext == "" {
		return ""
	}
	return mime.TypeByExtension(ext)
}

func appResourceEntry(it appresources.Item) provider.Entry {
	return provider.Entry{
		HostID:     provider.LocalHostID,
		Path:       appResourceEntryPath(it),
		SourcePath: it.Path,
		Name:       it.Name,
		Ext:        appResourceEntryExt(it.Ext),
		MimeType:   appResourceEntryMime(it.Ext),
		IsDir:      false,
		Size:       it.Size,
		ModTime:    it.ModTime,
	}
}

// entryDisplaySourcePath returns the original source path for entries backed by
// a decoded app-resource cache file.
func entryDisplaySourcePath(ent provider.Entry) string {
	if strings.TrimSpace(ent.SourcePath) != "" {
		return ent.SourcePath
	}
	return ent.Path
}

func normalizeAppResourceFilter(f appresources.Filter) appresources.Filter {
	switch f {
	case appresources.FilterFiles, appresources.FilterImages, appresources.FilterVideos:
		return f
	default:
		return appresources.FilterAll
	}
}

func (a *App) applyAppResourceFilterAndSections(t *Tab, resetScroll bool) {
	if t == nil || !t.appResourceView() {
		return
	}
	filter := normalizeAppResourceFilter(t.AppResourceFilter)
	t.AppResourceFilter = filter

	allEntries := make([]provider.Entry, 0, len(t.AppResourceItems))
	for _, it := range t.AppResourceItems {
		allEntries = append(allEntries, appResourceEntry(it))
	}
	t.Entries = allEntries

	filteredItems := appresources.FilterItems(t.AppResourceItems, filter, t.FilterText)
	flat := make([]provider.Entry, 0, len(filteredItems))
	now := a.recentNow()
	var sections []appResourceSection
	rows := make([]appResourceListRow, 0, len(filteredItems)+4)
	entryToRow := make(map[int]int, len(filteredItems))

	for _, it := range filteredItems {
		dayKey := appResourceDayKey(it.ModTime)
		if len(sections) == 0 || sections[len(sections)-1].Key != dayKey {
			secIdx := len(sections)
			sections = append(sections, appResourceSection{
				Key:   dayKey,
				Title: a.appResourceDateTitle(it.ModTime, now),
			})
			rows = append(rows, appResourceListRow{
				IsHeader:   true,
				SectionIdx: secIdx,
				EntryIdx:   -1,
			})
		}
		sec := &sections[len(sections)-1]
		entryIdx := len(flat)
		flat = append(flat, appResourceEntry(it))
		sec.Count++
		entryToRow[entryIdx] = len(rows)
		rows = append(rows, appResourceListRow{
			IsHeader:   false,
			SectionIdx: len(sections) - 1,
			EntryIdx:   entryIdx,
		})
	}

	t.AppResourceSections = sections
	t.AppResourceListRows = rows
	t.appResourceEntryToRow = entryToRow
	t.Filtered = flat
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

func appResourceDayKey(tm time.Time) string {
	loc := tm.In(time.Local)
	y, m, d := loc.Date()
	return fmt.Sprintf("%04d-%02d-%02d", y, int(m), d)
}

func (a *App) appResourceDateTitle(tm, now time.Time) string {
	loc := time.Local
	t := tm.In(loc)
	n := now.In(loc)
	ty, tmo, td := t.Date()
	ny, nmo, nd := n.Date()
	day := time.Date(ty, tmo, td, 0, 0, 0, 0, loc)
	today := time.Date(ny, nmo, nd, 0, 0, 0, 0, loc)
	if day.Equal(today) {
		return a.t("app_resources.section_today")
	}
	if day.Equal(today.AddDate(0, 0, -1)) {
		return a.t("app_resources.section_yesterday")
	}
	if ty == ny {
		if strings.HasPrefix(a.tr.Lang(), "zh") {
			return fmt.Sprintf("%d月%d日", int(tmo), td)
		}
		return t.Format("Jan 2")
	}
	if strings.HasPrefix(a.tr.Lang(), "zh") {
		return fmt.Sprintf("%d年%d月%d日", ty, int(tmo), td)
	}
	return t.Format("Jan 2, 2006")
}

func (a *App) appResourceTypeLabel(it appresources.Item) string {
	switch it.Kind {
	case appresources.KindImage:
		return a.t("app_resources.type_image")
	case appresources.KindVideo:
		return a.t("app_resources.type_video")
	default:
		ext := strings.ToUpper(strings.TrimPrefix(it.Ext, "."))
		if ext != "" {
			return ext
		}
		return a.t("app_resources.type_file")
	}
}

func (a *App) openAppResourceInNewTab(paneID uint64) *Tab {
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
	a.loadAppResourceInternal(nt)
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

func (a *App) splitDirWithAppResourceAtZone(paneID uint64, zone PreviewDropZone) *DirPane {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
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
	a.loadAppResourceInternal(nt)
	return a.splitDirPaneWithTab(pane.ID, zone, nt)
}

func (a *App) viewSidebarAppResourceRow(c *ui.Context, t *Tab) {
	if !a.appResourcesSectionVisible() {
		return
	}
	p := a.palette
	locationID := sidebarAppResourceLocationID
	label := a.appResourceLabel()
	active := t != nil && t.appResourceView()
	denied := a.appResourceDisc.PermissionDenied

	row := ui.Row(c.Key("sidebar:appres:wechat")).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetText = p.TextPrimary
	} else if row.Hovered() {
		targetBg = p.BgHover
		targetText = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	if denied {
		a.glassTooltip(c, row, a.t("app_resources.permission_hint"))
	}
	row.Children(func() {
		ui.Icon(c, theme.IconChat).Size(15, 15).TextColor(textCol)
		ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if denied {
			ui.Icon(c, theme.IconWarning).Size(12, 12).TextColor(p.TextMuted)
		}
	})
	row.Drag(SidebarDragPayload{Kind: SidebarDragLocation, LocationID: locationID})
	a.attachSidebarLocationReorder(row, locationID)
	a.appendSidebarPinnedMarker(c, row, locationID)
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("menu.open_new_tab")).Chosen() {
			a.openAppResourceInNewTab(a.activeDirPaneID)
		}
		a.appendOpenInNewWindowItem(m, NewAppResourceWindowTarget())
		canSplit := a.dirPaneCount() < maxDirPanes
		if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
			a.splitDirWithAppResourceAtZone(a.activeDirPaneID, DropZoneRight)
		}
		if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
			a.splitDirWithAppResourceAtZone(a.activeDirPaneID, DropZoneBottom)
		}
		m.Separator()
		if m.Item(a.t("app_resources.refresh")).Chosen() {
			a.refreshAppResourceDiscovery()
			a.rescanVisibleAppResourceTabs()
		}
		m.Separator()
		a.appendSidebarLocationPinMenuItem(m, locationID)
	}, a.contextMenuOptions())
	if row.Clicked() {
		if t != nil {
			a.navigateAppResource(t, true)
		}
		if denied && a.effectivePlatform() == "darwin" {
			a.requestAppResourcePermission()
		}
	}
}

func (a *App) appResourceTypeOrder() []appresources.Filter {
	return []appresources.Filter{
		appresources.FilterAll,
		appresources.FilterFiles,
		appresources.FilterImages,
		appresources.FilterVideos,
	}
}

func (a *App) appResourceFilterLabel(f appresources.Filter) string {
	switch f {
	case appresources.FilterFiles:
		return a.t("app_resources.filter_files")
	case appresources.FilterImages:
		return a.t("app_resources.filter_images")
	case appresources.FilterVideos:
		return a.t("app_resources.filter_videos")
	default:
		return a.t("app_resources.filter_all")
	}
}

func (a *App) appResourceFilterKey(f appresources.Filter) string {
	return filepath.Clean(string(f))
}

func (a *App) setAppResourceFilter(t *Tab, f appresources.Filter) {
	if t == nil || !t.appResourceView() {
		return
	}
	f = normalizeAppResourceFilter(f)
	if normalizeAppResourceFilter(t.AppResourceFilter) == f {
		return
	}
	t.AppResourceMenuOpen = false
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	t.AppResourceFilter = f
	a.applyAppResourceFilterAndSections(t, true)
	if t == a.curTab() {
		a.syncPreviewForTab(t)
	}
}

func (a *App) buildAppResourceFilterMenu(m *ui.Menu, t *Tab) {
	if t == nil || !t.appResourceView() {
		return
	}
	cur := normalizeAppResourceFilter(t.AppResourceFilter)
	for _, opt := range a.appResourceTypeOrder() {
		f := opt
		if m.Item(a.appResourceFilterLabel(f)).Radio(cur == f).Chosen() {
			a.setAppResourceFilter(t, f)
		}
	}
}

func (a *App) viewAppResourceFilterCapsule(c *ui.Context, pane *DirPane, t *Tab, hidden bool) {
	if t == nil || pane == nil || !t.appResourceView() {
		return
	}
	p := a.palette
	prefs := c.Preferences()
	cur := normalizeAppResourceFilter(t.AppResourceFilter)
	label := a.appResourceFilterLabel(cur)
	btn := ui.Row(c.Key(fmt.Sprintf("appres-filter-capsule:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).PaddingX(10).Radius(99).
		AlignItems(ui.Center).Gap(5)
	state := topbarControlDefault
	if !hidden {
		btn.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
		a.glassTooltip(c, btn, a.t("app_resources.filter_tip"))
		if t.AppResourceMenuOpen {
			state = topbarControlNeutralActive
		} else if btn.Hovered() {
			state = topbarControlHover
		}
	}
	style := topbarControlStyleFor(p, prefs, state)
	fg := btn.AnimateColor("appres-filter-fg", style.foreground, hoverColorAnim)
	btn = a.styleTopbarGlassSurface(c, btn, style.surface, topbarControlGlassMaterialFor(p, state, !hidden), true)
	btn.Children(func() {
		ui.Icon(c, theme.IconFilter).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
		a.viewAnimatedChevron(c, fmt.Sprintf("appres-filter-chevron:%d", pane.ID), !hidden && t.AppResourceMenuOpen, 11, p.TextMuted)
	})
	if !hidden {
		opts := a.featureMenuButtonOptions()
		opts.Open = &t.AppResourceMenuOpen
		opts.At = ui.AnchorBottomEnd
		opts.Self = ui.AnchorTopEnd
		btn.PopoverMenuButton(func(m *ui.Menu) {
			a.buildAppResourceFilterMenu(m, t)
		}, opts)
	}
}

func (a *App) viewAppResourceSectionHeader(c *ui.Context, key, title string, count int, topPad float32) {
	p := a.palette
	label := fmt.Sprintf("%s · %d", title, count)
	ui.Row(c.Key(key)).FillWidth().Height(28+topPad).Padding(topPad, fileListRowPadX, 2, fileListRowPadX).
		AlignItems(ui.End).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) viewAppResourceTag(c *ui.Context, label, tip string) {
	p := a.palette
	pill := ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgActive).Shrink(0)
	if tip != "" {
		a.glassTooltip(c, pill, tip)
	}
	pill.Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) viewAppResourceUnsupportedTag(c *ui.Context) {
	a.viewAppResourceTag(c, a.t("app_resources.unsupported_preview"), "")
}

func (a *App) viewAppResourceThumbnailOnlyTag(c *ui.Context) {
	a.viewAppResourceTag(c, a.t("app_resources.thumbnail_only"), a.t("app_resources.thumbnail_only_tip"))
}

func (a *App) viewAppResourceListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, reveal bool) {
	p := a.palette
	listCol := ui.Column(c.Key("appres:list-content")).Grow(1).FillWidth()
	if reveal {
		listCol.Transition(contentRevealTransition)
	}
	listCol.Children(func() {
		header := a.stickyFileListHeader(c, "folder:column-header", topOffset)
		cols := a.recentFileListColumns(header)
		header.Children(func() {
			ui.Text(c, a.t("pane.col_name")).FontSize(11.5).TextColor(p.TextMuted).Grow(1).Shrink(1).MinWidth(0)
			if cols.Size {
				ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
			if cols.Time {
				ui.Text(c, a.t("pane.col_modified")+" ↓").FontSize(11.5).TextColor(p.TextSecondary).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})

		rows := t.AppResourceListRows
		t.ListState.EndReached = nil
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false

		listEl := ui.List(c.Key("appres:sectioned-list"), &t.ListState, len(rows), func(rowIdx int) {
			if rowIdx < 0 || rowIdx >= len(rows) {
				return
			}
			r := rows[rowIdx]
			if r.IsHeader {
				topPad := float32(6)
				if rowIdx == 0 {
					topPad = 2
				}
				sec := appResourceSection{}
				if r.SectionIdx >= 0 && r.SectionIdx < len(t.AppResourceSections) {
					sec = t.AppResourceSections[r.SectionIdx]
				}
				a.viewAppResourceSectionHeader(c, fmt.Sprintf("appres:sec:%s", sec.Key), sec.Title, sec.Count, topPad)
				return
			}
			idx := r.EntryIdx
			if idx < 0 || idx >= len(t.Filtered) {
				return
			}
			ent := t.Filtered[idx]
			item, _ := t.appResourceItem(ent.Path)
			selected := t.isPathSelected(ent.Path, idx)
			multiActive := len(t.SelectedSet) > 1

			row := a.attachEntryDrag(
				ui.Row(c.Key("appres:row:"+ent.Path)).FillWidth().Height(44).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, idx,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: idx, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			sourcePath := item.Path
			if sourcePath == "" {
				sourcePath = ent.Path
			}
			a.glassTooltip(c, row, a.compactDisplayPath(ent.HostID, sourcePath))
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if row.Hovered() {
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
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						if item.Encrypted {
							a.viewAppResourceUnsupportedTag(c)
						} else if item.ThumbnailOnly {
							a.viewAppResourceThumbnailOnlyTag(c)
						}
					})
					ui.Text(c, a.appResourceTypeLabel(item)).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if cols.Size {
					sizeTxt := "--"
					if size, ok := a.entryDisplaySize(ent); ok {
						sizeTxt = formatSize(size)
					}
					ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
				if cols.Time {
					ui.Text(c, a.tr.CalendarTime(item.ModTime, a.recentNow())).FontSize(12).TextColor(p.TextMuted).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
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

type appResourceGridRow struct {
	Header     bool
	SectionIdx int
	Start      int
	Count      int
	LoadThumbs bool
}

func (a *App) viewAppResourceGridResults(c *ui.Context, t *Tab, _ *dirPaneDragState, topOffset float32, gridHost ui.Element) {
	syncLoad := a.win == nil
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false

	cols, colGap := a.gridColumnMetrics(t, gridHost, 0)
	if cols < 1 {
		cols = 1
	}
	t.GridState.cols = cols
	viewportH := t.appResourceGridViewportH
	if b := gridHost.Bounds(); b.H > 0 {
		viewportH = b.H
	}
	if viewportH <= 0 {
		viewportH = 700
	}
	scrollY := max(t.gridScroll.Y, 0)
	const thumbOverscan float32 = 120
	visibleFrom := scrollY - thumbOverscan
	visibleTo := scrollY + viewportH + thumbOverscan
	rowY := float32(4 + topOffset)
	rows := make([]appResourceGridRow, 0, len(t.AppResourceSections)+len(t.Filtered)/cols+1)
	for secIdx, sec := range t.AppResourceSections {
		headerH := float32(28)
		if secIdx > 0 {
			headerH += 8
		}
		headerVisible := rowY+headerH >= visibleFrom && rowY <= visibleTo
		rows = append(rows, appResourceGridRow{Header: true, SectionIdx: secIdx, LoadThumbs: headerVisible})
		rowY += headerH + gridColMinGap
		for offset := 0; offset < sec.Count; offset += cols {
			count := min(cols, sec.Count-offset)
			visible := rowY+gridItemHeight >= visibleFrom && rowY <= visibleTo
			rows = append(rows, appResourceGridRow{SectionIdx: secIdx, Start: sec.Start + offset, Count: count, LoadThumbs: visible})
			rowY += gridItemHeight + gridColMinGap
		}
	}

	gridEl := ui.List(c.Key("appres:sectioned-grid"), &t.GridState.ListState, len(rows), func(rowIdx int) {
		if rowIdx < 0 || rowIdx >= len(rows) {
			return
		}
		r := rows[rowIdx]
		if r.Header {
			sec := appResourceSection{}
			if r.SectionIdx >= 0 && r.SectionIdx < len(t.AppResourceSections) {
				sec = t.AppResourceSections[r.SectionIdx]
			}
			topPad := float32(8)
			if r.SectionIdx == 0 {
				topPad = 0
			}
			a.viewAppResourceSectionHeader(c, fmt.Sprintf("appres:grid-sec:%s", sec.Key), sec.Title, sec.Count, topPad)
			return
		}
		ui.Row(c).Gap(colGap).FillWidth().Children(func() {
			for offset := 0; offset < r.Count; offset++ {
				idx := r.Start + offset
				if idx < 0 || idx >= len(t.Filtered) {
					break
				}
				ent := t.Filtered[idx]
				item, _ := t.appResourceItem(ent.Path)
				a.viewGridTile(c, gridTileSpec{
					key:               "appres:grid:" + ent.Path,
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
					unsupported:       item.Encrypted,
					thumbnailOnly:     item.ThumbnailOnly,
					skipThumb:         !r.LoadThumbs,
				})
			}
		})
	}).Grow(1).FillWidth().Gap(gridColMinGap).Padding(4+topOffset, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	if b := gridEl.Bounds(); b.H > 0 {
		t.appResourceGridViewportH = b.H
	}
	gridEl.TrackScroll(&t.gridScroll)
	if gridEl.Pressed() {
		a.focusPaneForTab(t)
	}
	gridEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, gridEl, &t.gridScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) viewAppResourceErrorState(c *ui.Context, t *Tab, permission bool) {
	p := a.palette
	title := a.t("app_resources.load_failed_title")
	desc := t.AppResourceError
	if permission {
		title = a.t("app_resources.permission_title")
		desc = a.t("app_resources.permission_desc")
	}
	if desc == "" {
		desc = a.t("app_resources.load_failed_desc")
	}
	ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Column(c.Key("appres:error-state")).MaxWidth(380).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Box(c).Size(56, 56).Radius(16).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconWarning).Size(26, 26).TextColor(p.TextMuted)
			})
			ui.Text(c, title).FontSize(14).FontWeight(500).TextColor(p.TextSecondary).TextAlign(ui.Center)
			ui.Text(c, desc).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if permission && a.effectivePlatform() == "darwin" {
					grant := a.glassActionButton(c, "appres:grant", a.t("app_resources.permission_grant"), glassControlAccent)
					if grant.Clicked() {
						a.requestAppResourcePermission()
					}
				}
				retry := a.glassActionButton(c, "appres:retry", a.t("app_resources.retry"), glassControlNeutral)
				if retry.Clicked() {
					a.loadAppResourceItems(t, false)
				}
			})
		})
	})
}

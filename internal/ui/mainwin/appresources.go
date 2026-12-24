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

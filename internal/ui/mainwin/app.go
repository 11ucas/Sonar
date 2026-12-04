package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
)

type SortField int

const (
	SortName SortField = iota
	SortSize
	SortModified
)

type ViewMode int

const (
	ViewList ViewMode = iota
	ViewGrid
)

type DialogKind int

const (
	DialogNone DialogKind = iota
	DialogRename
	DialogNewFolder
	DialogNewFile
)

type FileClipboard struct {
	HostID provider.HostID
	Paths  []string
	IsCut  bool
}

// DragPayload carries one or more selected paths dragged within Sonar.
type DragPayload struct {
	HostID provider.HostID
	Paths  []string
}

type Tab struct {
	HostID       provider.HostID
	Dir          string
	CategoryID   string // non-empty when viewing an AI smart category
	CategoryLbl  string
	Entries      []provider.Entry
	Filtered     []provider.Entry
	SelectedIdx  int
	AnchorIdx    int
	SelectedSet  map[string]bool // multi-selected paths (empty or len<=1 means single-item selection)
	FilterText   string
	PathEditing  bool
	PathInput    string
	PathFocusReq bool
	PathErr      string
	ListState    ui.ListState
	GridState    ui.GridState
	BackStack    []string
	ForwardStack []string
	ErrMsg       string
}

func (t *Tab) isPathSelected(path string, idx int) bool {
	if len(t.SelectedSet) > 0 {
		return t.SelectedSet[path]
	}
	return idx == t.SelectedIdx
}

func (t *Tab) selectedCount() int {
	if len(t.SelectedSet) > 0 {
		return len(t.SelectedSet)
	}
	if len(t.Filtered) > 0 && t.SelectedIdx >= 0 && t.SelectedIdx < len(t.Filtered) {
		return 1
	}
	return 0
}

func (t *Tab) clearSelection() {
	t.SelectedSet = nil
}

func (t *Tab) Title() string {
	if t.CategoryID != "" {
		return t.CategoryLbl
	}
	base := filepath.Base(t.Dir)
	if base == "" || base == "." {
		return t.Dir
	}
	return base
}

type favoriteItem struct {
	Label string
	Path  string
	Icon  *ui.SVG
}

// App holds the full reactive state of the Sonar main desktop window.
type App struct {
	eng *engine.Engine
	win *mygo.Window
	wv  *mygo.WebView // single reused embedded WebView for right preview pane

	palette theme.Palette
	uiTheme *ui.Theme
	tr      *i18n.Bundle

	// Layout & preferences
	sidebarWidth float32
	previewWidth float32
	showSidebar  bool
	showPreview  bool
	dualPane     bool
	rightFocused bool // when dualPane is true, tracks which pane is active
	viewMode     ViewMode
	sortField    SortField
	sortDesc     bool
	vimMode      bool
	showHidden   bool
	persistCfg   bool

	// Navigation & Tabs
	tabs      []*Tab
	activeTab int
	rightTab  *Tab
	homeDir   string
	favorites []favoriteItem
	cats      []store.Category

	// In-app file clipboard
	clipboard *FileClipboard

	// Preview & Image Inspector state
	thumbs             *ThumbCache
	previewPlan        preview.Plan
	previewURL         string
	editMode           bool
	imageZoomWebView   bool
	dirSummary         string
	nativeTextBody     string
	previewAIMeta      store.AIMeta
	previewHasAI       bool
	inspectInfo        FileInspectInfo
	inspectGeneralOpen bool
	inspectPermsOpen   bool

	// Quick-Jump fuzzy search modal state
	quickOpen     bool
	quickQuery    string
	quickLastQ    string
	quickHits     []search.Hit
	quickSelected int
	quickList     ui.ListState

	// File action modal state (Rename / New Folder / New File)
	dialogOpen   bool
	dialogKind   DialogKind
	dialogTarget *Tab
	dialogEntry  provider.Entry
	dialogInput  string
	dialogErr    string

	// v0.2 Organize Folder Diff modal state
	organizeOpen bool
	organizePlan *ai.OrganizePlan
	organizeList ui.ListState
	organizeErr  string

	// v0.2 AI Settings modal state
	aiSettingsOpen   bool
	aiCfgDraft       config.AIConfig
	aiNeverUploadCSV string

	// v0.3 Add Remote Host modal state
	addHostOpen     bool
	addHostKind     string // "daemon" | "ssh"
	addHostName     string
	addHostEndpoint string
	addHostCode     string
	addHostSSHUser  string
	addHostSSHKey   string
	addHostSSHPass  string
	addHostSSHRoot  string
	addHostErr      string
	addHostBusy     bool

	// Keyboard shortcuts cheat sheet modal
	shortcutsOpen  bool
	shortcutsQuery string

	// Top-left device selector, interaction tracking, and multi-window support
	chromePlatform    string // defaults to runtime.GOOS ("darwin" | "linux" | "windows")
	initialHostID     provider.HostID
	initialDir        string
	windowInteracted  bool
	deviceMenuOpen    bool
	openWindowFn      func(hostID provider.HostID, startDir string)
	unsubIndexSync    func()
	unsubPreviewSaved func()

	// Dedicated active-directory real-time fsnotify watcher (works at any depth)
	dirWatcher *index.DirWatcher

	// Inline status bar feedback
	statusNote string
}

func NewApp(eng *engine.Engine, startDir string) *App {
	return NewAppForHost(eng, provider.LocalHostID, startDir)
}

// NewAppForHost initializes a Sonar window bound to a specific host (defaulting to LocalHostID).
func NewAppForHost(eng *engine.Engine, hostID provider.HostID, startDir string) *App {
	home, _ := os.UserHomeDir()
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	if startDir == "" {
		if hostID == provider.LocalHostID {
			startDir = engine.DefaultStartDir()
		} else if p, ok := eng.Registry.Get(hostID); ok && p.HomeDir() != "" {
			startDir = p.HomeDir()
		} else {
			startDir = "/"
		}
	}
	startDir = filepath.Clean(startDir)

	p := theme.ForName(eng.Config.Theme)
	a := &App{
		eng:                eng,
		palette:            p,
		uiTheme:            theme.MyGoTheme(p),
		tr:                 i18n.New(eng.Config.Language),
		sidebarWidth:       224,
		previewWidth:       400,
		showSidebar:        true,
		showPreview:        true,
		vimMode:            eng.Config.VimMode,
		showHidden:         eng.Config.ShowHidden,
		homeDir:            home,
		chromePlatform:     runtime.GOOS,
		initialHostID:      hostID,
		initialDir:         startDir,
		thumbs:             NewThumbCache(220, nil),
		inspectGeneralOpen: true,
		inspectPermsOpen:   true,
	}

	a.favorites = buildFavorites(home)
	first := &Tab{HostID: hostID, Dir: startDir}
	a.tabs = []*Tab{first}
	a.activeTab = 0
	a.rightTab = &Tab{HostID: hostID, Dir: startDir}

	a.refreshCategories()
	a.loadTab(first)
	a.loadTab(a.rightTab)
	return a
}

// SetOpenWindowHandler configures the callback used to open another device in a new OS window.
func (a *App) SetOpenWindowHandler(fn func(hostID provider.HostID, startDir string)) {
	a.openWindowFn = fn
}

// SetChromePlatform overrides the platform window-chrome layout ("darwin", "linux", "windows")
// for testing and cross-platform visual snapshots.
func (a *App) SetChromePlatform(platform string) {
	if platform != "" {
		a.chromePlatform = platform
	}
}

func (a *App) isMacChrome() bool {
	if a.chromePlatform != "" {
		return a.chromePlatform == "darwin"
	}
	return runtime.GOOS == "darwin"
}

func (a *App) minimizeWindow() {
	if a.win != nil {
		a.win.Minimize()
	}
}

func (a *App) toggleMaximizeWindow() {
	if a.win != nil {
		a.win.ToggleMaximize()
	}
}

func (a *App) toggleFullScreenWindow() {
	if a.win != nil {
		a.win.ToggleFullScreen()
	}
}

func (a *App) closeWindow() {
	if a.win != nil {
		a.win.Close()
	}
}

func (a *App) isWindowMaximized() bool {
	return a.win != nil && a.win.IsMaximized()
}

// WindowTitle returns the native OS title for this window.
func (a *App) WindowTitle() string {
	h := a.currentHostInfo()
	if h.ID != provider.LocalHostID && h.Name != "" {
		return "Sonar — " + h.Name
	}
	return "Sonar"
}

func (a *App) updateWindowTitle() {
	if a.win != nil {
		a.win.SetTitle(a.WindowTitle())
	}
}

func (a *App) currentHostInfo() provider.HostInfo {
	hostID := provider.LocalHostID
	if t := a.activePaneTab(); t != nil && t.HostID != "" {
		hostID = t.HostID
	}
	hosts := a.eng.Registry.Hosts()
	for _, h := range hosts {
		if h.ID == hostID {
			return h
		}
	}
	for _, h := range hosts {
		if h.ID == provider.LocalHostID {
			return h
		}
	}
	return provider.HostInfo{
		ID:      provider.LocalHostID,
		Name:    a.t("device.this_machine"),
		Kind:    "local",
		HomeDir: a.homeDir,
		Online:  true,
	}
}

func (a *App) hostDisplayName(h provider.HostInfo) string {
	if strings.TrimSpace(h.Name) != "" {
		return h.Name
	}
	if h.ID == provider.LocalHostID {
		return a.t("device.this_machine")
	}
	return string(h.ID)
}

func (a *App) hostHomeDir(hostID provider.HostID) string {
	if p, ok := a.eng.Registry.Get(hostID); ok && p.HomeDir() != "" {
		return filepath.Clean(p.HomeDir())
	}
	if hostID == provider.LocalHostID && a.homeDir != "" {
		return filepath.Clean(a.homeDir)
	}
	return "/"
}

func (a *App) markWindowInteracted() {
	a.windowInteracted = true
}

// IsCleanInitialState reports whether this window is still untouched at its initial root path.
func (a *App) IsCleanInitialState() bool {
	if a.windowInteracted {
		return false
	}
	if len(a.tabs) != 1 || a.dualPane {
		return false
	}
	t := a.curTab()
	if t == nil {
		return false
	}
	if t.CategoryID != "" || t.PathEditing {
		return false
	}
	if strings.TrimSpace(t.FilterText) != "" {
		return false
	}
	if len(t.BackStack) > 0 || len(t.ForwardStack) > 0 || len(t.SelectedSet) > 0 {
		return false
	}
	if t.HostID != a.initialHostID {
		return false
	}
	return filepath.Clean(t.Dir) == a.initialDir
}

// DeviceSwitchMode returns the active normalized device switching policy.
func (a *App) DeviceSwitchMode() string {
	return config.NormalizeDeviceSwitchMode(a.eng.Config.DeviceSwitchMode)
}

// SetDeviceSwitchMode updates and persists the device switching policy.
func (a *App) SetDeviceSwitchMode(mode string) {
	a.eng.Config.DeviceSwitchMode = config.NormalizeDeviceSwitchMode(mode)
	a.saveConfigAsync()
}

func (a *App) shouldOpenDeviceInNewWindow() bool {
	switch a.DeviceSwitchMode() {
	case config.DeviceSwitchCurrentWindow:
		return false
	case config.DeviceSwitchNewWindow:
		return true
	default:
		return !a.IsCleanInitialState()
	}
}

// SelectDevice switches to hostID either in the current window or in a new window
// according to the configured DeviceSwitchMode and window interaction state.
func (a *App) SelectDevice(hostID provider.HostID, targetDir string) {
	a.deviceMenuOpen = false
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	if targetDir == "" {
		targetDir = a.hostHomeDir(hostID)
	}
	targetDir = filepath.Clean(targetDir)

	t := a.activePaneTab()
	if t != nil && t.HostID == hostID && t.CategoryID == "" {
		return
	}

	if a.shouldOpenDeviceInNewWindow() && a.openWindowFn != nil {
		a.openWindowFn(hostID, targetDir)
		name := string(hostID)
		if p, ok := a.eng.Registry.Get(hostID); ok && p.DisplayName() != "" {
			name = p.DisplayName()
		}
		a.statusNote = a.tf("device.opened_new_window", name)
		return
	}

	if a.IsCleanInitialState() {
		a.initialHostID = hostID
		a.initialDir = targetDir
		t.BackStack = nil
		t.ForwardStack = nil
		a.loadDirInternal(t, hostID, targetDir, "")
		if !a.dualPane && a.rightTab != nil {
			a.rightTab.BackStack = nil
			a.rightTab.ForwardStack = nil
			a.loadDirInternal(a.rightTab, hostID, targetDir, "")
		}
		a.windowInteracted = false
	} else {
		a.navigateTo(t, hostID, targetDir, "")
	}
	a.updateWindowTitle()
}

// EnableConfigPersistence enables saving UI preference toggles to config.toml.
func (a *App) EnableConfigPersistence() {
	a.persistCfg = true
}

func (a *App) t(key string) string {
	return a.tr.T(key)
}

func (a *App) tf(key string, args ...any) string {
	return a.tr.Tf(key, args...)
}

// Language returns the active normalized language code ("en" or "zh-CN").
func (a *App) Language() string {
	return a.tr.Lang()
}

// SetLanguage hot-switches the UI language without restarting and persists it to config.toml.
func (a *App) SetLanguage(lang string) {
	a.tr = i18n.New(lang)
	a.eng.Config.Language = a.tr.Lang()
	for _, tab := range a.tabs {
		if tab.CategoryID != "" {
			tab.CategoryLbl = a.categoryDisplayName(tab.CategoryID)
		}
	}
	if a.rightTab != nil && a.rightTab.CategoryID != "" {
		a.rightTab.CategoryLbl = a.categoryDisplayName(a.rightTab.CategoryID)
	}
	a.statusNote = a.t("note.lang_switched")
	a.saveConfigAsync()
	a.syncPreview()
}

func (a *App) toggleLanguage() {
	a.SetLanguage(a.tr.ToggleLang())
}

func (a *App) saveConfigAsync() {
	if !a.persistCfg {
		return
	}
	a.eng.Config.Theme = a.palette.Name
	a.eng.Config.Language = a.tr.Lang()
	a.eng.Config.DeviceSwitchMode = a.DeviceSwitchMode()
	a.eng.Config.VimMode = a.vimMode
	a.eng.Config.ShowHidden = a.showHidden
	cfgCopy := *a.eng.Config
	go func() {
		_ = config.Save(&cfgCopy)
	}()
}

// AttachWindow binds the live MyGo Window and initializes the reusable embedded preview WebView.
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	if win == nil {
		return
	}
	wv, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: a.palette.CanvasHex,
	})
	if err == nil {
		a.wv = wv
	}
	a.thumbs.SetOnReady(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	if dw, err := index.NewDirWatcher(func(dirs []string) {
		if a.win != nil {
			a.win.Update(func() {
				a.refreshDirsIfVisible(dirs)
			})
		}
	}); err == nil {
		a.dirWatcher = dw
		a.syncActiveDirWatches()
	}
	if a.unsubIndexSync != nil {
		a.unsubIndexSync()
	}
	a.unsubIndexSync = a.eng.AddOnIndexSync(func() {
		if a.win != nil {
			a.win.Update(func() {
				a.refreshCategories()
				a.refreshLiveLocalTabs()
				if a.quickOpen {
					a.runQuickSearch()
				}
			})
		}
	})
	if a.unsubPreviewSaved != nil {
		a.unsubPreviewSaved()
	}
	a.unsubPreviewSaved = a.eng.Preview.AddOnSaved(func(hostID provider.HostID, path string) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = a.tf("note.saved", filepath.Base(path))
				a.reloadVisibleTabs()
			})
		}
	})
	a.updateWindowTitle()
	a.syncPreview()
}

// OpenQuickJump opens the fuzzy search overlay (callable from global hotkey or tray menu).
func (a *App) OpenQuickJump() {
	if a.win != nil {
		a.win.Update(func() {
			a.quickOpen = true
			a.quickSelected = 0
			a.runQuickSearch()
		})
		a.win.Show()
		a.win.Focus()
		return
	}
	a.quickOpen = true
	a.quickSelected = 0
	a.runQuickSearch()
}

// ShowWindow brings the main window to the foreground (used by tray menu).
func (a *App) ShowWindow() {
	if a.win != nil {
		a.win.Show()
		a.win.Focus()
	}
}

// Close releases background UI resources such as the active-directory watcher.
func (a *App) Close() {
	if a.unsubIndexSync != nil {
		a.unsubIndexSync()
		a.unsubIndexSync = nil
	}
	if a.unsubPreviewSaved != nil {
		a.unsubPreviewSaved()
		a.unsubPreviewSaved = nil
	}
	if a.dirWatcher != nil {
		_ = a.dirWatcher.Close()
		a.dirWatcher = nil
	}
	a.win = nil
}

// ReindexAsync triggers a background full re-index (used by tray menu).
func (a *App) ReindexAsync() {
	go a.eng.Indexer.ScanAll(context.Background())
}

func (a *App) curTab() *Tab {
	if a.activeTab < 0 || a.activeTab >= len(a.tabs) {
		a.activeTab = 0
	}
	return a.tabs[a.activeTab]
}

// activePaneTab returns whichever pane currently has focus (left active tab or right split pane).
func (a *App) activePaneTab() *Tab {
	if a.dualPane && a.rightFocused && a.rightTab != nil {
		return a.rightTab
	}
	return a.curTab()
}

func (a *App) reloadVisibleTabs() {
	a.refreshTabPreserveSelection(a.curTab())
	if a.dualPane && a.rightTab != nil {
		a.refreshTabPreserveSelection(a.rightTab)
	}
}

// refreshLiveLocalTabs auto-refreshes visible local directories on real-time fsnotify index updates
// without disturbing the user's current selection or active path input.
func (a *App) refreshLiveLocalTabs() {
	refreshIfLocal := func(t *Tab) {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" {
			return
		}
		a.refreshTabPreserveSelection(t)
	}
	refreshIfLocal(a.curTab())
	if a.dualPane {
		refreshIfLocal(a.rightTab)
	}
}

func (a *App) refreshDirsIfVisible(dirs []string) {
	dirty := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		dirty[filepath.Clean(d)] = true
	}
	check := func(t *Tab) {
		if t != nil && t.HostID == provider.LocalHostID && t.CategoryID == "" && dirty[filepath.Clean(t.Dir)] {
			a.refreshTabPreserveSelection(t)
		}
	}
	check(a.curTab())
	if a.dualPane {
		check(a.rightTab)
	}
}

func (a *App) syncActiveDirWatches() {
	if a.dirWatcher == nil {
		return
	}
	var dirs []string
	if t := a.curTab(); t != nil && t.HostID == provider.LocalHostID && t.CategoryID == "" && t.Dir != "" {
		dirs = append(dirs, t.Dir)
	}
	if a.dualPane && a.rightTab != nil && a.rightTab.HostID == provider.LocalHostID && a.rightTab.CategoryID == "" && a.rightTab.Dir != "" {
		dirs = append(dirs, a.rightTab.Dir)
	}
	a.dirWatcher.SetDirs(dirs...)
}

func (a *App) refreshTabPreserveSelection(t *Tab) {
	if t == nil {
		return
	}
	var prevPath string
	if ent, ok := a.selectedEntry(t); ok {
		prevPath = ent.Path
	}
	a.loadTab(t)
	if prevPath != "" {
		for i, e := range t.Filtered {
			if e.Path == prevPath {
				t.SelectedIdx = i
				break
			}
		}
	}
	// Prune deleted paths from SelectedSet.
	if len(t.SelectedSet) > 0 {
		present := make(map[string]bool, len(t.Filtered))
		for _, e := range t.Filtered {
			present[e.Path] = true
		}
		for p := range t.SelectedSet {
			if !present[p] {
				delete(t.SelectedSet, p)
			}
		}
	}
	if t == a.activePaneTab() {
		a.syncPreview()
	}
}

func (a *App) refreshCategories() {
	cats, err := a.eng.Store.ListCategories(context.Background())
	if err == nil {
		a.cats = cats
	}
}

func (a *App) loadTab(t *Tab) {
	if t == nil {
		return
	}
	ctx := context.Background()
	t.ErrMsg = ""

	if t.CategoryID != "" {
		recs, err := a.eng.Store.FilesByCategory(ctx, t.CategoryID, 500)
		if err != nil {
			t.ErrMsg = err.Error()
			t.Entries = nil
			t.Filtered = nil
			return
		}
		entries := make([]provider.Entry, 0, len(recs))
		for _, r := range recs {
			entries = append(entries, provider.Entry{
				HostID:   provider.HostID(r.HostID),
				Path:     r.Path,
				Name:     r.Name,
				Ext:      r.Ext,
				IsDir:    r.IsDir,
				Size:     r.Size,
				ModTime:  time.Unix(0, r.ModTimeNs),
				MimeType: r.MimeType,
				Category: r.CategoryID,
				Tags:     r.Tags,
			})
		}
		t.Entries = entries
		a.applyFilterAndSort(t)
		return
	}

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.ErrMsg = a.t("note.host_unavailable")
		return
	}
	entries, err := p.ListDir(ctx, t.Dir)
	if err != nil {
		t.ErrMsg = err.Error()
		t.Entries = nil
		t.Filtered = nil
		return
	}
	t.Entries = entries
	a.applyFilterAndSort(t)
	if t == a.activePaneTab() {
		a.syncPreview()
	}
}

func (a *App) applyFilterAndSort(t *Tab) {
	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	out := make([]provider.Entry, 0, len(t.Entries))
	for _, e := range t.Entries {
		if !a.showHidden && e.IsHidden && q == "" {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name), q) {
			continue
		}
		out = append(out, e)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		var less bool
		switch a.sortField {
		case SortSize:
			if out[i].Size != out[j].Size {
				less = out[i].Size < out[j].Size
			} else {
				less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
			}
		case SortModified:
			if !out[i].ModTime.Equal(out[j].ModTime) {
				less = out[i].ModTime.Before(out[j].ModTime)
			} else {
				less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
			}
		default:
			less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		if a.sortDesc {
			return !less
		}
		return less
	})

	t.Filtered = out
	if t.SelectedIdx >= len(t.Filtered) {
		t.SelectedIdx = max(0, len(t.Filtered)-1)
	}
}

func (a *App) toggleSort(field SortField) {
	a.markWindowInteracted()
	if a.sortField == field {
		a.sortDesc = !a.sortDesc
	} else {
		a.sortField = field
		a.sortDesc = field == SortModified || field == SortSize // newest/largest first by default
	}
	a.applyFilterAndSort(a.curTab())
	if a.dualPane && a.rightTab != nil {
		a.applyFilterAndSort(a.rightTab)
	}
}

func (a *App) navigateTo(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	a.markWindowInteracted()
	cleanDir := filepath.Clean(dir)
	if t.Dir != "" && (t.Dir != cleanDir || t.HostID != hostID) && t.CategoryID == "" {
		t.BackStack = append(t.BackStack, t.Dir)
		if len(t.BackStack) > 40 {
			t.BackStack = t.BackStack[1:]
		}
		t.ForwardStack = nil
	}
	a.loadDirInternal(t, hostID, cleanDir, selectFile)
	a.updateWindowTitle()
}

func (a *App) loadDirInternal(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	t.HostID = hostID
	t.Dir = filepath.Clean(dir)
	t.CategoryID = ""
	t.CategoryLbl = ""
	t.FilterText = ""
	t.PathEditing = false
	t.PathErr = ""
	t.SelectedIdx = 0
	t.AnchorIdx = 0
	t.clearSelection()
	a.loadTab(t)
	if selectFile != "" {
		for i, e := range t.Filtered {
			if e.Path == selectFile || e.Name == filepath.Base(selectFile) {
				t.SelectedIdx = i
				t.ListState.ScrollIntoView(i)
				t.GridState.ScrollIntoView(i)
				break
			}
		}
	}
	a.eng.Search.RecordVisit(context.Background(), hostID, t.Dir)
	a.syncActiveDirWatches()
	if t == a.activePaneTab() {
		a.syncPreview()
	}
}

func (a *App) goBack(t *Tab) {
	if len(t.BackStack) == 0 {
		return
	}
	a.markWindowInteracted()
	prev := t.BackStack[len(t.BackStack)-1]
	t.BackStack = t.BackStack[:len(t.BackStack)-1]
	if t.Dir != "" {
		t.ForwardStack = append(t.ForwardStack, t.Dir)
	}
	a.loadDirInternal(t, t.HostID, prev, "")
}

func (a *App) goForward(t *Tab) {
	if len(t.ForwardStack) == 0 {
		return
	}
	a.markWindowInteracted()
	next := t.ForwardStack[len(t.ForwardStack)-1]
	t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
	if t.Dir != "" {
		t.BackStack = append(t.BackStack, t.Dir)
	}
	a.loadDirInternal(t, t.HostID, next, "")
}

func (a *App) navigateCategory(t *Tab, cat store.Category) {
	a.markWindowInteracted()
	t.CategoryID = cat.ID
	t.CategoryLbl = a.tr.CategoryName(cat.ID, cat.Name)
	t.FilterText = ""
	t.PathEditing = false
	t.PathErr = ""
	t.SelectedIdx = 0
	t.AnchorIdx = 0
	t.clearSelection()
	a.loadTab(t)
	a.syncPreview()
}

func (a *App) startPathEdit(t *Tab) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	disp := t.Dir
	if disp == "" {
		disp = a.homeDir
	}
	if a.homeDir != "" && (disp == a.homeDir || strings.HasPrefix(disp, a.homeDir+string(os.PathSeparator))) {
		disp = "~" + disp[len(a.homeDir):]
	}
	t.PathInput = disp
	t.PathErr = ""
	t.PathEditing = true
	t.PathFocusReq = true
}

func (a *App) cancelPathEdit(t *Tab) {
	if t == nil {
		return
	}
	t.PathEditing = false
	t.PathFocusReq = false
	t.PathErr = ""
}

func (a *App) submitPathInput(t *Tab) {
	if t == nil {
		return
	}
	raw := strings.TrimSpace(t.PathInput)
	if raw == "" {
		a.cancelPathEdit(t)
		return
	}
	resolved := raw
	if resolved == "~" {
		if a.homeDir != "" {
			resolved = a.homeDir
		}
	} else if strings.HasPrefix(resolved, "~/") && a.homeDir != "" {
		resolved = filepath.Join(a.homeDir, resolved[2:])
	} else if !filepath.IsAbs(resolved) && t.Dir != "" {
		resolved = filepath.Join(t.Dir, resolved)
	}
	resolved = filepath.Clean(resolved)

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.PathErr = a.t("note.host_unavailable")
		return
	}
	ent, err := p.Stat(context.Background(), resolved)
	if err != nil {
		t.PathErr = a.tf("note.path_not_found", raw)
		a.statusNote = t.PathErr
		return
	}
	t.PathEditing = false
	t.PathFocusReq = false
	t.PathErr = ""
	if ent.IsDir {
		a.navigateTo(t, t.HostID, resolved, "")
	} else {
		a.navigateTo(t, t.HostID, filepath.Dir(resolved), resolved)
	}
}

func (a *App) selectedEntry(t *Tab) (provider.Entry, bool) {
	if t == nil || len(t.Filtered) == 0 || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.Filtered) {
		return provider.Entry{}, false
	}
	return t.Filtered[t.SelectedIdx], true
}

func (a *App) syncPreview() {
	if !a.showPreview {
		return
	}
	ent, ok := a.selectedEntry(a.activePaneTab())
	if !ok {
		a.previewPlan = preview.Plan{Kind: preview.KindNative}
		a.editMode = false
		a.dirSummary = ""
		a.nativeTextBody = ""
		return
	}
	if ent.IsDir {
		a.previewPlan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		a.editMode = false
		a.nativeTextBody = ""
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if sub, err := p.ListDir(context.Background(), ent.Path); err == nil {
				a.dirSummary = a.tf("preview.dir_items", len(sub))
			} else {
				a.dirSummary = a.t("preview.dir_inspect_err")
			}
		}
		return
	}

	if p, ok := a.eng.Registry.Get(ent.HostID); ok {
		if full, err := p.Stat(context.Background(), ent.Path); err == nil {
			ent = full
		}
	}
	plan := a.eng.Preview.Resolve(ent)
	a.previewPlan = plan
	a.editMode = false
	a.imageZoomWebView = false
	a.nativeTextBody = ""
	a.loadPreviewAIMeta(ent)
	a.loadFileInspectInfo(ent)
	if (plan.Kind == preview.KindWebView || plan.Kind == preview.KindCLI) && a.wv != nil && plan.URL != a.previewURL {
		a.previewURL = plan.URL
		_ = a.wv.Page().LoadURL(plan.URL)
	} else if a.wv == nil && (strings.HasPrefix(ent.MimeType, "text/") || ent.MimeType == "application/json") {
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if rc, _, err := p.OpenRead(context.Background(), ent.Path, provider.ReadRange{Length: 8192}); err == nil {
				buf := make([]byte, 8192)
				n, _ := rc.Read(buf)
				rc.Close()
				a.nativeTextBody = string(buf[:n])
			}
		}
	}
}

func (a *App) setEditMode(enabled bool) {
	if !a.previewPlan.Editable {
		return
	}
	a.markWindowInteracted()
	a.editMode = enabled
	a.eng.Preview.SetEditEnabledForToken(a.previewPlan.Token, enabled)
	if a.wv != nil {
		flag := "false"
		if enabled {
			flag = "true"
		}
		_, _ = a.wv.Page().Eval("window.sonarSetEditMode && window.sonarSetEditMode(" + flag + ")")
	}
}

func (a *App) toggleTheme() {
	if a.palette.Dark {
		a.palette = theme.Light
	} else {
		a.palette = theme.Dark
	}
	a.uiTheme = theme.MyGoTheme(a.palette)
	a.eng.Preview.SetTheme(a.palette.Name)
	a.saveConfigAsync()
	if a.wv != nil {
		_ = a.wv.SetBackgroundColor(a.palette.CanvasHex)
		a.previewURL = ""
		a.syncPreview()
	}
}

func (a *App) runQuickSearch() {
	a.quickLastQ = a.quickQuery
	a.quickHits = a.eng.Search.Search(context.Background(), a.quickQuery, 24)
	if a.quickSelected >= len(a.quickHits) {
		a.quickSelected = max(0, len(a.quickHits)-1)
	}
}

func (a *App) activateQuickHit(hit search.Hit) {
	a.quickOpen = false
	targetDir := hit.Path
	selectPath := ""
	if !hit.IsDir {
		targetDir = filepath.Dir(hit.Path)
		selectPath = hit.Path
	}
	a.navigateTo(a.activePaneTab(), hit.HostID, targetDir, selectPath)
	a.eng.Search.RecordVisit(context.Background(), hit.HostID, hit.Path)
}

func (a *App) openEntry(t *Tab, ent provider.Entry) {
	a.markWindowInteracted()
	if ent.IsDir {
		a.navigateTo(t, ent.HostID, ent.Path, "")
		return
	}
	if ent.HostID == provider.LocalHostID {
		_ = mygo.Shell.OpenPath(ent.Path)
	}
}

func (a *App) openInNewTab(ent provider.Entry) {
	a.markWindowInteracted()
	dir := ent.Path
	sel := ""
	if !ent.IsDir {
		dir = filepath.Dir(ent.Path)
		sel = ent.Path
	}
	nt := &Tab{HostID: ent.HostID, Dir: dir}
	a.tabs = append(a.tabs, nt)
	a.activeTab = len(a.tabs) - 1
	a.rightFocused = false
	a.loadDirInternal(nt, ent.HostID, dir, sel)
}

func (a *App) openInTerminal(path string, isDir bool) {
	a.markWindowInteracted()
	dir := path
	if !isDir {
		dir = filepath.Dir(path)
	}
	if err := fileops.OpenInTerminal(dir, a.eng.Config.TerminalCmd); err != nil {
		a.statusNote = err.Error()
	}
}

func (a *App) selectedEntries(t *Tab) []provider.Entry {
	if t == nil || len(t.Filtered) == 0 {
		return nil
	}
	if len(t.SelectedSet) > 0 {
		out := make([]provider.Entry, 0, len(t.SelectedSet))
		for _, e := range t.Filtered {
			if t.SelectedSet[e.Path] {
				out = append(out, e)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if ent, ok := a.selectedEntry(t); ok {
		return []provider.Entry{ent}
	}
	return nil
}

func (a *App) handleRowClick(t *Tab, idx int, mods ui.Modifiers) {
	if t == nil || idx < 0 || idx >= len(t.Filtered) {
		return
	}
	a.markWindowInteracted()
	ent := t.Filtered[idx]
	switch {
	case mods&ui.Shift != 0:
		lo, hi := t.AnchorIdx, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(t.Filtered) {
			hi = len(t.Filtered) - 1
		}
		t.SelectedSet = make(map[string]bool, hi-lo+1)
		for k := lo; k <= hi; k++ {
			t.SelectedSet[t.Filtered[k].Path] = true
		}
		t.SelectedIdx = idx
	case mods&(ui.Cmd|ui.Ctrl) != 0:
		if t.SelectedSet == nil {
			t.SelectedSet = make(map[string]bool)
			if prev, ok := a.selectedEntry(t); ok {
				t.SelectedSet[prev.Path] = true
			}
		}
		if t.SelectedSet[ent.Path] {
			delete(t.SelectedSet, ent.Path)
		} else {
			t.SelectedSet[ent.Path] = true
		}
		t.SelectedIdx = idx
		t.AnchorIdx = idx
	default:
		t.clearSelection()
		t.SelectedIdx = idx
		t.AnchorIdx = idx
	}
	a.syncPreview()
}

func (a *App) selectAllInTab(t *Tab) {
	if t == nil || len(t.Filtered) == 0 {
		return
	}
	a.markWindowInteracted()
	t.SelectedSet = make(map[string]bool, len(t.Filtered))
	for _, e := range t.Filtered {
		t.SelectedSet[e.Path] = true
	}
	a.statusNote = a.tf("note.selected_all", len(t.Filtered))
}

func (a *App) extendSelectionByDelta(t *Tab, delta int) {
	if t == nil || len(t.Filtered) == 0 {
		return
	}
	a.markWindowInteracted()
	next := t.SelectedIdx + delta
	if next < 0 {
		next = 0
	}
	if next >= len(t.Filtered) {
		next = len(t.Filtered) - 1
	}
	if len(t.SelectedSet) == 0 {
		t.AnchorIdx = t.SelectedIdx
	}
	lo, hi := t.AnchorIdx, next
	if lo > hi {
		lo, hi = hi, lo
	}
	t.SelectedSet = make(map[string]bool, hi-lo+1)
	for k := lo; k <= hi; k++ {
		t.SelectedSet[t.Filtered[k].Path] = true
	}
	t.SelectedIdx = next
	t.ListState.ScrollIntoView(next)
	t.GridState.ScrollIntoView(next)
	a.syncPreview()
}

func (a *App) dragPayloadFor(t *Tab, ent provider.Entry, idx int) DragPayload {
	if t.isPathSelected(ent.Path, idx) && len(t.SelectedSet) > 1 {
		ents := a.selectedEntries(t)
		paths := make([]string, 0, len(ents))
		for _, e := range ents {
			paths = append(paths, e.Path)
		}
		return DragPayload{HostID: ent.HostID, Paths: paths}
	}
	return DragPayload{HostID: ent.HostID, Paths: []string{ent.Path}}
}

// handleDropToDir moves (same-host, single undoable batch) or copies (cross-host) dragged items into dstDir.
func (a *App) handleDropToDir(payload DragPayload, dstHost provider.HostID, dstDir string) {
	if len(payload.Paths) == 0 || dstDir == "" {
		return
	}
	a.markWindowInteracted()
	cleanDst := filepath.Clean(dstDir)
	ctx := context.Background()

	if payload.HostID == dstHost {
		var pairs []fileops.MovePair
		for _, src := range payload.Paths {
			cleanSrc := filepath.Clean(src)
			// Skip self-drop, descendant drop, or already in destination directory.
			if cleanSrc == cleanDst ||
				strings.HasPrefix(cleanDst, cleanSrc+string(os.PathSeparator)) ||
				filepath.Dir(cleanSrc) == cleanDst {
				continue
			}
			target := uniqueTargetPath(cleanDst, filepath.Base(cleanSrc))
			pairs = append(pairs, fileops.MovePair{Src: cleanSrc, Dst: target})
		}
		if len(pairs) == 0 {
			return
		}
		lbl := a.tf("note.drop_move_label", len(pairs), filepath.Base(cleanDst))
		moved, err := a.eng.FileOps.BatchMove(ctx, dstHost, pairs, lbl)
		if err != nil {
			a.statusNote = a.tf("note.drop_move_failed", err.Error())
			return
		}
		a.curTab().clearSelection()
		if a.rightTab != nil {
			a.rightTab.clearSelection()
		}
		a.statusNote = a.tf("note.drop_moved", moved, filepath.Base(cleanDst))
		a.reloadVisibleTabs()
		return
	}

	// Cross-host drag & drop transfer
	transferred := 0
	for _, src := range payload.Paths {
		dstPath := filepath.Join(cleanDst, filepath.Base(src))
		if err := a.eng.FileOps.CrossHostCopy(ctx, payload.HostID, src, dstHost, dstPath); err != nil {
			a.statusNote = a.tf("note.cross_host_drop_err", err.Error())
			return
		}
		transferred++
	}
	a.statusNote = a.tf("note.transferred_host", transferred, dstHost)
	a.reloadVisibleTabs()
}

// handleDropToCategory batch-assigns & locks dragged files to an AI Category in the sidebar.
func (a *App) handleDropToCategory(payload DragPayload, catID string) {
	if len(payload.Paths) == 0 || catID == "" {
		return
	}
	a.markWindowInteracted()
	updated := 0
	for _, p := range payload.Paths {
		if err := a.eng.Store.SetManualCategory(context.Background(), string(payload.HostID), p, catID); err == nil {
			updated++
		}
	}
	if updated > 0 {
		_ = a.eng.Search.Reload(context.Background())
		a.refreshCategories()
		a.statusNote = a.tf("note.assigned_category", updated, a.categoryDisplayName(catID))
	}
}

// handleExternalOSDrop imports files dropped from the OS (Finder / Desktop) into the active directory.
func (a *App) handleExternalOSDrop(t *Tab, externalPaths []string) {
	if t == nil || t.CategoryID != "" || len(externalPaths) == 0 {
		return
	}
	a.markWindowInteracted()
	ctx := context.Background()
	copied := 0
	for _, src := range externalPaths {
		cleanSrc := filepath.Clean(src)
		if t.HostID == provider.LocalHostID && filepath.Dir(cleanSrc) == filepath.Clean(t.Dir) {
			continue
		}
		dst := uniqueTargetPath(t.Dir, filepath.Base(cleanSrc))
		if t.HostID == provider.LocalHostID {
			if err := a.eng.FileOps.Copy(ctx, provider.LocalHostID, cleanSrc, dst); err != nil {
				a.statusNote = a.tf("note.import_failed", err.Error())
				return
			}
		} else {
			if err := a.eng.FileOps.CrossHostCopy(ctx, provider.LocalHostID, cleanSrc, t.HostID, dst); err != nil {
				a.statusNote = a.tf("note.remote_upload_failed", err.Error())
				return
			}
		}
		copied++
	}
	if copied > 0 {
		a.statusNote = a.tf("note.imported_external", copied)
		a.reloadVisibleTabs()
	}
}

func (a *App) copySelectedToClipboard(t *Tab, cut bool) {
	ents := a.selectedEntries(t)
	if len(ents) == 0 {
		return
	}
	a.markWindowInteracted()
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		paths = append(paths, e.Path)
	}
	a.clipboard = &FileClipboard{
		HostID: ents[0].HostID,
		Paths:  paths,
		IsCut:  cut,
	}
	if cut {
		if len(paths) == 1 {
			a.statusNote = a.tf("note.cut_one", ents[0].Name)
		} else {
			a.statusNote = a.tf("note.cut_many", len(paths))
		}
	} else {
		if len(paths) == 1 {
			a.statusNote = a.tf("note.copied_one", ents[0].Name)
		} else {
			a.statusNote = a.tf("note.copied_many", len(paths))
		}
	}
}

func (a *App) pasteClipboard(t *Tab) {
	if a.clipboard == nil || len(a.clipboard.Paths) == 0 || t == nil || t.CategoryID != "" {
		return
	}
	a.markWindowInteracted()
	cb := a.clipboard
	ctx := context.Background()
	pasted := 0
	for _, src := range cb.Paths {
		if cb.HostID != t.HostID {
			dstPath := filepath.Join(t.Dir, filepath.Base(src))
			if err := a.eng.FileOps.CrossHostCopy(ctx, cb.HostID, src, t.HostID, dstPath); err != nil {
				a.statusNote = a.tf("note.transfer_failed", err.Error())
				return
			}
			if cb.IsCut {
				_ = a.eng.FileOps.Trash(ctx, cb.HostID, src)
			}
			pasted++
			continue
		}
		dstPath := uniqueTargetPath(t.Dir, filepath.Base(src))
		var err error
		if cb.IsCut {
			err = a.eng.FileOps.Rename(ctx, t.HostID, src, dstPath)
		} else {
			err = a.eng.FileOps.Copy(ctx, t.HostID, src, dstPath)
		}
		if err != nil {
			a.statusNote = a.tf("note.paste_failed", err.Error())
			return
		}
		pasted++
	}
	if cb.IsCut {
		a.clipboard = nil
	}
	if cb.HostID != t.HostID {
		a.statusNote = a.tf("note.transferred_host", pasted, t.HostID)
	} else if cb.IsCut {
		a.statusNote = a.tf("note.moved_items", pasted)
	} else {
		a.statusNote = a.tf("note.pasted_items", pasted)
	}
	a.reloadVisibleTabs()
}

func (a *App) trashSelected(t *Tab) {
	ents := a.selectedEntries(t)
	if len(ents) == 0 {
		return
	}
	a.markWindowInteracted()
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		paths = append(paths, e.Path)
	}
	n, err := a.eng.FileOps.BatchTrash(context.Background(), ents[0].HostID, paths)
	if err != nil {
		a.statusNote = a.tf("note.trash_failed", err.Error())
		return
	}
	t.clearSelection()
	if n == 1 {
		a.statusNote = a.tf("note.trashed_one", ents[0].Name)
	} else {
		a.statusNote = a.tf("note.trashed_many", n)
	}
	a.reloadVisibleTabs()
}

func uniqueTargetPath(dir, name string) string {
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		suffix := " copy"
		if n > 1 {
			suffix = fmt.Sprintf(" copy %d", n)
		}
		cand := filepath.Join(dir, stem+suffix+ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, time.Now().UnixNano(), ext))
}

// View builds the full MyGo Native UI frame.
func (a *App) View(c *ui.Context) {
	c.SetTheme(a.uiTheme)
	c.SetMenuPresentation(ui.PopoverMenus)
	a.handleShortcuts(c)

	p := a.palette
	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Main 3-pane body
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			if a.showSidebar {
				ui.Split(c, &a.sidebarWidth,
					func() { a.viewSidebar(c) },
					func() { a.viewCenterAndPreview(c) },
				).Fill().SplitLimits(ui.SplitLimits{FirstMin: 180, FirstMax: 320}).SplitReset(224)
			} else {
				a.viewCenterAndPreview(c)
			}
		})

		// Status bar
		a.viewStatusBar(c)
	})

	// Quick-Jump fuzzy search modal overlay
	if a.quickOpen {
		ui.Modal(c, &a.quickOpen, func() {
			a.viewQuickJumpModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// File Action Modal (Rename / New Folder / New File)
	if a.dialogOpen {
		ui.Modal(c, &a.dialogOpen, func() {
			a.viewActionDialog(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// Organize Folder Diff Modal (v0.2)
	if a.organizeOpen {
		ui.Modal(c, &a.organizeOpen, func() {
			a.viewOrganizeModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// AI Settings Modal (v0.2)
	if a.aiSettingsOpen {
		ui.Modal(c, &a.aiSettingsOpen, func() {
			a.viewAISettingsModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// Add Remote Host Modal (v0.3)
	if a.addHostOpen {
		ui.Modal(c, &a.addHostOpen, func() {
			a.viewAddHostModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}

	// Keyboard Shortcuts Cheat Sheet Modal
	if a.shortcutsOpen {
		ui.Modal(c, &a.shortcutsOpen, func() {
			a.viewShortcutsModal(c)
		}).Padding(0).Radius(12).Background(p.BgElevated).Border(1, p.BorderDefault).Clip()
	}
}

func (a *App) handleShortcuts(c *ui.Context) {
	// If Rename / New Folder / New File dialog is open, handle Enter / Escape only.
	if a.dialogOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitDialog()
		}
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeySlash) {
		a.shortcutsOpen = !a.shortcutsOpen
		if a.shortcutsOpen {
			a.shortcutsQuery = ""
		}
		return
	}
	if a.organizeOpen || a.aiSettingsOpen || a.addHostOpen || a.shortcutsOpen {
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyComma) {
		a.deviceMenuOpen = false
		a.openAISettingsModal()
		return
	}
	if a.deviceMenuOpen {
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyL) {
		a.quickOpen = false
		a.startPathEdit(a.activePaneTab())
		return
	}
	if at := a.activePaneTab(); at != nil && at.PathEditing {
		if c.Shortcut(0, ui.KeyEscape) {
			a.cancelPathEdit(at)
			return
		}
	}

	// Global app shortcuts
	if c.Shortcut(ui.Cmd, ui.KeyK) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyF) {
		a.quickOpen = !a.quickOpen
		if a.quickOpen {
			a.markWindowInteracted()
			a.quickSelected = 0
			a.runQuickSearch()
		}
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyB) {
		a.showSidebar = !a.showSidebar
	}
	if c.Shortcut(ui.Cmd, ui.KeyP) {
		a.markWindowInteracted()
		a.showPreview = !a.showPreview
		if a.showPreview {
			a.syncPreview()
		}
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackslash) {
		a.markWindowInteracted()
		a.dualPane = !a.dualPane
		if !a.dualPane {
			a.rightFocused = false
		}
		a.syncActiveDirWatches()
	}
	if c.Shortcut(ui.Cmd, ui.Key1) {
		a.markWindowInteracted()
		a.viewMode = ViewList
	}
	if c.Shortcut(ui.Cmd, ui.Key2) {
		a.markWindowInteracted()
		a.viewMode = ViewGrid
	}
	if c.Shortcut(ui.Cmd, ui.KeyT) {
		a.markWindowInteracted()
		t := &Tab{HostID: a.curTab().HostID, Dir: a.curTab().Dir}
		a.tabs = append(a.tabs, t)
		a.activeTab = len(a.tabs) - 1
		a.rightFocused = false
		a.loadTab(t)
	}
	if c.Shortcut(ui.Cmd, ui.KeyW) && len(a.tabs) > 1 {
		a.markWindowInteracted()
		a.tabs = append(a.tabs[:a.activeTab], a.tabs[a.activeTab+1:]...)
		if a.activeTab >= len(a.tabs) {
			a.activeTab = len(a.tabs) - 1
		}
		a.syncActiveDirWatches()
		a.syncPreview()
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		a.markWindowInteracted()
		if lbl, err := a.eng.FileOps.Undo(context.Background()); err == nil {
			a.statusNote = a.tf("note.undid", lbl)
			a.reloadVisibleTabs()
		}
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyPeriod) {
		a.showHidden = !a.showHidden
		a.applyFilterAndSort(a.curTab())
		if a.dualPane && a.rightTab != nil {
			a.applyFilterAndSort(a.rightTab)
		}
		a.saveConfigAsync()
	}

	// Quick-Jump navigation shortcuts
	if a.quickOpen {
		if c.Shortcut(0, ui.KeyDown) || c.Shortcut(ui.Ctrl, ui.KeyN) {
			if a.quickSelected+1 < len(a.quickHits) {
				a.quickSelected++
				a.quickList.ScrollIntoView(a.quickSelected)
			}
		}
		if c.Shortcut(0, ui.KeyUp) || c.Shortcut(ui.Ctrl, ui.KeyP) {
			if a.quickSelected > 0 {
				a.quickSelected--
				a.quickList.ScrollIntoView(a.quickSelected)
			}
		}
		if c.Shortcut(0, ui.KeyEnter) && a.quickSelected < len(a.quickHits) {
			a.activateQuickHit(a.quickHits[a.quickSelected])
		}
		if c.Shortcut(ui.Cmd, ui.KeyEnter) && a.quickSelected < len(a.quickHits) {
			hit := a.quickHits[a.quickSelected]
			a.quickOpen = false
			if hit.HostID == provider.LocalHostID {
				_ = mygo.Shell.OpenPath(hit.Path)
			}
		}
		if c.Shortcut(ui.Alt, ui.KeyEnter) && a.quickSelected < len(a.quickHits) {
			hit := a.quickHits[a.quickSelected]
			a.quickOpen = false
			a.openInTerminal(hit.Path, hit.IsDir)
		}
		return
	}

	// Skip file shortcuts while typing in a TextInput
	if c.FocusTakesText() {
		return
	}

	t := a.activePaneTab()

	// History Back / Forward
	if c.Shortcut(ui.Cmd, ui.KeyBracketLeft) || c.Shortcut(0, ui.KeyBack) {
		a.goBack(t)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyBracketRight) || c.Shortcut(0, ui.KeyForward) {
		a.goForward(t)
		return
	}

	// File operations & multi-select shortcuts
	if c.Shortcut(ui.Cmd, ui.KeyA) {
		a.selectAllInTab(t)
		return
	}
	if c.Shortcut(0, ui.KeyEscape) && len(t.SelectedSet) > 0 {
		t.clearSelection()
		return
	}
	if c.Shortcut(ui.Shift, ui.KeySlash) {
		a.shortcutsQuery = ""
		a.shortcutsOpen = true
		return
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyN) {
		a.openNewFolderDialog(t)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyN) {
		a.openNewFileDialog(t)
		return
	}
	if c.Shortcut(0, ui.KeyF2) || c.Shortcut(ui.Cmd, ui.KeyR) {
		if ent, ok := a.selectedEntry(t); ok {
			a.openRenameDialog(t, ent)
		}
		return
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyC) {
		if ent, ok := a.selectedEntry(t); ok {
			a.markWindowInteracted()
			c.WriteClipboard(ent.Path)
			a.statusNote = a.t("note.copied_path")
		}
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyC) {
		a.copySelectedToClipboard(t, false)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyX) {
		a.copySelectedToClipboard(t, true)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyV) {
		a.pasteClipboard(t)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete) {
		a.trashSelected(t)
		return
	}

	if c.Shortcut(ui.Shift, ui.KeyDown) {
		a.extendSelectionByDelta(t, 1)
		return
	}
	if c.Shortcut(ui.Shift, ui.KeyUp) {
		a.extendSelectionByDelta(t, -1)
		return
	}

	// List / Grid navigation (+ optional Vim keys)
	moveDown := c.Shortcut(0, ui.KeyDown) || (a.vimMode && c.Shortcut(0, ui.KeyJ))
	moveUp := c.Shortcut(0, ui.KeyUp) || (a.vimMode && c.Shortcut(0, ui.KeyK))
	goParent := c.Shortcut(0, ui.KeyBackspace) || (a.vimMode && c.Shortcut(0, ui.KeyH))
	openSel := c.Shortcut(0, ui.KeyEnter) || (a.vimMode && c.Shortcut(0, ui.KeyL))

	if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
		a.markWindowInteracted()
		t.clearSelection()
		t.SelectedIdx++
		t.AnchorIdx = t.SelectedIdx
		t.ListState.ScrollIntoView(t.SelectedIdx)
		t.GridState.ScrollIntoView(t.SelectedIdx)
		a.syncPreview()
	}
	if moveUp && t.SelectedIdx > 0 {
		a.markWindowInteracted()
		t.clearSelection()
		t.SelectedIdx--
		t.AnchorIdx = t.SelectedIdx
		t.ListState.ScrollIntoView(t.SelectedIdx)
		t.GridState.ScrollIntoView(t.SelectedIdx)
		a.syncPreview()
	}
	if goParent && t.CategoryID == "" {
		parent := filepath.Dir(t.Dir)
		if parent != t.Dir {
			a.navigateTo(t, t.HostID, parent, t.Dir)
		}
	}
	if openSel {
		if ent, ok := a.selectedEntry(t); ok {
			a.openEntry(t, ent)
		}
	}
	if c.Shortcut(0, ui.KeySpace) {
		a.markWindowInteracted()
		a.showPreview = !a.showPreview
		if a.showPreview {
			a.syncPreview()
		}
	}
}

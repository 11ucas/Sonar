package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type SortField int

const (
	SortName SortField = iota
	SortSize
	SortModified
	SortAdded
)

type ViewMode int

const (
	ViewList ViewMode = iota
	ViewGrid
	ViewTree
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

const (
	categoryPageSize    = 100
	skeletonRevealDelay = 120 * time.Millisecond
	webViewLoadFallback = 2 * time.Second
	quickSearchDebounce = 200 * time.Millisecond
)

type Tab struct {
	HostID                provider.HostID
	Dir                   string
	DirGen                uint64
	s3Next                string
	s3LoadingMore         bool
	s3PageRequest         uint64
	s3AutoPage            bool
	s3PageErr             string
	s3TreeNext            map[string]string
	s3TreeCancel          map[string]context.CancelFunc
	DirLoading            bool
	DirSkeleton           bool
	dirCancel             context.CancelFunc
	dirSkeletonTimer      *time.Timer
	CategoryID            string // non-empty when viewing an AI smart category
	CategoryLbl           string
	NativeTagKey          string
	NativeTagName         string
	NativeTagColor        uint8
	NativeTagMixed        bool
	CategoryGen           uint64
	CategoryTotal         int
	CategoryHasMore       bool
	CategoryLoading       bool
	CategorySkeleton      bool
	CategoryLoadingMore   bool
	categoryCancel        context.CancelFunc
	categoryFilterTimer   *time.Timer
	categorySkeletonTimer *time.Timer
	Entries               []provider.Entry
	Filtered              []provider.Entry
	SelectedIdx           int
	AnchorIdx             int
	SelectedSet           map[string]bool // multi-selected paths (empty or len<=1 means single-item selection)
	FilterText            string
	SearchOpen            bool
	searchFocusReq        bool
	searchInput           ui.Handle
	PathEditing           bool
	PathInput             string
	PathFocusReq          bool
	PathErr               string
	ListState             ui.ListState
	GridState             ui.GridState
	TreeState             ui.ListState
	listScroll            ui.ScrollState
	gridScroll            ui.ScrollState
	treeScroll            ui.ScrollState
	ViewMode              ViewMode
	IsGitRepo             bool
	ImagePrimary          bool // listing is mostly images; auto-grid does not change the preferred view
	TreeGen               uint64
	TreeExpanded          map[string]bool
	TreeChildren          map[string][]provider.Entry
	TreeLoading           map[string]bool
	TreeErrors            map[string]string
	TreeRows              []TreeRow
	BackStack             []string
	ForwardStack          []string
	ErrMsg                string

	// Per-directory-tab Preview Tabs & Recursive Split Tree
	PreviewRoot         *PreviewSplitNode
	ActivePreviewPaneID uint64
	PreviewWidth        float32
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
	if t.ViewMode == ViewTree && t.CategoryID == "" {
		if len(t.TreeRows) > 0 && t.SelectedIdx >= 0 && t.SelectedIdx < len(t.TreeRows) && t.TreeRows[t.SelectedIdx].Kind == TreeRowEntry {
			return 1
		}
		return 0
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
	if isS3Host(t.HostID) {
		return s3prov.DisplayPath(t.Dir)
	}
	base := favorites.DisplayFallbackForOS(t.Dir, "", "")
	if base == "" || base == "." {
		return t.Dir
	}
	return base
}

// App holds the full reactive state of the Sonar main desktop window.
type App struct {
	eng *engine.Engine
	win *mygo.Window

	themeMode    string // "system" | "dark" | "light"
	palette      theme.Palette
	uiTheme      *ui.Theme
	tr           *i18n.Bundle
	systemDarkFn func() bool

	// Layout & preferences
	sidebarWidth         float32
	sidebarOpenProgress  float32
	sidebarRenderedSpan  float32
	sidebarDragOvershoot float32
	previewDragOvershoot float32
	showSidebar          bool
	showPreview          bool
	preferredViewMode    ViewMode
	sortField            SortField
	sortDesc             bool
	vimMode              bool
	showHidden           bool
	persistCfg           bool

	// Navigation & Tabs
	tabs               []*Tab
	activeTab          int
	homeDir            string
	favorites          []favoriteItem
	cats               []store.Category
	hostMetaMu         sync.Mutex
	hostMetaRefreshing map[provider.HostID]bool

	// Finder-native tag sidebar cache (host-isolated, index-backed only).
	nativeTags        []store.NativeTagSummary
	nativeTagsHost    provider.HostID
	nativeTagsLoaded  bool
	nativeTagsLoading bool

	// Finder tag picker modal state.
	nativeTagPickerOpen     bool
	nativeTagPickerHost     provider.HostID
	nativeTagPickerPaths    []string
	nativeTagPickerQuery    string
	nativeTagPickerTags     []nativeTagPickerTag
	nativeTagPickerInitial  map[string]int
	nativeTagPickerErr      string
	nativeTagPickerNewName  string
	nativeTagPickerNewColor uint8
	nativeTagPickerBusy     bool

	// In-app file clipboard
	clipboard *FileClipboard

	// Shared Preview counters & transient drag-drop state (split trees live per directory Tab)
	thumbs                 *ThumbCache
	appNames               *appNameCache
	nextPreviewID          uint64
	wvClock                uint64
	lastWindowWidth        float32
	lastDropPaneID         uint64
	lastDropZone           PreviewDropZone
	previewToolbarExpanded bool
	previewAIHintUntil     time.Time
	previewAIHintTab       uint64
	unsubPreviewToolbar    func()

	// Quick-Jump fuzzy search modal state
	quickOpen          bool
	quickQuery         string
	quickResultsQ      string
	quickResultsValid  bool
	quickHits          []search.Hit
	quickSelected      int
	quickList          ui.ListState
	quickSearchGen     uint64
	quickSearching     bool
	quickStatus        search.Status
	quickScanDir       string
	quickSearchCancel  context.CancelFunc
	quickSearchAsyncFn func(fn func())
	quickSearchTimer   *time.Timer
	quickSearchSched   uint64
	quickPendingQ      string
	quickSearchDelay   time.Duration // tests set this to force a debounce delay; 0 uses the default
	quickSearchWake    func(fn func())

	// File action modal state (Rename / New Folder / New File)
	dialogOpen   bool
	dialogKind   DialogKind
	dialogTarget *Tab
	dialogDir    string
	dialogEntry  provider.Entry
	dialogInput  string
	dialogErr    string

	// Multi-selection marquee, top-tab drag hover auto-switch, and move conflict modal
	marquee          marqueeState
	dragHoverTab     *Tab
	dragHoverSince   time.Time
	moveConflictOpen bool
	moveConflict     *moveConflictState

	// v0.2 Organize Folder Diff modal state
	organizeOpen bool
	organizePlan *ai.OrganizePlan
	organizeList ui.ListState
	organizeErr  string

	// Unified Settings modal state (General / Appearance / AI)
	settingsOpen       bool
	settingsTab        string
	settingsLangOpen   bool
	versionCopiedAt    time.Time
	settingsDevices    []engine.HostDevice
	settingsDevicesErr string
	settingsDevicesSet bool

	connectRelayDraft   string
	connectSecretDraft  string
	connectDraftsLoaded bool
	connectAdvanced     bool
	connectStatus       engine.ConnectStatus
	connectPeers        []daemon.PeerRecord
	connectErr          string
	connectBusy         bool
	connectQR           *ui.Bitmap
	connectQRURL        string
	connectInviteExpiry time.Time
	connectInviteTimer  *time.Timer
	connectInviteGen    uint64
	confirmPeerRevokeFn func(name string) bool
	aiCfgDraft          config.AIConfig
	aiNeverUploadCSV    string
	aiSavedSnapshot     config.AIConfig
	aiSavedNeverUpload  string

	s3Config      s3prov.Config
	s3Credentials s3prov.Credentials
	s3Preset      string
	s3R2Advanced  bool
	s3R2Temporary bool
	s3Task        *s3Task

	// v0.3 Add Remote Host modal state
	addHostOpen             bool
	addHostMode             string // "add" | "edit"
	addHostKind             string // "daemon" | "ssh" | "s3"
	addHostIsRelay          bool
	addHostFromSettings     bool
	addHostEditID           provider.HostID
	addHostName             string
	addHostEndpoint         string
	addHostCode             string
	addHostSSHUser          string
	addHostSSHKey           string
	addHostSSHPass          string
	addHostSSHRoot          string
	addHostSSHHasPassword   bool
	addHostSSHClearPass     bool
	addHostS3HasCredentials bool
	addHostErr              string
	addHostBusy             bool
	addHostPickingKey       bool
	confirmHostRemovalFn    func(name string) bool
	pickSSHKeyFn            func(defaultPath string) (string, error)

	// Keyboard shortcuts cheat sheet modal
	shortcutsOpen  bool
	shortcutsQuery string

	// Configurable keyboard shortcuts
	keymap                  *shortcut.Keymap
	shortcutFilter          string
	shortcutRecordingAction string
	shortcutRecordingSlot   int
	shortcutErr             error
	shortcutErrAction       string
	shortcutErrSlot         int
	shortcutPageErr         error
	onShortcutCapture       func(bool)
	onGlobalShortcutChange  func(string) error

	// Top-left device selector, interaction tracking, and multi-window support
	chromePlatform    string // defaults to runtime.GOOS ("darwin" | "linux" | "windows")
	initialHostID     provider.HostID
	initialDir        string
	windowInteracted  bool
	deviceMenuOpen    bool
	openWindowFn      func(hostID provider.HostID, startDir string)
	closeWindowFn     func()
	onPrefsChanged    func()
	unsubIndexSync    func()
	unsubIndexStatus  func()
	unsubHostChange   func()
	unsubConnect      func()
	unsubPreviewSaved func()
	unsubTheme        func()
	unsubUpdater      func()

	// Dedicated active-directory real-time fsnotify watcher (works at any depth)
	dirWatcher *index.DirWatcher

	// Optional hooks used in tests to control async Tree Mode / AI Category / Directory loading & OS launch
	treeLoadAsyncFn     func(fn func())
	categoryLoadAsyncFn func(fn func())
	dirLoadAsyncFn      func(fn func())
	openPathFn          func(path string) error
	launchAppFn         func(path string) error

	// Startup optimization, skeleton loading state & instrumentation
	deferredInit     bool
	favoritesLoading bool
	catsLoading      bool
	catsHostID       provider.HostID
	firstFrameFired  bool
	onFirstFrame     func()
	onStartupTiming  func(stage string, dur time.Duration)

	// macOS Full Disk Access onboarding
	macPermission        *macOSPermissionProvider
	macPermissionStatus  macOSPermissionStatus
	macPermissionErr     string
	macPermissionChecked bool
	macPermissionBusy    bool
	macPermissionOpen    bool

	// macOS iCloud Drive state, sync ops, enable modal, and safety modals
	icloudStatus           icloud.Status
	icloudDetectFn         func(home, platformOS string) icloud.Status
	icloudOpenSettingsFn   func() error
	icloudOps              icloud.SyncOps
	icloudAsyncFn          func(fn func())
	icloudDownloading      map[string]bool
	icloudEnableOpen       bool
	icloudEnableBusy       bool
	icloudEnableState      string // "" | "denied" | "unavailable"
	icloudEnableTargetTab  *Tab
	icloudEnableTargetPath string
	icloudEnableTargetFile string
	icloudEnableOpenNewTab bool
	icloudSettingsErr      string // "" | "denied" | "unavailable"
	icloudDeleteOpen       bool
	icloudDeleteTab        *Tab
	icloudDeleteEntries    []provider.Entry
	icloudStubGuardOpen    bool
	icloudStubGuardTab     *Tab
	icloudStubGuardEntry   provider.Entry
	icloudStubGuardAction  string // "rename" | "copy"

	// Inline status bar feedback
	statusNote string
}

func NewApp(eng *engine.Engine, startDir string) *App {
	return NewAppForHost(eng, provider.LocalHostID, startDir)
}

// NewAppForHost initializes a Sonar window bound to a specific host (defaulting to LocalHostID),
// synchronously loading the initial directory and categories (ideal for deterministic tests).
func NewAppForHost(eng *engine.Engine, hostID provider.HostID, startDir string) *App {
	return newAppForHost(eng, hostID, startDir, false)
}

// NewAppForHostDeferred initializes a Sonar window immediately without blocking on filesystem
// listing or SQLite category counts; AttachWindow triggers background loading after the window opens.
func NewAppForHostDeferred(eng *engine.Engine, hostID provider.HostID, startDir string) *App {
	return newAppForHost(eng, hostID, startDir, true)
}

func newAppForHost(eng *engine.Engine, hostID provider.HostID, startDir string, deferLoad bool) *App {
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
	startDir = cleanPathForHost(hostID, startDir)

	themeMode := config.NormalizeThemeMode(eng.Config.Theme)
	p := theme.Resolve(themeMode, true)
	tr := i18n.New(eng.Config.Language)
	eng.Preview.SetTheme(p.Name)
	eng.Preview.SetLang(tr.Lang())
	a := &App{
		eng:            eng,
		themeMode:      themeMode,
		palette:        p,
		uiTheme:        theme.MyGoTheme(p),
		tr:             tr,
		sidebarWidth:   224,
		showSidebar:    true,
		showPreview:    true,
		vimMode:        eng.Config.VimMode,
		showHidden:     eng.Config.ShowHidden,
		homeDir:        home,
		chromePlatform: runtime.GOOS,
		initialHostID:  hostID,
		initialDir:     startDir,
		settingsTab:    SettingsTabGeneral,
		thumbs:         NewThumbCache(360, nil),
		appNames:       newAppNameCache(defaultAppNameCacheCap, nil),
		deferredInit:   deferLoad,
		macPermission:  newMacOSPermissionProvider(),
	}
	a.keymap = shortcut.NewKeymap(eng.Config.Shortcuts, eng.Config.GlobalShortcut)
	a.unsubHostChange = eng.AddOnHostChange(a.handleHostChange)
	a.unsubConnect = eng.AddOnConnectChange(func(status connectivity.HostStatus) {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.refreshSettingsConnect()
			a.win.Invalidate()
		})
	})

	var pendingICloudStart string
	if a.shouldInterceptICloudPath(hostID, startDir) {
		pendingICloudStart = startDir
		if home != "" {
			startDir = filepath.Clean(home)
		} else {
			startDir = "/"
		}
		a.initialDir = startDir
	}

	first := a.newWorkspaceTab(hostID, startDir)
	a.tabs = []*Tab{first}
	a.activeTab = 0
	if pendingICloudStart != "" {
		a.openICloudEnableModal(first, pendingICloudStart, "", false)
	}

	if deferLoad {
		a.favorites = initialFavorites(home)
		a.favoritesLoading = true
		a.cats = store.BuiltinCategories()
		a.catsLoading = true
		a.catsHostID = hostID
		first.DirLoading = true
		first.DirSkeleton = true
		return a
	}

	a.refreshICloudStatus()
	a.favorites = resolveFavorites(home, a.snapshotFavoritesConfig())
	a.refreshCategories()
	a.loadTab(first)
	return a
}

// CanvasBackgroundHex returns the current palette's canvas color as a CSS hex string
// for setting the native window background before the first frame renders.
func (a *App) CanvasBackgroundHex() string {
	return a.palette.CanvasHex
}

// SetOnFirstFrame registers a one-shot callback invoked on the first UI View render.
func (a *App) SetOnFirstFrame(fn func()) {
	a.onFirstFrame = fn
}

// SetOnStartupTiming registers a callback for recording async startup stage durations.
func (a *App) SetOnStartupTiming(fn func(stage string, dur time.Duration)) {
	a.onStartupTiming = fn
}

// SetOpenWindowHandler configures the callback used to open another device in a new OS window.
func (a *App) SetOpenWindowHandler(fn func(hostID provider.HostID, startDir string)) {
	a.openWindowFn = fn
}

// SetCloseWindowHandler overrides how this App closes its OS window (primarily for tests).
func (a *App) SetCloseWindowHandler(fn func()) {
	a.closeWindowFn = fn
}

// SetOnPrefsChanged configures a callback notified when shared settings (theme/language/AI/device-switch/shortcuts) change.
func (a *App) SetOnPrefsChanged(fn func()) {
	a.onPrefsChanged = fn
}

func (a *App) notifyPrefsChanged() {
	if a.onPrefsChanged != nil {
		a.onPrefsChanged()
	}
}

// ThemeSourceForMode maps a Sonar theme mode to MyGo's native ThemeSource.
func ThemeSourceForMode(mode string) mygo.ThemeSource {
	switch config.NormalizeThemeMode(mode) {
	case config.ThemeDark:
		return mygo.ThemeDark
	case config.ThemeLight:
		return mygo.ThemeLight
	default:
		return mygo.ThemeSystem
	}
}

// SetSystemDarkProvider injects a custom OS dark-mode detector (primarily for tests) and refreshes if following system.
func (a *App) SetSystemDarkProvider(fn func() bool) {
	a.systemDarkFn = fn
	a.applyResolvedTheme()
}

func (a *App) isSystemDark() bool {
	if a.systemDarkFn != nil {
		return a.systemDarkFn()
	}
	if a.win != nil {
		return mygo.Theme.IsDark()
	}
	return true
}

// ThemeMode returns the active normalized theme mode ("system" | "dark" | "light").
func (a *App) ThemeMode() string {
	return config.NormalizeThemeMode(a.themeMode)
}

// SetThemeMode switches the theme preference ("system" | "dark" | "light"), persists it, and updates previews.
func (a *App) SetThemeMode(mode string) {
	norm := config.NormalizeThemeMode(mode)
	a.themeMode = norm
	a.eng.Config.Theme = norm
	if a.win != nil {
		mygo.Theme.SetSource(ThemeSourceForMode(norm))
	}
	a.applyResolvedTheme()
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

// RefreshSystemTheme re-resolves the palette when OS appearance changes under "system" mode.
func (a *App) RefreshSystemTheme() {
	if a.ThemeMode() == config.ThemeSystem {
		a.applyResolvedTheme()
	}
}

func (a *App) applyResolvedTheme() {
	resolved := theme.Resolve(a.ThemeMode(), a.isSystemDark())
	changed := resolved.Name != a.palette.Name || a.uiTheme == nil
	a.palette = resolved
	a.uiTheme = theme.MyGoTheme(resolved)
	a.eng.Preview.SetTheme(resolved.Name)
	if changed {
		a.refreshAllPreviewThemes()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

// SyncFromConfig pulls updated shared preferences (theme, language, AI) into this window.
func (a *App) SyncFromConfig() {
	apply := func() {
		a.refreshShortcutKeymap()
		a.themeMode = config.NormalizeThemeMode(a.eng.Config.Theme)
		a.applyResolvedTheme()

		newTR := i18n.New(a.eng.Config.Language)
		if newTR.Lang() != a.tr.Lang() {
			a.tr = newTR
			a.eng.Preview.SetLang(newTR.Lang())
			a.cancelQuickSearch()
			for _, tab := range a.tabs {
				if tab.CategoryID != "" {
					tab.CategoryLbl = a.categoryDisplayName(tab.CategoryID)
				} else {
					a.applyFilterAndSort(tab)
				}
			}
			a.refreshAllPreviewLanguages()
		}
		if a.settingsOpen && !a.isAIDraftDirty() {
			a.loadAIDraftFromEngine()
		}
		a.applyGitAutoTreeToOpenTabs(a.eng.Config.GitAutoTree)
		a.applyImageAutoGridToOpenTabs(a.eng.Config.ImageAutoGrid)
		a.rebuildFavoritesFromConfig()
		if a.effectivePlatform() == "darwin" {
			if !a.icloudEnabled() {
				a.icloudStatus = icloud.Status{}
				a.icloudSettingsErr = ""
				a.evictOpenICloudTabsAndPreviews()
			} else if !a.icloudStatus.Available {
				a.refreshICloudStatus()
			}
		}
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	if a.win != nil {
		a.win.Update(apply)
		return
	}
	apply()
}

// SetChromePlatform overrides the platform window-chrome layout ("darwin", "linux", "windows")
// for testing and cross-platform visual snapshots.
func (a *App) SetChromePlatform(platform string) {
	if platform != "" {
		a.chromePlatform = platform
		a.refreshICloudStatus()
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
	if a.closeWindowFn != nil {
		a.closeWindowFn()
		return
	}
	if w := a.win; w != nil {
		// Defer native close out of any active View frame so widgets finish laying out cleanly.
		go w.Close()
	}
}

func (a *App) openNewTab() {
	cur := a.curTab()
	if cur == nil {
		return
	}
	a.markWindowInteracted()
	cur.stopS3SearchPage()
	t := a.newWorkspaceTab(cur.HostID, cur.Dir)
	a.tabs = append(a.tabs, t)
	a.activeTab = len(a.tabs) - 1
	a.loadTab(t)
}

// OpenNewTab opens a new workspace tab in this window (safe to call from OS menu handlers).
func (a *App) OpenNewTab() {
	if a.win != nil {
		a.win.Update(a.openNewTab)
		return
	}
	a.openNewTab()
}

func (a *App) closeActiveTabOrWindow() {
	if len(a.tabs) > 1 {
		a.closeWorkspaceTab(a.activeTab)
		return
	}
	a.closeWindow()
}

// CloseActiveTabOrWindow closes the active workspace tab, or closes the window when only one tab remains.
func (a *App) CloseActiveTabOrWindow() {
	if a.win != nil {
		a.win.Update(a.closeActiveTabOrWindow)
		return
	}
	a.closeActiveTabOrWindow()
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
	if t := a.curTab(); t != nil && t.HostID != "" {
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
		return cleanPathForHost(hostID, p.HomeDir())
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
	if len(a.tabs) != 1 {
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
	return cleanPathForHost(t.HostID, t.Dir) == a.initialDir
}

// DeviceSwitchMode returns the active normalized device switching policy.
func (a *App) DeviceSwitchMode() string {
	return config.NormalizeDeviceSwitchMode(a.eng.Config.DeviceSwitchMode)
}

// SetDeviceSwitchMode updates and persists the device switching policy.
func (a *App) SetDeviceSwitchMode(mode string) {
	a.eng.Config.DeviceSwitchMode = config.NormalizeDeviceSwitchMode(mode)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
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
	targetDir = cleanPathForHost(hostID, targetDir)

	t := a.curTab()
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
	a.eng.Preview.SetLang(a.tr.Lang())
	a.cancelQuickSearch()
	for _, tab := range a.tabs {
		if tab.CategoryID != "" {
			tab.CategoryLbl = a.categoryDisplayName(tab.CategoryID)
		} else {
			a.applyFilterAndSort(tab)
		}
	}
	a.statusNote = a.t("note.lang_switched")
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	a.refreshAllPreviewLanguages()
}

func (a *App) toggleLanguage() {
	a.SetLanguage(a.tr.ToggleLang())
}

func (a *App) saveConfigAsync() {
	if !a.persistCfg {
		return
	}
	a.eng.Config.Theme = a.ThemeMode()
	a.eng.Config.DeviceSwitchMode = a.DeviceSwitchMode()
	a.eng.Config.VimMode = a.vimMode
	a.eng.Config.ShowHidden = a.showHidden
	cfgCopy := *a.eng.Config
	cfgCopy.Favorites = slices.Clone(a.eng.Config.Favorites)
	cfgCopy.Shortcuts = cloneShortcuts(a.eng.Config.Shortcuts)
	go func() {
		_ = config.Save(&cfgCopy)
	}()
}

// AttachWindow binds the live MyGo Window and initializes watchers and preview WebViews.
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	if win == nil {
		return
	}
	a.thumbs.SetOnReady(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.thumbs.SetFileIconLoader(mygo.Shell.FileIcon)
	if a.appNames != nil {
		a.appNames.SetOnReady(func() {
			if a.win != nil {
				a.win.Update(func() {
					if t := a.curTab(); t != nil && t.CategoryID == "" {
						a.applyFilterAndSort(t)
					}
				})
			}
		})
	}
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
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.refreshCategoriesAsync()
			a.refreshLiveLocalTabs()
			a.refreshNativeTagsFromIndex()
			if a.quickOpen && !a.quickSearching && a.quickScanDir == "" {
				a.runQuickSearch()
			}
		})
	})
	if a.unsubIndexStatus != nil {
		a.unsubIndexStatus()
	}
	a.unsubIndexStatus = a.eng.AddOnIndexStatus(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	if a.unsubPreviewSaved != nil {
		a.unsubPreviewSaved()
	}
	if a.unsubPreviewToolbar != nil {
		a.unsubPreviewToolbar()
	}
	a.unsubPreviewToolbar = a.eng.Preview.AddOnToolbarChanged(func(string) {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.unsubPreviewSaved = a.eng.Preview.AddOnSaved(func(hostID provider.HostID, path string) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = a.tf("note.saved", filepath.Base(path))
				a.reloadVisibleTabs()
			})
		}
	})
	a.eng.Preview.SetOnOpenExternal(func(rawURL string) {
		_ = mygo.Shell.OpenExternal(rawURL)
	})
	a.eng.Preview.SetOnOpenRelative(func(hostID provider.HostID, absPath string) {
		if a.win == nil {
			return
		}
		if ent, ok := a.statEntryForPreview(hostID, absPath); ok {
			a.win.Update(func() {
				a.openFileInNewPreviewTab(ent)
			})
		}
	})
	a.eng.Preview.SetOnPickExtractDir(func(defaultDir, name string) (string, bool) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             a.tf("preview.extract_pick_title", name),
			DefaultPath:       defaultDir,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return "", false
		}
		return paths[0], true
	})
	a.eng.Preview.SetOnExtracted(func(destDir string, count int) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = a.tf("note.extracted", count, filepath.Base(destDir))
				a.reloadVisibleTabs()
			})
		}
	})
	if a.unsubTheme != nil {
		a.unsubTheme()
	}
	mygo.Theme.SetSource(ThemeSourceForMode(a.themeMode))
	a.applyResolvedTheme()
	a.unsubTheme = mygo.Theme.OnUpdated(func() {
		if a.win != nil {
			a.win.Update(func() {
				a.RefreshSystemTheme()
			})
		}
	})
	if a.unsubUpdater != nil {
		a.unsubUpdater()
		a.unsubUpdater = nil
	}
	if a.eng != nil && a.eng.Updater != nil {
		a.unsubUpdater = a.eng.Updater.Subscribe(func(updater.State) {
			if a.win != nil {
				a.win.Invalidate()
			}
		})
	}
	a.updateWindowTitle()
	if cur := a.curTab(); cur != nil && cur.HostID != provider.LocalHostID {
		a.refreshRemoteHostMetadataAsync(cur.HostID)
	}
	if a.deferredInit {
		a.deferredInit = false
		a.startDeferredInit()
		return
	}
	a.syncPreview()
}

func (a *App) startDeferredInit() {
	first := a.curTab()
	if first == nil {
		return
	}
	hostID := first.HostID
	dir := first.Dir
	home := a.homeDir
	favSnap := a.snapshotFavoritesConfig()
	icloudEnabled := a.icloudEnabled()

	// 1. Load favorites, optional iCloud Drive status (only when explicitly enabled), and initial directory off the UI thread so the window shows immediately.
	go func() {
		t0 := time.Now()
		favs := resolveFavorites(home, favSnap)
		var icStatus icloud.Status
		if icloudEnabled {
			icStatus = a.detectICloudStatus()
		}
		var entries []provider.Entry
		var listErr error
		var next string
		if p, ok := a.eng.Registry.Get(hostID); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			entries, next, listErr = listDirectoryPage(ctx, p, dir, "")
			cancel()
		} else {
			listErr = fmt.Errorf("%s", a.t("note.host_unavailable"))
		}
		if a.onStartupTiming != nil {
			a.onStartupTiming("initial_dir_load", time.Since(t0))
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if icloudEnabled {
				a.applyDetectedICloudStatus(icStatus)
			}
			if a.favoritesLoading {
				a.favorites = favs
				a.favoritesLoading = false
			}
			if first.HostID != hostID || first.Dir != dir || first.CategoryID != "" || !first.DirLoading {
				return
			}
			first.DirLoading = false
			first.DirSkeleton = false
			if listErr != nil {
				first.ErrMsg = listErr.Error()
				first.Entries = nil
				first.Filtered = nil
				first.TreeRows = nil
				a.clearDirTraits(first)
				a.applyAutoViewMode(first)
				return
			}
			first.ErrMsg = ""
			first.Entries = entries
			first.s3Next = next
			a.setDirTraits(first, entries)
			a.applyAutoViewMode(first)
			a.applyFilterAndSort(first)
			a.syncActiveDirWatches()
			if first == a.curTab() {
				a.syncPreview()
			}
		})
	}()

	// 2. Load live SQLite category counts asynchronously without blocking the first frame.
	go func() {
		t0 := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cats, err := a.eng.Store.ListCategoriesForHost(ctx, string(hostID))
		cancel()
		if a.onStartupTiming != nil {
			a.onStartupTiming("categories_load", time.Since(t0))
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.activeCategoryHostID() != string(hostID) {
				return
			}
			a.catsLoading = false
			if err == nil {
				a.cats = cats
				a.syncOpenCategoryTotals()
			}
		})
	}()
}

// OpenQuickJump opens the fuzzy search overlay (callable from global hotkey or tray menu).
func (a *App) OpenQuickJump() {
	if a.win != nil {
		a.win.Update(func() {
			a.openQuickJump()
		})
		a.win.Show()
		a.win.Focus()
		return
	}
	a.openQuickJump()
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
	a.cancelQuickSearch()
	if a.s3Task != nil {
		a.s3Task.cancel()
	}
	if a.unsubIndexSync != nil {
		a.unsubIndexSync()
		a.unsubIndexSync = nil
	}
	if a.unsubIndexStatus != nil {
		a.unsubIndexStatus()
		a.unsubIndexStatus = nil
	}
	if a.unsubHostChange != nil {
		a.unsubHostChange()
		a.unsubHostChange = nil
	}
	if a.unsubConnect != nil {
		a.unsubConnect()
		a.unsubConnect = nil
	}
	if a.connectInviteTimer != nil {
		a.connectInviteTimer.Stop()
		a.connectInviteTimer = nil
	}
	a.cancelQuickSearch()
	for _, tab := range a.tabs {
		if tab != nil {
			tab.resetDirLoading()
			tab.resetCategoryLoading()
			tab.resetTreeState()
		}
	}
	if a.unsubPreviewSaved != nil {
		a.unsubPreviewSaved()
		a.unsubPreviewSaved = nil
	}
	if a.unsubTheme != nil {
		a.unsubTheme()
		a.unsubTheme = nil
	}
	if a.unsubUpdater != nil {
		a.unsubUpdater()
		a.unsubUpdater = nil
	}
	if a.dirWatcher != nil {
		_ = a.dirWatcher.Close()
		a.dirWatcher = nil
	}
	a.thumbs.SetFileIconLoader(nil)
	a.thumbs.SetOnReady(nil)
	if a.appNames != nil {
		a.appNames.Close()
	}
	a.destroyAllPreviewWebViews()
	a.win = nil
}

func (a *App) curTab() *Tab {
	if a.activeTab < 0 || a.activeTab >= len(a.tabs) {
		a.activeTab = 0
	}
	return a.tabs[a.activeTab]
}

func (a *App) reloadVisibleTabs() {
	a.refreshTabPreserveSelection(a.curTab())
}

// refreshLiveLocalTabs auto-refreshes visible local directories on real-time fsnotify index updates
// without disturbing the user's current selection or active path input.
func (a *App) refreshLiveLocalTabs() {
	t := a.curTab()
	if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.DirLoading {
		return
	}
	a.refreshTabPreserveSelection(t)
}

func (a *App) refreshDirsIfVisible(dirs []string) {
	dirty := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		dirty[filepath.Clean(d)] = true
	}
	t := a.curTab()
	if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.DirLoading {
		return
	}
	rootDirty := dirty[filepath.Clean(t.Dir)]
	if !rootDirty && a.icloudStatus.Available && icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, t.Dir) && dirty[filepath.Clean(a.icloudStatus.MobileDocsDir)] {
		rootDirty = true
	}
	var dirtyExpanded map[string]bool
	if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
		for exp := range t.TreeExpanded {
			if dirty[exp] {
				if dirtyExpanded == nil {
					dirtyExpanded = make(map[string]bool)
				}
				dirtyExpanded[exp] = true
			}
		}
	}
	if rootDirty {
		a.refreshTabPreserveSelection(t)
		return
	}
	if len(dirtyExpanded) > 0 {
		a.refreshExpandedTreeDirs(t, dirtyExpanded)
		a.syncPreview()
	}
}

func (a *App) syncActiveDirWatches() {
	if a.dirWatcher == nil {
		return
	}
	var dirs []string
	if t := a.curTab(); t != nil && t.HostID == provider.LocalHostID && t.CategoryID == "" && t.Dir != "" {
		dirs = append(dirs, t.Dir)
		if a.icloudStatus.Available && icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, t.Dir) {
			dirs = append(dirs, a.icloudStatus.MobileDocsDir)
		}
		if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
			const maxWatchedExpanded = 64
			for exp := range t.TreeExpanded {
				if len(dirs) >= maxWatchedExpanded+1 {
					break
				}
				dirs = append(dirs, exp)
			}
		}
	}
	a.dirWatcher.SetDirs(dirs...)
}

func (a *App) refreshTabPreserveSelection(t *Tab) {
	if t == nil {
		return
	}
	if t.HostID != provider.LocalHostID {
		a.refreshRemoteHostMetadataAsync(t.HostID)
	}
	if isS3Host(t.HostID) && t.CategoryID == "" && (a.win != nil || a.dirLoadAsyncFn != nil) {
		a.loadDirAsync(t, t.HostID, t.Dir, "")
		return
	}
	wasLoading := t.DirLoading
	var prevPath string
	if !wasLoading {
		if ent, ok := a.selectedEntry(t); ok {
			prevPath = ent.Path
		}
	}
	a.loadTabInternal(t, wasLoading)
	if a.effectiveViewMode(t) == ViewTree {
		a.refreshExpandedTreeDirs(t, nil)
	}
	if prevPath != "" {
		a.selectPathInTab(t, prevPath)
	}
	a.pruneSelectionSet(t)
	if t == a.curTab() {
		a.syncPreview()
	}
}

func (a *App) activeCategoryHostID() string {
	if t := a.curTab(); t != nil && t.HostID != "" {
		return string(t.HostID)
	}
	if a.initialHostID != "" {
		return string(a.initialHostID)
	}
	return string(provider.LocalHostID)
}

func (a *App) hostSupportsAICategories(hostID provider.HostID) bool {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	p, ok := a.eng.Registry.Get(hostID)
	return ok && p.Capabilities().AISearch
}

func (a *App) compactDisplayPath(hostID provider.HostID, fullPath string) string {
	if fullPath == "" {
		return ""
	}
	if isS3Host(hostID) {
		return s3prov.DisplayPath(fullPath)
	}
	if hostID == provider.LocalHostID && a.icloudStatus.Available {
		if compact, ok := icloud.CompactDisplayPath(a.icloudStatus.MobileDocsDir, fullPath, a.icloudDriveLabel(), a.currentLang()); ok {
			return compact
		}
	}
	clean := cleanPathForHost(hostID, fullPath)
	home := a.hostHomeDir(hostID)
	if home != "" {
		cleanHome := cleanPathForHost(hostID, home)
		if samePathForHost(hostID, clean, cleanHome) {
			return "~"
		}
		if hostID != provider.LocalHostID && favorites.LooksLikeWindowsPath(cleanHome) {
			prefix := cleanHome
			if !strings.HasSuffix(prefix, `\`) {
				prefix += `\`
			}
			if len(clean) >= len(prefix) && strings.EqualFold(clean[:len(prefix)], prefix) {
				return "~" + `\` + clean[len(prefix):]
			}
		} else {
			sep := "/"
			if hostID == provider.LocalHostID {
				sep = string(os.PathSeparator)
			}
			if strings.HasPrefix(clean, cleanHome+sep) {
				return "~" + clean[len(cleanHome):]
			}
		}
	}
	return clean
}

func (a *App) compactParentPath(hostID provider.HostID, fullPath string) string {
	if fullPath == "" {
		return ""
	}
	return a.compactDisplayPath(hostID, dirPathForHost(hostID, fullPath))
}

func (a *App) refreshCategories() {
	hostID := provider.HostID(a.activeCategoryHostID())
	a.catsHostID = hostID
	if !a.hostSupportsAICategories(hostID) {
		a.cats = nil
		a.catsLoading = false
		return
	}
	cats, err := a.eng.Store.ListCategoriesForHost(context.Background(), string(hostID))
	if err == nil {
		a.cats = cats
		a.syncOpenCategoryTotals()
	}
}

func (a *App) refreshCategoriesAsync() {
	hostID := provider.HostID(a.activeCategoryHostID())
	if !a.hostSupportsAICategories(hostID) {
		a.cats = nil
		a.catsLoading = false
		a.catsHostID = hostID
		return
	}
	if a.catsHostID != hostID {
		a.cats = nil
		a.catsLoading = true
	}
	if a.win == nil {
		a.refreshCategories()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cats, err := a.eng.Store.ListCategoriesForHost(ctx, string(hostID))
		cancel()
		if err != nil || a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.activeCategoryHostID() != string(hostID) {
				return
			}
			prevCurTotal := -1
			cur := a.curTab()
			if cur != nil && cur.CategoryID != "" {
				prevCurTotal = cur.CategoryTotal
			}
			a.cats = cats
			a.catsHostID = hostID
			a.catsLoading = false
			a.syncOpenCategoryTotals()
			if cur != nil && cur.CategoryID != "" && !cur.nativeTagView() && !cur.CategoryLoading && !cur.CategoryLoadingMore &&
				strings.TrimSpace(cur.FilterText) == "" && prevCurTotal >= 0 && cur.CategoryTotal != prevCurTotal {
				a.loadCategoryPage(cur, false, false)
			}
		})
	}()
}

func (a *App) syncOpenCategoryTotals() {
	a.cancelQuickSearch()
	for _, tab := range a.tabs {
		if tab != nil && tab.CategoryID != "" && !tab.nativeTagView() && strings.TrimSpace(tab.FilterText) == "" {
			tab.CategoryTotal = a.categoryTotalCount(tab.CategoryID)
		}
	}
}

func (a *App) categoryTotalCount(catID string) int {
	for _, c := range a.cats {
		if c.ID == catID {
			return c.Count
		}
	}
	return 0
}

func (a *App) folderSort(category bool) (SortField, bool) {
	if category && a.sortField == SortAdded {
		return SortName, false
	}
	return a.sortField, a.sortDesc
}

func (a *App) categorySortField() store.CategorySort {
	switch a.sortField {
	case SortSize:
		return store.CategorySortSize
	case SortModified:
		return store.CategorySortModified
	default:
		return store.CategorySortName
	}
}

func (t *Tab) resetDirLoading() {
	if t == nil {
		return
	}
	t.DirGen++
	t.s3Next = ""
	t.s3LoadingMore = false
	t.s3AutoPage = false
	t.s3PageErr = ""
	if t.dirCancel != nil {
		t.dirCancel()
		t.dirCancel = nil
	}
	if t.dirSkeletonTimer != nil {
		t.dirSkeletonTimer.Stop()
		t.dirSkeletonTimer = nil
	}
	t.DirLoading = false
	t.DirSkeleton = false
}

func (t *Tab) resetCategoryLoading() {
	if t == nil {
		return
	}
	t.CategoryGen++
	if t.categoryCancel != nil {
		t.categoryCancel()
		t.categoryCancel = nil
	}
	if t.categoryFilterTimer != nil {
		t.categoryFilterTimer.Stop()
		t.categoryFilterTimer = nil
	}
	if t.categorySkeletonTimer != nil {
		t.categorySkeletonTimer.Stop()
		t.categorySkeletonTimer = nil
	}
	t.CategoryLoading = false
	t.CategorySkeleton = false
	t.CategoryLoadingMore = false
	t.CategoryHasMore = false
	t.CategoryTotal = 0
}

func entriesFromStoreRecords(recs []store.FileRecord) []provider.Entry {
	entries := make([]provider.Entry, 0, len(recs))
	for _, r := range recs {
		entries = append(entries, provider.Entry{
			HostID:          provider.HostID(r.HostID),
			Path:            r.Path,
			Name:            r.Name,
			Ext:             r.Ext,
			IsDir:           r.IsDir,
			Size:            r.Size,
			ModTime:         time.Unix(0, r.ModTimeNs),
			MimeType:        r.MimeType,
			Category:        r.CategoryID,
			Tags:            r.Tags,
			NativeTags:      r.NativeTags,
			NativeTagsKnown: r.NativeTagsKnown,
		})
	}
	return entries
}

func (a *App) loadCategoryPage(t *Tab, appendPage bool, resetScroll bool) {
	if t == nil || t.CategoryID == "" {
		return
	}
	if appendPage {
		if t.CategoryLoading || t.CategoryLoadingMore || !t.CategoryHasMore {
			return
		}
		t.CategoryLoadingMore = true
	} else {
		if t.categoryCancel != nil {
			t.categoryCancel()
			t.categoryCancel = nil
		}
		if t.categoryFilterTimer != nil {
			t.categoryFilterTimer.Stop()
			t.categoryFilterTimer = nil
		}
		if t.categorySkeletonTimer != nil {
			t.categorySkeletonTimer.Stop()
			t.categorySkeletonTimer = nil
		}
		t.CategoryGen++
		hadEntries := len(t.Filtered) > 0
		t.CategoryLoading = true
		t.CategoryLoadingMore = false
		t.CategoryHasMore = false
		if t.nativeTagView() {
			t.CategoryTotal = a.nativeTagCount(t.NativeTagKey)
		} else {
			t.CategoryTotal = a.categoryTotalCount(t.CategoryID)
		}
		t.ErrMsg = ""
		if !hadEntries || a.win == nil {
			t.CategorySkeleton = true
			if resetScroll {
				t.Entries = nil
				t.Filtered = nil
				t.TreeRows = nil
				t.SelectedIdx = 0
				t.AnchorIdx = 0
				t.clearSelection()
				t.ListState = ui.ListState{}
				t.GridState = ui.GridState{}
			}
		} else {
			t.CategorySkeleton = false
			catGen := t.CategoryGen
			catIDSnap := t.CategoryID
			t.categorySkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if t.CategoryGen != catGen || t.CategoryID != catIDSnap || !t.CategoryLoading {
						return
					}
					t.CategorySkeleton = true
				})
			})
		}
	}

	gen := t.CategoryGen
	catID := t.CategoryID
	hostID := string(t.HostID)
	if hostID == "" {
		hostID = a.activeCategoryHostID()
	}
	offset := 0
	if appendPage {
		offset = len(t.Entries)
	}
	_, sortDesc := a.folderSort(true)
	filter := strings.TrimSpace(t.FilterText)
	nativeKey := t.NativeTagKey
	loadPage := func(ctx context.Context) ([]store.FileRecord, bool, error) {
		if nativeKey != "" {
			res, err := a.eng.Store.FilesByNativeTagPage(ctx, store.NativeTagPageOptions{
				HostID:   hostID,
				TagKey:   nativeKey,
				Filter:   filter,
				SortBy:   a.categorySortField(),
				SortDesc: sortDesc,
				Offset:   offset,
				Limit:    categoryPageSize,
			})
			return res.Records, res.HasMore, err
		}
		res, err := a.eng.Store.FilesByCategoryPage(ctx, store.CategoryPageOptions{
			HostID:     hostID,
			CategoryID: catID,
			Filter:     filter,
			SortBy:     a.categorySortField(),
			SortDesc:   sortDesc,
			Offset:     offset,
			Limit:      categoryPageSize,
		})
		return res.Records, res.HasMore, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	if !appendPage {
		t.categoryCancel = cancel
	}

	applyResult := func(records []store.FileRecord, hasMore bool, err error) {
		cancel()
		if t.CategoryGen != gen || t.CategoryID != catID {
			return
		}
		if !appendPage {
			t.categoryCancel = nil
			if t.categorySkeletonTimer != nil {
				t.categorySkeletonTimer.Stop()
				t.categorySkeletonTimer = nil
			}
		}
		t.CategoryLoading = false
		t.CategorySkeleton = false
		t.CategoryLoadingMore = false
		if err != nil {
			if ctx.Err() == context.Canceled {
				return
			}
			if !appendPage {
				t.ErrMsg = err.Error()
				t.Entries = nil
				t.Filtered = nil
				t.TreeRows = nil
			} else {
				a.statusNote = a.tf("pane.error_prefix", err.Error())
			}
			return
		}

		pageEntries := entriesFromStoreRecords(records)
		if appendPage {
			if len(pageEntries) > 0 {
				existing := make(map[string]struct{}, len(t.Entries))
				for _, e := range t.Entries {
					existing[string(e.HostID)+"\x00"+e.Path] = struct{}{}
				}
				for _, e := range pageEntries {
					k := string(e.HostID) + "\x00" + e.Path
					if _, dup := existing[k]; dup {
						continue
					}
					existing[k] = struct{}{}
					t.Entries = append(t.Entries, e)
					t.Filtered = append(t.Filtered, e)
				}
			}
		} else {
			t.Entries = pageEntries
			t.Filtered = pageEntries
			if resetScroll {
				t.TreeRows = nil
				t.SelectedIdx = 0
				t.AnchorIdx = 0
				t.clearSelection()
				t.ListState = ui.ListState{}
				t.GridState = ui.GridState{}
			}
			if t.SelectedIdx >= len(t.Filtered) {
				t.SelectedIdx = max(0, len(t.Filtered)-1)
			}
		}

		t.CategoryHasMore = hasMore
		if filter == "" {
			if !hasMore {
				t.CategoryTotal = len(t.Filtered)
			} else if cnt := a.categoryTotalCountForTab(t); cnt > len(t.Filtered) {
				t.CategoryTotal = cnt
			} else {
				t.CategoryTotal = len(t.Filtered)
			}
		}
		if !appendPage && t == a.curTab() {
			a.syncPreview()
		}
	}

	if a.categoryLoadAsyncFn != nil {
		a.categoryLoadAsyncFn(func() {
			records, hasMore, err := loadPage(ctx)
			applyResult(records, hasMore, err)
		})
		return
	}

	if a.win != nil {
		go func() {
			records, hasMore, err := loadPage(ctx)
			if a.win != nil {
				a.win.Update(func() {
					applyResult(records, hasMore, err)
				})
			} else {
				cancel()
			}
		}()
		return
	}

	records, hasMore, err := loadPage(ctx)
	applyResult(records, hasMore, err)
}

func (a *App) loadMoreCategoryEntries(t *Tab) {
	a.loadCategoryPage(t, true, false)
}

func (a *App) scheduleCategoryFilter(t *Tab) {
	if t == nil || t.CategoryID == "" {
		return
	}
	if t.categoryFilterTimer != nil {
		t.categoryFilterTimer.Stop()
		t.categoryFilterTimer = nil
	}
	if a.win == nil || a.categoryLoadAsyncFn != nil {
		a.loadCategoryPage(t, false, true)
		return
	}
	catID := t.CategoryID
	gen := t.CategoryGen
	t.categoryFilterTimer = time.AfterFunc(120*time.Millisecond, func() {
		if a.win != nil {
			a.win.Update(func() {
				if t.CategoryID == catID && t.CategoryGen == gen {
					a.loadCategoryPage(t, false, true)
				}
			})
		}
	})
}

func (a *App) loadTab(t *Tab) {
	a.loadTabInternal(t, true)
}

func (a *App) loadTabInternal(t *Tab, resetView bool) {
	if t == nil {
		return
	}
	ctx := context.Background()
	t.resetDirLoading()
	t.ErrMsg = ""

	if t.CategoryID != "" {
		a.clearDirTraits(t)
		if resetView {
			t.resetTreeState()
			a.applyAutoViewMode(t)
		}
		a.loadCategoryPage(t, false, resetView)
		return
	}

	if resetView {
		t.resetTreeState()
	}

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.ErrMsg = a.t("note.host_unavailable")
		a.clearDirTraits(t)
		if resetView {
			a.applyAutoViewMode(t)
		}
		return
	}
	entries, next, err := listDirectoryPage(ctx, p, t.Dir, "")
	if err != nil {
		a.handleICloudDirError(t.HostID, t.Dir, err)
		t.ErrMsg = err.Error()
		t.Entries = nil
		t.Filtered = nil
		t.TreeRows = nil
		a.clearDirTraits(t)
		if resetView {
			a.applyAutoViewMode(t)
		}
		return
	}
	t.Entries = entries
	t.s3Next = next
	a.syncNativeTagsForEntries(ctx, t.HostID, entries)
	a.setDirTraits(t, entries)
	if resetView {
		a.applyAutoViewMode(t)
	}
	a.applyFilterAndSort(t)
	if t == a.curTab() {
		a.syncPreview()
	}
}

// loadDirAsync asynchronously lists dir on hostID with generation tracking and
// a ~120ms anti-flicker window so fast local SSD navigation replaces entries
// seamlessly while slow/remote directories smoothly transition into skeletons.
func (a *App) loadDirAsync(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	if t == nil {
		return
	}
	hadEntries := len(t.Filtered) > 0
	t.resetDirLoading()
	gen := t.DirGen
	t.ErrMsg = ""

	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		t.ErrMsg = a.t("note.host_unavailable")
		t.Entries = nil
		t.Filtered = nil
		t.TreeRows = nil
		a.clearDirTraits(t)
		t.resetTreeState()
		a.applyAutoViewMode(t)
		return
	}

	t.DirLoading = true
	if !hadEntries {
		t.DirSkeleton = true
	} else {
		t.DirSkeleton = false
		if a.win != nil {
			t.dirSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if t.DirGen != gen || !t.DirLoading {
						return
					}
					t.DirSkeleton = true
				})
			})
		} else {
			// Deterministic test mode with dirLoadAsyncFn: expose skeleton state immediately.
			t.DirSkeleton = true
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.dirCancel = cancel

	applyResult := func(entries []provider.Entry, next string, listErr error) {
		defer cancel()
		if t.DirGen != gen || t.HostID != hostID || t.Dir != dir || t.CategoryID != "" {
			return
		}
		t.dirCancel = nil
		if t.dirSkeletonTimer != nil {
			t.dirSkeletonTimer.Stop()
			t.dirSkeletonTimer = nil
		}
		t.DirLoading = false
		t.DirSkeleton = false
		t.resetTreeState()
		t.SelectedIdx = 0
		t.AnchorIdx = 0
		t.clearSelection()
		t.ListState = ui.ListState{}
		t.GridState = ui.GridState{}
		t.TreeState = ui.ListState{}

		if listErr != nil {
			if ctx.Err() == context.Canceled {
				return
			}
			a.handleICloudDirError(hostID, dir, listErr)
			t.ErrMsg = listErr.Error()
			t.Entries = nil
			t.Filtered = nil
			t.TreeRows = nil
			a.clearDirTraits(t)
			a.applyAutoViewMode(t)
			return
		}

		t.ErrMsg = ""
		t.Entries = entries
		t.s3Next = next
		a.syncNativeTagsForEntries(ctx, hostID, entries)
		a.setDirTraits(t, entries)
		a.applyAutoViewMode(t)
		a.applyFilterAndSort(t)
		if selectFile != "" {
			a.selectPathInTab(t, selectFile)
		}
		if !isS3Host(hostID) {
			a.eng.Search.RecordVisitAsync(hostID, t.Dir)
		}
		a.syncActiveDirWatches()
		if t == a.curTab() {
			a.syncPreview()
			a.continueS3Search(t)
		}
	}

	if a.dirLoadAsyncFn != nil {
		a.dirLoadAsyncFn(func() {
			entries, next, err := listDirectoryPage(ctx, p, dir, "")
			applyResult(entries, next, err)
		})
		return
	}

	go func() {
		entries, next, err := listDirectoryPage(ctx, p, dir, "")
		if a.win != nil {
			a.win.Update(func() {
				applyResult(entries, next, err)
			})
		} else {
			cancel()
		}
	}()
}

func (a *App) applyFilterAndSort(t *Tab) {
	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	out := make([]provider.Entry, 0, len(t.Entries))
	for _, e := range t.Entries {
		if !a.showHidden && e.IsHidden && q == "" {
			continue
		}
		if q != "" && !a.entryMatchesFilter(e, q) {
			continue
		}
		out = append(out, e)
	}

	a.sortEntries(out)

	t.Filtered = out
	if a.effectiveViewMode(t) == ViewTree {
		a.rebuildTreeRows(t)
		return
	}
	if t.SelectedIdx >= len(t.Filtered) {
		t.SelectedIdx = max(0, len(t.Filtered)-1)
	}
}

func (a *App) toggleSort(field SortField) {
	a.markWindowInteracted()
	t := a.curTab()
	currentField, currentDesc := a.folderSort(t != nil && t.CategoryID != "")
	a.sortField = field
	if currentField == field {
		a.sortDesc = !currentDesc
	} else {
		a.sortDesc = field == SortModified || field == SortSize || field == SortAdded
	}
	if t != nil && t.CategoryID != "" {
		a.loadCategoryPage(t, false, true)
		return
	}
	a.applyFilterAndSort(t)
}

func (a *App) navigateTo(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	a.markWindowInteracted()
	cleanDir := cleanPathForHost(hostID, dir)
	if a.shouldInterceptICloudPath(hostID, cleanDir) {
		a.openICloudEnableModal(t, cleanDir, selectFile, false)
		return
	}
	if t.HostID != hostID && (isS3Host(t.HostID) || isS3Host(hostID)) {
		t.BackStack, t.ForwardStack = nil, nil
	} else if t.Dir != "" && (t.Dir != cleanDir || t.HostID != hostID) && t.CategoryID == "" {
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
	previousHostID := t.HostID
	t.resetCategoryLoading()
	if isS3Host(t.HostID) || isS3Host(hostID) {
		t.resetTreeState()
	}
	t.HostID = hostID
	t.Dir = cleanPathForHost(hostID, dir)
	t.CategoryID = ""
	t.CategoryLbl = ""
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	if previousHostID != hostID && t == a.curTab() {
		a.refreshCategoriesAsync()
		if hostID != provider.LocalHostID {
			a.refreshRemoteHostMetadataAsync(hostID)
		}
	}
	if a.win != nil || a.dirLoadAsyncFn != nil {
		a.loadDirAsync(t, hostID, t.Dir, selectFile)
		return
	}
	t.SelectedIdx = 0
	t.AnchorIdx = 0
	t.clearSelection()
	a.loadTab(t)
	if selectFile != "" {
		a.selectPathInTab(t, selectFile)
	}
	if !isS3Host(hostID) {
		a.eng.Search.RecordVisitAsync(hostID, t.Dir)
	}
	a.syncActiveDirWatches()
	if t == a.curTab() {
		a.syncPreview()
	}
}

func (a *App) goBack(t *Tab) {
	if len(t.BackStack) == 0 {
		return
	}
	a.markWindowInteracted()
	prev := t.BackStack[len(t.BackStack)-1]
	if a.shouldInterceptICloudPath(t.HostID, prev) {
		a.openICloudEnableModal(t, prev, "", false)
		return
	}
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
	if a.shouldInterceptICloudPath(t.HostID, next) {
		a.openICloudEnableModal(t, next, "", false)
		return
	}
	t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
	if t.Dir != "" {
		t.BackStack = append(t.BackStack, t.Dir)
	}
	a.loadDirInternal(t, t.HostID, next, "")
}

func (a *App) navigateCategory(t *Tab, cat store.Category) {
	if t == nil || !a.hostSupportsAICategories(t.HostID) {
		return
	}
	a.markWindowInteracted()
	t.resetCategoryLoading()
	t.CategoryID = cat.ID
	t.CategoryLbl = a.tr.CategoryName(cat.ID, cat.Name)
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.CategoryTotal = cat.Count
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.SelectedIdx = 0
	t.AnchorIdx = 0
	t.clearSelection()
	a.syncActiveDirWatches()
	a.loadTab(t)
}

func (a *App) startPathEdit(t *Tab) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	disp := t.Dir
	if isS3Host(t.HostID) {
		disp = s3prov.DisplayPath(t.Dir)
	}
	hostHome := a.hostHomeDir(t.HostID)
	if disp == "" {
		disp = hostHome
	}
	if !isS3Host(t.HostID) && hostHome != "" {
		cleanDisp := cleanPathForHost(t.HostID, disp)
		cleanHome := cleanPathForHost(t.HostID, hostHome)
		if samePathForHost(t.HostID, cleanDisp, cleanHome) {
			disp = "~"
		} else if t.HostID != provider.LocalHostID && favorites.LooksLikeWindowsPath(cleanHome) {
			prefix := cleanHome
			if !strings.HasSuffix(prefix, `\`) {
				prefix += `\`
			}
			if len(cleanDisp) >= len(prefix) && strings.EqualFold(cleanDisp[:len(prefix)], prefix) {
				disp = `~\` + cleanDisp[len(prefix):]
			}
		} else {
			sep := "/"
			if t.HostID == provider.LocalHostID {
				sep = string(os.PathSeparator)
			}
			if strings.HasPrefix(cleanDisp, cleanHome+sep) {
				disp = "~" + cleanDisp[len(cleanHome):]
			}
		}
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
	if p, ok := a.s3Provider(t.HostID); ok {
		raw := t.PathInput
		a.submitS3DirectoryPath(t, p, raw)
		return
	}
	raw := strings.TrimSpace(t.PathInput)
	if raw == "" {
		a.cancelPathEdit(t)
		return
	}
	resolved := raw
	hostHome := a.hostHomeDir(t.HostID)
	if resolved == "~" {
		if hostHome != "" {
			resolved = hostHome
		}
	} else if (strings.HasPrefix(resolved, "~/") || strings.HasPrefix(resolved, `~\`)) && hostHome != "" {
		resolved = joinPathForHost(t.HostID, hostHome, resolved[2:])
	} else if !isAbsPathForHost(t.HostID, resolved) && t.Dir != "" {
		resolved = joinPathForHost(t.HostID, t.Dir, resolved)
	}
	resolved = cleanPathForHost(t.HostID, resolved)
	if a.shouldInterceptICloudPath(t.HostID, resolved) {
		t.PathEditing = false
		t.PathFocusReq = false
		t.PathErr = ""
		a.openICloudEnableModal(t, resolved, "", false)
		return
	}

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
		a.navigateTo(t, t.HostID, dirPathForHost(t.HostID, resolved), resolved)
	}
}

func (a *App) selectedEntry(t *Tab) (provider.Entry, bool) {
	if t == nil {
		return provider.Entry{}, false
	}
	if a.effectiveViewMode(t) == ViewTree {
		if len(t.TreeRows) == 0 || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.TreeRows) {
			return provider.Entry{}, false
		}
		if t.TreeRows[t.SelectedIdx].Kind != TreeRowEntry {
			return provider.Entry{}, false
		}
		return t.TreeRows[t.SelectedIdx].Entry, true
	}
	if len(t.Filtered) == 0 || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.Filtered) {
		return provider.Entry{}, false
	}
	return t.Filtered[t.SelectedIdx], true
}

func (a *App) toggleTheme() {
	if a.palette.Dark {
		a.SetThemeMode(config.ThemeLight)
	} else {
		a.SetThemeMode(config.ThemeDark)
	}
}

func (a *App) cancelQuickSearch() {
	a.stopQuickSearchTimer()
	a.quickPendingQ = a.quickQuery
	a.cancelInFlightQuickSearch()
}

func (a *App) cancelInFlightQuickSearch() {
	a.quickSearchGen++
	if a.quickSearchCancel != nil {
		a.quickSearchCancel()
		a.quickSearchCancel = nil
	}
	a.quickSearching = false
}

func (a *App) stopQuickSearchTimer() {
	a.quickSearchSched++
	if a.quickSearchTimer != nil {
		a.quickSearchTimer.Stop()
		a.quickSearchTimer = nil
	}
}

func (a *App) quickSearchDebounceDelay() time.Duration {
	if a.quickSearchDelay > 0 {
		return a.quickSearchDelay
	}
	if a.win == nil {
		return 0
	}
	return quickSearchDebounce
}

func (a *App) deliverQuickSearch(fn func()) {
	if a.quickSearchWake != nil {
		a.quickSearchWake(fn)
		return
	}
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// scheduleQuickSearch waits until typing pauses before running a query.
// A search on every keystroke flips the palette between the compact empty
// state and the result list. Headless tests keep the immediate path.
func (a *App) scheduleQuickSearch() {
	a.stopQuickSearchTimer()
	a.cancelInFlightQuickSearch()
	q := a.quickQuery
	a.quickPendingQ = q
	if a.quickResultsValid && a.quickScanDir == "" && q == a.quickResultsQ {
		return
	}
	delay := a.quickSearchDebounceDelay()
	if delay <= 0 {
		a.runQuickSearch()
		return
	}
	sched := a.quickSearchSched
	a.quickSearchTimer = time.AfterFunc(delay, func() {
		a.deliverQuickSearch(func() {
			if sched != a.quickSearchSched || !a.quickOpen || a.quickQuery != q {
				return
			}
			a.runQuickSearch()
		})
	})
}

func (a *App) openQuickJump() {
	a.quickOpen = true
	a.quickSelected = 0
	a.quickList.ScrollIntoView(0)
	a.runQuickSearch()
}

func (a *App) closeQuickJump() {
	a.quickOpen = false
	a.cancelQuickSearch()
}

func (a *App) moveQuickSelection(delta int) {
	if len(a.quickHits) == 0 {
		a.quickSelected = 0
		return
	}
	next := a.quickSelected + delta
	if next < 0 {
		next = 0
	} else if next >= len(a.quickHits) {
		next = len(a.quickHits) - 1
	}
	if next != a.quickSelected {
		a.quickSelected = next
		a.quickList.ScrollIntoView(a.quickSelected)
	}
}

func (a *App) runQuickSearch() {
	a.searchQuickJump("")
}

func (a *App) searchQuickJump(directory string) {
	a.stopQuickSearchTimer()
	q := a.quickQuery
	a.quickPendingQ = q
	a.cancelInFlightQuickSearch()
	gen := a.quickSearchGen
	a.quickScanDir, a.quickStatus = directory, ""
	a.quickSelected = 0
	a.quickList.ScrollIntoView(0)
	a.quickHits = nil
	a.quickResultsValid = false

	host := provider.LocalHostID
	t := a.curTab()
	if t != nil && t.HostID != "" {
		host = t.HostID
	}
	request := search.Request{HostID: host, Directory: directory, Query: q, Limit: 24}
	pq := search.ParseQuery(q)
	if pq.Mode == search.ModeHost {
		request.HostID = provider.LocalHostID
	}
	// On sources without an index, the quick palette can immediately filter
	// the entries already loaded in the directory. It never lists more here.
	var visible []search.Hit
	if directory == "" && pq.Terms != "" && (pq.Mode == search.ModeAll || pq.Mode == search.ModeDirsOnly) && t != nil && t.CategoryID == "" {
		fallback := host == provider.LocalHostID && !a.eng.Search.HasSystemSearch()
		if p, ok := a.eng.Registry.Get(host); ok && host != provider.LocalHostID {
			fallback = !p.Capabilities().SystemSearch
		}
		if fallback {
			for _, entry := range t.Entries {
				if pq.Mode == search.ModeDirsOnly && !entry.IsDir {
					continue
				}
				if a.entryMatchesFilter(entry, strings.ToLower(pq.Terms)) {
					visible = append(visible, search.Hit{HostID: host, Path: entry.Path, Name: entry.Name,
						DisplayPath: a.compactDisplayPath(host, entry.Path), IsDir: entry.IsDir, Size: entry.Size, NativeTags: entry.NativeTags})
					if len(visible) == request.Limit {
						break
					}
				}
			}
		}
	}

	apply := func(result search.Result) {
		if a.quickSearchGen != gen || !a.quickOpen {
			return
		}
		a.quickSearchCancel = nil
		a.quickSearching = false
		a.quickResultsQ = q
		a.quickResultsValid = true
		a.quickStatus = result.Status
		a.quickHits = result.Hits
		if result.Status == search.Unavailable && len(visible) > 0 {
			a.quickHits = visible
		}
		if a.quickSelected >= len(a.quickHits) {
			a.quickSelected = max(0, len(a.quickHits)-1)
		}
	}

	a.quickSearching = true
	ctx, cancel := context.WithCancel(context.Background())
	a.quickSearchCancel = cancel
	run := func() {
		defer cancel()
		var emit func([]search.Hit)
		if directory != "" {
			emit = func(batch []search.Hit) {
				a.deliverQuickSearch(func() {
					if a.quickSearchGen == gen && a.quickOpen && a.quickSearching {
						a.quickResultsQ = q
						a.quickHits = append(a.quickHits, batch...)
					}
				})
			}
		}
		result := a.eng.Search.Query(ctx, request, emit)
		a.deliverQuickSearch(func() { apply(result) })
	}

	switch {
	case a.quickSearchAsyncFn != nil:
		a.quickSearchAsyncFn(run)
	case a.win != nil:
		go run()
	default:
		run()
	}
}

func (a *App) effectivePlatform() string {
	if a.chromePlatform != "" {
		return a.chromePlatform
	}
	return runtime.GOOS
}

func isMacAppName(name string) bool {
	trimmed := strings.TrimRight(name, "/\\")
	return len(trimmed) > 4 && strings.EqualFold(filepath.Ext(trimmed), ".app")
}

func isMacAppBundle(ent provider.Entry) bool {
	return ent.IsDir && isMacAppName(ent.Name)
}

func isWindowsAppName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".exe", ".lnk", ".msi":
		return len(name) > len(ext)
	}
	return false
}

func isLinuxDesktopName(name string) bool {
	return len(name) > len(".desktop") && strings.EqualFold(filepath.Ext(name), ".desktop")
}

// isLocalMacApp reports whether ent is a local macOS .app application bundle directory.
func (a *App) isLocalMacApp(ent provider.Entry) bool {
	return a.effectivePlatform() == "darwin" && ent.HostID == provider.LocalHostID && isMacAppBundle(ent)
}

// isLocalWinApp reports whether ent is a local Windows executable, shortcut, or installer (.exe/.lnk/.msi).
func (a *App) isLocalWinApp(ent provider.Entry) bool {
	return a.effectivePlatform() == "windows" && ent.HostID == provider.LocalHostID && !ent.IsDir && isWindowsAppName(ent.Name)
}

// isLocalLinuxDesktopApp reports whether ent is a local Linux .desktop application entry.
func (a *App) isLocalLinuxDesktopApp(ent provider.Entry) bool {
	return a.effectivePlatform() == "linux" && ent.HostID == provider.LocalHostID && !ent.IsDir && isLinuxDesktopName(ent.Name)
}

// usesNativeFileIcon is limited to paths the macOS workspace can resolve locally.
// Cloud-only placeholders use vector file-type icons so icon resolution never triggers downloads.
func (a *App) usesNativeFileIcon(ent provider.Entry) bool {
	if ent.IsCloudOnly() {
		return false
	}
	return a.effectivePlatform() == "darwin" && ent.HostID == provider.LocalHostID && ent.Path != ""
}

func (a *App) launchLocalPath(path string) {
	if path == "" {
		return
	}
	if a.openPathFn != nil {
		_ = a.openPathFn(path)
		return
	}
	if a.win != nil {
		_ = mygo.Shell.OpenPath(path)
	}
}

func (a *App) launchDesktopEntry(path string) {
	if path == "" {
		return
	}
	if a.launchAppFn != nil {
		if err := a.launchAppFn(path); err == nil {
			return
		}
	} else if a.win != nil {
		if err := mygo.Shell.LaunchApp(mygo.InstalledApp{Path: path}); err == nil {
			return
		}
	}
	a.launchLocalPath(path)
}

func (a *App) openLocalEntryWithOS(ent provider.Entry) {
	if ent.HostID != provider.LocalHostID {
		return
	}
	if a.isLocalLinuxDesktopApp(ent) {
		a.launchDesktopEntry(ent.Path)
		return
	}
	a.launchLocalPath(ent.Path)
}

func (a *App) withCurrentQuickHit(hit search.Hit, use func(provider.Entry)) {
	fs, ok := a.eng.Registry.Get(hit.HostID)
	if !ok {
		a.statusNote = a.t("quick.stale")
		return
	}
	gen := a.quickSearchGen
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		entry, err := fs.Stat(ctx, hit.Path)
		a.deliverQuickSearch(func() {
			if a.quickSearchGen != gen || !a.quickOpen {
				return
			}
			if err != nil {
				a.statusNote = a.t("quick.stale")
				a.quickStatus = search.Partial
				a.quickHits = slices.DeleteFunc(a.quickHits, func(candidate search.Hit) bool {
					return candidate.HostID == hit.HostID && candidate.Path == hit.Path
				})
				a.quickSelected = min(a.quickSelected, max(0, len(a.quickHits)-1))
				return
			}
			a.closeQuickJump()
			use(entry)
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

func (a *App) activateQuickHit(hit search.Hit) {
	a.withCurrentQuickHit(hit, func(ent provider.Entry) {
		targetDir, selectPath := hit.Path, ""
		isApp := a.isMacChrome() && hit.HostID == provider.LocalHostID && isMacAppName(ent.Name)
		if !ent.IsDir || isApp {
			targetDir = dirPathForHost(hit.HostID, hit.Path)
			selectPath = hit.Path
		}
		a.navigateTo(a.curTab(), hit.HostID, targetDir, selectPath)
		a.eng.Search.RecordVisitAsync(hit.HostID, hit.Path)
	})
}

func (a *App) openEntry(t *Tab, ent provider.Entry) {
	a.markWindowInteracted()
	if a.isLocalMacApp(ent) {
		a.launchLocalPath(ent.Path)
		return
	}
	if ent.IsDir {
		a.navigateTo(t, ent.HostID, ent.Path, "")
		return
	}
	if !ent.IsDir && ent.HostID == provider.LocalHostID && a.entryCloudState(ent) != provider.CloudNone {
		a.downloadICloudEntry(t, ent, true)
		return
	}
	if isS3Host(ent.HostID) {
		a.openFileInNewPreviewTab(ent)
		return
	}
	a.openLocalEntryWithOS(ent)
}

func (a *App) openPackageContents(t *Tab, ent provider.Entry) {
	if !ent.IsDir {
		return
	}
	a.markWindowInteracted()
	a.navigateTo(t, ent.HostID, ent.Path, "")
}

func (a *App) openInNewTab(ent provider.Entry) {
	a.markWindowInteracted()
	if a.shouldInterceptICloudPath(ent.HostID, ent.Path) {
		dir := ent.Path
		sel := ""
		if !ent.IsDir {
			dir = dirPathForHost(ent.HostID, ent.Path)
			sel = ent.Path
		}
		a.openICloudEnableModal(a.curTab(), dir, sel, true)
		return
	}
	a.curTab().stopS3SearchPage()
	previousHostID := a.curTab().HostID
	dir := ent.Path
	sel := ""
	if !ent.IsDir {
		dir = dirPathForHost(ent.HostID, ent.Path)
		sel = ent.Path
	}
	nt := a.newWorkspaceTab(ent.HostID, dir)
	a.tabs = append(a.tabs, nt)
	a.activeTab = len(a.tabs) - 1
	if nt.HostID != previousHostID {
		a.refreshCategoriesAsync()
	}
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
	if t == nil {
		return nil
	}
	if a.effectiveViewMode(t) == ViewTree {
		if len(t.TreeRows) == 0 {
			return nil
		}
		if len(t.SelectedSet) > 0 {
			out := make([]provider.Entry, 0, len(t.SelectedSet))
			for _, r := range t.TreeRows {
				if r.Kind == TreeRowEntry && t.SelectedSet[r.Entry.Path] {
					out = append(out, r.Entry)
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
	if len(t.Filtered) == 0 {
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
	if t == nil {
		return
	}
	if a.effectiveViewMode(t) == ViewTree {
		if idx < 0 || idx >= len(t.TreeRows) || t.TreeRows[idx].Kind != TreeRowEntry {
			return
		}
		a.markWindowInteracted()
		ent := t.TreeRows[idx].Entry
		switch {
		case mods&ui.Shift != 0:
			lo, hi := t.AnchorIdx, idx
			if lo > hi {
				lo, hi = hi, lo
			}
			if lo < 0 {
				lo = 0
			}
			if hi >= len(t.TreeRows) {
				hi = len(t.TreeRows) - 1
			}
			t.SelectedSet = make(map[string]bool, hi-lo+1)
			for k := lo; k <= hi; k++ {
				if t.TreeRows[k].Kind == TreeRowEntry {
					t.SelectedSet[t.TreeRows[k].Entry.Path] = true
				}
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
		return
	}

	if idx < 0 || idx >= len(t.Filtered) {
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
	if t == nil {
		return
	}
	if a.effectiveViewMode(t) == ViewTree {
		n := t.visibleTreeEntryCount()
		if n == 0 {
			return
		}
		a.markWindowInteracted()
		t.SelectedSet = make(map[string]bool, n)
		for _, r := range t.TreeRows {
			if r.Kind == TreeRowEntry {
				t.SelectedSet[r.Entry.Path] = true
			}
		}
		a.statusNote = a.tf("note.selected_all", n)
		return
	}
	if len(t.Filtered) == 0 {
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
	if t == nil {
		return
	}
	if a.effectiveViewMode(t) == ViewTree {
		if len(t.TreeRows) == 0 {
			return
		}
		next, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, delta)
		if !ok {
			return
		}
		a.markWindowInteracted()
		if len(t.SelectedSet) == 0 {
			t.AnchorIdx = t.SelectedIdx
		}
		lo, hi := t.AnchorIdx, next
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(t.TreeRows) {
			hi = len(t.TreeRows) - 1
		}
		t.SelectedSet = make(map[string]bool, hi-lo+1)
		for k := lo; k <= hi; k++ {
			if t.TreeRows[k].Kind == TreeRowEntry {
				t.SelectedSet[t.TreeRows[k].Entry.Path] = true
			}
		}
		t.SelectedIdx = next
		t.TreeState.ScrollIntoView(next)
		a.syncPreview()
		return
	}
	if len(t.Filtered) == 0 {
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

// handleDropToDir moves (same-host, single undoable batch with conflict resolution) or copies (cross-host) dragged items into dstDir.
func (a *App) handleDropToDir(payload DragPayload, dstHost provider.HostID, dstDir string) {
	if len(payload.Paths) == 0 || dstDir == "" {
		return
	}
	if p, ok := a.s3Provider(dstHost); ok && payload.HostID == provider.LocalHostID {
		a.startS3Upload(p, dstDir, payload.Paths, "")
		return
	}
	if isS3Host(dstHost) || isS3Host(payload.HostID) {
		return
	}
	if a.isAndroidShare(payload.HostID) || a.isAndroidShare(dstHost) {
		if len(payload.Paths) != 1 || payload.HostID == dstHost {
			a.statusNote = a.t("android.single_file")
			return
		}
		src := payload.Paths[0]
		a.startAndroidTransfer(payload.HostID, src, dstHost, filepath.Join(dstDir, filepath.Base(src)))
		return
	}
	if payload.HostID == dstHost {
		a.initiateSameHostMove(dstHost, payload.Paths, dstDir)
		return
	}
	a.markWindowInteracted()
	cleanDst := cleanPathForHost(dstHost, dstDir)
	ctx := context.Background()

	// Cross-host drag & drop transfer
	transferred := 0
	for _, src := range payload.Paths {
		dstPath := joinPathForHost(dstHost, cleanDst, basePathForHost(payload.HostID, src))
		if err := a.eng.FileOps.CrossHostCopy(ctx, payload.HostID, src, dstHost, dstPath); err != nil {
			a.statusNote = a.tf("note.cross_host_drop_err", err.Error())
			return
		}
		transferred++
	}
	a.statusNote = a.crossHostTransferNote(payload.HostID, dstHost, a.tf("note.transferred_host", transferred, dstHost))
	a.reloadAffectedTabs(dstHost, map[string]bool{cleanDst: true})
}

// handleDropToCategory batch-assigns & locks dragged files to an AI Category in the sidebar.
func (a *App) handleDropToCategory(payload DragPayload, catID string) {
	currentHostID := provider.HostID(a.activeCategoryHostID())
	if isS3Host(payload.HostID) || payload.HostID != currentHostID ||
		!a.hostSupportsAICategories(currentHostID) {
		return
	}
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
		a.refreshCategories()
		a.statusNote = a.tf("note.assigned_category", updated, a.categoryDisplayName(catID))
	}
}

// handleExternalOSDrop imports files dropped from the OS (Finder / Desktop) into the active directory.
func (a *App) handleExternalOSDrop(t *Tab, externalPaths []string) {
	if t == nil || t.CategoryID != "" || len(externalPaths) == 0 {
		return
	}
	if p, ok := a.s3Provider(t.HostID); ok {
		a.startS3Upload(p, t.Dir, externalPaths, "")
		return
	}
	if a.isAndroidShare(t.HostID) {
		if len(externalPaths) != 1 {
			a.statusNote = a.t("android.single_file")
			return
		}
		src := externalPaths[0]
		a.startAndroidTransfer(provider.LocalHostID, src, t.HostID, filepath.Join(t.Dir, filepath.Base(src)))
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
		a.statusNote = a.crossHostTransferNote(provider.LocalHostID, t.HostID, a.tf("note.imported_external", copied))
		a.reloadVisibleTabs()
	}
}

func (a *App) copySelectedToClipboard(t *Tab, cut bool) {
	a.copyEntriesToClipboard(t, a.selectedEntries(t), cut)
}

func (a *App) copyEntriesToClipboard(t *Tab, ents []provider.Entry, cut bool) {
	if t != nil && isS3Host(t.HostID) {
		return
	}
	if len(ents) == 0 {
		return
	}
	if cut {
		filtered := make([]provider.Entry, 0, len(ents))
		blockedContainer := false
		for _, e := range ents {
			if a.isProtectedICloudAppContainer(e) {
				blockedContainer = true
				continue
			}
			filtered = append(filtered, e)
		}
		if len(filtered) == 0 {
			if blockedContainer {
				a.statusNote = a.t("icloud.note_container_protected")
			}
			return
		}
		ents = filtered
	} else {
		for _, e := range ents {
			if a.isLegacyICloudStubEntry(e) {
				a.openICloudStubGuardModal(t, e, "copy")
				return
			}
		}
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
	a.pasteClipboardInDir(t, a.targetDirForAction(t, true))
}

func (a *App) pasteClipboardInDir(t *Tab, targetDir string) {
	if t != nil && isS3Host(t.HostID) {
		return
	}
	if a.clipboard == nil || len(a.clipboard.Paths) == 0 || t == nil || t.CategoryID != "" {
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	a.markWindowInteracted()
	cb := a.clipboard
	if a.isAndroidShare(cb.HostID) || a.isAndroidShare(t.HostID) {
		if cb.IsCut || len(cb.Paths) != 1 || cb.HostID == t.HostID {
			a.statusNote = a.t("android.single_file")
			return
		}
		src := cb.Paths[0]
		a.startAndroidTransfer(cb.HostID, src, t.HostID, filepath.Join(targetDir, filepath.Base(src)))
		return
	}
	ctx := context.Background()
	pasted := 0
	for _, src := range cb.Paths {
		if cb.IsCut && cb.HostID == provider.LocalHostID && a.isProtectedICloudAppContainerPath(src) {
			a.statusNote = a.t("icloud.note_container_protected")
			continue
		}
		if !cb.IsCut && a.isLegacyICloudStubPath(cb.HostID, src) {
			a.statusNote = a.t("icloud.note_download_before_action")
			return
		}
		if cb.HostID != t.HostID {
			dstPath := joinPathForHost(t.HostID, targetDir, filepath.Base(src))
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
		var dstPath string
		if t.HostID == provider.LocalHostID {
			dstPath = uniqueTargetPath(targetDir, filepath.Base(src))
		} else {
			dstPath = joinPathForHost(t.HostID, targetDir, filepath.Base(src))
		}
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
		a.statusNote = a.crossHostTransferNote(cb.HostID, t.HostID, a.tf("note.transferred_host", pasted, t.HostID))
	} else if cb.IsCut {
		a.statusNote = a.tf("note.moved_items", pasted)
	} else {
		a.statusNote = a.tf("note.pasted_items", pasted)
	}
	if a.effectiveViewMode(t) == ViewTree && cleanPathForHost(t.HostID, targetDir) != cleanPathForHost(t.HostID, t.Dir) {
		t.ensureTreeMaps()
		t.TreeExpanded[cleanPathForHost(t.HostID, targetDir)] = true
	}
	a.reloadVisibleTabs()
}

func (a *App) trashSelected(t *Tab) {
	a.trashEntries(t, a.selectedEntries(t))
}

func (a *App) trashEntries(t *Tab, ents []provider.Entry) {
	if len(ents) == 0 {
		return
	}
	if p, ok := a.s3Provider(ents[0].HostID); ok {
		a.startS3Delete(p, ents)
		return
	}

	if a.isAndroidShare(ents[0].HostID) {
		if len(ents) != 1 || ents[0].IsDir {
			a.statusNote = a.t("android.single_file")
			return
		}
		a.deleteAndroidFile(t, ents[0])
		return
	}

	// Protect top-level aggregated iCloud App container directories from deletion.
	deletable := make([]provider.Entry, 0, len(ents))
	blockedContainer := false
	hasICloud := false
	for _, e := range ents {
		if a.isProtectedICloudAppContainer(e) {
			blockedContainer = true
			continue
		}
		if e.HostID == provider.LocalHostID && a.isICloudPath(e.Path) {
			hasICloud = true
		}
		deletable = append(deletable, e)
	}
	if len(deletable) == 0 {
		if blockedContainer {
			a.statusNote = a.t("icloud.note_container_protected")
		}
		return
	}
	if hasICloud {
		a.requestICloudDelete(t, deletable)
		return
	}
	a.executeTrashEntries(t, deletable)
}

func (a *App) executeTrashEntries(t *Tab, ents []provider.Entry) {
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
	a.syncPreviewTabsOnTrash(ents[0].HostID, paths)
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
	if !a.firstFrameFired {
		a.firstFrameFired = true
		if fn := a.onFirstFrame; fn != nil {
			a.onFirstFrame = nil
			fn()
		}
	}
	if w, _ := c.Size(); w > 0 {
		a.lastWindowWidth = w
	}
	c.SetTheme(a.uiTheme)
	c.SetMenuPresentation(ui.PopoverMenus)
	a.handleShortcuts(c)

	p := a.palette
	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Main body: Sidebar + Unified Workspace (Top Tab Bar spanning File Pane & Preview Area)
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			a.viewCollapsibleSplit(c, collapsibleSplitConfig{
				key:       "split:sidebar",
				open:      a.showSidebar,
				size:      &a.sidebarWidth,
				overshoot: &a.sidebarDragOvershoot,
				sideMin:   180,
				sideMax:   320,
				resetSize: 224,
				onProgress: func(progress, span float32) {
					a.sidebarOpenProgress = progress
					a.sidebarRenderedSpan = span
				},
			},
				func() { a.viewWorkspace(c) },
				func() { a.viewSidebar(c) },
			)
		})

		// Status bar
		a.viewStatusBar(c)
	})

	// Quick-Jump fuzzy search modal overlay (faster command-palette drop-in)
	if a.viewModal(c, "modal:quick-jump", &a.quickOpen, true, func() {
		a.viewQuickJumpModal(c)
	}) {
		a.cancelQuickSearch()
	}

	// File Action Modal (Rename / New Folder / New File)
	a.viewModal(c, "modal:action-dialog", &a.dialogOpen, false, func() {
		a.viewActionDialog(c)
	})

	// Finder-native tag picker with tri-state selection and one Apply action.
	a.viewModal(c, "modal:native-tags", &a.nativeTagPickerOpen, false, func() {
		a.viewNativeTagPicker(c)
	})

	// Move Name-Conflict Resolution Modal (Overwrite / Rename / Skip)
	if a.viewModal(c, "modal:move-conflict", &a.moveConflictOpen, false, func() {
		a.viewMoveConflictDialog(c)
	}) {
		a.cancelMoveConflict()
	}

	// Organize Folder Diff Modal (v0.2)
	a.viewModal(c, "modal:organize", &a.organizeOpen, false, func() {
		a.viewOrganizeModal(c)
	})

	// Unified Settings Modal (General / Appearance / AI / About)
	if a.viewModal(c, "modal:settings", &a.settingsOpen, false, func() {
		a.viewSettingsModal(c)
	}) {
		a.onSettingsModalClosed()
	}

	// Add Remote Host Modal (v0.3)
	if a.viewModal(c, "modal:add-host", &a.addHostOpen, false, func() {
		a.viewAddHostModal(c)
	}) {
		a.closeHostModal()
	}

	// Keyboard Shortcuts Cheat Sheet Modal
	a.viewModal(c, "modal:shortcuts", &a.shortcutsOpen, false, func() {
		a.viewShortcutsModal(c)
	})

	// macOS Full Disk Access onboarding (shown once before automatic indexing).
	a.viewModal(c, "modal:macos-fda", &a.macPermissionOpen, false, func() {
		a.viewMacOSPermissionModal(c)
	})

	// iCloud Drive opt-in enable modal (shown before requesting macOS iCloud Drive access).
	if a.viewModal(c, "modal:icloud-enable", &a.icloudEnableOpen, false, func() {
		a.viewICloudEnableModal(c)
	}) {
		a.closeICloudEnableModal()
	}

	// iCloud Drive delete confirmation (warns that item will be removed from all iCloud devices).
	if a.viewModal(c, "modal:icloud-delete", &a.icloudDeleteOpen, false, func() {
		a.viewICloudDeleteModal(c)
	}) {
		a.cancelICloudDelete()
	}

	// Legacy .icloud placeholder guardrail before rename/copy.
	if a.viewModal(c, "modal:icloud-stub-guard", &a.icloudStubGuardOpen, false, func() {
		a.viewICloudStubGuardModal(c)
	}) {
		a.cancelICloudStubGuard()
	}
}

func (a *App) handleShortcuts(c *ui.Context) {
	// The focused shortcut recorder consumes every key while active.
	if a.shortcutRecordingAction != "" {
		return
	}
	// If Rename / New Folder / New File dialog is open, handle Enter / Escape only.
	if a.dialogOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitDialog()
		}
		return
	}
	if a.shortcut(c, shortcut.ActionShowShortcuts) {
		a.shortcutsOpen = !a.shortcutsOpen
		if a.shortcutsOpen {
			a.shortcutsQuery = ""
		}
		return
	}
	if a.shortcut(c, shortcut.ActionOpenSettings) {
		if a.settingsOpen {
			a.CloseSettingsModal()
		} else if !a.organizeOpen && !a.addHostOpen && !a.shortcutsOpen {
			a.OpenSettingsModal(SettingsTabGeneral)
		}
		return
	}
	if a.icloudEnableOpen {
		if c.Shortcut(0, ui.KeyEnter) && a.icloudEnableState == "" && !a.icloudEnableBusy {
			a.requestEnableICloud(false)
		}
		return
	}
	if a.icloudDeleteOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.confirmICloudDelete()
		}
		return
	}
	if a.icloudStubGuardOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.confirmICloudStubDownload()
		}
		return
	}
	if a.moveConflictOpen {
		return
	}
	if a.organizeOpen || a.settingsOpen || a.addHostOpen || a.shortcutsOpen || a.macPermissionOpen || a.nativeTagPickerOpen {
		return
	}
	if a.deviceMenuOpen {
		return
	}
	if a.shortcut(c, shortcut.ActionEditPath) {
		a.closeQuickJump()
		a.startPathEdit(a.curTab())
		return
	}
	if at := a.curTab(); at != nil && at.PathEditing {
		if c.Shortcut(0, ui.KeyEscape) {
			a.cancelPathEdit(at)
			return
		}
	}
	if a.handleDirectoryFindShortcuts(c) {
		return
	}

	// Global app shortcuts
	if a.shortcut(c, shortcut.ActionQuickJump) {
		if a.quickOpen {
			a.closeQuickJump()
		} else {
			a.markWindowInteracted()
			a.openQuickJump()
		}
		return
	}
	if a.shortcut(c, shortcut.ActionToggleSidebar) {
		a.setSidebarOpen(!a.showSidebar)
	}
	if a.shortcutWithoutPlainSpace(c, shortcut.ActionTogglePreview) {
		a.markWindowInteracted()
		a.setPreviewOpen(!a.showPreview)
	}
	if a.shortcut(c, shortcut.ActionSplitPreviewDown) {
		a.splitPreviewTab(0, 0, SplitVertical)
	} else if a.shortcut(c, shortcut.ActionSplitPreviewRight) {
		a.splitPreviewTab(0, 0, SplitHorizontal)
	}
	if a.shortcut(c, shortcut.ActionViewList) {
		a.markWindowInteracted()
		a.SetViewMode(ViewList)
	}
	if a.shortcut(c, shortcut.ActionViewGrid) {
		a.markWindowInteracted()
		a.SetViewMode(ViewGrid)
	}
	if a.shortcut(c, shortcut.ActionViewTree) {
		a.markWindowInteracted()
		a.SetViewMode(ViewTree)
	}
	if a.shortcut(c, shortcut.ActionNewTab) {
		a.openNewTab()
	}
	if a.shortcut(c, shortcut.ActionClosePreviewTab) {
		a.closeActivePreviewTab()
	} else if a.shortcut(c, shortcut.ActionCloseTabOrWindow) {
		a.closeActiveTabOrWindow()
	}
	if a.shortcut(c, shortcut.ActionCloseWindow) {
		a.closeWindow()
	}
	if a.shortcut(c, shortcut.ActionUndo) {
		a.markWindowInteracted()
		if lbl, err := a.eng.FileOps.Undo(context.Background()); err == nil {
			a.statusNote = a.tf("note.undid", lbl)
			a.reloadAllOpenTabs()
		}
	}
	if a.shortcut(c, shortcut.ActionHiddenFiles) {
		a.showHidden = !a.showHidden
		a.applyFilterAndSort(a.curTab())
		a.saveConfigAsync()
	}

	// Quick-Jump keyboard navigation is handled inside viewQuickJumpModal
	// because window shortcuts outside a Modal() are inert while it is open.
	if a.quickOpen {
		return
	}

	// Skip file shortcuts while typing in a TextInput
	if c.FocusTakesText() {
		return
	}

	t := a.curTab()

	// History Back / Forward
	if a.shortcut(c, shortcut.ActionHistoryBack) || c.Shortcut(0, ui.KeyBack) {
		a.goBack(t)
		return
	}
	if a.shortcut(c, shortcut.ActionHistoryForward) || c.Shortcut(0, ui.KeyForward) {
		a.goForward(t)
		return
	}

	// File operations & multi-select shortcuts
	if a.shortcut(c, shortcut.ActionSelectAll) {
		a.selectAllInTab(t)
		return
	}
	if c.Shortcut(0, ui.KeyEscape) && len(t.SelectedSet) > 0 {
		t.clearSelection()
		return
	}
	if a.shortcut(c, shortcut.ActionNewFolder) {
		a.openNewFolderDialogInDir(t, a.targetDirForAction(t, true))
		return
	}
	if a.shortcut(c, shortcut.ActionNewFile) {
		a.openNewFileDialogInDir(t, a.targetDirForAction(t, true))
		return
	}
	if a.shortcut(c, shortcut.ActionRename) {
		if ent, ok := a.selectedEntry(t); ok {
			a.openRenameDialog(t, ent)
		}
		return
	}
	if a.shortcut(c, shortcut.ActionCopyPath) {
		if ent, ok := a.selectedEntry(t); ok {
			a.markWindowInteracted()
			c.WriteClipboard(a.externalEntryPath(ent))
			a.statusNote = a.t("note.copied_path")
		}
		return
	}
	if a.shortcut(c, shortcut.ActionCopy) {
		a.copySelectedToClipboard(t, false)
		return
	}
	if a.shortcut(c, shortcut.ActionCut) {
		a.copySelectedToClipboard(t, true)
		return
	}
	if a.shortcut(c, shortcut.ActionPaste) {
		a.pasteClipboard(t)
		return
	}
	if a.shortcut(c, shortcut.ActionTrash) {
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

	// List / Grid / Tree navigation (+ optional Vim keys)
	moveDown := c.Shortcut(0, ui.KeyDown) || (a.vimMode && c.Shortcut(0, ui.KeyJ))
	moveUp := c.Shortcut(0, ui.KeyUp) || (a.vimMode && c.Shortcut(0, ui.KeyK))

	if a.effectiveViewMode(t) == ViewTree {
		if moveDown {
			if next, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, 1); ok {
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = next
				t.AnchorIdx = next
				t.TreeState.ScrollIntoView(next)
				a.syncPreview()
			}
		}
		if moveUp {
			if prev, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, -1); ok {
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = prev
				t.AnchorIdx = prev
				t.TreeState.ScrollIntoView(prev)
				a.syncPreview()
			}
		}
		if c.Shortcut(0, ui.KeyRight) || (a.vimMode && c.Shortcut(0, ui.KeyL)) {
			a.treeNavigateRight(t)
		}
		if c.Shortcut(0, ui.KeyLeft) || (a.vimMode && c.Shortcut(0, ui.KeyH)) {
			a.treeNavigateLeft(t)
		}
		if a.shortcut(c, shortcut.ActionGoParent) && t.CategoryID == "" {
			parent := a.parentDirForTab(t)
			if parent != t.Dir {
				a.navigateTo(t, t.HostID, parent, t.Dir)
			}
		}
		if c.Shortcut(0, ui.KeyEnter) {
			if ent, ok := a.selectedEntry(t); ok {
				if ent.IsDir && !a.isLocalMacApp(ent) && !t.directorySearching() {
					a.toggleTreeDir(t, ent.Path)
				} else {
					a.openEntry(t, ent)
				}
			}
		}
	} else {
		goParent := a.shortcut(c, shortcut.ActionGoParent) || (a.vimMode && c.Shortcut(0, ui.KeyH))
		openSel := c.Shortcut(0, ui.KeyEnter) || (a.vimMode && c.Shortcut(0, ui.KeyL))

		if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
			a.markWindowInteracted()
			t.clearSelection()
			t.SelectedIdx++
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(t.SelectedIdx)
			t.GridState.ScrollIntoView(t.SelectedIdx)
			a.syncPreview()
			if t.CategoryID != "" && t.CategoryHasMore && !t.CategoryLoadingMore && t.SelectedIdx >= len(t.Filtered)-15 {
				a.loadMoreCategoryEntries(t)
			}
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
			parent := a.parentDirForTab(t)
			if parent != t.Dir {
				a.navigateTo(t, t.HostID, parent, t.Dir)
			}
		}
		if openSel {
			if ent, ok := a.selectedEntry(t); ok {
				a.openEntry(t, ent)
			}
		}
	}
	if a.shortcutPlainSpace(c, shortcut.ActionTogglePreview) {
		a.markWindowInteracted()
		a.setPreviewOpen(!a.showPreview)
	}
}

func (a *App) setSidebarOpen(open bool) {
	a.showSidebar = open
	if !open {
		a.deviceMenuOpen = false
	}
}

// UsesS3 reports whether any workspace tab in this window is browsing an S3 host.
func (a *App) UsesS3() bool {
	for _, t := range a.tabs {
		if t != nil && isS3Host(t.HostID) {
			return true
		}
	}
	return false
}

func (a *App) setPreviewOpen(open bool) {
	a.showPreview = open
	if open {
		a.syncPreview()
	}
}

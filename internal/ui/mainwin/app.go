package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/dircount"
	"github.com/11ucas/sonar/internal/dirsize"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/mcp/clientcfg"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/trash"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// FileClipboard aliases the engine-wide shared clipboard.
type FileClipboard = fileops.Clipboard

// DragPayload carries one or more selected paths dragged within Sonar.
type DragPayload struct {
	HostID   provider.HostID
	Paths    []string
	IsDir    bool
	CopyOnly bool
}

const (
	categoryPageSize    = 100
	skeletonRevealDelay = 120 * time.Millisecond
	webViewLoadFallback = 2 * time.Second
	quickSearchDebounce = 200 * time.Millisecond
)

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
	sidebarWidth           float32
	sidebarOpenProgress    float32
	sidebarRenderedSpan    float32
	sidebarTargetDelta     float32
	sidebarAnimating       bool
	sidebarAnim            ui.Animation
	sidebarDragOvershoot   float32
	previewDragOvershoot   float32
	sidebarToggleBounds    ui.Rect
	sidebarSearchBounds    ui.Rect
	trafficLightsBounds    ui.Rect
	showSidebar            bool
	showPreview            bool
	preferredViewMode      ViewMode
	lastNonGalleryViewMode ViewMode
	galleryForceDebounce   bool // tests: exercise deferred preview loading without a live window
	persistCfg             bool

	// Navigation, Directory Split Tree & Tabs
	dirRoot            *DirSplitNode
	activeDirPaneID    uint64
	nextDirID          uint64
	lastDirDropPane    uint64
	lastDirDropZone    PreviewDropZone
	dirFolderHover     dirFolderHoverState
	homeDir            string
	favorites          []favoriteItem
	hostMetaMu         sync.Mutex
	hostMetaRefreshing map[provider.HostID]bool
	sshProbeInFlight   map[provider.HostID]bool
	sshProbeAttempted  map[provider.HostID]sshProbeAttempt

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
	lastPrefs              ui.Preferences
	lastDropPaneID         uint64
	lastDropZone           PreviewDropZone
	previewToolbarExpanded bool
	unsubPreviewToolbar    func()
	unsubPreviewState      func()

	// Quick-Jump fuzzy search modal state
	quickOpen          bool
	quickQuery         string
	quickResultsQ      string
	quickResultsValid  bool
	quickHits          []search.Hit
	quickMediaHits     []search.Hit
	quickAppHits       []search.Hit
	quickOtherHits     []search.Hit
	quickSection       quickJumpSection
	quickMediaSel      int
	quickAppSel        int
	quickOtherSel      int
	quickSelected      int
	quickInputEditing  bool
	quickScrollPending bool
	quickMediaScroll   ui.ScrollState
	quickAppScroll     ui.ScrollState
	quickBodyScroll    ui.ScrollState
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
	dialogOpen       bool
	dialogKind       DialogKind
	archivePwd       ArchivePasswordModalState
	pickExtractDirFn func(defaultDir, name string) (string, bool)
	dialogTarget     *Tab
	dialogDir        string
	dialogEntry      provider.Entry
	dialogInput      string
	dialogErr        string

	// Multi-selection marquee, top-tab drag hover auto-switch, and move conflict modal
	marquee        marqueeState
	dragHoverTab   *Tab
	dragHoverSince time.Time
	// Move conflict modal
	moveConflictOpen bool
	moveConflict     *moveConflictState

	// Unified Transfer UI state (Settings -> Transfers, Conflict dialog, Remote Directory Picker)
	transferScopeAll      bool
	transferFilter        string
	transferExpanded      map[string]bool
	transferSeenCompleted map[string]bool
	transferConflictOpen  bool
	transferConflict      *transferConflictState
	remotePickerOpen      bool
	remotePicker          *remotePickerState
	unsubTransfers        func()
	unsubFileOps          func()

	// Sonar Sync settings, modal, history and folder-picker state
	settingsSyncHistoryOpen     bool
	settingsSyncHistoryConfigID string
	settingsSyncHistoryPath     string
	settingsSyncHistoryIsDir    bool
	settingsSyncHistoryRows     []store.SyncHistoryRecord
	settingsSyncHistoryLimit    int
	syncEditOpen                bool
	syncEditID                  string
	syncDraft                   syncDraftState
	syncDraftErr                string
	syncRulePicker              string
	syncSelectOpen              map[string]*bool
	syncDeviceSelectOpen        bool
	syncFolderPickerOpen        bool
	syncFolderPicker            *syncFolderPickerState
	syncTargetConnecting        map[provider.HostID]bool
	syncTargetConnectingMu      sync.Mutex
	syncPickerTargetDeviceOnly  bool
	pickSyncSourceDirFn         func(defaultDir string) (string, bool)
	unsubSync                   func()

	// Unified Settings page state
	settingsOpen           bool
	settingsPageProgress   float32
	settingsTab            string
	settingsAppResourceTab string
	settingsLangOpen       bool
	settingsDefaultAppOpen [9]bool
	versionCopiedAt        time.Time
	settingsDevices        []engine.HostDevice
	settingsDevicesErr     string
	settingsDevicesSet     bool
	settingsMCPDevices     []engine.HostDevice
	settingsMCPDevicesErr  string
	settingsMCPDevicesSet  bool
	settingsMCPClients     []clientcfg.ClientSpec
	settingsMCPAudit       []store.MCPAuditRecord
	settingsMCPAuditErr    string
	settingsMCPFeedback    string
	settingsMCPFeedbackErr bool
	settingsMCPRootInput   string
	mcpClientOptsFn        func() clientcfg.Options
	mcpStatusProvider      func() MCPGatewayStatus
	onMCPConfigChanged     func(config.MCPConfig)
	remoteRetryDelay       time.Duration

	// Default app picker modal & Open With menu state
	appPickerOpen        bool
	appPickerCategory    string
	appPickerTargetEntry *provider.Entry // non-nil when opened from "Open With -> Other…"
	appPickerAlwaysOpen  bool
	appPickerQuery       string
	appPickerApps        []mygo.InstalledApp
	appPickerLoading     bool
	appPickerLoaded      bool
	appPickerErr         string
	appPickerList        ui.ListState
	appPickerFocusReq    bool
	openWithRecCache     map[string][]fileops.RecommendedApp
	appMenuIconCache     map[string]ui.MenuIcon

	connectTab             string
	connectStatus          engine.ConnectStatus
	connectPeers           []daemon.PeerRecord
	connectPeerActivities  []daemon.PeerActivity
	connectErr             string
	connectBusy            bool
	connectQR              *ui.Bitmap
	connectQRURL           string
	applyConnectSettingsFn func(enable bool)
	confirmMu              sync.Mutex
	confirmQueue           []*confirmRequest
	confirmClosed          bool
	confirmDialogOpen      bool
	s3Config               s3prov.Config
	s3Credentials          s3prov.Credentials
	s3Preset               string
	s3ProviderOpen         bool
	s3R2Advanced           bool
	s3R2Temporary          bool
	s3Task                 *s3Task
	s3PresignFn            func(context.Context, *s3prov.Provider, string, time.Duration) (string, error)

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
	pairingSession          *connectivity.PairingSession
	pairingQR               *ui.Bitmap
	pairingQRURL            string
	pairingCancel           context.CancelFunc
	pairingState            string
	pairingErr              string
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
	chromePlatform       string // defaults to runtime.GOOS ("darwin" | "linux" | "windows")
	initialHostID        provider.HostID
	initialDir           string
	windowInteracted     bool
	deviceMenuOpen       bool
	openWindowFn         func(target WindowTarget)
	openSpaceWindowFn    func()
	spaceAlreadyStagedFn func()
	closeWindowFn        func()
	spaceWindow          bool
	unsubSpace           func()
	spaceResultOpen      bool
	spaceResult          *spacepkg.BatchResult
	spaceResultTitle     string
	onPrefsChanged       func()
	onMenuStateChanged   func()
	lastMenuStateKey     string
	unsubIndexSync       func()
	unsubIndexStatus     func()
	unsubHostChange      func()
	unsubConnect         func()
	unsubPreviewSaved    func()
	unsubTheme           func()
	unsubUpdater         func()
	unsubFocus           func()
	unsubSystemClipboard func()

	// Dedicated active-directory real-time fsnotify watcher (works at any depth)
	dirWatcher      *index.DirWatcher
	dirSizes        *dirsize.Manager
	gridCounts      *dircount.Manager
	devChangesTimer *time.Timer

	// Optional hooks used in tests to control async Tree Mode / tag collection / Directory loading & OS launch
	treeLoadAsyncFn     func(fn func())
	categoryLoadAsyncFn func(fn func())
	recentLoadAsyncFn   func(fn func())
	recentNowFn         func() time.Time
	dirLoadAsyncFn      func(fn func())
	favoriteAsyncFn     func(fn func())
	scheduleSkeletonFn  func(time.Duration, func()) func()
	openPathFn          func(path string) error
	launchAppFn         func(path string) error
	previewDirCountFn   func(context.Context, provider.FileProvider, provider.HostID, string) (int, bool, error)
	installedAppsFn     func() ([]mygo.InstalledApp, error)
	pickAppFileFn       func() (string, error)
	openTargetWithAppFn func(target string, app config.DefaultAppConfig) error
	openExternalURLFn   func(rawURL string) error
	openDirInEditorFn   func(dir, editor string) error
	recommendedAppsFn   func(path string) []fileops.RecommendedApp
	menuAppIconFn       func(appPath string) ui.MenuIcon
	testPreviewWebView  ui.NativeWebView

	// System default folder handler integration state
	defaultFolderStatus         fileops.DefaultFolderStatus
	defaultFolderStatusChecked  bool
	defaultFolderStatusFn       func() fileops.DefaultFolderStatus
	setDefaultFolderFn          func() error
	openDefaultFolderSettingsFn func() error
	defaultFolderBusy           bool
	defaultFolderErr            string

	// Startup optimization, skeleton loading state & instrumentation
	deferredInit      bool
	favoritesLoading  bool
	favoritesSkeleton delayedSkeleton
	favDrag           favoriteDragState
	firstFrameFired   bool
	onFirstFrame      func()
	onStartupTiming   func(stage string, dur time.Duration)

	// macOS Full Disk Access onboarding
	macPermission        *macOSPermissionProvider
	macPermissionStatus  macOSPermissionStatus
	macPermissionErr     string
	macPermissionChecked bool
	macPermissionBusy    bool
	macPermissionOpen    bool

	dirPermissionBusy           bool
	dirPermissionChecking       bool
	dirPermissionRequestFn      func(string) (dirPermissionRequestOutcome, error)
	dirPermissionOpenSettingsFn func() error

	dirPermissionModalOpen bool
	dirPermissionModalTab  *Tab
	dirPermissionModalPath string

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

	// macOS sidebar Locations (volumes, optical drives, trash)
	macVolumes            []macVolumeInfo
	macTrashHasItems      bool
	macVolumesDetectFn    func(ctx context.Context) []macVolumeInfo
	macVolumeEjectFn      func(ctx context.Context, mountPath string) error
	macEmptyTrashFn       func(trashDir string) error
	macLocMu              sync.Mutex
	macLocRefreshing      bool
	macLocPending         bool
	macVolumesWatchCancel context.CancelFunc

	// Network locations UI (macOS Connect to Server, Windows map/open UNC)
	connectServerOpen     bool
	connectServerAddr     string
	connectServerUser     string
	connectServerPass     string
	connectServerRemember bool
	connectServerErr      string
	connectServerBusy     bool
	connectServerGen      uint64
	connectServerCancel   context.CancelFunc
	macConnectFn          func(ctx context.Context, target locations.ServerTarget, username, password string) (locations.MacMountResult, error)
	networkCredLoadFn     func(account string) (string, bool, error)
	networkCredSaveFn     func(account, secret string) error

	mapDriveOpen         bool
	mapDriveLetter       string
	mapDriveUNC          string
	mapDriveUser         string
	mapDrivePass         string
	mapDrivePersistent   bool
	mapDriveRemember     bool
	mapDriveErr          string
	mapDriveBusy         bool
	mapDriveGen          uint64
	platformMapDriveFn   func(req locations.WindowsMapRequest) error
	platformDisconnectFn func(drive string) error
	platformEjectFn      func(path string) error

	openUNCOpen  bool
	openUNCInput string
	openUNCErr   string

	networkAlertOpen    bool
	networkAlertTitle   string
	networkAlertMessage string

	// Windows/Linux sidebar Locations (drives, mounts, cloud, trash)
	platformLocations     []locations.Item
	platformLocDetectFn   func(homeDir string) []locations.Item
	openSystemTrashFn     func() error
	platformLocMu         sync.Mutex
	platformLocRefreshing bool
	platformLocPending    bool

	// WeChat resources discovery and injectable hooks for tests.
	appResourceDisc        appresources.Discovery
	appResourceDetectFn    func() appresources.Discovery
	appResourceScanFn      func(context.Context, appresources.Discovery) appresources.ScanResult
	appResourceLoadAsyncFn func(func())

	// Lazy full-resolution WXGF decode cache for previews (never populated during scan).
	appResourceFullMu      sync.Mutex
	appResourceFullPaths   map[string]string
	appResourceFullPending map[string]bool
	appResourceFullFailed  map[string]bool

	// Trash view feedback and injectable service for tests.
	trashNotice string
	trashSvcFn  func() *trash.Service

	// Latest operation feedback (written but no longer rendered in a status bar)
	statusNote string

	// Image editor window state (only used when editorActive is true).
	editorActive         bool
	editorTargetPath     string
	editorSessionID      string
	editorOpenErr        string
	editorWV             *mygo.WebView
	editorReady          bool
	editorInfo           preview.ImageEditorInfo
	editorState          preview.ImageEditorState
	editorBaseFormat     string
	editorFormat         string
	editorQuality        float64
	editorKeepMeta       bool
	editorBgHex          string
	editorCustomBg       string
	editorSaving         bool
	editorSavingAs       bool
	editorEstimate       int64
	editorEstimateBusy   bool
	editorEstimateGen    uint64
	editorNotice         string
	editorNoticeTimer    *time.Timer
	editorErrorOpen      bool
	editorErrorMsg       string
	editorExportOpen     bool
	editorSaveAsOpen     bool
	editorSaveAsName     string
	editorSaveAsDir      string
	editorSaveAsErr      string
	editorSaveAsConfirm  bool
	editorSaveAsForce    bool
	editorConflictOpen   bool
	editorCloseConfirm   bool
	editorForceClose     bool
	editorCloseAfterSave bool
	editorFolderOpen     bool
	editorFolderDir      string
	editorFolderDirs     []string
	editorFolderErr      string
	previewEditAlertOpen bool
	previewEditAlertMsg  string
}

func NewApp(eng *engine.Engine, startDir string) *App {
	return NewAppForHost(eng, provider.LocalHostID, startDir)
}

// NewAppForHost initializes a Sonar window bound to a specific host (defaulting to LocalHostID),
// synchronously loading the initial directory and categories (ideal for deterministic tests).
func NewAppForHost(eng *engine.Engine, hostID provider.HostID, startDir string) *App {
	return newAppForTarget(eng, NewDirectoryWindowTarget(hostID, startDir), false, false)
}

// NewAppForHostDeferred initializes a Sonar window immediately without blocking on filesystem
// listing or SQLite category counts; AttachWindow triggers background loading after the window opens.
func NewAppForHostDeferred(eng *engine.Engine, hostID provider.HostID, startDir string) *App {
	return newAppForTarget(eng, NewDirectoryWindowTarget(hostID, startDir), true, false)
}

// NewAppForWindowTarget initializes a window at a directory, Recent view, or Finder tag target.
func NewAppForWindowTarget(eng *engine.Engine, target WindowTarget) *App {
	return newAppForTarget(eng, target, false, true)
}

// NewAppForWindowTargetDeferred is the non-blocking variant used for live OS windows.
func NewAppForWindowTargetDeferred(eng *engine.Engine, target WindowTarget) *App {
	return newAppForTarget(eng, target, true, true)
}

func newAppForTarget(eng *engine.Engine, target WindowTarget, deferLoad bool, explicitTarget bool) *App {
	if target.kind == windowTargetImageEditor {
		return newImageEditorApp(eng, target)
	}
	home, _ := os.UserHomeDir()

	themeMode := config.NormalizeThemeMode(eng.Config.Theme)
	p := theme.Resolve(themeMode, true)
	tr := i18n.New(eng.Config.Language)
	eng.Preview.SetTheme(p.Name)
	eng.Preview.SetLang(tr.Lang())
	a := &App{
		eng:                    eng,
		themeMode:              themeMode,
		palette:                p,
		uiTheme:                theme.MyGoTheme(p),
		tr:                     tr,
		sidebarWidth:           224,
		showSidebar:            true,
		showPreview:            false,
		homeDir:                home,
		chromePlatform:         runtime.GOOS,
		settingsTab:            SettingsTabGeneral,
		thumbs:                 NewThumbCache(defaultThumbCacheCapacity, nil),
		appNames:               newAppNameCache(defaultAppNameCacheCap, nil),
		deferredInit:           deferLoad,
		macPermission:          newMacOSPermissionProvider(),
		dirPermissionRequestFn: newDirPermissionRequester(),
	}
	a.defaultFolderStatusFn = fileops.CurrentDefaultFolderStatus
	a.setDefaultFolderFn = fileops.SetSonarAsDefaultFolderHandler
	a.openDefaultFolderSettingsFn = fileops.OpenDefaultFolderSettings
	a.preferredViewMode = viewModeFromConfig(eng.Config.PreferredViewMode, ViewList)
	a.lastNonGalleryViewMode = nonGalleryViewModeFromConfig(eng.Config.LastNonGalleryMode, ViewList)
	if a.preferredViewMode != ViewGallery {
		a.lastNonGalleryViewMode = a.preferredViewMode
	}
	a.dirSizes = dirsize.NewManager(dirsize.Options{
		Scan:     a.scanDirectorySize,
		OnUpdate: a.handleDirSizeUpdate,
	})
	a.dirSizes.SetEnabled(eng.Config.AutoFolderSize)
	a.gridCounts = dircount.NewManager(dircount.Options{
		Scan:     dircount.Scan,
		OnUpdate: a.handleGridCountUpdate,
	})
	a.keymap = shortcut.NewKeymap(eng.Config.Shortcuts, eng.Config.GlobalShortcut)
	if eng.Space != nil {
		a.unsubSpace = eng.Space.Subscribe(func(ev spacepkg.Event) {
			win := a.win
			if win == nil {
				return
			}
			go win.Update(func() {
				if a.win == nil {
					return
				}
				a.refreshSpaceTabsAfterChange(ev)
			})
		})
	}
	if eng.Search != nil {
		eng.Search.SetAppNameResolver(resolveSearchAppDisplayName)
	}
	a.unsubHostChange = eng.AddOnHostChange(a.handleHostChange)
	if eng.Transfers != nil {
		a.unsubTransfers = eng.Transfers.Subscribe(a.handleTransferChange)
	}
	if eng.FileOps != nil {
		a.unsubFileOps = eng.FileOps.SubscribeJobs(func() {
			win := a.win
			if win == nil {
				return
			}
			go win.Update(func() {
				if a.win == nil {
					return
				}
				win.Invalidate()
			})
		})
	}
	if eng.Sync != nil {
		a.unsubSync = eng.Sync.Subscribe(a.handleSyncChange)
	}
	a.unsubConnect = eng.AddOnConnectChange(func(status connectivity.HostStatus) {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.refreshSettingsConnect()
			a.win.Invalidate()
		})
	})

	target = a.resolveWindowTarget(target)
	a.initialHostID = target.hostID
	a.initialDir = target.dir

	var pendingICloudStart string
	// A context-menu target comes from a directory already open in a live
	// window. When iCloud access is enabled, let the new window detect status
	// instead of re-running the first-time enable gate.
	trustedICloudTarget := explicitTarget && a.icloudEnabled()
	if target.kind == windowTargetDirectory && !trustedICloudTarget && a.shouldInterceptICloudPath(target.hostID, target.dir) {
		pendingICloudStart = target.dir
		if home != "" {
			target.dir = filepath.Clean(home)
		} else {
			target.dir = "/"
		}
		a.initialDir = target.dir
	}

	first := a.newInitialTabForTarget(target)
	a.showPreview = first.ShowPreview
	firstPane := &DirPane{
		ID:        a.allocDirID(),
		Tabs:      []*Tab{first},
		ActiveIdx: 0,
	}
	a.dirRoot = &DirSplitNode{
		ID:   a.allocDirID(),
		Pane: firstPane,
	}
	a.activeDirPaneID = firstPane.ID
	if pendingICloudStart != "" {
		a.openICloudEnableModal(first, pendingICloudStart, "", false)
	}

	if deferLoad {
		a.favorites = initialFavorites(home)
		a.favoritesLoading = true
		if first.CategoryID == "" {
			first.DirLoading = true
		} else {
			first.CategoryLoading = true
		}
		return a
	}

	a.refreshICloudStatus()
	a.favorites = resolveFavorites(home, a.snapshotFavoritesConfig())
	a.loadTab(first)
	if target.selectFile != "" {
		if a.isGalleryActive(first) {
			a.restoreGallerySelectionAfterLoad(first, target.selectFile)
		} else if a.selectPathInTab(first, target.selectFile) {
			a.maybeAutoExpandPreviewForSelection(first)
		}
	}
	if a.isGalleryActive(first) || first.ShowPreview {
		a.syncPreviewForTab(first)
	}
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

// SetOpenWindowHandler configures the callback used to open another location,
// view, or device in a new OS window.
func (a *App) SetOpenWindowHandler(fn func(target WindowTarget)) {
	a.openWindowFn = fn
}

// SetCloseWindowHandler overrides how this App closes its OS window (primarily for tests).
func (a *App) SetCloseWindowHandler(fn func()) {
	a.closeWindowFn = fn
}

// SetOnPrefsChanged configures a callback notified when shared settings (theme/language/device-switch/shortcuts) change.
func (a *App) SetOnPrefsChanged(fn func()) {
	a.onPrefsChanged = fn
}

func (a *App) notifyPrefsChanged() {
	if a.onPrefsChanged != nil {
		a.onPrefsChanged()
	}
}

// SetMCPStatusProvider configures the live MCP gateway status source.
func (a *App) SetMCPStatusProvider(fn func() MCPGatewayStatus) {
	a.mcpStatusProvider = fn
}

// SetMCPClientOptionsProvider configures how Settings resolves the sonar binary
// path and platform config paths when writing AI client configurations.
func (a *App) SetMCPClientOptionsProvider(fn func() clientcfg.Options) {
	a.mcpClientOptsFn = fn
}

// SetOnMCPConfigChanged configures a callback notified after an MCP setting is
// changed and normalized so the live gateway can restart or reload.
func (a *App) SetOnMCPConfigChanged(fn func(config.MCPConfig)) {
	a.onMCPConfigChanged = fn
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
	a.lastPrefs = c.Preferences()
	c.SetTheme(a.uiTheme)
	c.SetMenuPresentation(ui.PopoverMenus)
	if a.editorActive {
		a.viewImageEditor(c)
		return
	}
	a.handleShortcuts(c)
	a.tickPendingAutoPreviews(c)

	p := a.palette
	stage := ui.Box(c.Key("window-page-stage")).Fill().Background(p.BgCanvas).Clip()
	settingsTarget := float32(0)
	settingsAnim := settingsPageExitAnim
	if a.settingsOpen {
		settingsTarget = 1
		settingsAnim = settingsPageEnterAnim
	}
	settingsProg := stage.AnimateTo("settings-page", settingsTarget, settingsAnim)
	if !a.settingsOpen && settingsProg <= 0.001 {
		settingsProg = stage.Jump("settings-page", 0)
	}
	if settingsProg < 0 {
		settingsProg = 0
	} else if settingsProg > 1 {
		settingsProg = 1
	}
	settingsSettled := stage.Settled("settings-page")
	settingsSettledOpen := a.settingsOpen && settingsSettled && settingsProg >= 0.999
	settingsVisible := a.settingsOpen || (!settingsSettled && settingsProg > 0.001) || settingsProg > 0.001
	settingsTransitioning := settingsVisible && !settingsSettledOpen
	a.settingsPageProgress = settingsProg

	stage.Children(func() {
		// Layer 1: Main workspace (Sidebar + Unified Workspace), parallaxing left while Settings pushes in.
		mainLayer := ui.Column(c.Key("window-main-layer")).
			Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(p.BgCanvas)
		if settingsSettledOpen {
			mainLayer.Hidden(true)
		} else if settingsVisible {
			if a.settingsOpen {
				mainLayer.IgnoreInput(true)
			}
			if settingsProg > 0 {
				mainLayer.TranslatePercent(-settingsPageParallaxPct*settingsProg, 0)
			}
		}
		mainLayer.Children(func() {
			// Main body: Sidebar + Unified Workspace (Top Tab Bar spanning File Pane & Preview Area)
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				a.viewCollapsibleSplit(c, collapsibleSplitConfig{
					key:           "split:sidebar",
					open:          a.showSidebar,
					size:          &a.sidebarWidth,
					overshoot:     &a.sidebarDragOvershoot,
					sideMin:       180,
					sideMax:       320,
					resetSize:     224,
					subtleDivider: true,
					onProgress: func(st collapsibleSplitState) {
						a.sidebarOpenProgress = st.Progress
						a.sidebarRenderedSpan = st.Span
						a.sidebarTargetDelta = st.TargetSpan - st.Span
						a.sidebarAnimating = st.Animating
						a.sidebarAnim = st.Anim
					},
				},
					func() { a.viewWorkspace(c) },
					func() { a.viewSidebar(c) },
				)
			})
		})

		// Layer 2: Subtle dimming scrim over the receding workspace during page flip.
		if settingsTransitioning && settingsProg > 0 {
			scrimMax := float32(0.10)
			if p.Dark {
				scrimMax = 0.30
			}
			scrim := ui.Box(c.Key("settings-page-scrim")).
				Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(ui.RGBA(0, 0, 0, scrimMax*settingsProg))
			if a.settingsOpen {
				_ = scrim.Clicked()
			} else {
				scrim.PassThrough()
			}
		}

		// Layer 3: Full-window Settings page sliding in from the right.
		if settingsVisible {
			settingsLayer := ui.Box(c.Key("window-settings-layer")).
				Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(p.BgElevated)
			if !a.settingsOpen {
				settingsLayer.IgnoreInput(true)
			}
			if settingsProg < 1 {
				settingsLayer.TranslatePercent((1-settingsProg)*100, 0)
			}
			if settingsTransitioning && settingsProg > 0 {
				shadowAlpha := float32(0.16)
				if p.Dark {
					shadowAlpha = 0.38
				}
				settingsLayer.Shadow(-10, 0, 28, 0, ui.RGBA(0, 0, 0, shadowAlpha*settingsProg))
			}
			settingsLayer.Children(func() {
				a.viewSettingsModal(c)
				if settingsTransitioning && settingsProg > 0 {
					ui.Box(c.Key("settings-page-edge")).
						Absolute().Top(0).Left(0).Bottom(0).Width(1).
						Background(p.BorderSubtle.Alpha(settingsProg)).
						PassThrough()
				}
			})
		}
	})

	// Quick-Jump fuzzy search modal overlay (Liquid Glass categorized palette)
	if a.viewModalWithOptions(c, "modal:quick-jump", &a.quickOpen, true, modalOptions{
		liquidGlassShell:  true,
		radius:            quickModalRadius,
		dismissOnBackdrop: true,
	}, func() {
		a.viewQuickJumpModal(c)
	}) {
		a.closeQuickJump()
	}

	// File Action Modal (Rename / New Folder / New File)
	a.viewModal(c, "modal:action-dialog", &a.dialogOpen, false, func() {
		a.viewActionDialog(c)
	})

	// Sonar Space batch result modal
	if a.viewModal(c, "modal:space-result", &a.spaceResultOpen, false, func() {
		a.viewSpaceResultModal(c)
	}) {
		a.spaceResult = nil
	}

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

	// Unified Transfer Name-Conflict Resolution Modal
	if a.viewModal(c, "modal:transfer-conflict", &a.transferConflictOpen, false, func() {
		a.viewTransferConflictDialog(c)
	}) {
		a.cancelTransferConflict()
	}

	// Remote Directory Picker Modal ("Send to Sonar" -> choose host & target folder)
	if a.viewModal(c, "modal:remote-picker", &a.remotePickerOpen, false, func() {
		a.viewRemoteDirPickerModal(c)
	}) {
		a.closeRemotePicker()
	}

	// Sonar Sync create/edit modal sits above Settings.
	if a.viewModal(c, "modal:sync-edit", &a.syncEditOpen, false, func() {
		a.viewSyncEditModal(c)
	}) {
		a.closeSyncEditModal()
	}

	// Sonar Sync target folder picker sits above the edit modal.
	if a.viewModal(c, "modal:sync-folder-picker", &a.syncFolderPickerOpen, false, func() {
		a.viewSyncFolderPickerModal(c)
	}) {
		a.closeSyncFolderPicker()
	}

	// Default App Picker Modal (opened from Settings -> Default Apps)
	if a.viewModal(c, "modal:app-picker", &a.appPickerOpen, false, func() {
		a.viewAppPickerModal(c)
	}) {
		a.closeAppPickerModal()
	}

	// Add Remote Host Modal (v0.3). It stays open while an SSH host-key
	// confirmation is pending so the retry can complete in place.
	confirmPending := a.hasHostKeyConfirmRequest()
	if a.viewModalWithOptions(c, "modal:add-host", &a.addHostOpen, false, modalOptions{
		dismissOnBackdrop: !confirmPending,
		forceBackdrop:     confirmPending,
	}, func() {
		a.viewAddHostModal(c)
	}) {
		a.closeHostModal()
	}

	// macOS Connect to Server modal
	if a.viewModal(c, "modal:connect-server", &a.connectServerOpen, false, func() {
		a.viewConnectServerModal(c)
	}) {
		a.closeConnectServerModal()
	}

	// Windows Map Network Drive modal
	if a.viewModal(c, "modal:map-drive", &a.mapDriveOpen, false, func() {
		a.viewMapDriveModal(c)
	}) {
		a.closeMapDriveModal()
	}

	// Windows Open UNC Path modal
	if a.viewModal(c, "modal:open-unc", &a.openUNCOpen, false, func() {
		a.viewOpenUNCModal(c)
	}) {
		a.closeUNCPathModal()
	}

	// Network location operation alert (connect/disconnect/eject/keychain errors)
	if a.viewModal(c, "modal:network-alert", &a.networkAlertOpen, false, func() {
		a.viewNetworkAlertModal(c)
	}) {
		a.networkAlertMessage = ""
	}

	// Preview image editor open failure alert.
	if a.viewModal(c, "modal:preview-edit-alert", &a.previewEditAlertOpen, false, func() {
		a.viewPreviewEditAlertModal(c)
	}) {
		a.previewEditAlertOpen = false
	}

	// Keyboard Shortcuts Cheat Sheet Modal
	a.viewModal(c, "modal:shortcuts", &a.shortcutsOpen, false, func() {
		a.viewShortcutsModal(c)
	})

	// macOS Full Disk Access onboarding (shown once before automatic indexing).
	a.viewModal(c, "modal:macos-fda", &a.macPermissionOpen, false, func() {
		a.viewMacOSPermissionModal(c)
	})

	if a.viewModal(c, "modal:dir-permission", &a.dirPermissionModalOpen, false, func() {
		a.viewDirPermissionModal(c)
	}) {
		a.closeDirPermissionModal()
	}

	// iCloud Drive opt-in enable modal (shown before requesting macOS iCloud Drive access).
	if a.viewModal(c, "modal:icloud-enable", &a.icloudEnableOpen, false, func() {
		a.viewICloudEnableModal(c)
	}) {
		a.closeICloudEnableModal()
	}

	// iCloud Drive delete confirmation (warns that item will be removed from all iCloud devices).
	if a.viewModalWithOptions(c, "modal:icloud-delete", &a.icloudDeleteOpen, false, modalOptions{
		dismissOnBackdrop: false,
	}, func() {
		a.viewICloudDeleteModal(c)
	}) {
		a.cancelICloudDelete()
	}

	// Legacy .icloud placeholder guardrail before rename/copy.
	if a.viewModalWithOptions(c, "modal:icloud-stub-guard", &a.icloudStubGuardOpen, false, modalOptions{
		dismissOnBackdrop: false,
	}, func() {
		a.viewICloudStubGuardModal(c)
	}) {
		a.cancelICloudStubGuard()
	}

	// Encrypted archive password modal.
	if a.viewModalWithOptions(c, "modal:archive-password", &a.archivePwd.Open, false, modalOptions{
		dismissOnBackdrop: false,
	}, func() {
		a.viewArchivePasswordModal(c)
	}) {
		a.closeArchivePasswordModal()
	}

	// Unified confirmation queue renders last so it stays above Settings and
	// other modals even when a background task asks for confirmation.
	a.viewConfirmModal(c)
	a.notifyMenuStateIfChanged()
}

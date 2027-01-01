package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/dircount"
	"github.com/11ucas/sonar/internal/dirsize"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/gitops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/mcp/clientcfg"
	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/trash"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/updater"
	wsdef "github.com/11ucas/sonar/internal/workspace"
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
	ViewGallery
)

type DialogKind int

const (
	DialogNone DialogKind = iota
	DialogRename
	DialogNewFolder
	DialogNewFile
)

// FileClipboard aliases the engine-wide shared clipboard.
type FileClipboard = fileops.Clipboard

// DragPayload carries one or more selected paths dragged within Sonar.
type DragPayload struct {
	HostID   provider.HostID
	Paths    []string
	IsDir    bool
	CopyOnly bool
	Staged   []StagedDragItem `json:",omitempty"`
}

const (
	categoryPageSize    = 100
	skeletonRevealDelay = 120 * time.Millisecond
	webViewLoadFallback = 2 * time.Second
	quickSearchDebounce = 200 * time.Millisecond
)

type gridViewState struct {
	ui.ListState
	cols int
}

func (s *gridViewState) ScrollTo(item int, align ui.Align) {
	s.ListState.ScrollTo(item/max(s.cols, 1), align)
}

func (s *gridViewState) ScrollIntoView(item int) {
	s.ListState.ScrollIntoView(item / max(s.cols, 1))
}

type Tab struct {
	ID                uint64
	HostID            provider.HostID
	Dir               string
	DirGen            uint64
	s3Next            string
	s3LoadingMore     bool
	s3PageSkeleton    delayedSkeleton
	s3PageRequest     uint64
	s3AutoPage        bool
	s3PageErr         string
	s3TreeNext        map[string]string
	DirLoading        bool
	dirCancel         context.CancelFunc
	dirSkeleton       delayedSkeleton
	initialSelectFile string
	CategoryID        string // non-empty when viewing a Finder tag collection or Recent view
	CategoryLbl       string
	TrashView         bool // true when viewing the in-app Windows Recycle Bin
	TrashItems        []trash.Item
	NativeTagKey      string
	NativeTagName     string
	NativeTagColor    uint8
	NativeTagMixed    bool
	WorkspaceID       string // non-empty when viewing a workspace virtual root
	WorkspaceName     string
	WorkspaceIcon     string
	WorkspaceColor    string
	WorkspaceMembers  []workspaceResolvedMember
	WorkspaceGen      uint64
	WorkspaceLoading  bool
	// WorkspaceCtxID/RootPath remember the workspace a real directory was
	// entered from (double-clicking a folder member), so breadcrumbs can show
	// Workspace › Member › subdirs (Q11). Cleared whenever navigation leaves
	// the member subtree via favorites/locations/path bar.
	WorkspaceCtxID     string
	WorkspaceCtxName   string
	WorkspaceCtxRoot   string // real path of the entered member folder
	WorkspaceCtxHostID provider.HostID
	// WorkspaceCtxLabel preserves the member display name typed at entry
	// time for breadcrumb rendering (the workspace definition may have
	// been renamed concurrently).
	WorkspaceCtxLabel            string
	RecentTab                    recent.TabKind
	RecentMenuOpen               bool
	RecentItems                  []recent.Item
	RecentSections               []recent.Section
	RecentListRows               []recentListRow
	recentEntryToRow             map[int]int
	recentLastLoad               time.Time
	AppResourceItems             []appresources.Item
	AppResourceFilter            appresources.Filter
	AppResourceMenuOpen          bool
	AppResourceSections          []appResourceSection
	AppResourceListRows          []appResourceListRow
	appResourceEntryToRow        map[int]int
	appResourceByPath            map[string]appresources.Item
	AppResourcePartial           bool
	AppResourcePermissionBlocked bool
	AppResourceError             string
	AppResourceLastLoad          time.Time
	appResourceGridViewportH     float32
	CategoryGen                  uint64
	CategoryTotal                int
	CategoryHasMore              bool
	CategoryLoading              bool
	CategoryLoadingMore          bool
	categoryCancel               context.CancelFunc
	categoryFilterTimer          *time.Timer
	categorySkeleton             delayedSkeleton
	Entries                      []provider.Entry // complete listing; Filtered may alias it when unfiltered and default-sorted
	Filtered                     []provider.Entry // visible/sorted view; independent when filtered, searched, or non-default sorted
	SelectedIdx                  int
	AnchorIdx                    int
	SelectedSet                  map[string]bool // multi-selected paths (empty or len<=1 means single-item selection)
	FilterText                   string
	SearchOpen                   bool
	searchFocusReq               bool
	searchInput                  ui.Handle
	PathEditing                  bool
	PathInput                    string
	PathFocusReq                 bool
	PathErr                      string
	Onboarding                   bool
	OnboardingQuery              string
	OnboardingPendingQ           string
	OnboardingSearching          bool
	OnboardingHits               []search.Hit
	OnboardingSearchGen          uint64
	OnboardingFocusReq           bool
	restorePending               bool
	featureTabBounds             ui.Rect
	ListState                    ui.ListState
	GridState                    gridViewState
	TreeState                    ui.ListState
	listScroll                   ui.ScrollState
	gridScroll                   ui.ScrollState
	treeScroll                   ui.ScrollState
	ViewMode                     ViewMode
	IsGitRepo                    bool
	GitProjectActive             bool
	gitSavedViewMode             ViewMode
	gitSavedShowHidden           bool
	gitSavedHiddenOver           bool
	gitSavedShowPreview          bool
	gitSavedStateValid           bool
	GitStatus                    gitops.RepoStatus
	GitStatusLoading             bool
	GitStatusDir                 string
	GitStatusGen                 uint64
	gitSavedPreviewWidth         float32
	gitSavedPreviewWidthManual   bool
	devChangesSelectionKey       string
	GitChanges                   []gitops.ChangeFile
	GitChangesDir                string
	GitChangesLoading            bool
	GitChangesErr                string
	GitChangesGen                uint64
	DevDiffExpanded              map[string]bool
	DevDiffCollapsed             map[string]bool
	GitPRs                       []gitops.PullRequest
	GitPRDir                     string
	GitPRLoading                 bool
	GitPRErrCode                 string
	GitPRErrDetail               string
	GitPRGen                     uint64
	GitPRFetchedAt               time.Time
	devFolderClickPath           string
	devFolderClickPrev           bool
	devFolderClickAt             time.Time
	GitWorktreeMenuOpen          bool
	GitBranchMenuOpen            bool
	GitWorktreeQuery             string
	GitBranchQuery               string
	gitWorktreeFocusReq          bool
	gitBranchFocusReq            bool
	gitWorktreeInput             ui.Handle
	gitBranchInput               ui.Handle
	ImagePrimary                 bool // listing is mostly images; auto-grid does not change the preferred view
	TreeExpanded                 map[string]bool
	TreeChildren                 map[string][]provider.Entry
	treeLoads                    map[string]*treeDirectoryLoad
	TreeErrors                   map[string]string
	TreeRows                     []TreeRow
	BackStack                    []string
	ForwardStack                 []string
	SortField                    SortField
	SortDesc                     bool
	ShowHidden                   bool
	ShowHiddenOverridden         bool
	ErrMsg                       string
	RemoteUnavailable            string
	remoteRetryTimer             *time.Timer

	DirAccess *dirAccessIssue
	// ChildDirAccess tracks subdirectories whose contents could not be read,
	// keyed by their cleaned path within the current directory.
	ChildDirAccess map[string]*dirAccessIssue

	// Per-directory-tab Preview Tabs & Recursive Split Tree
	PreviewRoot           *PreviewSplitNode
	ActivePreviewPaneID   uint64
	PreviewWidth          float32
	PreviewWidthManual    bool
	previewAdaptiveKey    string
	previewAdaptiveTier   PreviewWidthTier
	previewWidthAnimating bool
	previewSettledOpen    bool
	lastDirPaneWidth      float32
	curMainPaneWidth      float32
	previewTargetSpan     float32
	previewAnimating      bool
	previewAnim           ui.Animation
	ShowPreview           bool
	AutoPreview           bool
	pendingAutoPreview    pendingAutoPreviewState
	doubleClickSuppress   doubleClickSuppressState
	previewDragOvershoot  float32
	MultiCol              MultiColumnState

	// Gallery view state (a read-only filmstrip coupled to a top preview and side metadata).
	GalleryPreview        *PreviewTab
	galleryScroll         ui.ScrollState
	galleryPreviewDue     time.Time
	galleryPreviewHost    provider.HostID
	galleryPreviewPath    string
	galleryPreviewLoading bool
	galleryViewportW      float32
	galleryFallbackIdx    int
	galleryFallbackValid  bool
	galleryFilterAnchor   string
	galleryFilterActive   bool
	galleryModeActive     bool
	galleryMemory         map[string]galleryDirMemory
}

const autoPreviewExpandDelay = 200 * time.Millisecond

type pendingAutoPreviewState struct {
	due    time.Time
	hostID provider.HostID
	path   string
}

type doubleClickSuppressState struct {
	active bool
	hostID provider.HostID
	path   string
}

func (t *Tab) clearPendingAutoPreview() {
	if t != nil {
		t.pendingAutoPreview = pendingAutoPreviewState{}
	}
}

func (t *Tab) clearDoubleClickSuppress() {
	if t != nil {
		t.doubleClickSuppress = doubleClickSuppressState{}
	}
}

// selectionKeyForTab returns the SelectedSet key for an entry. The workspace
// virtual root keys by host+path so identical path strings on different
// hosts stay independent; ordinary directories keep the plain path.
func (t *Tab) selectionKeyForTab(ent provider.Entry) string {
	if t != nil && t.WorkspaceID != "" {
		return workspaceSelectionKey(ent.HostID, ent.Path)
	}
	return ent.Path
}

func (t *Tab) isPathSelected(path string, idx int) bool {
	if len(t.SelectedSet) > 0 {
		if t.WorkspaceID != "" {
			// Cross-host members may share a path string; the virtual root
			// keys selection by host+path (see workspaceSelectionKey).
			if idx >= 0 && idx < len(t.Filtered) {
				return t.SelectedSet[workspaceSelectionKey(t.Filtered[idx].HostID, t.Filtered[idx].Path)]
			}
			return t.SelectedSet[path]
		}
		return t.SelectedSet[path]
	}
	return t.SelectedIdx >= 0 && idx == t.SelectedIdx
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

func (t *Tab) deselectAll() {
	t.SelectedSet = nil
	t.SelectedIdx = -1
	t.AnchorIdx = -1
}

func (t *Tab) Title() string {
	if t.Onboarding {
		return "New Tab"
	}
	if t.WorkspaceID != "" {
		return t.WorkspaceName
	}
	return t.TitleForDir(t.Dir)
}

func (t *Tab) TitleForDir(dir string) string {
	if t.trashView() {
		return t.CategoryLbl
	}
	if t.CategoryID != "" {
		return t.CategoryLbl
	}
	if isS3Host(t.HostID) {
		return s3prov.DisplayPath(dir)
	}
	base := favorites.DisplayFallbackForOS(dir, "", "")
	if base == "" || base == "." {
		return dir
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
	dirRoot               *DirSplitNode
	activeDirPaneID       uint64
	nextDirID             uint64
	onboardingRecent      []recent.Item
	onboardingRecentAt    time.Time
	onboardingRecentGen   uint64
	onboardingSearchTimer *time.Timer
	onboardingSearchSched uint64
	closedTabs            []closedTabSnapshot
	lastDirDropPane       uint64
	lastDirDropZone       PreviewDropZone
	dirFolderHover        dirFolderHoverState
	homeDir               string
	favorites             []favoriteItem
	hostMetaMu            sync.Mutex
	hostMetaRefreshing    map[provider.HostID]bool
	sshProbeInFlight      map[provider.HostID]bool
	sshProbeAttempted     map[provider.HostID]sshProbeAttempt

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
	nativeImageCache       *nativeImageCache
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
	unsubLeaveFullScreen   func()
	videoFullscreen        *PreviewTab
	// Native video preferences live for this process only (shared across files).
	videoRate       float64
	videoVolume     float64
	videoVolumeSet  bool
	videoMuted      bool
	videoOpenPathFn func(string) (nativeVideoPlayer, error)
	videoOpenURLFn  func(string) (nativeVideoPlayer, error)
	// Native audio preferences live for this process only (shared across files,
	// separate from the video player's volume/rate).
	audioRate        float64
	audioVolume      float64
	audioVolumeSet   bool
	audioSavedVolume float64
	audioMuted       bool
	audioOpenFn      func(provider.Entry) (nativeAudioPlayer, error)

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
	quickWorkspaceID   string // non-empty when the palette is scoped to the current workspace (Q18)
	quickSearchCancel  context.CancelFunc
	quickSearchAsyncFn func(fn func())
	quickSearchTimer   *time.Timer
	quickSearchSched   uint64
	quickPendingQ      string
	quickSearchDelay   time.Duration // tests set this to force a debounce delay; 0 uses the default
	quickSearchWake    func(fn func())
	quickCommandSel    int

	// Command panel ($ mode) risk ack, output scroll, and Save Tool Action modal state.
	commandRiskAcked    bool
	commandOutputScroll ui.ScrollState
	commandSaveOpen     bool
	commandSaveName     string
	commandSaveAliases  string
	commandSaveCommand  string
	commandSaveHost     provider.HostID
	commandSaveDir      string
	commandSaveErr      string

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

	// Workspace sidebar + editor modal state
	workspaces           []config.WorkspaceConfig
	workspaceEditOpen    bool
	workspaceEditID      string // empty = creating
	workspaceEditStep    int
	workspaceEditName    string
	workspaceEditIcon    string
	workspaceEditColor   string
	workspaceEditMembers []config.WorkspaceMemberConfig
	workspaceEditErr     string
	// workspaceEditBaseSnapshot deep-copies the definition being edited at
	// open time; saving compares against the current definition so a peer
	// window's rewrite is detected (warn-then-overwrite, Q24). The
	// workspaceEditBaseRev counter is kept only as a cheap same-window hint.
	workspaceEditBaseSnapshot     *config.WorkspaceConfig
	workspaceEditBaseRev          int
	workspaceEditConfirmOverwrite bool
	workspacePickerHost           provider.HostID
	workspacePickerDir            string
	workspacePickerEntries        []provider.Entry
	workspacePickerErr            string
	workspacePickerSelectedKey    string
	workspaceMemberSelectedKey    string
	workspacePickerConnectingHost provider.HostID
	workspacePickerConnectGen     int
	workspaceDeleteOpen           bool
	workspaceDeleteID             string
	workspaceDeleteName           string
	workspaceDeleteTab            *Tab
	workspaceDeleteEntries        []provider.Entry
	workspaceDeleteDirWarn        bool
	// workspacePendingRealDelete holds the member entries whose real files
	// were (or will be) deleted by an async provider flow; the references
	// are removed from the workspace only after the underlying deletion
	// succeeds. Consumed by the flow's finish callback / failure note.
	workspacePendingRealDelete []provider.Entry
	workspaceMemberVersion     int

	// Multi-selection marquee, top-tab drag hover auto-switch, and move conflict modal
	marquee        marqueeState
	dragHoverTab   *Tab
	dragHoverSince time.Time
	// Move conflict modal
	moveConflictOpen bool
	moveConflict     *moveConflictState

	// Unified Transfer UI state (Settings -> Transfers, Conflict dialog, Remote Directory Picker)
	transferScopeAll       bool
	transferFilter         string
	transferBandwidthInput string
	transferBandwidthErr   string
	transferExpanded       map[string]bool
	transferSeenCompleted  map[string]bool
	transferConflictOpen   bool
	transferConflict       *transferConflictState
	remotePickerOpen       bool
	remotePicker           *remotePickerState
	unsubTransfers         func()
	unsubFileOps           func()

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

	// MCP gateway settings state
	settingsMCPDevices          []engine.HostDevice
	settingsMCPDevicesErr       string
	settingsMCPDevicesSet       bool
	settingsMCPClients          []clientcfg.ClientSpec
	settingsMCPAudit            []store.MCPAuditRecord
	settingsMCPAuditErr         string
	settingsMCPAuditResult      string
	settingsMCPAuditHost        string
	settingsMCPAuditClient      string
	settingsMCPAuditTime        string
	settingsMCPSubTab           string
	settingsMCPAuditLoaded      bool
	settingsMCPAuditCount       int
	settingsMCPAuditExpandedID  int64
	settingsMCPAuditClientOpen  bool
	settingsMCPAuditTimeOpen    bool
	settingsMCPManualPathOpen   bool
	settingsMCPManualPathHost   string
	mcpRootPickerOpen           bool
	mcpRootPicker               *mcpRootPickerState
	settingsMCPGuardrailOpen    bool
	settingsMCPFeedback         string
	settingsMCPFeedbackErr      bool
	settingsMCPRootInput        string
	mcpClientOptsFn             func() clientcfg.Options
	mcpStatusProvider           func() MCPGatewayStatus
	onMCPConfigChanged          func(config.MCPConfig)
	settingsSemanticProvider    string
	settingsSemanticEndpoint    string
	settingsSemanticModel       string
	settingsSemanticAPIKey      string
	settingsSemanticFeedback    string
	settingsSemanticFeedbackErr bool
	onSemanticConfigChanged     func(config.SemanticConfig)
	syncPickerTargetDeviceOnly  bool
	pickSyncSourceDirFn         func(defaultDir string) (string, bool)
	pickMCPRootsFn              func(defaultDir string) []string
	unsubSync                   func()

	// Unified Settings page state
	mountSettingsStatus      mountdep.Status
	mountSettingsChecked     bool
	mountSettingsFeedback    string
	mountSettingsFeedbackErr bool
	mountGuideOpen           bool
	mountDetectFn            func(context.Context) mountdep.Status
	mountInstallFn           func(context.Context) error
	mountUnmountAllFn        func(context.Context) error
	settingsOpen             bool
	settingsPageProgress     float32
	settingsCompactLayout    bool
	settingsCompactMenuOpen  bool
	settingsTab              string
	settingsAppResourceTab   string
	settingsLangOpen         bool
	settingsDefaultAppOpen   [9]bool
	versionCopiedAt          time.Time
	settingsDevices          []engine.HostDevice
	settingsDevicesErr       string
	settingsDevicesSet       bool
	remoteRetryDelay         time.Duration

	// Operation history / timeline (lazy-loaded only when the page opens)
	timelineLoaded         bool
	timelineErr            string
	timelineRows           []store.OperationRecord
	timelinePage           int
	timelineTotal          int
	timelineScroll         ui.ScrollState
	timelineFilter         timelineFilterState
	timelineSelectedID     int64
	timelineSelected       *store.OperationRecord
	timelineDrawer         *timelineDrawerState
	timelineDrawerProgress float32
	timelineTechOpen       bool
	timelineBatchRows      []store.OperationRecord
	timelineBatchErr       string
	timelineFeedback       string
	timelineFeedbackErr    bool
	timelineSelectOpen     map[string]*bool
	timelineHosts          []engine.HostDevice
	timelineHostsLoaded    bool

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
	addHostOpen              bool
	addHostMode              string // "add" | "edit"
	addHostKind              string // "daemon" | "ssh" | "smb" | "webdav" | "s3" | "netloc" | "unc"
	addHostNetworkKind       string // last selected network type: ssh | smb | webdav | netloc
	addHostIsRelay           bool
	addHostFromSettings      bool
	addHostEditID            provider.HostID
	addHostName              string
	addHostEndpoint          string
	addHostCode              string
	addHostSSHUser           string
	addHostSSHKey            string
	addHostSSHPass           string
	addHostSSHRoot           string
	addHostSSHProxyJump      string
	addHostSSHImportAlias    string
	addHostSSHKeyPassphrase  string
	addHostSSHKeyPersist     bool
	addHostSSHHasPassword    bool
	addHostSSHClearPass      bool
	addHostSMBAddr           string
	addHostSMBPort           string
	addHostSMBShare          string
	addHostSMBRoot           string
	addHostSMBUser           string
	addHostSMBPass           string
	addHostSMBDomain         string
	addHostSMBHasPassword    bool
	addHostSMBClearPass      bool
	addHostWebDAVURL         string
	addHostWebDAVRoot        string
	addHostWebDAVUser        string
	addHostWebDAVPass        string
	addHostWebDAVToken       string
	addHostWebDAVAuth        string
	addHostWebDAVHasPassword bool
	addHostWebDAVHasToken    bool
	addHostWebDAVClearCred   bool
	addHostS3HasCredentials  bool
	addHostErr               string
	addHostBusy              bool
	addHostPickingKey        bool

	// rclone.conf import modal state
	rcloneImportOpen    bool
	rcloneImportPath    string
	rcloneImportPreview *engine.RcloneImportPreview
	rcloneImportErr     string
	rcloneImportBusy    bool
	rcloneImportResult  *engine.RcloneImportResult
	rcloneImportApplied bool
	rcloneApplyFn       func(context.Context, string, []string) (engine.RcloneImportResult, error)
	rclonePickFileFn    func(defaultPath string) (string, error)

	pairingSession       *connectivity.PairingSession
	pairingQR            *ui.Bitmap
	pairingQRURL         string
	pairingCancel        context.CancelFunc
	pairingState         string
	pairingErr           string
	confirmHostRemovalFn func(name string) bool
	pickSSHKeyFn         func(defaultPath string) (string, error)
	sshConfigHosts       []sshprov.SSHConfigHost
	sshConfigLoadErr     string
	sshConfigLoaded      bool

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

	// Window chrome, interaction tracking, and multi-window support
	chromePlatform       string // defaults to runtime.GOOS ("darwin" | "linux" | "windows")
	initialHostID        provider.HostID
	initialDir           string
	windowInteracted     bool
	openWindowFn         func(target WindowTarget)
	closeWindowFn        func()
	unsubSpace           func()
	spaceResultOpen      bool
	spaceResult          *spacepkg.BatchResult
	spaceResultTitle     string
	spaceItems           []spacepkg.Item
	spaceStatuses        map[string]string
	spaceStagedKeys      map[string]bool
	spaceSelected        map[string]bool
	spaceAnchorID        string
	spaceScroll          ui.ScrollState
	spaceMarquee         spacePanelMarquee
	fileDragActive       bool
	fileDragSticky       bool
	fileDragTab          *Tab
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
	deferredInit         bool
	favoritesLoading     bool
	favoritesSkeleton    delayedSkeleton
	favDrag              favoriteDragState
	firstFrameFired      bool
	onFirstFrame         func()
	onStartupTiming      func(stage string, dur time.Duration)
	onLargeDirectoryLoad func(int)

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
	editorModel          *imageEditorModel
	editorInfo           preview.ImageEditorInfo
	editorToastKey       string
	editorToastTimer     *time.Timer
	editorChecker        *ui.Bitmap
	editorCheckerKey     string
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
				a.reloadSpaceItems()
				return
			}
			go win.Update(func() {
				if a.win == nil {
					return
				}
				a.reloadSpaceItems()
			})
		})
		a.reloadSpaceItems()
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
		a.rebuildWorkspacesFromConfig()
		if first.CategoryID == "" {
			first.DirLoading = true
		} else {
			first.CategoryLoading = true
		}
		return a
	}

	a.refreshICloudStatus()
	a.favorites = resolveFavorites(home, a.snapshotFavoritesConfig())
	a.rebuildWorkspacesFromConfig()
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

// SetMCPStatusProvider configures the live MCP gateway status source.
func (a *App) SetMCPStatusProvider(fn func() MCPGatewayStatus) {
	a.mcpStatusProvider = fn
}

// SetMCPClientOptionsProvider configures how Settings resolves the Sonar binary
// path and platform config paths when writing AI client configurations.
func (a *App) SetMCPClientOptionsProvider(fn func() clientcfg.Options) {
	a.mcpClientOptsFn = fn
}

// SetOnMCPConfigChanged configures a callback notified after an MCP setting is
// changed and normalized so the live gateway can restart or reload.
func (a *App) SetOnMCPConfigChanged(fn func(config.MCPConfig)) {
	a.onMCPConfigChanged = fn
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

// SyncFromConfig pulls updated shared preferences (theme, language) into this window.
func (a *App) SyncFromConfig() {
	if a.editorActive {
		if a.win != nil {
			a.win.Update(a.syncImageEditorPreferences)
		} else {
			a.syncImageEditorPreferences()
		}
		return
	}
	apply := func() {
		a.refreshShortcutKeymap()
		a.themeMode = config.NormalizeThemeMode(a.eng.Config.Theme)
		a.applyResolvedTheme()

		newTR := i18n.New(a.eng.Config.Language)
		if newTR.Lang() != a.tr.Lang() {
			a.tr = newTR
			a.eng.Preview.SetLang(newTR.Lang())
			a.cancelQuickSearch()
			for _, tab := range a.allTabs() {
				if tab.CategoryID != "" {
					if tab.nativeTagView() {
						tab.CategoryLbl = "#" + tab.NativeTagName
					} else if tab.recentView() {
						tab.CategoryLbl = a.t("sidebar.recent")
					} else if tab.appResourceView() {
						tab.CategoryLbl = a.appResourceLabel()
						a.applyAppResourceFilterAndSections(tab, false)
					}
				} else {
					a.applyFilterAndSort(tab)
				}
			}
			a.refreshAllPreviewLanguages()
		}
		a.applyGitAutoTreeToOpenTabs(a.eng.Config.GitAutoTree)
		a.applyImageAutoGridToOpenTabs(a.eng.Config.ImageAutoGrid)
		a.applyShowHiddenDefaultToOpenTabs(a.eng.Config.ShowHidden)
		a.syncTransferRuntimeFromConfig()
		a.syncTransferBandwidthInput()
		a.rebuildFavoritesFromConfig()
		a.rebuildWorkspacesFromConfig()
		// Refresh open workspace roots so peer-window edits (add/remove/
		// rename members, reorder) show up in this window too (Q24).
		for _, ws := range a.workspaces {
			a.refreshWorkspaceTabs(ws.ID)
		}
		for _, tab := range a.allTabs() {
			if tab.workspaceView() {
				if _, ok := a.workspaceByID(tab.WorkspaceID); !ok {
					a.handleWorkspaceDeleted(tab.WorkspaceID)
				}
			} else if tab.WorkspaceCtxID != "" {
				if _, ok := a.workspaceByID(tab.WorkspaceCtxID); !ok {
					a.clearWorkspaceMemberContext(tab)
				}
			}
		}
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
	if dirty := a.allDirtyPreviewTabs(); len(dirty) > 0 {
		a.confirmDiscardDirtyPreviewTabs(dirty, a.closeWindowNow)
		return
	}
	a.closeWindowNow()
}

func (a *App) closeWindowNow() {
	a.saveBrowserSession()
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
	a.openOnboardingTabInPane(a.activeDirPaneID)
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
	if pane := a.activeDirPane(); pane != nil {
		if act := pane.activeTab(); act != nil {
			a.closeDirTab(pane.ID, act.ID)
			return
		}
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
	if a.editorActive {
		name := a.editorInfo.Name
		if name == "" {
			name = filepath.Base(a.editorInfo.Path)
		}
		if name == "" || name == "." {
			name = "Image"
		}
		return a.tf("imageeditor.window_title", name)
	}
	if t := a.curTab(); t != nil {
		if t.workspaceView() && strings.TrimSpace(t.WorkspaceName) != "" {
			return "Sonar — " + t.WorkspaceName
		}
		if t.WorkspaceCtxID != "" && t.workspaceCtxValid() {
			name := strings.TrimSpace(t.WorkspaceCtxName)
			if name == "" {
				if ws, ok := a.workspaceByID(t.WorkspaceCtxID); ok {
					name = ws.Name
				}
			}
			if name != "" {
				return "Sonar — " + name
			}
		}
	}
	return "Sonar"
}

func (a *App) updateWindowTitle() {
	if a.win != nil {
		a.win.SetTitle(a.WindowTitle())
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
	if a.totalTabCount() != 1 || a.dirPaneCount() != 1 {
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

// SelectDevice opens hostID like a sidebar location in the current tab.
// Remote devices are ordinary folders now; use context menus for new tabs,
// windows, or split panes.
func (a *App) SelectDevice(hostID provider.HostID, targetDir string) {
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	if targetDir == "" {
		targetDir = a.hostHomeDir(hostID)
	}
	targetDir = cleanPathForHost(hostID, targetDir)
	t := a.curTab()
	if t == nil {
		return
	}
	if hostID == provider.LocalHostID && t.HostID == provider.LocalHostID && t.CategoryID == "" &&
		!t.workspaceView() && samePathForHost(provider.LocalHostID, t.Dir, targetDir) {
		return
	}
	a.navigateSidebarLocation(t, hostID, targetDir)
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
	for _, tab := range a.allTabs() {
		if tab.CategoryID != "" {
			if tab.nativeTagView() {
				tab.CategoryLbl = "#" + tab.NativeTagName
			} else if tab.recentView() {
				tab.CategoryLbl = a.t("sidebar.recent")
			} else if tab.appResourceView() {
				tab.CategoryLbl = a.appResourceLabel()
				a.applyAppResourceFilterAndSections(tab, false)
			}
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
	a.saveBrowserSession()
	a.eng.Config.Theme = a.ThemeMode()
	cfgCopy := a.eng.SnapshotConfig()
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
	if a.editorActive {
		a.attachImageEditorWindow(win)
		return
	}
	a.thumbs.SetOnReady(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.thumbs.SetFileIconLoader(mygo.Shell.FileIcon)
	a.thumbs.SetRemoteFileIconLoader(a.loadRemoteFileIcon)
	if a.eng != nil && runtime.GOOS != "darwin" {
		a.eng.SetConnectFileIcon(func(path string, size int) ([]byte, error) {
			return mygo.Shell.FileIcon(path, size)
		})
	}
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
				a.scheduleDevModeWatcherRefresh()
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
	if a.unsubPreviewState != nil {
		a.unsubPreviewState()
	}
	if a.unsubLeaveFullScreen != nil {
		a.unsubLeaveFullScreen()
		a.unsubLeaveFullScreen = nil
	}
	a.unsubLeaveFullScreen = win.OnLeaveFullScreen(func() {
		if a.win != nil {
			a.win.Update(func() { a.onWindowLeftFullScreen() })
			return
		}
		a.onWindowLeftFullScreen()
	})
	a.unsubPreviewToolbar = a.eng.Preview.AddOnToolbarChanged(func(string) {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.unsubPreviewState = a.eng.Preview.AddOnStateChanged(func(state preview.PreviewState) {
		apply := func() { a.applyPreviewState(state) }
		if a.win != nil {
			a.win.Update(apply)
			return
		}
		apply()
	})
	a.unsubPreviewSaved = a.eng.Preview.AddOnSaved(func(hostID provider.HostID, path string) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = a.tf("note.saved", filepath.Base(path))
				a.applyPreviewSaved(hostID, path)
				a.reloadVisibleTabs()
				a.refreshPreviewTabsForSavedFile(hostID, path)
				a.refreshDevTabsAfterSave(hostID, path)
			})
		} else {
			a.applyPreviewSaved(hostID, path)
			a.reloadVisibleTabs()
			a.refreshDevTabsAfterSave(hostID, path)
		}
	})
	a.eng.Preview.SetOnOpenExternal(a.openExternalURL)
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
	if a.unsubFocus != nil {
		a.unsubFocus()
		a.unsubFocus = nil
	}
	if a.eng != nil && a.eng.Updater != nil {
		a.unsubUpdater = a.eng.Updater.Subscribe(func(updater.State) {
			if a.win != nil {
				a.win.Invalidate()
			}
		})
	}
	if a.unsubFocus != nil {
		a.unsubFocus()
		a.unsubFocus = nil
	}
	if a.unsubSystemClipboard != nil {
		a.unsubSystemClipboard()
		a.unsubSystemClipboard = nil
	}
	if bridge := a.systemClipboardBridge(); bridge != nil {
		a.unsubSystemClipboard = bridge.Subscribe(func() {
			if win := a.win; win != nil {
				win.Update(func() {
					if a.win == nil {
						return
					}
					a.syncSystemClipboard()
					win.Invalidate()
				})
			}
		})
	}
	a.unsubFocus = win.OnFocus(func() {
		if a.win != nil {
			a.win.Update(func() {
				a.syncSystemClipboard()
				a.refreshVisibleRecentTabsOnFocus()
				a.refreshVisibleAppResourceTabsOnFocus()
				a.reloadSpaceItems()
				a.retryVisibleDirPermissionTabs()
				a.refreshLocationsAsync()
				a.refreshDevTabsOnFocus()
				a.notifyMenuStateIfChanged()
				win.Invalidate()
			})
		}
	})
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
	win := a.win
	hostID := first.HostID
	dir := first.Dir
	gen := first.DirGen
	selectFile := first.initialSelectFile
	first.initialSelectFile = ""
	home := a.homeDir
	favSnap := a.snapshotFavoritesConfig()
	icloudEnabled := a.icloudEnabled()

	a.delaySkeleton(&a.favoritesSkeleton, nil)
	a.refreshLocationsAsync()
	a.startMacVolumesWatcher()
	go func() {
		favs := resolveFavorites(home, favSnap)
		win.Update(func() {
			if a.favoritesLoading {
				a.favorites = favs
				a.favoritesLoading = false
				a.favoritesSkeleton.reset()
			}
		})
	}()

	if first.CategoryID != "" {
		a.loadTab(first)
		return
	}

	a.delaySkeleton(&first.dirSkeleton, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	first.dirCancel = cancel
	go func() {
		defer cancel()
		t0 := time.Now()
		var icStatus icloud.Status
		if icloudEnabled {
			icStatus = a.detectICloudStatus()
		}
		var entries []provider.Entry
		var listErr error
		var next string
		if p, ok := a.eng.Registry.Get(hostID); ok {
			entries, next, listErr = a.listDirectoryPage(ctx, p, dir, "")
		} else {
			listErr = fmt.Errorf("%s", a.t("note.host_unavailable"))
		}
		if a.onStartupTiming != nil {
			a.onStartupTiming("initial_dir_load", time.Since(t0))
		}
		win.Update(func() {
			if a.win != win {
				return
			}
			if icloudEnabled {
				a.applyDetectedICloudStatus(icStatus)
			}
			if first.DirGen != gen {
				return
			}
			first.dirCancel = nil
			first.DirLoading = false
			first.dirSkeleton.reset()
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
			a.hydrateNativeTagsAsync(first, hostID, dir, gen, entries)
			if a.isGalleryActive(first) {
				a.restoreGallerySelectionAfterLoad(first, selectFile)
			} else if selectFile != "" && a.selectPathInTab(first, selectFile) {
				a.maybeAutoExpandPreviewForSelection(first)
			}
			a.syncActiveDirWatches()
			if first == a.curTab() {
				a.syncPreview()
				a.continueS3Search(first)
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
	a.stopMacVolumesWatcher()
	a.cancelAllConfirmRequests()
	a.favoritesLoading = false
	a.favoritesSkeleton.reset()
	a.cancelQuickSearch()
	if a.dirSizes != nil {
		a.dirSizes.Close()
		a.dirSizes = nil
	}
	if a.gridCounts != nil {
		a.gridCounts.Close()
		a.gridCounts = nil
	}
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
	if a.unsubTransfers != nil {
		a.unsubTransfers()
		a.unsubTransfers = nil
	}
	if a.unsubFileOps != nil {
		a.unsubFileOps()
		a.unsubFileOps = nil
	}
	if a.unsubSync != nil {
		a.unsubSync()
		a.unsubSync = nil
	}
	if a.unsubSpace != nil {
		a.unsubSpace()
		a.unsubSpace = nil
	}
	a.cancelQuickSearch()
	for _, tab := range a.allTabs() {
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
	if a.unsubPreviewState != nil {
		a.unsubPreviewState()
		a.unsubPreviewState = nil
	}
	if a.unsubLeaveFullScreen != nil {
		a.unsubLeaveFullScreen()
		a.unsubLeaveFullScreen = nil
	}
	if a.unsubTheme != nil {
		a.unsubTheme()
		a.unsubTheme = nil
	}
	if a.unsubUpdater != nil {
		a.unsubUpdater()
		a.unsubUpdater = nil
	}
	if a.unsubFocus != nil {
		a.unsubFocus()
		a.unsubFocus = nil
	}
	if a.unsubSystemClipboard != nil {
		a.unsubSystemClipboard()
		a.unsubSystemClipboard = nil
	}
	if a.dirWatcher != nil {
		_ = a.dirWatcher.Close()
		a.dirWatcher = nil
	}
	if a.devChangesTimer != nil {
		a.devChangesTimer.Stop()
		a.devChangesTimer = nil
	}
	if a.thumbs != nil {
		a.thumbs.SetFileIconLoader(nil)
		a.thumbs.SetRemoteFileIconLoader(nil)
		a.thumbs.SetOnReady(nil)
		a.thumbs.Close()
	}
	if a.appNames != nil {
		a.appNames.Close()
	}
	a.destroyAllPreviewWebViews()
	if a.editorActive {
		if a.editorNoticeTimer != nil {
			a.editorNoticeTimer.Stop()
			a.editorNoticeTimer = nil
		}
		if a.editorToastTimer != nil {
			a.editorToastTimer.Stop()
			a.editorToastTimer = nil
		}
		a.editorModel = nil
		a.editorChecker = nil
		a.editorCheckerKey = ""
		a.editorToastKey = ""
		if a.eng != nil && a.eng.Preview != nil && a.editorSessionID != "" {
			a.eng.Preview.CloseImageEditor(a.editorSessionID)
			a.editorSessionID = ""
		}
	}
	a.win = nil
}

func (a *App) curTab() *Tab {
	pane := a.activeDirPane()
	if pane == nil {
		return nil
	}
	return pane.activeTab()
}

func (a *App) reloadVisibleTabs() {
	for _, t := range a.visibleDirTabs() {
		a.refreshTabPreserveSelection(t)
	}
}

// refreshLiveLocalTabs auto-refreshes visible local directories on real-time fsnotify index updates
// without disturbing the user's current selection or active path input.
func (a *App) refreshLiveLocalTabs() {
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.DirLoading {
			continue
		}
		a.refreshTabPreserveSelection(t)
	}
}

func (a *App) refreshDirsIfVisible(dirs []string) {
	a.invalidateDirSizes(dirs...)
	dirty := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		dirty[filepath.Clean(d)] = true
	}
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.DirLoading {
			continue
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
			continue
		}
		if len(dirtyExpanded) > 0 {
			a.refreshExpandedTreeDirs(t, dirtyExpanded)
			a.syncPreviewForTab(t)
		}
	}
}

func (a *App) syncActiveDirWatches() {
	a.syncDirSizeScopes()
	if a.dirWatcher == nil {
		return
	}
	seen := make(map[string]bool)
	var dirs []string
	addDir := func(d string) {
		if d == "" {
			return
		}
		clean := filepath.Clean(d)
		if seen[clean] {
			return
		}
		seen[clean] = true
		dirs = append(dirs, d)
	}
	const maxWatchedTotal = 128
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.Dir == "" {
			continue
		}
		addDir(t.Dir)
		if a.icloudStatus.Available && icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, t.Dir) {
			addDir(a.icloudStatus.MobileDocsDir)
		}
		if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
			for exp := range t.TreeExpanded {
				if len(dirs) >= maxWatchedTotal {
					break
				}
				addDir(exp)
			}
		}
	}
	a.dirWatcher.SetDirs(dirs...)
}

func (a *App) refreshTabPreserveSelection(t *Tab) {
	if t == nil {
		return
	}
	if t.HostID == provider.LocalHostID && t.CategoryID == "" {
		a.invalidateDirSizes(t.Dir)
	}
	if t.HostID != provider.LocalHostID {
		a.refreshRemoteHostMetadataAsync(t.HostID)
	}
	wasLoading := t.DirLoading
	var prevPath string
	prevIdx := t.SelectedIdx
	if !wasLoading {
		if ent, ok := a.selectedEntry(t); ok {
			prevPath = ent.Path
		}
	}
	if isS3Host(t.HostID) && t.CategoryID == "" && (a.win != nil || a.dirLoadAsyncFn != nil) {
		if a.isGalleryActive(t) {
			a.clearGalleryPreview(t)
			t.galleryFallbackIdx = prevIdx
			t.galleryFallbackValid = prevPath != ""
		}
		a.loadDirAsync(t, t.HostID, t.Dir, prevPath)
		return
	}
	a.loadTabInternal(t, wasLoading)
	if a.effectiveViewMode(t) == ViewTree {
		a.refreshExpandedTreeDirs(t, nil)
	}
	found := false
	if prevPath != "" {
		found = a.selectPathInTab(t, prevPath)
	}
	if a.isGalleryActive(t) {
		if !found {
			t.SelectedSet = nil
			if len(t.Filtered) > 0 {
				idx := prevIdx
				if idx < 0 {
					idx = 0
				}
				if idx >= len(t.Filtered) {
					idx = len(t.Filtered) - 1
				}
				t.SelectedIdx = idx
				t.AnchorIdx = idx
			} else {
				t.deselectAll()
			}
		}
		a.clearGalleryPreview(t)
	}
	a.pruneSelectionSet(t)
	a.syncPreviewForTab(t)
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

func (a *App) folderSortForTab(t *Tab) (SortField, bool) {
	if t == nil {
		return SortName, false
	}
	if t.CategoryID != "" && t.SortField == SortAdded {
		return SortName, false
	}
	return t.SortField, t.SortDesc
}

func (a *App) folderSort(category bool) (SortField, bool) {
	t := a.curTab()
	if t == nil {
		return SortName, false
	}
	if category && t.SortField == SortAdded {
		return SortName, false
	}
	return t.SortField, t.SortDesc
}

func (a *App) categorySortFieldForTab(t *Tab) store.NativeTagSort {
	if t == nil {
		return store.NativeTagSortName
	}
	switch t.SortField {
	case SortSize:
		return store.NativeTagSortSize
	case SortModified:
		return store.NativeTagSortModified
	default:
		return store.NativeTagSortName
	}
}

func (t *Tab) resetDirLoading() {
	if t == nil {
		return
	}
	if t.remoteRetryTimer != nil {
		t.remoteRetryTimer.Stop()
		t.remoteRetryTimer = nil
	}
	t.RemoteUnavailable = ""
	t.DirGen++
	t.s3Next = ""
	t.s3LoadingMore = false
	t.s3PageSkeleton.reset()
	t.s3AutoPage = false
	t.s3PageErr = ""
	if t.dirCancel != nil {
		t.dirCancel()
		t.dirCancel = nil
	}
	t.dirSkeleton.reset()
	t.DirLoading = false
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
	t.categorySkeleton.reset()
	t.CategoryLoading = false
	t.CategoryLoadingMore = false
	t.CategoryHasMore = false
	t.CategoryTotal = 0
}

func (t *Tab) clearBrowsingResults() {
	t.Entries = nil
	t.Filtered = nil
	t.TreeRows = nil
	t.ChildDirAccess = nil
	t.deselectAll()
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
			NativeTags:      r.NativeTags,
			NativeTagsKnown: r.NativeTagsKnown,
		})
	}
	return entries
}

func (a *App) loadCategoryPage(t *Tab, appendPage bool, resetScroll bool) {
	if t == nil || !t.nativeTagView() {
		return
	}
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	if appendPage {
		if t.CategoryLoading || t.CategoryLoadingMore || !t.CategoryHasMore {
			return
		}
		t.CategoryLoadingMore = true
	} else {
		t.DirAccess = nil
		t.resetCategoryLoading()
		t.CategoryLoading = true
		t.CategoryTotal = a.nativeTagCount(t.NativeTagKey)
		t.ErrMsg = ""
	}
	a.delaySkeleton(&t.categorySkeleton, nil)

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
	_, sortDesc := a.folderSortForTab(t)
	sortBy := a.categorySortFieldForTab(t)
	filter := strings.TrimSpace(t.FilterText)
	nativeKey := t.NativeTagKey
	loadPage := func(ctx context.Context) ([]store.FileRecord, bool, error) {
		res, err := a.eng.Store.FilesByNativeTagPage(ctx, store.NativeTagPageOptions{
			HostID:   hostID,
			TagKey:   nativeKey,
			Filter:   filter,
			SortBy:   sortBy,
			SortDesc: sortDesc,
			Offset:   offset,
			Limit:    categoryPageSize,
		})
		return res.Records, res.HasMore, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.categoryCancel = cancel

	applyResult := func(records []store.FileRecord, hasMore bool, err error) {
		defer cancel()
		if t.CategoryGen != gen || t.CategoryID != catID {
			return
		}
		t.categoryCancel = nil
		t.categorySkeleton.reset()
		t.CategoryLoading = false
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
				}
			}
			t.Filtered = t.Entries
		} else {
			t.Entries = pageEntries
			t.Filtered = t.Entries
			if resetScroll {
				t.TreeRows = nil
				t.deselectAll()
				t.ListState = ui.ListState{}
				t.GridState = gridViewState{}
			}
			if t.SelectedIdx >= len(t.Filtered) {
				if len(t.Filtered) == 0 {
					t.SelectedIdx = -1
					t.AnchorIdx = -1
				} else {
					t.SelectedIdx = len(t.Filtered) - 1
				}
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
		if !appendPage {
			a.syncPreviewForTab(t)
		}
		a.syncDirSizeScopes()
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
	if t.workspaceView() {
		a.applyFilterAndSort(t)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.recentView() {
		a.applyRecentFilterAndSections(t, true)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.appResourceView() {
		a.applyAppResourceFilterAndSections(t, true)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		return
	}
	t.resetCategoryLoading()
	t.clearBrowsingResults()
	t.ErrMsg = ""

	if a.win == nil || a.categoryLoadAsyncFn != nil {
		a.loadCategoryPage(t, false, true)
		return
	}
	catID := t.CategoryID
	gen := t.CategoryGen
	win := a.win
	t.categoryFilterTimer = time.AfterFunc(120*time.Millisecond, func() {
		win.Update(func() {
			if t.CategoryID == catID && t.CategoryGen == gen {
				a.loadCategoryPage(t, false, true)
			}
		})
	})
}

func (a *App) loadTab(t *Tab) {
	a.loadTabInternal(t, true)
}

func (a *App) loadTabInternal(t *Tab, resetView bool) {
	if t == nil || t.Onboarding {
		return
	}
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	ctx := context.Background()
	t.resetDirLoading()
	t.ErrMsg = ""
	t.DirAccess = nil

	if t.trashView() {
		if resetView {
			t.resetTreeState()
			t.ViewMode = ViewList
		}
		a.loadTrashItems(t, resetView)
		return
	}

	if t.CategoryID != "" {
		a.clearDirTraits(t)
		if resetView {
			t.resetTreeState()
			a.applyAutoViewMode(t)
		}
		if t.workspaceView() {
			if t.WorkspaceLoading {
				return
			}
			a.navigateWorkspace(t, t.WorkspaceID, false)
			return
		}
		if t.recentView() {
			a.loadRecentItems(t, resetView)
			return
		}
		if t.appResourceView() {
			a.loadAppResourceItems(t, resetView)
			return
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
		if t.HostID != provider.LocalHostID {
			t.RemoteUnavailable = remoteUnavailableOffline
			a.scheduleRemoteHostRetry(t, t.HostID, t.Dir)
		}
		t.DirAccess = nil
		a.clearDirTraits(t)
		if resetView {
			a.applyAutoViewMode(t)
		}
		return
	}
	entries, next, err := a.listDirectoryPage(ctx, p, t.Dir, "")
	if err != nil {
		a.applyDirLoadError(t, t.HostID, t.Dir, err)
		t.Entries = nil
		t.Filtered = nil
		t.TreeRows = nil
		a.clearDirTraits(t)
		if resetView {
			a.applyAutoViewMode(t)
		}
		return
	}
	t.DirAccess = nil
	a.enrichTrashEntries(t.HostID, t.Dir, entries)
	t.Entries = entries
	t.s3Next = next
	a.syncNativeTagsForEntries(ctx, t.HostID, entries)
	a.setDirTraits(t, entries)
	if resetView {
		a.applyAutoViewMode(t)
	}
	a.applyFilterAndSort(t)
	a.hydrateNativeTagsAsync(t, t.HostID, t.Dir, t.DirGen, entries)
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
	t.resetDirLoading()
	gen := t.DirGen
	t.ErrMsg = ""
	t.DirAccess = nil

	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		t.ErrMsg = a.t("note.host_unavailable")
		if hostID != provider.LocalHostID {
			t.RemoteUnavailable = remoteUnavailableOffline
			a.scheduleRemoteHostRetry(t, hostID, dir)
		}
		t.DirAccess = nil
		t.Entries = nil
		t.Filtered = nil
		t.TreeRows = nil
		a.clearDirTraits(t)
		t.resetTreeState()
		a.applyAutoViewMode(t)
		return
	}

	t.DirLoading = true
	a.delaySkeleton(&t.dirSkeleton, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.dirCancel = cancel

	applyResult := func(entries []provider.Entry, next string, listErr error) {
		defer cancel()
		if t.DirGen != gen || t.HostID != hostID || t.Dir != dir || t.CategoryID != "" {
			return
		}
		t.dirCancel = nil
		t.dirSkeleton.reset()
		t.DirLoading = false
		t.resetTreeState()
		t.deselectAll()
		t.ListState = ui.ListState{}
		t.GridState = gridViewState{}
		t.TreeState = ui.ListState{}

		if listErr != nil {
			if ctx.Err() == context.Canceled {
				return
			}
			a.applyDirLoadError(t, hostID, dir, listErr)
			t.Entries = nil
			t.Filtered = nil
			t.TreeRows = nil
			a.clearDirTraits(t)
			a.applyAutoViewMode(t)
			return
		}

		t.ErrMsg = ""
		t.DirAccess = nil
		a.enrichTrashEntries(hostID, dir, entries)
		t.Entries = entries
		t.s3Next = next
		a.syncNativeTagsForEntries(ctx, hostID, entries)
		a.setDirTraits(t, entries)
		a.applyAutoViewMode(t)
		a.applyFilterAndSort(t)
		a.hydrateNativeTagsAsync(t, hostID, dir, gen, entries)
		if a.isGalleryActive(t) {
			a.restoreGallerySelectionAfterLoad(t, selectFile)
		} else if selectFile != "" && a.selectPathInTab(t, selectFile) {
			a.maybeAutoExpandPreviewForSelection(t)
		}
		if !isS3Host(hostID) {
			a.eng.Search.RecordVisitAsync(hostID, t.Dir)
		}
		a.syncActiveDirWatches()
		a.syncPreviewForTab(t)
		if t == a.curTab() {
			a.continueS3Search(t)
		}
	}

	if a.dirLoadAsyncFn != nil {
		a.dirLoadAsyncFn(func() {
			entries, next, err := a.listDirectoryPage(ctx, p, dir, "")
			applyResult(entries, next, err)
		})
		return
	}

	go func() {
		entries, next, err := a.listDirectoryPage(ctx, p, dir, "")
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
	if t != nil && t.trashView() {
		a.applyTrashFilterAndSort(t)
		return
	}
	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	galleryMode := a.isGalleryActive(t)
	prevIdx := t.SelectedIdx
	var prevPath, prevAnchorPath string
	if galleryMode {
		if old, ok := a.selectedEntry(t); ok {
			prevPath = old.Path
		}
		if t.AnchorIdx >= 0 && t.AnchorIdx < len(t.Filtered) {
			prevAnchorPath = t.Filtered[t.AnchorIdx].Path
		}
	}
	hadFilter := t.galleryFilterActive
	activeQuery := q != ""
	if galleryMode {
		if activeQuery && !hadFilter {
			t.galleryFilterAnchor = prevPath
		}
		t.galleryFilterActive = activeQuery
	}

	out := a.filteredEntriesForTab(t, q)
	t.Filtered = out
	a.syncDirSizeScopes()
	if t.MultiCol.Active {
		a.syncMultiColumnSortAndHidden(t)
	}
	if a.effectiveViewMode(t) == ViewTree {
		a.rebuildTreeRows(t)
		return
	}
	if galleryMode {
		find := func(path string) int {
			if path == "" {
				return -1
			}
			for i, e := range out {
				if e.Path == path || samePathForHost(t.HostID, e.Path, path) {
					return i
				}
			}
			return -1
		}
		setSelection := func(idx int) {
			t.SelectedIdx = idx
			t.AnchorIdx = idx
		}
		oldIdx := t.SelectedIdx
		switch {
		case hadFilter && !activeQuery:
			restore := t.galleryFilterAnchor
			t.galleryFilterAnchor = ""
			idx := find(restore)
			if idx < 0 && prevPath != "" && prevPath != restore {
				idx = find(prevPath)
			}
			if idx < 0 && len(out) > 0 {
				idx = 0
			}
			if idx >= 0 {
				setSelection(idx)
				if idx != oldIdx {
					t.SelectedSet = nil
				}
			} else {
				t.deselectAll()
			}
		case activeQuery && prevPath != "":
			if idx := find(prevPath); idx >= 0 {
				t.SelectedIdx = idx
				if ai := find(prevAnchorPath); ai >= 0 {
					t.AnchorIdx = ai
				} else {
					t.AnchorIdx = idx
				}
			} else {
				t.SelectedSet = nil
				if len(out) > 0 {
					setSelection(0)
				} else {
					t.deselectAll()
				}
			}
		case prevPath != "":
			if idx := find(prevPath); idx >= 0 {
				t.SelectedIdx = idx
				if ai := find(prevAnchorPath); ai >= 0 {
					t.AnchorIdx = ai
				} else {
					t.AnchorIdx = idx
				}
			} else {
				t.SelectedSet = nil
				if len(out) > 0 {
					idx := prevIdx
					if idx < 0 {
						idx = 0
					}
					if idx >= len(out) {
						idx = len(out) - 1
					}
					setSelection(idx)
				} else {
					t.deselectAll()
				}
			}
		case activeQuery:
			t.SelectedSet = nil
			if len(out) > 0 {
				setSelection(0)
			} else {
				t.deselectAll()
			}
		default:
			if t.SelectedIdx >= len(out) {
				if len(out) == 0 {
					t.SelectedIdx = -1
					t.AnchorIdx = -1
				} else {
					t.SelectedIdx = len(out) - 1
				}
			}
		}
		a.pruneSelectionSet(t)
		return
	}
	if t.SelectedIdx >= len(t.Filtered) {
		if len(t.Filtered) == 0 {
			t.SelectedIdx = -1
			t.AnchorIdx = -1
		} else {
			t.SelectedIdx = len(t.Filtered) - 1
		}
	}
}

// filteredEntriesForTab computes the visible, ordered entries for t.
// With no hidden-file or text filtering and the default name-ascending sort,
// it returns t.Entries directly so Filtered aliases Entries instead of keeping
// a second full []provider.Entry alive. Independent slices are only allocated
// when hidden entries are filtered out, a text search is active, or a
// non-default sort is requested.
func (a *App) filteredEntriesForTab(t *Tab, q string) []provider.Entry {
	showHidden := a.tabShowHidden(t)
	defaultNameSort := t.SortField == SortName && !t.SortDesc
	if q == "" && (showHidden || !entriesContainHidden(t.Entries)) {
		if defaultNameSort {
			a.sortEntries(t.Entries, SortName, false)
			return t.Entries
		}
		out := make([]provider.Entry, len(t.Entries))
		copy(out, t.Entries)
		a.sortEntries(out, t.SortField, t.SortDesc)
		return out
	}

	out := make([]provider.Entry, 0, len(t.Entries))
	if q == "" {
		for _, e := range t.Entries {
			if e.IsHidden {
				continue
			}
			out = append(out, e)
		}
	} else {
		for _, e := range t.Entries {
			if a.entryMatchesFilter(e, q) {
				out = append(out, e)
			}
		}
	}
	a.sortEntries(out, t.SortField, t.SortDesc)
	return out
}

func entriesContainHidden(entries []provider.Entry) bool {
	for i := range entries {
		if entries[i].IsHidden {
			return true
		}
	}
	return false
}

func (a *App) toggleSortForTab(t *Tab, field SortField) {
	if t == nil || t.recentView() || t.appResourceView() {
		return
	}
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	currentField, currentDesc := a.folderSortForTab(t)
	t.SortField = field
	if currentField == field {
		t.SortDesc = !currentDesc
	} else {
		t.SortDesc = field == SortModified || field == SortSize || field == SortAdded
	}
	if t.workspaceView() {
		a.applyFilterAndSort(t)
		return
	}
	if t.CategoryID != "" {
		a.loadCategoryPage(t, false, true)
		return
	}
	a.applyFilterAndSort(t)
}

func (a *App) toggleSort(field SortField) {
	a.toggleSortForTab(a.curTab(), field)
}

func (a *App) navigateTo(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	a.markWindowInteracted()
	cleanDir := cleanPathForHost(hostID, dir)
	if a.shouldInterceptICloudPath(hostID, cleanDir) {
		a.openICloudEnableModal(t, cleanDir, selectFile, false)
		return
	}
	if t.Onboarding {
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
			if len(t.BackStack) > 40 {
				t.BackStack = t.BackStack[1:]
			}
		}
		t.ForwardStack = nil
		a.clearOnboardingState(t)
		a.loadDirInternal(t, hostID, cleanDir, selectFile)
		a.updateWindowTitle()
		return
	}
	if t.HostID != hostID && (isS3Host(t.HostID) || isS3Host(hostID)) {
		t.BackStack, t.ForwardStack = nil, nil
	} else if cur := tabCurrentHistoryEntry(t); cur != "" && cur != encodeDirHistory(hostID, cleanDir) {
		t.BackStack = append(t.BackStack, cur)
		if len(t.BackStack) > 40 {
			t.BackStack = t.BackStack[1:]
		}
		t.ForwardStack = nil
	}
	a.loadDirInternal(t, hostID, cleanDir, selectFile)
	a.updateWindowTitle()
	a.saveBrowserSession()
}

func (a *App) loadDirInternal(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	a.clearOnboardingState(t)
	t.clearPendingAutoPreview()
	a.closeMultiColumnImmediate(t)
	t.clearDoubleClickSuppress()
	a.rememberGalleryDirState(t)
	a.clearGalleryPreview(t)
	previousHostID := t.HostID
	targetDir := cleanPathForHost(hostID, dir)
	if previousHostID != hostID || t.CategoryID != "" || t.FilterText != "" || !samePathForHost(hostID, t.Dir, targetDir) {
		t.clearBrowsingResults()
		t.resetTreeState()
	}
	t.resetCategoryLoading()
	t.HostID = hostID
	t.Dir = targetDir
	t.CategoryID = ""
	t.CategoryLbl = ""
	t.TrashView = false
	t.TrashItems = nil
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.WorkspaceID = ""
	t.WorkspaceName = ""
	t.WorkspaceIcon = ""
	t.WorkspaceColor = ""
	t.WorkspaceMembers = nil
	t.WorkspaceGen++
	// Preserve (revalidate) the "entered from a workspace member"
	// breadcrumb context when staying below the member root (Q11).
	if !t.workspaceCtxValid() {
		a.clearWorkspaceMemberContext(t)
	}
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.clearAppResourceState()
	t.resetDirectorySearch()
	t.galleryFilterAnchor = ""
	t.galleryFilterActive = false
	t.galleryFallbackValid = false
	t.PathEditing = false
	t.PathErr = ""
	if previousHostID != hostID && t == a.curTab() {
		if hostID != provider.LocalHostID {
			a.refreshRemoteHostMetadataAsync(hostID)
		}
	}
	if hostID != provider.LocalHostID {
		a.maybeProbeSSHDefaults(hostID)
	}
	if a.win != nil || a.dirLoadAsyncFn != nil {
		a.loadDirAsync(t, hostID, t.Dir, selectFile)
		return
	}
	t.deselectAll()
	a.loadTab(t)
	if a.isGalleryActive(t) {
		a.restoreGallerySelectionAfterLoad(t, selectFile)
	} else if selectFile != "" && a.selectPathInTab(t, selectFile) {
		a.maybeAutoExpandPreviewForSelection(t)
	}
	if !isS3Host(hostID) {
		a.eng.Search.RecordVisitAsync(hostID, t.Dir)
	}
	a.syncActiveDirWatches()
	a.syncPreviewForTab(t)
}

func (a *App) goBack(t *Tab) {
	if len(t.BackStack) == 0 {
		return
	}
	a.markWindowInteracted()
	prev := t.BackStack[len(t.BackStack)-1]
	if prev == onboardingHistoryEntry {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.enterOnboardingFromHistory(t)
		return
	}
	if prev == trashHistoryEntry {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.loadTrashInternal(t)
		return
	}
	if prev == appResourceHistoryEntry {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.loadAppResourceInternal(t)
		a.updateWindowTitle()
		return
	}
	if wsID, ok := decodeWorkspaceHistory(prev); ok {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.navigateWorkspace(t, wsID, false)
		a.updateWindowTitle()
		return
	}
	if subTab, ok := decodeRecentHistory(prev); ok {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.loadRecentInternal(t, subTab)
		a.updateWindowTitle()
		return
	}
	hostID, dir := t.HostID, prev
	if h, d, ok := decodeDirHistory(prev); ok {
		hostID, dir = h, d
	}
	if a.shouldInterceptICloudPath(hostID, dir) {
		a.openICloudEnableModal(t, dir, "", false)
		return
	}
	t.BackStack = t.BackStack[:len(t.BackStack)-1]
	if cur := tabCurrentHistoryEntry(t); cur != "" {
		t.ForwardStack = append(t.ForwardStack, cur)
	}
	a.loadDirInternal(t, hostID, dir, "")
}

func (a *App) goForward(t *Tab) {
	if len(t.ForwardStack) == 0 {
		return
	}
	a.markWindowInteracted()
	next := t.ForwardStack[len(t.ForwardStack)-1]
	if next == onboardingHistoryEntry {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.enterOnboardingFromHistory(t)
		return
	}
	if next == trashHistoryEntry {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.loadTrashInternal(t)
		return
	}
	if next == appResourceHistoryEntry {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.loadAppResourceInternal(t)
		a.updateWindowTitle()
		return
	}
	if wsID, ok := decodeWorkspaceHistory(next); ok {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.navigateWorkspace(t, wsID, false)
		a.updateWindowTitle()
		return
	}
	if subTab, ok := decodeRecentHistory(next); ok {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.loadRecentInternal(t, subTab)
		a.updateWindowTitle()
		return
	}
	hostID, dir := t.HostID, next
	if h, d, ok := decodeDirHistory(next); ok {
		hostID, dir = h, d
	}
	if a.shouldInterceptICloudPath(hostID, dir) {
		a.openICloudEnableModal(t, dir, "", false)
		return
	}
	t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
	if cur := tabCurrentHistoryEntry(t); cur != "" {
		t.BackStack = append(t.BackStack, cur)
	}
	a.loadDirInternal(t, hostID, dir, "")
}

func (a *App) startPathEdit(t *Tab) {
	if t == nil || !a.tabSupportsPathEdit(t) || t.workspaceView() {
		return
	}
	a.markWindowInteracted()
	disp := a.tabDisplayDir(t)
	if isS3Host(t.HostID) {
		disp = s3prov.DisplayPath(disp)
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
	if pane, _ := a.dirRoot.findTabPtr(t); pane != nil {
		a.ensureFeatureTabExpanded(pane, t)
	}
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
	baseDir := a.tabDisplayDir(t)
	if resolved == "~" {
		if hostHome != "" {
			resolved = hostHome
		}
	} else if (strings.HasPrefix(resolved, "~/") || strings.HasPrefix(resolved, `~\`)) && hostHome != "" {
		resolved = joinPathForHost(t.HostID, hostHome, resolved[2:])
	} else if t.HostID == provider.LocalHostID && a.effectivePlatform() == "windows" && favorites.LooksLikeWindowsPath(resolved) {
		resolved = favorites.CleanWindowsPath(resolved)
	} else if !isAbsPathForHost(t.HostID, resolved) && baseDir != "" {
		resolved = joinPathForHost(t.HostID, baseDir, resolved)
	}
	resolved = cleanPathForHost(t.HostID, resolved)
	if a.shouldInterceptICloudPath(t.HostID, resolved) {
		t.PathEditing = false
		t.PathFocusReq = false
		t.PathErr = ""
		a.openICloudEnableModal(t, resolved, "", false)
		return
	}
	// UNC paths can point at an offline server; navigate directly so directory
	// loading (not the UI thread) handles any connection failure.
	if t.HostID == provider.LocalHostID && a.effectivePlatform() == "windows" &&
		strings.HasPrefix(resolved, "\\\\") && (a.win != nil || a.dirLoadAsyncFn != nil) {
		t.PathEditing = false
		t.PathFocusReq = false
		t.PathErr = ""
		a.navigateTo(t, t.HostID, resolved, "")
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
	directory := a.quickSearchDirectory()
	if a.quickResultsValid && q == a.quickResultsQ && directory == a.quickScanDir {
		return
	}
	if search.ParseQuery(q).Mode == search.ModeCommand {
		a.searchQuickJump("")
		return
	}
	delay := a.quickSearchDebounceDelay()
	if delay <= 0 {
		a.searchQuickJump(directory)
		return
	}
	sched := a.quickSearchSched
	a.quickSearchTimer = time.AfterFunc(delay, func() {
		a.deliverQuickSearch(func() {
			if sched != a.quickSearchSched || !a.quickOpen || a.quickQuery != q {
				return
			}
			a.searchQuickJump(directory)
		})
	})
}

func (a *App) openQuickJump() {
	a.quickOpen = true
	if t := a.curTab(); t != nil && t.workspaceView() {
		// Starting from a workspace virtual root scopes the palette to the
		// workspace by default; Tab switches back to global search.
		a.quickWorkspaceID = t.WorkspaceID
	} else {
		a.quickWorkspaceID = ""
	}
	a.resetQuickSelection()
	a.runQuickSearch()
}

func (a *App) closeQuickJump() {
	a.quickOpen = false
	a.quickQuery = ""
	a.quickResultsQ = ""
	a.quickResultsValid = false
	a.quickHits = nil
	a.quickMediaHits = nil
	a.quickAppHits = nil
	a.quickOtherHits = nil
	a.quickStatus = ""
	a.quickScanDir = ""
	a.quickWorkspaceID = ""
	a.quickCommandSel = 0
	a.cancelQuickSearch()
	a.resetQuickSelection()
}

func (a *App) runQuickSearch() {
	a.searchQuickJump("")
}

func (a *App) quickDirectoryTarget() (string, bool) {
	t := a.curTab()
	if t == nil || t.CategoryID != "" || t.Dir == "" {
		return "", false
	}
	pq := search.ParseQuery(a.quickQuery)
	if pq.Terms == "" || pq.Mode == search.ModeHost || pq.Mode == search.ModeTag || pq.Mode == search.ModeCommand {
		return "", false
	}
	return t.Dir, true
}

func (a *App) quickSearchDirectory() string {
	if a.quickScanDir == "" {
		return ""
	}
	directory, ok := a.quickDirectoryTarget()
	if !ok {
		return ""
	}
	return directory
}

func (a *App) toggleQuickScope() {
	directory, ok := a.quickDirectoryTarget()
	if !ok {
		return
	}
	if a.quickScanDir == "" {
		a.searchQuickJump(directory)
		return
	}
	a.runQuickSearch()
}

func (a *App) searchQuickJump(directory string) {
	a.stopQuickSearchTimer()
	q := a.quickQuery
	a.quickPendingQ = q
	a.cancelInFlightQuickSearch()
	gen := a.quickSearchGen
	a.quickScanDir, a.quickStatus = directory, ""
	if a.quickWorkspaceID == "" {
		a.quickScanDir = directory
	} else {
		// Workspace scope wins over the directory scope; directory is
		// carried only when the caller explicitly scoped a directory.
		if directory == "" {
			a.quickScanDir = ""
		} else {
			a.quickScanDir = directory
			a.quickWorkspaceID = ""
		}
	}
	a.quickHits = nil
	a.quickMediaHits = nil
	a.quickAppHits = nil
	a.quickOtherHits = nil
	a.resetQuickSelection()
	a.quickResultsValid = false

	if search.ParseQuery(q).Mode == search.ModeCommand {
		a.quickScanDir = ""
		a.quickResultsQ = q
		a.quickResultsValid = true
		a.quickCommandSel = 0
		return
	}

	host := provider.LocalHostID
	t := a.curTab()
	if t != nil && t.HostID != "" {
		host = t.HostID
	}
	platform := a.effectivePlatform()
	request := search.Request{
		HostID:      host,
		Directory:   directory,
		Query:       q,
		Limit:       search.DefaultOtherLimit,
		Categorized: true,
		MediaLimit:  search.DefaultMediaLimit,
		AppLimit:    search.DefaultAppLimit,
		OtherLimit:  search.DefaultOtherLimit,
		Platform:    platform,
		Lang:        a.quickLangCode(),
	}
	pq := search.ParseQuery(q)
	if pq.Mode == search.ModeHost {
		request.HostID = provider.LocalHostID
	}
	if a.quickWorkspaceID != "" && pq.Terms != "" && pq.Mode != search.ModeHost && pq.Mode != search.ModeTag {
		a.searchQuickJumpWorkspace(gen, q, pq)
		return
	}
	if pq.Mode == search.ModeHost || pq.Mode == search.ModeTag {
		a.quickWorkspaceID = ""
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
					visible = append(visible, search.Hit{
						HostID:      host,
						Path:        entry.Path,
						Name:        entry.Name,
						DisplayPath: a.compactDisplayPath(host, entry.Path),
						IsDir:       entry.IsDir,
						Size:        entry.Size,
						ModTime:     entry.ModTime.UnixNano(),
						NativeTags:  entry.NativeTags,
					})
					if len(visible) == request.MediaLimit+request.AppLimit+request.OtherLimit {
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
		media, apps, others := result.Media, result.Apps, result.Others
		if result.Status == search.Unavailable && len(visible) > 0 {
			media, apps, others = search.PartitionCategorized(
				media, apps, visible, platform,
				request.MediaLimit, request.AppLimit, request.OtherLimit,
			)
		}
		a.applyCategorizedQuickHits(media, apps, others)
		a.resetQuickSelection()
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
						merged := append(append([]search.Hit(nil), a.quickHits...), batch...)
						media, apps, others := search.PartitionCategorized(
							nil, nil, merged, platform,
							request.MediaLimit, request.AppLimit, request.OtherLimit,
						)
						a.applyCategorizedQuickHits(media, apps, others)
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

// usesNativeAppIcon reports whether ent is a local macOS .app bundle whose real
// application icon should come from the system. Regular files and folders use
// built-in vector artwork on every platform, and cloud-only placeholders never
// trigger downloads for icons.
func (a *App) usesNativeAppIcon(ent provider.Entry) bool {
	if ent.IsCloudOnly() {
		return false
	}
	return a.isLocalMacApp(ent)
}

// usesRemoteAppIcon reports whether ent is an application bundle or executable on a
// remote host that can supply its native OS icon.
func (a *App) usesRemoteAppIcon(ent provider.Entry) bool {
	if ent.IsCloudOnly() || ent.HostID == provider.LocalHostID || ent.Path == "" || a.eng == nil || a.eng.Registry == nil {
		return false
	}
	p, ok := a.eng.Registry.Get(ent.HostID)
	if !ok {
		return false
	}
	if _, ok := p.(provider.FileIconProvider); !ok {
		return false
	}
	osName := ""
	if hp, ok := p.(provider.HostOSProvider); ok {
		osName = strings.ToLower(strings.TrimSpace(hp.HostOS()))
	}
	switch osName {
	case "darwin":
		return isMacAppBundle(ent)
	case "windows":
		return !ent.IsDir && isWindowsAppName(ent.Name)
	case "linux":
		return !ent.IsDir && isLinuxDesktopName(ent.Name)
	default:
		return false
	}
}

func (a *App) loadRemoteFileIcon(hostID provider.HostID, path string, size int) ([]byte, error) {
	if a.eng == nil || a.eng.Registry == nil {
		return nil, fmt.Errorf("engine unavailable")
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return nil, fmt.Errorf("host %s not found", hostID)
	}
	iconProvider, ok := p.(provider.FileIconProvider)
	if !ok {
		return nil, provider.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return iconProvider.FileIconPNG(ctx, path, size)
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

func (a *App) GitQuickOpenApp() string {
	return config.NormalizeGitQuickOpenApp(a.eng.Config.GitQuickOpenApp)
}

func (a *App) SetGitQuickOpenApp(mode string) {
	norm := config.NormalizeGitQuickOpenApp(mode)
	if a.GitQuickOpenApp() == norm {
		return
	}
	a.eng.Config.GitQuickOpenApp = norm
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) DefaultAppForCategory(cat string) config.DefaultAppConfig {
	if len(a.eng.Config.DefaultApps) == 0 {
		return config.DefaultAppConfig{}
	}
	return a.eng.Config.DefaultApps[cat]
}

func (a *App) SetDefaultAppForCategory(cat string, app config.DefaultAppConfig) {
	cat = strings.ToLower(strings.TrimSpace(cat))
	if !config.IsValidDefaultAppCategory(cat) {
		return
	}
	if !app.IsConfigured() {
		delete(a.eng.Config.DefaultApps, cat)
	} else {
		if a.eng.Config.DefaultApps == nil {
			a.eng.Config.DefaultApps = make(map[string]config.DefaultAppConfig)
		}
		a.eng.Config.DefaultApps[cat] = config.DefaultAppConfig{
			Name: strings.TrimSpace(app.Name),
			ID:   strings.TrimSpace(app.ID),
			Path: strings.TrimSpace(app.Path),
		}
	}
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) DefaultAppForEntry(ent provider.Entry) (config.DefaultAppConfig, bool) {
	if ent.IsDir || ent.HostID != provider.LocalHostID {
		return config.DefaultAppConfig{}, false
	}
	cat := config.DefaultAppCategoryForPath(ent.Name)
	if cat == "" {
		cat = config.DefaultAppCategoryForPath(ent.Path)
	}
	if cat == "" {
		return config.DefaultAppConfig{}, false
	}
	app := a.DefaultAppForCategory(cat)
	return app, app.IsConfigured()
}

func (a *App) launchExternalURL(rawURL string) {
	if rawURL == "" {
		return
	}
	if a.openExternalURLFn != nil {
		_ = a.openExternalURLFn(rawURL)
		return
	}
	if a.win != nil {
		_ = mygo.Shell.OpenExternal(rawURL)
	}
}

func (a *App) launchLocalPathWithApp(path string, app config.DefaultAppConfig) {
	if path == "" {
		return
	}
	if a.openTargetWithAppFn != nil {
		if err := a.openTargetWithAppFn(path, app); err != nil {
			a.launchLocalPath(path)
			a.statusNote = a.t("note.default_app_fallback")
		}
		return
	}
	if a.win != nil {
		go func() {
			if err := fileops.OpenTargetWithApp(path, app); err != nil {
				a.win.Update(func() {
					a.launchLocalPath(path)
					a.statusNote = a.t("note.default_app_fallback")
				})
			}
		}()
		return
	}
	if err := fileops.OpenTargetWithApp(path, app); err != nil {
		a.launchLocalPath(path)
		a.statusNote = a.t("note.default_app_fallback")
	}
}

func (a *App) openExternalURL(rawURL string) {
	if rawURL == "" {
		return
	}
	if a.win != nil {
		a.win.Update(func() {
			a.openExternalURLOnUI(rawURL)
		})
		return
	}
	a.openExternalURLOnUI(rawURL)
}

func (a *App) openExternalURLOnUI(rawURL string) {
	if cat := config.DefaultAppCategoryForURL(rawURL); cat != "" {
		if app := a.DefaultAppForCategory(cat); app.IsConfigured() {
			if a.openTargetWithAppFn != nil {
				if err := a.openTargetWithAppFn(rawURL, app); err != nil {
					a.launchExternalURL(rawURL)
					a.statusNote = a.t("note.default_app_fallback")
				}
				return
			}
			if a.win != nil {
				go func() {
					if err := fileops.OpenTargetWithApp(rawURL, app); err != nil {
						a.win.Update(func() {
							a.launchExternalURL(rawURL)
							a.statusNote = a.t("note.default_app_fallback")
						})
					}
				}()
				return
			}
			if err := fileops.OpenTargetWithApp(rawURL, app); err != nil {
				a.launchExternalURL(rawURL)
				a.statusNote = a.t("note.default_app_fallback")
			}
			return
		}
	}
	a.launchExternalURL(rawURL)
}

func (a *App) openGitDirInEditor(dir string) {
	mode := a.GitQuickOpenApp()
	if mode == config.GitQuickOpenOff || dir == "" {
		return
	}
	a.markWindowInteracted()
	if a.openDirInEditorFn != nil {
		if err := a.openDirInEditorFn(dir, mode); err != nil {
			a.statusNote = a.tf("note.git_open_failed", fileops.EditorDisplayName(mode), err)
		}
		return
	}
	if a.win != nil {
		go func() {
			if err := fileops.OpenDirInEditor(dir, mode); err != nil {
				a.win.Update(func() {
					a.statusNote = a.tf("note.git_open_failed", fileops.EditorDisplayName(mode), err)
				})
			}
		}()
		return
	}
	if err := fileops.OpenDirInEditor(dir, mode); err != nil {
		a.statusNote = a.tf("note.git_open_failed", fileops.EditorDisplayName(mode), err)
	}
}

func (a *App) openLocalEntryWithOS(ent provider.Entry) {
	if ent.HostID != provider.LocalHostID {
		return
	}
	a.recordExplicitFileOpen(ent)
	if a.isLocalLinuxDesktopApp(ent) {
		a.launchDesktopEntry(ent.Path)
		return
	}
	if app, ok := a.DefaultAppForEntry(ent); ok {
		a.launchLocalPathWithApp(ent.Path, app)
		return
	}
	a.launchLocalPath(ent.Path)
}

func (a *App) openEntryWithSpecificApp(ent provider.Entry, app config.DefaultAppConfig) {
	if ent.HostID != provider.LocalHostID || ent.Path == "" {
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	a.launchLocalPathWithApp(ent.Path, app)
}

func (a *App) openAppStoreForEntry(ent provider.Entry) {
	a.markWindowInteracted()
	a.launchExternalURL(fileops.AppStoreURLForFile(ent.Path))
}

func (a *App) openWithAppsForEntry(ent provider.Entry) []fileops.RecommendedApp {
	if ent.IsDir || ent.HostID != provider.LocalHostID || ent.Path == "" {
		return nil
	}
	var raw []fileops.RecommendedApp
	if a.recommendedAppsFn != nil {
		raw = a.recommendedAppsFn(ent.Path)
	} else {
		ext := strings.ToLower(filepath.Ext(ent.Name))
		if ext == "" {
			ext = strings.ToLower(filepath.Ext(ent.Path))
		}
		cacheKey := "ext:" + ext
		if ext == "" {
			cacheKey = "path:" + ent.Path
		}
		if a.openWithRecCache == nil {
			a.openWithRecCache = make(map[string][]fileops.RecommendedApp, 16)
		}
		if cached, ok := a.openWithRecCache[cacheKey]; ok {
			raw = cached
		} else {
			if len(a.openWithRecCache) >= 128 {
				clear(a.openWithRecCache)
			}
			raw = fileops.RecommendedAppsForFile(ent.Path)
			a.openWithRecCache[cacheKey] = raw
		}
	}

	out := make([]fileops.RecommendedApp, 0, len(raw)+1)
	seenPath := make(map[string]bool, len(raw)+1)
	seenID := make(map[string]bool, len(raw)+1)
	add := func(r fileops.RecommendedApp) {
		if r.Name == "" && r.Path == "" && r.ID == "" {
			return
		}
		if r.Name == "" {
			r.Name = (config.DefaultAppConfig{ID: r.ID, Path: r.Path}).DisplayName()
		}
		if r.Path != "" {
			if seenPath[r.Path] {
				return
			}
			seenPath[r.Path] = true
		}
		if r.ID != "" {
			if seenID[r.ID] {
				return
			}
			seenID[r.ID] = true
		}
		out = append(out, r)
	}

	if cfgApp, ok := a.DefaultAppForEntry(ent); ok {
		add(fileops.RecommendedApp{
			Name: cfgApp.DisplayName(),
			ID:   cfgApp.ID,
			Path: cfgApp.Path,
		})
	}
	for _, r := range raw {
		add(r)
	}
	return out
}

func (a *App) menuIconForAppPath(appPath string) ui.MenuIcon {
	appPath = strings.TrimSpace(appPath)
	if appPath == "" {
		return nil
	}
	if a.menuAppIconFn != nil {
		return a.menuAppIconFn(appPath)
	}
	if a.win == nil {
		return nil
	}
	if a.appMenuIconCache == nil {
		a.appMenuIconCache = make(map[string]ui.MenuIcon, 32)
	}
	if cached, ok := a.appMenuIconCache[appPath]; ok {
		return cached
	}
	var icon ui.MenuIcon
	if pngBytes, err := mygo.Shell.FileIcon(appPath, 32); err == nil && len(pngBytes) > 0 {
		if ic, err := mygo.NewMenuIcon(pngBytes, false); err == nil {
			icon = ic
		}
	}
	if len(a.appMenuIconCache) >= 256 {
		clear(a.appMenuIconCache)
	}
	a.appMenuIconCache[appPath] = icon
	return icon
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
				a.removeQuickHit(hit.HostID, hit.Path)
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
	if hit.HostID == provider.LocalHostID && a.isQuickAppHit(hit) {
		a.launchQuickAppHit(hit)
		return
	}
	if a.isQuickMediaHit(hit) {
		a.revealQuickHitInSonar(hit, true)
		return
	}
	a.revealQuickHitInSonar(hit, false)
}

func (a *App) openEntry(t *Tab, ent provider.Entry) {
	t.clearPendingAutoPreview()
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	if t != nil && t.trashView() {
		return
	}
	if t != nil && t.workspaceView() {
		if rm, ok := a.workspaceMemberForEntry(t, ent); ok && rm.unavailable() {
			a.statusNote = a.workspaceUnavailableBadge(rm)
			return
		}
	}
	if t != nil && t.appResourceView() && t.appResourceUnsupported(ent.Path) {
		a.statusNote = a.t("app_resources.unsupported_preview")
		return
	}
	if t != nil && t.appResourceView() {
		if fullPath := a.appResourceDecodedFullPath(ent.SourcePath); fullPath != "" && !ent.IsDir {
			ent = appResourceWithContent(ent, fullPath, strings.TrimPrefix(strings.ToLower(filepath.Ext(fullPath)), "."))
		}
	}
	if a.isLocalMacApp(ent) {
		a.launchLocalPath(ent.Path)
		return
	}
	if ent.IsDir {
		if t != nil && t.workspaceView() {
			// Remember the workspace/member this directory was entered
			// from so breadcrumbs inside the subtree show the virtual
			// path (Q11) and the sidebar row stays active.
			label := ent.Name
			if rm, ok := a.workspaceMemberForEntry(t, ent); ok {
				label = wsdef.DisplayNameOf(rm.Member)
			}
			a.setWorkspaceMemberContext(t, t.WorkspaceID, t.WorkspaceName, ent.Path, ent.HostID)
			t.WorkspaceCtxLabel = label
		}
		if t != nil && a.isGitProjectMode(t) {
			a.restoreDevModeFolderExpansion(t, ent.Path)
			a.openFolderPreviewTab(t, ent)
			return
		}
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
	a.openEntryInNewTabInPane(a.activeDirPaneID, ent)
}

func (a *App) openInTerminal(path string, isDir bool) {
	a.markWindowInteracted()
	dir := path
	if !isDir {
		dir = filepath.Dir(path)
	}
	termCfg := a.DefaultAppForCategory(config.DefaultAppCategoryTerminal)
	if err := fileops.OpenInTerminalWithApp(dir, a.eng.Config.TerminalCmd, termCfg); err != nil {
		a.statusNote = err.Error()
	}
}

func (a *App) terminalDisplayNameAndIcon() (string, ui.MenuIcon) {
	termCfg := a.DefaultAppForCategory(config.DefaultAppCategoryTerminal)
	if termCfg.IsConfigured() {
		return termCfg.DisplayName(), a.menuIconForAppPath(termCfg.Path)
	}
	return a.t("terminal.system_name"), a.menuIconForAppPath(fileops.SystemTerminalAppPath())
}

func (a *App) terminalMenuLabelAndIcon() (string, ui.MenuIcon) {
	name, icon := a.terminalDisplayNameAndIcon()
	return a.tf("pane.open_in_app", name), icon
}

func (a *App) editorDisplayNameAndIcon(mode string) (string, ui.MenuIcon) {
	name := fileops.EditorDisplayName(mode)
	return name, a.menuIconForAppPath(fileops.EditorAppPath(mode))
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
		if t.workspaceView() {
			for _, e := range t.Filtered {
				if t.SelectedSet[workspaceSelectionKey(e.HostID, e.Path)] {
					out = append(out, e)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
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
	a.handleRowClickWithContext(nil, t, idx, mods)
}

func (a *App) handleRowClickWithContext(c *ui.Context, t *Tab, idx int, mods ui.Modifiers) {
	if t == nil {
		return
	}
	a.focusPaneForTab(t)
	// An explicit row interaction may switch preview away from the Changes tab.
	t.devChangesSelectionKey = ""
	if a.effectiveViewMode(t) == ViewTree {
		if idx < 0 || idx >= len(t.TreeRows) || t.TreeRows[idx].Kind != TreeRowEntry {
			return
		}
		a.markWindowInteracted()
		ent := t.TreeRows[idx].Entry
		switch {
		case mods&ui.Shift != 0:
			t.clearPendingAutoPreview()
			anchor := t.AnchorIdx
			if anchor < 0 {
				anchor = idx
				t.AnchorIdx = idx
			}
			lo, hi := anchor, idx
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
					t.SelectedSet[t.selectionKeyForTab(t.TreeRows[k].Entry)] = true
				}
			}
			t.SelectedIdx = idx
		case mods&(ui.Cmd|ui.Ctrl) != 0:
			t.clearPendingAutoPreview()
			if t.SelectedSet == nil {
				t.SelectedSet = make(map[string]bool)
				if prev, ok := a.selectedEntry(t); ok {
					t.SelectedSet[t.selectionKeyForTab(prev)] = true
				}
			}
			if t.SelectedSet[t.selectionKeyForTab(ent)] {
				delete(t.SelectedSet, t.selectionKeyForTab(ent))
			} else {
				t.SelectedSet[t.selectionKeyForTab(ent)] = true
			}
			if len(t.SelectedSet) == 0 {
				t.deselectAll()
			} else {
				t.SelectedIdx = idx
				t.AnchorIdx = idx
			}
		default:
			t.clearSelection()
			t.SelectedIdx = idx
			t.AnchorIdx = idx
			if a.isColumnPreviewContainer(ent) {
				t.clearPendingAutoPreview()
				a.clearEphemeralPreviewForTab(t)
				return
			}
			if c != nil && t.AutoPreview && !t.ShowPreview {
				a.scheduleAutoPreviewExpand(c, t, ent)
				return
			}
			t.clearPendingAutoPreview()
			a.maybeAutoExpandPreviewForSelection(t)
		}
		a.syncPreviewForTab(t)
		return
	}

	if idx < 0 || idx >= len(t.Filtered) {
		return
	}
	a.markWindowInteracted()
	ent := t.Filtered[idx]
	switch {
	case mods&ui.Shift != 0:
		t.clearPendingAutoPreview()
		anchor := t.AnchorIdx
		if anchor < 0 {
			anchor = idx
			t.AnchorIdx = idx
		}
		lo, hi := anchor, idx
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
			t.SelectedSet[t.selectionKeyForTab(t.Filtered[k])] = true
		}
		t.SelectedIdx = idx
	case mods&(ui.Cmd|ui.Ctrl) != 0:
		t.clearPendingAutoPreview()
		if t.SelectedSet == nil {
			t.SelectedSet = make(map[string]bool)
			if prev, ok := a.selectedEntry(t); ok {
				t.SelectedSet[t.selectionKeyForTab(prev)] = true
			}
		}
		if t.SelectedSet[t.selectionKeyForTab(ent)] {
			delete(t.SelectedSet, t.selectionKeyForTab(ent))
		} else {
			t.SelectedSet[t.selectionKeyForTab(ent)] = true
		}
		if len(t.SelectedSet) == 0 {
			t.deselectAll()
		} else {
			t.SelectedIdx = idx
			t.AnchorIdx = idx
		}
	default:
		t.clearSelection()
		t.SelectedIdx = idx
		t.AnchorIdx = idx
		if a.isGalleryActive(t) {
			t.clearPendingAutoPreview()
		} else {
			if a.isColumnPreviewContainer(ent) {
				a.clearEphemeralPreviewForTab(t)
				if a.canMultiColumnInTab(t) {
					if t.MultiCol.Active {
						t.clearPendingAutoPreview()
						a.openMultiColumnForEntry(t, ent)
					} else if c != nil && t.AutoPreview {
						a.scheduleAutoPreviewExpand(c, t, ent)
					} else if c == nil && t.AutoPreview {
						t.clearPendingAutoPreview()
						a.openMultiColumnForEntry(t, ent)
					} else {
						t.clearPendingAutoPreview()
					}
				} else {
					t.clearPendingAutoPreview()
				}
				return
			}
			if t.MultiCol.Active {
				a.closeMultiColumn(t)
			}
			if c != nil && t.AutoPreview && !t.ShowPreview {
				a.scheduleAutoPreviewExpand(c, t, ent)
				return
			}
			t.clearPendingAutoPreview()
			a.maybeAutoExpandPreviewForSelection(t)
		}
	}
	a.syncPreviewForTab(t)
}

func (a *App) selectAllInTab(t *Tab) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	if a.effectiveViewMode(t) == ViewTree {
		n := t.visibleTreeEntryCount()
		if n == 0 {
			return
		}
		a.markWindowInteracted()
		t.SelectedSet = make(map[string]bool, n)
		for _, r := range t.TreeRows {
			if r.Kind == TreeRowEntry {
				t.SelectedSet[t.selectionKeyForTab(r.Entry)] = true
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
		t.SelectedSet[t.selectionKeyForTab(e)] = true
	}
	a.statusNote = a.tf("note.selected_all", len(t.Filtered))
}

func (a *App) extendSelectionByDelta(t *Tab, delta int) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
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
			if t.SelectedIdx >= 0 {
				t.AnchorIdx = t.SelectedIdx
			} else {
				t.AnchorIdx = next
			}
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
				t.SelectedSet[t.selectionKeyForTab(t.TreeRows[k].Entry)] = true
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
	var next int
	if t.SelectedIdx < 0 {
		if delta > 0 {
			next = 0
		} else {
			next = len(t.Filtered) - 1
		}
	} else {
		next = t.SelectedIdx + delta
		if next < 0 {
			next = 0
		}
		if next >= len(t.Filtered) {
			next = len(t.Filtered) - 1
		}
	}
	if len(t.SelectedSet) == 0 {
		if t.SelectedIdx >= 0 {
			t.AnchorIdx = t.SelectedIdx
		} else {
			t.AnchorIdx = next
		}
	}
	lo, hi := t.AnchorIdx, next
	if lo > hi {
		lo, hi = hi, lo
	}
	t.SelectedSet = make(map[string]bool, hi-lo+1)
	for k := lo; k <= hi; k++ {
		t.SelectedSet[t.selectionKeyForTab(t.Filtered[k])] = true
	}
	t.SelectedIdx = next
	t.ListState.ScrollIntoView(next)
	t.GridState.ScrollIntoView(next)
	if a.isGalleryActive(t) {
		a.ensureGallerySelectionVisible(t, a.win != nil)
	}
	a.syncPreview()
}

func (a *App) dragPayloadFor(t *Tab, ent provider.Entry, idx int) DragPayload {
	copyOnly := t != nil && t.appResourceView()
	if t.isPathSelected(ent.Path, idx) && len(t.SelectedSet) > 1 {
		ents := a.selectedEntries(t)
		paths := make([]string, 0, len(ents))
		for _, e := range ents {
			// The payload carries a single HostID; in the workspace root a
			// multi-selection may span hosts, so only same-host paths ride
			// along with the dragged entry.
			if t.workspaceView() && e.HostID != ent.HostID {
				continue
			}
			path, _ := a.appResourceEffectiveExportPath(t, e)
			paths = append(paths, path)
		}
		return DragPayload{HostID: ent.HostID, Paths: paths, CopyOnly: copyOnly}
	}
	path, _ := a.appResourceEffectiveExportPath(t, ent)
	return DragPayload{HostID: ent.HostID, Paths: []string{path}, IsDir: ent.IsDir && !a.isLocalMacApp(ent), CopyOnly: copyOnly}
}

// handleDropToDir moves (same-host, single undoable batch with conflict resolution) or transfers (cross-host) dragged items into dstDir.
func (a *App) handleDropToDir(payload DragPayload, dstHost provider.HostID, dstDir string) {
	if len(payload.Staged) > 0 {
		if dstDir != "" {
			a.moveStagedDragToDir(payload.Staged, dstHost, dstDir)
		}
		return
	}
	if len(payload.Paths) == 0 || dstDir == "" {
		return
	}
	if a.isReadOnlyPathForHost(dstHost, dstDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if payload.HostID == dstHost {
		if isS3Host(dstHost) || a.isAndroidShare(dstHost) {
			return
		}
		if payload.CopyOnly && dstHost == provider.LocalHostID {
			a.copyLocalPathsToDir(payload.Paths, dstDir)
			return
		}
		a.initiateSameHostMove(dstHost, payload.Paths, dstDir)
		return
	}
	// All cross-host transfers (Local <-> SSH/Connect/S3/Android Share, and Remote A <-> Remote B)
	// go through the unified async resumable transfer engine.
	cleanDst := dstDir
	if !isS3Host(dstHost) {
		cleanDst = cleanPathForHost(dstHost, dstDir)
	}
	a.initiateTransfer(payload.HostID, dstHost, payload.Paths, cleanDst, nil)
}

// handleExternalOSDrop imports files dropped from the OS (Finder / Desktop) into the active directory.
func (a *App) handleExternalOSDrop(t *Tab, externalPaths []string) {
	if t == nil || t.CategoryID != "" || len(externalPaths) == 0 {
		return
	}
	a.handleExternalOSDropToDir(t.HostID, t.Dir, externalPaths)
}

// handleExternalOSDropToDir imports OS-dropped local files/folders into a specific host & directory.
func (a *App) handleExternalOSDropToDir(dstHost provider.HostID, dstDir string, externalPaths []string) {
	if dstDir == "" || len(externalPaths) == 0 {
		return
	}
	if a.isReadOnlyPathForHost(dstHost, dstDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if dstHost != provider.LocalHostID {
		cleanDst := dstDir
		if !isS3Host(dstHost) {
			cleanDst = cleanPathForHost(dstHost, dstDir)
		}
		a.initiateTransfer(provider.LocalHostID, dstHost, externalPaths, cleanDst, nil)
		return
	}
	a.markWindowInteracted()
	a.importExternalOSDropToLocal(dstDir, externalPaths)
}

func (a *App) copySelectedToClipboard(t *Tab, cut bool) {
	a.copyEntriesToClipboard(t, a.selectedEntries(t), cut)
}

func (a *App) copyEntriesToClipboard(t *Tab, ents []provider.Entry, cut bool) {
	if t != nil && isS3Host(t.HostID) {
		return
	}
	if cut && t != nil && t.readOnlyVirtualView() {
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
	items := make([]fileops.ClipboardItem, 0, len(ents))
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		exportPath, exportName := a.appResourceEffectiveExportPath(t, e)
		name := exportName
		if name == "" {
			name = spaceBaseName(exportPath)
		}
		items = append(items, fileops.ClipboardItem{HostID: e.HostID, Path: exportPath, Name: name, IsDir: e.IsDir})
		paths = append(paths, exportPath)
	}
	cb := a.ensureClipboard()
	a.setClipboardEntries(cb, items, cut)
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
	if t != nil && t.workspaceView() {
		a.statusNote = a.t("workspace.root_new_hint")
		return
	}
	if t == nil || t.CategoryID != "" {
		return
	}
	items, isCut, fromSystem := a.clipboardPasteSource()
	if len(items) == 0 {
		return
	}
	if isS3Host(t.HostID) {
		if fromSystem {
			a.showSystemClipboardLocalOnlyNotice()
		}
		return
	}
	if fromSystem && t.HostID != provider.LocalHostID {
		a.showSystemClipboardLocalOnlyNotice()
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	if a.isReadOnlyPathForHost(t.HostID, targetDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	a.markWindowInteracted()
	filtered := make([]fileops.ClipboardItem, 0, len(items))
	for _, it := range items {
		if isCut && it.HostID == provider.LocalHostID && a.isProtectedICloudAppContainerPath(it.Path) {
			a.statusNote = a.t("icloud.note_container_protected")
			continue
		}
		if !isCut && a.isLegacyICloudStubPath(it.HostID, it.Path) {
			a.statusNote = a.t("icloud.note_download_before_action")
			return
		}
		filtered = append(filtered, it)
	}
	if len(filtered) == 0 {
		return
	}
	reqs := make([]localConflictRequest, 0, len(filtered))
	for _, it := range filtered {
		name := baseNameOrPath(it.Name, it.Path)
		reqs = append(reqs, localConflictRequest{
			Src:      it.Path,
			Dst:      joinPathForHost(t.HostID, targetDir, name),
			Name:     name,
			SrcIsDir: it.IsDir,
		})
	}
	localSameHost := t.HostID == provider.LocalHostID && allLocalItems(filtered)
	a.resolveLocalConflictPlan(t.HostID, targetDir, "paste", reqs, func(pairs []fileops.MovePair, skipped int) {
		if localSameHost {
			a.pasteLocalPlan(t, targetDir, isCut, fromSystem, filtered, pairs, skipped)
			return
		}
		a.pasteCrossHostPlan(t, targetDir, isCut, fromSystem, filtered, pairs, skipped)
	})
}

// pasteCrossHostPlan runs non-local/cross-host pastes off the UI thread using
// SpaceOps with per-item policies derived from the unified conflict dialog.
func (a *App) pasteCrossHostPlan(t *Tab, targetDir string, isCut, fromSystem bool, filtered []fileops.ClipboardItem, pairs []fileops.MovePair, skipped int) {
	if len(pairs) == 0 {
		if skipped > 0 {
			a.statusNote = a.tf("note.move_skipped_only", skipped)
		}
		return
	}
	opsItems := make([]spacepkg.Item, 0, len(filtered))
	for _, it := range filtered {
		opsItems = append(opsItems, spacepkg.Item{
			ID: it.SpaceID, HostID: it.HostID, Path: it.Path, Name: it.Name, IsDir: it.IsDir,
		})
	}
	policies := policiesFromResolved(opsItems, pairs, t.HostID, targetDir)
	cb := a.clipboard
	if cb == nil && a.eng != nil {
		cb = a.eng.Clipboard
	}
	go func() {
		if a.eng == nil || a.eng.SpaceOps == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		var (
			res spacepkg.BatchResult
			err error
		)
		if isCut {
			res, err = a.eng.SpaceOps.MoveItemsWithPolicies(ctx, opsItems, t.HostID, targetDir, transfer.ConflictRename, policies)
		} else {
			res, err = a.eng.SpaceOps.CopyItemsWithPolicies(ctx, opsItems, t.HostID, targetDir, transfer.ConflictRename, policies)
		}
		a.runOnUI(func() {
			if err != nil {
				a.statusNote = a.tf("note.paste_failed", err.Error())
				return
			}
			if res.FailedCount() > 0 {
				for _, r := range res.Items {
					if r.Status == "failed" {
						a.statusNote = a.tf("note.paste_failed", r.Error)
						break
					}
				}
			} else {
				pasted := res.CompletedCount()
				srcHost := filtered[0].HostID
				allSameSource := true
				for _, it := range filtered[1:] {
					if it.HostID != srcHost {
						allSameSource = false
						break
					}
				}
				if allSameSource && srcHost != t.HostID {
					a.statusNote = a.crossHostTransferNote(srcHost, t.HostID, a.tf("note.transferred_host", pasted, t.HostID))
				} else if isCut {
					a.statusNote = a.tf("note.moved_items", pasted)
				} else {
					a.statusNote = a.tf("note.pasted_items", pasted)
				}
			}
			if isCut {
				wsChanged := 0
				for _, item := range res.Items {
					if item.Status == "completed" && item.Item.HostID == t.HostID && item.DestPath != "" {
						wsChanged += a.rewriteWorkspaceMemberPaths(t.HostID, item.Item.Path, item.DestPath)
					}
				}
				if wsChanged > 0 {
					a.statusNote = a.t("note.workspace_path_updated")
				}
			}
			if isCut && res.FailedCount() == 0 {
				if cb != nil {
					cb.Clear()
				}
				a.clearSystemClipboardAfterCut(fromSystem, filtered)
			}
			if a.effectiveViewMode(t) == ViewTree && cleanPathForHost(t.HostID, targetDir) != cleanPathForHost(t.HostID, t.Dir) {
				t.ensureTreeMaps()
				t.TreeExpanded[cleanPathForHost(t.HostID, targetDir)] = true
			}
			a.reloadVisibleTabs()
			a.reloadSpaceItems()
		})
	}()
}

func (a *App) trashSelected(t *Tab) {
	a.trashEntries(t, a.selectedEntries(t))
}

func (a *App) trashEntries(t *Tab, ents []provider.Entry) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if len(ents) == 0 {
		return
	}
	if t != nil && t.workspaceView() {
		a.requestWorkspaceMemberDelete(t, ents)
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
	if ents[0].HostID == provider.LocalHostID && a.isTrashEntry(ents[0]) {
		a.requestDeleteImmediately(t, ents)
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

func (a *App) executeTrashEntries(t *Tab, ents []provider.Entry) bool {
	if len(ents) == 0 {
		return false
	}
	a.markWindowInteracted()
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		paths = append(paths, e.Path)
	}
	n, err := a.eng.FileOps.BatchTrash(context.Background(), ents[0].HostID, paths)
	if err != nil {
		a.statusNote = a.trashFailureNote(err)
		return false
	}
	if t != nil {
		t.clearSelection()
	}
	if ents[0].HostID == provider.LocalHostID && a.eng.Store != nil {
		for _, p := range paths {
			_ = a.eng.Store.DeleteRecentOpen(context.Background(), string(ents[0].HostID), p)
		}
	}
	a.syncPreviewTabsOnTrash(ents[0].HostID, paths)
	if n == 1 {
		a.statusNote = a.tf("note.trashed_one", ents[0].Name)
	} else {
		a.statusNote = a.tf("note.trashed_many", n)
	}
	if t != nil && t.trashView() {
		a.trashNotice = a.statusNote
	}
	if ents[0].HostID == provider.LocalHostID && (a.effectivePlatform() == "darwin" || a.effectivePlatform() == "linux") {
		a.macTrashHasItems = detectTrashHasItems(a.trashDir())
	}
	a.reloadVisibleTabs()
	a.refreshMultiColumnDirs(t)
	return true
}

func (a *App) canCompressEntries(ents []provider.Entry) bool {
	if len(ents) == 0 || a.eng == nil || a.eng.Registry == nil || a.eng.FileOps == nil {
		return false
	}
	hostID := ents[0].HostID
	if hostID == "" || isS3Host(hostID) || a.isAndroidShare(hostID) {
		return false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok || !p.Capabilities().Writable {
		return false
	}
	for _, e := range ents {
		if e.HostID != hostID || e.Path == "" {
			return false
		}
	}
	return true
}

func (a *App) compressDestinationDir(t *Tab, ents []provider.Entry) string {
	hostID := ents[0].HostID
	firstParent := dirPathForHost(hostID, ents[0].Path)
	sameParent := firstParent != ""
	for _, e := range ents[1:] {
		if dirPathForHost(hostID, e.Path) != firstParent {
			sameParent = false
			break
		}
	}
	if sameParent {
		return firstParent
	}
	if t != nil && t.CategoryID == "" && t.Dir != "" {
		return t.Dir
	}
	return firstParent
}

func (a *App) compressEntries(t *Tab, ents []provider.Entry, format fileops.ArchiveFormat) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if !a.canCompressEntries(ents) {
		return
	}
	spec, ok := fileops.ArchiveFormatSpec(format)
	if !ok {
		return
	}
	for _, e := range ents {
		if a.isProtectedICloudAppContainer(e) {
			a.statusNote = a.t("icloud.note_container_protected")
			return
		}
		if a.isLegacyICloudStubEntry(e) || e.IsCloudOnly() {
			a.statusNote = a.t("icloud.note_download_before_action")
			return
		}
	}
	destDir := a.compressDestinationDir(t, ents)
	if destDir == "" {
		return
	}
	hostID := ents[0].HostID
	srcPaths := make([]string, 0, len(ents))
	for _, e := range ents {
		srcPaths = append(srcPaths, e.Path)
	}
	stem := fileops.ArchiveStemForEntries(ents, a.t("menu.compress_archive_name"))
	a.markWindowInteracted()
	a.statusNote = a.tf("note.compressing", stem+spec.Ext)

	run := func() {
		outPath, err := a.eng.FileOps.CompressToDir(context.Background(), hostID, srcPaths, destDir, stem, format)
		finish := func() {
			if err != nil {
				a.statusNote = a.tf("note.compress_failed", err.Error())
				return
			}
			a.statusNote = a.tf("note.compressed", basePathForHost(hostID, outPath))
			a.reloadVisibleTabs()
			a.refreshMultiColumnDirs(t)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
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

// viewContentStage renders the workspace and the settings page inside the
// main content slot. Keeping this transition below the sidebar split means
// the app sidebar never moves, dims, or gets covered when Settings opens.
func (a *App) viewContentStage(c *ui.Context) {
	p := a.palette
	stage := ui.Box(c.Key("content-page-stage")).Fill().Background(p.BgCanvas).Clip()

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
		// Layer 1: workspace content, parallaxing left inside the content clip.
		workspaceLayer := ui.Box(c.Key("content-workspace-layer")).
			Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(p.BgCanvas)
		if settingsSettledOpen {
			workspaceLayer.Hidden(true)
		} else if settingsVisible {
			if a.settingsOpen {
				workspaceLayer.IgnoreInput(true)
			}
			if settingsProg > 0 {
				workspaceLayer.TranslatePercent(-settingsPageParallaxPct*settingsProg, 0)
			}
		}
		workspaceLayer.Children(func() {
			a.viewWorkspace(c)
		})

		// Layer 2: Content-local scrim over the receding workspace.
		if settingsTransitioning && settingsProg > 0 {
			scrimMax := float32(0.10)
			if p.Dark {
				scrimMax = 0.30
			}
			scrim := ui.Box(c.Key("settings-page-scrim")).
				Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(ui.RGBA(0, 0, 0, scrimMax*settingsProg))
			if !a.settingsOpen {
				scrim.PassThrough()
			}
		}

		// Layer 3: Settings page sliding in from the right, clipped to content.
		if settingsVisible {
			settingsLayer := ui.Box(c.Key("content-settings-layer")).
				Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(p.SettingsPage)
			if !a.settingsOpen {
				settingsLayer.IgnoreInput(true)
			}
			if settingsProg < 1 {
				settingsLayer.TranslatePercent((1-settingsProg)*100, 0)
			}
			if settingsTransitioning && settingsProg > 0 {
				shadowAlpha := float32(0.14)
				if p.Dark {
					shadowAlpha = 0.34
				}
				settingsLayer.Shadow(-10, 0, 26, 0, ui.RGBA(0, 0, 0, shadowAlpha*settingsProg))
			}
			settingsLayer.Children(func() {
				a.viewSettingsModal(c)
				if settingsTransitioning && settingsProg > 0 {
					ui.Box(c.Key("settings-page-edge")).
						Absolute().Top(0).Left(0).Bottom(0).Width(1).
						Background(p.SettingsCardBorder.Alpha(settingsProg)).
						PassThrough()
				}
			})
		}
	})
}

// View builds the full MyGo Native UI frame.
func (a *App) View(c *ui.Context) {
	a.fileDragActive = a.fileDragSticky
	a.fileDragSticky = false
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
	if pt := a.videoFullscreen; pt != nil && pt.nativeVideo != nil && pt.nativeVideo.fullscreen {
		a.viewNativeVideoFullscreen(c, pt)
		a.viewConfirmModal(c)
		return
	}
	a.syncNativeVideoLifecycle()
	a.syncNativeAudioLifecycle()
	a.tickPendingAutoPreviews(c)

	// Sidebar and content are split at the top level. Settings only replace
	// the content pane, so the app sidebar stays fixed and interactive.
	ui.Box(c.Key("window-main-body")).Grow(1).FillWidth().Background(a.palette.BgSidebar).Children(func() {
		a.viewCollapsibleSplit(c, collapsibleSplitConfig{
			key:           "split:sidebar",
			open:          a.showSidebar,
			size:          &a.sidebarWidth,
			overshoot:     &a.sidebarDragOvershoot,
			sideMin:       180,
			sideMax:       320,
			resetSize:     224,
			hideDivider:   true,
			subtleDivider: true,
			onProgress: func(st collapsibleSplitState) {
				a.sidebarOpenProgress = st.Progress
				a.sidebarRenderedSpan = st.Span
				a.sidebarTargetDelta = st.TargetSpan - st.Span
				a.sidebarAnimating = st.Animating
				a.sidebarAnim = st.Anim
			},
		},
			func() { a.viewContentPanel(c) },
			func() { a.viewSidebar(c) },
		)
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

	// Staging area move result modal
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

	// MCP remote folder picker sits above Settings.
	if a.viewModal(c, "modal:mcp-root-picker", &a.mcpRootPickerOpen, false, func() {
		a.viewMCPRootPickerModal(c)
	}) {
		a.closeMCPRootPicker()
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

	// rclone.conf import modal (opened from Devices settings or Add Device).
	if a.viewModal(c, "modal:rclone-import", &a.rcloneImportOpen, false, func() {
		a.viewRcloneImportModal(c)
	}) {
		a.closeRcloneImportModal()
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

	// Windows WinFsp dependency guide opened from Settings → Mount.
	a.viewModal(c, "modal:mount-winfsp-guide", &a.mountGuideOpen, false, func() {
		a.viewMountWinFspGuideModal(c)
	})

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

	if a.viewModalWithOptions(c, "modal:workspace-editor", &a.workspaceEditOpen, false, modalOptions{}, func() {
		a.viewWorkspaceEditorModal(c)
	}) {
		a.closeWorkspaceEditor()
	}

	if a.viewModalWithOptions(c, "modal:workspace-delete", &a.workspaceDeleteOpen, false, modalOptions{
		dismissOnBackdrop: false,
	}, func() {
		if a.workspaceDeleteID != "" && len(a.workspaceDeleteEntries) == 0 {
			a.viewWorkspaceConfirmDeleteModal(c)
		} else {
			a.viewWorkspaceDeleteModal(c)
		}
	}) {
		a.cancelWorkspaceMemberDelete()
		a.workspaceDeleteID = ""
		a.workspaceDeleteName = ""
	}
	// Save Tool Action modal (from a read-only command output tab)
	a.viewModal(c, "modal:command-save", &a.commandSaveOpen, false, func() {
		a.viewCommandSaveModal(c)
	})

	// Unified confirmation queue renders last so it stays above Settings and
	// other modals even when a background task asks for confirmation.
	a.viewConfirmModal(c)
	a.notifyMenuStateIfChanged()
}

func (a *App) handleShortcuts(c *ui.Context) {
	// The focused shortcut recorder consumes every key while active.
	if a.shortcutRecordingAction != "" {
		return
	}
	// A pending confirmation owns the keyboard and blocks the rest of the app.
	if a.hasConfirmRequests() {
		return
	}
	// Video fullscreen captures keyboard navigation inside its overlay.
	if a.videoFullscreen != nil {
		pt := a.videoFullscreen
		if pt.nativeVideo == nil {
			a.videoFullscreen = nil
		} else {
			if c.Shortcut(0, ui.KeyEscape) || c.Shortcut(0, ui.KeyF) {
				a.toggleNativeVideoFullscreen(pt)
			}
			return
		}
	}
	// If encrypted archive password modal is open, handle Enter / Escape only.
	if a.archivePwd.Open {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitArchivePasswordModal()
		} else if c.Shortcut(0, ui.KeyEscape) && !a.archivePwd.Busy {
			a.closeArchivePasswordModal()
		}
		return
	}
	// If Rename / New Folder / New File dialog is open, handle Enter / Escape only.
	if a.dialogOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitDialog()
		}
		return
	}
	if a.networkAlertOpen {
		if c.Shortcut(0, ui.KeyEnter) || c.Shortcut(0, ui.KeyEscape) {
			a.networkAlertOpen = false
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
		} else if !a.addHostOpen && !a.shortcutsOpen {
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
		return
	}
	if a.icloudStubGuardOpen {
		return
	}
	if a.workspaceDeleteOpen {
		if c.Shortcut(0, ui.KeyEnter) && len(a.workspaceDeleteEntries) > 0 {
			// Default focus is the safe "remove from workspace" action.
			// The delete-workspace-definition modal (no entries) never
			// confirms on Enter; require an explicit button click there.
			a.confirmRemoveMembersOnly()
		}
		return
	}
	if a.workspaceEditOpen {
		return
	}
	if a.moveConflictOpen || a.transferConflictOpen || a.remotePickerOpen || a.spaceResultOpen {
		return
	}
	if a.settingsOpen {
		if !a.hasSettingsChildModalOpen() && !a.hasSettingsDropdownOpen() {
			if a.shortcut(c, shortcut.ActionToggleSidebar) {
				a.setSidebarOpen(!a.showSidebar)
				return
			}
			if c.Shortcut(0, ui.KeyEscape) || a.shortcut(c, shortcut.ActionHistoryBack) {
				if a.settingsTab == SettingsTabSync && a.settingsSyncHistoryOpen {
					a.resetSyncHistory()
				} else if a.settingsTab == SettingsTabTimeline && a.timelineSelected != nil {
					a.clearTimelineSelection()
				} else {
					a.CloseSettingsModal()
				}
			}
		}
		return
	}
	if a.addHostOpen || a.rcloneImportOpen || a.shortcutsOpen || a.macPermissionOpen ||
		a.dirPermissionModalOpen || a.nativeTagPickerOpen || a.appPickerOpen ||
		a.networkAlertOpen ||
		a.syncEditOpen || a.syncFolderPickerOpen || a.mcpRootPickerOpen || a.commandSaveOpen {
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
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.togglePreviewOrMultiColumn(a.curTab())
		}
	}
	if a.shortcut(c, shortcut.ActionSplitDirHorizontal) {
		a.splitDirTab(a.activeDirPaneID, 0, SplitVertical)
	} else if a.shortcut(c, shortcut.ActionSplitDirVertical) {
		a.splitDirTab(a.activeDirPaneID, 0, SplitHorizontal)
	}
	if a.shortcut(c, shortcut.ActionSplitPreviewDown) {
		a.splitPreviewTab(0, 0, SplitVertical)
	} else if a.shortcut(c, shortcut.ActionSplitPreviewRight) {
		a.splitPreviewTab(0, 0, SplitHorizontal)
	}
	if a.shortcut(c, shortcut.ActionViewList) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewList)
		}
	}
	if a.shortcut(c, shortcut.ActionViewGrid) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewGrid)
		}
	}
	if a.shortcut(c, shortcut.ActionViewTree) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewTree)
		}
	}
	if a.shortcut(c, shortcut.ActionViewGallery) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewGallery)
		}
	}
	if a.shortcut(c, shortcut.ActionNewTab) {
		a.openNewTab()
	}
	if a.shortcut(c, shortcut.ActionReopenTab) {
		a.reopenLastClosedTab()
	}
	if c.Shortcut(ui.Ctrl, ui.KeyTab) {
		a.cycleBrowserTab(1)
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
		a.toggleTabShowHidden(a.curTab())
	}

	// Quick-Jump keyboard navigation is handled inside viewQuickJumpModal
	// because window shortcuts outside a Modal() are inert while it is open.
	if a.quickOpen {
		return
	}

	// Skip file shortcuts while typing in a TextInput or while a native
	// media player has keyboard focus (it consumes its own player keys).
	if c.FocusTakesText() || a.nativeVideoHasFocus(c) || a.nativeAudioHasFocus(c) {
		return
	}
	if a.handleNativeTableCopyShortcut(c) {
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
	if len(t.SelectedSet) > 0 && c.Shortcut(0, ui.KeyEscape) {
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
	if a.isGalleryActive(t) && c.Shortcut(ui.Shift, ui.KeyRight) {
		a.extendSelectionByDelta(t, 1)
		return
	}
	if a.isGalleryActive(t) && c.Shortcut(ui.Shift, ui.KeyLeft) {
		a.extendSelectionByDelta(t, -1)
		return
	}

	if a.handleMultiColumnShortcuts(c, t) {
		if a.shortcutPlainSpace(c, shortcut.ActionTogglePreview) {
			if !a.isGitProjectMode(t) {
				a.markWindowInteracted()
				a.togglePreviewOrMultiColumn(t)
			}
		}
		return
	}

	// List / Grid / Tree navigation
	moveDown := c.Shortcut(0, ui.KeyDown)
	moveUp := c.Shortcut(0, ui.KeyUp)

	if a.effectiveViewMode(t) == ViewTree {
		if moveDown {
			if next, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, 1); ok {
				t.clearPendingAutoPreview()
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = next
				t.AnchorIdx = next
				t.TreeState.ScrollIntoView(next)
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
		}
		if moveUp {
			if prev, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, -1); ok {
				t.clearPendingAutoPreview()
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = prev
				t.AnchorIdx = prev
				t.TreeState.ScrollIntoView(prev)
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
		}
		if c.Shortcut(0, ui.KeyRight) {
			a.treeNavigateRight(t)
		}
		if c.Shortcut(0, ui.KeyLeft) {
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
	} else if a.isGalleryActive(t) {
		goParent := a.shortcut(c, shortcut.ActionGoParent)
		openSel := c.Shortcut(0, ui.KeyEnter)
		moveLeft := c.Shortcut(0, ui.KeyLeft)
		moveRight := c.Shortcut(0, ui.KeyRight)
		switch {
		case moveRight || moveDown:
			a.moveGallerySelection(t, 1)
		case moveLeft || moveUp:
			a.moveGallerySelection(t, -1)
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
	} else {
		goParent := a.shortcut(c, shortcut.ActionGoParent)
		openSel := c.Shortcut(0, ui.KeyEnter)

		if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
			t.clearSelection()
			t.SelectedIdx++
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(a.recentListRowForEntry(t, t.SelectedIdx))
			t.GridState.ScrollIntoView(t.SelectedIdx)
			ent := t.Filtered[t.SelectedIdx]
			if a.isColumnPreviewContainer(ent) {
				a.clearEphemeralPreviewForTab(t)
				if a.canMultiColumnInTab(t) && t.AutoPreview {
					a.openMultiColumnForEntry(t, ent)
				}
			} else {
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
			if t.CategoryID != "" && t.CategoryHasMore && !t.CategoryLoadingMore && t.SelectedIdx >= len(t.Filtered)-15 {
				a.loadMoreCategoryEntries(t)
			}
		}
		if moveUp && len(t.Filtered) > 0 && (t.SelectedIdx > 0 || t.SelectedIdx < 0) {
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
			t.clearSelection()
			if t.SelectedIdx < 0 {
				t.SelectedIdx = len(t.Filtered) - 1
			} else {
				t.SelectedIdx--
			}
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(a.recentListRowForEntry(t, t.SelectedIdx))
			t.GridState.ScrollIntoView(t.SelectedIdx)
			ent := t.Filtered[t.SelectedIdx]
			if a.isColumnPreviewContainer(ent) {
				a.clearEphemeralPreviewForTab(t)
				if a.canMultiColumnInTab(t) && t.AutoPreview {
					a.openMultiColumnForEntry(t, ent)
				}
			} else {
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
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
		if !a.isGitProjectMode(t) {
			a.markWindowInteracted()
			a.togglePreviewOrMultiColumn(t)
		}
	}
}

func (a *App) togglePreviewOrMultiColumn(t *Tab) {
	if t == nil {
		a.setPreviewOpen(!a.showPreview)
		return
	}
	if a.isGalleryActive(t) {
		return
	}
	if a.canMultiColumnInTab(t) {
		if t.MultiCol.Active {
			if t.MultiCol.FocusedCol > 0 && t.MultiCol.FocusedCol <= len(t.MultiCol.Columns) {
				col := t.MultiCol.Columns[t.MultiCol.FocusedCol-1]
				if col.SelectedIdx >= 0 && col.SelectedIdx < len(col.Items) && !a.colItemCanExpand(col.Items[col.SelectedIdx]) {
					a.setTabPreviewOpen(t, !t.ShowPreview)
					return
				}
			}
			a.closeMultiColumn(t)
			return
		}
		if ent, ok := a.selectedEntry(t); ok && a.isColumnPreviewContainer(ent) {
			a.openMultiColumnForEntry(t, ent)
			return
		}
	}
	if ent, ok := a.selectedEntry(t); ok && a.isColumnPreviewContainer(ent) {
		// In Grid/Tree views, folders/archives do not auto-open the right-hand preview pane.
		return
	}
	a.setTabPreviewOpen(t, !t.ShowPreview)
}

func (a *App) setSidebarOpen(open bool) {
	a.showSidebar = open
}

// UsesS3 reports whether any workspace tab in this window is browsing an S3 host.
func (a *App) UsesS3() bool {
	for _, t := range a.allTabs() {
		if t != nil && isS3Host(t.HostID) {
			return true
		}
	}
	return false
}

func (a *App) clearAllPendingAutoPreviews() {
	for _, t := range a.allTabs() {
		t.clearPendingAutoPreview()
	}
}

func (a *App) hasSettingsChildModalOpen() bool {
	return a.syncEditOpen || a.syncFolderPickerOpen || a.mcpRootPickerOpen || a.appPickerOpen ||
		a.addHostOpen || a.shortcutsOpen || a.macPermissionOpen ||
		a.dirPermissionModalOpen || a.icloudEnableOpen || a.icloudDeleteOpen ||
		a.icloudStubGuardOpen || a.networkAlertOpen || a.dialogOpen || a.archivePwd.Open ||
		a.nativeTagPickerOpen || a.moveConflictOpen || a.transferConflictOpen ||
		a.remotePickerOpen || a.spaceResultOpen || a.quickOpen || a.previewEditAlertOpen ||
		a.rcloneImportOpen || a.mountGuideOpen
}

func (a *App) hasSettingsDropdownOpen() bool {
	if a.settingsCompactMenuOpen || a.settingsLangOpen || a.syncDeviceSelectOpen || a.syncRulePicker != "" ||
		a.settingsMCPAuditClientOpen || a.settingsMCPAuditTimeOpen {
		return true
	}
	for _, open := range a.timelineSelectOpen {
		if open != nil && *open {
			return true
		}
	}
	for _, open := range a.settingsDefaultAppOpen {
		if open {
			return true
		}
	}
	for _, open := range a.syncSelectOpen {
		if open != nil && *open {
			return true
		}
	}
	return false
}

func (a *App) hasBlockingOverlayOpen() bool {
	return a.quickOpen || a.dialogOpen || a.archivePwd.Open || a.nativeTagPickerOpen ||
		a.settingsOpen || a.addHostOpen || a.shortcutsOpen ||
		a.macPermissionOpen ||
		a.icloudEnableOpen || a.icloudDeleteOpen || a.icloudStubGuardOpen ||
		a.moveConflictOpen || a.transferConflictOpen || a.remotePickerOpen || a.spaceResultOpen ||
		a.networkAlertOpen ||
		a.rcloneImportOpen
}

func (a *App) scheduleAutoPreviewExpand(c *ui.Context, t *Tab, ent provider.Entry) {
	if t == nil || !t.AutoPreview || a.isGalleryActive(t) {
		t.clearPendingAutoPreview()
		return
	}
	isColContainer := a.isColumnPreviewContainer(ent)
	if isColContainer {
		if !a.canMultiColumnInTab(t) || t.MultiCol.Active {
			t.clearPendingAutoPreview()
			return
		}
	} else if t.ShowPreview {
		t.clearPendingAutoPreview()
		return
	}
	if c == nil {
		t.clearPendingAutoPreview()
		if isColContainer {
			a.openMultiColumnForEntry(t, ent)
		} else {
			a.maybeAutoExpandPreviewForSelection(t)
			a.syncPreviewForTab(t)
		}
		return
	}
	t.pendingAutoPreview = pendingAutoPreviewState{
		due:    c.Now().Add(autoPreviewExpandDelay),
		hostID: ent.HostID,
		path:   ent.Path,
	}
	c.After(autoPreviewExpandDelay)
}

func (a *App) tickPendingAutoPreviews(c *ui.Context) {
	if c == nil {
		return
	}
	if a.hasBlockingOverlayOpen() || a.marquee.Active {
		a.clearAllPendingAutoPreviews()
		return
	}
	visible := make(map[*Tab]bool)
	for _, vt := range a.visibleDirTabs() {
		if vt != nil {
			visible[vt] = true
		}
	}
	now := c.Now()
	for _, t := range a.allTabs() {
		if t == nil || t.pendingAutoPreview.due.IsZero() {
			continue
		}
		if !visible[t] || !t.AutoPreview || t.selectedCount() != 1 {
			t.clearPendingAutoPreview()
			continue
		}
		ent, ok := a.selectedEntry(t)
		if !ok || ent.HostID != t.pendingAutoPreview.hostID || !samePathForHost(ent.HostID, ent.Path, t.pendingAutoPreview.path) {
			t.clearPendingAutoPreview()
			continue
		}
		isColContainer := a.isColumnPreviewContainer(ent)
		if isColContainer {
			if !a.canMultiColumnInTab(t) || t.MultiCol.Active {
				t.clearPendingAutoPreview()
				continue
			}
		} else if t.ShowPreview {
			t.clearPendingAutoPreview()
			continue
		}
		if rem := t.pendingAutoPreview.due.Sub(now); rem > 0 {
			c.After(rem)
			continue
		}
		t.clearPendingAutoPreview()
		if isColContainer {
			a.openMultiColumnForEntry(t, ent)
		} else {
			a.maybeAutoExpandPreviewForSelection(t)
			a.syncPreviewForTab(t)
		}
	}
}

func (a *App) maybeAutoExpandPreviewForSelection(t *Tab) {
	if t == nil || !t.AutoPreview || a.isGalleryActive(t) {
		return
	}
	ent, ok := a.selectedEntry(t)
	if !ok {
		return
	}
	if a.isColumnPreviewContainer(ent) {
		if a.canMultiColumnInTab(t) && !t.MultiCol.Active {
			a.openMultiColumnForEntry(t, ent)
		}
		return
	}
	if !t.ShowPreview {
		a.setTabPreviewOpen(t, true)
	}
}

func (a *App) handleDirBlankClick(t *Tab) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	a.focusPaneForTab(t)
	t.deselectAll()
	if a.isGalleryActive(t) {
		a.syncPreviewForTab(t)
		return
	}
	a.closeMultiColumn(t)
	if t.ShowPreview {
		a.setTabPreviewOpen(t, false)
	}
}

func (a *App) toggleTabAutoPreview(t *Tab) {
	if t == nil || a.isGalleryActive(t) {
		return
	}
	t.clearPendingAutoPreview()
	a.markWindowInteracted()
	if t.AutoPreview {
		t.AutoPreview = false
		a.closeMultiColumn(t)
		a.setTabPreviewOpen(t, false)
		return
	}
	t.AutoPreview = true
	if ent, ok := a.selectedEntry(t); ok {
		if a.isColumnPreviewContainer(ent) {
			if a.canMultiColumnInTab(t) {
				a.openMultiColumnForEntry(t, ent)
			}
			return
		}
		a.setTabPreviewOpen(t, true)
	} else if t.PreviewRoot != nil && t.PreviewRoot.totalTabCount() > 0 {
		a.setTabPreviewOpen(t, true)
	}
}

func (a *App) setTabPreviewOpen(t *Tab, open bool) {
	if t == nil {
		return
	}
	if a.isGitProjectMode(t) && !open {
		return
	}
	t.clearPendingAutoPreview()
	t.ShowPreview = open
	if t == a.curTab() {
		a.showPreview = open
	}
	if open {
		a.syncPreviewForTab(t)
		a.syncTabAdaptivePreviewWidth(t, 0)
		a.ensureVisiblePreviewWebViewsForTab(t)
	}
}

func (a *App) setPreviewOpen(open bool) {
	a.showPreview = open
	if t := a.curTab(); t != nil {
		a.setTabPreviewOpen(t, open)
	}
}

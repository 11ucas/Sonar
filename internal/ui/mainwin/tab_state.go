package mainwin

import (
	"context"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/gitops"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/recent"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/trash"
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

type s3TabState struct {
	s3Next         string
	s3LoadingMore  bool
	s3PageSkeleton delayedSkeleton
	s3PageRequest  uint64
	s3AutoPage     bool
	s3PageErr      string
	s3TreeNext     map[string]string
}

type dirLoadState struct {
	DirGen            uint64
	DirLoading        bool
	dirCancel         context.CancelFunc
	dirSkeleton       delayedSkeleton
	initialSelectFile string
}

type trashTabState struct {
	TrashView  bool // true when viewing the in-app Windows Recycle Bin
	TrashItems []trash.Item
}

type nativeTagTabState struct {
	NativeTagKey   string
	NativeTagName  string
	NativeTagColor uint8
	NativeTagMixed bool
}

type recentTabState struct {
	RecentTab        recent.TabKind
	RecentMenuOpen   bool
	RecentItems      []recent.Item
	RecentSections   []recent.Section
	RecentListRows   []recentListRow
	recentEntryToRow map[int]int
	recentLastLoad   time.Time
}

type appResourceTabState struct {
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
}

type spaceTabState struct {
	SpaceItems       []spacepkg.Item
	SpaceGroups      []spacepkg.Group
	SpaceRows        []spaceListRow
	spaceEntryToRow  map[int]int
	SpaceStatuses    map[string]string
	spaceItemByEntry map[string]spacepkg.Item
	spaceLastLoad    time.Time
}

type categoryTabState struct {
	categoryCancel      context.CancelFunc
	categoryFilterTimer *time.Timer
	categorySkeleton    delayedSkeleton
}

type categoryPagingState struct {
	CategoryGen         uint64
	CategoryTotal       int
	CategoryHasMore     bool
	CategoryLoading     bool
	CategoryLoadingMore bool
}

type pathBarState struct {
	PathEditing      bool
	PathInput        string
	PathFocusReq     bool
	PathErr          string
	featureTabBounds ui.Rect
	searchFocusReq   bool
	searchInput      ui.Handle
}

type viewScrollState struct {
	ListState  ui.ListState
	GridState  gridViewState
	TreeState  ui.ListState
	listScroll ui.ScrollState
	gridScroll ui.ScrollState
	treeScroll ui.ScrollState
}

type gitTabState struct {
	IsGitRepo                  bool
	GitProjectActive           bool
	gitSavedViewMode           ViewMode
	gitSavedShowHidden         bool
	gitSavedHiddenOver         bool
	gitSavedShowPreview        bool
	gitSavedStateValid         bool
	GitStatus                  gitops.RepoStatus
	GitStatusLoading           bool
	GitStatusDir               string
	GitStatusGen               uint64
	gitSavedPreviewWidth       float32
	gitSavedPreviewWidthManual bool
	devChangesSelectionKey     string
	GitChanges                 []gitops.ChangeFile
	GitChangesDir              string
	GitChangesLoading          bool
	GitChangesErr              string
	GitChangesGen              uint64
	DevDiffExpanded            map[string]bool
	DevDiffCollapsed           map[string]bool
	GitPRs                     []gitops.PullRequest
	GitPRDir                   string
	GitPRLoading               bool
	GitPRErrCode               string
	GitPRErrDetail             string
	GitPRGen                   uint64
	GitPRFetchedAt             time.Time
	devFolderClickPath         string
	devFolderClickPrev         bool
	devFolderClickAt           time.Time
	GitWorktreeMenuOpen        bool
	GitBranchMenuOpen          bool
	GitWorktreeQuery           string
	GitBranchQuery             string
	gitWorktreeFocusReq        bool
	gitBranchFocusReq          bool
	gitWorktreeInput           ui.Handle
	gitBranchInput             ui.Handle
}

type treeModeState struct {
	TreeExpanded map[string]bool
	TreeChildren map[string][]provider.Entry
	treeLoads    map[string]*treeDirectoryLoad
	TreeErrors   map[string]string
	TreeRows     []TreeRow
}

type historyTabState struct {
	BackStack    []string
	ForwardStack []string
}

type previewLayoutState struct {
	ActivePreviewPaneID   uint64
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
	pendingAutoPreview    pendingAutoPreviewState
	doubleClickSuppress   doubleClickSuppressState
	previewDragOvershoot  float32
	MultiCol              MultiColumnState
}

type galleryTabState struct {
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

type browseState struct {
	ErrMsg            string
	RemoteUnavailable string
	remoteRetryTimer  *time.Timer
	DirAccess         *dirAccessIssue
	ChildDirAccess    map[string]*dirAccessIssue
}

type Tab struct {
	ID     uint64
	HostID provider.HostID
	Dir    string
	dirLoadState
	s3TabState
	CategoryID  string // non-empty when viewing a Finder tag collection or Recent view
	CategoryLbl string
	trashTabState
	nativeTagTabState
	recentTabState
	appResourceTabState
	spaceTabState
	categoryPagingState
	categoryTabState
	Entries     []provider.Entry
	Filtered    []provider.Entry
	SelectedIdx int
	AnchorIdx   int
	SelectedSet map[string]bool // multi-selected paths (empty or len<=1 means single-item selection)
	FilterText  string
	SearchOpen  bool
	pathBarState
	viewScrollState
	ViewMode ViewMode
	gitTabState
	ImagePrimary bool // listing is mostly images; auto-grid does not change the preferred view
	treeModeState
	historyTabState
	SortField            SortField
	SortDesc             bool
	ShowHidden           bool
	ShowHiddenOverridden bool
	browseState
	PreviewRoot *PreviewSplitNode
	previewLayoutState
	PreviewWidth float32
	ShowPreview  bool
	AutoPreview  bool
	galleryTabState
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

func (t *Tab) isPathSelected(path string, idx int) bool {
	if len(t.SelectedSet) > 0 {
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

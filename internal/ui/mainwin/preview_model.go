package mainwin

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// PreviewDropZone identifies where a dragged file or preview tab will land inside a preview pane.
type PreviewDropZone int

const (
	DropZoneNone PreviewDropZone = iota
	DropZoneCenter
	DropZoneLeft
	DropZoneRight
	DropZoneTop
	DropZoneBottom
)

// SplitAxis determines whether a recursive preview split divides horizontally (left|right) or vertically (top/bottom).
type SplitAxis int

const (
	SplitHorizontal SplitAxis = iota
	SplitVertical
)

const (
	maxPreviewPanes     = 4
	maxLiveWebViews     = 8
	edgeDropThreshold   = 0.25
	defaultPreviewWidth = 400
)

// PreviewTabDragPayload is dragged when reordering, moving, or splitting an existing preview tab.
type PreviewTabDragPayload struct {
	PaneID uint64
	TabID  uint64
}

// PreviewTab holds the complete state of a single file/directory preview tab.
type PreviewTab struct {
	ID                    uint64
	HostID                provider.HostID
	Path                  string
	Pinned                bool // false = ephemeral italic preview tab; true = pinned permanent tab
	ReadOnly              bool // true for read-only archive inner previews
	DisplayTitle          string
	DisplayTooltip        string
	ArchiveSourcePath     string
	ArchiveInnerPath      string
	Plan                  preview.Plan
	EditMode              bool
	Dirty                 bool
	EditBlockReason       string
	IsChanges             bool
	ShowInspector         bool
	DirSummary            string
	DirAccess             *dirAccessIssue
	NativeTextBody        string
	NativeWrap            bool
	nativeFocus           bool
	nativeCode            *nativeCodeDoc
	nativeImage           *nativeImageDoc
	nativeMarkdown        *nativeMarkdownDoc
	nativeTable           *nativeTableDoc
	nativeExcel           *nativeExcelDoc
	nativeWord            *nativeWordDoc
	nativeImageViewW      float32
	nativeImageViewH      float32
	nativeImageViewDPR    float32
	nativeVideo           *nativeVideoState
	nativePDF             *nativePDFState
	nativeAudio           *nativeAudioState
	command               *commandTabState // non-nil for read-only command output tabs
	ToolbarSearchOpen     bool
	ToolbarSearchID       string
	ToolbarSearchQuery    string
	ToolbarFocusSearch    bool
	ToolbarInputs         map[string]string
	InspectInfo           FileInspectInfo
	InspectGeneralOpen    bool
	InspectPermsOpen      bool
	InspectNativeTagsOpen bool
	LoadGen               uint64

	// Async metadata & WebView skeleton loading state
	MetaLoading       bool
	MetaSkeleton      bool
	metaSkeletonTimer *time.Timer

	// Lazy per-tab embedded WebView with LRU eviction support
	WV                    *mygo.WebView
	LoadedURL             string
	LastUsed              uint64
	WVLoading             bool
	WVSkeleton            bool
	wvLoadGen             uint64
	wvLoadBound           bool
	wvOffFinish           func()
	wvOffFail             func()
	pendingToolbarActions []string
	wvSkeletonTimer       *time.Timer
	wvFallbackTimer       *time.Timer
	onWebViewGone         func(token string)

	// Async local image editability inspection for the floating Edit button.
	ImageEditInspectKey string
	ImageEditInspecting bool
	ImageEditInspected  bool
	ImageEditEditable   bool
	ImageEditReason     string
}

func (pt *PreviewTab) Title() string {
	if pt == nil {
		return ""
	}
	if pt.DisplayTitle != "" {
		return pt.DisplayTitle
	}
	if pt.Plan.Entry.Name != "" {
		return pt.Plan.Entry.Name
	}
	if pt.Path != "" {
		base := filepath.Base(pt.Path)
		if base != "" && base != "." {
			return base
		}
		return pt.Path
	}
	return ""
}

func (pt *PreviewTab) isRasterImage() bool {
	if pt == nil {
		return false
	}
	ent := pt.Plan.Entry
	return ent.Path != "" && !ent.IsDir && !ent.IsCloudOnly() && ent.HostID == provider.LocalHostID && IsRasterImageExt(ent.Ext)
}

// isArchive reports whether pt is handled by the built-in archive plugin.
func (pt *PreviewTab) isArchive() bool {
	return pt != nil && pt.Plan.PluginID == "sonar.archive"
}

func (a *App) isArchiveEntry(ent provider.Entry) bool {
	return !ent.IsDir && preview.IsArchiveName(ent.Name)
}

// isColumnPreviewContainer reports whether ent is a folder (excluding macOS .app bundles)
// or a supported archive file that previews via multi-column browsing instead of auto-opening
// the right-hand preview pane.
func (a *App) isColumnPreviewContainer(ent provider.Entry) bool {
	if ent.Path == "" {
		return false
	}
	if ent.IsDir {
		return !a.isLocalMacApp(ent)
	}
	return a.isArchiveEntry(ent)
}

// previewTabIsMetadataOnly reports whether pt represents a folder or archive
// opened explicitly in a preview tab, which renders only native metadata (General,
// Finder Tags, Permissions) with no top toolbar, floating action pill, or WebView.
func (a *App) previewTabIsMetadataOnly(pt *PreviewTab) bool {
	if pt == nil || pt.Plan.Entry.Path == "" {
		return false
	}
	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		return false
	}
	if pt.Plan.Entry.IsDir {
		return true
	}
	return a.isArchiveEntry(pt.Plan.Entry)
}

// isNativeImage reports whether pt is an image rendered by the built-in
// native MyGo image preview.
func (pt *PreviewTab) isNativeImage() bool {
	return pt != nil && pt.Plan.Kind == preview.KindNativeImage
}

// nativeImageReady reports whether pt's native image preview has a bitmap
// ready to show (as opposed to loading or an unsupported/error card).
func (pt *PreviewTab) nativeImageReady() bool {
	return pt != nil && pt.nativeImage != nil && pt.nativeImage.status == nativeImageReady && pt.nativeImage.currentBitmap() != nil
}

func (pt *PreviewTab) needsWebView() bool {
	if pt == nil {
		return false
	}
	if pt.Plan.Entry.IsCloudOnly() {
		return false
	}
	if pt.ShowInspector {
		return false
	}
	return pt.Plan.Kind == preview.KindWebView || pt.Plan.Kind == preview.KindCLI
}

// PreviewPane is a leaf container inside a directory tab's recursive preview split tree.
type PreviewPane struct {
	focusRegion ui.Handle
	ID          uint64
	Tabs        []*PreviewTab
	ActiveIdx   int
}

func (pp *PreviewPane) activeTab() *PreviewTab {
	if pp == nil || len(pp.Tabs) == 0 {
		return nil
	}
	if pp.ActiveIdx < 0 {
		pp.ActiveIdx = 0
	}
	if pp.ActiveIdx >= len(pp.Tabs) {
		pp.ActiveIdx = len(pp.Tabs) - 1
	}
	return pp.Tabs[pp.ActiveIdx]
}

func (pp *PreviewPane) findTabByID(tabID uint64) (int, *PreviewTab) {
	if pp == nil {
		return -1, nil
	}
	for i, t := range pp.Tabs {
		if t.ID == tabID {
			return i, t
		}
	}
	return -1, nil
}

func (pp *PreviewPane) findTabByPath(hostID provider.HostID, path string) (int, *PreviewTab) {
	if pp == nil {
		return -1, nil
	}
	clean := cleanPathForHost(hostID, path)
	for i, t := range pp.Tabs {
		if t.HostID == hostID && cleanPathForHost(hostID, t.Path) == clean {
			return i, t
		}
	}
	return -1, nil
}

func (pp *PreviewPane) findEphemeralTab() (int, *PreviewTab) {
	if pp == nil {
		return -1, nil
	}
	for i, t := range pp.Tabs {
		if !t.Pinned {
			return i, t
		}
	}
	return -1, nil
}

// PreviewSplitNode is either a leaf PreviewPane or a binary split container.
type PreviewSplitNode struct {
	ID     uint64
	Axis   SplitAxis
	Ratio  float32 // 0..100 percentage allocated to First
	First  *PreviewSplitNode
	Second *PreviewSplitNode
	Pane   *PreviewPane
}

func (n *PreviewSplitNode) isLeaf() bool {
	return n != nil && n.Pane != nil
}

func (n *PreviewSplitNode) leafCount() int {
	if n == nil {
		return 0
	}
	if n.isLeaf() {
		return 1
	}
	return n.First.leafCount() + n.Second.leafCount()
}

func (n *PreviewSplitNode) hasAxis(axis SplitAxis) bool {
	if n == nil || n.isLeaf() {
		return false
	}
	if n.Axis == axis {
		return true
	}
	return n.First.hasAxis(axis) || n.Second.hasAxis(axis)
}

func (n *PreviewSplitNode) findPane(paneID uint64) *PreviewPane {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		if n.Pane.ID == paneID {
			return n.Pane
		}
		return nil
	}
	if p := n.First.findPane(paneID); p != nil {
		return p
	}
	return n.Second.findPane(paneID)
}

func (n *PreviewSplitNode) firstLeaf() *PreviewPane {
	if n == nil {
		return nil
	}
	if n.isLeaf() {
		return n.Pane
	}
	if p := n.First.firstLeaf(); p != nil {
		return p
	}
	return n.Second.firstLeaf()
}

func (n *PreviewSplitNode) walkPanes(fn func(*PreviewPane)) {
	if n == nil {
		return
	}
	if n.isLeaf() {
		fn(n.Pane)
		return
	}
	n.First.walkPanes(fn)
	n.Second.walkPanes(fn)
}

func (n *PreviewSplitNode) walkTabs(fn func(*PreviewPane, *PreviewTab)) {
	n.walkPanes(func(pp *PreviewPane) {
		for _, t := range pp.Tabs {
			fn(pp, t)
		}
	})
}

func (n *PreviewSplitNode) totalTabCount() int {
	count := 0
	n.walkPanes(func(pp *PreviewPane) {
		count += len(pp.Tabs)
	})
	return count
}

func (a *App) allocPreviewID() uint64 {
	a.nextPreviewID++
	return a.nextPreviewID
}

func (a *App) ensureTabPreviewTree(t *Tab) {
	if t == nil {
		return
	}
	if t.PreviewWidth <= 0 {
		t.PreviewWidth = defaultPreviewWidth
	}
	if t.PreviewRoot == nil {
		pane := &PreviewPane{ID: a.allocPreviewID()}
		t.PreviewRoot = &PreviewSplitNode{
			ID:   a.allocPreviewID(),
			Pane: pane,
		}
		t.ActivePreviewPaneID = pane.ID
	}
}

func (a *App) curPreviewRoot() *PreviewSplitNode {
	t := a.curTab()
	if t == nil {
		return nil
	}
	a.ensureTabPreviewTree(t)
	return t.PreviewRoot
}

func (a *App) activePreviewPaneFor(t *Tab) *PreviewPane {
	if t == nil {
		return nil
	}
	a.ensureTabPreviewTree(t)
	if p := t.PreviewRoot.findPane(t.ActivePreviewPaneID); p != nil {
		return p
	}
	p := t.PreviewRoot.firstLeaf()
	if p != nil {
		t.ActivePreviewPaneID = p.ID
	}
	return p
}

func (a *App) dirTabForPreviewPane(paneID uint64) *Tab {
	if paneID != 0 {
		for _, t := range a.allTabs() {
			if t != nil && t.PreviewRoot != nil && t.PreviewRoot.findPane(paneID) != nil {
				return t
			}
		}
	}
	return a.curTab()
}

func (a *App) activePreviewPane() *PreviewPane {
	return a.activePreviewPaneFor(a.curTab())
}

func (a *App) activePreviewTab() *PreviewTab {
	p := a.activePreviewPane()
	if p == nil {
		return nil
	}
	return p.activeTab()
}

func (a *App) newPreviewTab(pinned bool) *PreviewTab {
	pt := &PreviewTab{
		ID:                    a.allocPreviewID(),
		Pinned:                pinned,
		InspectGeneralOpen:    true,
		InspectPermsOpen:      true,
		InspectNativeTagsOpen: true,
	}
	pt.onWebViewGone = func(token string) {
		a.eng.Preview.ClearToolbar(token)
	}
	return pt
}

const maxDirCountProbe = 10001

func (a *App) countPreviewDirEntries(ctx context.Context, p provider.FileProvider, hostID provider.HostID, dirPath string) (count int, truncated bool, err error) {
	if a.previewDirCountFn != nil {
		return a.previewDirCountFn(ctx, p, hostID, dirPath)
	}
	return countDirEntriesFast(ctx, p, hostID, dirPath)
}

// countDirEntriesFast counts entries inside dirPath without statting every child on local disks.
func countDirEntriesFast(ctx context.Context, p provider.FileProvider, hostID provider.HostID, dirPath string) (count int, truncated bool, err error) {
	if hostID == provider.LocalHostID {
		f, openErr := os.Open(dirPath)
		if openErr != nil {
			return 0, false, openErr
		}
		defer f.Close()
		names, readErr := f.Readdirnames(maxDirCountProbe)
		if readErr != nil && readErr != io.EOF {
			return 0, false, readErr
		}
		if len(names) >= maxDirCountProbe {
			return maxDirCountProbe - 1, true, nil
		}
		return len(names), false, nil
	}
	if p == nil {
		return 0, false, os.ErrNotExist
	}
	sub, next, listErr := listDirectoryPage(ctx, p, dirPath, "")
	return len(sub), next != "", listErr
}

func (a *App) formatDirSummary(count int, truncated bool) string {
	if !truncated {
		return a.tf("preview.dir_items", count)
	}
	base := a.tf("preview.dir_items", count)
	return strings.Replace(base, strconv.Itoa(count), formatCommas(int64(count))+"+", 1)
}

func replaceURLQueryParam(rawURL, key, val string) string {
	if rawURL == "" {
		return rawURL
	}
	prefix := key + "="
	idx := strings.Index(rawURL, "?"+prefix)
	if idx < 0 {
		idx = strings.Index(rawURL, "&"+prefix)
	}
	if idx < 0 {
		sep := "?"
		if strings.Contains(rawURL, "?") {
			sep = "&"
		}
		return rawURL + sep + prefix + val
	}
	start := idx + 1 + len(prefix)
	end := strings.IndexByte(rawURL[start:], '&')
	if end < 0 {
		return rawURL[:start] + val
	}
	return rawURL[:start] + val + rawURL[start+end:]
}

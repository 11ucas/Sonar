package mainwin

import (
	"path/filepath"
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

// isMediaImage reports whether pt is an image handled by the built-in
// media plugin (video and audio keep their own page controls and the
// top toolbar).
func (pt *PreviewTab) isMediaImage() bool {
	if pt == nil || pt.Plan.PluginID != "sonar.media" {
		return false
	}
	ent := pt.Plan.Entry
	if ent.Path == "" || ent.IsDir || ent.IsCloudOnly() {
		return false
	}
	mime := strings.ToLower(ent.MimeType)
	if strings.HasPrefix(mime, "video/") || strings.HasPrefix(mime, "audio/") {
		return false
	}
	if strings.HasPrefix(mime, "image/") {
		return true
	}
	switch strings.ToLower(ent.Ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return true
	}
	return false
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

func (pt *PreviewTab) stopMetaTimer() {
	if pt == nil {
		return
	}
	if pt.metaSkeletonTimer != nil {
		pt.metaSkeletonTimer.Stop()
		pt.metaSkeletonTimer = nil
	}
}

func (pt *PreviewTab) stopWVTimers() {
	if pt == nil {
		return
	}
	if pt.wvSkeletonTimer != nil {
		pt.wvSkeletonTimer.Stop()
		pt.wvSkeletonTimer = nil
	}
	if pt.wvFallbackTimer != nil {
		pt.wvFallbackTimer.Stop()
		pt.wvFallbackTimer = nil
	}
}

func (pt *PreviewTab) destroyWebView() {
	if pt == nil {
		return
	}
	pt.stopMetaTimer()
	pt.stopWVTimers()
	if pt.wvOffFinish != nil {
		pt.wvOffFinish()
		pt.wvOffFinish = nil
	}
	if pt.wvOffFail != nil {
		pt.wvOffFail()
		pt.wvOffFail = nil
	}
	pt.wvLoadBound = false
	pt.WVLoading = false
	pt.WVSkeleton = false
	if pt.Plan.Token != "" && pt.onWebViewGone != nil {
		pt.onWebViewGone(pt.Plan.Token)
	}
	if pt.WV == nil {
		return
	}
	if !pt.WV.IsDestroyed() {
		pt.WV.Destroy()
	}
	pt.WV = nil
	pt.LoadedURL = ""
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

func dropZoneToSplit(zone PreviewDropZone) (SplitAxis, bool) {
	switch zone {
	case DropZoneLeft:
		return SplitHorizontal, true
	case DropZoneRight:
		return SplitHorizontal, false
	case DropZoneTop:
		return SplitVertical, true
	case DropZoneBottom:
		return SplitVertical, false
	default:
		return SplitHorizontal, false
	}
}

func (a *App) insertSplitNode(node *PreviewSplitNode, targetPaneID uint64, newPane *PreviewPane, axis SplitAxis, insertBefore bool) *PreviewSplitNode {
	if node == nil {
		return nil
	}
	if node.isLeaf() {
		if node.Pane.ID != targetPaneID {
			return node
		}
		newLeaf := &PreviewSplitNode{
			ID:   a.allocPreviewID(),
			Pane: newPane,
		}
		first, second := node, newLeaf
		if insertBefore {
			first, second = newLeaf, node
		}
		return &PreviewSplitNode{
			ID:     a.allocPreviewID(),
			Axis:   axis,
			Ratio:  50,
			First:  first,
			Second: second,
		}
	}
	node.First = a.insertSplitNode(node.First, targetPaneID, newPane, axis, insertBefore)
	node.Second = a.insertSplitNode(node.Second, targetPaneID, newPane, axis, insertBefore)
	return node
}

func collapseEmptyPane(node *PreviewSplitNode, removePaneID uint64) *PreviewSplitNode {
	if node == nil {
		return nil
	}
	if node.isLeaf() {
		if node.Pane.ID == removePaneID {
			return nil
		}
		return node
	}
	node.First = collapseEmptyPane(node.First, removePaneID)
	node.Second = collapseEmptyPane(node.Second, removePaneID)
	if node.First == nil {
		return node.Second
	}
	if node.Second == nil {
		return node.First
	}
	return node
}

// computePreviewDropZone determines which edge split zone (outer 25%) or center zone the local pointer falls in.
func computePreviewDropZone(localX, localY, w, h float32, allowSplit bool) PreviewDropZone {
	if !allowSplit || w <= 0 || h <= 0 {
		return DropZoneCenter
	}
	nx := localX / w
	ny := localY / h
	if nx < 0 {
		nx = 0
	} else if nx > 1 {
		nx = 1
	}
	if ny < 0 {
		ny = 0
	} else if ny > 1 {
		ny = 1
	}

	dLeft := nx
	dRight := 1 - nx
	dTop := ny
	dBottom := 1 - ny

	minD := dLeft
	zone := DropZoneLeft
	if dRight < minD {
		minD = dRight
		zone = DropZoneRight
	}
	if dTop < minD {
		minD = dTop
		zone = DropZoneTop
	}
	if dBottom < minD {
		minD = dBottom
		zone = DropZoneBottom
	}

	if minD <= edgeDropThreshold {
		return zone
	}
	return DropZoneCenter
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
	if !open {
		a.deviceMenuOpen = false
	}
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
	return a.syncEditOpen || a.syncFolderPickerOpen || a.appPickerOpen ||
		a.addHostOpen || a.shortcutsOpen || a.macPermissionOpen ||
		a.dirPermissionModalOpen || a.icloudEnableOpen || a.icloudDeleteOpen ||
		a.icloudStubGuardOpen || a.connectServerOpen || a.mapDriveOpen ||
		a.openUNCOpen || a.networkAlertOpen || a.dialogOpen || a.archivePwd.Open ||
		a.nativeTagPickerOpen || a.moveConflictOpen || a.transferConflictOpen ||
		a.remotePickerOpen || a.spaceResultOpen || a.quickOpen || a.previewEditAlertOpen
}

func (a *App) hasSettingsDropdownOpen() bool {
	if a.settingsLangOpen || a.syncDeviceSelectOpen || a.syncRulePicker != "" {
		return true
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
		a.macPermissionOpen || a.deviceMenuOpen ||
		a.icloudEnableOpen || a.icloudDeleteOpen || a.icloudStubGuardOpen ||
		a.moveConflictOpen || a.transferConflictOpen || a.remotePickerOpen || a.spaceResultOpen ||
		a.connectServerOpen || a.mapDriveOpen || a.openUNCOpen || a.networkAlertOpen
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

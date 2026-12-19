package mainwin

import (
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

const (
	galleryStripHeight  float32 = 112
	galleryTileSize     float32 = 96
	galleryArtworkSize  float32 = 72
	galleryTileGap      float32 = 8
	galleryStripPadX    float32 = 12
	galleryStripPadY    float32 = 8
	galleryMemoryLimit          = 64
	galleryPreviewDelay         = 55 * time.Millisecond
	galleryOverscan             = 4
)

var galleryScrollAnim = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}

type galleryDirMemory struct {
	SelectedPath string
	ScrollX      float32
}

func viewModeToConfig(mode ViewMode) string {
	switch mode {
	case ViewGrid:
		return "grid"
	case ViewTree:
		return "tree"
	case ViewGallery:
		return "gallery"
	default:
		return "list"
	}
}

func viewModeFromConfig(raw string, fallback ViewMode) ViewMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "list":
		return ViewList
	case "grid":
		return ViewGrid
	case "tree":
		return ViewTree
	case "gallery":
		return ViewGallery
	default:
		return fallback
	}
}

func nonGalleryViewModeFromConfig(raw string, fallback ViewMode) ViewMode {
	mode := viewModeFromConfig(raw, fallback)
	if mode == ViewGallery {
		return ViewList
	}
	return mode
}

func (a *App) persistViewModePreferences() {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return
	}
	a.eng.Config.PreferredViewMode = viewModeToConfig(a.preferredViewMode)
	a.eng.Config.LastNonGalleryMode = viewModeToConfig(a.lastNonGalleryViewMode)
	a.saveConfigAsync()
}

// galleryAllowedForTab reports whether t can render the two-column gallery layout.
// Virtual collections, Git Project mode, and split directory panes fall back to
// the last non-gallery view.
func (a *App) galleryAllowedForTab(t *Tab) bool {
	if t == nil {
		return false
	}
	if t.CategoryID != "" || t.recentView() || t.spaceView() || t.nativeTagView() {
		return false
	}
	if a.isGitProjectMode(t) {
		return false
	}
	if a.dirRoot != nil && a.dirRoot.leafCount() > 1 {
		return false
	}
	return true
}

func (a *App) isGalleryActive(t *Tab) bool {
	return t != nil && t.ViewMode == ViewGallery && a.galleryAllowedForTab(t)
}

func (a *App) galleryFallbackModeForTab(t *Tab) ViewMode {
	mode := a.lastNonGalleryViewMode
	if mode != ViewList && mode != ViewGrid && mode != ViewTree {
		mode = ViewList
	}
	if t != nil && t.CategoryID != "" && mode == ViewTree {
		mode = ViewList
	}
	return mode
}

// resolveViewModeForContext turns a requested mode into one that can render for t.
func (a *App) resolveViewModeForContext(t *Tab, mode ViewMode) ViewMode {
	if mode == ViewGallery && !a.galleryAllowedForTab(t) {
		return a.galleryFallbackModeForTab(t)
	}
	if t != nil && t.CategoryID != "" && mode == ViewTree {
		return ViewList
	}
	return mode
}

func (a *App) setSortForTab(t *Tab, field SortField, desc bool) {
	if t == nil || t.CategoryID != "" || t.recentView() || t.spaceView() {
		return
	}
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	t.SortField = field
	t.SortDesc = desc
	a.applyFilterAndSort(t)
	if a.isGalleryActive(t) {
		a.syncPreviewForTab(t)
	}
}

func (a *App) buildSortSubmenu(m *ui.Menu, t *Tab) {
	if m == nil || t == nil {
		return
	}
	currentField, currentDesc := a.folderSortForTab(t)
	m.Submenu(a.t("menu.sort"), func(sub *ui.Menu) {
		fields := []struct {
			field SortField
			label string
		}{
			{SortName, a.t("pane.col_name")},
			{SortSize, a.t("pane.col_size")},
			{SortModified, a.t("pane.col_modified")},
			{SortAdded, a.t("pane.col_added")},
		}
		for _, f := range fields {
			f := f
			if sub.Item(f.label).Radio(currentField == f.field).Chosen() {
				desc := currentDesc
				if f.field != currentField {
					desc = f.field == SortModified || f.field == SortSize || f.field == SortAdded
				}
				a.setSortForTab(t, f.field, desc)
			}
		}
		sub.Separator()
		if sub.Item(a.t("menu.sort_ascending")).Radio(!currentDesc).Chosen() {
			a.setSortForTab(t, currentField, false)
		}
		if sub.Item(a.t("menu.sort_descending")).Radio(currentDesc).Chosen() {
			a.setSortForTab(t, currentField, true)
		}
	})
}

func (a *App) galleryViewportWidth(t *Tab) float32 {
	if t != nil {
		if t.curMainPaneWidth > 1 {
			return t.curMainPaneWidth
		}
		if t.lastDirPaneWidth > 0 {
			return max(t.lastDirPaneWidth-t.PreviewWidth-1, 120)
		}
	}
	estimate := a.estimateDirPaneWidth(t)
	return max(estimate-t.PreviewWidth-1, 120)
}

func galleryContentWidth(n int) float32 {
	if n <= 0 {
		return 0
	}
	return 2*galleryStripPadX + float32(n)*galleryTileSize + float32(n-1)*galleryTileGap
}

func galleryItemLeft(idx int) float32 {
	if idx < 0 {
		return galleryStripPadX
	}
	return galleryStripPadX + float32(idx)*(galleryTileSize+galleryTileGap)
}

func (a *App) galleryScrollTargetForIndex(t *Tab, idx int) (float32, bool) {
	if t == nil || idx < 0 || idx >= len(t.Filtered) {
		return 0, false
	}
	vp := a.galleryViewportWidth(t)
	if vp <= 0 {
		vp = 320
	}
	left := galleryItemLeft(idx)
	right := left + galleryTileSize
	x := t.galleryScroll.X
	if left < x+galleryStripPadX {
		x = left - galleryStripPadX
	} else if right > x+vp-galleryStripPadX {
		x = right - vp + galleryStripPadX
	}
	if x < 0 {
		x = 0
	}
	maxPossible := max(float32(0), galleryContentWidth(len(t.Filtered))-vp)
	if t.galleryScroll.MaxX > 0 && t.galleryScroll.MaxX < maxPossible {
		maxPossible = t.galleryScroll.MaxX
	}
	if x > maxPossible {
		x = maxPossible
	}
	return x, true
}

func (a *App) ensureGallerySelectionVisible(t *Tab, animate bool) {
	if t == nil || t.SelectedIdx < 0 {
		return
	}
	target, ok := a.galleryScrollTargetForIndex(t, t.SelectedIdx)
	if !ok {
		return
	}
	if abs32(target-t.galleryScroll.X) < 0.5 && !t.galleryScroll.Scrolling() {
		return
	}
	if animate && a.win != nil && !t.galleryScroll.Scrolling() {
		t.galleryScroll.ScrollTo(target, 0, galleryScrollAnim)
		return
	}
	// Setting X directly cancels any in-flight glide; repeated key presses then
	// converge on the latest selection without lagging behind the animation.
	t.galleryScroll.X = target
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) rememberGalleryDirState(t *Tab) {
	if t == nil || t.CategoryID != "" || t.Dir == "" {
		return
	}
	if !a.isGalleryActive(t) {
		return
	}
	mem := galleryDirMemory{ScrollX: t.galleryScroll.X}
	if ent, ok := a.selectedEntry(t); ok {
		mem.SelectedPath = ent.Path
	}
	if t.galleryMemory == nil || len(t.galleryMemory) >= galleryMemoryLimit {
		t.galleryMemory = make(map[string]galleryDirMemory)
	}
	t.galleryMemory[galleryMemoryKey(t.HostID, t.Dir)] = mem
}

func galleryMemoryKey(hostID provider.HostID, dir string) string {
	return string(hostID) + "\x00" + cleanPathForHost(hostID, dir)
}

// demoteGalleryTabsForDirSplit exits gallery mode in every open tab when a
// directory split makes the two-column layout unavailable. The preferred view
// stays Gallery; unsplitting does not automatically re-enter it.
func (a *App) demoteGalleryTabsForDirSplit() {
	if a.dirRoot == nil || a.dirRoot.leafCount() <= 1 {
		return
	}
	for _, tab := range a.allTabs() {
		if tab == nil || tab.ViewMode != ViewGallery {
			continue
		}
		tab.galleryModeActive = false
		fallback := a.galleryFallbackModeForTab(tab)
		if fallback == ViewGallery {
			fallback = ViewList
		}
		tab.ViewMode = fallback
		a.clearGalleryPreview(tab)
	}
}

// restoreGallerySelectionAfterLoad selects the explicit target, then the last
// gallery selection remembered for this directory, and finally the first item.
func (a *App) restoreGallerySelectionAfterLoad(t *Tab, selectFile string) {
	if t == nil || !a.isGalleryActive(t) {
		return
	}
	if selectFile != "" && a.selectPathInTab(t, selectFile) {
		t.galleryFallbackValid = false
		a.ensureGallerySelectionVisible(t, false)
		return
	}
	if t.galleryFallbackValid {
		t.galleryFallbackValid = false
		t.SelectedSet = nil
		if len(t.Filtered) > 0 {
			idx := t.galleryFallbackIdx
			if idx < 0 {
				idx = 0
			}
			if idx >= len(t.Filtered) {
				idx = len(t.Filtered) - 1
			}
			t.SelectedIdx = idx
			t.AnchorIdx = idx
			a.ensureGallerySelectionVisible(t, false)
			return
		}
		t.deselectAll()
		return
	}
	mem, hasMem := t.galleryMemory[galleryMemoryKey(t.HostID, t.Dir)]
	if hasMem && mem.SelectedPath != "" {
		if a.selectPathInTab(t, mem.SelectedPath) {
			t.galleryScroll.X = mem.ScrollX
			a.ensureGallerySelectionVisible(t, false)
			return
		}
	}
	if len(t.Filtered) > 0 {
		t.SelectedSet = nil
		t.SelectedIdx = 0
		t.AnchorIdx = 0
		t.galleryScroll.X = 0
		a.ensureGallerySelectionVisible(t, false)
		return
	}
	t.deselectAll()
	t.galleryScroll.X = 0
}

func (a *App) ensureGalleryDefaultSelection(t *Tab) {
	if t == nil || !a.isGalleryActive(t) {
		return
	}
	if _, ok := a.selectedEntry(t); ok || len(t.Filtered) == 0 {
		return
	}
	t.SelectedSet = nil
	t.SelectedIdx = 0
	t.AnchorIdx = 0
}

func (a *App) moveGallerySelection(t *Tab, delta int) {
	if t == nil || !a.isGalleryActive(t) || len(t.Filtered) == 0 || delta == 0 {
		return
	}
	next := t.SelectedIdx
	if next < 0 {
		if delta > 0 {
			next = 0
		} else {
			next = len(t.Filtered) - 1
		}
	} else {
		next += delta
	}
	if next < 0 || next >= len(t.Filtered) || next == t.SelectedIdx {
		return
	}
	a.markWindowInteracted()
	t.clearPendingAutoPreview()
	t.clearSelection()
	t.SelectedIdx = next
	t.AnchorIdx = next
	a.syncPreviewForTab(t)
	if isS3Host(t.HostID) && t.s3Next != "" && !t.s3LoadingMore && next >= len(t.Filtered)-5 {
		a.loadMoreS3(t)
	}
}

func (a *App) galleryPreviewUsesDebounce() bool {
	return a.win != nil || a.galleryForceDebounce
}

func (a *App) suspendTabPreviewForGallery(t *Tab) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	if t.PreviewRoot == nil {
		return
	}
	t.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
		pt.destroyWebView()
	})
}

// clearGalleryPreview cancels any pending load, destroys the gallery WebView,
// and resets the preview tab so the next sync reloads from scratch.
func (a *App) clearGalleryPreview(t *Tab) {
	if t == nil {
		return
	}
	t.galleryPreviewDue = time.Time{}
	t.galleryPreviewHost = ""
	t.galleryPreviewPath = ""
	t.galleryPreviewLoading = false
	pt := t.GalleryPreview
	if pt == nil {
		return
	}
	pt.destroyWebView()
	pt.stopMetaTimer()
	pt.stopWVTimers()
	pt.LoadGen++
	pt.HostID = ""
	pt.Path = ""
	pt.Plan = preview.Plan{}
	pt.InspectInfo = FileInspectInfo{}
	pt.DirSummary = ""
	pt.NativeTextBody = ""
	pt.MetaLoading = false
	pt.MetaSkeleton = false
	pt.DirAccess = nil
	pt.ToolbarInputs = nil
}

func (a *App) syncGalleryPreviewForTab(t *Tab) {
	if t == nil || !a.isGalleryActive(t) {
		a.clearGalleryPreview(t)
		return
	}
	ent, ok := a.selectedEntry(t)
	if !ok {
		a.clearGalleryPreview(t)
		return
	}
	cleanPath := cleanPathForHost(ent.HostID, ent.Path)
	if t.galleryPreviewLoading &&
		t.galleryPreviewHost == ent.HostID &&
		samePathForHost(ent.HostID, t.galleryPreviewPath, cleanPath) {
		a.ensureGallerySelectionVisible(t, a.win != nil)
		return
	}
	pt := t.GalleryPreview
	if pt != nil && !t.galleryPreviewLoading && t.galleryPreviewDue.IsZero() &&
		pt.Path != "" && pt.HostID == ent.HostID &&
		samePathForHost(ent.HostID, pt.Path, cleanPath) {
		a.ensureGallerySelectionVisible(t, a.win != nil)
		return
	}
	a.prepareGalleryPreview(t, ent, a.galleryPreviewUsesDebounce())
	a.ensureGallerySelectionVisible(t, a.win != nil)
}

// prepareGalleryPreview swaps in lightweight metadata immediately and either
// schedules the full preview load after the coalescing window or loads it now.
func (a *App) prepareGalleryPreview(t *Tab, ent provider.Entry, deferLoad bool) {
	if t == nil || ent.Path == "" {
		return
	}
	if t.GalleryPreview == nil {
		t.GalleryPreview = a.newPreviewTab(false)
	}
	pt := t.GalleryPreview
	pt.destroyWebView()
	pt.stopMetaTimer()
	pt.stopWVTimers()
	pt.LoadGen++
	pt.ToolbarInputs = nil
	pt.HostID = ent.HostID
	pt.Path = cleanPathForHost(ent.HostID, ent.Path)
	pt.ReadOnly = false
	pt.DisplayTitle = ""
	pt.DisplayTooltip = ""
	pt.ArchiveSourcePath = ""
	pt.ArchiveInnerPath = ""
	pt.EditMode = false
	pt.ShowInspector = false
	pt.DirSummary = ""
	pt.DirAccess = nil
	pt.NativeTextBody = ""
	pt.MetaLoading = false
	pt.MetaSkeleton = false
	pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
	pt.InspectInfo = FileInspectInfo{
		Path:      ent.Path,
		ParentDir: dirPathForHost(ent.HostID, ent.Path),
		Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
	}
	t.galleryPreviewHost = ent.HostID
	t.galleryPreviewPath = pt.Path
	t.galleryPreviewLoading = true
	if deferLoad {
		t.galleryPreviewDue = time.Now().Add(galleryPreviewDelay)
		return
	}
	t.galleryPreviewDue = time.Time{}
	t.galleryPreviewLoading = false
	a.loadPreviewTabEntry(t, pt, ent)
}

// flushGalleryPreview completes the deferred full load once its coalescing
// window elapses for the currently active selection.
func (a *App) flushGalleryPreview(t *Tab) {
	if t == nil || t.galleryPreviewDue.IsZero() {
		return
	}
	if time.Now().Before(t.galleryPreviewDue) {
		return
	}
	t.galleryPreviewDue = time.Time{}
	if !a.isGalleryActive(t) {
		t.galleryPreviewLoading = false
		return
	}
	ent, ok := a.selectedEntry(t)
	if !ok || ent.HostID != t.galleryPreviewHost || !samePathForHost(ent.HostID, ent.Path, t.galleryPreviewPath) {
		t.galleryPreviewLoading = false
		return
	}
	t.galleryPreviewLoading = false
	pt := t.GalleryPreview
	if pt == nil {
		return
	}
	a.loadPreviewTabEntry(t, pt, ent)
}

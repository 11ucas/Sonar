package mainwin

import (
	"fmt"
	"math"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

// PreviewWidthTier categorizes preview content into adaptive width buckets.
type PreviewWidthTier uint8

const (
	// PreviewTierNarrow fits metadata-only views, directory summaries, placeholders, and empty/error cards.
	PreviewTierNarrow PreviewWidthTier = iota
	// PreviewTierStandard fits images, audio/video media, archives, and unknown third-party plugins.
	PreviewTierStandard
	// PreviewTierWide fits code, JSON, plain text, CLI output, Markdown, PDF, and tabular/Excel files.
	PreviewTierWide
)

type previewWidthSpec struct {
	ratio float32
	min   float32
	max   float32
}

func previewWidthSpecForTier(tier PreviewWidthTier) previewWidthSpec {
	switch tier {
	case PreviewTierWide:
		return previewWidthSpec{ratio: 0.52, min: 460, max: 820}
	case PreviewTierStandard:
		return previewWidthSpec{ratio: 0.40, min: 340, max: 560}
	default:
		return previewWidthSpec{ratio: 0.28, min: 260, max: 360}
	}
}

func previewSplitBoundsForLeafCount(dirLeafCount int) (sideMin, mainMin float32) {
	if dirLeafCount > 1 {
		return 180, 180
	}
	return 240, 280
}

func (a *App) previewSplitBounds() (sideMin, mainMin float32) {
	leafCount := 1
	if a.dirRoot != nil {
		leafCount = a.dirRoot.leafCount()
	}
	return previewSplitBoundsForLeafCount(leafCount)
}

func (a *App) dirLeafCount() int {
	if a.dirRoot != nil {
		if n := a.dirRoot.leafCount(); n > 0 {
			return n
		}
	}
	return 1
}

func (a *App) previewSplitBoundsForActiveTab(t *Tab) (sideMin, mainMin float32) {
	return a.previewSplitBoundsForTab(t, a.dirLeafCount())
}

func (a *App) estimateDirPaneWidth(t *Tab) float32 {
	if t != nil && t.lastDirPaneWidth > 0 {
		return t.lastDirPaneWidth
	}
	const splitGap float32 = 1
	w := a.lastWindowWidth
	if w <= 0 {
		w = 1280
	}
	workspace := w
	if a.showSidebar {
		side := a.sidebarWidth
		if side <= 0 {
			side = 224
		}
		side = fitCollapsibleSplitSize(side, w, splitGap, 180, 320, 0)
		workspace -= side + splitGap
	}
	if a.activeDevModeTab() != nil {
		workspace -= devSidebarWidth
	}
	if workspace < 0 {
		workspace = 0
	}
	if a.dirRoot != nil && a.dirRoot.leafCount() > 1 && a.dirRoot.hasAxis(SplitHorizontal) {
		workspace /= float32(a.dirRoot.leafCount())
	}
	return workspace
}

func (a *App) previewTabWidthTier(dirTab *Tab, pt *PreviewTab) PreviewWidthTier {
	if pt == nil || pt.Path == "" {
		return PreviewTierNarrow
	}
	if pt.IsChanges || pt.command != nil {
		return PreviewTierWide
	}
	followsDirectory := dirTab != nil && !pt.Pinned
	if followsDirectory && (dirTab.ErrMsg != "" || dirTab.DirAccess != nil) {
		return PreviewTierNarrow
	}
	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		return PreviewTierNarrow
	}
	if pt.Plan.Kind == preview.KindIncompatible {
		return PreviewTierNarrow
	}
	if pt.Plan.Entry.IsDir || a.previewTabIsMetadataOnly(pt) {
		return PreviewTierNarrow
	}
	if pt.ShowInspector {
		return PreviewTierNarrow
	}
	if pt.NativeTextBody != "" || pt.Plan.Kind == preview.KindCLI || pt.Plan.Kind == preview.KindNativeCode || pt.Plan.Kind == preview.KindNativeMarkdown || pt.Plan.Kind == preview.KindNativeTable || pt.Plan.Kind == preview.KindNativeExcel || pt.Plan.Kind == preview.KindNativeWord {
		return PreviewTierWide
	}
	if pt.Plan.Kind == preview.KindNativeImage || pt.Plan.Kind == preview.KindNativeVideo || pt.Plan.Kind == preview.KindNativeAudio {
		return PreviewTierStandard
	}
	if pt.Plan.Kind == preview.KindNativePDF {
		return PreviewTierWide
	}
	if pt.Plan.Kind == preview.KindWebView {
		switch pt.Plan.PluginID {
		case "sonar.code", "sonar.json", "sonar.markdown", "sonar.pdf", "sonar.table", "sonar.excel", "sonar.word":
			return PreviewTierWide
		case "sonar.archive":
			return PreviewTierStandard
		default:
			return PreviewTierStandard
		}
	}
	return PreviewTierNarrow
}

func (a *App) tabAdaptivePreviewTier(t *Tab) (tier PreviewWidthTier, hasHorizSplit bool, hold bool) {
	if t == nil || t.PreviewRoot == nil {
		return PreviewTierNarrow, false, false
	}
	if a.isGalleryActive(t) {
		// The gallery metadata column behaves like a standard-width preview pane
		// (~400px at typical window widths) and keeps its manual resize setting.
		return PreviewTierStandard, false, false
	}
	hasHorizSplit = t.PreviewRoot.hasAxis(SplitHorizontal)

	// Avoid flickering to Narrow while a newly entered directory is transiently loading.
	pane := a.activePreviewPaneFor(t)
	var act *PreviewTab
	if pane != nil {
		act = pane.activeTab()
	}
	followsDirectory := act == nil || act.Path == "" || !act.Pinned
	if followsDirectory && (t.browsingSkeletonVisible() || (t.browsingResultsPending() && len(t.Filtered) == 0)) && t.previewAdaptiveKey != "" {
		return t.previewAdaptiveTier, hasHorizSplit, true
	}

	tier = PreviewTierNarrow
	t.PreviewRoot.walkPanes(func(pp *PreviewPane) {
		if ptTier := a.previewTabWidthTier(t, pp.activeTab()); ptTier > tier {
			tier = ptTier
		}
	})
	return tier, hasHorizSplit, false
}

func (a *App) computeAdaptivePreviewWidth(t *Tab, total, sideMin, mainMin float32) (key string, tier PreviewWidthTier, width float32) {
	tier, hasHorizSplit, _ := a.tabAdaptivePreviewTier(t)
	spec := previewWidthSpecForTier(tier)

	target := float32(math.Round(float64(total * spec.ratio)))
	if target < spec.min {
		target = spec.min
	}
	if target > spec.max {
		target = spec.max
	}
	if a.isGitProjectMode(t) {
		// Dev Mode: the directory pane defaults to its minimum width so the
		// preview fills the remaining workspace left of the Dev sidebar.
		width = fitCollapsibleSplitSize(total-mainMin, total, 0, sideMin, 0, mainMin)
		key = fmt.Sprintf("%d:dev:%t", tier, hasHorizSplit)
		return key, tier, width
	}
	if hasHorizSplit {
		horizFloor := float32(math.Round(float64(total) * 0.58))
		if horizFloor < 640 {
			horizFloor = 640
		}
		if horizFloor > target {
			target = horizFloor
		}
	}
	width = fitCollapsibleSplitSize(target, total, 0, sideMin, 0, mainMin)
	key = fmt.Sprintf("%d:%t", tier, hasHorizSplit)
	return key, tier, width
}

// syncTabAdaptivePreviewWidth updates t.PreviewWidth to match the current preview
// content tier and available directory pane width unless manually overridden.
func (a *App) syncTabAdaptivePreviewWidth(t *Tab, total float32) {
	if t == nil {
		return
	}
	if total > 0 {
		t.lastDirPaneWidth = total
	} else {
		total = a.estimateDirPaneWidth(t)
	}
	if t.PreviewWidthManual {
		return
	}
	sideMin, mainMin := a.previewSplitBoundsForActiveTab(t)
	key, tier, targetW := a.computeAdaptivePreviewWidth(t, total, sideMin, mainMin)
	if t.previewSettledOpen && t.previewAdaptiveKey != "" && key != t.previewAdaptiveKey {
		t.previewWidthAnimating = true
	}
	t.PreviewWidth = targetW
	t.previewAdaptiveKey = key
	t.previewAdaptiveTier = tier
}

// syncTabPreviewSplitFrame is called each frame by viewCollapsibleSplit before
// layout so adaptive preview widths track both content changes and container resizes.
func (a *App) syncTabPreviewSplitFrame(t *Tab, total float32, settledOpen bool) bool {
	if t == nil {
		return false
	}
	t.previewSettledOpen = settledOpen
	if !settledOpen {
		t.previewWidthAnimating = false
	}
	a.syncTabAdaptivePreviewWidth(t, total)
	if t.PreviewWidthManual || !settledOpen {
		return false
	}
	return t.previewWidthAnimating
}

// resetTabPreviewWidthAdaptive clears manual width override on double-click and
// returns the adaptive target width with transition animation enabled.
func (a *App) resetTabPreviewWidthAdaptive(t *Tab, total float32) float32 {
	if t == nil {
		return defaultPreviewWidth
	}
	t.PreviewWidthManual = false
	if total > 0 {
		t.lastDirPaneWidth = total
	} else {
		total = a.estimateDirPaneWidth(t)
	}
	sideMin, mainMin := a.previewSplitBoundsForActiveTab(t)
	key, tier, targetW := a.computeAdaptivePreviewWidth(t, total, sideMin, mainMin)
	t.previewAdaptiveKey = key
	t.previewAdaptiveTier = tier
	t.previewWidthAnimating = t.previewSettledOpen
	t.PreviewWidth = targetW
	return targetW
}

// setTabPreviewWidthManual locks t to an explicit preview width until reset.
func (a *App) setTabPreviewWidthManual(t *Tab, width float32) {
	if t == nil {
		return
	}
	t.PreviewWidthManual = true
	t.previewWidthAnimating = false
	t.PreviewWidth = width
}

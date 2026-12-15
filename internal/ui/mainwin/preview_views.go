package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	previewCardInset  float32 = 10
	previewCardRadius float32 = 14

	// Floating bottom action group for readonly data-display previews.
	// The group sits 20px above the content bottom; content keeps at
	// least this much empty room at its end so the group never covers
	// the last lines. Plugin pages mirror the same clearance in CSS.
	previewFABBottom          float32 = 20
	previewFABHeight          float32 = 34
	previewFABBottomClearance float32 = previewFABBottom + previewFABHeight + 16
)

// previewFABSurfaceFill is the fixed translucent fill for floating
// preview groups. A real Liquid Glass material samples whatever is
// painted under it, so the same pill renders pale over native content
// and dark grey over a WebView page. Painting the pill with an opaque
// translucent color keeps its appearance stable across surfaces.
func previewFABSurfaceFill(p theme.Palette) ui.Color {
	if p.Dark {
		return ui.RGBA(36, 38, 43, 0.86)
	}
	return ui.RGBA(246, 247, 250, 0.88)
}

// previewFABUsesNativeGlass reports whether pt's floating pill floats over
// MyGo-painted native content (image preview or inspector) rather than a live
// OS WebView child surface. Over native content, MyGo's GPU Liquid Glass shader
// directly refracts and blurs the content underneath; over a WebView, the pill
// keeps the stable translucent fill plus a specular glass rim.
func (a *App) previewFABUsesNativeGlass(pt *PreviewTab) bool {
	if pt == nil {
		return false
	}
	if pt.ShowInspector || pt.FABMetaInfo {
		return true
	}
	if pt.isMediaImage() && !pt.ImageZoomWebView {
		return true
	}
	return !pt.needsWebView() || (a.win == nil && a.testPreviewWebView == nil)
}

// previewTabUsesLiveWebView reports whether pt currently mounts a live OS
// WebView surface inside dirTab's preview pane.
func (a *App) previewTabUsesLiveWebView(dirTab *Tab, pt *PreviewTab) bool {
	if a == nil || dirTab == nil || pt == nil {
		return false
	}
	if a.win == nil && a.testPreviewWebView == nil {
		return false
	}
	followsDirectory := pt.Path == "" || !pt.Pinned
	if followsDirectory && dirTab.browsingSkeletonVisible() {
		return false
	}
	if followsDirectory && dirTab.browsingResultsPending() && len(dirTab.Filtered) == 0 {
		return false
	}
	if pt.Path == "" || followsDirectory && (dirTab.ErrMsg != "" || dirTab.DirAccess != nil) {
		return false
	}
	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		return false
	}
	if pt.Plan.Kind == preview.KindIncompatible || !pt.needsWebView() {
		return false
	}
	if a.testPreviewWebView != nil {
		return true
	}
	return pt.WV == nil || !pt.WV.IsDestroyed()
}

// hasVisiblePreviewWebView reports whether any visible directory pane is
// currently showing a live WebView preview pane.
func (a *App) hasVisiblePreviewWebView() bool {
	if a == nil || (a.win == nil && a.testPreviewWebView == nil) || a.dirRoot == nil {
		return false
	}
	found := false
	a.dirRoot.walkPanes(func(pane *DirPane) {
		if found || pane == nil {
			return
		}
		t := pane.activeTab()
		if t == nil || !t.ShowPreview || t.PreviewRoot == nil {
			return
		}
		t.PreviewRoot.walkPanes(func(pp *PreviewPane) {
			if found || pp == nil {
				return
			}
			if a.previewTabUsesLiveWebView(t, pp.activeTab()) {
				found = true
			}
		})
	})
	return found
}

// previewFABGlassMaterial returns the interactive Liquid Glass material used
// when a floating preview pill sits over native-painted content.
func previewFABGlassMaterial(p theme.Palette) glass.Glass {
	tint := ui.RGBA(246, 247, 250, 0.52)
	if p.Dark {
		tint = ui.RGBA(36, 38, 43, 0.54)
	}
	return glass.Glass{
		Style:       glass.Regular,
		Tint:        tint,
		Interactive: true,
	}
}

// stylePreviewFABGroup paints a floating preview pill. Over native content it
// uses real interactive Liquid Glass refraction; over WebViews it keeps the
// stable translucent surface with a subtle glass specular rim.
func (a *App) stylePreviewFABGroup(c *ui.Context, grp ui.Element, nativeGlass bool) {
	p := a.palette
	prefs := c.Preferences()
	border := popupGlassBorder(p)
	if prefs.HighContrast {
		border = p.BorderStrong
	}
	shadow := topbarControlStyleFor(p, prefs, topbarControlDefault).surface.shadow
	if prefs.ReduceTransparency {
		grp.Background(p.BgElevated).
			Border(1, border).
			Shadow(0, 6, 18, 0, shadow)
		return
	}
	if nativeGlass {
		grp.Material(previewFABGlassMaterial(p)).
			Border(1, border).
			Shadow(0, 6, 18, 0, shadow)
		return
	}
	grp.Background(previewFABSurfaceFill(p)).
		Border(1, border).
		Shadow(0, 6, 18, 0, shadow).
		DrawOver(func(painter *ui.Painter, r ui.Rect) {
			paintGlassSpecularRim(painter, r, r.H/2, p.Dark, 0.85)
		})
}

func (a *App) viewPreviewArea(c *ui.Context, dirTab *Tab) {
	if dirTab == nil {
		return
	}
	a.ensureTabPreviewTree(dirTab)
	p := a.palette
	prefs := c.Preferences()

	outer := ui.Column(c.Key(fmt.Sprintf("preview-area:%d", dirTab.ID))).Fill().
		Padding(dirPaneTabsHeaderHeight+previewCardInset, previewCardInset, previewCardInset, previewCardInset).Background(p.BgCanvas)
	outer.Children(func() {
		border := p.BorderDefault
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		card := ui.Column(c.Key(fmt.Sprintf("preview-card:%d", dirTab.ID))).Fill().
			Radius(previewCardRadius).Clip().
			Material(previewCardMaterial(p)).Border(1, border)
		card.Children(func() {
			a.viewPreviewNode(c, dirTab, dirTab.PreviewRoot)
		})
	})
}

func (a *App) viewPreviewNode(c *ui.Context, dirTab *Tab, node *PreviewSplitNode) {
	if node == nil {
		return
	}
	if node.isLeaf() {
		a.viewPreviewPaneLeaf(c, dirTab, node.Pane)
		return
	}

	if node.Ratio <= 0 || node.Ratio >= 100 {
		node.Ratio = 50
	}

	if node.Axis == SplitHorizontal {
		ui.SplitPercent(c.Key(node.ID), &node.Ratio,
			func() { a.viewPreviewNode(c, dirTab, node.First) },
			func() { a.viewPreviewNode(c, dirTab, node.Second) },
		).Fill().SplitLimits(ui.SplitLimits{FirstMin: 180, SecondMin: 180}).SplitReset(50)
		return
	}

	ui.SplitVerticalPercent(c.Key(node.ID), &node.Ratio,
		func() { a.viewPreviewNode(c, dirTab, node.First) },
		func() { a.viewPreviewNode(c, dirTab, node.Second) },
	).Fill().SplitLimits(ui.SplitLimits{FirstMin: 140, SecondMin: 140}).SplitReset(50)
}

func (a *App) viewPreviewPaneLeaf(c *ui.Context, dirTab *Tab, pane *PreviewPane) {
	if pane == nil || dirTab == nil {
		return
	}
	p := a.palette
	leafCount := dirTab.PreviewRoot.leafCount()
	isFocused := pane.ID == dirTab.ActivePreviewPaneID
	act := pane.activeTab()

	col := ui.Column(c.Key(pane.ID)).Fill().Focusable().Bind(&pane.focusRegion)
	col.Children(func() {
		// Subtle focus accent bar at the top of multi-split focused pane
		if leafCount > 1 {
			barCol := ui.Color{}
			if isFocused {
				barCol = p.AccentInfo
			}
			ui.Box(c).FillWidth().Height(2).Background(barCol)
		}

		// 1. Uniform Per-Pane Preview Tab Bar (34px total height across all split panes)
		a.viewPreviewTabBar(c, dirTab, pane, isFocused, leafCount)

		// 2. Unified native toolbar: one compact row, with low-frequency actions on demand.
		// Readonly data-display plugins have no top toolbar; their actions
		// live in the floating bottom group rendered over the content.
		if act != nil && act.Plan.Entry.Path != "" {
			if !a.previewUsesFloatingActions(act) {
				a.viewPreviewUnifiedToolbar(c, dirTab, pane, act)
			}
		}

		// 3. Preview Content Area with 4-edge (25%) split & center (50%) new-tab Drop Zones
		a.viewPreviewContentWithDropZones(c, dirTab, pane, act)
	})
	if col.Clicked() {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
	}
}

func previewCardMaterial(p theme.Palette) glass.Glass {
	tint := ui.RGBA(255, 255, 255, 120.0/255.0)
	if p.Dark {
		tint = ui.RGBA(20, 21, 24, 120.0/255.0)
	}
	return glass.Glass{Tint: tint, Clarity: 0.2}
}

func previewChromeBackground(c *ui.Context, p theme.Palette) ui.Color {
	if c.Preferences().ReduceTransparency {
		return p.BgSidebar
	}
	return p.BgSidebar.Alpha(0.55)
}

func (a *App) viewPreviewTabBar(c *ui.Context, dirTab *Tab, pane *PreviewPane, isFocused bool, leafCount int) {
	p := a.palette
	barH := float32(34)
	if leafCount > 1 {
		barH = 32 // account for 2px top focus accent bar
	}

	bar := ui.Row(c).FillWidth().Height(barH).Padding(0, 8, 0, 8).
		AlignItems(ui.Center).Gap(4).
		Background(previewChromeBackground(c, p)).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)

	_, fileOverBar := ui.DragOver[DragPayload](bar)
	_, tabOverBar := ui.DragOver[PreviewTabDragPayload](bar)
	if fileOverBar || tabOverBar {
		bar.Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](bar); ok {
		a.handleDropFilesToPreview(payload, pane.ID, DropZoneCenter, -1)
	}
	if payload, ok := ui.Drop[PreviewTabDragPayload](bar); ok {
		a.handleDropPreviewTab(payload, pane.ID, DropZoneCenter, -1)
	}

	bar.Children(func() {
		if len(pane.Tabs) == 0 {
			ui.Row(c).Grow(1).MinWidth(0).FillHeight().PaddingX(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("preview.title")).FontSize(12).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			})
		} else {
			ui.ScrollHorizontal(c).Grow(1).MinWidth(0).FillHeight().Scrollbars(false).AlignItems(ui.Center).Gap(3).Children(func() {
				for i, tab := range pane.Tabs {
					idx := i
					pt := tab
					isAct := idx == pane.ActiveIdx
					a.viewPreviewTabPill(c, dirTab, pane, pt, idx, isAct, isFocused, leafCount)
				}
			})
		}

	})
}

func (a *App) viewPreviewTabPill(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, idx int, isAct bool, isPaneFocused bool, leafCount int) {
	p := a.palette
	fg := p.TextSecondary
	bg := ui.Color{}
	borderCol := ui.Color{}
	if isAct {
		fg = p.TextPrimary
		bg = p.BgCanvas
		borderCol = p.BorderSubtle
		if isPaneFocused && leafCount > 1 {
			borderCol = p.BorderDefault
		}
	}

	pill := ui.Row(c.Key(pt.ID)).Height(24).MaxWidth(176).Padding(0, 5, 0, 8).Gap(5).
		AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
		Background(bg).Border(1, borderCol).
		Drag(PreviewTabDragPayload{PaneID: pane.ID, TabID: pt.ID})
	a.glassTooltip(c, pill, pt.Path)

	// Drop on an existing tab pill: reorder in same pane or insert before this tab
	_, fileOverPill := ui.DragOver[DragPayload](pill)
	dragTabOver, tabOverPill := ui.DragOver[PreviewTabDragPayload](pill)
	if fileOverPill || (tabOverPill && !(dragTabOver.PaneID == pane.ID && dragTabOver.TabID == pt.ID)) {
		pill.BorderWidth(0, 0, 0, 2).BorderColor(p.AccentInfo).Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](pill); ok {
		a.handleDropFilesToPreview(payload, pane.ID, DropZoneCenter, idx)
	}
	if payload, ok := ui.Drop[PreviewTabDragPayload](pill); ok {
		a.handleDropPreviewTab(payload, pane.ID, DropZoneCenter, idx)
	}

	pillHovered := pill.Hovered()

	pill.Children(func() {
		a.viewFileIcon(c, pt.Plan.Entry, 12, 64)
		lbl := ui.Text(c, a.previewTabTitle(pt)).FontSize(12).TextColor(fg).SingleLine().TruncateMiddle().Grow(1)
		if !pt.Pinned {
			lbl.Italic()
		}
		if isAct {
			lbl.FontWeight(500)
		}

		// Per-tab Close button
		closeCol := p.TextMuted
		if !isAct && !pillHovered {
			closeCol = p.TextMuted.Alpha(0.45)
		}
		closeBtn := ui.Box(c).Padding(2).Radius(4).Cursor(ui.CursorPointer)
		a.glassTooltip(c, closeBtn, a.t("preview.close_tab"))
		if closeBtn.Hovered() {
			closeBtn.Background(p.BgHover)
			closeCol = p.TextPrimary
		}
		closeBtn.Children(func() {
			ui.Icon(c, theme.IconClose).Size(10, 10).TextColor(closeCol)
		})
		if closeBtn.Clicked() {
			a.closePreviewTab(pane.ID, pt.ID)
		}
	})

	pill.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
		a.buildPreviewTabContextMenu(m, dirTab, pane, pt, idx)
	}, a.contextMenuOptions())

	if pill.DoubleClicked() {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
		pane.ActiveIdx = idx
		if !pt.Pinned {
			a.pinPreviewTab(pane.ID, pt.ID, true)
		}
	} else if pill.Clicked() {
		a.markWindowInteracted()
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
		if pane.ActiveIdx != idx {
			if prev := pane.activeTab(); prev != nil {
				a.closePreviewToolbarSearch(prev)
			}
		}
		pane.ActiveIdx = idx
		if pt.needsWebView() && a.win != nil {
			a.ensureTabWebView(pt)
		}
	}
}

func (a *App) buildPreviewTabContextMenu(m *ui.Menu, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, idx int) {
	if pt.Pinned {
		if m.Item(a.t("preview.menu_unpin")).Chosen() {
			a.pinPreviewTab(pane.ID, pt.ID, false)
		}
	} else {
		if m.Item(a.t("preview.menu_pin")).Chosen() {
			a.pinPreviewTab(pane.ID, pt.ID, true)
		}
	}
	m.Separator()
	canSplit := dirTab.PreviewRoot.leafCount() < maxPreviewPanes
	if a.menuShortcut(m.Item(a.t("preview.menu_split_right")), shortcut.ActionSplitPreviewRight).Disabled(!canSplit).Chosen() {
		a.splitPreviewTab(pane.ID, pt.ID, SplitHorizontal)
	}
	if a.menuShortcut(m.Item(a.t("preview.menu_split_down")), shortcut.ActionSplitPreviewDown).Disabled(!canSplit).Chosen() {
		a.splitPreviewTab(pane.ID, pt.ID, SplitVertical)
	}
	m.Separator()
	if a.menuShortcut(m.Item(a.t("preview.menu_close")), shortcut.ActionClosePreviewTab).Chosen() {
		a.closePreviewTab(pane.ID, pt.ID)
	}
	if m.Item(a.t("preview.menu_close_others")).Disabled(len(pane.Tabs) <= 1).Chosen() {
		a.closeOtherPreviewTabs(pane.ID, pt.ID)
	}
	if m.Item(a.t("preview.menu_close_right")).Disabled(idx >= len(pane.Tabs)-1).Chosen() {
		a.closePreviewTabsToRight(pane.ID, pt.ID)
	}
	if m.Item(a.t("preview.menu_close_all")).Chosen() {
		a.closeAllPreviewTabsInPane(pane.ID)
	}
}

func (a *App) viewPreviewContentWithDropZones(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	content := ui.Box(c).Grow(1).FillWidth().Clip()
	root := dirTab.PreviewRoot

	// Accept both file-list drags (DragPayload) and preview-tab drags (PreviewTabDragPayload).
	_, hasFileOver := ui.DragOver[DragPayload](content)
	dragTab, hasTabOver := ui.DragOver[PreviewTabDragPayload](content)
	fileDrop, hasFileDrop := ui.Drop[DragPayload](content)
	tabDrop, hasTabDrop := ui.Drop[PreviewTabDragPayload](content)

	allowSplit := len(pane.Tabs) > 0 && root.leafCount() < maxPreviewPanes
	if hasTabOver {
		if dragTab.PaneID == pane.ID && len(pane.Tabs) <= 1 {
			allowSplit = false
		} else if len(pane.Tabs) > 0 && dragTab.PaneID != pane.ID {
			if src := root.findPane(dragTab.PaneID); src != nil && len(src.Tabs) == 1 {
				allowSplit = true
			}
		}
	}

	px, py, ptrOver := content.PointerPosition()
	bounds := content.Bounds()

	activeZone := DropZoneNone
	if hasFileOver || hasTabOver {
		if hasTabOver && dragTab.PaneID == pane.ID && len(pane.Tabs) <= 1 {
			activeZone = DropZoneNone
		} else if ptrOver && bounds.W > 0 && bounds.H > 0 {
			activeZone = computePreviewDropZone(px, py, bounds.W, bounds.H, allowSplit)
		} else {
			activeZone = DropZoneCenter
		}
		a.lastDropPaneID = pane.ID
		a.lastDropZone = activeZone
	}

	if hasFileDrop {
		zone := DropZoneCenter
		if bounds.W > 0 && bounds.H > 0 && ptrOver {
			zone = computePreviewDropZone(px, py, bounds.W, bounds.H, len(pane.Tabs) > 0 && root.leafCount() < maxPreviewPanes)
		} else if a.lastDropPaneID == pane.ID && a.lastDropZone != DropZoneNone {
			zone = a.lastDropZone
		}
		a.lastDropPaneID = 0
		a.lastDropZone = DropZoneNone
		a.handleDropFilesToPreview(fileDrop, pane.ID, zone, -1)
	}
	if hasTabDrop {
		canSplitDrop := len(pane.Tabs) > 0 && root.leafCount() < maxPreviewPanes
		if tabDrop.PaneID == pane.ID && len(pane.Tabs) <= 1 {
			canSplitDrop = false
		} else if len(pane.Tabs) > 0 && tabDrop.PaneID != pane.ID {
			if src := root.findPane(tabDrop.PaneID); src != nil && len(src.Tabs) == 1 {
				canSplitDrop = true
			}
		}
		zone := DropZoneCenter
		if bounds.W > 0 && bounds.H > 0 && ptrOver {
			zone = computePreviewDropZone(px, py, bounds.W, bounds.H, canSplitDrop)
		} else if a.lastDropPaneID == pane.ID && a.lastDropZone != DropZoneNone {
			zone = a.lastDropZone
		}
		a.lastDropPaneID = 0
		a.lastDropZone = DropZoneNone
		a.handleDropPreviewTab(tabDrop, pane.ID, zone, -1)
	}

	content.Children(func() {
		followsDirectory := dirTab != nil && (pt == nil || pt.Path == "" || !pt.Pinned)
		if followsDirectory && dirTab.browsingSkeletonVisible() {
			a.viewPreviewStartupSkeleton(c)
		} else if followsDirectory && dirTab.browsingResultsPending() && len(dirTab.Filtered) == 0 {
			// Keep the pane blank until there is a result or a skeleton to show.
		} else if pt == nil || pt.Path == "" || followsDirectory && (dirTab.ErrMsg != "" || dirTab.DirAccess != nil) {
			a.viewPreviewEmptyPlaceholder(c)
		} else {
			if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
				a.viewICloudPlaceholderPreview(c, dirTab, pt)
			} else if pt.Plan.Kind == preview.KindIncompatible {
				a.viewPreviewIncompatiblePlugin(c, pt)
			} else if pt.isRasterImage() && pt.isMediaImage() && pt.FABMetaInfo {
				a.viewNativeImageInspector(c, dirTab, pt)
			} else if pt.isRasterImage() && pt.isMediaImage() && (!pt.ImageZoomWebView || a.win == nil) {
				// Media images preview natively by default; the media
				// WebView (zoom/rotate) is entered when ImageZoomWebView
				// is flipped by the top icon group or a pinch gesture.
				a.viewNativeImagePreview(c, pt)
			} else if pt.isRasterImage() && (!pt.ImageZoomWebView || a.win == nil) {
				a.viewNativeImagePreview(c, pt)
			} else if pt.ShowInspector && !pt.Plan.Entry.IsDir {
				a.viewNativeFileInspector(c, pt)
			} else if pt.needsWebView() && (a.win != nil || a.testPreviewWebView != nil) {
				var wv ui.NativeWebView
				if a.win != nil {
					a.ensureTabWebView(pt)
					if pt.WV != nil && !pt.WV.IsDestroyed() {
						wv = pt.WV
					}
				} else {
					wv = a.testPreviewWebView
				}
				if wv != nil {
					ui.WebView(c, wv).Fill()
					if pt.WVSkeleton {
						a.viewPreviewWebViewSkeleton(c, pt.Plan.PluginID)
					}
				} else {
					a.viewNativePreviewFallback(c, dirTab, pt)
				}
			} else if pt.needsWebView() && pt.WVSkeleton {
				a.viewPreviewWebViewSkeleton(c, pt.Plan.PluginID)
			} else {
				a.viewNativePreviewFallback(c, dirTab, pt)
			}
		}

		// Paint translucent directional split / new-tab overlay ABOVE WebView and native preview content
		if activeZone != DropZoneNone {
			a.viewPreviewDropOverlay(c, activeZone, hasTabOver)
		}
		if pt != nil && a.previewUsesFloatingActions(pt) && a.previewFloatingActionsVisible(dirTab, pt) {
			a.viewPreviewFloatingActions(c, dirTab, pane, pt)
		}
		if pt != nil && a.previewUsesTopImageControls(pt) && a.previewFloatingActionsVisible(dirTab, pt) {
			a.viewPreviewImageTopControls(c, dirTab, pane, pt)
		}
	})
}

// previewUsesFloatingActions reports whether pt's plugin uses the
// floating bottom action group instead of the top preview toolbar.
func (a *App) previewUsesFloatingActions(pt *PreviewTab) bool {
	if pt == nil || pt.Plan.Entry.Path == "" || pt.Plan.Entry.IsDir {
		return false
	}
	if pt.Plan.Kind != preview.KindWebView && pt.Plan.Kind != preview.KindCLI {
		return false
	}
	if preview.IsReadonlyDataPlugin(pt.Plan.PluginID) {
		return true
	}
	return pt.isArchive() || pt.isMediaImage()
}

// previewUsesTopImageControls reports whether pt shows the floating
// top-center icon group (zoom out / zoom in / rotate / view). It only
// applies in preview mode, never over the meta-info inspector.
func (a *App) previewUsesTopImageControls(pt *PreviewTab) bool {
	return pt != nil && pt.isMediaImage() && !pt.ShowInspector
}

// previewFloatingActionsVisible mirrors the content switch in
// viewPreviewContentWithDropZones: the group floats over real preview
// content and over the inspector (so Preview can switch back), but not
// over placeholders, skeletons, or incompatible-plugin cards.
func (a *App) previewFloatingActionsVisible(dirTab *Tab, pt *PreviewTab) bool {
	if pt == nil || pt.Path == "" {
		return false
	}
	if dirTab != nil && !pt.Pinned && (dirTab.browsingSkeletonVisible() || dirTab.browsingResultsPending() && len(dirTab.Filtered) == 0) {
		return false
	}
	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		return false
	}
	if pt.Plan.Kind == preview.KindIncompatible {
		return false
	}
	if pt.isMediaImage() {
		// Native image preview is real content; the group floats over
		// it. Raster images outside sonar.media keep the old behavior
		// handled by the branches below.
		return true
	}
	if pt.isRasterImage() && !pt.ImageZoomWebView {
		return false
	}
	return pt.needsWebView() || pt.ShowInspector
}

func (a *App) viewPreviewFloatingActions(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	isPreview := !pt.ShowInspector && !pt.FABMetaInfo
	isMetadata := pt.ShowInspector || pt.FABMetaInfo

	host := ui.Box(c.Key(fmt.Sprintf("preview-fab-host:%d", pt.ID))).
		Absolute().Left(0).Right(0).Bottom(previewFABBottom).Height(previewFABHeight).PassThrough()
	host.Children(func() {
		col := ui.Column(c).FillWidth().FillHeight().AlignItems(ui.Center).Justify(ui.End)
		col.Children(func() {
			grp := ui.Row(c.Key(fmt.Sprintf("preview-fab:%d", pt.ID))).
				Height(previewFABHeight).Shrink(0).Padding(3).Radius(99).Gap(2).AlignItems(ui.Center)
			a.stylePreviewFABGroup(c, grp, a.previewFABUsesNativeGlass(pt))
			grp.Children(func() {
				if pt.isArchive() {
					a.viewPreviewFABExtractButton(c, dirTab, pane, pt)
				} else {
					a.viewPreviewFABButton(c, dirTab, pane, pt, "preview", a.t("preview.tab_preview"), theme.IconPreview, isPreview)
				}
				a.viewPreviewFABDivider(c)
				metaLabel := a.t("preview.fab_metadata")
				isMetaView := isMetadata
				if pt.isArchive() || pt.isMediaImage() {
					metaLabel = a.t("preview.fab_meta_info")
					isMetaView = pt.ShowInspector || pt.FABMetaInfo
				}
				a.viewPreviewFABButton(c, dirTab, pane, pt, "metadata", metaLabel, theme.IconInfo, isMetaView)
				a.viewPreviewFABDivider(c)
				a.viewPreviewFABMoreButton(c, dirTab, pane, pt)
			})
		})
	})
}

func (a *App) viewPreviewFABButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, id string, label string, icon *ui.SVG, active bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Row(c.Key(fmt.Sprintf("preview-fab-btn:%d:%s", pt.ID, id))).
		Height(28).Shrink(0).PaddingX(11).Radius(99).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if active {
		targetFg = p.TextPrimary
	} else if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		if active {
			a.glassLensIndicator(c, fmt.Sprintf("preview-fab-lens:%d", pt.ID), 99)
		}
		ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		a.markWindowInteracted()
		if dirTab != nil && pane != nil {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
		}
		switch id {
		case "preview":
			pt.FABMetaInfo = false
			// Media images stay on the native preview: switching back
			// only clears the meta-info inspector. Entering the media
			// WebView (for zoom/rotate) still happens through the top
			// icon group dispatch, not by toggling this button.
			if pt.isMediaImage() {
				pt.ShowInspector = false
			}
			if pt.ShowInspector {
				pt.ShowInspector = false
			}
			if pt.needsWebView() {
				a.ensureTabWebView(pt)
			}
			a.syncTabAdaptivePreviewWidth(dirTab, 0)
		case "metadata":
			if pt.isArchive() || pt.isMediaImage() {
				a.toggleFABMetaInfo(pt)
			} else if !pt.ShowInspector && !pt.Plan.Entry.IsDir {
				pt.ShowInspector = true
			}
			a.syncTabAdaptivePreviewWidth(dirTab, 0)
		}
	}
	return b
}

func (a *App) viewPreviewFABDivider(c *ui.Context) {
	ui.Box(c).Width(1).Height(16).Shrink(0).Background(a.palette.BorderDefault.Alpha(0.7))
}

func (a *App) viewPreviewFABMoreButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	p := a.palette
	prefs := c.Preferences()
	label := a.t("preview.fab_more")
	b := ui.Row(c.Key(fmt.Sprintf("preview-fab-btn:%d:more", pt.ID))).
		Height(28).Shrink(0).PaddingX(11).Radius(99).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-more-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-more-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, theme.IconMore).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
	})
	isLocal := pt.Plan.Entry.HostID == provider.LocalHostID
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		if m.Item(a.previewOpenExternalLabel(pt.Plan.Entry)).Disabled(!isLocal).Chosen() {
			a.openPreviewExternal(dirTab, pane, pt)
		}
		if !pt.isArchive() && !pt.isMediaImage() && m.Item(a.t("preview.open_terminal")).Chosen() {
			if dirTab != nil && pane != nil {
				a.focusPaneForTab(dirTab)
				dirTab.ActivePreviewPaneID = pane.ID
			}
			a.openInTerminal(pt.Plan.Entry.Path, pt.Plan.Entry.IsDir)
		}
	}, a.previewToolbarMenuButtonOptions())
}

// toggleFABMetaInfo switches archive/media previews between content
// and the native meta-info inspector. Raster images keep going
// through FABMetaInfo so the inspector surface stays native; archive
// uses ShowInspector like the other FAB plugins.
func (a *App) toggleFABMetaInfo(pt *PreviewTab) {
	if pt == nil || pt.Plan.Entry.IsDir {
		return
	}
	if pt.isRasterImage() {
		pt.FABMetaInfo = !pt.FABMetaInfo
		pt.ShowInspector = pt.FABMetaInfo
		return
	}
	pt.ShowInspector = !pt.ShowInspector
	if !pt.ShowInspector && pt.needsWebView() {
		a.ensureTabWebView(pt)
	}
}

// viewPreviewFABExtractButton is the first bottom-group button for
// archives: a menu that asks the archive plugin page to extract.
func (a *App) viewPreviewFABExtractButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	p := a.palette
	prefs := c.Preferences()
	label := a.t("preview.fab_extract_to")
	b := ui.Row(c.Key(fmt.Sprintf("preview-fab-btn:%d:extract", pt.ID))).
		Height(28).Shrink(0).PaddingX(11).Radius(99).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-extract-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-extract-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, theme.IconExtract).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		if m.Item(a.t("preview.fab_extract_here")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "fab-extract", map[string]any{"type": "menu", "option": "sibling"})
		}
		if m.Item(a.t("preview.fab_extract_pick")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "fab-extract", map[string]any{"type": "menu", "option": "pick"})
		}
	}, a.previewToolbarMenuButtonOptions())
}

func (a *App) focusPreviewPaneForFAB(dirTab *Tab, pane *PreviewPane) {
	if dirTab != nil && pane != nil {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
	}
}

// viewPreviewImageTopControls floats four icon buttons 20px below the
// content top, horizontally centered with 5px gaps: zoom out, zoom in,
// rotate 90°, and view mode. The first press also switches the image
// into its interactive media WebView; clicks then dispatch to the page.
func (a *App) viewPreviewImageTopControls(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	host := ui.Box(c.Key(fmt.Sprintf("preview-fab-top-host:%d", pt.ID))).
		Absolute().Left(0).Right(0).Top(previewFABBottom).Height(previewFABHeight).PassThrough()
	host.Children(func() {
		col := ui.Row(c).FillWidth().FillHeight().Justify(ui.Center).AlignItems(ui.Start)
		col.Children(func() {
			grp := ui.Row(c.Key(fmt.Sprintf("preview-fab-top:%d", pt.ID))).
				Height(previewFABHeight).Shrink(0).Padding(3).Radius(99).Gap(5).AlignItems(ui.Center)
			a.stylePreviewFABGroup(c, grp, a.previewFABUsesNativeGlass(pt))
			grp.Children(func() {
				a.viewPreviewTopIconButton(c, dirTab, pane, pt, "zoom-out", theme.IconZoomOut, a.t("preview.fab_zoom_out"), nil)
				a.viewPreviewTopIconButton(c, dirTab, pane, pt, "zoom-in", theme.IconZoomIn, a.t("preview.fab_zoom_in"), nil)
				a.viewPreviewTopIconButton(c, dirTab, pane, pt, "rotate", theme.IconRotate, a.t("preview.fab_rotate"), nil)
				a.viewPreviewTopViewButton(c, dirTab, pane, pt)
			})
		})
	})
}

func (a *App) viewPreviewTopIconButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, id string, icon *ui.SVG, tip string, _ any) {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(fmt.Sprintf("preview-fab-top-btn:%d:%s", pt.ID, id))).
		Size(28, 28).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
		Label(tip).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-top-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-top-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
	})
	if b.Clicked() {
		a.markWindowInteracted()
		a.focusPreviewPaneForFAB(dirTab, pane)
		a.dispatchPreviewImageTopAction(pt, id, map[string]any{"type": "click"})
	}
}

func (a *App) viewPreviewTopViewButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	p := a.palette
	prefs := c.Preferences()
	tip := a.t("preview.fab_view_mode")
	b := ui.Box(c.Key(fmt.Sprintf("preview-fab-top-btn:%d:fit", pt.ID))).
		Size(28, 28).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
		Label(tip).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-top-view-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-top-view-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, theme.IconFit).Size(15, 15).TextColor(fg)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		if m.Item(a.t("preview.fab_fit_view")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewImageTopAction(pt, "fit", map[string]any{"type": "menu", "option": "fit"})
		}
		if m.Item(a.t("preview.fab_actual_size")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewImageTopAction(pt, "fit", map[string]any{"type": "menu", "option": "actual-size"})
		}
		if m.Item(a.t("preview.fab_rotate")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewImageTopAction(pt, "rotate", map[string]any{"type": "click"})
		}
	}, a.previewToolbarMenuButtonOptions())
}

// dispatchPreviewImageTopAction enters the media image WebView if it
// is not showing yet, then forwards the toolbar action to the page.
// Headless frames have no window, so ensureTabWebView is a no-op and
// the native preview stays in place.
func (a *App) dispatchPreviewImageTopAction(pt *PreviewTab, id string, event map[string]any) {
	if pt == nil {
		return
	}
	if pt.isMediaImage() && !pt.ImageZoomWebView {
		pt.ImageZoomWebView = true
		pt.ShowInspector = false
		pt.FABMetaInfo = false
		a.ensureTabWebView(pt)
	}
	a.dispatchPreviewToolbarAction(pt, id, event)
}

func (a *App) viewPreviewIncompatiblePlugin(c *ui.Context, pt *PreviewTab) {
	p := a.palette
	name := pt.Plan.PluginName
	if name == "" {
		name = pt.Plan.PluginID
	}
	ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		card := ui.Column(c).Width(520).MaxWidthPercent(90).Padding(18, 20).Gap(10).Radius(10).
			Background(p.BgSidebar).Border(1, p.BorderDefault)
		card.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Size(28, 28).Radius(7).Background(p.BgActive).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, theme.IconInfo).Size(15, 15).TextColor(p.AccentWarning)
				})
				ui.Text(c, a.t("preview.incompatible_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			})
			ui.Text(c, a.tf("preview.incompatible_desc", name, preview.ToolbarProtocolVersion)).
				FontSize(12.5).TextColor(p.TextSecondary)
			if pt.Plan.PluginPath != "" {
				ui.Box(c).FillWidth().Padding(7, 9).Radius(6).Background(p.BgCanvas).
					Border(1, p.BorderSubtle).Children(func() {
					a.glassTooltip(c, ui.Text(c, pt.Plan.PluginPath).Font("DejaVu Sans Mono").FontSize(11).
						TextColor(p.TextMuted).SingleLine().TruncateMiddle(), pt.Plan.PluginPath)
				})
			}
			ui.Text(c, a.tf("preview.incompatible_protocol", preview.ToolbarProtocolVersion)).
				FontSize(11.5).TextColor(p.TextMuted)
		})
	})
}

func (a *App) viewPreviewDropOverlay(c *ui.Context, zone PreviewDropZone, isTabMove bool) {
	p := a.palette
	fill := p.AccentInfo.Alpha(0.16)
	border := p.AccentInfo

	ov := ui.Box(c).Absolute().Radius(8).Background(fill).Border(2, border).
		AlignItems(ui.Center).Justify(ui.Center).ZIndex(50)

	var labelKey string
	var arrow string
	switch zone {
	case DropZoneLeft:
		ov.Left(6).Top(6).Bottom(6).WidthPercent(48)
		labelKey = "preview.drop_split_left"
		arrow = "← "
	case DropZoneRight:
		ov.Right(6).Top(6).Bottom(6).WidthPercent(48)
		labelKey = "preview.drop_split_right"
		arrow = "→ "
	case DropZoneTop:
		ov.Left(6).Right(6).Top(6).HeightPercent(48)
		labelKey = "preview.drop_split_top"
		arrow = "↑ "
	case DropZoneBottom:
		ov.Left(6).Right(6).Bottom(6).HeightPercent(48)
		labelKey = "preview.drop_split_bottom"
		arrow = "↓ "
	default:
		ov.Left(6).Right(6).Top(6).Bottom(6)
		if isTabMove {
			labelKey = "preview.drop_move_tab"
		} else {
			labelKey = "preview.drop_new_tab"
		}
	}

	ov.Children(func() {
		ui.Box(c).Padding(6, 12).Radius(99).Background(p.BgElevated).Border(1, border).Children(func() {
			ui.Text(c, arrow+a.t(labelKey)).FontSize(12).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
		})
	})
}

func (a *App) viewPreviewEmptyPlaceholder(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Padding(24).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Padding(12).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconPreview).Size(24, 24).TextColor(p.TextMuted)
		})
		ui.Text(c, a.t("preview.empty_title")).FontSize(13.5).FontWeight(500).TextColor(p.TextSecondary)
		ui.Text(c, a.t("preview.empty_hint")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
	})
}

func (a *App) viewNativePreviewFallback(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	p := a.palette
	ent := pt.Plan.Entry
	if pt.NativeTextBody != "" {
		lines := strings.Split(pt.NativeTextBody, "\n")
		if len(lines) > 40 {
			lines = lines[:40]
		}
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 14, previewFABBottomClearance, 14).Gap(2).Children(func() {
				for idx, line := range lines {
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Text(c, fmt.Sprintf("%3d", idx+1)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).Width(28).TextAlign(ui.End)
						ui.Text(c, strings.ReplaceAll(line, "\t", "    ")).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine().Grow(1)
					})
				}
			})
		})
		return
	}

	if ent.Path != "" && !ent.IsDir {
		a.viewNativeFileInspector(c, pt)
		return
	}

	ui.Column(c).Fill().Padding(24, 24, previewFABBottomClearance, 24).Gap(12).AlignItems(ui.Start).Children(func() {
		if ent.Path == "" {
			ui.Text(c, a.t("preview.no_selection")).FontSize(13).TextColor(p.TextMuted)
			return
		}
		if a.isLocalMacApp(ent) {
			ui.Box(c).Padding(10).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				a.viewFileIcon(c, ent, 48, 128)
			})
		} else {
			ui.Box(c).Padding(12).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				a.viewFileIcon(c, ent, 28, 64)
			})
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.entryDisplayName(ent)).FontSize(15).FontWeight(500).TextColor(p.TextPrimary).
				SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
			a.viewPreviewDirPermissionAction(c, dirTab, pt)
		})
		if ent.IsDir {
			if pt.DirSummary != "" {
				ui.Text(c, pt.DirSummary).FontSize(12.5).TextColor(p.TextSecondary)
			} else if pt.MetaSkeleton {
				a.skeletonBar(c, 4).Width(112).Height(12)
			}
		}
		a.kvRow(c, a.t("inspector.path"), ent.Path)
		a.kvRow(c, a.t("inspector.size"), a.entryDisplaySizeText(ent))
		a.kvRow(c, a.t("inspector.type"), ent.MimeType)
		a.kvRow(c, a.t("inspector.modified"), a.tr.AbsTime(ent.ModTime, "2006-01-02 15:04:05"))
	})
}

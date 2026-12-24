package mainwin

import (
	"fmt"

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
// MyGo-painted native content (the inspector or a non-WebView fallback)
// rather than a live OS WebView child surface. Over native content, MyGo's GPU
// Liquid Glass shader directly refracts and blurs the content underneath; over
// a WebView, the pill keeps the stable translucent fill plus a specular glass rim.
func (a *App) previewFABUsesNativeGlass(pt *PreviewTab) bool {
	if pt == nil {
		return false
	}
	if pt.ShowInspector {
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
		if t == nil {
			return
		}
		if a.isGalleryActive(t) {
			if pt := t.GalleryPreview; pt != nil && !t.galleryPreviewLoading && a.previewTabUsesLiveWebView(t, pt) {
				found = true
			}
			return
		}
		if !t.ShowPreview || t.PreviewRoot == nil {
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
		// Readonly data-display, archive, image, native, and metadata-only folder/archive
		// previews have no top toolbar.
		if act != nil && act.Plan.Entry.Path != "" {
			if !a.previewUsesFloatingActions(act) && !a.previewTabIsMetadataOnly(act) {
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
	pill := ui.Row(c.Key(pt.ID)).Height(24).MaxWidth(176).Padding(0, 9, 0, 9).Gap(5).
		AlignItems(ui.Center).Radius(99).Clip().Cursor(ui.CursorPointer).
		Drag(PreviewTabDragPayload{PaneID: pane.ID, TabID: pt.ID})
	pillTip := pt.Path
	if pt.DisplayTooltip != "" {
		pillTip = pt.DisplayTooltip
	}
	if pt.Dirty {
		pillTip += " · " + a.t("preview.unsaved")
	}
	a.glassTooltip(c, pill, pillTip)

	pillHovered := pill.Hovered()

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
	} else if pillHovered {
		fg = p.TextPrimary
		bg = p.BgHover
	}
	pill.Background(bg).Border(1, borderCol)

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

	closeClicked := false
	pill.Children(func() {
		if pt.IsChanges {
			ui.Icon(c, theme.IconCode).Size(12, 12).TextColor(fg)
		} else {
			a.viewFileIcon(c, pt.Plan.Entry, 12, 64)
		}
		if pt.Dirty {
			ui.Box(c.Key("dirty-dot")).Size(6, 6).Radius(99).Shrink(0).Background(p.AccentWarning)
		}
		lbl := ui.Text(c, a.previewTabTitle(pt)).FontSize(12).TextColor(fg).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
		if !pt.Pinned {
			lbl.Italic()
		}
		if isAct {
			lbl.FontWeight(500)
		}

		// Per-tab Close button: hidden by default, floated on hover without taking title space.
		if pillHovered {
			closeTip := a.t("preview.close_tab")
			closeBg := bg
			closeCol := p.TextMuted
			closeBtn := ui.Box(c.Key("close")).
				Absolute().Top(2).Right(2).Size(18, 18).
				Radius(99).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(closeTip)
			a.glassTooltip(c, closeBtn, closeTip)
			if closeBtn.Hovered() {
				closeCol = p.TextPrimary
				if isAct {
					closeBg = p.BgHover
				} else {
					closeBg = p.BgActive
				}
			}
			closeBtn.Background(closeBg).Children(func() {
				ui.Icon(c, theme.IconClose).Size(10, 10).TextColor(closeCol)
			})
			if closeBtn.Clicked() {
				closeClicked = true
				a.closePreviewTab(pane.ID, pt.ID)
			}
		}
	})

	pill.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
		a.buildPreviewTabContextMenu(m, dirTab, pane, pt, idx)
	}, a.contextMenuOptions())

	if !closeClicked {
		if pill.DoubleClicked() {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
			pane.ActiveIdx = idx
			if pt.IsChanges {
				a.captureDevChangesSelectionKey(dirTab)
			}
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
			if pt.IsChanges {
				a.captureDevChangesSelectionKey(dirTab)
			}
			if pt.needsWebView() && a.win != nil {
				a.ensureTabWebView(pt)
			}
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
		if pt != nil && pt.IsChanges {
			a.viewChangesTab(c, dirTab)
		} else if followsDirectory && dirTab.browsingSkeletonVisible() {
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
			} else if a.previewTabIsMetadataOnly(pt) {
				a.viewNativeFileInspector(c, dirTab, pt)
			} else if pt.ShowInspector && pt.isRasterImage() {
				a.viewNativeImageInspector(c, dirTab, pt)
			} else if pt.ShowInspector && !pt.Plan.Entry.IsDir {
				a.viewNativeFileInspector(c, dirTab, pt)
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

// previewUsesFloatingActions reports whether pt uses the floating bottom
// action group instead of the top preview toolbar.

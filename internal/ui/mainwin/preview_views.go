package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewPreviewArea(c *ui.Context, dirTab *Tab) {
	if dirTab == nil {
		return
	}
	a.ensureTabPreviewTree(dirTab)
	a.viewPreviewNode(c, dirTab, dirTab.PreviewRoot)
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

	col := ui.Column(c.Key(pane.ID)).Fill().Background(p.BgCanvas)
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

		// 2. Active tab secondary action strip + AI meta strip (only when pane has an active tab)
		if act != nil && act.Plan.Entry.Path != "" {
			a.viewPreviewActionStrip(c, dirTab, pane, act)
			if !act.Plan.Entry.IsDir {
				a.viewPreviewTabAIMetaStrip(c, act)
			}
		}

		// 3. Preview Content Area with 4-edge (25%) split & center (50%) new-tab Drop Zones
		a.viewPreviewContentWithDropZones(c, dirTab, pane, act)
	})
	if col.Clicked() {
		dirTab.ActivePreviewPaneID = pane.ID
	}
}

func (a *App) viewPreviewTabBar(c *ui.Context, dirTab *Tab, pane *PreviewPane, isFocused bool, leafCount int) {
	p := a.palette
	barH := float32(34)
	if leafCount > 1 {
		barH = 32 // account for 2px top focus accent bar
	}

	bar := ui.Row(c).FillWidth().Height(barH).Padding(0, 8, 0, 8).
		AlignItems(ui.Center).Gap(4).
		Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)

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

		// Pane-level quick split actions (when pane has an active tab and below max splits)
		act := pane.activeTab()
		if act != nil && act.Path != "" && leafCount < maxPreviewPanes {
			if a.previewBarIconBtn(c, theme.IconSplit, a.t("preview.split_right_tip")).Clicked() {
				a.splitPreviewTab(pane.ID, act.ID, SplitHorizontal)
			}
			if a.previewBarIconBtn(c, theme.IconSplitVertical, a.t("preview.split_down_tip")).Clicked() {
				a.splitPreviewTab(pane.ID, act.ID, SplitVertical)
			}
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
		Tooltip(pt.Path).
		Drag(PreviewTabDragPayload{PaneID: pane.ID, TabID: pt.ID})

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
		if a.isLocalAppEntry(pt.Plan.Entry) {
			a.viewAppIcon(c, pt.Plan.Entry, 14, 64, fg)
		} else {
			ui.Icon(c, entryIcon(pt.Plan.Entry)).Size(12, 12).TextColor(fg)
		}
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
		closeBtn := ui.Box(c).Padding(2).Radius(4).Cursor(ui.CursorPointer).Tooltip(a.t("preview.close_tab"))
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
		dirTab.ActivePreviewPaneID = pane.ID
		a.buildPreviewTabContextMenu(m, dirTab, pane, pt, idx)
	}, a.contextMenuOptions())

	if pill.DoubleClicked() {
		dirTab.ActivePreviewPaneID = pane.ID
		pane.ActiveIdx = idx
		if !pt.Pinned {
			a.pinPreviewTab(pane.ID, pt.ID, true)
		}
	} else if pill.Clicked() {
		a.markWindowInteracted()
		dirTab.ActivePreviewPaneID = pane.ID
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

func (a *App) viewPreviewActionStrip(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	p := a.palette
	plan := pt.Plan
	ent := plan.Entry
	isRasterImg := pt.isRasterImage()

	ui.Row(c).FillWidth().Height(34).PaddingX(12).AlignItems(ui.Center).Gap(6).
		BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
		if plan.Editable {
			grp := fmt.Sprintf("preview-edit:%d", pane.ID)
			ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
				if a.segIconBtn(c, grp, "preview", theme.IconPreview, a.t("preview.tab_preview"), !pt.EditMode).Clicked() {
					dirTab.ActivePreviewPaneID = pane.ID
					a.setPreviewTabEditMode(pt, false)
				}
				if a.segIconBtn(c, grp, "edit", theme.IconEdit, a.t("preview.tab_edit"), pt.EditMode).Clicked() {
					dirTab.ActivePreviewPaneID = pane.ID
					a.setPreviewTabEditMode(pt, true)
				}
			})
		} else if isRasterImg {
			grp := fmt.Sprintf("preview-img:%d", pane.ID)
			ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
				if a.segIconBtn(c, grp, "inspector", theme.IconInfo, a.t("preview.tab_inspector"), !pt.ImageZoomWebView).Clicked() {
					a.markWindowInteracted()
					dirTab.ActivePreviewPaneID = pane.ID
					pt.ImageZoomWebView = false
				}
				if a.segIconBtn(c, grp, "zoom", theme.IconZoomIn, a.t("preview.tab_zoom"), pt.ImageZoomWebView).Clicked() {
					a.markWindowInteracted()
					dirTab.ActivePreviewPaneID = pane.ID
					pt.ImageZoomWebView = true
					a.ensureTabWebView(pt)
				}
			})
		} else {
			meta := ent.MimeType
			if !ent.IsDir {
				meta = fmt.Sprintf("%s · %s", formatSize(ent.Size), ent.MimeType)
			}
			ui.Text(c, meta).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
		}

		if plan.Editable || isRasterImg {
			ui.Spacer(c)
		}

		if plan.PluginName != "" {
			ui.Box(c).Padding(1, 6).Radius(4).Border(1, p.BorderDefault).Children(func() {
				ui.Text(c, plan.PluginName).FontSize(10.5).TextColor(p.TextSecondary)
			})
		}
		if !ent.IsDir && !isRasterImg && plan.PluginName != "" {
			infoBtn := ui.Box(c).Padding(4).Radius(5).Cursor(ui.CursorPointer).Tooltip(a.t("preview.toggle_inspector"))
			infoCol := p.TextSecondary
			if pt.ShowInspector {
				infoBtn.Background(p.BgActive)
				infoCol = p.AccentInfo
			} else if infoBtn.Hovered() {
				infoBtn.Background(p.BgHover)
				infoCol = p.TextPrimary
			}
			infoBtn.Children(func() {
				ui.Icon(c, theme.IconInfo).Size(14, 14).TextColor(infoCol)
			})
			if infoBtn.Clicked() {
				a.markWindowInteracted()
				dirTab.ActivePreviewPaneID = pane.ID
				pt.ShowInspector = !pt.ShowInspector
				if !pt.ShowInspector && pt.needsWebView() && a.win != nil {
					a.ensureTabWebView(pt)
				}
			}
		}
		if a.previewBarIconBtn(c, theme.IconExternal, a.t("preview.open_default_app")).Clicked() && ent.HostID == provider.LocalHostID {
			a.markWindowInteracted()
			dirTab.ActivePreviewPaneID = pane.ID
			a.openLocalEntryWithOS(ent)
		}
		if a.previewBarIconBtn(c, theme.IconTerminal, a.t("preview.open_terminal")).Clicked() {
			dirTab.ActivePreviewPaneID = pane.ID
			a.openInTerminal(ent.Path, ent.IsDir)
		}
	})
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
		tabLoadingSkeleton := (dirTab.CategoryID == "" && dirTab.DirSkeleton) || (dirTab.CategoryID != "" && dirTab.CategorySkeleton)
		if tabLoadingSkeleton && (pt == nil || pt.Path == "" || !pt.Pinned) {
			a.viewPreviewStartupSkeleton(c)
		} else if pt == nil || pt.Path == "" {
			a.viewPreviewEmptyPlaceholder(c)
		} else {
			if pt.isRasterImage() && (!pt.ImageZoomWebView || a.win == nil) {
				a.viewNativeImageInspector(c, pt)
			} else if pt.ShowInspector && !pt.Plan.Entry.IsDir {
				a.viewNativeFileInspector(c, pt)
			} else if pt.needsWebView() && a.win != nil {
				a.ensureTabWebView(pt)
				if pt.WV != nil && !pt.WV.IsDestroyed() {
					ui.WebView(c, pt.WV).Fill()
					if pt.WVSkeleton {
						a.viewPreviewWebViewSkeleton(c, pt.Plan.PluginID)
					}
				} else {
					a.viewNativePreviewFallback(c, pt)
				}
			} else if pt.needsWebView() && pt.WVSkeleton {
				a.viewPreviewWebViewSkeleton(c, pt.Plan.PluginID)
			} else {
				a.viewNativePreviewFallback(c, pt)
			}
		}

		// Paint translucent directional split / new-tab overlay ABOVE WebView and native preview content
		if activeZone != DropZoneNone {
			a.viewPreviewDropOverlay(c, activeZone, hasTabOver)
		}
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

func (a *App) viewNativePreviewFallback(c *ui.Context, pt *PreviewTab) {
	p := a.palette
	ent := pt.Plan.Entry
	if pt.NativeTextBody != "" {
		lines := strings.Split(pt.NativeTextBody, "\n")
		if len(lines) > 40 {
			lines = lines[:40]
		}
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 14).Gap(2).Children(func() {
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

	ui.Column(c).Fill().Padding(24).Gap(12).AlignItems(ui.Start).Children(func() {
		if ent.Path == "" {
			ui.Text(c, a.t("preview.no_selection")).FontSize(13).TextColor(p.TextMuted)
			return
		}
		if a.isLocalAppEntry(ent) {
			ui.Box(c).Padding(10).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				a.viewAppIcon(c, ent, 48, 128, p.TextSecondary)
			})
		} else {
			ui.Box(c).Padding(12).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Icon(c, entryIcon(ent)).Size(28, 28).TextColor(p.TextSecondary)
			})
		}
		ui.Text(c, a.entryDisplayName(ent)).FontSize(15).FontWeight(500).TextColor(p.TextPrimary)
		if ent.IsDir {
			if pt.DirSummary != "" {
				ui.Text(c, pt.DirSummary).FontSize(12.5).TextColor(p.TextSecondary)
			} else if pt.MetaSkeleton {
				a.skeletonBar(c, 4).Width(112).Height(12)
			}
		}
		a.kvRow(c, a.t("inspector.path"), ent.Path)
		if !ent.IsDir {
			a.kvRow(c, a.t("inspector.size"), formatSize(ent.Size))
		}
		a.kvRow(c, a.t("inspector.type"), ent.MimeType)
		a.kvRow(c, a.t("inspector.modified"), ent.ModTime.Format("2006-01-02 15:04:05"))
	})
}

func (a *App) previewBarIconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(4).Radius(5).Cursor(ui.CursorPointer).Tooltip(tip)
	col := p.TextSecondary
	if b.Hovered() {
		b.Background(p.BgHover)
		col = p.TextPrimary
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
	})
}

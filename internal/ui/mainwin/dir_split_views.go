package mainwin

import (
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type dirDropOverlayKind int

const (
	dirOverlaySplit dirDropOverlayKind = iota
	dirOverlayMoveTab
	dirOverlayOpenSidebar
)

type dirTabBarOpts struct {
	inTopBar  bool
	isFocused bool
	leafCount int
	barHeight float32
	pillH     float32
	fadeBg    ui.Color
}

var tabScrollAnim = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}

func (a *App) viewDirArea(c *ui.Context) {
	a.ensureDirTree()
	a.viewDirNode(c, a.dirRoot)
}

func (a *App) viewDirNode(c *ui.Context, node *DirSplitNode) {
	if node == nil {
		return
	}
	if node.isLeaf() {
		a.viewDirPaneLeaf(c, node.Pane)
		return
	}
	if node.Axis == SplitHorizontal {
		ui.SplitPercent(c.Key(fmt.Sprintf("dir-split:%d", node.ID)), &node.Ratio,
			func() { a.viewDirNode(c, node.First) },
			func() { a.viewDirNode(c, node.Second) },
		).Fill().SplitLimits(ui.SplitLimits{FirstMin: dirSplitMinWidth, SecondMin: dirSplitMinWidth}).SplitReset(50)
		return
	}
	ui.SplitVerticalPercent(c.Key(fmt.Sprintf("dir-split:%d", node.ID)), &node.Ratio,
		func() { a.viewDirNode(c, node.First) },
		func() { a.viewDirNode(c, node.Second) },
	).Fill().SplitLimits(ui.SplitLimits{FirstMin: dirSplitMinHeight, SecondMin: dirSplitMinHeight}).SplitReset(50)
}

func (a *App) viewDirPaneLeaf(c *ui.Context, pane *DirPane) {
	p := a.palette
	leafCount := a.dirRoot.leafCount()
	isFocused := pane.ID == a.activeDirPaneID
	t := pane.activeTab()

	col := ui.Column(c.Key(fmt.Sprintf("dir-pane:%d", pane.ID))).Fill().Background(p.BgCanvas)
	col.Children(func() {
		if leafCount > 1 {
			accentCol := ui.Color{}
			if isFocused {
				accentCol = p.AccentInfo
			}
			ui.Box(c).FillWidth().Height(2).Background(accentCol)
			a.viewDirPaneTabBar(c, pane, isFocused, leafCount)
		}
		if t != nil {
			a.viewDirPaneContentWithDropZones(c, pane, t)
		}
	})
}

func (a *App) viewTopBarDirTabs(c *ui.Context) {
	a.ensureDirTree()
	if a.dirRoot.leafCount() != 1 {
		return
	}
	pane := a.dirRoot.firstLeaf()
	if pane == nil {
		return
	}
	a.viewDirTabStrip(c, pane, dirTabBarOpts{
		inTopBar:  true,
		isFocused: true,
		leafCount: 1,
		barHeight: 42,
		pillH:     28,
		fadeBg:    a.palette.BgCanvas,
	})
}

func (a *App) viewDirPaneTabBar(c *ui.Context, pane *DirPane, isFocused bool, leafCount int) {
	p := a.palette
	bar := ui.Row(c.Key(fmt.Sprintf("dir-pane-tabbar:%d", pane.ID))).
		FillWidth().Height(32).Padding(0, 8, 0, 8).AlignItems(ui.Center).Gap(4).
		Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)

	if _, over := ui.DragOver[DirTabDragPayload](bar); over {
		bar.Background(p.AccentInfoBg)
	}
	if _, over := ui.DragOver[SidebarDragPayload](bar); over {
		bar.Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DirTabDragPayload](bar); ok {
		a.moveDirTabToPane(payload.PaneID, payload.TabID, pane.ID, -1)
	}
	if payload, ok := ui.Drop[SidebarDragPayload](bar); ok {
		a.handleDropSidebarToPane(payload, pane.ID, DropZoneCenter)
	}

	bar.Children(func() {
		a.viewDirTabStrip(c, pane, dirTabBarOpts{
			inTopBar:  false,
			isFocused: isFocused,
			leafCount: leafCount,
			barHeight: 32,
			pillH:     24,
			fadeBg:    p.BgSidebar,
		})
		ui.Box(c).Grow(1).FillHeight()
	})
	if bar.Clicked() {
		a.setActiveDirPane(pane.ID)
	}
}

func (a *App) viewDirTabStrip(c *ui.Context, pane *DirPane, opts dirTabBarOpts) {
	p := a.palette
	hasLeft, hasRight := dirTabOverflowState(pane.tabScroll)
	canClose := a.totalTabCount() > 1

	var hoveredDragTab *Tab
	var hoveredDragPaneID uint64
	var pendingTabOp func()

	group := ui.Row(c.Key(fmt.Sprintf("dir-tabs-group:%d", pane.ID))).
		MinWidth(0).Shrink(1).FillHeight().AlignItems(ui.Center).Gap(4)

	group.Children(func() {
		if hasLeft {
			leftBtn := ui.Box(c.Key("tabs-scroll-left")).Size(22, 22).Shrink(0).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Label(a.t("tabs.scroll_left")).Tooltip(a.t("tabs.scroll_left"))
			fg := p.TextSecondary
			if leftBtn.Hovered() {
				leftBtn.Background(p.BgHover)
				fg = p.TextPrimary
			}
			leftBtn.Children(func() {
				ui.Icon(c, theme.IconBack).Size(12, 12).TextColor(fg)
			})
			if leftBtn.Clicked() {
				target := max(float32(0), pane.tabScroll.X-dirTabScrollStep)
				pane.tabScroll.ScrollTo(target, 0, tabScrollAnim)
			}
		}

		gap := float32(6)
		if !opts.inTopBar {
			gap = 4
		}
		scrollEl := ui.ScrollHorizontal(c.Key(fmt.Sprintf("dir-tabs-scroll:%d", pane.ID))).
			MinWidth(0).Shrink(1).FillHeight().
			TrackScroll(&pane.tabScroll).Scrollbars(false).
			AlignItems(ui.Center).Gap(gap)

		if dropTab, ok := ui.Drop[DirTabDragPayload](scrollEl); ok {
			srcPaneID, tabID, dstPaneID := dropTab.PaneID, dropTab.TabID, pane.ID
			pendingTabOp = func() {
				a.moveDirTabToPane(srcPaneID, tabID, dstPaneID, -1)
			}
		}
		if dropSide, ok := ui.Drop[SidebarDragPayload](scrollEl); ok {
			payload, dstPaneID := dropSide, pane.ID
			pendingTabOp = func() {
				a.handleDropSidebarToPane(payload, dstPaneID, DropZoneCenter)
			}
		}

		if hasLeft || hasRight {
			fadeBg := opts.fadeBg
			scrollEl.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				fw := dirTabFadeWidth
				if fw > r.W/2 {
					fw = r.W / 2
				}
				if fw <= 0 {
					return
				}
				if hasLeft {
					pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fw, H: r.H}, ui.LinearGradient{
						From:  fadeBg,
						To:    transparentOf(fadeBg),
						Angle: 90,
					}, 0)
				}
				if hasRight {
					pt.FillGradient(ui.Rect{X: r.X + r.W - fw, Y: r.Y, W: fw, H: r.H}, ui.LinearGradient{
						From:  transparentOf(fadeBg),
						To:    fadeBg,
						Angle: 90,
					}, 0)
				}
			})
		}

		scrollEl.Children(func() {
			for i, tab := range pane.Tabs {
				idx := i
				curTabItem := tab
				active := idx == pane.ActiveIdx

				el := ui.Row(c.Key(fmt.Sprintf("dir-tab:%d", curTabItem.ID))).
					MinWidth(dirTabMinWidth).MaxWidth(dirTabMaxWidth).Shrink(0).
					Height(opts.pillH).Padding(0, 7, 0, 9).Gap(5).
					AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
					Tooltip(a.dirTabTooltip(curTabItem)).
					Drag(DirTabDragPayload{PaneID: pane.ID, TabID: curTabItem.ID})

				if pane.scrollReqTabID == curTabItem.ID {
					el.ScrollIntoView(ui.ScrollIntoViewOptions{
						Inline:    ui.ScrollNearest,
						Animation: &tabScrollAnim,
					})
					pane.scrollReqTabID = 0
				}

				targetBg := transparentOf(p.BgHover)
				targetFg := p.TextSecondary
				if active {
					if opts.inTopBar {
						targetBg = p.BgActive
						targetFg = p.TextPrimary
					} else if opts.isFocused {
						targetBg = p.BgCanvas
						targetFg = p.TextPrimary
					} else {
						targetBg = p.BgCanvas.Alpha(0.6)
						targetFg = p.TextSecondary
					}
				} else if el.Hovered() {
					targetBg = p.BgHover
					targetFg = p.TextPrimary
				}
				bg := el.AnimateColor("bg", targetBg, hoverColorAnim)
				fg := el.AnimateColor("fg", targetFg, hoverColorAnim)
				if bg.A > 0 {
					el.Background(bg)
				}
				if active && !opts.inTopBar {
					borderCol := p.BorderSubtle
					if opts.isFocused {
						borderCol = p.BorderDefault
					}
					el.Border(1, borderCol)
				}

				// Same-bar reorder & cross-pane tab drop on pill
				if dragTab, over := ui.DragOver[DirTabDragPayload](el); over && !(dragTab.PaneID == pane.ID && dragTab.TabID == curTabItem.ID) {
					px, _, ptrOver := el.PointerPosition()
					b := el.Bounds()
					if ptrOver && b.W > 0 && px >= b.W/2 {
						el.BorderWidth(0, 2, 0, 0).BorderColor(p.AccentInfo).Background(p.AccentInfoBg)
					} else {
						el.BorderWidth(0, 0, 0, 2).BorderColor(p.AccentInfo).Background(p.AccentInfoBg)
					}
				}
				if dropTab, ok := ui.Drop[DirTabDragPayload](el); ok {
					px, _, ptrOver := el.PointerPosition()
					b := el.Bounds()
					insertIdx := idx
					if ptrOver && b.W > 0 && px >= b.W/2 {
						insertIdx = idx + 1
					}
					srcPaneID, tabID := dropTab.PaneID, dropTab.TabID
					dstPaneID := pane.ID
					pendingTabOp = func() {
						a.moveDirTabToPane(srcPaneID, tabID, dstPaneID, insertIdx)
					}
				}

				// Existing file drag-to-tab move + 500ms spring-load auto-switch
				if curTabItem.CategoryID == "" && curTabItem.Dir != "" && !isS3Host(curTabItem.HostID) {
					if payload, over := ui.DragOver[DragPayload](el); over {
						if a.canMovePayloadToTab(payload, curTabItem) {
							el.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
						}
						if !(active && opts.isFocused) && payload.HostID == curTabItem.HostID && len(payload.Paths) > 0 {
							hoveredDragTab = curTabItem
							hoveredDragPaneID = pane.ID
						}
					}
					if payload, ok := ui.Drop[DragPayload](el); ok && a.canMovePayloadToTab(payload, curTabItem) {
						dropPayload := payload
						dstDir := curTabItem.Dir
						pendingTabOp = func() {
							a.initiateSameHostMove(dropPayload.HostID, dropPayload.Paths, dstDir)
						}
					}
				}

				el.Children(func() {
					tabIcon := theme.IconFolder
					if curTabItem.CategoryID == "" && curTabItem.HostID == provider.LocalHostID && a.icloudActive() &&
						cleanPathForHost(curTabItem.HostID, curTabItem.Dir) == cleanPathForHost(curTabItem.HostID, a.icloudRootDir()) {
						tabIcon = theme.IconCloud
					}
					ui.Icon(c, tabIcon).Size(13, 13).Shrink(0).TextColor(fg)
					titleLbl := ui.Text(c, a.tabDisplayTitle(curTabItem)).FontSize(12.5).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
					if active && opts.isFocused && !opts.inTopBar {
						titleLbl.FontWeight(500)
					}
					if canClose {
						closeBtn := ui.Box(c.Key("close")).Padding(2).Shrink(0).Radius(4).Cursor(ui.CursorPointer).
							Label(a.t("menu.close_tab")).Tooltip(a.t("menu.close_tab"))
						targetCloseBg := transparentOf(p.BgHover)
						targetCloseFg := p.TextMuted
						if closeBtn.Hovered() {
							targetCloseBg = p.BorderDefault
							targetCloseFg = p.TextPrimary
						}
						closeBg := closeBtn.AnimateColor("bg", targetCloseBg, hoverColorAnim)
						closeFg := closeBtn.AnimateColor("fg", targetCloseFg, hoverColorAnim)
						if closeBg.A > 0 {
							closeBtn.Background(closeBg)
						}
						closeBtn.Children(func() {
							ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(closeFg)
						})
						if closeBtn.Clicked() {
							paneID, tabID := pane.ID, curTabItem.ID
							pendingTabOp = func() {
								a.closeDirTab(paneID, tabID)
							}
						}
					}
				})

				el.PopoverMenu(func(m *ui.Menu) {
					a.buildDirTabContextMenu(m, pane, curTabItem, idx, opts.leafCount, canClose)
				}, a.contextMenuOptions())

				if el.Clicked() {
					paneID, tabIdx := pane.ID, idx
					pendingTabOp = func() {
						a.switchDirTab(paneID, tabIdx)
					}
				}
			}
		})

		if hasRight {
			rightBtn := ui.Box(c.Key("tabs-scroll-right")).Size(22, 22).Shrink(0).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Label(a.t("tabs.scroll_right")).Tooltip(a.t("tabs.scroll_right"))
			fg := p.TextSecondary
			if rightBtn.Hovered() {
				rightBtn.Background(p.BgHover)
				fg = p.TextPrimary
			}
			rightBtn.Children(func() {
				ui.Icon(c, theme.IconForward).Size(12, 12).TextColor(fg)
			})
			if rightBtn.Clicked() {
				target := min(pane.tabScroll.MaxX, pane.tabScroll.X+dirTabScrollStep)
				pane.tabScroll.ScrollTo(target, 0, tabScrollAnim)
			}
		}

		newTabBtn := a.iconBtn(c.Key(fmt.Sprintf("new-tab:%d", pane.ID)), theme.IconPlus, a.t("toolbar.new_tab")).
			Label(a.t("toolbar.new_tab")).Shrink(0)
		if newTabBtn.Clicked() {
			paneID := pane.ID
			pendingTabOp = func() {
				a.openNewTabInPane(paneID)
			}
		}
	})

	if pendingTabOp != nil {
		a.dragHoverTab = nil
		a.dragHoverSince = time.Time{}
		pendingTabOp()
	} else if hoveredDragTab != nil {
		now := c.Now()
		if a.dragHoverTab != hoveredDragTab {
			a.dragHoverTab = hoveredDragTab
			a.dragHoverSince = now
			c.After(tabDragHoverSwitchDelay)
		} else {
			elapsed := now.Sub(a.dragHoverSince)
			if elapsed >= tabDragHoverSwitchDelay {
				if targetPane, targetIdx := a.dirRoot.findTabPtr(hoveredDragTab); targetPane != nil && targetIdx >= 0 {
					a.switchDirTab(hoveredDragPaneID, targetIdx)
				}
				a.dragHoverTab = nil
				a.dragHoverSince = time.Time{}
			} else {
				c.After(tabDragHoverSwitchDelay - elapsed)
			}
		}
	} else if a.dragHoverTab != nil {
		// Only clear if the hovered tab belongs to this pane (or no longer exists).
		if ownerPane, _ := a.dirRoot.findTabPtr(a.dragHoverTab); ownerPane == nil || ownerPane.ID == pane.ID {
			a.dragHoverTab = nil
			a.dragHoverSince = time.Time{}
		}
	}
}

func (a *App) dirTabTooltip(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.CategoryID != "" {
		return t.CategoryLbl
	}
	if t.Dir != "" {
		return a.compactDisplayPath(t.HostID, t.Dir)
	}
	return a.tabDisplayTitle(t)
}

func (a *App) buildDirTabContextMenu(m *ui.Menu, pane *DirPane, tab *Tab, idx int, leafCount int, canClose bool) {
	canSplit := leafCount < maxDirPanes
	if a.menuShortcut(m.Item(a.t("menu.split_view_vertical")), shortcut.ActionSplitDirVertical).Disabled(!canSplit).Chosen() {
		a.splitDirTab(pane.ID, tab.ID, SplitHorizontal)
	}
	if a.menuShortcut(m.Item(a.t("menu.split_view_horizontal")), shortcut.ActionSplitDirHorizontal).Disabled(!canSplit).Chosen() {
		a.splitDirTab(pane.ID, tab.ID, SplitVertical)
	}
	m.Separator()
	if m.Item(a.t("menu.close_tab")).Disabled(!canClose).Chosen() {
		a.closeDirTab(pane.ID, tab.ID)
	}
	if m.Item(a.t("menu.close_other_tabs")).Disabled(len(pane.Tabs) <= 1).Chosen() {
		a.closeOtherDirTabs(pane.ID, tab.ID)
	}
	if m.Item(a.t("menu.close_tabs_right")).Disabled(idx >= len(pane.Tabs)-1).Chosen() {
		a.closeDirTabsToRight(pane.ID, tab.ID)
	}
}

// dirPaneDragState carries frame-local drop-zone tracking between a DirPane's wrapper
// and its inner file list rows so folder edge-hover splits work even over folder rows.
type dirPaneDragState struct {
	pane         *DirPane
	content      ui.Element
	folderOver   bool
	folderZone   PreviewDropZone
	folderReady  bool
	moveOverBody bool
}

func (a *App) viewDirPaneContentWithDropZones(c *ui.Context, pane *DirPane, t *Tab) {
	p := a.palette
	leafCount := a.dirRoot.leafCount()
	content := ui.Box(c.Key(fmt.Sprintf("dir-content:%d", pane.ID))).Grow(1).FillWidth().Clip()

	dragTab, hasTabOver := ui.DragOver[DirTabDragPayload](content)
	_, hasSidebarOver := ui.DragOver[SidebarDragPayload](content)
	fileDrag, hasFileOver := ui.DragOver[DragPayload](content)

	tabDrop, hasTabDrop := ui.Drop[DirTabDragPayload](content)
	sidebarDrop, hasSidebarDrop := ui.Drop[SidebarDragPayload](content)
	fileDrop, hasFileDrop := ui.Drop[DragPayload](content)

	px, py, ptrOver := content.PointerPosition()
	bounds := content.Bounds()

	activeZone := DropZoneNone
	overlayKind := dirOverlaySplit

	// 1. Directory Tab drag over pane (immediate split overlay at edges, move-tab at center of other panes)
	if hasTabOver {
		allowSplit := leafCount < maxDirPanes
		if dragTab.PaneID == pane.ID && len(pane.Tabs) <= 1 {
			allowSplit = false
		} else if dragTab.PaneID != pane.ID {
			if src := a.dirRoot.findPane(dragTab.PaneID); src != nil && len(src.Tabs) == 1 {
				allowSplit = true
			}
		}
		if dragTab.PaneID == pane.ID && len(pane.Tabs) <= 1 {
			activeZone = DropZoneNone
		} else if ptrOver && bounds.W > 0 && bounds.H > 0 {
			activeZone = computeDirDropZone(px, py, bounds.W, bounds.H, allowSplit)
		} else if dragTab.PaneID != pane.ID {
			activeZone = DropZoneCenter
		}
		if activeZone == DropZoneCenter && dragTab.PaneID == pane.ID {
			activeZone = DropZoneNone
		}
		if activeZone == DropZoneCenter {
			overlayKind = dirOverlayMoveTab
		}
		a.lastDirDropPane = pane.ID
		a.lastDirDropZone = activeZone
	}

	// 2. Sidebar entry drag over pane (immediate split overlay at edges, open-in-tab at center)
	if hasSidebarOver {
		allowSplit := leafCount < maxDirPanes
		if ptrOver && bounds.W > 0 && bounds.H > 0 {
			activeZone = computeDirDropZone(px, py, bounds.W, bounds.H, allowSplit)
		} else {
			activeZone = DropZoneCenter
		}
		if activeZone == DropZoneCenter {
			overlayKind = dirOverlayOpenSidebar
		}
		a.lastDirDropPane = pane.ID
		a.lastDirDropZone = activeZone
	}

	// Handle Tab & Sidebar drops
	if hasTabDrop {
		canSplitDrop := leafCount < maxDirPanes
		if tabDrop.PaneID == pane.ID && len(pane.Tabs) <= 1 {
			canSplitDrop = false
		} else if tabDrop.PaneID != pane.ID {
			if src := a.dirRoot.findPane(tabDrop.PaneID); src != nil && len(src.Tabs) == 1 {
				canSplitDrop = true
			}
		}
		zone := DropZoneCenter
		if bounds.W > 0 && bounds.H > 0 && ptrOver {
			zone = computeDirDropZone(px, py, bounds.W, bounds.H, canSplitDrop)
		} else if a.lastDirDropPane == pane.ID && a.lastDirDropZone != DropZoneNone {
			zone = a.lastDirDropZone
		}
		a.lastDirDropPane = 0
		a.lastDirDropZone = DropZoneNone
		a.handleDropDirTab(tabDrop, pane.ID, zone, -1)
	}
	if hasSidebarDrop {
		canSplitDrop := leafCount < maxDirPanes
		zone := DropZoneCenter
		if bounds.W > 0 && bounds.H > 0 && ptrOver {
			zone = computeDirDropZone(px, py, bounds.W, bounds.H, canSplitDrop)
		} else if a.lastDirDropPane == pane.ID && a.lastDirDropZone != DropZoneNone {
			zone = a.lastDirDropZone
		}
		a.lastDirDropPane = 0
		a.lastDirDropZone = DropZoneNone
		a.handleDropSidebarToPane(sidebarDrop, pane.ID, zone)
	}

	dragState := &dirPaneDragState{
		pane:    pane,
		content: content,
	}

	// 3. Single-folder DragPayload directly over pane body (300ms edge hover -> split; else file move)
	if hasFileOver {
		a.observeFolderDragOver(c, dragState, fileDrag)
		if !dragState.folderReady && t.CategoryID == "" {
			dragState.moveOverBody = true
		}
	}
	if hasFileDrop {
		if splitZone, ok := a.consumeFolderSplitDrop(pane.ID, fileDrop); ok {
			a.handleDropFolderToSplitPane(fileDrop, pane.ID, splitZone)
		} else if t.CategoryID == "" {
			a.handleDropToDir(fileDrop, t.HostID, t.Dir)
		}
	}

	// External OS file drops onto directory pane
	if t.CategoryID == "" {
		if content.FileDragOver() {
			dragState.moveOverBody = true
		}
		if extFiles := content.DroppedFiles(); len(extFiles) > 0 {
			a.handleExternalOSDrop(t, extFiles)
		}
	}

	content.Children(func() {
		a.viewFilePane(c, t, dragState)

		// If neither content nor any child folder row saw an active edge hover for this pane, clear stale timer.
		if !dragState.folderOver && a.dirFolderHover.PaneID == pane.ID {
			a.dirFolderHover = dirFolderHoverState{}
		}
		if activeZone == DropZoneNone && dragState.folderReady && dragState.folderZone != DropZoneNone {
			activeZone = dragState.folderZone
			overlayKind = dirOverlaySplit
		}
		if activeZone != DropZoneNone {
			a.viewDirDropOverlay(c, activeZone, overlayKind)
		}
	})

	if dragState.moveOverBody && activeZone == DropZoneNone {
		content.Border(1, p.AccentInfo)
	}
}

// observeFolderDragOver checks if a single-folder DragPayload is hovering inside the
// outer 22% split edge of dragState.content and manages the 300ms reveal timer.
func (a *App) observeFolderDragOver(c *ui.Context, dragState *dirPaneDragState, payload DragPayload) {
	if dragState == nil || dragState.pane == nil {
		return
	}
	if !payload.IsDir || len(payload.Paths) != 1 || a.dirPaneCount() >= maxDirPanes {
		return
	}
	px, py, ptrOver := dragState.content.PointerPosition()
	bounds := dragState.content.Bounds()
	if !ptrOver || bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	zone := computeDirDropZone(px, py, bounds.W, bounds.H, true)
	if zone == DropZoneCenter || zone == DropZoneNone {
		return
	}
	dragState.folderOver = true
	now := c.Now()
	folderPath := payload.Paths[0]
	if a.dirFolderHover.PaneID != dragState.pane.ID || a.dirFolderHover.Zone != zone || a.dirFolderHover.Path != folderPath {
		a.dirFolderHover = dirFolderHoverState{
			PaneID: dragState.pane.ID,
			Zone:   zone,
			Since:  now,
			Ready:  false,
			Path:   folderPath,
		}
		c.After(dirFolderDragSplitHoverDelay)
		return
	}
	elapsed := now.Sub(a.dirFolderHover.Since)
	if elapsed >= dirFolderDragSplitHoverDelay {
		a.dirFolderHover.Ready = true
		dragState.folderReady = true
		dragState.folderZone = zone
		a.lastDirDropPane = dragState.pane.ID
		a.lastDirDropZone = zone
		return
	}
	c.After(dirFolderDragSplitHoverDelay - elapsed)
}

// consumeFolderSplitDrop returns (zone, true) if payload is a single folder dropped
// while the 300ms edge-split overlay for paneID was active, and resets hover state.
func (a *App) consumeFolderSplitDrop(paneID uint64, payload DragPayload) (PreviewDropZone, bool) {
	st := a.dirFolderHover
	if st.PaneID == paneID {
		a.dirFolderHover = dirFolderHoverState{}
	}
	if a.lastDirDropPane == paneID {
		a.lastDirDropPane = 0
		a.lastDirDropZone = DropZoneNone
	}
	if !payload.IsDir || len(payload.Paths) != 1 || a.dirPaneCount() >= maxDirPanes {
		return DropZoneNone, false
	}
	if st.PaneID == paneID && st.Ready && st.Path == payload.Paths[0] &&
		(st.Zone == DropZoneLeft || st.Zone == DropZoneRight || st.Zone == DropZoneTop || st.Zone == DropZoneBottom) {
		return st.Zone, true
	}
	return DropZoneNone, false
}

func (a *App) viewDirDropOverlay(c *ui.Context, zone PreviewDropZone, kind dirDropOverlayKind) {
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
		labelKey = "dir.drop_split_left"
		arrow = "← "
	case DropZoneRight:
		ov.Right(6).Top(6).Bottom(6).WidthPercent(48)
		labelKey = "dir.drop_split_right"
		arrow = "→ "
	case DropZoneTop:
		ov.Left(6).Right(6).Top(6).HeightPercent(48)
		labelKey = "dir.drop_split_top"
		arrow = "↑ "
	case DropZoneBottom:
		ov.Left(6).Right(6).Bottom(6).HeightPercent(48)
		labelKey = "dir.drop_split_bottom"
		arrow = "↓ "
	default:
		ov.Left(6).Right(6).Top(6).Bottom(6)
		switch kind {
		case dirOverlayMoveTab:
			labelKey = "dir.drop_move_tab"
		case dirOverlayOpenSidebar:
			labelKey = "dir.drop_open_tab"
		default:
			labelKey = "dir.drop_open_tab"
		}
	}

	ov.Children(func() {
		ui.Box(c).Padding(6, 12).Radius(99).Background(p.BgElevated).Border(1, border).Children(func() {
			ui.Text(c, arrow+a.t(labelKey)).FontSize(12).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
		})
	})
}

package mainwin

import (
	"fmt"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type dirDropOverlayKind int

const (
	dirOverlaySplit dirDropOverlayKind = iota
	dirOverlayMoveTab
	dirOverlayOpenSidebar
)

type dirPanePos struct {
	topEdge  bool // touches the top edge of the workspace (enables DragWindow)
	topLeft  bool // top-leftmost leaf (hosts collapsed sidebar controls & macOS inset)
	topRight bool // top-rightmost leaf (hosts Win/Linux window buttons)
}

var (
	tabScrollAnim = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}

	splitMenuIconsOnce      sync.Once
	splitMenuVerticalIcon   *mygo.MenuIcon
	splitMenuHorizontalIcon *mygo.MenuIcon
)

func initSplitMenuIcons() {
	splitMenuIconsOnce.Do(func() {
		splitMenuVerticalIcon, _ = mygo.NewMenuIconSVG(theme.IconSplit, true)
		splitMenuHorizontalIcon, _ = mygo.NewMenuIconSVG(theme.IconSplitVertical, true)
	})
}

func menuIconSplitVertical() ui.MenuIcon {
	initSplitMenuIcons()
	if splitMenuVerticalIcon == nil {
		return nil
	}
	return splitMenuVerticalIcon
}

func menuIconSplitHorizontal() ui.MenuIcon {
	initSplitMenuIcons()
	if splitMenuHorizontalIcon == nil {
		return nil
	}
	return splitMenuHorizontalIcon
}

func (a *App) viewDirArea(c *ui.Context) {
	a.ensureDirTree()
	a.viewDirNode(c, a.dirRoot, dirPanePos{topEdge: true, topLeft: true, topRight: true})
}

func (a *App) viewDirNode(c *ui.Context, node *DirSplitNode, pos dirPanePos) {
	if node == nil {
		return
	}
	if node.isLeaf() {
		a.viewDirPaneLeaf(c, node.Pane, pos)
		return
	}
	if node.Axis == SplitHorizontal {
		firstPos := dirPanePos{topEdge: pos.topEdge, topLeft: pos.topLeft, topRight: false}
		secondPos := dirPanePos{topEdge: pos.topEdge, topLeft: false, topRight: pos.topRight}
		ui.SplitPercent(c.Key(fmt.Sprintf("dir-split:%d", node.ID)), &node.Ratio,
			func() { a.viewDirNode(c, node.First, firstPos) },
			func() { a.viewDirNode(c, node.Second, secondPos) },
		).Fill().SplitLimits(ui.SplitLimits{FirstMin: dirSplitMinWidth, SecondMin: dirSplitMinWidth}).SplitReset(50)
		return
	}
	firstPos := dirPanePos{topEdge: pos.topEdge, topLeft: pos.topLeft, topRight: pos.topRight}
	secondPos := dirPanePos{topEdge: false, topLeft: false, topRight: false}
	ui.SplitVerticalPercent(c.Key(fmt.Sprintf("dir-split:%d", node.ID)), &node.Ratio,
		func() { a.viewDirNode(c, node.First, firstPos) },
		func() { a.viewDirNode(c, node.Second, secondPos) },
	).Fill().SplitLimits(ui.SplitLimits{FirstMin: dirSplitMinHeight, SecondMin: dirSplitMinHeight}).SplitReset(50)
}

func (a *App) viewDirPaneLeaf(c *ui.Context, pane *DirPane, pos dirPanePos) {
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
			accentBar := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(2).Background(accentCol)
			if pos.topEdge {
				accentBar.DragWindow()
			}
		}

		// Per-pane Top Bar (keeps identical 42px chrome & tab pill style whether unsplit or split,
		// with independent right-side ViewMode / Vim / Preview controls per split region).
		a.viewDirPaneTopBar(c, pane, t, pos, leafCount)

		// The body extends under the floating top bar so file rows can scroll
		// through the header's bottom fade.
		if t != nil {
			a.ensureTabPreviewTree(t)
			sideMin := float32(240)
			mainMin := float32(280)
			if leafCount > 1 {
				sideMin = 180
				mainMin = 180
			}
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				a.viewCollapsibleSplit(c, collapsibleSplitConfig{
					key:         fmt.Sprintf("split:preview:%d", pane.ID),
					open:        t.ShowPreview,
					splitSecond: true,
					size:        &t.PreviewWidth,
					overshoot:   &t.previewDragOvershoot,
					sideMin:     sideMin,
					mainMin:     mainMin,
					resetSize:   defaultPreviewWidth,
				},
					func() { a.viewDirPaneContentWithDropZones(c, pane, t) },
					func() {
						ui.Box(c).Fill().PaddingTop(dirTopBarHeight).Children(func() {
							a.viewPreviewArea(c, t)
						})
					},
				)
			})
		}
	})
}

func (a *App) viewDirPaneTopBar(c *ui.Context, pane *DirPane, t *Tab, pos dirPanePos, leafCount int) {
	p := a.palette
	barH := float32(42)
	barTop := float32(0)
	if leafCount > 1 {
		barH = 40 // 2px top focus bar + 40px top bar = 42px total
		barTop = 2
	}

	wsPadLeft := float32(10)
	wsPadRight := float32(10)
	if pos.topLeft && a.isMacChrome() {
		wsPadLeft = 10 * a.sidebarOpenProgress
	}
	if pos.topRight && !a.isMacChrome() {
		wsPadRight = 8
	}

	topBar := ui.Row(c.Key(fmt.Sprintf("pane-topbar:%d", pane.ID))).
		Absolute().Top(barTop).Left(0).Right(0).Height(barH).
		Padding(0, wsPadRight, 0, wsPadLeft).AlignItems(ui.Center).ZIndex(20)
	if c.Preferences().ReduceTransparency {
		topBar.Background(p.BgCanvas)
	} else {
		topBar.Gradient(p.BgCanvas.Alpha(0.92), p.BgCanvas.Alpha(0.62), 180)
	}
	if pos.topEdge {
		topBar.DragWindow()
	}

	if _, over := ui.DragOver[DirTabDragPayload](topBar); over {
		topBar.Background(p.AccentInfoBg)
	}
	if _, over := ui.DragOver[SidebarDragPayload](topBar); over {
		topBar.Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DirTabDragPayload](topBar); ok {
		a.moveDirTabToPane(payload.PaneID, payload.TabID, pane.ID, -1)
	}
	if payload, ok := ui.Drop[SidebarDragPayload](topBar); ok {
		a.handleDropSidebarToPane(payload, pane.ID, DropZoneCenter)
	}

	topBar.Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(10).PassThrough().
			Material(glass.ScrollEdge{Background: p.BgCanvas})

		if pos.topLeft {
			a.viewCollapsedSidebarControls(c, wsPadLeft)
		}
		ui.Row(c.Key(fmt.Sprintf("pane-topbar-main:%d", pane.ID))).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
			a.viewDirTabStrip(c, pane, leafCount)

			minDragW := float32(48)
			if leafCount > 1 {
				minDragW = 16
			}
			spacer := ui.Box(c.Key(fmt.Sprintf("pane-topbar-spacer:%d", pane.ID))).Grow(1).MinWidth(minDragW).FillHeight()
			if pos.topEdge {
				// Keep top-edge drag handles purely DragWindow: calling Clicked() sets
				// flagClickable in mygo/ui, which suppresses native window dragging.
				spacer.DragWindow()
			} else if spacer.Clicked() {
				a.setActiveDirPane(pane.ID)
			}

			// Independent per-pane right-side controls: List / Grid / Tree, Vim, Toggle Preview
			if t != nil && t.DirAccess == nil {
				curMode := a.effectiveViewMode(t)
				segGrp := fmt.Sprintf("view-mode:%d", pane.ID)
				segShell := ui.Row(c).Shrink(0).Height(30).Padding(2).Radius(99).
					AlignItems(ui.Center).Gap(2)
				a.glassControl(segShell, c, false, false)
				segShell.Children(func() {
					if a.segIconBtn(c, segGrp, "list", theme.IconList, a.t("toolbar.list_view"), curMode == ViewList).Clicked() {
						a.markWindowInteracted()
						a.SetViewModeForTab(t, ViewList)
					}
					if a.segIconBtn(c, segGrp, "grid", theme.IconGrid, a.t("toolbar.grid_view"), curMode == ViewGrid).Clicked() {
						a.markWindowInteracted()
						a.SetViewModeForTab(t, ViewGrid)
					}
					if a.segIconBtn(c, segGrp, "tree", theme.IconTree, a.t("toolbar.tree_view"), curMode == ViewTree).Clicked() {
						a.markWindowInteracted()
						a.SetViewModeForTab(t, ViewTree)
					}
				})

				if a.pillToggle(c, a.t("toolbar.vim"), a.vimMode).Shrink(0).Clicked() {
					a.setActiveDirPane(pane.ID)
					a.vimMode = !a.vimMode
					a.saveConfigAsync()
				}
				previewIcon := theme.IconPreviewOff
				previewTip := a.t("toolbar.preview_auto_open")
				if t.AutoPreview {
					previewIcon = theme.IconPreview
					previewTip = a.t("toolbar.preview_close")
				}
				if a.previewEyeBtn(c.Key(fmt.Sprintf("toggle-preview:%d", pane.ID)), previewIcon, previewTip, t.AutoPreview).Shrink(0).Clicked() {
					a.setActiveDirPane(pane.ID)
					a.toggleTabAutoPreview(t)
				}
			}
			if pos.topRight && !a.isMacChrome() {
				a.viewWinLinuxControls(c)
			}
		})
	})
}

func (a *App) viewDirTabStrip(c *ui.Context, pane *DirPane, leafCount int) {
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
			leftBtn := ui.Box(c.Key("tabs-scroll-left")).Size(24, 24).Shrink(0).Radius(99).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Label(a.t("tabs.scroll_left")).Tooltip(a.t("tabs.scroll_left"))
			fg := p.TextSecondary
			if leftBtn.Hovered() {
				fg = p.TextPrimary
			}
			a.glassControl(leftBtn, c, false, true)
			leftBtn.Children(func() {
				ui.Icon(c, theme.IconBack).Size(12, 12).TextColor(fg)
			})
			if leftBtn.Clicked() {
				target := max(float32(0), pane.tabScroll.X-dirTabScrollStep)
				pane.tabScroll.ScrollTo(target, 0, tabScrollAnim)
			}
		}

		scrollEl := ui.ScrollHorizontal(c.Key(fmt.Sprintf("dir-tabs-scroll:%d", pane.ID))).
			MinWidth(0).Shrink(1).FillHeight().
			TrackScroll(&pane.tabScroll).Scrollbars(false).
			AlignItems(ui.Center).Gap(6)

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
			fadeBg := p.BgCanvas.Alpha(0.82)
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
					Height(30).Padding(0, 9, 0, 10).Gap(6).
					AlignItems(ui.Center).Radius(99).Cursor(ui.CursorPointer).
					Tooltip(a.dirTabTooltip(curTabItem)).
					Drag(DirTabDragPayload{PaneID: pane.ID, TabID: curTabItem.ID})

				if pane.scrollReqTabID == curTabItem.ID {
					el.ScrollIntoView(ui.ScrollIntoViewOptions{
						Inline:    ui.ScrollNearest,
						Animation: &tabScrollAnim,
					})
					pane.scrollReqTabID = 0
				}

				// Identical Tab styling whether unsplit or split
				targetFg := p.TextSecondary
				if active {
					targetFg = p.TextPrimary
				} else if el.Hovered() {
					targetFg = p.TextPrimary
				}
				fg := el.AnimateColor("fg", targetFg, hoverColorAnim)
				a.glassRow(el, c, active, el.Hovered())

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

				// Existing file drag-to-tab move/transfer + external OS drop + 500ms spring-load auto-switch
				if curTabItem.CategoryID == "" && curTabItem.Dir != "" {
					var tabHovered bool
					if payload, over := ui.DragOver[DragPayload](el); over {
						if a.canMovePayloadToTab(payload, curTabItem) || payload.HostID != curTabItem.HostID {
							tabHovered = true
						}
						if !(active && pane.ID == a.activeDirPaneID) && len(payload.Paths) > 0 {
							hoveredDragTab = curTabItem
							hoveredDragPaneID = pane.ID
						}
					}
					if el.FileDragOver() {
						tabHovered = true
						if !(active && pane.ID == a.activeDirPaneID) {
							hoveredDragTab = curTabItem
							hoveredDragPaneID = pane.ID
						}
					}
					if tabHovered {
						el.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
					}
					if payload, ok := ui.Drop[DragPayload](el); ok {
						dropPayload := payload
						dstHost := curTabItem.HostID
						dstDir := curTabItem.Dir
						if dropPayload.HostID == dstHost {
							if a.canMovePayloadToTab(dropPayload, curTabItem) {
								pendingTabOp = func() {
									a.initiateSameHostMove(dropPayload.HostID, dropPayload.Paths, dstDir)
								}
							}
						} else {
							pendingTabOp = func() {
								a.handleDropToDir(dropPayload, dstHost, dstDir)
							}
						}
					}
					if extFiles := el.DroppedFiles(); len(extFiles) > 0 {
						files := append([]string(nil), extFiles...)
						dstHost := curTabItem.HostID
						dstDir := curTabItem.Dir
						pendingTabOp = func() {
							a.handleExternalOSDropToDir(dstHost, dstDir, files)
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
					ui.Text(c, a.tabDisplayTitle(curTabItem)).FontSize(12.5).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
					if canClose {
						closeBtn := ui.Box(c.Key("close")).Padding(2).Shrink(0).Radius(99).Cursor(ui.CursorPointer).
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
					a.buildDirTabContextMenu(m, pane, curTabItem, idx, leafCount, canClose, &pendingTabOp)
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
			rightBtn := ui.Box(c.Key("tabs-scroll-right")).Size(24, 24).Shrink(0).Radius(99).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Label(a.t("tabs.scroll_right")).Tooltip(a.t("tabs.scroll_right"))
			fg := p.TextSecondary
			if rightBtn.Hovered() {
				fg = p.TextPrimary
			}
			a.glassControl(rightBtn, c, false, true)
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

func (a *App) buildDirTabContextMenu(m *ui.Menu, pane *DirPane, tab *Tab, idx int, leafCount int, canClose bool, pendingOp *func()) {
	canSplit := leafCount < maxDirPanes
	paneID, tabID := pane.ID, tab.ID
	if a.menuShortcut(m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()), shortcut.ActionSplitDirVertical).Disabled(!canSplit).Chosen() {
		*pendingOp = func() { a.splitDirTab(paneID, tabID, SplitHorizontal) }
	}
	if a.menuShortcut(m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()), shortcut.ActionSplitDirHorizontal).Disabled(!canSplit).Chosen() {
		*pendingOp = func() { a.splitDirTab(paneID, tabID, SplitVertical) }
	}
	m.Separator()
	if m.Item(a.t("menu.close_tab")).Disabled(!canClose).Chosen() {
		*pendingOp = func() { a.closeDirTab(paneID, tabID) }
	}
	if m.Item(a.t("menu.close_other_tabs")).Disabled(len(pane.Tabs) <= 1).Chosen() {
		*pendingOp = func() { a.closeOtherDirTabs(paneID, tabID) }
	}
	if m.Item(a.t("menu.close_tabs_right")).Disabled(idx >= len(pane.Tabs)-1).Chosen() {
		*pendingOp = func() { a.closeDirTabsToRight(paneID, tabID) }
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
	content := ui.Box(c.Key(fmt.Sprintf("dir-content:%d", pane.ID))).Fill().Clip()

	dragTab, hasTabOver := ui.DragOver[DirTabDragPayload](content)
	_, hasSidebarOver := ui.DragOver[SidebarDragPayload](content)
	fileDrag, hasFileOver := ui.DragOver[DragPayload](content)

	tabDrop, hasTabDrop := ui.Drop[DirTabDragPayload](content)
	sidebarDrop, hasSidebarDrop := ui.Drop[SidebarDragPayload](content)
	fileDrop, hasFileDrop := ui.Drop[DragPayload](content)

	px, py, ptrOver := content.PointerPosition()
	bounds := content.Bounds()
	inTopBar := ptrOver && py < dirTopBarHeight
	if inTopBar {
		ptrOver = false
	}

	activeZone := DropZoneNone
	overlayKind := dirOverlaySplit

	// 1. Directory Tab drag over pane (immediate split overlay at edges, move-tab at center of other panes)
	if hasTabOver && !inTopBar {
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
	if hasSidebarOver && !inTopBar {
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
	if hasTabDrop && !inTopBar {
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
	if hasSidebarDrop && !inTopBar {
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
	if hasFileOver && !inTopBar {
		a.observeFolderDragOver(c, dragState, fileDrag)
		if !dragState.folderReady && t.CategoryID == "" {
			dragState.moveOverBody = true
		}
	}
	if hasFileDrop && !inTopBar {
		if splitZone, ok := a.consumeFolderSplitDrop(pane.ID, fileDrop); ok {
			a.handleDropFolderToSplitPane(fileDrop, pane.ID, splitZone)
		} else if t.CategoryID == "" {
			a.handleDropToDir(fileDrop, t.HostID, t.Dir)
		}
	}

	// External OS file drops onto directory pane
	if t.CategoryID == "" {
		if !inTopBar && content.FileDragOver() {
			dragState.moveOverBody = true
		}
		if extFiles := content.DroppedFiles(); !inTopBar && len(extFiles) > 0 {
			a.handleExternalOSDrop(t, extFiles)
		}
	}

	content.Children(func() {
		a.viewFilePane(c, t, dragState)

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

package mainwin

import (
	"fmt"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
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
	tabScrollAnim            = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	tabScrollArrowTransition = ui.ElementTransition{
		Duration:     120 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 100 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
	}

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
			accentBar := ui.Box(c).FillWidth().Height(2).Background(accentCol)
			if pos.topEdge {
				accentBar.DragWindow()
			}
		}

		// Per-pane feature bar: navigation, tabs, view mode, more and search.
		ui.Box(c.Key(fmt.Sprintf("dir-pane-body:%d", pane.ID))).Grow(1).FillWidth().Children(func() {
			if t != nil {
				a.ensureTabPreviewTree(t)
				sideMin, mainMin := a.previewSplitBoundsForTab(t, leafCount)
				galleryActive := a.isGalleryActive(t)
				a.viewCollapsibleSplit(c, collapsibleSplitConfig{
					key:            fmt.Sprintf("split:preview:%d", pane.ID),
					open:           t.ShowPreview || galleryActive || t.Onboarding,
					splitSecond:    true,
					size:           &t.PreviewWidth,
					overshoot:      &t.previewDragOvershoot,
					sideMin:        sideMin,
					mainMin:        mainMin,
					resetSize:      defaultPreviewWidth,
					hideDivider:    true,
					handleTopInset: dirPaneTabsHeaderHeight,
					syncAdaptive: func(total float32, settledOpen bool) bool {
						return a.syncTabPreviewSplitFrame(t, total, settledOpen)
					},
					onProgress: func(st collapsibleSplitState) {
						if t.lastDirPaneWidth > 0 {
							t.curMainPaneWidth = max(t.lastDirPaneWidth-st.Span, 0)
						}
						t.previewTargetSpan = st.TargetSpan
						t.previewAnimating = st.Animating
						t.previewAnim = st.Anim
					},
					onWidthSettled: func() {
						t.previewWidthAnimating = false
					},
					onManualResize: func() {
						t.PreviewWidthManual = true
						t.previewWidthAnimating = false
					},
					onReset: func(total float32) float32 {
						return a.resetTabPreviewWidthAdaptive(t, total)
					},
				},
					func() {
						if t.Onboarding {
							a.viewOnboarding(c, pane, t)
							return
						}
						a.viewDirPaneContentWithDropZones(c, pane, t)
					},
					func() {
						if a.isGalleryActive(t) {
							a.viewGalleryMetaArea(c, t)
							return
						}
						a.viewPreviewArea(c, t)
					},
				)
			}
			if !a.usesWorkspaceDevTopBar() {
				a.viewBrowserTopBar(c, pane, t, pos, leafCount)
			}
		})
	})
}

func (a *App) viewDirPaneTopBar(c *ui.Context, pane *DirPane, t *Tab, pos dirPanePos, leafCount int) {
	p := a.palette

	wsPadLeft := dirPaneFeatureInset
	wsPadRight := dirPaneFeatureInset
	if pos.topLeft && a.isMacChrome() {
		wsPadLeft = dirPaneFeatureInset * a.sidebarOpenProgress
	}
	if pos.topRight && !a.isMacChrome() {
		wsPadRight = dirPaneFeatureInset
	}

	headerKey := fmt.Sprintf("pane-header:%d", pane.ID)
	header := ui.Box(c.Key(headerKey)).
		Absolute().Top(0).Left(0).Right(0).Height(dirPaneTabsHeaderHeight).
		PassThrough().ZIndex(2)
	header.Children(func() {
		var navEl, rightEl ui.Element
		a.dirHeaderGlassBackground(c, headerKey, dirPaneTabsHeaderHeight+dirPaneGlassFadeTail)
		topBar := ui.Row(c.Key(fmt.Sprintf("pane-topbar:%d", pane.ID))).
			Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(dirPaneTabsTopPad, wsPadRight, dirPaneFeatureBottomPad, wsPadLeft).AlignItems(ui.Center)
		if pos.topEdge {
			topBar.DragWindow()
		}

		if dragTab, over := ui.DragOver[DirTabDragPayload](topBar); over && dragTab.PaneID != pane.ID {
			topBar.Background(p.AccentInfoBg)
		}
		if _, over := ui.DragOver[SidebarDragPayload](topBar); over {
			topBar.Background(p.AccentInfoBg)
		}
		if filePayload, over := ui.DragOver[DragPayload](topBar); over && filePayload.IsDir && len(filePayload.Paths) == 1 {
			topBar.Background(p.AccentInfoBg)
		}
		if payload, ok := ui.Drop[DirTabDragPayload](topBar); ok && payload.PaneID != pane.ID {
			a.moveDirTabToPane(payload.PaneID, payload.TabID, pane.ID, -1)
		}
		if payload, ok := ui.Drop[SidebarDragPayload](topBar); ok {
			a.handleDropSidebarToPane(payload, pane.ID, DropZoneCenter)
		}
		if filePayload, ok := ui.Drop[DragPayload](topBar); ok && filePayload.IsDir && len(filePayload.Paths) == 1 {
			a.openFolderPayloadAsTabInPane(filePayload, pane.ID)
		}

		topBar.Children(func() {
			if pos.topLeft {
				a.viewCollapsedSidebarControls(c, wsPadLeft)
			}
			ui.Row(c.Key(fmt.Sprintf("pane-topbar-main:%d", pane.ID))).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(dirPaneFeatureGap).Children(func() {
				if t != nil {
					navEl = a.viewFeatureNavGroup(c, t)
				}

				if pane.featureExpandedTabID != 0 {
					if cur := pane.activeTab(); cur == nil || cur.ID != pane.featureExpandedTabID || !a.tabSupportsPathEdit(cur) {
						a.collapseFeatureTab(pane)
					}
				}

				centerEl := ui.Row(c.Key(fmt.Sprintf("pane-topbar-center:%d", pane.ID))).
					Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center)

				hasExpanded := pane.featureExpandedTabID != 0
				expandTarget := float32(0)
				expandAnim := dirPaneFeatureCollapseAnim
				if hasExpanded {
					expandTarget = 1
					expandAnim = dirPaneFeatureExpandAnim
				}
				expandProgress := centerEl.AnimateTo("feature-expand", expandTarget, expandAnim)
				expandSettled := centerEl.Settled("feature-expand")
				contentAlpha := centerEl.AnimateTo("feature-expand-content", boolToFloat32(hasExpanded), dirPaneFeatureContentAnim)
				if !hasExpanded && expandSettled {
					pane.featureMorphTabID = 0
				}
				_, morphTab := pane.findTabByID(pane.featureMorphTabID)
				if morphTab == nil {
					pane.featureMorphTabID = 0
				}
				centerBounds := centerEl.Bounds()
				morphActive := morphTab != nil && (hasExpanded || !expandSettled) && centerBounds.W > 0

				if morphActive {
					// Lock tab-strip scroll position while expanded or collapsing so the
					// capsule always returns to the tab's exact resting position.
					pane.tabScroll.X = pane.featureExpandScrollX
				}

				centerEl.Children(func() {
					baseOpacity := float32(1)
					if morphActive {
						baseOpacity = clamp01(1 - expandProgress*1.45)
					}
					var hiddenTabID uint64
					if morphActive {
						hiddenTabID = morphTab.ID
					}

					baseRow := ui.Row(c.Key(fmt.Sprintf("pane-topbar-center-base:%d", pane.ID))).
						Fill().AlignItems(ui.Center).Gap(dirPaneFeatureGap)
					if baseOpacity < 1 {
						baseRow.Opacity(baseOpacity)
					}
					baseRow.Children(func() {
						a.viewDirTabStrip(c, pane, topBar, leafCount, hiddenTabID, morphActive, hasExpanded)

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
					})

					if morphActive {
						if hasExpanded {
							// Intercept stray pointer/wheel events over the faded tab strip
							// so scrolling and background tab clicks are disabled while expanded.
							ui.Box(c.Key(fmt.Sprintf("feature-expand-scrim:%d", pane.ID))).
								Absolute().Top(0).Left(0).Right(0).Bottom(0)
						}
						a.viewFeatureMorphCapsule(c, pane, morphTab, centerBounds, expandProgress, contentAlpha, hasExpanded)
					}
				})

				rightEl = a.viewFeatureRightControls(c, pane, t)
				if pos.topRight && !a.isMacChrome() {
					a.viewWinLinuxControls(c)
				}

				if b := centerEl.Bounds(); b.W > 0 {
					pane.featureExpandLeft = b.X
					pane.featureExpandRight = b.X + b.W
				}
			})
		})

		headerRect := header.Bounds()
		if pane.featureExpandRight <= pane.featureExpandLeft {
			pane.featureExpandLeft = headerRect.X + wsPadLeft
			pane.featureExpandRight = headerRect.X + headerRect.W - wsPadRight
			if navEl.Valid() {
				if b := navEl.Bounds(); b.W > 0 {
					pane.featureExpandLeft = b.X + b.W + dirPaneFeatureGap
				}
			}
			if rightEl.Valid() {
				if b := rightEl.Bounds(); b.W > 0 {
					pane.featureExpandRight = b.X - dirPaneFeatureGap
				}
			}
		}
	})
}

func (a *App) dirTabIcon(t *Tab) *ui.SVG {
	if t != nil && t.CategoryID == "" && t.HostID == provider.LocalHostID {
		dir := a.tabDisplayDir(t)
		if a.isTrashDir(t.HostID, dir) {
			return theme.IconTrash
		}
		if vol, ok := a.macVolumeForDir(t.HostID, dir); ok {
			if vol.Kind == macVolumeOptical {
				return theme.IconDisc
			}
			return theme.IconHardDrive
		}
		if a.icloudActive() && cleanPathForHost(t.HostID, dir) == cleanPathForHost(t.HostID, a.icloudRootDir()) {
			return theme.IconCloud
		}
	}
	return theme.IconFolder
}

func (a *App) viewFeatureMorphCapsule(c *ui.Context, pane *DirPane, morphTab *Tab, centerBounds ui.Rect, expandProgress, contentAlpha float32, expanded bool) {
	p := a.palette
	startRect := morphTab.featureTabBounds
	if startRect.W <= 0 || startRect.H <= 0 {
		startRect = centerBounds
	}
	morphRect := featureExpandedRect(startRect, centerBounds, expandProgress)
	localLeft := morphRect.X - centerBounds.X
	canClose := a.totalTabCount() > 1

	el := ui.Row(c.Key(fmt.Sprintf("dir-tab-morph:%d", pane.ID))).
		Absolute().Top(0).Left(localLeft).Width(morphRect.W).Height(topbarTabHeight).
		Padding(0, 9, 0, 11).Gap(6).
		AlignItems(ui.Center).Radius(99).Clip().Cursor(ui.CursorPointer).
		Role(ui.RoleGroup).Label(a.tabDisplayTitle(morphTab))

	hovered := el.Hovered()
	tabMat, useTabGlass := topbarTabGlassMaterialFor(p, true, hovered)
	el = a.styleTopbarGlassSurface(c, el, topbarTabSurfaceFor(p, c.Preferences(), true, hovered), tabMat, useTabGlass)
	wsIcon, wsColorKey, isWS := a.tabWorkspaceInfo(morphTab)
	if isWS {
		if accentCol, hasColor := a.workspaceAccentColor(wsColorKey); hasColor {
			el.Border(1, accentCol.Alpha(0.45))
		}
	}
	fg := p.TextPrimary

	el.Children(func() {
		if isWS {
			a.viewWorkspaceIcon(c, wsIcon, 14)
		} else {
			ui.Icon(c, a.dirTabIcon(morphTab)).Size(13, 13).Shrink(0).TextColor(fg)
		}
		if expanded {
			content := ui.Row(c.Key(fmt.Sprintf("feature-content-expanded:%d", morphTab.ID))).
				Grow(1).MinWidth(0).Height(topbarTabHeight).
				AlignItems(ui.Center).
				Transition(featureExpandedContentTransition)
			if contentAlpha < 1 {
				content.Opacity(contentAlpha)
			}
			content.Children(func() {
				if morphTab.PathEditing {
					a.viewFeaturePathInput(c, morphTab)
				} else {
					a.viewFeatureBreadcrumbs(c, morphTab)
				}
			})
			if !pane.featureExpandedAt.IsZero() && c.Now().Sub(pane.featureExpandedAt) < dirPaneFeatureShield {
				if a.tabSupportsPathEdit(morphTab) {
					shield := ui.Box(c.Key(fmt.Sprintf("feature-expanded-shield:%d", morphTab.ID))).
						Absolute().Top(0).Left(0).Right(0).Bottom(0).
						Radius(99).Cursor(ui.CursorText).
						Role(ui.RoleButton).Label(a.t("pane.click_edit_strip"))
					a.glassTooltip(c, shield, a.t("pane.click_edit_strip"))
					if shield.Clicked() {
						a.focusPaneForTab(morphTab)
						a.startPathEdit(morphTab)
					}
				}
				c.After(dirPaneFeatureShield)
			}
			return
		}
		collapsed := ui.Row(c.Key(fmt.Sprintf("feature-content-collapsed:%d", morphTab.ID))).
			Grow(1).MinWidth(0).Height(topbarTabHeight).
			AlignItems(ui.Center).Gap(6).
			Transition(featureCollapsedContentTransition)
		if collapsedAlpha := 1 - contentAlpha; collapsedAlpha < 1 {
			collapsed.Opacity(collapsedAlpha)
		}
		collapsed.Children(func() {
			ui.Text(c, a.tabDisplayTitle(morphTab)).FontSize(12.5).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
			if canClose {
				a.topbarTabCloseButton(c)
			}
		})
	})

	if expanded {
		if a.tabSupportsPathEdit(morphTab) && el.DoubleClicked() {
			a.focusPaneForTab(morphTab)
			a.startPathEdit(morphTab)
		}
		if el.PressedOutside() {
			if morphTab.PathEditing {
				a.cancelPathEdit(morphTab)
			}
			a.collapseFeatureTab(pane)
		}
	} else if el.Clicked() {
		a.focusPaneForTab(morphTab)
		a.expandFeatureTab(pane, morphTab, c.Now())
	}
}

func (a *App) viewDirTabStrip(c *ui.Context, pane *DirPane, topBar ui.Element, leafCount int, hiddenTabID uint64, scrollLocked, hideBaseRoles bool) {
	p := a.palette
	hasLeft, hasRight := dirTabOverflowState(pane.tabScroll)
	canClose := a.totalTabCount() > 1

	var hoveredDragTab *Tab
	var hoveredDragPaneID uint64
	var pendingTabOp func()

	group := ui.Row(c.Key(fmt.Sprintf("dir-tabs-group:%d", pane.ID))).
		MinWidth(0).Shrink(1).FillHeight().AlignItems(ui.Center).Gap(4)

	group.Children(func() {
		// Keep the horizontal scroll strip's bounds completely invariant across
		// overflow boundaries by overlaying bare chevron icons on its masked edges,
		// preventing any layout jump when reaching the far left or far right.
		scrollWrap := ui.Row(c.Key(fmt.Sprintf("dir-tabs-scroll-wrap:%d", pane.ID))).
			MinWidth(0).Shrink(1).FillHeight().AlignItems(ui.Center)

		scrollWrap.Children(func() {
			scrollEl := ui.ScrollHorizontal(c.Key(fmt.Sprintf("dir-tabs-scroll:%d", pane.ID))).
				MinWidth(0).Shrink(1).FillHeight().
				TrackScroll(&pane.tabScroll).Scrollbars(false).
				AlignItems(ui.Center)

			if filePayload, over := ui.DragOver[DragPayload](scrollEl); over && filePayload.IsDir && len(filePayload.Paths) == 1 {
				scrollEl.Background(p.AccentInfoBg).Radius(8)
			}
			if dropTab, ok := ui.Drop[DirTabDragPayload](scrollEl); ok && dropTab.PaneID != pane.ID {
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
			if filePayload, ok := ui.Drop[DragPayload](scrollEl); ok && filePayload.IsDir && len(filePayload.Paths) == 1 {
				payload, dstPaneID := filePayload, pane.ID
				pendingTabOp = func() {
					a.openFolderPayloadAsTabInPane(payload, dstPaneID)
				}
			}

			if (hasLeft || hasRight) && scrollEl.Bounds().W > 1 {
				w := scrollEl.Bounds().W
				solid := min(dirTabFadeSolidWidth, w*0.25) / w
				feather := min(dirTabFadeWidth, w*0.45) / w
				opaque := ui.RGB(0, 0, 0)
				var stops []ui.GradientStop
				if hasLeft {
					stops = append(stops,
						ui.GradientStop{Color: ui.Transparent, At: 0},
						ui.GradientStop{Color: ui.Transparent, At: solid},
						ui.GradientStop{Color: opaque, At: feather},
					)
				} else {
					stops = append(stops, ui.GradientStop{Color: opaque, At: 0})
				}
				if hasRight {
					stops = append(stops,
						ui.GradientStop{Color: opaque, At: 1 - feather},
						ui.GradientStop{Color: ui.Transparent, At: 1 - solid},
						ui.GradientStop{Color: ui.Transparent, At: 1},
					)
				} else {
					stops = append(stops, ui.GradientStop{Color: opaque, At: 1})
				}
				scrollEl.MaskLinearGradient(ui.LinearGradient{Angle: 90, Stops: stops})
			}

			scrollEl.Children(func() {
				canReorderTabs := len(pane.Tabs) > 1
				if canReorderTabs {
					pane.tabDrag.beginFrame(c, pane.Tabs)
				}
				var (
					releasedTabID      uint64
					releasedTabVisualX float32
				)

				motion := pane.tabMotion.beginFrame(pane.Tabs, c.Now())
				liveByID := make(map[uint64]*Tab, len(pane.Tabs))
				for _, tab := range pane.Tabs {
					if tab != nil {
						liveByID[tab.ID] = tab
					}
				}
				nextSnaps := make(map[uint64]dirTabVisualSnap, len(pane.Tabs))
				prevLiveSeen := false
				prevWasGhost := false
				var prevGhostP float32
				leadingFreshGap := false
				var leadingFreshP float32
				idx := -1

				for slotIdx, slot := range motion.slots {
					if slot.ghost != nil {
						closeP := a.viewDirTabExitGhost(c, pane.ID, slot.ghost, slotIdx == 0)
						prevWasGhost = true
						prevGhostP = clamp01(closeP)
						continue
					}
					curTabItem := liveByID[slot.id]
					if curTabItem == nil {
						continue
					}
					idx++
					active := idx == pane.ActiveIdx
					isMorphSource := hiddenTabID != 0 && hiddenTabID == curTabItem.ID
					freshNow := motion.fresh[curTabItem.ID]
					title := a.tabDisplayTitle(curTabItem)
					icon := a.dirTabIcon(curTabItem)
					wsIcon, wsColorKey, isWS := a.tabWorkspaceInfo(curTabItem)
					targetW := dirTabTargetWidth(c, title, canClose)

					el := ui.Row(c.Key(fmt.Sprintf("dir-tab:%d", curTabItem.ID))).
						Height(topbarTabHeight).Shrink(0).MinWidth(0).AlignItems(ui.Center).
						Radius(99).Clip().Cursor(ui.CursorPointer).
						Drag(DirTabDragPayload{PaneID: pane.ID, TabID: curTabItem.ID})
					if isMorphSource {
						el.Opacity(0)
					} else if !hideBaseRoles {
						el.Role(ui.RoleGroup).Label(title)
						a.glassTooltip(c, el, a.dirTabTooltip(curTabItem))
					}

					if freshNow {
						el.Jump("tab-width", 0)
						el.Jump("tab-content", 0)
					}
					width := max(float32(0), el.AnimateTo("tab-width", targetW, dirTabWidthAnim))
					contentAnim := dirTabContentAnim
					if c.Preferences().ReduceMotion {
						contentAnim = dirTabContentReduceAnim
					}
					contentP := clamp01(el.AnimateTo("tab-content", 1, contentAnim))

					gapBefore := dirPaneFeatureGap
					if slotIdx == 0 {
						gapBefore = 0
						if freshNow && targetW > 0 {
							leadingFreshGap = true
							leadingFreshP = clamp01(width / targetW)
						}
					} else if freshNow {
						ratio := float32(1)
						if targetW > 0 {
							ratio = clamp01(width / targetW)
						}
						gapBefore *= ratio
					} else if leadingFreshGap {
						gapBefore *= leadingFreshP
						leadingFreshGap = false
					} else if !prevLiveSeen && prevWasGhost {
						gapBefore *= clamp01(prevGhostP)
					}
					el.Width(width).MarginLeft(gapBefore)
					prevLiveSeen = true
					prevWasGhost = false

					hovered := !isMorphSource && el.Hovered()
					hoverTarget := float32(0)
					if hovered && !active {
						hoverTarget = 1
					}
					hoverP := clamp01(el.AnimateTo("tab-hover", hoverTarget, dirTabHoverAnim))

					activeTarget := float32(0)
					if active {
						activeTarget = 1
					}
					activeAnim := dirTabActiveOutAnim
					if active {
						activeAnim = dirTabActiveInAnim
						if !freshNow && motion.hasGhosts {
							if prev, ok := pane.tabMotion.snaps[curTabItem.ID]; ok && !prev.active {
								activeAnim = dirTabActiveHandoffAnim
								if c.Preferences().ReduceMotion {
									activeAnim = dirTabActiveHandoffReduceAnim
								}
							}
						}
					}
					activeP := clamp01(el.AnimateTo("tab-active", activeTarget, activeAnim))

					style := a.dirTabCapsuleStyle(c, activeP, hoverP, 1, clamp01(width/14))
					applyDirTabCapsule(el, style)
					if isWS {
						if accentCol, hasColor := a.workspaceAccentColor(wsColorKey); hasColor {
							el.Border(1, accentCol.Alpha(0.45))
						}
					}

					if canReorderTabs {
						lb := el.LayoutBounds()
						pane.tabDrag.recordLayout(curTabItem.ID, lb)

						if el.Pressed() && !el.Dragging() {
							pxTop, pyTop, _ := topBar.PointerPosition()
							ptrWinX, _ := topBar.LocalToWindow(pxTop, pyTop)
							pane.tabDrag.pressTabID = curTabItem.ID
							pane.tabDrag.pressWindowX = ptrWinX
						}

						if el.Dragging() {
							pxTop, pyTop, _ := topBar.PointerPosition()
							ptrWinX, ptrWinY := topBar.LocalToWindow(pxTop, pyTop)
							sb := scrollEl.Bounds()
							inTabBarY := sb.H <= 0 || (ptrWinY >= sb.Y-40 && ptrWinY <= sb.Y+sb.H+40)
							inTabBarX := sb.W <= 0 || (ptrWinX >= sb.X-24 && ptrWinX <= sb.X+sb.W+24)
							if inTabBarY && inTabBarX {
								if !pane.tabDrag.active || pane.tabDrag.tabID != curTabItem.ID {
									pane.tabDrag.active = true
									pane.tabDrag.tabID = curTabItem.ID
									pane.tabDrag.startIdx = idx
									if pane.tabDrag.pressTabID != curTabItem.ID {
										pane.tabDrag.pressTabID = curTabItem.ID
										if eb := el.Bounds(); eb.W > 0 {
											pane.tabDrag.pressWindowX = eb.X + eb.W/2
										} else {
											pane.tabDrag.pressWindowX = ptrWinX
										}
									}
								}
								if lb.W > 0 {
									pane.tabDrag.draggedWidth = lb.W
								}
								minX := -float32(idx) * dirTabMaxWidth
								maxX := float32(len(pane.Tabs)-1-idx) * dirTabMaxWidth
								if lb.W > 0 {
									if firstR := pane.tabDrag.layoutRects[pane.Tabs[0].ID]; firstR.W > 0 {
										minX = firstR.X - lb.X
									}
									if lastR := pane.tabDrag.layoutRects[pane.Tabs[len(pane.Tabs)-1].ID]; lastR.W > 0 {
										maxX = (lastR.X + lastR.W) - (lb.X + lb.W)
									}
								}
								if minX > 0 {
									minX = 0
								}
								if maxX < 0 {
									maxX = 0
								}
								draggedX := rubberbandAxis(ptrWinX-pane.tabDrag.pressWindowX, minX, maxX)
								pane.tabDrag.lastDraggedX = draggedX
								pane.tabDrag.targetIdx = pane.tabDrag.targetIndexForDrag(pane.Tabs, idx, draggedX)
								liftScale := el.AnimateTo("tab-drag-scale", 1.02, favDragLiftAnim)
								el.ZIndex(10).
									Translate(draggedX, 0).
									Scale(liftScale, liftScale).
									Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.22)).
									Cursor(ui.CursorGrabbing)
							} else {
								el.AnimateTo("tab-drag-scale", 1.0, favDragLiftAnim)
								if pane.tabDrag.active && pane.tabDrag.tabID == curTabItem.ID {
									pane.tabDrag.targetIdx = idx
									pane.tabDrag.lastDraggedX = 0
								}
							}
						} else {
							el.AnimateTo("tab-drag-scale", 1.0, favDragLiftAnim)
							if pane.tabDrag.active && pane.tabDrag.tabID == curTabItem.ID {
								releasedTabID = curTabItem.ID
								releasedTabVisualX = pane.tabDrag.lastDraggedX
							} else {
								targetShift := pane.tabDrag.siblingTargetShift(idx, dirPaneFeatureGap)
								if shiftX := pane.tabDrag.stepSlotAnim(c, curTabItem.ID, targetShift); shiftX != 0 {
									el.Translate(shiftX, 0)
								}
							}
						}
					}

					if !el.Pressed() || curTabItem.featureTabBounds.W <= 0 {
						if b := el.Bounds(); b.W > 0 && b.H > 0 {
							curTabItem.featureTabBounds = b
						}
					}
					targetFg := p.TextSecondary
					if active || hovered {
						targetFg = p.TextPrimary
					}
					fg := el.AnimateColor("tab-fg", targetFg, hoverColorAnim)

					// Cross-pane tab drop on pill (same-pane reorder uses live slot-claiming animation above)
					insertSide := 0
					if dragTab, over := ui.DragOver[DirTabDragPayload](el); over && dragTab.PaneID != pane.ID {
						px, _, ptrOver := el.PointerPosition()
						b := el.Bounds()
						if ptrOver && b.W > 0 && px >= b.W/2 {
							insertSide = 1
						} else {
							insertSide = -1
						}
						el.Background(p.AccentInfoBg)
					}
					el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
						if insertSide == 0 {
							return
						}
						x := r.X
						if insertSide > 0 {
							x = r.X + r.W - 2
						}
						pt.Fill(ui.Rect{X: x, Y: r.Y + 4, W: 2, H: r.H - 8}, p.AccentInfo, 1)
					})
					if dropTab, ok := ui.Drop[DirTabDragPayload](el); ok && dropTab.PaneID != pane.ID {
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
								if dropPayload.CopyOnly {
									pendingTabOp = func() {
										a.handleDropToDir(dropPayload, dstHost, dstDir)
									}
								} else if a.canMovePayloadToTab(dropPayload, curTabItem) {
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
						a.dirTabCapsuleLayers(c, style)
						content := ui.Row(c.Key("tab-content")).
							Width(targetW).Height(topbarTabHeight).
							Padding(0, 10, 0, 12).Gap(7).Shrink(0).AlignItems(ui.Center).
							ZIndex(1).Opacity(contentP)
						if contentX := -dirTabFadeShift * (1 - contentP); contentX != 0 {
							content.Translate(contentX, 0)
						}
						if !scrollLocked && pane.scrollReqTabID == curTabItem.ID {
							if !motion.hasGhosts && el.Settled("tab-width") {
								content.ScrollIntoView(ui.ScrollIntoViewOptions{
									Inline:    ui.ScrollNearest,
									Animation: &tabScrollAnim,
								})
								pane.scrollReqTabID = 0
							} else {
								// Keep frames coming so the deferred reveal runs once the
								// tab has its final width and closing ghosts are gone.
								c.AnimationFrame()
							}
						}
						content.Children(func() {
							if isWS {
								a.viewWorkspaceIcon(c, wsIcon, 14)
							} else {
								dirTabIconElement(c, icon, fg, 14)
							}
							ui.Text(c, title).FontSize(13).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
							if canClose {
								closeBtn := a.topbarTabCloseButton(c)
								if closeBtn.Clicked() {
									paneID, tabID := pane.ID, curTabItem.ID
									pendingTabOp = func() {
										a.closeDirTab(paneID, tabID)
									}
								}
							}
						})
					})

					el.PopoverMenu(func(m *ui.Menu) {
						a.buildDirTabContextMenu(m, pane, curTabItem, idx, leafCount, canClose, &pendingTabOp)
					}, a.contextMenuOptions())

					if !scrollLocked {
						if active {
							if a.tabSupportsPathEdit(curTabItem) && el.DoubleClicked() {
								a.focusPaneForTab(curTabItem)
								a.ensureFeatureTabExpanded(pane, curTabItem)
								a.startPathEdit(curTabItem)
							} else if el.Clicked() {
								a.focusPaneForTab(curTabItem)
								if a.tabSupportsPathEdit(curTabItem) && pane.featureExpandedTabID != curTabItem.ID {
									a.expandFeatureTab(pane, curTabItem, c.Now())
								}
							}
						} else if el.Clicked() {
							paneID, tabIdx := pane.ID, idx
							pendingTabOp = func() {
								a.switchDirTab(paneID, tabIdx)
							}
						}
					}
					nextSnaps[curTabItem.ID] = dirTabVisualSnap{
						title:    title,
						icon:     icon,
						fg:       fg,
						width:    width,
						targetW:  targetW,
						active:   active,
						activeP:  activeP,
						hoverP:   hoverP,
						contentP: contentP,
						canClose: canClose,
					}
				}
				pane.tabMotion.endFrame(nextSnaps)
				if canReorderTabs && releasedTabID != 0 {
					targetIdx := pane.tabDrag.targetIdx
					startIdx := pane.tabDrag.startIdx
					pane.tabDrag.active = false
					pane.tabDrag.tabID = 0
					pane.tabDrag.pressTabID = 0
					pane.tabDrag.lastDraggedX = 0
					if targetIdx != startIdx {
						insertIdx := targetIdx
						if targetIdx > startIdx {
							insertIdx = targetIdx + 1
						}
						oldTabs := append([]*Tab(nil), pane.Tabs...)
						paneID, tabID := pane.ID, releasedTabID
						pendingTabOp = func() {
							a.reorderDirTab(paneID, startIdx, insertIdx)
							a.setActiveDirPane(paneID)
							pane.tabDrag.seedReorderTransition(oldTabs, pane.Tabs, tabID, releasedTabVisualX, dirPaneFeatureGap)
							c.AnimationFrame()
						}
					} else if releasedTabVisualX != 0 {
						pane.tabDrag.seedReturnToOrigin(releasedTabID, releasedTabVisualX)
						c.AnimationFrame()
					}
				}
			})

			if hasLeft {
				leftBtn := a.topbarTabScrollIconButton(c, fmt.Sprintf("tabs-scroll-left:%d", pane.ID), theme.IconBack, a.t("tabs.scroll_left"), hideBaseRoles).
					Absolute().Left(0).Top(0).
					Transition(tabScrollArrowTransition)
				if !scrollLocked && leftBtn.Clicked() {
					target := max(float32(0), pane.tabScroll.X-dirTabScrollStep)
					pane.tabScroll.ScrollTo(target, 0, tabScrollAnim)
				}
			}
			if hasRight {
				rightBtn := a.topbarTabScrollIconButton(c, fmt.Sprintf("tabs-scroll-right:%d", pane.ID), theme.IconForward, a.t("tabs.scroll_right"), hideBaseRoles).
					Absolute().Right(0).Top(0).
					Transition(tabScrollArrowTransition)
				if !scrollLocked && rightBtn.Clicked() {
					target := min(pane.tabScroll.MaxX, pane.tabScroll.X+dirTabScrollStep)
					pane.tabScroll.ScrollTo(target, 0, tabScrollAnim)
				}
			}
		})

		newTabBtn := a.topbarCircleButton(c, fmt.Sprintf("new-tab:%d", pane.ID), theme.IconPlus, a.t("toolbar.new_tab"), 14, topbarButtonDefault)
		if !scrollLocked && newTabBtn.Clicked() {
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
	if dir := a.tabDisplayDir(t); dir != "" {
		return a.compactDisplayPath(t.HostID, dir)
	}
	return a.tabDisplayTitle(t)
}

func (a *App) buildDirTabContextMenu(m *ui.Menu, pane *DirPane, tab *Tab, idx int, leafCount int, canClose bool, pendingOp *func()) {
	canSplit := leafCount < maxDirPanes
	paneID, tabID := pane.ID, tab.ID
	if target, ok := a.windowTargetForTab(tab); ok && a.appendOpenInNewWindowItem(m, target) {
		m.Separator()
	}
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

	// 3. Single-folder DragPayload directly over pane body (300ms edge hover -> split; else file move).
	// Gallery mode never edge-splits from a file drag: drops always go into the current directory.
	if a.isGalleryActive(t) {
		if hasFileOver && t.CategoryID == "" {
			dragState.moveOverBody = true
		}
		if hasFileDrop && t.CategoryID == "" {
			a.handleDropToDir(fileDrop, t.HostID, t.Dir)
		}
	} else {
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

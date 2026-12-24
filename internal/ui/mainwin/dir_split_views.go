package mainwin

import (
	"fmt"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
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
					open:           t.ShowPreview || galleryActive,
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
					func() { a.viewDirPaneContentWithDropZones(c, pane, t) },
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
				a.viewDirPaneTopBar(c, pane, t, pos, leafCount)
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
	fg := p.TextPrimary

	el.Children(func() {
		ui.Icon(c, a.dirTabIcon(morphTab)).Size(13, 13).Shrink(0).TextColor(fg)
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

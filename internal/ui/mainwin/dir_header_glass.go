package mainwin

import (
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	// dirPaneFeatureInset is the feature bar's outer inset. It matches
	// filePaneEdgeInset so the bar's leftmost and rightmost controls
	// share one vertical line with the file list below, and the bar's
	// top padding uses the same value. The bottom padding is a third
	// smaller (inset * 2/3) so the bar sits closer to the list below.
	dirPaneFeatureInset     float32 = filePaneEdgeInset
	dirPaneFeatureBottomPad float32 = dirPaneFeatureInset * 2 / 3
	dirPaneTabsHeaderHeight float32 = topbarControlSize + dirPaneFeatureInset + dirPaneFeatureBottomPad
	dirPaneTabsTopPad       float32 = dirPaneFeatureInset
	fileListHeaderHeight    float32 = 26

	dirPaneGlassBlurRadius                     float32 = 6
	dirPaneGlassFadeTail                       float32 = 16
	dirPaneTintTopDark                         float32 = 0.42
	dirPaneTintTopLight                        float32 = 0.50
	dirPaneTintBottomDark                      float32 = 0.68
	dirPaneTintBottomLight                     float32 = 0.72
	dirPaneFeatureGap                          float32 = 6
	dirPaneFeatureGroupPad                     float32 = 2
	dirPaneFeatureItemSize                     float32 = 26
	dirPaneFeatureExpandMax                    float32 = 70
	dirPaneFeatureExpandOvershootScale         float32 = 80
	dirPaneFeatureExpandOvershootMax           float32 = 4.5
	dirPaneFeatureCollapseOvershootScale       float32 = 160
	dirPaneFeatureCollapseUndershoot           float32 = 10
	dirPaneFeatureMinAnimatedWidth             float32 = 56
	dirPaneFeatureSearchFallbackWidth          float32 = 174
	dirPaneFeatureSearchCollapseOvershootScale float32 = 80
	dirPaneFeatureSearchCollapseUndershoot     float32 = 4
	dirPaneFeatureSearchMinWidth               float32 = 26
	dirPaneFeatureShield                               = 260 * time.Millisecond
)

var (
	// Apple-style interactive capsule springs: brisk, responsive expand with
	// tasteful positive overshoot, and slightly snappier collapse with a subtle
	// elastic compression rebound and velocity continuity on interruption.
	dirPaneFeatureExpandSpring = ui.SpringOptions{
		Duration:  360 * time.Millisecond,
		Bounce:    0.32,
		Precision: 0.004,
	}
	dirPaneFeatureCollapseSpring = ui.SpringOptions{
		Duration:  310 * time.Millisecond,
		Bounce:    0.30,
		Precision: 0.004,
	}
	dirPaneFeatureExpandAnim   = ui.Animation{Spring: dirPaneFeatureExpandSpring}
	dirPaneFeatureCollapseAnim = ui.Animation{Spring: dirPaneFeatureCollapseSpring}
	dirPaneFeatureContentAnim  = ui.Animation{
		Duration:  150 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}

	featureExpandedContentTransition = ui.ElementTransition{
		Duration:     170 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 100 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Enter:        &ui.Motion{Opacity: 0, X: -6, Blur: 2},
		Exit:         &ui.Motion{Opacity: 0, X: -4, Blur: 2},
	}

	featureCollapsedContentTransition = ui.ElementTransition{
		Duration:     160 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 90 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Enter:        &ui.Motion{Opacity: 0, X: 6, Blur: 2},
		Exit:         &ui.Motion{Opacity: 0, X: 4, Blur: 2},
	}

	featureSearchContentTransition = ui.ElementTransition{
		Duration:     160 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 90 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Enter:        &ui.Motion{Opacity: 0, X: 6, Blur: 2},
		Exit:         &ui.Motion{Opacity: 0, X: 4, Blur: 2},
	}
)

func (a *App) dirHeaderGlassBackground(c *ui.Context, key string, height float32) {
	p := a.palette
	prefs := c.Preferences()

	blur := ui.Box(c.Key(key + ":blur")).Absolute().Top(0).Left(0).Right(0).Height(height).PassThrough()
	if prefs.ReduceTransparency {
		blur.Height(dirPaneTabsHeaderHeight).Background(p.BgCanvas)
		return
	}
	// macOS Finder-style progressive variable blur: restrained ~6 DIP max sigma
	// matching AppKit's scroll edge blur, tapering smoothly to 0 with no hard seam.
	blur.Material(glass.Blur{
		Radius: dirPaneGlassBlurRadius,
		Mask: &ui.LinearGradient{
			From:  ui.RGB(0, 0, 0),
			To:    ui.Transparent,
			Angle: 180,
		},
	})

	// Airy translucent veil that preserves soft-focus silhouettes scrolling
	// behind the floating Liquid Glass controls while keeping bar legibility crisp.
	tintAlpha := dirPaneTintTopLight
	if p.Dark {
		tintAlpha = dirPaneTintTopDark
	}
	tint := ui.Box(c.Key(key + ":tint")).Absolute().Top(0).Left(0).Right(0).Height(height).PassThrough()
	tint.LinearGradient(ui.LinearGradient{
		From:  p.BgCanvas.Alpha(tintAlpha),
		To:    transparentOf(p.BgCanvas),
		Angle: 180,
	})
}

func (a *App) fileListHeaderGlassBackground(c *ui.Context, key string, height float32) {
	p := a.palette
	prefs := c.Preferences()

	blur := ui.Box(c.Key(key + ":blur")).Absolute().Top(0).Left(0).Right(0).Height(height).PassThrough()
	if prefs.ReduceTransparency {
		blur.Background(p.BgCanvas)
		return
	}
	blur.Material(glass.Blur{
		Radius: 5,
	})
	tintAlpha := dirPaneTintBottomLight
	if p.Dark {
		tintAlpha = dirPaneTintBottomDark
	}
	tint := ui.Box(c.Key(key + ":tint")).Absolute().Top(0).Left(0).Right(0).Height(height).PassThrough()
	tint.Background(p.BgCanvas.Alpha(tintAlpha))
}

func (a *App) viewFeatureNavGroup(c *ui.Context, t *Tab) ui.Element {
	p := a.palette
	group := ui.Row(c.Key(fmt.Sprintf("feature-nav-group:%d", t.ID))).
		Shrink(0).Height(topbarControlSize).Padding(dirPaneFeatureGroupPad).Radius(99).
		AlignItems(ui.Center).Gap(0)
	group = a.styleTopbarGlassSurface(c, group,
		topbarControlStyleFor(p, c.Preferences(), topbarControlDefault).surface,
		topbarControlGlassMaterialFor(p, topbarControlDefault, true),
		true,
	)
	group.Children(func() {
		if a.featureNavButton(c, fmt.Sprintf("feature-back:%d", t.ID), theme.IconBack, a.t("pane.back"), len(t.BackStack) > 0).Clicked() {
			a.focusPaneForTab(t)
			a.goBack(t)
		}
		dividerColor := p.BorderDefault
		if c.Preferences().HighContrast {
			dividerColor = p.BorderStrong
		}
		ui.Box(c.Key(fmt.Sprintf("feature-nav-divider:%d", t.ID))).
			Width(1).Height(14).Shrink(0).MarginX(1).Background(dividerColor)
		if a.featureNavButton(c, fmt.Sprintf("feature-forward:%d", t.ID), theme.IconForward, a.t("pane.forward"), len(t.ForwardStack) > 0).Clicked() {
			a.focusPaneForTab(t)
			a.goForward(t)
		}
		a.glassHighlight(c, 15)
	})
	return group
}

func (a *App) featureNavButton(c *ui.Context, key string, icon *ui.SVG, tip string, enabled bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(key)).
		Size(dirPaneFeatureItemSize, dirPaneFeatureItemSize).
		Shrink(0).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
		Role(ui.RoleButton).Label(tip)
	a.glassTooltip(c, b, tip)

	targetBg := ui.Transparent
	targetFg := p.TextMuted
	if enabled {
		b.Cursor(ui.CursorPointer)
		targetFg = p.TextSecondary
		if b.Hovered() {
			targetBg = topbarHoverFill(p, prefs)
			targetFg = p.TextPrimary
		}
	}
	bg := b.AnimateColor("feature-nav-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("feature-nav-fg", targetFg, hoverColorAnim)
	b.Background(bg).Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
	})
	return b
}

func (a *App) viewFeatureRightControls(c *ui.Context, pane *DirPane, t *Tab) ui.Element {
	if t == nil || t.DirAccess != nil {
		return ui.Element{}
	}
	p := a.palette
	prefs := c.Preferences()
	searchAllowed := t.supportsInlineSearch()
	searchOpen := searchAllowed && t.SearchOpen
	if !t.recentView() || searchOpen {
		t.RecentMenuOpen = false
	}
	if !t.appResourceView() || searchOpen {
		t.AppResourceMenuOpen = false
	}
	_, findTip, closeTip := a.inlineSearchLabels(t)
	tip := findTip
	if searchOpen {
		tip = closeTip
	}

	right := ui.Row(c.Key(fmt.Sprintf("feature-right:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).AlignItems(ui.Center)

	showDropTarget, hoverDropTarget, pendingSpaceDrop := a.stagingToolbarDropState(right, t)
	dropTarget := float32(0)
	dropAnim := dirPaneFeatureCollapseAnim
	if showDropTarget {
		dropTarget = 1
		dropAnim = dirPaneFeatureExpandAnim
	}
	dropOpen := right.AnimateTo("space-drop-open", dropTarget, dropAnim)
	dropSettled := right.Settled("space-drop-open")
	dropContentAlpha := right.AnimateTo("space-drop-content", boolToFloat32(showDropTarget), dirPaneFeatureContentAnim)
	dropHover := right.AnimateTo("space-drop-hover", boolToFloat32(hoverDropTarget), dirPaneFeatureContentAnim)
	dropReplacing := showDropTarget || !dropSettled

	searchTarget := float32(0)
	searchAnim := dirPaneFeatureCollapseAnim
	if searchOpen {
		searchTarget = 1
		searchAnim = dirPaneFeatureExpandAnim
	}
	searchProgress := right.AnimateTo("feature-search-expand", searchTarget, searchAnim)
	searchSettled := right.Settled("feature-search-expand")
	searchContentAlpha := right.AnimateTo("feature-search-content", boolToFloat32(searchOpen), dirPaneFeatureContentAnim)
	searchMorphActive := searchAllowed && (searchOpen || !searchSettled)

	right.Children(func() {
		if dropReplacing {
			a.viewStagingDropTarget(c, pane, dropOpen, dropHover, hoverDropTarget, dropContentAlpha)
			return
		}
		baseOpacity := float32(1)
		if searchMorphActive {
			baseOpacity = clamp01(1 - searchProgress*1.45)
		}
		baseRow := ui.Row(c.Key(fmt.Sprintf("feature-right-base:%d", pane.ID))).
			Height(topbarControlSize).AlignItems(ui.Center).Gap(dirPaneFeatureGap)
		if baseOpacity < 1 {
			baseRow.Opacity(baseOpacity)
		}
		baseRow.Children(func() {
			if a.isGitProjectMode(t) {
				a.viewGitProjectHeaderRight(c, pane, t, tip, searchAllowed, searchOpen, searchMorphActive)
				return
			}
			if t.recentView() {
				a.viewRecentSubTabCapsule(c, pane, t, searchOpen)
			}
			if t.appResourceView() {
				a.viewAppResourceFilterCapsule(c, pane, t, searchOpen)
			}
			curMode := a.effectiveViewMode(t)
			segGrp := fmt.Sprintf("view-mode:%d", pane.ID)
			segShell := ui.Row(c.Key(fmt.Sprintf("view-mode-group:%d", pane.ID))).
				Shrink(0).Height(topbarControlSize).Padding(2).Radius(99).
				AlignItems(ui.Center).Gap(3)
			segShell = a.styleTopbarGlassSurface(c, segShell,
				topbarControlStyleFor(p, prefs, topbarControlDefault).surface,
				topbarControlGlassMaterialFor(p, topbarControlDefault, !searchOpen),
				true,
			)
			segShell.Children(func() {
				if a.topbarSegIconBtnHidden(c, segGrp, "list", theme.IconList, a.t("toolbar.list_view"), curMode == ViewList, searchOpen).Clicked() && !searchOpen {
					a.markWindowInteracted()
					a.SetViewModeForTab(t, ViewList)
				}
				if a.topbarSegIconBtnHidden(c, segGrp, "grid", theme.IconGrid, a.t("toolbar.grid_view"), curMode == ViewGrid, searchOpen).Clicked() && !searchOpen {
					a.markWindowInteracted()
					a.SetViewModeForTab(t, ViewGrid)
				}
				if a.topbarSegIconBtnHidden(c, segGrp, "tree", theme.IconTree, a.t("toolbar.tree_view"), curMode == ViewTree, searchOpen).Clicked() && !searchOpen {
					a.markWindowInteracted()
					a.SetViewModeForTab(t, ViewTree)
				}
				galleryAllowed := a.galleryAllowedForTab(t)
				galleryTip := a.t("toolbar.gallery_view")
				if !galleryAllowed {
					galleryTip = a.t("toolbar.gallery_off")
				}
				if a.topbarSegIconBtnState(c, segGrp, "gallery", theme.IconGallery, galleryTip, curMode == ViewGallery, searchOpen, !galleryAllowed).Clicked() && !searchOpen && galleryAllowed {
					a.markWindowInteracted()
					a.SetViewModeForTab(t, ViewGallery)
				}
				a.glassHighlight(c, 15)
			})

			actions := ui.Row(c.Key(fmt.Sprintf("feature-actions:%d", pane.ID))).
				Shrink(0).Height(topbarControlSize).Padding(dirPaneFeatureGroupPad).Radius(99).
				AlignItems(ui.Center).Gap(2)
			actions = a.styleTopbarGlassSurface(c, actions,
				topbarControlStyleFor(p, prefs, topbarControlDefault).surface,
				topbarControlGlassMaterialFor(p, topbarControlDefault, !searchOpen),
				true,
			)
			actions.Children(func() {
				more := a.featureGroupIconButtonHidden(c, fmt.Sprintf("feature-more:%d", pane.ID), theme.IconMore, a.t("pane.more_actions"), false, searchOpen)
				if !searchOpen {
					more.PopoverMenuButton(func(m *ui.Menu) {
						a.buildFeatureMoreMenu(c, m, pane, t)
					}, a.featureMenuButtonOptions())
				}

				if searchAllowed {
					search := a.featureGroupIconButtonHidden(c, fmt.Sprintf("feature-search:%d", pane.ID), theme.IconSearch, tip, false, searchMorphActive)
					if !searchMorphActive && search.Clicked() {
						a.focusPaneForTab(t)
						a.openDirectorySearch(t)
					}
				}
				a.glassHighlight(c, 15)
			})
		})

		if searchMorphActive {
			if searchOpen {
				ui.Box(c.Key(fmt.Sprintf("feature-search-scrim:%d", pane.ID))).
					Absolute().Top(0).Left(0).Right(0).Bottom(0)
			}
			a.viewFeatureSearchCapsule(c, pane, t, right.Bounds().W, searchProgress, searchContentAlpha, searchOpen)
		}
	})
	if pendingSpaceDrop != nil {
		pendingSpaceDrop()
	}
	return right
}

func featureSearchWidth(collapsedW, expandedW, progress float32) float32 {
	if collapsedW <= 0 {
		return expandedW
	}
	if expandedW <= collapsedW {
		return collapsedW
	}
	if progress < -0.12 {
		progress = -0.12
	} else if progress > 1.12 {
		progress = 1.12
	}
	delta := expandedW - collapsedW
	switch {
	case progress > 1:
		over := min(dirPaneFeatureExpandOvershootMax, min(delta, dirPaneFeatureExpandOvershootScale)*(progress-1))
		return expandedW + over
	case progress < 0:
		maxCompress := min(dirPaneFeatureSearchCollapseUndershoot, max(float32(0), collapsedW-dirPaneFeatureSearchMinWidth))
		compress := min(maxCompress, min(delta, dirPaneFeatureSearchCollapseOvershootScale)*(-progress))
		return collapsedW - compress
	default:
		return collapsedW + delta*progress
	}
}

func (a *App) viewFeatureSearchCapsule(c *ui.Context, pane *DirPane, t *Tab, rightW, searchProgress, contentAlpha float32, open bool) {
	p := a.palette
	prefs := c.Preferences()
	expandedW := rightW
	if expandedW <= 0 {
		expandedW = dirPaneFeatureSearchFallbackWidth
	}
	pillW := featureSearchWidth(topbarControlSize, expandedW, searchProgress)

	el := ui.Row(c.Key(fmt.Sprintf("feature-search-capsule:%d", pane.ID))).
		Absolute().Top(0).Right(0).Width(pillW).Height(topbarControlSize).
		AlignItems(ui.Center).Radius(99).Clip()
	if !open {
		el.Cursor(ui.CursorPointer)
	}

	focused := open && t.searchInput.Focused(c)
	state := topbarControlNeutralActive
	surface := topbarControlStyleFor(p, prefs, state).surface
	if focused {
		surface.border = p.AccentInfo.Alpha(0.55)
		if prefs.HighContrast {
			surface.border = p.AccentInfo
		}
	}
	el = a.styleTopbarGlassSurface(c, el, surface, topbarControlGlassMaterialFor(p, state, false), true)

	iconCol := p.TextSecondary
	if open && (focused || t.inlineSearchActive()) {
		iconCol = p.AccentInfo
	}

	el.Children(func() {
		if open {
			innerW := max(float32(0), expandedW-2) // inside 1px left+right capsule border
			inner := ui.Row(c.Key(fmt.Sprintf("feature-search-content:%d", pane.ID))).
				Absolute().Top(0).Right(0).Width(innerW).Height(topbarControlSize-2).
				Padding(0, 4, 0, 9).Gap(5).
				AlignItems(ui.Center).
				Transition(featureSearchContentTransition)
			if contentAlpha < 1 {
				inner.Opacity(contentAlpha)
			}
			inner.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).Shrink(0).TextColor(iconCol)
				a.viewDirectorySearchInput(c, t)
				_, _, closeTip := a.inlineSearchLabels(t)
				closeBtn := a.featureSearchCloseButton(c, fmt.Sprintf("feature-search-close:%d", pane.ID), closeTip)
				if closeBtn.Clicked() {
					a.focusPaneForTab(t)
					a.closeDirectorySearch(t)
				}
			})
			return
		}
		// While collapsing back into the search icon, keep a centered search glyph
		// pinned to the right edge so it lands seamlessly on the resting button.
		ui.Box(c.Key(fmt.Sprintf("feature-search-collapsing-icon:%d", pane.ID))).
			Absolute().Top(0).Right(0).Size(topbarControlSize-2, topbarControlSize-2).
			AlignItems(ui.Center).Justify(ui.Center).
			Children(func() {
				ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(p.TextSecondary)
			})
	})

	if open {
		if t.FilterText == "" && el.PressedOutside() {
			a.closeDirectorySearch(t)
		}
	} else if el.Clicked() {
		a.focusPaneForTab(t)
		a.openDirectorySearch(t)
	}
}

func (a *App) featureSearchCloseButton(c *ui.Context, key, tip string) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(key)).
		Size(22, 22).Shrink(0).Radius(99).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Label(tip)
	a.glassTooltip(c, b, tip)

	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("search-close-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("search-close-fg", targetFg, hoverColorAnim)
	b.Background(bg).Children(func() {
		ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(fg)
	})
	return b
}

func (a *App) featureMenuButtonOptions() ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			a.styleGlassPanel(panel)
			panel.Transition(dropdownTransition)
		},
		Item: a.stylePopupMenuItem,
	}
}

func (a *App) buildFeatureMoreMenu(c *ui.Context, m *ui.Menu, pane *DirPane, t *Tab) {
	if t == nil || t.DirAccess != nil {
		return
	}
	gitMode := a.isGitProjectMode(t)
	added := false
	if !gitMode && !a.isGalleryActive(t) {
		previewLabel := a.t("toolbar.preview_auto_open")
		if t.AutoPreview {
			previewLabel = a.t("toolbar.preview_close")
		}
		if m.Item(previewLabel).Chosen() {
			if pane != nil {
				a.setActiveDirPane(pane.ID)
			}
			a.toggleTabAutoPreview(t)
		}
		added = true
	}
	if !gitMode && t.CategoryID == "" {
		if mode := a.effectiveViewMode(t); mode == ViewGrid || mode == ViewGallery {
			if added {
				m.Separator()
			}
			a.buildSortSubmenu(m, t)
			added = true
		}
	}

	if !gitMode && t.CategoryID == "" {
		if added {
			m.Separator()
		}
		added = true
	}

	actions := a.urlBarActionDefs(c, t)
	if len(actions) == 0 {
		return
	}
	if added {
		m.Separator()
	}
	for _, action := range actions {
		act := action
		if gitMode && act.key == "directory:new-folder" {
			continue
		}
		label := act.tip
		if act.label != "" {
			label = act.label
		}
		it := m.Item(label)
		if act.menuIcon != nil {
			it.Icon(act.menuIcon)
		}
		if it.Chosen() {
			if pane != nil {
				a.setActiveDirPane(pane.ID)
			}
			a.focusPaneForTab(t)
			act.onClick()
		}
	}
}

type urlBarActionDef struct {
	key      string
	icon     *ui.SVG
	menuIcon ui.MenuIcon
	label    string
	tip      string
	onClick  func()
}

func (a *App) urlBarActionDefs(c *ui.Context, t *Tab) []urlBarActionDef {
	if t == nil || t.DirAccess != nil {
		return nil
	}
	var actions []urlBarActionDef
	switch {
	case t.recentView():
		actions = append(actions, urlBarActionDef{
			key:  "recent:refresh",
			icon: theme.IconRefresh,
			tip:  a.t("recent.refresh"),
			onClick: func() {
				a.loadRecentItemsFresh(t, false)
			},
		})
	case t.appResourceView():
		actions = append(actions, urlBarActionDef{
			key:  "appres:refresh",
			icon: theme.IconRefresh,
			tip:  a.t("app_resources.refresh"),
			onClick: func() {
				a.refreshAppResourceDiscovery()
				a.loadAppResourceItems(t, false)
			},
		})
	default:
		if t.workspaceView() {
			// Virtual root: no new-folder/terminal actions (Q21).
		} else if s3, ok := a.s3Provider(t.HostID); ok && t.CategoryID == "" {
			actions = append(actions, a.s3DirectoryActionDefs(t, s3)...)
		} else if t.CategoryID == "" && a.isAndroidShare(t.HostID) {
			actions = append(actions, urlBarActionDef{
				key:  "android-refresh",
				icon: theme.IconRefresh,
				tip:  a.t("s3.refresh"),
				onClick: func() {
					a.refreshTabPreserveSelection(t)
				},
			})
			if t.Dir != "/" && !a.isReadOnlyPathForHost(t.HostID, t.Dir) {
				actions = append(actions,
					urlBarActionDef{
						key:  "android-upload",
						icon: theme.IconUpload,
						tip:  a.t("android.upload"),
						onClick: func() {
							a.pickAndroidUpload(t.HostID, t.Dir)
						},
					},
					urlBarActionDef{
						key:  "android-mkdir",
						icon: theme.IconFolderPlus,
						tip:  a.t("menu.new_folder"),
						onClick: func() {
							a.openNewFolderDialog(t)
						},
					},
				)
			}
		} else if t.CategoryID == "" && !isS3Host(t.HostID) {
			if t.HostID == provider.LocalHostID && t.IsGitRepo && !a.isGitProjectMode(t) {
				if mode := a.GitQuickOpenApp(); mode != config.GitQuickOpenOff {
					icon := theme.IconVSCode
					if mode == config.GitQuickOpenZed {
						icon = theme.IconZed
					}
					edName, edMenuIcon := a.editorDisplayNameAndIcon(mode)
					openLabel := a.tf("pane.open_in_app", edName)
					actions = append(actions, urlBarActionDef{
						key:      "directory:git-open",
						icon:     icon,
						menuIcon: edMenuIcon,
						label:    openLabel,
						tip:      a.tf("pane.open_git_editor_tip", edName),
						onClick: func() {
							a.openGitDirInEditor(t.Dir)
						},
					})
				}
			}
			termLabel, termMenuIcon := a.terminalMenuLabelAndIcon()
			actions = append(actions,
				urlBarActionDef{
					key:  "directory:new-folder",
					icon: theme.IconFolderPlus,
					tip:  a.t("pane.new_folder_tip"),
					onClick: func() {
						a.openNewFolderDialog(t)
					},
				},
				urlBarActionDef{
					key:      "directory:terminal",
					icon:     theme.IconTerminal,
					menuIcon: termMenuIcon,
					label:    termLabel,
					tip:      termLabel,
					onClick: func() {
						a.openInTerminal(t.Dir, true)
					},
				},
			)
		}
		if t.CategoryID == "" && !a.isGitProjectMode(t) {
			actions = append(actions, urlBarActionDef{
				key:  "directory:hidden-files",
				icon: theme.IconHiddenFiles,
				tip:  a.hiddenFilesTooltip(t),
				onClick: func() {
					a.toggleTabShowHidden(t)
				},
			})
		}
	}
	return actions
}

func (a *App) featureGroupIconButton(c *ui.Context, key string, icon *ui.SVG, tip string, active bool) ui.Element {
	return a.featureGroupIconButtonHidden(c, key, icon, tip, active, false)
}

func (a *App) featureGroupIconButtonHidden(c *ui.Context, key string, icon *ui.SVG, tip string, active, hidden bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(key)).
		Size(dirPaneFeatureItemSize, dirPaneFeatureItemSize).
		Shrink(0).Radius(99).AlignItems(ui.Center).Justify(ui.Center)
	if !hidden {
		b.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(tip)
		a.glassTooltip(c, b, tip)
	}

	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if active {
		targetBg = p.AccentInfoBg
		targetFg = p.AccentInfo
	} else if !hidden && b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("feature-action-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("feature-action-fg", targetFg, hoverColorAnim)
	b.Background(bg).Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
	})
	return b
}

func (a *App) expandFeatureTab(pane *DirPane, t *Tab, now time.Time) {
	if pane == nil || t == nil || !a.tabSupportsPathEdit(t) {
		return
	}
	if pane.featureExpandedTabID == 0 && pane.featureMorphTabID == 0 {
		pane.featureExpandScrollX = pane.tabScroll.X
	}
	pane.featureExpandedTabID = t.ID
	pane.featureMorphTabID = t.ID
	pane.featureExpandedAt = now
}

func (a *App) ensureFeatureTabExpanded(pane *DirPane, t *Tab) {
	if pane == nil || t == nil || pane.featureExpandedTabID == t.ID {
		return
	}
	if pane.featureExpandedTabID == 0 && pane.featureMorphTabID == 0 {
		pane.featureExpandScrollX = pane.tabScroll.X
	}
	pane.featureExpandedTabID = t.ID
	pane.featureMorphTabID = t.ID
	pane.featureExpandedAt = time.Time{}
}

func (a *App) collapseFeatureTab(pane *DirPane) {
	if pane == nil {
		return
	}
	pane.featureExpandedTabID = 0
	pane.featureExpandedAt = time.Time{}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// featureExpandedRect interpolates a tab capsule from its resting rect (progress=0)
// to fill areaRect on both the left and right (progress=1). Spring overshoot
// (progress>1) adds a smooth, bounded elastic puff into the inter-control gap,
// and collapse undershoot (progress<0) gently cushions compression before
// rebounding cleanly to the tab's exact resting rect.
func featureExpandedRect(tabRect, areaRect ui.Rect, progress float32) ui.Rect {
	if tabRect.W <= 0 || areaRect.W <= 0 {
		return tabRect
	}
	if progress < -0.12 {
		progress = -0.12
	} else if progress > 1.12 {
		progress = 1.12
	}

	areaRight := areaRect.X + areaRect.W
	startW := min(tabRect.W, areaRect.W)
	startLeft := max(areaRect.X, min(tabRect.X, areaRight-startW))
	startRight := min(areaRight, startLeft+startW)
	startW = startRight - startLeft
	if startW <= 0 {
		return areaRect
	}

	leftDist := max(float32(0), startLeft-areaRect.X)
	rightDist := max(float32(0), areaRight-startRight)
	totalDist := leftDist + rightDist
	if totalDist <= 0 {
		return ui.Rect{X: startLeft, Y: tabRect.Y, W: startW, H: tabRect.H}
	}

	var leftExtend, rightExtend float32
	switch {
	case progress > 1:
		over := progress - 1
		leftOver := min(dirPaneFeatureExpandOvershootMax, min(leftDist, dirPaneFeatureExpandOvershootScale)*over)
		rightOver := min(dirPaneFeatureExpandOvershootMax, min(rightDist, dirPaneFeatureExpandOvershootScale)*over)
		leftExtend = leftDist + leftOver
		rightExtend = rightDist + rightOver
	case progress < 0:
		scale := min(totalDist, dirPaneFeatureCollapseOvershootScale)
		compress := scale * (-progress)
		maxCompress := min(dirPaneFeatureCollapseUndershoot, max(float32(0), startW-dirPaneFeatureMinAnimatedWidth))
		if compress > maxCompress {
			compress = maxCompress
		}
		leftShare := leftDist / totalDist
		rightShare := rightDist / totalDist
		leftExtend = -compress * leftShare
		rightExtend = -compress * rightShare
	default:
		leftExtend = leftDist * progress
		rightExtend = rightDist * progress
	}

	x := startLeft - leftExtend
	w := startW + leftExtend + rightExtend
	return ui.Rect{X: x, Y: tabRect.Y, W: w, H: tabRect.H}
}

func (a *App) viewFeaturePathInput(c *ui.Context, t *Tab) {
	field := ui.Row(c.Key(fmt.Sprintf("feature-path-field:%d", t.ID))).
		Grow(1).MinWidth(0).Height(topbarControlSize).
		AlignItems(ui.Center).Gap(6)
	field.Children(func() {
		inp := a.styledTextInput(c, &t.PathInput).
			Placeholder(a.t("pane.path_placeholder")).
			FontSize(15)
		if t.PathFocusReq {
			inp.Focus(ui.FocusOptions{PreventScroll: true})
			inp.SetTextSelection(0, len([]rune(t.PathInput)))
			t.PathFocusReq = false
		}
		if inp.Submitted() {
			a.submitPathInput(t)
		} else if inp.FocusLeft() {
			a.cancelPathEdit(t)
		}
		goBtn := a.featureGroupIconButton(c, fmt.Sprintf("feature-path-go:%d", t.ID), theme.IconForward, a.t("pane.go_path"), false).KeepFocus()
		if goBtn.Clicked() {
			a.submitPathInput(t)
		}
	})
	if t.PathErr != "" {
		field.Border(1, a.palette.AccentDanger)
	}
}

func (a *App) tabShowsPathHostBadge(t *Tab) bool {
	if t == nil || t.HostID == "" || t.HostID == provider.LocalHostID {
		return false
	}
	if t.recentView() || t.appResourceView() || t.workspaceView() || t.trashView() {
		return false
	}
	return true
}

func (a *App) viewPathHostBadge(c *ui.Context, t *Tab) {
	p := a.palette
	name := a.hostDisplayLabel(t.HostID)
	badge := ui.Row(c.Key(fmt.Sprintf("path-host-badge:%d", t.ID))).Shrink(0).Height(22).Padding(1, 6).Radius(4).
		Gap(4).AlignItems(ui.Center).Background(p.BgKbd)
	badge.Children(func() {
		ui.Icon(c, theme.IconDevice).Size(11, 11).TextColor(p.IconCyan)
		ui.Text(c, name).FontSize(11).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
	})
	a.glassTooltip(c, badge, a.tf("pane.host_badge_tip", name))
}

func (a *App) viewFeatureBreadcrumbs(c *ui.Context, t *Tab) {
	p := a.palette
	ui.Row(c.Key(fmt.Sprintf("feature-breadcrumbs:%d", t.ID))).
		Grow(1).MinWidth(0).Height(topbarControlSize).
		AlignItems(ui.Center).ClipX().Children(func() {
		if a.tabShowsPathHostBadge(t) {
			a.viewPathHostBadge(c, t)
			ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted).Shrink(0)
		}
		if t.recentView() {
			ui.Text(c, a.t("sidebar.recent")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			return
		}
		if t.workspaceView() {
			if accentCol, hasColor := a.workspaceAccentColor(t.WorkspaceColor); hasColor {
				ui.Row(c).Gap(5).Padding(2, 6).Radius(4).Background(accentCol.Alpha(0.16)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, t.WorkspaceName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
			} else {
				ui.Text(c, t.WorkspaceName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			}
			return
		}
		if t.appResourceView() {
			ui.Text(c, a.appResourceLabel()).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			if t.AppResourcePartial {
				ic := ui.Icon(c, theme.IconWarning).Size(12, 12).TextColor(p.TextMuted)
				a.glassTooltip(c, ic, a.t("app_resources.partial_notice"))
			}
			return
		}
		if t.trashView() {
			ui.Text(c, a.trashPlatformLabel()).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			return
		}
		dir := a.tabDisplayDir(t)
		if t.CategoryID == "" && a.isTrashDir(t.HostID, dir) {
			ui.Text(c, a.t("sidebar.trash")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			return
		}
		if vol, ok := a.macVolumeForDir(t.HostID, dir); t.CategoryID == "" && ok {
			ui.Text(c, vol.Name).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			return
		}
		if t.CategoryID != "" {
			ui.Text(c, a.t("sidebar.tags")).FontSize(12).TextColor(p.TextMuted).SingleLine()
			ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
			ui.Text(c, t.CategoryLbl).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
		} else {
			a.viewDirectoryBreadcrumbs(c, t, a.breadcrumbsForTab(t))
		}
		if !a.tabSupportsPathEdit(t) {
			return
		}
		editStrip := ui.Box(c.Key(fmt.Sprintf("feature-edit-strip:%d", t.ID))).
			Grow(1).Height(topbarControlSize).Cursor(ui.CursorText)
		a.glassTooltip(c, editStrip, a.t("pane.click_edit_strip"))
		if editStrip.Clicked() {
			a.focusPaneForTab(t)
			a.startPathEdit(t)
		}
	})
}

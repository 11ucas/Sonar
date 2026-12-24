package mainwin

import (
	"fmt"
	"math"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	gridColMinGap          float32 = 10
	gridItemMinWidth       float32 = 144
	gridItemHeight         float32 = 160
	gridIconFrameWidth     float32 = 108
	gridIconFrameHeight    float32 = 84
	gridIconSize           float32 = 64
	gridThumbWidth         float32 = 100
	gridThumbHeight        float32 = 76
	gridVideoPlayBadgeSize float32 = 28
	gridNameSlotHeight     float32 = 34
	gridMetaLineHeight     float32 = 15
)

type gridTileSpec struct {
	key               string
	tab               *Tab
	idx               int
	ent               provider.Entry
	selected          bool
	multiActive       bool
	dragState         *dirPaneDragState
	pendingAction     *func()
	itemRects         *[]marqueeItemRect
	anyItemInteracted *bool
	syncLoad          bool
	tooltip           bool
	dropTargets       bool
	fixedWidth        float32
	unsupported       bool
	thumbnailOnly     bool
	skipThumb         bool
	// workspaceBadge, when non-nil, renders a workspace host/unavailable
	// badge in the meta line (virtual-root grid tiles only).
	workspaceBadge *workspaceResolvedMember
}

func (a *App) viewGridTile(c *ui.Context, spec gridTileSpec) {
	p := a.palette
	ent := spec.ent
	isMacApp := a.isLocalMacApp(ent)
	isLocalThumbable := ent.HostID == provider.LocalHostID && !ent.IsDir && !ent.IsCloudOnly() && !spec.unsupported
	ext := entryIconExtension(ent)
	isImg := isLocalThumbable && IsRasterImageExt(ext)
	isVideo := isLocalThumbable && search.IsVideoExt(ext)
	active := spec.selected

	tileCol := ui.Column(c.Key(spec.key)).Height(gridItemHeight).Padding(4).Gap(4).AlignItems(ui.Center).
		Radius(9).Border(1, transparentOf(p.BorderSubtle)).Cursor(ui.CursorPointer)
	if spec.fixedWidth > 0 {
		tileCol.Width(spec.fixedWidth).Shrink(0)
	} else {
		tileCol.FillWidth()
	}
	if spec.workspaceBadge != nil && spec.workspaceBadge.unavailable() {
		tileCol.Opacity(0.55)
	}
	item := a.attachEntryDrag(tileCol, spec.tab, ent, spec.idx)
	*spec.itemRects = append(*spec.itemRects, marqueeItemRect{Path: ent.Path, Idx: spec.idx, Bounds: item.Bounds()})
	if item.Pressed() || item.Dragging() {
		*spec.anyItemInteracted = true
	}
	if spec.tooltip {
		a.glassTooltip(c, item, a.compactDisplayPath(ent.HostID, entryDisplaySourcePath(ent)))
	}
	menuOpen := a.entryContextMenu(c, item, spec.tab, ent, spec.selected)
	active = active || menuOpen
	syncIconClicked := false

	item.Children(func() {
		iconFrame := ui.Box(c.Key(spec.key+":icon")).Size(gridIconFrameWidth, gridIconFrameHeight).Radius(10).
			AlignItems(ui.Center).Justify(ui.Center).Clip()
		iconBg := transparentOf(p.BgHover)
		if active {
			iconBg = p.BgActive
		} else if item.Hovered() {
			iconBg = p.BgHover
		}
		iconFrame.Background(iconFrame.AnimateColor("icon-bg", iconBg, hoverColorAnim))
		iconFrame.Children(func() {
			drewImage := false
			if !spec.skipThumb {
				if isImg {
					if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 320, spec.syncLoad); asset != nil && asset.Bitmap != nil {
						img := ui.Image(c, asset.Bitmap).Size(gridThumbWidth, gridThumbHeight).Fit(ui.Cover).Radius(6)
						if ent.IsHidden {
							img.Opacity(hiddenEntryIconOpacity)
						}
						drewImage = true
					}
				} else if isVideo {
					if asset := a.thumbs.GetVideoThumb(ent.Path, ent.ModTime.UnixNano(), 320, spec.syncLoad); asset != nil && asset.Bitmap != nil {
						img := ui.Image(c, asset.Bitmap).Size(gridThumbWidth, gridThumbHeight).Fit(ui.Cover).Radius(6)
						if ent.IsHidden {
							img.Opacity(hiddenEntryIconOpacity)
						}
						playBadge := ui.Box(c.Key(spec.key+":play-badge")).
							Absolute().
							Left((gridIconFrameWidth-gridVideoPlayBadgeSize)/2).
							Top((gridIconFrameHeight-gridVideoPlayBadgeSize)/2).
							Size(gridVideoPlayBadgeSize, gridVideoPlayBadgeSize).Radius(99).
							Background(ui.RGBA(14, 16, 22, 0.62)).
							Border(1, ui.RGBA(255, 255, 255, 0.36)).
							AlignItems(ui.Center).Justify(ui.Center).
							PassThrough()
						if ent.IsHidden {
							playBadge.Opacity(hiddenEntryIconOpacity)
						}
						playBadge.Children(func() {
							ui.Icon(c, theme.IconPlay).Size(12, 12).Translate(1, 0).TextColor(ui.Hex("#FFFFFF"))
						})
						drewImage = true
					}
				}
			}
			if !drewImage {
				renderIcon := func() { a.viewGridFileIcon(c, ent) }
				if ent.IsHidden {
					ui.Box(c).Opacity(hiddenEntryIconOpacity).Children(renderIcon)
				} else {
					renderIcon()
				}
			}
			a.viewGridCloudBadge(c, ent)
			if badge := a.syncEntryBadge(ent); badge.Kind != sonarsync.BadgeNone {
				clicked := false
				overlay := ui.Box(c.Key(spec.key+":sync-badge")).Absolute().Right(4).Bottom(2).Size(22, 22).
					Radius(99).Background(p.BgElevated.Alpha(0.92)).Border(1, p.BorderSubtle).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				tip := a.syncBadgeTooltip(badge, !ent.IsDir)
				a.glassTooltip(c, overlay, tip)
				overlay.Role(ui.RoleButton).Label(tip)
				overlay.Children(func() {
					ico := a.viewSyncStatusIcon(c, spec.key+":sync-icon", badge, "", 15)
					if ico.Clicked() {
						clicked = true
					}
				})
				if overlay.Clicked() {
					clicked = true
				}
				if clicked {
					syncIconClicked = true
					a.openSyncHistoryForEntry(ent)
				}
			}
		})

		nameSlot := ui.Box(c.Key(spec.key + ":name")).Height(gridNameSlotHeight).MaxWidthPercent(100).
			AlignItems(ui.Center).Justify(ui.Center)
		nameCol := a.entryNameColor(ent)
		nameSlot.Children(func() {
			lblWrap := ui.Box(c).Padding(1, 7).Radius(5).MaxWidthPercent(100).AlignSelf(ui.Center)
			if active {
				lblWrap.Background(p.TechBlue)
				nameCol = ui.Hex("#FFFFFF")
			}
			lblWrap.Children(func() {
				ui.Text(c, a.entryDisplayName(ent)).FontSize(13).FontWeight(500).TextColor(nameCol).
					MaxLines(2).TruncateMiddle().TextAlign(ui.Center).MaxWidthPercent(100).Shrink(1).MinWidth(0)
			})
		})

		meta := ui.Box(c.Key(spec.key + ":meta")).Height(gridMetaLineHeight).MaxWidthPercent(100).
			AlignItems(ui.Center).Justify(ui.Center)
		if spec.workspaceBadge != nil {
			rm := *spec.workspaceBadge
			meta.Children(func() {
				if rm.unavailable() {
					col := p.AccentWarning
					if rm.Missing || rm.HostRemoved {
						col = p.AccentDanger
					}
					ui.Text(c, a.workspaceUnavailableBadge(rm)).FontSize(10.5).TextColor(col).SingleLine().TruncateMiddle()
				} else {
					ui.Text(c, "@"+a.hostDisplayLabel(ent.HostID)).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
				}
			})
		} else if spec.tab != nil && ent.IsDir && spec.tab.childDirAccess(ent.HostID, ent.Path) != nil {
			meta.Children(func() { a.viewEntryDirPermissionTag(c, spec.tab, ent) })
		} else if spec.unsupported {
			meta.Children(func() { a.viewAppResourceUnsupportedTag(c) })
		} else if spec.thumbnailOnly {
			meta.Children(func() { a.viewAppResourceThumbnailOnlyTag(c) })
		} else if metaTxt := a.gridEntryMetaText(ent); metaTxt != "" {
			metaCol := p.TechBlueText
			if ent.IsHidden {
				metaCol = metaCol.Alpha(0.6)
			}
			meta.Children(func() {
				ui.Text(c, metaTxt).FontSize(11.5).TextColor(metaCol).SingleLine().TruncateMiddle().
					TextAlign(ui.Center).MaxWidthPercent(100)
			})
		}

		if spec.multiActive {
			chk := ui.Box(c).Absolute().Left(10).Top(10).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
			if spec.selected {
				chk.Background(p.TechBlue).Children(func() {
					ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(ui.Hex("#FFFFFF"))
				})
			} else {
				chk.Background(p.BgCanvas.Alpha(0.75)).Border(1, p.BorderDefault)
			}
		}
	})

	if menuOpen {
		item.Background(p.BgActive)
	}
	if spec.dropTargets && ent.IsDir && !isMacApp {
		if a.attachDirDropWithSplit(c, item, ent.HostID, ent.Path, spec.dragState, func(fn func()) { *spec.pendingAction = fn }) {
			item.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
	}
	if !syncIconClicked && a.handleEntryClick(c, item, spec.tab, spec.idx, ent, menuOpen, nil, spec.pendingAction) {
		*spec.anyItemInteracted = true
	}
}

func (a *App) viewGridFileIcon(c *ui.Context, ent provider.Entry) {
	if a.usesNativeFileIcon(ent) {
		if asset := a.thumbs.GetFileIcon(ent.Path, ent.ModTime.UnixNano(), 128, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(gridIconSize, gridIconSize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	if a.usesRemoteAppIcon(ent) {
		if asset := a.thumbs.GetRemoteFileIcon(ent.HostID, ent.Path, ent.ModTime.UnixNano(), 128, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(gridIconSize, gridIconSize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	ui.Image(c, entryIcon(ent)).Size(gridIconSize, gridIconSize)
}

// gridColumnLayout computes the column count and horizontal spacing between
// fixed-width grid items so full rows expand to fill availW when the remaining
// space is narrower than another column.
func gridColumnLayout(availW float32) (cols int, colGap float32) {
	cols = max(1, int(math.Floor(float64((availW+gridColMinGap)/(gridItemMinWidth+gridColMinGap)))))
	colGap = gridColMinGap
	if cols > 1 {
		colGap = max(gridColMinGap, (availW-float32(cols)*gridItemMinWidth)/float32(cols-1))
	}
	return cols, colGap
}

func (a *App) gridColumnMetrics(t *Tab, host ui.Element, fallbackAvailW float32) (cols int, colGap float32) {
	availW := float32(0)
	if t != nil && t.curMainPaneWidth > 0 {
		availW = t.curMainPaneWidth - filePaneEdgeInset*2
	}
	if availW <= 0 {
		availW = fallbackAvailW
	}
	if availW <= 0 {
		availW = a.estimateFilePaneWidth() - filePaneEdgeInset*2
	}

	targetAvailW := availW
	animating := false
	anim := panelExpandAnim
	if t != nil && t.lastDirPaneWidth > 0 {
		targetDirW := t.lastDirPaneWidth
		if a.sidebarAnimating {
			ratio := float32(1)
			if a.dirRoot != nil {
				if r, ok := a.dirRoot.tabHorizontalRatio(t.ID); ok {
					ratio = r
				}
			}
			targetDirW = max(targetDirW-a.sidebarTargetDelta*ratio, 0)
			animating = true
			anim = a.sidebarAnim
		}
		targetMainW := max(targetDirW-t.previewTargetSpan, 0)
		if t.previewAnimating {
			animating = true
			anim = t.previewAnim
		}
		if animating {
			targetAvailW = max(targetMainW-filePaneEdgeInset*2, 0)
		}
	}

	cols, targetGap := gridColumnLayout(targetAvailW)
	gapKey := "col-gap"
	if t != nil {
		gapKey = fmt.Sprintf("col-gap:%d", t.ID)
	}
	if host != (ui.Element{}) {
		if animating {
			colGap = host.AnimateTo(gapKey, targetGap, anim)
		} else {
			colGap = host.Jump(gapKey, targetGap)
		}
	} else {
		colGap = targetGap
	}
	if colGap < gridColMinGap {
		colGap = gridColMinGap
	}
	if animating {
		cols = max(1, int(math.Floor(float64(availW+colGap+1e-3)/float64(gridItemMinWidth+colGap))))
	}
	return cols, colGap
}

func (a *App) viewGridEntries(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, gridHost ui.Element) {
	syncLoad := a.win == nil
	items := t.Filtered
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false
	nearGridEnd := false
	multiActive := len(t.SelectedSet) > 1

	cols, colGap := a.gridColumnMetrics(t, gridHost, 0)
	prevCols := t.GridState.cols
	t.GridState.cols = cols
	if prevCols != cols && prevCols > 0 {
		if t.SelectedIdx >= 0 && t.SelectedIdx < len(items) {
			t.GridState.ScrollIntoView(t.SelectedIdx)
		} else if first, _ := t.GridState.Visible(); first > 0 {
			t.GridState.ListState.ScrollTo(first*prevCols/cols, ui.Start)
		}
	}
	rows := (len(items) + cols - 1) / cols

	gridEl := ui.List(c, &t.GridState.ListState, rows, func(r int) {
		ui.Row(c).Gap(colGap).FillWidth().Children(func() {
			for i := r * cols; i < min(len(items), (r+1)*cols); i++ {
				if t.CategoryID != "" && t.CategoryHasMore && !t.CategoryLoadingMore && len(items) >= categoryPageSize && i >= len(items)-6 {
					nearGridEnd = true
				}
				ent := items[i]
				a.viewGridTile(c, gridTileSpec{
					key:               "grid:" + string(ent.HostID) + ":" + ent.Path,
					tab:               t,
					idx:               i,
					ent:               ent,
					selected:          t.isPathSelected(ent.Path, i),
					multiActive:       multiActive,
					dragState:         dragState,
					pendingAction:     &pendingAction,
					itemRects:         &itemRects,
					anyItemInteracted: &anyItemInteracted,
					syncLoad:          syncLoad,
					tooltip:           t.CategoryID != "",
					dropTargets:       true,
					fixedWidth:        gridItemMinWidth,
				})
			}
		})
	}).Grow(1).FillWidth().Gap(10).Padding(topOffset+6, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	gridEl.TrackScroll(&t.gridScroll)
	if gridEl.Pressed() {
		a.focusPaneForTab(t)
	}
	gridEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, gridEl, &t.gridScroll, itemRects, anyItemInteracted)
	if nearGridEnd {
		a.loadMoreCategoryEntries(t)
	}
	if pendingAction != nil {
		pendingAction()
	}
}

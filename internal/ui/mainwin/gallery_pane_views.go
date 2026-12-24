package mainwin

import (
	"fmt"
	"math"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type galleryTileSpec struct {
	key               string
	tab               *Tab
	idx               int
	ent               provider.Entry
	selected          bool
	activeItem        bool
	multiActive       bool
	dragState         *dirPaneDragState
	pendingAction     *func()
	anyItemInteracted *bool
	syncLoad          bool
}

func (a *App) galleryEmptyLabel(t *Tab) string {
	return a.paneEmptySpecFor(t).title
}

func (a *App) viewGalleryWorkspace(c *ui.Context, t *Tab, dragState *dirPaneDragState, underlay bool) {
	if t == nil {
		return
	}
	if t.GalleryPreview == nil {
		t.GalleryPreview = a.newPreviewTab(false)
	}
	if vp := a.galleryViewportWidth(t); vp > 0 && abs32(vp-t.galleryViewportW) > 2 {
		t.galleryViewportW = vp
		a.ensureGallerySelectionVisible(t, false)
	}
	if !t.galleryPreviewDue.IsZero() {
		now := c.Now()
		if now.Before(t.galleryPreviewDue) {
			c.After(t.galleryPreviewDue.Sub(now))
		} else {
			a.flushGalleryPreview(t)
		}
	}
	p := a.palette
	var pendingAction func()
	anyTileInteracted := false

	root := ui.Column(c.Key(fmt.Sprintf("gallery:workspace:%d", t.ID))).
		Grow(1).MinHeight(0).FillWidth().Gap(8).PaddingRight(filePaneEdgeInset).
		PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())

	root.Children(func() {
		border := p.BorderDefault
		if c.Preferences().HighContrast {
			border = p.BorderStrong
		}
		previewCard := ui.Column(c.Key(fmt.Sprintf("gallery:preview-card:%d", t.ID))).
			Grow(1).MinHeight(0).FillWidth().Radius(previewCardRadius).Clip().
			Material(previewCardMaterial(p)).Border(1, border)
		previewCard.Children(func() {
			a.viewGalleryPreviewContent(c, t)
		})

		a.viewGalleryFilmstrip(c, t, dragState, &pendingAction, &anyTileInteracted)
	})

	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) viewGalleryFilmstrip(c *ui.Context, t *Tab, dragState *dirPaneDragState, pendingAction *func(), anyTileInteracted *bool) {
	p := a.palette
	items := t.Filtered
	multiActive := len(t.SelectedSet) > 1
	syncLoad := a.win == nil

	wrap := ui.Box(c.Key(fmt.Sprintf("gallery:strip-wrap:%d", t.ID))).
		Height(galleryStripHeight).Shrink(0).FillWidth().Clip().
		Role(ui.RoleGroup).Label(a.t("gallery.strip_label")).
		Background(p.BgSidebar.Alpha(0.55)).
		Border(1, p.BorderSubtle).Radius(10)

	vp := wrap.Bounds().W
	if vp <= 0 {
		vp = a.galleryViewportWidth(t)
	}
	contentW := galleryContentWidth(len(items))
	localX := t.galleryScroll.X
	if maxX := max(float32(0), contentW-vp); localX > maxX {
		localX = maxX
	}
	start, end := galleryVisibleWindow(len(items), localX, vp)

	input := func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll {
			return false
		}
		delta := ev.DX
		if delta == 0 || abs32(ev.DY) > abs32(ev.DX) {
			delta = ev.DY
		}
		if delta == 0 {
			return false
		}
		maxX := t.galleryScroll.MaxX
		if maxX <= 0 {
			maxX = max(float32(0), galleryContentWidth(len(t.Filtered))-a.galleryViewportWidth(t))
		}
		next := max(float32(0), min(maxX, t.galleryScroll.X+delta))
		if next != t.galleryScroll.X {
			t.galleryScroll.X = next
			c.AnimationFrame()
		}
		return true
	}

	wrap.HandleInput(input)
	wrap.Children(func() {
		ui.ScrollHorizontal(c.Key(fmt.Sprintf("gallery:strip-scroll:%d", t.ID))).
			TrackScroll(&t.galleryScroll).
			Scrollbars(false).
			Fill().
			Children(func() {
				ui.Row(c.Key(fmt.Sprintf("gallery:strip-row:%d", t.ID))).
					Height(galleryStripHeight).
					Padding(galleryStripPadY, galleryStripPadX, galleryStripPadY, galleryStripPadX).
					Gap(galleryTileGap).
					AlignItems(ui.Center).
					Children(func() {
						if start > 0 {
							leftW := float32(start)*(galleryTileSize+galleryTileGap) - galleryTileGap
							ui.Box(c.Key(fmt.Sprintf("gallery:spacer-left:%d", t.ID))).Width(leftW).Shrink(0).Height(1)
						}
						for i := start; i < end; i++ {
							ent := items[i]
							a.viewGalleryTile(c, galleryTileSpec{
								key:               "gallery:item:" + string(ent.HostID) + ":" + ent.Path,
								tab:               t,
								idx:               i,
								ent:               ent,
								selected:          t.isPathSelected(ent.Path, i),
								activeItem:        i == t.SelectedIdx,
								multiActive:       multiActive,
								dragState:         dragState,
								pendingAction:     pendingAction,
								anyItemInteracted: anyTileInteracted,
								syncLoad:          syncLoad,
							})
						}
						if end < len(items) {
							rightW := float32(len(items)-end)*(galleryTileSize+galleryTileGap) - galleryTileGap
							ui.Box(c.Key(fmt.Sprintf("gallery:spacer-right:%d", t.ID))).Width(rightW).Shrink(0).Height(1)
						}
					})
			})
	})
	if _, over := ui.DragOver[DragPayload](wrap); over || wrap.FileDragOver() {
		a.galleryAutoScrollDuringDrag(c, t, wrap)
	}
	if wrap.Clicked() && !*anyTileInteracted {
		a.handleDirBlankClick(t)
	}
}

func (a *App) galleryAutoScrollDuringDrag(c *ui.Context, t *Tab, wrap ui.Element) {
	px, _, ptrOver := wrap.PointerPosition()
	b := wrap.Bounds()
	if !ptrOver || b.W <= 0 {
		return
	}
	edge := min(float32(56), b.W*0.2)
	dir := float32(0)
	if px < edge {
		dir = -1
	} else if px > b.W-edge {
		dir = 1
	}
	if dir == 0 {
		return
	}
	maxX := t.galleryScroll.MaxX
	if maxX <= 0 {
		maxX = max(float32(0), galleryContentWidth(len(t.Filtered))-a.galleryViewportWidth(t))
	}
	next := max(float32(0), min(maxX, t.galleryScroll.X+dir*18))
	if next != t.galleryScroll.X {
		t.galleryScroll.X = next
		c.AnimationFrame()
	}
}

func galleryVisibleWindow(n int, x, viewportW float32) (start, end int) {
	if n <= 0 {
		return 0, 0
	}
	step := galleryTileSize + galleryTileGap
	if viewportW <= 0 {
		viewportW = 320
	}
	first := int(math.Floor(float64((x-galleryStripPadX)/step))) - galleryOverscan
	last := int(math.Ceil(float64((x+viewportW-galleryStripPadX)/step))) + galleryOverscan
	if first < 0 {
		first = 0
	}
	if last > n {
		last = n
	}
	if first >= n {
		first = max(0, n-1)
	}
	if last <= first {
		last = min(n, first+1)
	}
	return first, last
}

func (a *App) viewGalleryTile(c *ui.Context, spec galleryTileSpec) {
	p := a.palette
	ent := spec.ent
	isMacApp := a.isLocalMacApp(ent)
	isImg := ent.HostID == provider.LocalHostID && !ent.IsDir && !ent.IsCloudOnly() && IsRasterImageExt(entryIconExtension(ent))

	item := ui.Column(c.Key(spec.key)).
		Width(galleryTileSize).Height(galleryTileSize).Shrink(0).
		Radius(12).Border(1, transparentOf(p.BorderSubtle)).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.entryDisplayName(ent))
	item = a.attachEntryDrag(item, spec.tab, ent, spec.idx)
	a.glassTooltip(c, item, a.entryDisplayName(ent))
	menuOpen := a.entryContextMenu(c, item, spec.tab, ent, spec.selected)

	targetBg := transparentOf(p.BgHover)
	if spec.selected {
		targetBg = p.BgActive
	} else if item.Hovered() {
		targetBg = p.BgHover
	}
	bg := item.AnimateColor("gallery-tile-bg", targetBg, hoverColorAnim)
	if spec.selected {
		item.Border(1, p.BorderDefault)
	} else if menuOpen {
		item.Border(1, p.BorderDefault)
	}
	item.Background(bg)

	item.Children(func() {
		art := ui.Box(c.Key(spec.key+":art")).
			Size(galleryArtworkSize, galleryArtworkSize).
			AlignItems(ui.Center).Justify(ui.Center)
		art.Children(func() {
			if isImg {
				if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 320, spec.syncLoad); asset != nil && asset.Bitmap != nil {
					img := ui.Image(c, asset.Bitmap).Size(galleryArtworkSize, galleryArtworkSize).Fit(ui.Cover).Radius(8)
					if ent.IsHidden {
						img.Opacity(hiddenEntryIconOpacity)
					}
					return
				}
			}
			render := func() {
				a.viewGalleryFileIcon(c, ent, galleryArtworkSize, galleryArtworkSize, 160, spec.syncLoad)
			}
			if ent.IsHidden {
				ui.Box(c).Opacity(hiddenEntryIconOpacity).Children(render)
			} else {
				render()
			}
			a.viewGridCloudBadge(c, ent)
			if ent.IsDir && spec.tab != nil && spec.tab.childDirAccess(ent.HostID, ent.Path) != nil {
				a.viewGalleryPermissionBadge(c, ent)
			}
		})

		if spec.multiActive {
			chk := ui.Box(c).Absolute().Left(6).Top(6).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
			if spec.selected {
				chk.Background(p.TechBlue).Children(func() {
					ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(ui.Hex("#FFFFFF"))
				})
			} else {
				chk.Background(p.BgCanvas.Alpha(0.75)).Border(1, p.BorderDefault)
			}
		}
	})

	if ent.IsDir && !isMacApp {
		if a.attachDirDrop(item, ent.HostID, ent.Path, func(fn func()) { *spec.pendingAction = fn }) {
			item.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
	}
	if a.handleEntryClick(c, item, spec.tab, spec.idx, ent, menuOpen, nil, spec.pendingAction) {
		*spec.anyItemInteracted = true
	}
}

func (a *App) viewGalleryPermissionBadge(c *ui.Context, ent provider.Entry) {
	p := a.palette
	badge := ui.Box(c.Key("gallery-dir-perm-badge:"+ent.Path)).
		Absolute().Right(6).Bottom(6).Size(18, 18).Radius(99).
		Background(p.BgCanvas.Alpha(0.90)).Border(1, p.BorderDefault).
		AlignItems(ui.Center).Justify(ui.Center)
	badge.Children(func() {
		ui.Icon(c, theme.IconLock).Size(10, 10).TextColor(p.AccentWarning)
	})
}

func (a *App) viewGalleryFileIcon(c *ui.Context, ent provider.Entry, nativeSize, standardSize float32, pixelSize int, syncLoad bool) {
	if a.usesNativeFileIcon(ent) {
		if asset := a.thumbs.GetFileIcon(ent.Path, ent.ModTime.UnixNano(), pixelSize, syncLoad); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(nativeSize, nativeSize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	if a.usesRemoteAppIcon(ent) {
		if asset := a.thumbs.GetRemoteFileIcon(ent.HostID, ent.Path, ent.ModTime.UnixNano(), pixelSize, syncLoad); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(nativeSize, nativeSize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	ui.Image(c, entryIcon(ent)).Size(standardSize, standardSize)
}

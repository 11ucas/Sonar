package mainwin

import (
	"math"

	"github.com/11ucas/sonar/internal/provider"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSidebar(c *ui.Context) {
	p := a.palette
	t := a.curTab()

	ui.Column(c).Fill().Background(p.BgSidebar).Children(func() {
		// Top window chrome band, vertically centered with the right-side feature bar.
		ui.Row(c).FillWidth().Height(dirPaneTabsHeaderHeight).Padding(dirPaneTabsTopPad, 8, dirPaneFeatureBottomPad, 0).AlignItems(ui.Center).Gap(4).DragWindow().Children(func() {
			if a.isMacChrome() {
				a.viewMacTrafficLights(c)
			}
			ui.Box(c).Grow(1).FillHeight().DragWindow()
			toggleBtn := a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_hide"))
			a.sidebarToggleBounds = toggleBtn.Bounds()
			if toggleBtn.Clicked() {
				a.setSidebarOpen(false)
			}
			searchBtn := a.iconBtn(c, theme.IconSearch, a.t("sidebar.quick_jump"))
			a.sidebarSearchBounds = searchBtn.Bounds()
			if searchBtn.Clicked() {
				a.markWindowInteracted()
				a.openQuickJump()
			}
		})

		// Pinned Device Selector positioned cleanly below the window chrome bar
		ui.Box(c).FillWidth().Padding(2, 8, 6, 8).Children(func() {
			a.viewDeviceSelector(c)
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(0, 8, 16, 8).Gap(2).Children(func() {
				// FAVORITES (also drag-and-drop move/transfer targets; drop folders onto header to pin!)
				favHeader := a.sidebarSectionLabel(c.Key("sidebar:fav-header"), a.t("sidebar.favorites"))
				canEditFavorites := a.canEditFavoritesForHost(t.HostID)
				if payload, over := ui.DragOver[DragPayload](favHeader); canEditFavorites && over && len(a.payloadFavoriteDirsForHost(t, payload)) > 0 {
					favHeader.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
				if payload, ok := ui.Drop[DragPayload](favHeader); canEditFavorites && ok {
					for _, dir := range a.payloadFavoriteDirsForHost(t, payload) {
						a.addFavoriteForHost(t.HostID, dir)
					}
				}
				if canEditFavorites {
					favHeader.PopoverMenu(func(m *ui.Menu) {
						if m.Item(a.t("menu.reset_favorites")).Chosen() {
							a.resetDefaultFavoritesForHost(t.HostID)
						}
					}, a.contextMenuOptions())
				}

				a.viewSidebarRecentRow(c, t)

				favorites, favoritesLoading := a.favoritesForHost(t.HostID)
				canReorderFavs := canEditFavorites && !favoritesLoading && len(favorites) > 1
				if canReorderFavs {
					a.favDrag.beginFrame(c, favorites)
				}
				var (
					releasedFavPath    string
					releasedFavVisualY float32
					skipPathThisFrame  = a.favDrag.skipDraggablePath
				)
				a.favDrag.skipDraggablePath = ""

				for idx, fav := range favorites {
					favIdx := idx
					favItem := fav
					active := t.CategoryID == "" && samePathForHost(t.HostID, t.Dir, favItem.Path)
					row := a.sidebarRowWithBadge(c.Key("sidebar:fav:"+string(t.HostID)+":"+favItem.Path), favItem.Icon, favoriteIconColorForKind(p, favItem.Kind), a.favoriteDisplayLabelForHost(t.HostID, favItem), a.favoriteHomeBadgeForHost(t.HostID, favItem), 0, false, active, ui.Color{}).
						Drag(SidebarDragPayload{
							Kind:   SidebarDragFavorite,
							HostID: t.HostID,
							Path:   favItem.Path,
							Name:   a.favoriteDisplayLabelForHost(t.HostID, favItem),
						})
					if canReorderFavs {
						step := a.favDrag.effectiveStep()
						if lb := row.LayoutBounds(); lb.H > 0 {
							step = lb.H + 2
						}
						rowOff := a.favDrag.rowOffset(favItem.Path)
						if skipPathThisFrame != favItem.Path {
							bounds := ui.Rect{
								Y: -float32(favIdx) * step,
								H: float32(len(favorites)-1) * step,
							}
							row.Draggable(rowOff, ui.DraggableOptions{
								Axis:      ui.Vertical,
								Bounds:    &bounds,
								Animation: favDragSettleAnim,
							})
						}
						if row.Dragging() {
							a.favDrag.active = true
							a.favDrag.path = favItem.Path
							a.favDrag.startIdx = favIdx
							a.favDrag.step = step
							draggedY := row.DragOffset().Y
							targetIdx := favIdx
							// Only reorder while the pointer stays within the sidebar column;
							// dragging horizontally out onto a directory pane opens a tab/split.
							px, _, _ := row.PointerPosition()
							lb := row.LayoutBounds()
							inSidebarX := lb.W <= 0 || (px >= -16 && px <= lb.W+16)
							if inSidebarX {
								targetIdx = int(math.Round(float64(float32(favIdx) + draggedY/step)))
								if targetIdx < 0 {
									targetIdx = 0
								} else if targetIdx >= len(favorites) {
									targetIdx = len(favorites) - 1
								}
							}
							a.favDrag.targetIdx = targetIdx
							liftScale := row.AnimateTo("fav-drag-scale", 1.018, favDragLiftAnim)
							row.ZIndex(10).
								Scale(liftScale, liftScale).
								Background(p.BgActive).
								Border(1, p.BorderDefault).
								Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.22)).
								Cursor(ui.CursorGrabbing)
						} else {
							row.AnimateTo("fav-drag-scale", 1.0, favDragLiftAnim)
							if a.favDrag.active && a.favDrag.path == favItem.Path {
								releasedFavPath = favItem.Path
								releasedFavVisualY = row.DragOffset().Y
							} else {
								targetShift := a.favDrag.siblingTargetShift(favIdx)
								if shiftY := a.favDrag.stepSlotAnim(c, favItem.Path, targetShift); shiftY != 0 {
									row.Translate(0, shiftY)
								}
							}
						}
					}
					if _, over := ui.DragOver[DragPayload](row); over {
						row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
					}
					if payload, ok := ui.Drop[DragPayload](row); ok {
						a.handleDropToDir(payload, t.HostID, favItem.Path)
					}
					row.PopoverMenu(func(m *ui.Menu) {
						a.buildFavoriteContextMenu(m, favItem, t.HostID, favIdx, len(favorites))
					}, a.contextMenuOptions())
					if row.Clicked() {
						a.navigateTo(t, t.HostID, favItem.Path, "")
					}
				}
				if canReorderFavs && releasedFavPath != "" {
					step := a.favDrag.effectiveStep()
					targetIdx := a.favDrag.targetIdx
					startIdx := a.favDrag.startIdx
					a.favDrag.active = false
					a.favDrag.path = ""
					*a.favDrag.rowOffset(releasedFavPath) = ui.Point{}
					if targetIdx != startIdx {
						oldFavs := append([]favoriteItem(nil), favorites...)
						if a.moveFavoriteToIndexForHost(t.HostID, releasedFavPath, targetIdx) {
							newFavs := a.favorites
							if t.HostID != provider.LocalHostID {
								newFavs, _ = a.favoritesForHost(t.HostID)
							}
							a.favDrag.seedReorderTransition(oldFavs, newFavs, releasedFavPath, releasedFavVisualY, step)
							a.favDrag.skipDraggablePath = releasedFavPath
							c.AnimationFrame()
						}
					}
				}
				if favoritesLoading && a.favoritesSkeleton.visible {
					a.viewSidebarFavoritesSkeleton(c)
				} else if !favoritesLoading && len(favorites) == 0 {
					ui.Row(c.Key("sidebar:fav-empty")).FillWidth().Padding(4, 8).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("sidebar.favorites_empty")).FontSize(12).TextColor(p.TextMuted).Grow(1)
						if canEditFavorites {
							resetBtn := ui.Box(c.Key("sidebar:fav-reset")).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer)
							if resetBtn.Hovered() {
								resetBtn.Background(p.BgHover)
							}
							resetBtn.Children(func() {
								ui.Text(c, a.t("sidebar.favorites_reset")).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
							})
							if resetBtn.Clicked() {
								a.resetDefaultFavoritesForHost(t.HostID)
							}
						}
					})
				}

				a.viewSidebarLocationsSection(c, t)

				// Finder-native tags (host-scoped, index-backed only). SSH-only Macs
				// support direct tag edits but intentionally have no tag library.
				a.viewNativeTagSidebar(c, t)
			})
		})

		// Bottom-pinned Settings button (left-aligned like other sidebar rows, plus optional tech-blue update capsule)
		ui.Box(c).FillWidth().Padding(8, 8, 10, 8).Children(func() {
			upd := a.updateState()
			hasUpdate := upd.HasUpdate()
			btn := ui.Row(c.Key("sidebar:settings-btn")).FillWidth().Height(32).PaddingX(8).Gap(7).
				AlignItems(ui.Center).Justify(ui.Start).Radius(6).
				Cursor(ui.CursorPointer)
			a.glassTooltip(c, btn, a.t("sidebar.settings_tip"))
			targetBtnBg := transparentOf(p.BgHover)
			targetBtnFg := p.TextSecondary
			if a.settingsOpen {
				targetBtnBg = p.BgActive
				targetBtnFg = p.TextPrimary
			} else if btn.Hovered() {
				targetBtnBg = p.BgHover
				targetBtnFg = p.TextPrimary
			}
			btnBg := btn.AnimateColor("bg", targetBtnBg, hoverColorAnim)
			fg := btn.AnimateColor("fg", targetBtnFg, hoverColorAnim)
			if btnBg.A > 0 {
				btn.Background(btnBg)
			}
			var pillClicked, syncIconClicked bool
			btn.Children(func() {
				ui.Icon(c, theme.IconSettings).Size(15, 15).TextColor(fg)
				ui.Text(c, a.t("sidebar.settings")).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
				if hasUpdate {
					pill := ui.Box(c.Key("sidebar:update-pill")).Padding(2, 7).Radius(99).
						Cursor(ui.CursorPointer)
					a.glassTooltip(c, pill, a.t("sidebar.new_version_tip"))
					targetPillBg := p.TechBlue
					if pill.Hovered() {
						targetPillBg = p.TechBlueHover
					}
					pill.Background(pill.AnimateColor("bg", targetPillBg, hoverColorAnim))
					pill.Children(func() {
						ui.Text(c, a.t("sidebar.new_version")).FontSize(10).FontWeight(600).
							TextColor(ui.Hex("#FFFFFF")).SingleLine()
					})
					if pill.Clicked() {
						pillClicked = true
					}
				}
				if badge := a.syncGlobalBadge(); badge.Kind != sonarsync.BadgeNone {
					ui.Spacer(c)
					tip := a.syncBadgeTooltip(badge, false)
					iconEl := a.viewSyncStatusIcon(c, "sidebar:sync-status", badge, tip, 15)
					if iconEl.Clicked() {
						syncIconClicked = true
					}
				}
			})
			if syncIconClicked {
				a.OpenSettingsModal(SettingsTabSync)
			} else if pillClicked {
				a.OpenSettingsModal(SettingsTabAbout)
			} else if btn.Clicked() {
				a.OpenSettingsModal(SettingsTabGeneral)
			}
		})
	})
}

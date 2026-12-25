package mainwin

import (
	"fmt"
	"math"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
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

func (a *App) viewMacTrafficLights(c *ui.Context) {
	// When running inside a real macOS window with native AppKit traffic lights,
	// reserve their exact inset width so no UI element overlaps them.
	if a.win != nil {
		tb := c.TitleBar()
		if tb.Left > 0 {
			ui.Box(c).Width(tb.Left + 4).FillHeight().DragWindow()
			return
		}
		if a.win.IsFullScreen() {
			ui.Box(c).Width(12).FillHeight().DragWindow()
			return
		}
	}

	// Render macOS 3-color traffic lights vertically centered inside the top bar.
	var grpHovered bool
	grp := ui.Row(c).FillHeight().Padding(0, 6, 0, 14).AlignItems(ui.Center).Gap(8)
	grpHovered = grp.Hovered()
	grp.Children(func() {
		lights := []struct {
			fill    ui.Color
			border  ui.Color
			glyph   string
			glyphFg ui.Color
			tip     string
			onClick func()
		}{
			{
				fill:    ui.Hex("#FF5F57"),
				border:  ui.Hex("#E0443E"),
				glyph:   "×",
				glyphFg: ui.Hex("#4D0000"),
				tip:     a.t("window.close"),
				onClick: a.closeWindow,
			},
			{
				fill:    ui.Hex("#FEBC2E"),
				border:  ui.Hex("#DEA123"),
				glyph:   "−",
				glyphFg: ui.Hex("#995700"),
				tip:     a.t("window.minimize"),
				onClick: a.minimizeWindow,
			},
			{
				fill:    ui.Hex("#28C840"),
				border:  ui.Hex("#1AAB29"),
				glyph:   "+",
				glyphFg: ui.Hex("#006500"),
				tip:     a.t("window.maximize"),
				onClick: a.toggleFullScreenWindow,
			},
		}
		for i, l := range lights {
			light := l
			dot := ui.Box(c).Size(12, 12).Radius(99).Background(light.fill).Border(1, light.border).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			if i == 0 {
				a.trafficLightsBounds = dot.Bounds()
			}
			a.glassTooltip(c, dot, light.tip)
			dot.Children(func() {
				if grpHovered {
					ui.Text(c, light.glyph).FontSize(9).FontWeight(700).TextColor(light.glyphFg)
				}
			})
			if dot.Clicked() {
				light.onClick()
			}
		}
	})
}

func (a *App) viewWinLinuxControls(c *ui.Context) {
	p := a.palette
	ui.Row(c).FillHeight().AlignItems(ui.Center).Gap(2).Children(func() {
		// Subtle vertical divider separating toolbar/badge from window controls
		ui.Box(c).Width(1).Height(16).Margin(0, 6, 0, 2).Background(p.BorderSubtle)

		// Minimize button
		minBtn := ui.Box(c).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer)
		a.glassTooltip(c, minBtn, a.t("window.minimize"))
		minCol := p.TextSecondary
		if minBtn.Hovered() {
			minBtn.Background(p.BgHover)
			minCol = p.TextPrimary
		}
		minBtn.Children(func() {
			ui.Icon(c, theme.IconWinMinimize).Size(13, 13).TextColor(minCol)
		})
		if minBtn.Clicked() {
			a.minimizeWindow()
		}

		// Maximize / Restore button (supports Windows 11 Snap Layouts via MaximizeButton)
		maxIcon := theme.IconWinMaximize
		maxTip := a.t("window.maximize")
		if a.isWindowMaximized() {
			maxIcon = theme.IconWinRestore
			maxTip = a.t("window.restore")
		}
		maxBtn := ui.Box(c).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).MaximizeButton()
		a.glassTooltip(c, maxBtn, maxTip)
		maxCol := p.TextSecondary
		if maxBtn.Hovered() {
			maxBtn.Background(p.BgHover)
			maxCol = p.TextPrimary
		}
		maxBtn.Children(func() {
			ui.Icon(c, maxIcon).Size(12, 12).TextColor(maxCol)
		})
		if maxBtn.Clicked() {
			a.toggleMaximizeWindow()
		}

		// Close button
		closeBtn := ui.Box(c).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer)
		a.glassTooltip(c, closeBtn, a.t("window.close"))
		closeCol := p.TextSecondary
		if closeBtn.Hovered() {
			closeBtn.Background(p.AccentDanger)
			closeCol = ui.Hex("#FFFFFF")
		}
		closeBtn.Children(func() {
			ui.Icon(c, theme.IconWinClose).Size(13, 13).TextColor(closeCol)
		})
		if closeBtn.Clicked() {
			a.closeWindow()
		}
	})
}

func (a *App) viewDeviceSelector(c *ui.Context) {
	p := a.palette
	curHost := a.currentHostInfo()

	selectorBtn := ui.Row(c.Key("device-selector-trigger")).FillWidth().Height(32).PaddingX(9).Gap(7).
		AlignItems(ui.Center).Radius(7).
		Cursor(ui.CursorPointer)
	a.glassTooltip(c, selectorBtn, a.t("device.selector_tip"))

	targetBg := p.BgHover
	targetBorder := p.BorderSubtle
	if a.deviceMenuOpen {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
	} else if selectorBtn.Hovered() {
		targetBg = p.BgActive
		targetBorder = p.BorderDefault
	}
	triggerBg := selectorBtn.AnimateColor("bg", targetBg, hoverColorAnim)
	triggerBorder := selectorBtn.AnimateColor("border", targetBorder, hoverColorAnim)

	selectorBtn.Background(triggerBg).Border(1, triggerBorder).Children(func() {
		ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
		ui.Text(c, a.hostDisplayName(curHost)).FontSize(12.5).FontWeight(600).
			TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
		if curHost.Kind == "daemon" {
			a.viewConnectionPathBadge(c, curHost.Path)
		}
		a.viewAnimatedChevron(c, "device-selector-chevron", a.deviceMenuOpen, 12, p.TextMuted)
	})
	if selectorBtn.Clicked() {
		a.deviceMenuOpen = !a.deviceMenuOpen
	}

	ui.PopoverBase(c, selectorBtn, &a.deviceMenuOpen, func(panel ui.Element) {
		panel.MinWidth(max(selectorBtn.Bounds().W, 220)).MaxWidth(280).
			Margin(4, 0, 0, 0).Padding(5).Radius(8).
			Transition(dropdownTransition)
		a.styleGlassPanel(panel)

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for _, h := range a.eng.Registry.Hosts() {
				host := h
				isActive := host.ID == curHost.ID
				dotColor := p.TextMuted
				if host.Online {
					dotColor = p.AccentSuccess
				}
				row := ui.Row(c.Key("device-row:" + host.ID)).FillWidth().Height(32).PaddingX(6).Gap(4).AlignItems(ui.Center).Radius(6)
				targetRowBg := transparentOf(p.BgHover)
				targetTextCol := p.TextSecondary
				weight := 400
				if isActive {
					targetRowBg = popupSelectedBackground(p)
					targetTextCol = p.TextPrimary
					weight = 500
				} else if row.Hovered() {
					targetRowBg = popupHoverBackground(p)
					targetTextCol = p.TextPrimary
				}
				rowBg := row.AnimateColor("bg", targetRowBg, hoverColorAnim)
				textCol := row.AnimateColor("fg", targetTextCol, hoverColorAnim)
				if rowBg.A > 0 {
					row.Background(rowBg)
				}
				row.Children(func() {
					itemBtn := ui.Row(c).Grow(1).MinWidth(0).FillHeight().Gap(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
						ui.Box(c).Size(6, 6).Radius(99).Background(dotColor)
						ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
						ui.Text(c, a.hostDisplayName(host)).FontSize(12.5).FontWeight(weight).
							TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
						a.viewDeviceKindBadge(c, host.Kind, host.Badge)
						if host.Kind == "daemon" {
							a.viewConnectionPathBadge(c, host.Path)
						}
						if isActive {
							ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
						}
					})
					if itemBtn.Clicked() {
						a.SelectDevice(host.ID, host.HomeDir)
					}

					if host.ID != provider.LocalHostID {
						rmBtn := ui.Box(c).Padding(3).Radius(4).Cursor(ui.CursorPointer).
							Role(ui.RoleButton).Label(a.t("device.remove_host"))
						a.glassTooltip(c, rmBtn, a.t("device.remove_host"))
						rmBtn.Children(func() {
							ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(p.TextMuted)
						})
						if rmBtn.Clicked() {
							a.confirmRemoveRemoteHost(host.ID, a.hostDisplayName(host))
						}
					}
				})
			}

			// Divider
			ui.Box(c).FillWidth().Height(1).Margin(3, 4).Background(p.BorderSubtle)

			// Bottom option: Add Device
			addRow := ui.Row(c.Key("device-add-row")).FillWidth().Height(30).PaddingX(8).Gap(8).
				AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
			targetAddBg := transparentOf(p.BgHover)
			if addRow.Hovered() {
				targetAddBg = popupHoverBackground(p)
			}
			addBg := addRow.AnimateColor("bg", targetAddBg, hoverColorAnim)
			if addBg.A > 0 {
				addRow.Background(addBg)
			}
			addRow.Children(func() {
				ui.Icon(c, theme.IconPlus).Size(14, 14).TextColor(p.TextSecondary)
				ui.Text(c, a.t("device.add_device")).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().Grow(1)
			})
			if addRow.Clicked() {
				a.deviceMenuOpen = false
				a.openAddHostModal()
			}
		})
	})
}

func (a *App) sidebarSectionLabel(c *ui.Context, title string) ui.Element {
	return ui.Box(c).FillWidth().Padding(12, 8, 4, 8).Radius(6).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(a.palette.TextMuted)
	})
}

func (a *App) sidebarRow(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
	return a.sidebarRowWithBadge(c, icon, iconColor, label, "", count, countLoading, active, statusDot)
}

func (a *App) sidebarRowWithBadge(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label, badge string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
	p := a.palette
	row := ui.Row(c).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetText = p.TextPrimary
	} else if row.Hovered() {
		targetBg = p.BgHover
		targetText = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	if iconColor == (ui.Color{}) {
		iconColor = textCol
	}
	return row.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
		}
		if badge != "" {
			ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().Shrink(0)
				ui.Box(c).Padding(1, 7).Radius(99).Background(p.TechBlueBg).MinWidth(0).Shrink(1).Children(func() {
					ui.Text(c, badge).FontSize(11).FontWeight(500).TextColor(p.TechBlueText).SingleLine().TruncateMiddle()
				})
			})
		} else {
			ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		}
		if countLoading {
			a.viewSidebarCountPillSkeleton(c)
		} else if count > 0 {
			pill := ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg)
			if count >= 1000 {
				a.glassTooltip(c, pill, formatCommas(int64(count)))
			}
			pill.Children(func() {
				ui.Text(c, formatCompactCount(count)).FontSize(11).FontWeight(500).TextColor(p.AccentInfo).SingleLine()
			})
		}
		if statusDot != (ui.Color{}) {
			ui.Box(c).Size(6, 6).Radius(99).Background(statusDot)
		}
	})
}

func (a *App) macTrafficLightInset(c *ui.Context) float32 {
	if a.win != nil {
		tb := c.TitleBar()
		if tb.Left > 0 {
			return tb.Left + 4
		}
		if a.win.IsFullScreen() {
			return 12
		}
	}
	// Simulated macOS traffic lights width: 14 left pad + 3*12 dots + 2*8 gaps + 6 right pad = 72.
	return 72
}

func (a *App) viewCollapsedSidebarControls(c *ui.Context, wsPadLeft float32) {
	const (
		btnW = topbarControlSize
		gap  = float32(6)
	)
	if a.isMacChrome() {
		macInset := a.macTrafficLightInset(c)
		fullW := macInset + gap + btnW + gap
		slotW := fullW - a.sidebarRenderedSpan - wsPadLeft
		if slotW <= 0.5 {
			return
		}
		if slotW > fullW {
			slotW = fullW
		}
		alpha := slotW / fullW
		if alpha > 1 {
			alpha = 1
		}
		slot := ui.Row(c.Key("ws:collapsed-lead")).Width(slotW).FillHeight().
			AlignItems(ui.Center).Justify(ui.End).Shrink(0).Clip()
		if alpha < 1 {
			slot.Opacity(alpha)
		}
		slot.Children(func() {
			ui.Row(c.Key("inner")).Width(fullW).FillHeight().
				Padding(0, gap, 0, 0).AlignItems(ui.Center).Gap(gap).Shrink(0).Children(func() {
				a.viewMacTrafficLights(c)
				toggleBtn := a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_show"))
				a.sidebarToggleBounds = toggleBtn.Bounds()
				if toggleBtn.Clicked() {
					a.setSidebarOpen(true)
				}
			})
		})
		return
	}

	rev := 1 - a.sidebarOpenProgress
	if rev <= 0.001 {
		return
	}
	fullW := btnW + gap
	slotW := fullW * rev
	slot := ui.Row(c.Key("ws:collapsed-lead")).Width(slotW).FillHeight().
		AlignItems(ui.Center).Justify(ui.Start).Shrink(0).Clip()
	if rev < 1 {
		slot.Opacity(rev)
	}
	slot.Children(func() {
		ui.Row(c.Key("inner")).Width(fullW).FillHeight().
			Padding(0, gap, 0, 0).AlignItems(ui.Center).Shrink(0).Children(func() {
			if a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_show")).Clicked() {
				a.setSidebarOpen(true)
			}
		})
	})
}

func (a *App) viewWorkspace(c *ui.Context) {
	p := a.palette
	renderMain := func() {
		if active := a.activeLocalJobs(); len(active) > 0 {
			ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
				a.viewLocalOpsBanner(c, active)
				ui.Box(c).Grow(1).FillWidth().Children(func() {
					a.viewDirArea(c)
				})
			})
			return
		}
		ui.Box(c).Fill().Background(p.BgCanvas).Children(func() {
			a.viewDirArea(c)
		})
	}
	if devTab := a.activeDevModeTab(); devTab != nil {
		singlePane := a.dirLeafCount() == 1
		ui.Box(c.Key("workspace:dev-mode")).Fill().Background(p.BgCanvas).Children(func() {
			ui.Row(c.Key("workspace:dev-mode-row")).Fill().Children(func() {
				ui.Box(c.Key("workspace:dev-main")).Grow(1).MinWidth(0).FillHeight().Children(func() {
					renderMain()
				})
				a.viewDevModeSidebar(c, devTab)
			})
			// Dev Mode's top bar spans the entire workspace, passing across the
			// right-hand Dev sidebar so sidebar content starts beneath it.
			if singlePane {
				if pane := a.activeDirPane(); pane != nil {
					a.viewDirPaneTopBar(c, pane, pane.activeTab(), dirPanePos{topEdge: true, topLeft: true, topRight: true}, 1)
				}
			}
		})
		return
	}
	renderMain()
}

// filePaneEdgeInset keeps file pane content away from the pane edges.
// Scroll containers extend to the right edge to keep their scrollbars flush.
const filePaneEdgeInset float32 = 14

// filePaneTopInset separates file pane content from the feature bar.
// The feature bar glass extends across this inset so the sticky column
// header reads as part of the same translucent surface.
const filePaneTopInset float32 = 8

// filePaneBottomInset leaves room to start a marquee below the last item.
const filePaneBottomInset float32 = 24

// fileTreeScrollbarStyle draws the thumb on the outer edge of its track,
// with no gap at either end, so the bar meets the pane edge.
func fileTreeScrollbarStyle() ui.ScrollbarStyle {
	return ui.ScrollbarStyle{TrackWidth: 6, ThumbWidth: 6, Flush: true}
}

func (a *App) stickyFileListHeader(c *ui.Context, key string, top float32) ui.Element {
	header := ui.Row(c.Key(key)).
		Absolute().Top(top).Left(0).Right(filePaneEdgeInset).Height(fileListHeaderHeight).
		PaddingX(fileListRowPadX).AlignItems(ui.Center).Gap(fileListColumnGap).
		BorderWidth(0, 0, 1, 0).BorderColor(a.palette.BorderSubtle).
		PassThrough().ZIndex(2)
	a.fileListHeaderGlassBackground(c, key, fileListHeaderHeight)
	return header
}

func (a *App) filePaneUnderlaysTopbar(t *Tab) bool {
	if t == nil ||
		t.DirAccess != nil || t.ErrMsg != "" || t.browsingSkeletonVisible() {
		return false
	}
	if a.isGalleryActive(t) {
		return false
	}
	if a.effectiveViewMode(t) == ViewTree {
		return len(t.TreeRows) > 0
	}
	return len(t.Filtered) > 0
}

func (a *App) viewFilePane(c *ui.Context, t *Tab, dragState *dirPaneDragState) {
	p := a.palette
	underlay := a.filePaneUnderlaysTopbar(t)

	paneShell := ui.Box(c).Fill()
	if t.CategoryID == "" {
		var pendingPaneDrop func()
		var paneDropHovered bool
		if a.isGalleryActive(t) {
			paneDropHovered = a.attachDirDrop(paneShell, t.HostID, t.Dir, func(fn func()) { pendingPaneDrop = fn })
		} else {
			paneDropHovered = a.attachDirDropWithSplit(c, paneShell, t.HostID, t.Dir, dragState, func(fn func()) { pendingPaneDrop = fn })
		}
		if paneDropHovered {
			paneShell.Border(1, p.AccentInfo)
		}
		if pendingPaneDrop != nil {
			pendingPaneDrop()
		}
	}
	paneTopPad := dirPaneTabsHeaderHeight + filePaneTopInset
	if underlay {
		paneTopPad = 0
	}
	paneShell.Children(func() {
		ui.Column(c.Key("file-pane-content")).Fill().Padding(paneTopPad, 0, 0, filePaneEdgeInset).Gap(8).Children(func() {
			ui.Column(c.Key("directory:results")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				switch {
				case t.appResourceView() && t.AppResourcePermissionBlocked:
					a.viewAppResourceErrorState(c, t, true)
				case t.appResourceView() && t.AppResourceError != "":
					a.viewAppResourceErrorState(c, t, false)
				case t.DirAccess != nil:
					a.viewDirPermissionFallback(c, t)
				case t.RemoteUnavailable != "":
					a.viewRemoteHostFallback(c, t)
				case t.ErrMsg != "":
					ui.Box(c).Padding(16).Children(func() {
						ui.Text(c, a.tf("pane.error_prefix", t.ErrMsg)).FontSize(12.5).TextColor(p.AccentDanger)
					})
				case t.browsingSkeletonVisible():
					a.viewFolderSkeleton(c, t)
				default:
					a.viewDirectoryResults(c, t, dragState, underlay)
				}
			})
			if isS3Host(t.HostID) && t.CategoryID == "" {
				a.viewS3DirectoryFooter(c, t)
			}
			if t.trashView() {
				a.viewTrashViewFooter(c, t)
			} else if a.isTrashDir(t.HostID, t.Dir) && t.CategoryID == "" {
				a.viewTrashDirectoryFooter(c, t)
			}
		})
	})
}

func (a *App) viewDirectoryResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, underlay bool) {
	if t.trashView() {
		topOffset := float32(0)
		if underlay {
			topOffset = dirPaneTabsHeaderHeight + filePaneTopInset
		}
		a.viewTrashListResults(c, t, dragState, topOffset)
		return
	}
	mode := a.effectiveViewMode(t)
	if mode == ViewGallery {
		a.viewGalleryWorkspace(c, t, dragState, underlay)
		return
	}
	isEmpty := len(t.Filtered) == 0
	if mode == ViewTree {
		isEmpty = len(t.TreeRows) == 0
	}
	if isEmpty {
		emptyBox := ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if t.browsingResultsPending() || t.directorySearching() && t.s3PageErr != "" {
				return
			}
			a.viewPaneEmptyState(c, a.paneEmptySpecFor(t))
		})
		emptyBox.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		if emptyBox.Clicked() {
			a.handleDirBlankClick(t)
		}
		return
	}

	topOffset := float32(0)
	if underlay {
		topOffset = dirPaneTabsHeaderHeight + filePaneTopInset
	}

	if a.isTrashDirListing(t) {
		a.viewStandardListResults(c, t, dragState, topOffset, underlay, true)
		return
	}

	if t.appResourceView() {
		if mode == ViewGrid {
			gridHost := ui.Column(c.Key("folder:grid-content")).Grow(1).FillWidth().Transition(contentRevealTransition)
			gridHost.Children(func() {
				a.viewAppResourceGridResults(c, t, dragState, topOffset, gridHost)
			})
			return
		}
		a.viewAppResourceListResults(c, t, dragState, topOffset, true)
		return
	}

	if mode == ViewGrid {
		gridHost := ui.Column(c.Key("folder:grid-content")).Grow(1).FillWidth().Transition(contentRevealTransition)
		gridHost.Children(func() {
			if t.recentView() {
				a.viewRecentGridResults(c, t, dragState, topOffset, gridHost)
				return
			}
			if t.spaceView() {
				a.viewSpaceGridResults(c, t, dragState, topOffset, gridHost)
				return
			}
			a.viewGridEntries(c, t, dragState, topOffset, gridHost)
		})
		return
	}

	if mode == ViewList && a.canMultiColumnInTab(t) {
		shell := ui.Column(c.Key(fmt.Sprintf("list-mcol-shell:%d", t.ID))).Grow(1).MinHeight(0).FillWidth()
		openTarget := float32(0)
		anim := panelCollapseAnim
		if t.MultiCol.Active {
			openTarget = 1
			anim = panelExpandAnim
		}
		var openProg float32
		justFinishedClosing := false
		if t.MultiCol.Active || t.MultiCol.Closing {
			openProg = shell.AnimateTo("mcol-open", openTarget, anim)
			if !t.MultiCol.Active && shell.Settled("mcol-open") && openProg <= 0.001 {
				t.MultiCol.Closing = false
				t.MultiCol.ClosingColumns = nil
				openProg = 0
				justFinishedClosing = true
			}
		} else {
			openProg = shell.Jump("mcol-open", 0)
		}
		if t.MultiCol.Active || t.MultiCol.Closing {
			shellW := shell.Bounds().W
			shell.Children(func() {
				a.viewMultiColumnBrowser(c, t, dragState, topOffset, openProg, shellW, !t.MultiCol.Active)
			})
			return
		}
		shell.Children(func() {
			if t.recentView() {
				a.viewRecentListResults(c, t, dragState, topOffset, !justFinishedClosing)
				return
			}
			if t.spaceView() {
				a.viewSpaceListResults(c, t, dragState, topOffset, !justFinishedClosing)
				return
			}
			a.viewStandardListResults(c, t, dragState, topOffset, underlay, !justFinishedClosing)
		})
		return
	}

	if t.recentView() {
		a.viewRecentListResults(c, t, dragState, topOffset, true)
		return
	}
	if t.spaceView() {
		a.viewSpaceListResults(c, t, dragState, topOffset, true)
		return
	}

	a.viewStandardListResults(c, t, dragState, topOffset, underlay, true)
}

func (a *App) viewStandardListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, underlay bool, reveal bool) {
	p := a.palette
	mode := a.effectiveViewMode(t)
	showAdded := t.CategoryID == ""
	tree := mode == ViewTree
	trashListing := a.isTrashDirListing(t)
	// List & Tree view shared clickable sort headers
	listCol := ui.Column(c.Key("folder:list-content")).Grow(1).FillWidth()
	if reveal {
		listCol.Transition(contentRevealTransition)
	}
	listCol.Children(func() {
		header := a.stickyFileListHeader(c, "folder:column-header", topOffset)
		cols := a.fileListColumns(header, showAdded, tree)
		header.Children(func() {
			if a.sortHeaderBtn(c, t, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Shrink(1).MinWidth(0).Clicked() {
				a.toggleSortForTab(t, SortName)
			}
			a.viewFileListMetaHeaders(c, t, cols)
		})

		if tree {
			a.viewTreeEntries(c, t, cols, dragState, topOffset)
			return
		}

		items := t.Filtered
		if t.CategoryID != "" {
			t.ListState.NearEnd = 20
			t.ListState.EndReached = func(int) {
				a.loadMoreCategoryEntries(t)
			}
		} else {
			t.ListState.EndReached = nil
		}
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false
		listEl := ui.List(c.Key("folder:plain-list"), &t.ListState, len(items), func(i int) {
			ent := items[i]
			selected := t.isPathSelected(ent.Path, i)
			multiActive := len(t.SelectedSet) > 1
			rowHeight := float32(32)
			if t.CategoryID != "" || trashListing {
				rowHeight = 44
			}
			row := a.attachEntryDrag(
				ui.Row(c.Key("row:"+string(ent.HostID)+":"+ent.Path)).FillWidth().Height(rowHeight).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, i,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			if t.CategoryID != "" {
				a.glassTooltip(c, row, a.compactDisplayPath(ent.HostID, ent.Path))
			}
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if hovered {
				row.Background(p.BgHover)
			}
			if ent.IsDir && !a.isLocalMacApp(ent) {
				if a.attachDirDropWithSplit(c, row, ent.HostID, ent.Path, dragState, func(fn func()) { pendingAction = fn }) {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
			}
			syncIconClicked := false
			row.Children(func() {
				if multiActive {
					chk := ui.Box(c).Size(14, 14).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					if selected {
						chk.Background(p.TextPrimary).Children(func() {
							ui.Text(c, "✓").FontSize(9.5).FontWeight(700).TextColor(p.BgCanvas)
						})
					} else {
						chk.Border(1, p.BorderDefault)
					}
				}
				a.viewEntryRowIcon(c, ent)
				dispName := a.entryDisplayName(ent)
				nameCol := a.entryNameColor(ent)
				if t.CategoryID != "" || trashListing {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, dispName).FontSize(13).TextColor(nameCol).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
							a.viewEntryInlineTag(c, t, ent)
							a.viewEntryDirPermissionTag(c, t, ent)
							if _, clicked := a.viewEntrySyncIcon(c, "row-sync:"+string(ent.HostID)+":"+ent.Path, ent); clicked {
								syncIconClicked = true
							}
						})
						subtitle := ""
						if trashListing {
							if strings.TrimSpace(ent.TrashOriginalPath) != "" {
								subtitle = a.tf("trash.origin_prefix", ent.TrashOriginalPath)
							} else {
								subtitle = a.t("trash.origin_unknown")
							}
						} else {
							subtitle = a.compactParentPath(ent.HostID, ent.Path)
						}
						if subtitle != "" {
							ui.Text(c, subtitle).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
						}
					})
				} else {
					ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, dispName).FontSize(13).TextColor(nameCol).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						a.viewEntryInlineTag(c, t, ent)
						a.viewEntryDirPermissionTag(c, t, ent)
						if _, clicked := a.viewEntrySyncIcon(c, "row-sync:"+string(ent.HostID)+":"+ent.Path, ent); clicked {
							syncIconClicked = true
						}
					})
				}
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)
				a.viewFileListMetaCells(c, ent, cols)
			})
			if !syncIconClicked && a.handleEntryClick(c, row, t, i, ent, menuOpen, nil, &pendingAction) {
				anyItemInteracted = true
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		if !underlay {
			listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
		}
		listEl.TrackScroll(&t.listScroll)
		if listEl.Pressed() {
			a.focusPaneForTab(t)
		}
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		a.updateMarqueeSelection(c, t, listEl, &t.listScroll, itemRects, anyItemInteracted)
		if t.CategoryID != "" && t.CategoryLoadingMore && t.categorySkeleton.visible {
			a.viewCategoryLoadMoreSkeleton(c, cols)
		}
		if pendingAction != nil {
			pendingAction()
		}
	})
}

func (a *App) viewTreeEntries(c *ui.Context, t *Tab, cols fileListColumns, dragState *dirPaneDragState, topOffset float32) {
	p := a.palette
	rows := t.TreeRows
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false
	listEl := ui.List(c.Key("folder:tree-list"), &t.TreeState, len(rows), func(i int) {
		tr := rows[i]
		if tr.Kind == TreeRowLoading {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				a.viewTreeChildLoadingSkeletonRow(c, tr.Depth, 0, cols)
				a.viewTreeChildLoadingSkeletonRow(c, tr.Depth, 1, cols)
			})
			return
		}
		if tr.Kind == TreeRowError {
			ui.Row(c).FillWidth().Height(28).PaddingX(10).AlignItems(ui.Center).Children(func() {
				for d := 0; d < tr.Depth; d++ {
					ui.Box(c).Width(16).FillHeight().Padding(0, 0, 0, 7).Children(func() {
						ui.Box(c).Width(1).FillHeight().Background(p.BorderSubtle)
					})
				}
				ui.Box(c).Width(16).Height(16)
				ui.Text(c, a.tf("tree.load_error", tr.Message)).FontSize(12).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
			})
			return
		}

		if tr.Kind == TreeRowMore {
			ui.Row(c).FillWidth().Padding(2, 10+16*float32(tr.Depth)).Children(func() {
				if load := t.treeLoads[tr.ParentPath]; load != nil {
					if load.skeleton.visible {
						a.skeletonBar(c, 4).Size(64, 12)
					}
				} else if a.s3Button(c, "s3-tree-more:"+tr.ParentPath, a.t("s3.more")).Clicked() {
					anyItemInteracted = true
					a.fetchTreeDirPage(t, tr.ParentPath, t.s3TreeNext[tr.ParentPath], false, nil)
				}
				if message := t.TreeErrors[tr.ParentPath]; message != "" {
					ui.Text(c, message).FontSize(11).TextColor(p.AccentDanger).SingleLine()
				}
			})
			return
		}
		ent := tr.Entry
		selected := t.isPathSelected(ent.Path, i)
		row := a.attachEntryDrag(
			ui.Row(c.Key("trow:"+string(ent.HostID)+":"+ent.Path)).FillWidth().Height(32).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
			t, ent, i,
		)
		itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
		if row.Pressed() || row.Dragging() {
			anyItemInteracted = true
		}
		menuOpen := a.entryContextMenu(c, row, t, ent, selected)
		hovered := row.Hovered()
		if selected || menuOpen {
			row.Background(p.BgActive)
		} else if hovered {
			row.Background(p.BgHover)
		}
		isMacApp := a.isLocalMacApp(ent)
		if ent.IsDir && !isMacApp {
			if a.attachDirDropWithSplit(c, row, ent.HostID, ent.Path, dragState, func(fn func()) { pendingAction = fn }) {
				row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
			}
		}
		syncIconClicked := false
		rowActionClicked := false
		row.Children(func() {
			// Name column (checkbox + indent guides + disclosure chevron + icon + filename)
			ui.Row(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
				if multiActive {
					chk := ui.Box(c).Size(14, 14).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					if selected {
						chk.Background(p.TextPrimary).Children(func() {
							ui.Text(c, "✓").FontSize(9.5).FontWeight(700).TextColor(p.BgCanvas)
						})
					} else {
						chk.Border(1, p.BorderDefault)
					}
				}

				// Indent guides + disclosure chevron slot (zero gap so each guide sits dead-center under its parent chevron)
				ui.Row(c).FillHeight().AlignItems(ui.Center).Children(func() {
					for d := 0; d < tr.Depth; d++ {
						ui.Box(c).Width(16).FillHeight().Padding(0, 0, 0, 7).Children(func() {
							ui.Box(c).Width(1).FillHeight().Background(p.BorderSubtle)
						})
					}
					chevSlot := ui.Box(c).Size(16, 16).AlignItems(ui.Center).Justify(ui.Center)
					if ent.IsDir && !isMacApp && !t.directorySearching() {
						chevIcon := theme.IconChevronRight
						if tr.IsExpanded {
							chevIcon = theme.IconChevronDown
						}
						chevCol := p.TextMuted
						if selected || hovered {
							chevCol = p.TextSecondary
						}
						chevSlot.Children(func() {
							ui.Icon(c, chevIcon).Size(11, 11).TextColor(chevCol)
						})
					}
				})

				a.viewEntryRowIcon(c, ent)

				ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(a.entryNameColor(ent)).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
					a.viewEntryInlineTag(c, t, ent)
					a.viewEntryDirPermissionTag(c, t, ent)
					if _, clicked := a.viewEntrySyncIcon(c, "tree-sync:"+string(ent.HostID)+":"+ent.Path, ent); clicked {
						syncIconClicked = true
					}
				})
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)
			})
			a.viewFileListMetaCells(c, ent, cols)
			if hovered && a.isGitProjectMode(t) && ent.IsDir && !isMacApp && !t.directorySearching() {
				actions := ui.Row(c.Key("dev-folder-actions:" + ent.Path)).Shrink(0).AlignItems(ui.Center).Gap(2)
				actions.Children(func() {
					newFileBtn := ui.Box(c.Key("dev-folder-new-file:"+ent.Path)).Size(22, 22).Radius(5).Shrink(0).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						Role(ui.RoleButton).Label(a.t("menu.new_file"))
					a.glassTooltip(c, newFileBtn, a.t("menu.new_file"))
					newFileCol := p.TextMuted
					if newFileBtn.Hovered() {
						newFileBtn.Background(p.BgActive)
						newFileCol = p.TextPrimary
					}
					newFileBtn.Children(func() {
						ui.Icon(c, theme.IconFilePlus).Size(13, 13).TextColor(newFileCol)
					})
					if newFileBtn.Clicked() {
						rowActionClicked = true
						a.markWindowInteracted()
						a.focusPaneForTab(t)
						a.openNewFileDialogInDir(t, ent.Path)
					}

					newFolderBtn := ui.Box(c.Key("dev-folder-new-folder:"+ent.Path)).Size(22, 22).Radius(5).Shrink(0).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						Role(ui.RoleButton).Label(a.t("menu.new_folder"))
					a.glassTooltip(c, newFolderBtn, a.t("menu.new_folder"))
					newFolderCol := p.TextMuted
					if newFolderBtn.Hovered() {
						newFolderBtn.Background(p.BgActive)
						newFolderCol = p.TextPrimary
					}
					newFolderBtn.Children(func() {
						ui.Icon(c, theme.IconFolderPlus).Size(13, 13).TextColor(newFolderCol)
					})
					if newFolderBtn.Clicked() {
						rowActionClicked = true
						a.markWindowInteracted()
						a.focusPaneForTab(t)
						a.openNewFolderDialogInDir(t, ent.Path)
					}
				})
			}
		})
		target := ent
		if !syncIconClicked && !rowActionClicked && a.handleEntryClick(c, row, t, i, ent, menuOpen, func(mods ui.Modifiers) {
			if target.IsDir && !a.isLocalMacApp(target) && mods == 0 {
				if a.isGitProjectMode(t) {
					a.recordDevModeFolderClick(t, target.Path)
				}
				a.toggleTreeDir(t, target.Path)
			}
		}, &pendingAction) {
			anyItemInteracted = true
		}
	}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	if topOffset == 0 {
		listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
	}
	listEl.TrackScroll(&t.treeScroll)
	if listEl.Pressed() {
		a.focusPaneForTab(t)
	}
	listEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, listEl, &t.treeScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

// handleEntryClick wires single-click (with delayed auto-preview expansion)
// and double-click (open entry) consistently across list, tree, grid, and recent views.
func (a *App) handleEntryClick(c *ui.Context, el ui.Element, t *Tab, idx int, ent provider.Entry, menuOpen bool, onSingleClick func(mods ui.Modifiers), pendingAction *func()) bool {
	if el.Dragging() || menuOpen {
		t.clearPendingAutoPreview()
	}
	suppressed := t.doubleClickSuppress.active &&
		t.doubleClickSuppress.hostID == ent.HostID &&
		samePathForHost(ent.HostID, t.doubleClickSuppress.path, ent.Path)

	if el.DoubleClicked() {
		t.clearPendingAutoPreview()
		if el.Pressed() && !el.Clicked() {
			t.doubleClickSuppress = doubleClickSuppressState{
				active: true,
				hostID: ent.HostID,
				path:   ent.Path,
			}
		} else {
			t.clearDoubleClickSuppress()
		}
		targetIdx, target := idx, ent
		*pendingAction = func() {
			t.clearPendingAutoPreview()
			t.clearSelection()
			t.SelectedIdx = targetIdx
			a.openEntry(t, target)
		}
		return true
	}
	if el.Clicked() {
		if suppressed {
			// MyGo fires Clicked() on the release of a double-click's second press
			// via quietClick; suppress it so double-clicking a file does not re-arm
			// the delayed auto-preview timer.
			t.clearDoubleClickSuppress()
			return true
		}
		t.clearDoubleClickSuppress()
		targetIdx, mods := idx, el.ClickModifiers()
		*pendingAction = func() {
			a.handleRowClickWithContext(c, t, targetIdx, mods)
			if onSingleClick != nil {
				onSingleClick(mods)
			}
		}
		return true
	}
	if suppressed && !el.Pressed() {
		t.clearDoubleClickSuppress()
	}
	return false
}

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
		if spec.tab != nil && ent.IsDir && spec.tab.childDirAccess(ent.HostID, ent.Path) != nil {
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

func (a *App) viewFileListMetaHeaders(c *ui.Context, t *Tab, cols fileListColumns) {
	if cols.Size && a.sortHeaderBtn(c, t, a.t("pane.col_size"), SortSize, ui.End).Width(fileListSizeColumnWidth).Shrink(0).Clicked() {
		a.toggleSortForTab(t, SortSize)
	}
	if cols.Added {
		addedLabel := a.t("pane.col_added")
		if a.isTrashDirListing(t) {
			addedLabel = a.t("pane.col_deleted")
		}
		if a.sortHeaderBtn(c, t, addedLabel, SortAdded, ui.End).Width(fileListAddedColumnWidth).Shrink(0).Clicked() {
			a.toggleSortForTab(t, SortAdded)
		}
	}
}

func (a *App) viewFileListMetaCells(c *ui.Context, ent provider.Entry, cols fileListColumns) {
	metaCol := a.entryMetaColor(ent)
	if cols.Size {
		sizeTxt := "--"
		if size, ok := a.entryDisplaySize(ent); ok {
			sizeTxt = formatSize(size)
		}
		ui.Text(c, sizeTxt).FontSize(12).TextColor(metaCol).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
	}
	if cols.Added {
		a.viewAddedTime(c, ent)
	}
}

func (a *App) viewAddedTime(c *ui.Context, ent provider.Entry) {
	ts := ent.AddedTime
	if ent.TrashManaged && !ent.TrashDeletedAt.IsZero() {
		ts = ent.TrashDeletedAt
	}
	ui.Text(c, a.tr.CalendarTime(ts, time.Now())).FontSize(12).TextColor(a.entryMetaColor(ent)).Width(fileListAddedColumnWidth).Shrink(0).TextAlign(ui.End)
}

func (a *App) sortHeaderBtn(c *ui.Context, t *Tab, label string, field SortField, align ui.Align) ui.Element {
	p := a.palette
	txt := label
	targetCol := p.TextMuted
	sortField, sortDesc := a.folderSortForTab(t)
	if sortField == field {
		targetCol = p.TextSecondary
		if sortDesc {
			txt = label + " ↓"
		} else {
			txt = label + " ↑"
		}
	}
	b := ui.Row(c).AlignItems(ui.Center).Justify(align).Cursor(ui.CursorPointer)
	if b.Hovered() {
		targetCol = p.TextPrimary
	}
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	return b.Children(func() {
		a.viewFileListHeaderLabel(c, txt, col)
	})
}

func (a *App) viewFileListHeaderLabel(c *ui.Context, label string, col ui.Color) {
	p := a.palette
	prefs := c.Preferences()
	if prefs.ReduceTransparency {
		ui.Text(c, label).FontSize(11.5).TextColor(col).SingleLine()
		return
	}

	bgAlpha := float32(0.90)
	if p.Dark {
		bgAlpha = 0.86
	}
	pill := ui.Box(c).
		Shrink(0).
		Padding(2, 7, 2, 7).
		Radius(99).
		Material(glass.Blur{Radius: 6}).
		Background(p.BgCanvas.Alpha(bgAlpha))
	pill.Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(col).SingleLine()
	})
}

func (a *App) kvRow(c *ui.Context, k, v string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, k).FontSize(12).TextColor(a.palette.TextMuted).Width(68)
		ui.Text(c, v).FontSize(12).TextColor(a.palette.TextSecondary).Grow(1)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	b := a.glassCircleButton(c, nil, tip, icon, topbarControlSize, 15, false)
	a.glassTooltip(c, b, tip)
	return b
}

func (a *App) viewGitQuickOpenButton(c *ui.Context, t *Tab) {
	mode := a.GitQuickOpenApp()
	if mode == config.GitQuickOpenOff || t == nil || t.Dir == "" {
		return
	}
	p := a.palette
	icon := theme.IconVSCode
	if mode == config.GitQuickOpenZed {
		icon = theme.IconZed
	}
	label := fileops.EditorDisplayName(mode)
	tip := a.tf("pane.open_git_editor_tip", label)

	btn := ui.Row(c.Key("directory:git-open")).Height(25).PaddingX(8).Gap(5).Radius(6).
		AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer).
		Label(tip).Role(ui.RoleButton)
	a.glassTooltip(c, btn, tip)
	targetBg := p.BgSidebar
	targetBorder := p.BorderSubtle
	targetFg := p.TextSecondary
	if btn.Hovered() {
		targetBg = p.BgHover
		targetBorder = p.BorderDefault
		targetFg = p.TextPrimary
	}
	bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	border := btn.AnimateColor("border", targetBorder, hoverColorAnim)
	fg := btn.AnimateColor("fg", targetFg, hoverColorAnim)
	btn.Background(bg).Border(1, border).Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
	})
	if btn.Clicked() {
		a.focusPaneForTab(t)
		a.openGitDirInEditor(t.Dir)
	}
}

func (a *App) styleIconButton(c *ui.Context, b ui.Element, icon *ui.SVG, tip string) ui.Element {
	return a.styleToggleIconButton(c, b, icon, tip, false)
}

func (a *App) styleToggleIconButton(c *ui.Context, b ui.Element, icon *ui.SVG, tip string, active bool) ui.Element {
	p := a.palette
	b.Padding(5).Radius(6).Cursor(ui.CursorPointer)
	a.glassTooltip(c, b, tip)
	targetBg := transparentOf(p.BgHover)
	targetCol := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetCol = p.AccentInfo
	} else if b.Hovered() {
		targetBg = p.BgHover
		targetCol = p.TextPrimary
	}
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(col)
	})
}

func (a *App) navArrowBtn(c *ui.Context, icon *ui.SVG, tip string, enabled bool) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(3).Radius(5)
	a.glassTooltip(c, b, tip)
	targetBg := transparentOf(p.BgHover)
	targetCol := p.BorderStrong
	if enabled {
		b.Cursor(ui.CursorPointer)
		targetCol = p.TextSecondary
		if b.Hovered() {
			targetBg = p.BgHover
			targetCol = p.TextPrimary
		}
	}
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
	})
}

func (a *App) segBtn(c *ui.Context, group, itemKey, label string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c.Key("seg:"+group+":"+itemKey)).Padding(2, 9).Radius(5).Cursor(ui.CursorPointer)
	targetFg := p.TextMuted
	targetBg := transparentOf(p.BgHover)
	if active {
		targetFg = p.TextPrimary
	} else if b.Hovered() {
		targetFg = p.TextPrimary
		targetBg = p.BgHover
	}
	fg := b.AnimateColor("fg", targetFg, hoverColorAnim)
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		if active {
			a.glassLensIndicator(c, group, 5)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
}

type crumb struct {
	label string
	path  string
}

func breadcrumbSegments(dir, home string) []crumb {
	if favorites.LooksLikeWindowsPath(dir) || favorites.LooksLikeWindowsPath(home) {
		return windowsBreadcrumbSegments(dir, home)
	}
	clean := path.Clean(strings.ReplaceAll(dir, `\`, "/"))
	cleanHome := ""
	if home != "" {
		cleanHome = path.Clean(strings.ReplaceAll(home, `\`, "/"))
	}
	var out []crumb
	if cleanHome != "" && (clean == cleanHome || strings.HasPrefix(clean, cleanHome+"/")) {
		out = append(out, crumb{label: "~", path: cleanHome})
		rest := strings.TrimPrefix(clean[len(cleanHome):], "/")
		cur := cleanHome
		if rest != "" {
			for _, part := range strings.Split(rest, "/") {
				if part == "" {
					continue
				}
				cur = path.Join(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
		}
		return out
	}
	parts := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := "/"
	out = append(out, crumb{label: "/", path: "/"})
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = path.Join(cur, part)
		out = append(out, crumb{label: part, path: cur})
	}
	return out
}

func windowsBreadcrumbSegments(dir, home string) []crumb {
	clean := favorites.CleanWindowsPath(dir)
	cleanHome := ""
	if home != "" {
		cleanHome = favorites.CleanWindowsPath(home)
	}
	var out []crumb
	if cleanHome != "" {
		homePrefix := cleanHome
		if !strings.HasSuffix(homePrefix, `\`) {
			homePrefix += `\`
		}
		if strings.EqualFold(clean, cleanHome) {
			return []crumb{{label: "~", path: cleanHome}}
		}
		if len(clean) >= len(homePrefix) && strings.EqualFold(clean[:len(homePrefix)], homePrefix) {
			out = append(out, crumb{label: "~", path: cleanHome})
			rest := clean[len(homePrefix):]
			cur := cleanHome
			for _, part := range strings.Split(rest, `\`) {
				if part == "" {
					continue
				}
				cur = joinWindowsPath(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
			return out
		}
	}
	if strings.HasPrefix(clean, `\\`) {
		parts := strings.Split(strings.TrimPrefix(clean, `\\`), `\`)
		if len(parts) >= 2 {
			root := `\\` + parts[0] + `\` + parts[1]
			out = append(out, crumb{label: root, path: root})
			cur := root
			for _, part := range parts[2:] {
				if part == "" {
					continue
				}
				cur = joinWindowsPath(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
			return out
		}
	}
	if len(clean) >= 2 && clean[1] == ':' {
		root := clean[:2] + `\`
		out = append(out, crumb{label: root, path: root})
		rest := strings.TrimPrefix(clean[2:], `\`)
		cur := root
		if rest != "" {
			for _, part := range strings.Split(rest, `\`) {
				if part == "" {
					continue
				}
				cur = joinWindowsPath(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
		}
		return out
	}
	if clean == "" {
		return nil
	}
	return []crumb{{label: clean, path: clean}}
}

func (a *App) viewFileIcon(c *ui.Context, ent provider.Entry, displaySize float32, pixelSize int) {
	if a.usesNativeFileIcon(ent) {
		if asset := a.thumbs.GetFileIcon(ent.Path, ent.ModTime.UnixNano(), pixelSize, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(displaySize, displaySize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	if a.usesRemoteAppIcon(ent) {
		if asset := a.thumbs.GetRemoteFileIcon(ent.HostID, ent.Path, ent.ModTime.UnixNano(), pixelSize, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(displaySize, displaySize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	fallbackSize := min(displaySize, 30)
	ui.Box(c).Size(displaySize, displaySize).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Image(c, entryIcon(ent)).Size(fallbackSize, fallbackSize)
	})
}

const hiddenEntryIconOpacity float32 = 0.52

func (a *App) entryNameColor(ent provider.Entry) ui.Color {
	if ent.IsHidden {
		return a.palette.TextPrimary.Alpha(0.55)
	}
	return a.palette.TextPrimary
}

func (a *App) entryMetaColor(ent provider.Entry) ui.Color {
	if ent.IsHidden {
		return a.palette.TextMuted.Alpha(0.75)
	}
	return a.palette.TextMuted
}

func (a *App) viewEntryRowIcon(c *ui.Context, ent provider.Entry) {
	if ent.HostID == provider.LocalHostID && !ent.IsDir && !ent.IsCloudOnly() && IsRasterImageExt(entryIconExtension(ent)) {
		if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 96, a.win == nil); asset != nil && asset.Bitmap != nil {
			img := ui.Image(c, asset.Bitmap).Size(20, 20).Fit(ui.Cover).Radius(4).Shrink(0)
			if ent.IsHidden {
				img.Opacity(hiddenEntryIconOpacity)
			}
		} else {
			box := ui.Box(c).Size(20, 20).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
			if ent.IsHidden {
				box.Opacity(hiddenEntryIconOpacity)
			}
			box.Children(func() {
				a.viewFileIcon(c, ent, 15, 64)
			})
		}
		return
	}
	if ent.IsHidden {
		ui.Box(c).Shrink(0).Opacity(hiddenEntryIconOpacity).Children(func() {
			a.viewFileIcon(c, ent, 15, 64)
		})
		return
	}
	a.viewFileIcon(c, ent, 15, 64)
}

func entryIconExtension(ent provider.Entry) string {
	ext := ent.Ext
	if ext == "" {
		ext = filepath.Ext(ent.Name)
	}
	return strings.ToLower(ext)
}

func entryIcon(ent provider.Entry) *ui.SVG {
	if isMacAppBundle(ent) {
		return theme.FileApp
	}
	if ent.IsDir {
		return theme.FileFolder
	}
	switch entryIconExtension(ent) {
	case ".txt", ".md", ".markdown", ".rtf", ".doc", ".docx", ".odt", ".pages", ".log":
		return theme.FileText
	case ".pdf":
		return theme.FilePDF
	case ".csv", ".tsv", ".xls", ".xlsx", ".xlsm", ".ods", ".numbers":
		return theme.FileSheet
	case ".ppt", ".pptx", ".odp", ".key":
		return theme.FileSlides
	case ".go", ".rs", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".py", ".sh", ".bash", ".zsh", ".c", ".h", ".cpp", ".cs", ".java", ".kt", ".swift", ".rb", ".php", ".html", ".css", ".scss", ".sql", ".vue", ".svelte", ".lua":
		return theme.FileCode
	case ".json", ".jsonc", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".env", ".xml", ".plist":
		return theme.FileConfig
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".tif", ".tiff", ".heic", ".heif", ".avif", ".ico":
		return theme.FileImage
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".mpeg", ".mpg", ".wmv":
		return theme.FileVideo
	case ".mp3", ".wav", ".flac", ".aac", ".m4a", ".ogg", ".opus", ".aiff", ".wma":
		return theme.FileAudio
	case ".zip", ".tar", ".gz", ".tgz", ".7z", ".rar", ".bz2", ".xz", ".tbz", ".tbz2", ".txz", ".zst":
		return theme.FileArchive
	case ".app", ".exe", ".msi", ".lnk", ".desktop", ".appimage", ".dmg", ".pkg", ".deb", ".rpm":
		return theme.FileApp
	default:
		return theme.FileGeneric
	}
}

func formatCompactCount(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	units := []struct {
		div    float64
		suffix string
	}{
		{1_000, "K"},
		{1_000_000, "M"},
		{1_000_000_000, "B"},
	}
	v := float64(n)
	for i, u := range units {
		scaled := v / u.div
		if scaled >= 999.5 && i < len(units)-1 {
			continue
		}
		if scaled >= 100 {
			return fmt.Sprintf("%.0f%s", math.Round(scaled), u.suffix)
		}
		s := fmt.Sprintf("%.1f", math.Round(scaled*10)/10)
		s = strings.TrimSuffix(s, ".0")
		return s + u.suffix
	}
	return fmt.Sprintf("%.0fB", math.Round(v/1_000_000_000))
}

func formatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}

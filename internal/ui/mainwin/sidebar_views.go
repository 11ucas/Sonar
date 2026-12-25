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

				a.viewSidebarWorkspacesSection(c, t)

				a.viewSidebarLocationsSection(c, t)

				// Finder-native tags (host-scoped, index-backed only). SSH-only Macs
				// support direct tag edits but intentionally have no tag library.
				a.viewNativeTagSidebar(c, t)
			})
		})

		// Compare & Plan entry pinned above Settings.
		ui.Box(c).FillWidth().Padding(8, 8, 0, 8).Children(func() {
			cmpBtn := ui.Row(c.Key("sidebar:compare-plan-btn")).FillWidth().Height(32).PaddingX(8).Gap(7).
				AlignItems(ui.Center).Justify(ui.Start).Radius(6).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("compare_plan.sidebar"))
			a.glassTooltip(c, cmpBtn, a.t("compare_plan.sidebar_tip"))
			targetBg := transparentOf(p.BgHover)
			targetFg := p.TextSecondary
			if a.comparePlan.Open {
				targetBg = p.BgActive
				targetFg = p.TextPrimary
			} else if cmpBtn.Hovered() {
				targetBg = p.BgHover
				targetFg = p.TextPrimary
			}
			bg := cmpBtn.AnimateColor("bg", targetBg, hoverColorAnim)
			fg := cmpBtn.AnimateColor("fg", targetFg, hoverColorAnim)
			if bg.A > 0 {
				cmpBtn.Background(bg)
			}
			cmpBtn.Children(func() {
				ui.Icon(c, theme.IconArrowUpDown).Size(15, 15).TextColor(fg)
				ui.Text(c, a.t("compare_plan.sidebar")).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
			})
			if cmpBtn.Clicked() {
				a.OpenComparePlan()
			}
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
	return a.sidebarRowWithBadgeGlyph(c, "", icon, iconColor, label, badge, count, countLoading, active, statusDot)
}

// sidebarRowGlyph is sidebarRow with an optional emoji/text glyph shown
// instead of the SVG icon when glyph is non-empty.
func (a *App) sidebarRowGlyph(c *ui.Context, glyph string, icon *ui.SVG, iconColor ui.Color, label string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
	return a.sidebarRowWithBadgeGlyph(c, glyph, icon, iconColor, label, "", count, countLoading, active, statusDot)
}

func (a *App) sidebarRowWithBadgeGlyph(c *ui.Context, glyph string, icon *ui.SVG, iconColor ui.Color, label, badge string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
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
		if glyph != "" {
			// Fixed-width slot keeps labels aligned even when the
			// platform emoji font renders a glyph wider/narrower.
			ui.Box(c).Size(18, 18).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, glyph).FontSize(13).SingleLine()
			})
		} else if icon != nil {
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

package mainwin

import (
	"fmt"
	"math"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSidebar(c *ui.Context) {
	p := a.palette
	t := a.curTab()

	ui.Column(c).Fill().Background(p.BgSidebar).Children(func() {
		// Top window chrome band (42px, aligned with workspace tab bar & preview header)
		ui.Row(c).FillWidth().Height(42).Padding(0, 8, 0, 0).AlignItems(ui.Center).Gap(4).Children(func() {
			if a.isMacChrome() {
				a.viewMacTrafficLights(c)
			}
			ui.Box(c).Grow(1).FillHeight().DragWindow()
			if a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_hide")).Clicked() {
				a.setSidebarOpen(false)
			}
			if a.iconBtn(c, theme.IconSearch, a.t("sidebar.quick_jump")).Clicked() {
				a.markWindowInteracted()
				a.openQuickJump()
			}
		})

		// Pinned Device Selector positioned cleanly below the window chrome bar
		ui.Box(c).FillWidth().Padding(4, 10, 6, 10).Children(func() {
			a.viewDeviceSelector(c)
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(2, 8, 16, 8).Gap(2).Children(func() {
				// FAVORITES (also drag-and-drop move/transfer targets; drop local folders onto header to pin!)
				favHeader := a.sidebarSectionLabel(c.Key("sidebar:fav-header"), a.t("sidebar.favorites"))
				isLocalHost := t.HostID == provider.LocalHostID
				if payload, over := ui.DragOver[DragPayload](favHeader); isLocalHost && over && len(a.payloadLocalDirs(payload)) > 0 {
					favHeader.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
				if payload, ok := ui.Drop[DragPayload](favHeader); isLocalHost && ok {
					for _, dir := range a.payloadLocalDirs(payload) {
						a.addFavorite(dir)
					}
				}
				if isLocalHost {
					favHeader.PopoverMenu(func(m *ui.Menu) {
						if m.Item(a.t("menu.reset_favorites")).Chosen() {
							a.resetDefaultFavorites()
						}
					}, a.contextMenuOptions())
				}

				favorites, favoritesLoading := a.favoritesForHost(t.HostID)
				for idx, fav := range favorites {
					favIdx := idx
					favItem := fav
					active := t.CategoryID == "" && samePathForHost(t.HostID, t.Dir, favItem.Path)
					row := a.sidebarRow(c.Key("sidebar:fav:"+string(t.HostID)+":"+favItem.Path), favItem.Icon, favoriteIconColorForKind(p, favItem.Kind), a.favoriteDisplayLabelForHost(t.HostID, favItem), 0, false, active, ui.Color{})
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
				if favoritesLoading {
					a.viewSidebarFavoritesSkeleton(c)
				} else if len(favorites) == 0 {
					ui.Row(c.Key("sidebar:fav-empty")).FillWidth().Padding(4, 8).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("sidebar.favorites_empty")).FontSize(12).TextColor(p.TextMuted).Grow(1)
						if isLocalHost {
							resetBtn := ui.Box(c.Key("sidebar:fav-reset")).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer)
							if resetBtn.Hovered() {
								resetBtn.Background(p.BgHover)
							}
							resetBtn.Children(func() {
								ui.Text(c, a.t("sidebar.favorites_reset")).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
							})
							if resetBtn.Clicked() {
								a.resetDefaultFavorites()
							}
						}
					})
				}

				a.viewSidebarICloudSection(c, t)

				// Finder-native tags (host-scoped, index-backed only). SSH-only Macs
				// support direct tag edits but intentionally have no tag library.
				a.viewNativeTagSidebar(c, t)

				if a.hostSupportsAICategories(t.HostID) {
					// AI CATEGORIES + Settings button (drag files onto any category to batch-assign & lock!)
					ui.Row(c).FillWidth().Padding(12, 8, 4, 8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("sidebar.ai_categories")).FontSize(11).FontWeight(500).TextColor(a.palette.TextMuted).Grow(1)
						btn := ui.Box(c.Key("sidebar:ai-settings")).Padding(3).Radius(5).Cursor(ui.CursorPointer).Tooltip(a.t("sidebar.ai_settings"))
						targetBtnBg := transparentOf(p.BgHover)
						targetBtnCol := p.TextMuted
						if btn.Hovered() {
							targetBtnBg = p.BgHover
							targetBtnCol = p.TextPrimary
						}
						btnBg := btn.AnimateColor("bg", targetBtnBg, hoverColorAnim)
						btnCol := btn.AnimateColor("fg", targetBtnCol, hoverColorAnim)
						if btnBg.A > 0 {
							btn.Background(btnBg)
						}
						btn.Children(func() {
							ui.Icon(c, theme.IconSettings).Size(12, 12).TextColor(btnCol)
						})
						if btn.Clicked() {
							a.OpenSettingsModal(SettingsTabAI)
						}
					})
					for _, cat := range a.cats {
						catItem := cat
						active := t.CategoryID == catItem.ID
						ic := categoryIcon(catItem.Icon)
						row := a.sidebarRow(c.Key("sidebar:cat:"+string(t.HostID)+":"+catItem.ID), ic, a.categoryIconColor(catItem.ID), a.tr.CategoryName(catItem.ID, catItem.Name), catItem.Count, a.catsLoading, active, ui.Color{})
						if _, over := ui.DragOver[DragPayload](row); over {
							row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
						}
						if payload, ok := ui.Drop[DragPayload](row); ok {
							a.handleDropToCategory(payload, catItem.ID)
						}
						if row.Clicked() {
							a.navigateCategory(t, catItem)
						}
					}
				}
			})
		})

		// Bottom-pinned Settings button (matches menu-item width, centered icon + label + optional tech-blue update capsule)
		ui.Box(c).FillWidth().Padding(8, 8, 10, 8).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			upd := a.updateState()
			hasUpdate := upd.HasUpdate()
			btn := ui.Row(c.Key("sidebar:settings-btn")).FillWidth().Height(32).PaddingX(8).Gap(7).
				AlignItems(ui.Center).Justify(ui.Center).Radius(6).
				Cursor(ui.CursorPointer).Tooltip(a.t("sidebar.settings_tip"))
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
			var pillClicked bool
			btn.Children(func() {
				ui.Icon(c, theme.IconSettings).Size(15, 15).TextColor(fg)
				ui.Text(c, a.t("sidebar.settings")).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
				if hasUpdate {
					pill := ui.Box(c.Key("sidebar:update-pill")).Padding(2, 7).Radius(99).
						Cursor(ui.CursorPointer).
						Tooltip(a.t("sidebar.new_version_tip"))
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
			})
			if pillClicked {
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

	// Render macOS 3-color traffic lights vertically centered inside the 42px top bar.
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
		for _, l := range lights {
			light := l
			dot := ui.Box(c).Size(12, 12).Radius(99).Background(light.fill).Border(1, light.border).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip(light.tip).Children(func() {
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
			Cursor(ui.CursorPointer).Tooltip(a.t("window.minimize"))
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
			Cursor(ui.CursorPointer).Tooltip(maxTip).MaximizeButton()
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
			Cursor(ui.CursorPointer).Tooltip(a.t("window.close"))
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
		Cursor(ui.CursorPointer).Tooltip(a.t("device.selector_tip"))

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
		a.viewAnimatedChevron(c, "device-selector-chevron", a.deviceMenuOpen, 12, p.TextMuted)
	})
	if selectorBtn.Clicked() {
		a.deviceMenuOpen = !a.deviceMenuOpen
	}

	ui.PopoverBase(c, selectorBtn, &a.deviceMenuOpen, func(panel ui.Element) {
		panel.MinWidth(max(selectorBtn.Bounds().W, 220)).MaxWidth(280).
			Margin(4, 0, 0, 0).Padding(5).Radius(8).
			Background(p.BgElevated).Border(1, p.BorderDefault).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.24)).
			Transition(dropdownTransition)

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
					targetRowBg = p.BgActive
					targetTextCol = p.TextPrimary
					weight = 500
				} else if row.Hovered() {
					targetRowBg = p.BgHover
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
						a.viewDeviceKindBadge(c, host.Kind)
						if isActive {
							ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
						}
					})
					if itemBtn.Clicked() {
						a.SelectDevice(host.ID, host.HomeDir)
					}

					if host.ID != provider.LocalHostID {
						if host.Kind == "daemon" {
							syncBtn := ui.Box(c).Padding(3).Radius(4).Cursor(ui.CursorPointer).
								Tooltip(a.t("device.sync_snapshot")).Role(ui.RoleButton).Label(a.t("device.sync_snapshot")).Children(func() {
								ui.Icon(c, theme.IconRefresh).Size(12, 12).TextColor(p.TextMuted)
							})
							if syncBtn.Clicked() {
								a.deviceMenuOpen = false
								a.syncRemoteSnapshotAsync(host.ID, a.hostDisplayName(host))
							}
						}
						rmBtn := ui.Box(c).Padding(3).Radius(4).Cursor(ui.CursorPointer).
							Tooltip(a.t("device.remove_host")).Role(ui.RoleButton).Label(a.t("device.remove_host")).Children(func() {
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
				targetAddBg = p.BgHover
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

func (a *App) categoryIconColor(catID string) ui.Color {
	p := a.palette
	switch catID {
	case "work_docs":
		return p.IconBlue
	case "finance":
		return p.IconAmber
	case "code":
		return p.IconViolet
	case "media":
		return p.IconRose
	case "archives":
		return p.IconTeal
	default:
		return p.TextSecondary
	}
}

func (a *App) sidebarSectionLabel(c *ui.Context, title string) ui.Element {
	return ui.Box(c).FillWidth().Padding(12, 8, 4, 8).Radius(6).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(a.palette.TextMuted)
	})
}

func (a *App) sidebarRow(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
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
		ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if countLoading {
			a.viewSidebarCountPillSkeleton(c)
		} else if count > 0 {
			pill := ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg)
			if count >= 1000 {
				pill.Tooltip(formatCommas(int64(count)))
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
		btnW = float32(25) // iconBtn: 5px pad + 15px icon + 5px pad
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
				if a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_show")).Clicked() {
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
	t := a.curTab()
	a.ensureTabPreviewTree(t)

	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Top Tab Bar + View Controls (42px tall, spans full width above File Pane + Preview Area)
		wsPadLeft := float32(10)
		wsPadRight := float32(10)
		if a.isMacChrome() {
			wsPadLeft = 10 * a.sidebarOpenProgress
		}
		if !a.isMacChrome() {
			wsPadRight = 8
		}
		ui.Row(c).FillWidth().Height(42).Padding(0, wsPadRight, 0, wsPadLeft).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			a.viewCollapsedSidebarControls(c, wsPadLeft)
			ui.Row(c.Key("ws:topbar-main")).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
				var hoveredDragTab *Tab
				var pendingTabDrop func()
				for i, tab := range a.tabs {
					idx := i
					curTabItem := tab
					active := idx == a.activeTab
					el := ui.Row(c.Key(fmt.Sprintf("ws-tab:%d", idx))).Height(28).PaddingX(10).Gap(6).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
					targetBg := transparentOf(p.BgHover)
					targetFg := p.TextSecondary
					if active {
						targetBg = p.BgActive
						targetFg = p.TextPrimary
					} else if el.Hovered() {
						targetBg = p.BgHover
						targetFg = p.TextPrimary
					}
					bg := el.AnimateColor("bg", targetBg, hoverColorAnim)
					fg := el.AnimateColor("fg", targetFg, hoverColorAnim)
					if bg.A > 0 {
						el.Background(bg)
					}
					if curTabItem.CategoryID == "" && curTabItem.Dir != "" && !isS3Host(curTabItem.HostID) {
						if payload, over := ui.DragOver[DragPayload](el); over {
							if a.canMovePayloadToTab(payload, curTabItem) {
								el.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
							}
							if !active && payload.HostID == curTabItem.HostID && len(payload.Paths) > 0 {
								hoveredDragTab = curTabItem
							}
						}
						if payload, ok := ui.Drop[DragPayload](el); ok && a.canMovePayloadToTab(payload, curTabItem) {
							dropPayload := payload
							dstDir := curTabItem.Dir
							pendingTabDrop = func() {
								a.initiateSameHostMove(dropPayload.HostID, dropPayload.Paths, dstDir)
							}
						}
					}
					el.Children(func() {
						tabIcon := theme.IconFolder
						if curTabItem.CategoryID == "" && curTabItem.HostID == provider.LocalHostID && a.icloudStatus.Available &&
							cleanPathForHost(curTabItem.HostID, curTabItem.Dir) == cleanPathForHost(curTabItem.HostID, a.icloudRootDir()) {
							tabIcon = theme.IconCloud
						}
						ui.Icon(c, tabIcon).Size(13, 13).TextColor(fg)
						ui.Text(c, a.tabDisplayTitle(curTabItem)).FontSize(12.5).TextColor(fg).SingleLine()
						if len(a.tabs) > 1 {
							closeBtn := ui.Box(c.Key("close")).Padding(2).Radius(4).Cursor(ui.CursorPointer)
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
								a.closeWorkspaceTab(idx)
							}
						}
					})
					if el.Clicked() {
						a.switchWorkspaceTab(idx)
					}
				}
				if pendingTabDrop != nil {
					a.dragHoverTab = nil
					a.dragHoverSince = time.Time{}
					pendingTabDrop()
				} else if hoveredDragTab != nil {
					now := c.Now()
					if a.dragHoverTab != hoveredDragTab {
						a.dragHoverTab = hoveredDragTab
						a.dragHoverSince = now
						c.After(tabDragHoverSwitchDelay)
					} else {
						elapsed := now.Sub(a.dragHoverSince)
						if elapsed >= tabDragHoverSwitchDelay {
							if targetIdx := a.indexOfTab(hoveredDragTab); targetIdx >= 0 && targetIdx != a.activeTab {
								a.switchWorkspaceTab(targetIdx)
							}
							a.dragHoverTab = nil
							a.dragHoverSince = time.Time{}
						} else {
							c.After(tabDragHoverSwitchDelay - elapsed)
						}
					}
				} else if a.dragHoverTab != nil {
					a.dragHoverTab = nil
					a.dragHoverSince = time.Time{}
				}
				if a.iconBtn(c, theme.IconPlus, a.t("toolbar.new_tab")).Clicked() {
					a.openNewTab()
				}
				ui.Box(c).Grow(1).FillHeight().DragWindow()

				// List / Grid / Tree segmented icon toggle
				curMode := a.curViewMode()
				ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
					if a.segIconBtn(c, "view-mode", "list", theme.IconList, a.t("toolbar.list_view"), curMode == ViewList).Clicked() {
						a.markWindowInteracted()
						a.SetViewMode(ViewList)
					}
					if a.segIconBtn(c, "view-mode", "grid", theme.IconGrid, a.t("toolbar.grid_view"), curMode == ViewGrid).Clicked() {
						a.markWindowInteracted()
						a.SetViewMode(ViewGrid)
					}
					if a.segIconBtn(c, "view-mode", "tree", theme.IconTree, a.t("toolbar.tree_view"), curMode == ViewTree).Clicked() {
						a.markWindowInteracted()
						a.SetViewMode(ViewTree)
					}
				})

				if a.pillToggle(c, a.t("toolbar.vim"), a.vimMode).Clicked() {
					a.vimMode = !a.vimMode
					a.saveConfigAsync()
				}
				if a.iconBtn(c, theme.IconPreview, a.t("toolbar.toggle_preview")).Clicked() {
					a.markWindowInteracted()
					a.setPreviewOpen(!a.showPreview)
				}
				if !a.isMacChrome() {
					a.viewWinLinuxControls(c)
				}
			})
		})

		// Active Directory Tab Body: File Pane + per-Tab Preview Area
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			a.viewCollapsibleSplit(c, collapsibleSplitConfig{
				key:         "split:preview",
				open:        a.showPreview,
				splitSecond: true,
				size:        &t.PreviewWidth,
				overshoot:   &a.previewDragOvershoot,
				sideMin:     240,
				mainMin:     280,
				resetSize:   defaultPreviewWidth,
			},
				func() { a.viewFilePane(c, t) },
				func() { a.viewPreviewArea(c, t) },
			)
		})
	})
}

// filePaneEdgeInset keeps file pane content away from the pane edges.
// Scroll containers extend to the right edge to keep their scrollbars flush.
const filePaneEdgeInset float32 = 14

// filePaneBottomInset leaves room to start a marquee below the last item.
const filePaneBottomInset float32 = 24

// fileTreeScrollbarStyle draws the thumb on the outer edge of its track,
// with no gap at either end, so the bar meets the pane edge.
func fileTreeScrollbarStyle() ui.ScrollbarStyle {
	return ui.ScrollbarStyle{TrackWidth: 6, ThumbWidth: 6, Flush: true}
}

func (a *App) viewFilePane(c *ui.Context, t *Tab) {
	p := a.palette

	paneCol := ui.Column(c).Fill().Padding(10, 0, 0, filePaneEdgeInset).Gap(8)
	if t.CategoryID == "" {
		if _, over := ui.DragOver[DragPayload](paneCol); over {
			paneCol.Border(1, p.AccentInfo)
		}
		if paneCol.FileDragOver() {
			paneCol.Border(1, p.AccentInfo)
		}
		if payload, ok := ui.Drop[DragPayload](paneCol); ok {
			a.handleDropToDir(payload, t.HostID, t.Dir)
		}
		if extFiles := paneCol.DroppedFiles(); len(extFiles) > 0 {
			a.handleExternalOSDrop(t, extFiles)
		}
	}
	paneCol.Children(func() {
		// Back / Forward + Breadcrumb (click empty area, active segment, or ⌘L to edit path directly) + Quick Actions
		ui.Row(c).FillWidth().Height(28).PaddingRight(filePaneEdgeInset).AlignItems(ui.Center).Gap(4).Children(func() {
			if a.navArrowBtn(c, theme.IconBack, a.t("pane.back"), len(t.BackStack) > 0).Clicked() {
				a.goBack(t)
			}
			if a.navArrowBtn(c, theme.IconForward, a.t("pane.forward"), len(t.ForwardStack) > 0).Clicked() {
				a.goForward(t)
			}

			if t.PathEditing {
				borderC := p.BorderStrong
				if t.PathErr != "" {
					borderC = p.AccentDanger
				}
				pathField := ui.Row(c).Grow(1).MinWidth(0).Height(26).PaddingX(8).AlignItems(ui.Center).Gap(6).
					Background(p.BgInput).Border(1, borderC).Radius(6)
				pathField.Children(func() {
					inp := a.styledTextInput(c, &t.PathInput).
						Placeholder(a.t("pane.path_placeholder"))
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
					if a.directoryIconButton(c, "path-go-btn", theme.IconForward, a.t("pane.go_path")).KeepFocus().Clicked() {
						a.submitPathInput(t)
					}
				})
				if t.PathErr == "" {
					a.highlightFocusedInputFrame(pathField)
				}
			} else {
				ui.Row(c.Key("directory:breadcrumbs")).Grow(1).MinWidth(0).Height(26).AlignItems(ui.Center).ClipX().Children(func() {
					if t.CategoryID != "" {
						crumbLabel := a.t("pane.ai_category")
						if t.nativeTagView() {
							crumbLabel = a.t("sidebar.tags")
						}
						ui.Text(c, crumbLabel).FontSize(12).TextColor(p.TextMuted).SingleLine()
						ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
						ui.Text(c, t.CategoryLbl).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
					} else {
						segs := a.breadcrumbsForTab(t)
						a.viewDirectoryBreadcrumbs(c, t, segs)
					}
					editStrip := ui.Box(c.Key("directory:edit-strip")).Grow(1).Height(26).Cursor(ui.CursorText).Tooltip(a.t("pane.click_edit_strip"))
					if editStrip.Clicked() {
						a.startPathEdit(t)
					}
				})
			}

			if s3, ok := a.s3Provider(t.HostID); ok && t.CategoryID == "" {
				a.viewS3DirectoryActions(c, t, s3)
			} else if t.CategoryID == "" && a.isAndroidShare(t.HostID) {
				if a.directoryIconButton(c, "android-refresh", theme.IconRefresh, a.t("s3.refresh")).Clicked() {
					a.refreshTabPreserveSelection(t)
				}
				if t.Dir != "/" {
					if a.directoryIconButton(c, "android-upload", theme.IconUpload, a.t("android.upload")).Clicked() {
						a.pickAndroidUpload(t.HostID, t.Dir)
					}
					if a.directoryIconButton(c, "android-mkdir", theme.IconFolderPlus, a.t("menu.new_folder")).Clicked() {
						a.openNewFolderDialog(t)
					}
				}
			} else if t.CategoryID == "" && !isS3Host(t.HostID) {
				if a.directoryIconButton(c, "directory:organize", theme.IconSparkles, a.t("pane.organize_ai")).Clicked() {
					a.openOrganizeModal(t)
				}
				if a.directoryIconButton(c, "directory:new-folder", theme.IconFolderPlus, a.t("pane.new_folder_tip")).Clicked() {
					a.openNewFolderDialog(t)
				}
				if a.directoryIconButton(c, "directory:terminal", theme.IconTerminal, a.t("pane.open_terminal_dir")).Clicked() {
					a.openInTerminal(t.Dir, true)
				}
			}
			if t.CategoryID == "" {
				tip := a.tf("pane.find_directory_tip", a.ShortcutDisplay(shortcut.ActionFind))
				if t.SearchOpen {
					tip = a.t("pane.close_directory_search")
				}
				if a.directoryIconButton(c, "directory:search", theme.IconSearch, tip).Clicked() {
					if t.SearchOpen {
						a.closeDirectorySearch(t)
					} else {
						a.openDirectorySearch(t)
					}
				}
			}
		})

		if t.CategoryID != "" || t.SearchOpen {
			a.viewDirectoryFilter(c, t)
		}

		ui.Column(c.Key("directory:results")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			switch {
			case t.ErrMsg != "":
				ui.Box(c).Padding(16).Children(func() {
					ui.Text(c, a.tf("pane.error_prefix", t.ErrMsg)).FontSize(12.5).TextColor(p.AccentDanger)
				})
			case t.CategoryID != "" && t.CategorySkeleton,
				t.CategoryID == "" && (t.DirSkeleton || t.SearchOpen && t.DirLoading):
				a.viewFolderSkeleton(c, t)
			default:
				a.viewDirectoryResults(c, t)
			}
		})
		if isS3Host(t.HostID) && t.CategoryID == "" {
			a.viewS3DirectoryFooter(c, t)
		}
	})
}

func (a *App) viewDirectoryResults(c *ui.Context, t *Tab) {
	p := a.palette
	mode := a.effectiveViewMode(t)
	isEmpty := len(t.Filtered) == 0
	if mode == ViewTree {
		isEmpty = len(t.TreeRows) == 0
	}
	if isEmpty {
		emptyBox := ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
			if t.directorySearching() && t.s3Next != "" {
				return
			}
			label := "pane.empty"
			if t.directorySearching() {
				label = "pane.no_directory_matches"
			}
			ui.Text(c, a.t(label)).FontSize(13).TextColor(p.TextMuted)
		})
		emptyBox.PopoverMenu(func(m *ui.Menu) {
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		return
	}

	if mode == ViewGrid {
		ui.Column(c.Key("folder:grid-content")).Grow(1).FillWidth().Transition(contentRevealTransition).Children(func() {
			a.viewGridEntries(c, t)
		})
		return
	}

	showAdded := t.CategoryID == ""
	// List & Tree view shared clickable sort headers
	ui.Column(c.Key("folder:list-content")).Grow(1).FillWidth().Transition(contentRevealTransition).Children(func() {
		header := ui.Row(c).AlignSelf(ui.Stretch).Height(26).MarginRight(filePaneEdgeInset).PaddingX(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)
		if showAdded {
			header.Gap(8)
		}
		header.Children(func() {
			if a.sortHeaderBtn(c, t, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Clicked() {
				a.toggleSort(SortName)
			}
			ui.Text(c, a.t("pane.col_tag")).FontSize(11.5).TextColor(p.TextMuted).Width(74)
			if a.sortHeaderBtn(c, t, a.t("pane.col_size"), SortSize, ui.End).Width(64).Clicked() {
				a.toggleSort(SortSize)
			}
			if a.sortHeaderBtn(c, t, a.t("pane.col_modified"), SortModified, ui.End).Width(78).Clicked() {
				a.toggleSort(SortModified)
			}
			if showAdded && a.sortHeaderBtn(c, t, a.t("pane.col_added"), SortAdded, ui.End).Width(addedTimeColumnWidth).Clicked() {
				a.toggleSort(SortAdded)
			}
		})

		if mode == ViewTree {
			a.viewTreeEntries(c, t)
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
			if t.CategoryID != "" {
				rowHeight = 44
			}
			row := ui.Row(c.Key("row:" + string(ent.HostID) + ":" + ent.Path)).FillWidth().Height(rowHeight).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
				Drag(a.dragPayloadFor(t, ent, i))
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			if t.CategoryID != "" {
				row.Tooltip(a.compactDisplayPath(ent.HostID, ent.Path))
			}
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if hovered {
				row.Background(p.BgHover)
			}
			if ent.IsDir && !a.isLocalMacApp(ent) {
				if _, over := ui.DragOver[DragPayload](row); over {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
				if payload, ok := ui.Drop[DragPayload](row); ok {
					dstHost, dstPath := ent.HostID, ent.Path
					pendingAction = func() {
						a.handleDropToDir(payload, dstHost, dstPath)
					}
				}
			}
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
				if t.CategoryID != "" {
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, dispName).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
						if parentDisp := a.compactParentPath(ent.HostID, ent.Path); parentDisp != "" {
							ui.Text(c, parentDisp).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
						}
					})
				} else {
					ui.Text(c, dispName).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
				}
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)

				a.viewEntryTagCell(c, t, ent)

				sizeTxt := "--"
				if !ent.IsDir {
					sizeTxt = formatSize(ent.Size)
				}
				ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
				ui.Text(c, a.tr.RelTime(ent.ModTime)).FontSize(12).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
				if showAdded {
					a.viewAddedTime(c, ent)
				}
			})
			if row.DoubleClicked() {
				anyItemInteracted = true
				idx, target := i, ent
				pendingAction = func() {
					t.clearSelection()
					t.SelectedIdx = idx
					a.openEntry(t, target)
				}
			} else if row.Clicked() {
				anyItemInteracted = true
				idx, mods := i, row.ClickModifiers()
				pendingAction = func() {
					a.handleRowClick(t, idx, mods)
				}
			}
		}).Grow(1).FillWidth().Padding(0, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		listEl.TrackScroll(&t.listScroll)
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		a.updateMarqueeSelection(c, t, listEl, &t.listScroll, itemRects, anyItemInteracted)
		if t.CategoryID != "" && t.CategoryLoadingMore {
			a.viewCategoryLoadMoreSkeleton(c)
		}
		if pendingAction != nil {
			pendingAction()
		}
	})
}

func (a *App) viewTreeEntries(c *ui.Context, t *Tab) {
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
				a.viewTreeChildLoadingSkeletonRow(c, tr.Depth, 0)
				a.viewTreeChildLoadingSkeletonRow(c, tr.Depth, 1)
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
				if t.TreeLoading[tr.ParentPath] {
					ui.Text(c, a.t("pane.loading")).FontSize(11)
				} else if a.s3Button(c, "s3-tree-more:"+tr.ParentPath, a.t("s3.more")).Clicked() {
					a.fetchTreeDirPage(t, tr.ParentPath, t.s3TreeNext[tr.ParentPath])
				}
				if message := t.TreeErrors[tr.ParentPath]; message != "" {
					ui.Text(c, message).FontSize(11).TextColor(p.AccentDanger).SingleLine()
				}
			})
			return
		}
		ent := tr.Entry
		selected := t.isPathSelected(ent.Path, i)
		row := ui.Row(c.Key("trow:" + string(ent.HostID) + ":" + ent.Path)).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
			Drag(a.dragPayloadFor(t, ent, i))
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
			if _, over := ui.DragOver[DragPayload](row); over {
				row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
			}
			if payload, ok := ui.Drop[DragPayload](row); ok {
				dstHost, dstPath := ent.HostID, ent.Path
				pendingAction = func() {
					a.handleDropToDir(payload, dstHost, dstPath)
				}
			}
		}
		row.Children(func() {
			// Name column (checkbox + indent guides + disclosure chevron + icon + filename)
			ui.Row(c).Grow(1).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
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

				ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)

				if tr.IsLoading {
					a.skeletonBar(c, 99).Size(28, 10)
				}
			})

			a.viewEntryTagCell(c, t, ent)

			sizeTxt := "--"
			if !ent.IsDir {
				sizeTxt = formatSize(ent.Size)
			}
			ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
			ui.Text(c, a.tr.RelTime(ent.ModTime)).FontSize(12).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
			a.viewAddedTime(c, ent)
		})
		if row.DoubleClicked() {
			anyItemInteracted = true
			idx, target := i, ent
			pendingAction = func() {
				t.clearSelection()
				t.SelectedIdx = idx
				a.openEntry(t, target)
			}
		} else if row.Clicked() {
			anyItemInteracted = true
			idx, mods, target := i, row.ClickModifiers(), ent
			pendingAction = func() {
				a.handleRowClick(t, idx, mods)
				if target.IsDir && !a.isLocalMacApp(target) && mods == 0 {
					a.toggleTreeDir(t, target.Path)
				}
			}
		}
	}).Grow(1).FillWidth().Padding(0, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	listEl.TrackScroll(&t.treeScroll)
	listEl.PopoverMenu(func(m *ui.Menu) {
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, listEl, &t.treeScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) viewGridEntries(c *ui.Context, t *Tab) {
	p := a.palette
	syncLoad := a.win == nil
	items := t.Filtered
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false
	nearGridEnd := false
	multiActive := len(t.SelectedSet) > 1
	gridEl := ui.GridView(c, &t.GridState, len(items), 152, 138, func(i int) {
		if t.CategoryID != "" && t.CategoryHasMore && !t.CategoryLoadingMore && len(items) >= categoryPageSize && i >= len(items)-6 {
			nearGridEnd = true
		}
		ent := items[i]
		selected := t.isPathSelected(ent.Path, i)
		isMacApp := a.isLocalMacApp(ent)
		isImg := ent.HostID == provider.LocalHostID && !ent.IsDir && !ent.IsCloudOnly() && IsRasterImageExt(entryIconExtension(ent))

		card := ui.Column(c.Key("grid:"+string(ent.HostID)+":"+ent.Path)).Fill().Padding(8, 8, 6, 8).Gap(7).AlignItems(ui.Center).
			Radius(9).Cursor(ui.CursorPointer).
			Drag(a.dragPayloadFor(t, ent, i))
		itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: card.Bounds()})
		if card.Pressed() || card.Dragging() {
			anyItemInteracted = true
		}
		if t.CategoryID != "" {
			card.Tooltip(a.compactDisplayPath(ent.HostID, ent.Path))
		}
		menuOpen := a.entryContextMenu(c, card, t, ent, selected)
		hovered := card.Hovered()
		targetCardBg := transparentOf(p.BgHover)
		targetCardBorder := transparentOf(p.BorderSubtle)
		targetFrameBorder := p.BorderSubtle
		if selected || menuOpen {
			targetCardBg = p.BgActive
			targetCardBorder = p.BorderDefault
			targetFrameBorder = p.BorderDefault
		} else if hovered {
			targetCardBg = p.BgHover
			targetCardBorder = p.BorderSubtle
			targetFrameBorder = p.BorderDefault
		}
		cardBg := card.AnimateColor("bg", targetCardBg, hoverColorAnim)
		cardBorder := card.AnimateColor("border", targetCardBorder, hoverColorAnim)
		frameBorder := card.AnimateColor("frameBorder", targetFrameBorder, hoverColorAnim)
		card.Background(cardBg).Border(1, cardBorder)
		if ent.IsDir && !isMacApp {
			if _, over := ui.DragOver[DragPayload](card); over {
				card.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
			}
			if payload, ok := ui.Drop[DragPayload](card); ok {
				dstHost, dstPath := ent.HostID, ent.Path
				pendingAction = func() {
					a.handleDropToDir(payload, dstHost, dstPath)
				}
			}
		}
		card.Children(func() {
			iconBox := ui.Box(c).FillWidth().Height(86).Radius(7).
				Background(p.BgSidebar).Border(1, frameBorder).
				AlignItems(ui.Center).Justify(ui.Center).Clip()
			iconBox.Children(func() {
				if isImg {
					if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 320, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Fill().Fit(ui.Cover).Radius(6)
						return
					}
				}
				if isMacApp {
					a.viewFileIcon(c, ent, 54, 128)
				} else {
					a.viewFileIcon(c, ent, 30, 64)
				}
				a.viewGridCloudBadge(c, ent)
			})

			// Crisp filename pill below thumbnail
			nameCol := p.TextPrimary
			lblWrap := ui.Box(c).Padding(1, 7).Radius(5).MaxWidthPercent(100)
			if selected {
				lblWrap.Background(p.TextPrimary)
				nameCol = p.BgCanvas
			}
			lblWrap.Children(func() {
				ui.Text(c, a.entryDisplayName(ent)).FontSize(12).FontWeight(500).TextColor(nameCol).SingleLine().TruncateMiddle().TextAlign(ui.Center)
			})

			if multiActive {
				chk := ui.Box(c).Absolute().Left(12).Top(12).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
				if selected {
					chk.Background(p.TextPrimary).Children(func() {
						ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(p.BgCanvas)
					})
				} else {
					chk.Background(p.BgCanvas.Alpha(0.75)).Border(1, p.BorderDefault)
				}
			}
		})
		if card.DoubleClicked() {
			anyItemInteracted = true
			idx, target := i, ent
			pendingAction = func() {
				t.clearSelection()
				t.SelectedIdx = idx
				a.openEntry(t, target)
			}
		} else if card.Clicked() {
			anyItemInteracted = true
			idx, mods := i, card.ClickModifiers()
			pendingAction = func() {
				a.handleRowClick(t, idx, mods)
			}
		}
	}).Grow(1).FillWidth().Gap(10).Padding(6, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	gridEl.TrackScroll(&t.gridScroll)
	gridEl.PopoverMenu(func(m *ui.Menu) {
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

const addedTimeColumnWidth = 78

func (a *App) viewAddedTime(c *ui.Context, ent provider.Entry) {
	ui.Text(c, a.tr.RelTime(ent.AddedTime)).FontSize(12).TextColor(a.palette.TextMuted).Width(addedTimeColumnWidth).TextAlign(ui.End)
}

func (a *App) sortHeaderBtn(c *ui.Context, t *Tab, label string, field SortField, align ui.Align) ui.Element {
	p := a.palette
	txt := label
	targetCol := p.TextMuted
	sortField, sortDesc := a.folderSort(t.CategoryID != "")
	if sortField == field {
		targetCol = p.TextSecondary
		if sortDesc {
			txt = label + " ↓"
		} else {
			txt = label + " ↑"
		}
	}
	b := ui.Box(c).Cursor(ui.CursorPointer)
	if b.Hovered() {
		targetCol = p.TextPrimary
	}
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	return b.Children(func() {
		ui.Text(c, txt).FontSize(11.5).TextColor(col).TextAlign(align).FillWidth()
	})
}

func (a *App) kvRow(c *ui.Context, k, v string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, k).FontSize(12).TextColor(a.palette.TextMuted).Width(68)
		ui.Text(c, v).FontSize(12).TextColor(a.palette.TextSecondary).Grow(1)
	})
}

func (a *App) viewStatusBar(c *ui.Context) {
	p := a.palette
	t := a.curTab()
	st := a.eng.Indexer.Status()

	idxTxt := a.tf("status.index_ready", st.Indexed)
	if st.Indexing {
		idxTxt = a.t("status.indexing")
	}
	vimTxt := a.t("status.vim_off")
	if a.vimMode {
		vimTxt = a.t("status.vim_on")
	}

	ui.Row(c).FillWidth().Height(26).PaddingX(12).AlignItems(ui.Center).Gap(12).
		Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
		itemCount := len(t.Filtered)
		if a.effectiveViewMode(t) == ViewTree {
			itemCount = t.visibleTreeEntryCount()
		}
		itemsTxt := a.tf("status.items", itemCount)
		if t.CategoryID != "" {
			if t.CategoryLoading && itemCount == 0 {
				itemsTxt = a.t("pane.loading")
			} else if strings.TrimSpace(t.FilterText) == "" && t.CategoryTotal > itemCount {
				itemsTxt = a.tf("status.items_loaded_of", itemCount, t.CategoryTotal)
			} else if t.CategoryHasMore {
				itemsTxt = a.tf("status.items_loaded_more", itemCount)
			}
		}
		if (t.CategoryID == "" && t.DirSkeleton) || (t.CategoryID != "" && t.CategorySkeleton) {
			a.skeletonBar(c, 4).Width(52).Height(10)
		} else {
			ui.Text(c, itemsTxt).FontSize(11).TextColor(p.TextMuted)
		}
		selEnts := a.selectedEntries(t)
		if len(selEnts) > 1 {
			var totalSz int64
			for _, e := range selEnts {
				if !e.IsDir {
					totalSz += e.Size
				}
			}
			ui.Text(c, a.tf("status.selected", len(selEnts), formatSize(totalSz))).FontSize(11).FontWeight(500).TextColor(p.TextPrimary)
		} else if len(selEnts) == 1 && !selEnts[0].IsDir {
			ui.Text(c, "· "+formatSize(selEnts[0].Size)).FontSize(11).TextColor(p.TextMuted)
		}
		if !isS3Host(t.HostID) {
			ui.Text(c, "· "+idxTxt).FontSize(11).TextColor(p.TextMuted)
		}
		a.viewS3Task(c)
		if a.clipboard != nil && len(a.clipboard.Paths) > 0 {
			mode := a.t("status.clip_copied")
			if a.clipboard.IsCut {
				mode = a.t("status.clip_cut")
			}
			lbl := filepath.Base(a.clipboard.Paths[0])
			if len(a.clipboard.Paths) > 1 {
				lbl = a.tf("status.items", len(a.clipboard.Paths))
			}
			ui.Text(c, fmt.Sprintf("· %s: %s", mode, lbl)).FontSize(11).TextColor(p.TextSecondary)
		}
		if a.statusNote != "" {
			ui.Text(c, "· "+a.statusNote).FontSize(11).TextColor(p.TextSecondary)
		}
		ui.Spacer(c)
		ui.Text(c, vimTxt).FontSize(11).TextColor(p.TextMuted)
		shortcutKeys := a.ShortcutDisplay(shortcut.ActionShowShortcuts)
		helpLabel := a.t("status.shortcuts_btn")
		if shortcutKeys != "" {
			helpLabel = shortcutKeys + " " + helpLabel
		}
		helpTip := a.t("shortcuts.title")
		if shortcutKeys != "" {
			helpTip = a.tf("status.shortcuts_tip", shortcutKeys)
		}
		helpBtn := ui.Box(c.Key("status:shortcuts-btn")).Padding(1, 6).Radius(4).Cursor(ui.CursorPointer).Tooltip(helpTip)
		targetHelpBg := p.BgKbd
		targetHelpFg := p.TextSecondary
		if helpBtn.Hovered() {
			targetHelpBg = p.BgActive
			targetHelpFg = p.TextPrimary
		}
		helpBg := helpBtn.AnimateColor("bg", targetHelpBg, hoverColorAnim)
		helpFg := helpBtn.AnimateColor("fg", targetHelpFg, hoverColorAnim)
		helpBtn.Background(helpBg).Children(func() {
			ui.Text(c, helpLabel).FontSize(10.5).TextColor(helpFg)
		})
		if helpBtn.Clicked() {
			a.shortcutsQuery = ""
			a.shortcutsOpen = true
		}
		ui.Text(c, a.t("status.quick_jump")).FontSize(11).TextColor(p.TextMuted)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	return a.styleIconButton(c, ui.Box(c), icon, tip)
}

func (a *App) styleIconButton(c *ui.Context, b ui.Element, icon *ui.SVG, tip string) ui.Element {
	p := a.palette
	b.Padding(5).Radius(6).Cursor(ui.CursorPointer).Tooltip(tip)
	targetBg := transparentOf(p.BgHover)
	targetCol := p.TextSecondary
	if b.Hovered() {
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
	b := ui.Box(c).Padding(3).Radius(5).Tooltip(tip)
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

func (a *App) segIconBtn(c *ui.Context, group, itemKey string, icon *ui.SVG, tip string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c.Key("seg-icon:"+group+":"+itemKey)).Padding(4, 6).Radius(4).Cursor(ui.CursorPointer).Tooltip(tip)
	targetCol := p.TextMuted
	targetBg := transparentOf(p.BgHover)
	if active {
		targetCol = p.TextPrimary
	} else if b.Hovered() {
		targetCol = p.TextPrimary
		targetBg = p.BgHover
	}
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		if active {
			ui.Box(c.Key("indicator")).
				Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Radius(4).Background(p.BgActive).
				ZIndex(-1).PassThrough().
				Transition(segIndicatorTransition(group))
		}
		ui.Icon(c, icon).Size(13, 13).TextColor(col)
	})
}

func (a *App) pillToggle(c *ui.Context, label string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(3, 8).Radius(5).Cursor(ui.CursorPointer)
	targetFg := p.TextMuted
	targetBg := transparentOf(p.BgActive)
	targetBorder := p.BorderSubtle
	if active {
		targetFg = p.TextPrimary
		targetBg = p.BgActive
		targetBorder = p.BorderDefault
	} else if b.Hovered() {
		targetFg = p.TextPrimary
		targetBg = p.BgHover
		targetBorder = p.BorderDefault
	}
	fg := b.AnimateColor("fg", targetFg, hoverColorAnim)
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	border := b.AnimateColor("border", targetBorder, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Border(1, border)
	return b.Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(fg)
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
			ui.Box(c.Key("indicator")).
				Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Radius(5).Background(p.BgActive).
				ZIndex(-1).PassThrough().
				Transition(segIndicatorTransition(group))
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

func categoryIcon(icon string) *ui.SVG {
	switch icon {
	case "code":
		return theme.IconCode
	case "image":
		return theme.IconImage
	case "archive":
		return theme.IconArchive
	default:
		return theme.IconDoc
	}
}

func (a *App) viewFileIcon(c *ui.Context, ent provider.Entry, displaySize float32, pixelSize int) {
	if a.usesNativeFileIcon(ent) {
		if asset := a.thumbs.GetFileIcon(ent.Path, ent.ModTime.UnixNano(), pixelSize, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(displaySize, displaySize).Fit(ui.Contain)
			return
		}
	}
	fallbackSize := min(displaySize, 30)
	ui.Box(c).Size(displaySize, displaySize).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Image(c, entryIcon(ent)).Size(fallbackSize, fallbackSize)
	})
}

func (a *App) viewEntryRowIcon(c *ui.Context, ent provider.Entry) {
	if ent.HostID == provider.LocalHostID && !ent.IsDir && !ent.IsCloudOnly() && IsRasterImageExt(entryIconExtension(ent)) {
		if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 96, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(20, 20).Fit(ui.Cover).Radius(4)
		} else {
			ui.Box(c).Size(20, 20).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				a.viewFileIcon(c, ent, 15, 64)
			})
		}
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

func entryTag(e provider.Entry) string {
	if len(e.Tags) > 0 {
		return e.Tags[0]
	}
	if e.IsDir {
		return ""
	}
	switch e.Ext {
	case ".go", ".rs", ".ts", ".js", ".py", ".sh":
		return "code"
	case ".json", ".yaml", ".yml", ".toml":
		return "conf"
	case ".md", ".txt", ".pdf", ".csv":
		return "docs"
	case ".png", ".jpg", ".jpeg", ".webp", ".svg":
		return "media"
	case ".zip", ".tar", ".gz", ".tgz":
		return "arch"
	default:
		return ""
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

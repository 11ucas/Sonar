package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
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
				a.showSidebar = false
			}
			if a.iconBtn(c, theme.IconSearch, a.t("sidebar.quick_jump")).Clicked() {
				a.markWindowInteracted()
				a.quickOpen = true
				a.quickSelected = 0
				a.runQuickSearch()
			}
		})

		// Pinned Device Selector positioned cleanly below the window chrome bar
		ui.Box(c).FillWidth().Padding(4, 10, 6, 10).Children(func() {
			a.viewDeviceSelector(c)
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(2, 8, 16, 8).Gap(2).Children(func() {
				// FAVORITES (also drag-and-drop move/transfer targets!)
				a.sidebarSectionLabel(c, a.t("sidebar.favorites"))
				for _, fav := range a.favorites {
					favItem := fav
					active := t.HostID == provider.LocalHostID && t.CategoryID == "" && t.Dir == favItem.Path
					row := a.sidebarRow(c.Key("sidebar:fav:"+favItem.Path), favItem.Icon, a.favoriteIconColor(favItem.Label), a.tr.FavoriteLabel(favItem.Label), 0, false, active, ui.Color{})
					if _, over := ui.DragOver[DragPayload](row); over {
						row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
					}
					if payload, ok := ui.Drop[DragPayload](row); ok {
						a.handleDropToDir(payload, provider.LocalHostID, favItem.Path)
					}
					if row.Clicked() {
						a.navigateTo(t, provider.LocalHostID, favItem.Path, "")
					}
				}
				if a.favoritesLoading {
					a.viewSidebarFavoritesSkeleton(c)
				}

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
					row := a.sidebarRow(c.Key("sidebar:cat:"+catItem.ID), ic, a.categoryIconColor(catItem.ID), a.tr.CategoryName(catItem.ID, catItem.Name), catItem.Count, a.catsLoading, active, ui.Color{})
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

				// COMPACT DIRECTORY TREE (also drop targets for dragging up to parent or into child folders)
				if t.CategoryID == "" {
					a.sidebarSectionLabel(c, a.t("sidebar.folders"))
					if t.DirSkeleton {
						a.viewSidebarFoldersSkeleton(c)
					} else {
						parent := filepath.Dir(t.Dir)
						if parent != t.Dir {
							pRow := a.sidebarRow(c.Key("sidebar:parent:"+parent), theme.IconFolder, p.IconFolderT, ".. ("+filepath.Base(parent)+")", 0, false, false, ui.Color{})
							if _, over := ui.DragOver[DragPayload](pRow); over {
								pRow.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
							}
							if payload, ok := ui.Drop[DragPayload](pRow); ok {
								a.handleDropToDir(payload, t.HostID, parent)
							}
							if pRow.Clicked() {
								a.navigateTo(t, t.HostID, parent, t.Dir)
							}
						}
						shown := 0
						for _, e := range t.Entries {
							if !e.IsDir || (!a.showHidden && e.IsHidden) {
								continue
							}
							if shown >= 12 {
								break
							}
							shown++
							sub := e
							sRow := a.sidebarRow(c.Key("sidebar:dir:"+sub.Path), theme.IconFolder, p.IconFolderT, sub.Name, 0, false, false, ui.Color{})
							if _, over := ui.DragOver[DragPayload](sRow); over {
								sRow.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
							}
							if payload, ok := ui.Drop[DragPayload](sRow); ok {
								a.handleDropToDir(payload, sub.HostID, sub.Path)
							}
							if sRow.Clicked() {
								a.navigateTo(t, t.HostID, sub.Path, "")
							}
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
				badge := a.t("device.local_badge")
				switch host.Kind {
				case "daemon":
					badge = a.t("device.daemon_badge")
				case "ssh":
					badge = a.t("device.ssh_badge")
				}
				row := ui.Row(c.Key("device-row:"+host.ID)).FillWidth().Height(32).PaddingX(6).Gap(4).AlignItems(ui.Center).Radius(6)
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
						ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
							ui.Text(c, badge).FontSize(10).TextColor(p.TextMuted)
						})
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
								Tooltip(a.t("device.sync_snapshot")).Children(func() {
								ui.Icon(c, theme.IconRefresh).Size(12, 12).TextColor(p.TextMuted)
							})
							if syncBtn.Clicked() {
								a.deviceMenuOpen = false
								a.syncRemoteSnapshotAsync(host.ID, a.hostDisplayName(host))
							}
						}
						rmBtn := ui.Box(c).Padding(3).Radius(4).Cursor(ui.CursorPointer).
							Tooltip(a.t("device.remove_host")).Children(func() {
							ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(p.TextMuted)
						})
						if rmBtn.Clicked() {
							a.removeRemoteHost(host.ID, a.hostDisplayName(host))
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

func (a *App) favoriteIconColor(label string) ui.Color {
	p := a.palette
	switch strings.ToLower(label) {
	case "home":
		return p.IconBlue
	case "desktop":
		return p.IconIndigo
	case "downloads":
		return p.IconTeal
	case "documents":
		return p.IconAmber
	case "projects":
		return p.IconViolet
	default:
		return p.TextSecondary
	}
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

func (a *App) sidebarSectionLabel(c *ui.Context, title string) {
	ui.Box(c).Padding(12, 8, 4, 8).Children(func() {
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
			ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg).Children(func() {
				ui.Text(c, fmt.Sprint(count)).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
			})
		}
		if statusDot != (ui.Color{}) {
			ui.Box(c).Size(6, 6).Radius(99).Background(statusDot)
		}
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
		if !a.showSidebar && a.isMacChrome() {
			wsPadLeft = 0
		}
		if !a.isMacChrome() {
			wsPadRight = 8
		}
		ui.Row(c).FillWidth().Height(42).Padding(0, wsPadRight, 0, wsPadLeft).AlignItems(ui.Center).Gap(6).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			if !a.showSidebar {
				if a.isMacChrome() {
					a.viewMacTrafficLights(c)
				}
				if a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_show")).Clicked() {
					a.showSidebar = true
				}
			}
			for i, tab := range a.tabs {
				idx := i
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
				el.Children(func() {
					ui.Icon(c, theme.IconFolder).Size(13, 13).TextColor(fg)
					ui.Text(c, tab.Title()).FontSize(12.5).TextColor(fg).SingleLine()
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
				a.showPreview = !a.showPreview
				if a.showPreview {
					a.syncPreview()
				}
			}
			if !a.isMacChrome() {
				a.viewWinLinuxControls(c)
			}
		})

		// Active Directory Tab Body: File Pane + per-Tab Preview Area
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			if a.showPreview {
				ui.Split(c, &t.PreviewWidth,
					func() { a.viewFilePane(c, t) },
					func() { a.viewPreviewArea(c, t) },
				).Fill().SplitSecond().SplitLimits(ui.SplitLimits{FirstMin: 280, SecondMin: 240}).SplitReset(defaultPreviewWidth)
			} else {
				a.viewFilePane(c, t)
			}
		})
	})
}

func (a *App) viewFilePane(c *ui.Context, t *Tab) {
	p := a.palette

	paneCol := ui.Column(c).Fill().Padding(10, 14, 0, 14).Gap(8)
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
		ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Gap(4).Children(func() {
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
				ui.Row(c).Grow(1).Height(26).PaddingX(8).AlignItems(ui.Center).Gap(6).
					Background(p.BgInput).Border(1, borderC).Radius(6).Children(func() {
					inp := ui.TextInput(c, &t.PathInput).Grow(1).
						Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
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
					goBtn := ui.Box(c.Key("path-go-btn")).Padding(1, 6).Radius(4).Cursor(ui.CursorPointer).Tooltip(a.t("pane.go_path"))
					targetGoBg := p.BgActive
					if goBtn.Hovered() {
						targetGoBg = p.BorderStrong
					}
					goBtn.Background(goBtn.AnimateColor("bg", targetGoBg, hoverColorAnim)).Children(func() {
						ui.Text(c, "↵").FontSize(11).TextColor(p.TextPrimary)
					})
					if goBtn.Clicked() {
						a.submitPathInput(t)
					}
				})
			} else {
				if t.CategoryID != "" {
					ui.Text(c, a.t("pane.ai_category")).FontSize(12).TextColor(p.TextMuted).SingleLine()
					ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
					ui.Text(c, t.CategoryLbl).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				} else {
					segs := breadcrumbSegments(t.Dir, a.hostHomeDir(t.HostID))
					for i, seg := range segs {
						if i > 0 {
							ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
						}
						isLast := i == len(segs)-1
						targetCol := p.TextSecondary
						tip := a.tf("pane.open_path", seg.path)
						if isLast {
							targetCol = p.TextPrimary
							tip = a.t("pane.click_edit_path")
						}
						btn := ui.Box(c.Key("crumb:"+seg.path)).Padding(2, 5).Radius(4).Cursor(ui.CursorPointer).Tooltip(tip)
						targetBg := transparentOf(p.BgHover)
						if btn.Hovered() {
							targetBg = p.BgHover
							targetCol = p.TextPrimary
						}
						bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
						col := btn.AnimateColor("fg", targetCol, hoverColorAnim)
						if bg.A > 0 {
							btn.Background(bg)
						}
						btn.Children(func() {
							ui.Text(c, seg.label).FontSize(12.5).TextColor(col).SingleLine()
						})
						if !isLast {
							if _, over := ui.DragOver[DragPayload](btn); over {
								btn.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
							}
							if payload, ok := ui.Drop[DragPayload](btn); ok {
								a.handleDropToDir(payload, t.HostID, seg.path)
							}
						}
						if btn.Clicked() {
							if isLast {
								a.startPathEdit(t)
							} else {
								a.navigateTo(t, t.HostID, seg.path, "")
							}
						}
					}
				}
				// Clickable blank strip to enter direct path input (like Finder/Explorer address bar)
				editStrip := ui.Box(c).Grow(1).Height(26).Cursor(ui.CursorText).Tooltip(a.t("pane.click_edit_strip"))
				if editStrip.Clicked() {
					a.startPathEdit(t)
				}
			}

			if t.CategoryID == "" {
				if a.iconBtn(c, theme.IconSparkles, a.t("pane.organize_ai")).Clicked() {
					a.openOrganizeModal(t)
				}
				if a.iconBtn(c, theme.IconFolderPlus, a.t("pane.new_folder_tip")).Clicked() {
					a.openNewFolderDialog(t)
				}
				if a.iconBtn(c, theme.IconTerminal, a.t("pane.open_terminal_dir")).Clicked() {
					a.openInTerminal(t.Dir, true)
				}
			}
		})

		// Inline filter / quick-jump trigger input
		ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).Gap(8).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7).Children(func() {
			ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(p.TextMuted)
			prev := t.FilterText
			inp := ui.TextInput(c, &t.FilterText).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder(a.t("pane.filter_placeholder"))
			if t.FilterText != prev {
				a.markWindowInteracted()
				if t.CategoryID != "" {
					a.scheduleCategoryFilter(t)
				} else {
					a.applyFilterAndSort(t)
					a.syncPreview()
				}
			}
			_ = inp
			kbd := ui.Box(c.Key("filter:kbd-trigger")).Padding(2, 6).Radius(4).Cursor(ui.CursorPointer)
			targetKbdBg := p.BgKbd
			targetKbdFg := p.TextMuted
			if kbd.Hovered() {
				targetKbdBg = p.BgActive
				targetKbdFg = p.TextPrimary
			}
			kbdBg := kbd.AnimateColor("bg", targetKbdBg, hoverColorAnim)
			kbdFg := kbd.AnimateColor("fg", targetKbdFg, hoverColorAnim)
			kbd.Background(kbdBg).Children(func() {
				ui.Text(c, "⌘K").FontSize(11).TextColor(kbdFg)
			})
			if kbd.Clicked() {
				a.markWindowInteracted()
				a.quickOpen = true
				a.quickSelected = 0
				a.runQuickSearch()
			}
		})

		if t.ErrMsg != "" {
			ui.Box(c).Padding(16).Children(func() {
				ui.Text(c, a.tf("pane.error_prefix", t.ErrMsg)).FontSize(12.5).TextColor(p.AccentDanger)
			})
			return
		}
		if (t.CategoryID != "" && t.CategorySkeleton) || (t.CategoryID == "" && t.DirSkeleton) {
			a.viewFolderSkeleton(c, t)
			return
		}
		mode := a.effectiveViewMode(t)
		isEmpty := len(t.Filtered) == 0
		if mode == ViewTree {
			isEmpty = len(t.TreeRows) == 0
		}
		if isEmpty {
			emptyBox := ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("pane.empty")).FontSize(13).TextColor(p.TextMuted)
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

		// List & Tree view shared clickable sort headers
		ui.Column(c.Key("folder:list-content")).Grow(1).FillWidth().Transition(contentRevealTransition).Children(func() {
			ui.Row(c).FillWidth().Height(26).PaddingX(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				if a.sortHeaderBtn(c, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Clicked() {
					a.toggleSort(SortName)
				}
				ui.Text(c, a.t("pane.col_tag")).FontSize(11.5).TextColor(p.TextMuted).Width(74)
				if a.sortHeaderBtn(c, a.t("pane.col_size"), SortSize, ui.End).Width(64).Clicked() {
					a.toggleSort(SortSize)
				}
				if a.sortHeaderBtn(c, a.t("pane.col_modified"), SortModified, ui.End).Width(78).Clicked() {
					a.toggleSort(SortModified)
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
			ui.List(c, &t.ListState, len(items), func(i int) {
				ent := items[i]
				selected := t.isPathSelected(ent.Path, i)
				multiActive := len(t.SelectedSet) > 1
				row := ui.Row(c).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
					Drag(a.dragPayloadFor(t, ent, i))
				hovered := row.Hovered()
				if selected {
					row.Background(p.BgActive)
				} else if hovered {
					row.Background(p.BgHover)
				}
				if ent.IsDir {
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
					if ent.HostID == provider.LocalHostID && !ent.IsDir && IsRasterImageExt(ent.Ext) {
						if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 96, a.win == nil); asset != nil && asset.Bitmap != nil {
							ui.Image(c, asset.Bitmap).Size(20, 20).Fit(ui.Cover).Radius(4)
						} else {
							a.skeletonBar(c, 4).Size(20, 20)
						}
					} else {
						ic := entryIcon(ent)
						icCol := p.TextSecondary
						if selected || hovered {
							icCol = p.TextPrimary
						}
						ui.Icon(c, ic).Size(15, 15).TextColor(icCol)
					}
					ui.Text(c, ent.Name).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)

					tagBox := ui.Box(c).Width(74).AlignItems(ui.Start)
					tagBox.Children(func() {
						if tag := entryTag(ent); tag != "" {
							ui.Box(c).Padding(1, 6).Radius(99).Border(1, p.BorderDefault).Children(func() {
								ui.Text(c, "#"+tag).FontSize(10.5).TextColor(p.TextSecondary)
							})
						}
					})

					sizeTxt := "--"
					if !ent.IsDir {
						sizeTxt = formatSize(ent.Size)
					}
					ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
					ui.Text(c, a.tr.RelTime(ent.ModTime)).FontSize(12).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
				})
				row.PopoverMenu(func(m *ui.Menu) {
					a.markWindowInteracted()
					if !t.isPathSelected(ent.Path, i) {
						t.clearSelection()
						t.SelectedIdx = i
						t.AnchorIdx = i
						a.syncPreview()
					}
					a.buildEntryContextMenu(c, m, t, ent)
				}, a.contextMenuOptions())
				if row.DoubleClicked() {
					idx, target := i, ent
					pendingAction = func() {
						t.clearSelection()
						t.SelectedIdx = idx
						a.openEntry(t, target)
					}
				} else if row.Clicked() {
					idx, mods := i, row.ClickModifiers()
					pendingAction = func() {
						a.handleRowClick(t, idx, mods)
					}
				}
			}).Grow(1).FillWidth()
			if t.CategoryID != "" && t.CategoryLoadingMore {
				a.viewCategoryLoadMoreSkeleton(c)
			}
			if t.CategoryID != "" && (t.CategoryHasMore || t.CategoryLoadingMore) {
				a.viewCategoryLoadMoreBar(c, t)
			}
			if pendingAction != nil {
				pendingAction()
			}
		})
	})
}

func (a *App) viewCategoryLoadMoreBar(c *ui.Context, t *Tab) {
	p := a.palette
	var summary string
	if strings.TrimSpace(t.FilterText) == "" && t.CategoryTotal > len(t.Filtered) {
		summary = a.tf("status.items_loaded_of", len(t.Filtered), t.CategoryTotal)
	} else {
		summary = a.tf("status.items_loaded_more", len(t.Filtered))
	}

	ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).Gap(8).
		BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
		ui.Text(c, summary).FontSize(11.5).TextColor(p.TextMuted).SingleLine().Grow(1)
		if t.CategoryLoadingMore {
			ui.Text(c, a.t("pane.loading_more")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
		} else if t.CategoryHasMore {
			btn := ui.Box(c).Padding(3, 10).Radius(5).Background(p.BgHover).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
			if btn.Hovered() {
				btn.Background(p.BgActive)
			}
			btn.Children(func() {
				ui.Text(c, a.tf("pane.load_more", categoryPageSize)).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			})
			if btn.Clicked() {
				a.loadMoreCategoryEntries(t)
			}
		}
	})
}

func (a *App) viewTreeEntries(c *ui.Context, t *Tab) {
	p := a.palette
	rows := t.TreeRows
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	listEl := ui.List(c, &t.TreeState, len(rows), func(i int) {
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

		ent := tr.Entry
		selected := t.isPathSelected(ent.Path, i)
		row := ui.Row(c).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
			Drag(a.dragPayloadFor(t, ent, i))
		hovered := row.Hovered()
		if selected {
			row.Background(p.BgActive)
		} else if hovered {
			row.Background(p.BgHover)
		}
		if ent.IsDir {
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
					if ent.IsDir {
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

				if ent.HostID == provider.LocalHostID && !ent.IsDir && IsRasterImageExt(ent.Ext) {
					if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 96, a.win == nil); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Size(20, 20).Fit(ui.Cover).Radius(4)
					} else {
						ui.Icon(c, theme.IconImage).Size(15, 15).TextColor(p.TextSecondary)
					}
				} else {
					ic := entryIcon(ent)
					icCol := p.TextSecondary
					if selected || hovered {
						icCol = p.TextPrimary
					}
					ui.Icon(c, ic).Size(15, 15).TextColor(icCol)
				}

				ui.Text(c, ent.Name).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)

				if tr.IsLoading {
					a.skeletonBar(c, 99).Size(28, 10)
				}
			})

			tagBox := ui.Box(c).Width(74).AlignItems(ui.Start)
			tagBox.Children(func() {
				if tag := entryTag(ent); tag != "" {
					ui.Box(c).Padding(1, 6).Radius(99).Border(1, p.BorderDefault).Children(func() {
						ui.Text(c, "#"+tag).FontSize(10.5).TextColor(p.TextSecondary)
					})
				}
			})

			sizeTxt := "--"
			if !ent.IsDir {
				sizeTxt = formatSize(ent.Size)
			}
			ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
			ui.Text(c, a.tr.RelTime(ent.ModTime)).FontSize(12).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
		})
		row.PopoverMenu(func(m *ui.Menu) {
			a.markWindowInteracted()
			if !t.isPathSelected(ent.Path, i) {
				t.clearSelection()
				t.SelectedIdx = i
				t.AnchorIdx = i
				a.syncPreview()
			}
			a.buildEntryContextMenu(c, m, t, ent)
		}, a.contextMenuOptions())
		if row.DoubleClicked() {
			idx, target := i, ent
			pendingAction = func() {
				t.clearSelection()
				t.SelectedIdx = idx
				a.openEntry(t, target)
			}
		} else if row.Clicked() {
			idx, mods, target := i, row.ClickModifiers(), ent
			pendingAction = func() {
				a.handleRowClick(t, idx, mods)
				if target.IsDir && mods == 0 {
					a.toggleTreeDir(t, target.Path)
				}
			}
		}
	}).Grow(1).FillWidth()
	listEl.PopoverMenu(func(m *ui.Menu) {
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) viewGridEntries(c *ui.Context, t *Tab) {
	p := a.palette
	syncLoad := a.win == nil
	items := t.Filtered
	var pendingAction func()
	nearGridEnd := false
	ui.GridView(c, &t.GridState, len(items), 152, 138, func(i int) {
		if t.CategoryID != "" && t.CategoryHasMore && !t.CategoryLoadingMore && len(items) >= categoryPageSize && i >= len(items)-6 {
			nearGridEnd = true
		}
		ent := items[i]
		selected := t.isPathSelected(ent.Path, i)
		isImg := ent.HostID == provider.LocalHostID && !ent.IsDir && IsRasterImageExt(ent.Ext)

		card := ui.Column(c.Key("grid:"+ent.Path)).Fill().Padding(8, 8, 6, 8).Gap(7).AlignItems(ui.Center).
			Radius(9).Cursor(ui.CursorPointer).
			Drag(a.dragPayloadFor(t, ent, i))
		hovered := card.Hovered()
		targetCardBg := transparentOf(p.BgHover)
		targetCardBorder := transparentOf(p.BorderSubtle)
		targetFrameBorder := p.BorderSubtle
		targetIcCol := p.TextSecondary
		if selected {
			targetCardBg = p.BgActive
			targetCardBorder = p.BorderDefault
			targetFrameBorder = p.BorderDefault
			targetIcCol = p.TextPrimary
		} else if hovered {
			targetCardBg = p.BgHover
			targetCardBorder = p.BorderSubtle
			targetFrameBorder = p.BorderDefault
			targetIcCol = p.TextPrimary
		}
		cardBg := card.AnimateColor("bg", targetCardBg, hoverColorAnim)
		cardBorder := card.AnimateColor("border", targetCardBorder, hoverColorAnim)
		frameBorder := card.AnimateColor("frameBorder", targetFrameBorder, hoverColorAnim)
		icCol := card.AnimateColor("ic", targetIcCol, hoverColorAnim)
		card.Background(cardBg).Border(1, cardBorder)
		if ent.IsDir {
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
			if isImg {
				thumbFrame := ui.Box(c).FillWidth().Height(86).Radius(7).
					Background(p.BgSidebar).Border(1, frameBorder).
					AlignItems(ui.Center).Justify(ui.Center).Clip()
				thumbFrame.Children(func() {
					if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 320, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Fill().Fit(ui.Cover).Radius(6)
					} else {
						a.skeletonBar(c, 6).Fill()
					}
				})
			} else {
				iconBox := ui.Box(c).FillWidth().Height(86).Radius(7).
					Background(p.BgSidebar).Border(1, frameBorder).
					AlignItems(ui.Center).Justify(ui.Center)
				iconBox.Children(func() {
					ui.Icon(c, entryIcon(ent)).Size(30, 30).TextColor(icCol)
				})
			}

			// Crisp filename pill below thumbnail
			nameCol := p.TextPrimary
			lblWrap := ui.Box(c).Padding(1, 7).Radius(5).MaxWidthPercent(100)
			if selected {
				lblWrap.Background(p.TextPrimary)
				nameCol = p.BgCanvas
			}
			lblWrap.Children(func() {
				ui.Text(c, ent.Name).FontSize(12).FontWeight(500).TextColor(nameCol).SingleLine().TruncateMiddle().TextAlign(ui.Center)
			})
		})
		card.PopoverMenu(func(m *ui.Menu) {
			a.markWindowInteracted()
			if !t.isPathSelected(ent.Path, i) {
				t.clearSelection()
				t.SelectedIdx = i
				t.AnchorIdx = i
				a.syncPreview()
			}
			a.buildEntryContextMenu(c, m, t, ent)
		}, a.contextMenuOptions())
		if card.DoubleClicked() {
			idx, target := i, ent
			pendingAction = func() {
				t.clearSelection()
				t.SelectedIdx = idx
				a.openEntry(t, target)
			}
		} else if card.Clicked() {
			idx, mods := i, card.ClickModifiers()
			pendingAction = func() {
				a.handleRowClick(t, idx, mods)
			}
		}
	}).Grow(1).FillWidth().Gap(10).PaddingY(6)
	if t.CategoryID != "" && (t.CategoryHasMore || t.CategoryLoadingMore) {
		a.viewCategoryLoadMoreBar(c, t)
	}
	if nearGridEnd {
		a.loadMoreCategoryEntries(t)
	}
	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) sortHeaderBtn(c *ui.Context, label string, field SortField, align ui.Align) ui.Element {
	p := a.palette
	txt := label
	targetCol := p.TextMuted
	if a.sortField == field {
		targetCol = p.TextSecondary
		if a.sortDesc {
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
		ui.Text(c, "· "+idxTxt).FontSize(11).TextColor(p.TextMuted)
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
		helpBtn := ui.Box(c.Key("status:shortcuts-btn")).Padding(1, 6).Radius(4).Cursor(ui.CursorPointer).Tooltip(a.t("status.shortcuts_tip"))
		targetHelpBg := p.BgKbd
		targetHelpFg := p.TextSecondary
		if helpBtn.Hovered() {
			targetHelpBg = p.BgActive
			targetHelpFg = p.TextPrimary
		}
		helpBg := helpBtn.AnimateColor("bg", targetHelpBg, hoverColorAnim)
		helpFg := helpBtn.AnimateColor("fg", targetHelpFg, hoverColorAnim)
		helpBtn.Background(helpBg).Children(func() {
			ui.Text(c, a.t("status.shortcuts_btn")).FontSize(10.5).TextColor(helpFg)
		})
		if helpBtn.Clicked() {
			a.shortcutsQuery = ""
			a.shortcutsOpen = true
		}
		ui.Text(c, a.t("status.quick_jump")).FontSize(11).TextColor(p.TextMuted)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(5).Radius(6).Cursor(ui.CursorPointer).Tooltip(tip)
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
	b := ui.Box(c.Key("seg-icon:" + group + ":" + itemKey)).Padding(4, 6).Radius(4).Cursor(ui.CursorPointer).Tooltip(tip)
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
	b := ui.Box(c.Key("seg:" + group + ":" + itemKey)).Padding(2, 9).Radius(5).Cursor(ui.CursorPointer)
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
	clean := filepath.Clean(dir)
	var out []crumb
	if home != "" && strings.HasPrefix(clean, home) {
		out = append(out, crumb{label: "~", path: home})
		rest := strings.TrimPrefix(clean[len(home):], string(os.PathSeparator))
		cur := home
		if rest != "" {
			for _, part := range strings.Split(rest, string(os.PathSeparator)) {
				cur = filepath.Join(cur, part)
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
		cur = filepath.Join(cur, part)
		out = append(out, crumb{label: part, path: cur})
	}
	return out
}

func initialFavorites(home string) []favoriteItem {
	if home == "" {
		return []favoriteItem{}
	}
	return []favoriteItem{{Label: "Home", Path: home, Icon: theme.IconHome}}
}

func buildFavorites(home string) []favoriteItem {
	items := []favoriteItem{}
	if home != "" {
		items = append(items, favoriteItem{Label: "Home", Path: home, Icon: theme.IconHome})
		for _, sub := range []struct {
			name string
			icon *ui.SVG
		}{
			{"Desktop", theme.IconDevice},
			{"Downloads", theme.IconDownload},
			{"Documents", theme.IconDoc},
			{"projects", theme.IconCode},
			{"Projects", theme.IconCode},
		} {
			p := filepath.Join(home, sub.name)
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				items = append(items, favoriteItem{Label: sub.name, Path: p, Icon: sub.icon})
			}
		}
	}
	return items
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

func entryIcon(e provider.Entry) *ui.SVG {
	if e.IsDir {
		return theme.IconFolder
	}
	switch e.Ext {
	case ".go", ".rs", ".ts", ".tsx", ".js", ".py", ".json", ".yaml", ".yml", ".toml", ".sh":
		return theme.IconCode
	case ".md", ".txt", ".pdf", ".csv", ".tsv":
		return theme.IconDoc
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".mp4", ".mov":
		return theme.IconImage
	case ".zip", ".tar", ".gz", ".tgz", ".7z":
		return theme.IconArchive
	default:
		return theme.IconFile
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

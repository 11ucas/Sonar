package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
)

func (a *App) viewSidebar(c *ui.Context) {
	p := a.palette
	t := a.activePaneTab()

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
					row := a.sidebarRow(c, favItem.Icon, a.favoriteIconColor(favItem.Label), a.tr.FavoriteLabel(favItem.Label), 0, active, ui.Color{})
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

				// AI CATEGORIES + Settings button (drag files onto any category to batch-assign & lock!)
				ui.Row(c).FillWidth().Padding(12, 8, 4, 8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.t("sidebar.ai_categories")).FontSize(11).FontWeight(500).TextColor(a.palette.TextMuted).Grow(1)
					btn := ui.Box(c).Padding(2).Radius(4).Cursor(ui.CursorPointer).Tooltip(a.t("sidebar.ai_settings")).Children(func() {
						ui.Icon(c, theme.IconSettings).Size(12, 12).TextColor(a.palette.TextMuted)
					})
					if btn.Clicked() {
						a.openAISettingsModal()
					}
				})
				for _, cat := range a.cats {
					catItem := cat
					active := t.CategoryID == catItem.ID
					ic := categoryIcon(catItem.Icon)
					row := a.sidebarRow(c, ic, a.categoryIconColor(catItem.ID), a.tr.CategoryName(catItem.ID, catItem.Name), catItem.Count, active, ui.Color{})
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
					parent := filepath.Dir(t.Dir)
					if parent != t.Dir {
						pRow := a.sidebarRow(c, theme.IconFolder, p.IconFolderT, ".. ("+filepath.Base(parent)+")", 0, false, ui.Color{})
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
						sRow := a.sidebarRow(c, theme.IconFolder, p.IconFolderT, sub.Name, 0, false, ui.Color{})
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
			})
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

	triggerBg := p.BgHover
	triggerBorder := p.BorderSubtle
	if a.deviceMenuOpen {
		triggerBg = p.BgActive
		triggerBorder = p.BorderDefault
	}

	selectorBtn := ui.Row(c).FillWidth().Height(32).PaddingX(9).Gap(7).
		AlignItems(ui.Center).Radius(7).Background(triggerBg).Border(1, triggerBorder).
		Cursor(ui.CursorPointer).Tooltip(a.t("device.selector_tip")).Children(func() {
		ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
		ui.Text(c, a.hostDisplayName(curHost)).FontSize(12.5).FontWeight(600).
			TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
		ui.Icon(c, theme.IconChevronDown).Size(12, 12).TextColor(p.TextMuted)
	})
	if selectorBtn.Clicked() {
		a.deviceMenuOpen = !a.deviceMenuOpen
	}

	if a.deviceMenuOpen {
		ui.Popover(c, selectorBtn, &a.deviceMenuOpen, func() {
			ui.Column(c).MinWidth(220).MaxWidth(280).Gap(2).Children(func() {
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
					rowBg := ui.Color{}
					textCol := p.TextSecondary
					weight := 400
					if isActive {
						rowBg = p.BgActive
						textCol = p.TextPrimary
						weight = 500
					}
					ui.Row(c).FillWidth().Height(32).PaddingX(6).Gap(4).AlignItems(ui.Center).
						Radius(6).Background(rowBg).Children(func() {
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
				addRow := ui.Row(c).FillWidth().Height(30).PaddingX(8).Gap(8).
					AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).Children(func() {
					ui.Icon(c, theme.IconPlus).Size(14, 14).TextColor(p.TextSecondary)
					ui.Text(c, a.t("device.add_device")).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().Grow(1)
				})
				if addRow.Clicked() {
					a.deviceMenuOpen = false
					a.openAddHostModal()
				}
			})
		}).Padding(5).Radius(8).Background(p.BgElevated).Border(1, p.BorderDefault)
	}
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

func (a *App) sidebarRow(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label string, count int, active bool, statusDot ui.Color) ui.Element {
	p := a.palette
	textCol := p.TextSecondary
	if active {
		textCol = p.TextPrimary
	}
	if iconColor == (ui.Color{}) {
		iconColor = textCol
	}
	row := ui.Row(c).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	if active {
		row.Background(p.BgActive)
	}
	return row.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
		}
		ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if count > 0 {
			ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg).Children(func() {
				ui.Text(c, fmt.Sprint(count)).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
			})
		}
		if statusDot != (ui.Color{}) {
			ui.Box(c).Size(6, 6).Radius(99).Background(statusDot)
		}
	})
}

func (a *App) viewCenterAndPreview(c *ui.Context) {
	if a.showPreview {
		ui.Split(c, &a.previewWidth,
			func() { a.viewWorkspace(c) },
			func() { a.viewPreviewPane(c) },
		).Fill().SplitSecond().SplitLimits(ui.SplitLimits{FirstMin: 320, SecondMin: 280, SecondMax: 720}).SplitReset(400)
	} else {
		a.viewWorkspace(c)
	}
}

func (a *App) viewWorkspace(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Top Tab Bar + View Controls (42px tall, vertically centered with window controls)
		wsPadLeft := float32(10)
		wsPadRight := float32(10)
		if !a.showSidebar && a.isMacChrome() {
			wsPadLeft = 0
		}
		if !a.showPreview && !a.isMacChrome() {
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
				fg := p.TextSecondary
				if active {
					fg = p.TextPrimary
				}
				el := ui.Row(c).Height(28).PaddingX(10).Gap(6).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
				if active {
					el.Background(p.BgActive)
				}
				el.Children(func() {
					ui.Icon(c, theme.IconFolder).Size(13, 13).TextColor(fg)
					ui.Text(c, tab.Title()).FontSize(12.5).TextColor(fg).SingleLine()
					if len(a.tabs) > 1 {
						closeBtn := ui.Box(c).Padding(2).Radius(4).Cursor(ui.CursorPointer).Children(func() {
							ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(p.TextMuted)
						})
						if closeBtn.Clicked() {
							a.markWindowInteracted()
							a.tabs = append(a.tabs[:idx], a.tabs[idx+1:]...)
							if a.activeTab >= len(a.tabs) {
								a.activeTab = len(a.tabs) - 1
							}
							a.syncActiveDirWatches()
							a.syncPreview()
						}
					}
				})
				if el.Clicked() {
					if a.activeTab != idx || a.rightFocused {
						a.markWindowInteracted()
					}
					a.activeTab = idx
					a.rightFocused = false
					a.syncActiveDirWatches()
					a.syncPreview()
				}
			}
			if a.iconBtn(c, theme.IconPlus, a.t("toolbar.new_tab")).Clicked() {
				a.markWindowInteracted()
				nt := &Tab{HostID: a.curTab().HostID, Dir: a.curTab().Dir}
				a.tabs = append(a.tabs, nt)
				a.activeTab = len(a.tabs) - 1
				a.rightFocused = false
				a.loadTab(nt)
			}
			ui.Box(c).Grow(1).FillHeight().DragWindow()

			// List / Grid segmented icon toggle
			ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
				if a.segIconBtn(c, theme.IconList, a.t("toolbar.list_view"), a.viewMode == ViewList).Clicked() {
					a.markWindowInteracted()
					a.viewMode = ViewList
				}
				if a.segIconBtn(c, theme.IconGrid, a.t("toolbar.grid_view"), a.viewMode == ViewGrid).Clicked() {
					a.markWindowInteracted()
					a.viewMode = ViewGrid
				}
			})

			if a.pillToggle(c, a.t("toolbar.split"), a.dualPane).Clicked() {
				a.markWindowInteracted()
				a.dualPane = !a.dualPane
				if !a.dualPane {
					a.rightFocused = false
				}
				a.syncActiveDirWatches()
			}
			if a.pillToggle(c, a.t("toolbar.vim"), a.vimMode).Clicked() {
				a.vimMode = !a.vimMode
				a.saveConfigAsync()
			}
			themeLabel := a.t("toolbar.theme_light")
			if !a.palette.Dark {
				themeLabel = a.t("toolbar.theme_dark")
			}
			if a.pillToggle(c, themeLabel, false).Clicked() {
				a.toggleTheme()
			}
			if a.pillToggle(c, a.t("toolbar.lang_pill"), false).Tooltip(a.t("toolbar.lang_tip")).Clicked() {
				a.toggleLanguage()
			}
			if a.iconBtn(c, theme.IconPreview, a.t("toolbar.toggle_preview")).Clicked() {
				a.markWindowInteracted()
				a.showPreview = !a.showPreview
				if a.showPreview {
					a.syncPreview()
				}
			}
			if !a.showPreview && !a.isMacChrome() {
				a.viewWinLinuxControls(c)
			}
		})

		// File Pane(s): single or optional dual-pane split
		if a.dualPane {
			ui.Row(c).Grow(1).FillWidth().Children(func() {
				ui.Box(c).Grow(1).FillHeight().BorderWidth(0, 1, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
					a.viewFilePane(c, a.curTab(), false)
				})
				ui.Box(c).Grow(1).FillHeight().Children(func() {
					a.viewFilePane(c, a.rightTab, true)
				})
			})
		} else {
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				a.viewFilePane(c, a.curTab(), false)
			})
		}
	})
}

func (a *App) viewFilePane(c *ui.Context, t *Tab, isRightPane bool) {
	p := a.palette
	isFocusedPane := (!a.dualPane && !isRightPane) || (a.dualPane && a.rightFocused == isRightPane)

	focusPane := func() {
		if a.dualPane {
			a.rightFocused = isRightPane
		}
	}

	paneCol := ui.Column(c).Fill().Padding(10, 14, 0, 14).Gap(8)
	if t.CategoryID == "" {
		if _, over := ui.DragOver[DragPayload](paneCol); over {
			paneCol.Border(1, p.AccentInfo)
		}
		if paneCol.FileDragOver() {
			paneCol.Border(1, p.AccentInfo)
		}
		if payload, ok := ui.Drop[DragPayload](paneCol); ok {
			focusPane()
			a.handleDropToDir(payload, t.HostID, t.Dir)
		}
		if extFiles := paneCol.DroppedFiles(); len(extFiles) > 0 {
			focusPane()
			a.handleExternalOSDrop(t, extFiles)
		}
	}
	paneCol.Children(func() {
		// Back / Forward + Breadcrumb (click empty area, active segment, or ⌘L to edit path directly) + Quick Actions
		ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Gap(4).Children(func() {
			if a.navArrowBtn(c, theme.IconBack, a.t("pane.back"), len(t.BackStack) > 0).Clicked() {
				focusPane()
				a.goBack(t)
			}
			if a.navArrowBtn(c, theme.IconForward, a.t("pane.forward"), len(t.ForwardStack) > 0).Clicked() {
				focusPane()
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
						focusPane()
						a.submitPathInput(t)
					} else if inp.FocusLeft() {
						a.cancelPathEdit(t)
					}
					goBtn := ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgActive).Cursor(ui.CursorPointer).Tooltip(a.t("pane.go_path")).Children(func() {
						ui.Text(c, "↵").FontSize(11).TextColor(p.TextPrimary)
					})
					if goBtn.Clicked() {
						focusPane()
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
						col := p.TextSecondary
						tip := a.tf("pane.open_path", seg.path)
						if isLast {
							col = p.TextPrimary
							tip = a.t("pane.click_edit_path")
						}
						btn := ui.Box(c).Padding(2, 4).Radius(4).Cursor(ui.CursorPointer).Tooltip(tip).Children(func() {
							ui.Text(c, seg.label).FontSize(12.5).TextColor(col).SingleLine()
						})
						if !isLast {
							if _, over := ui.DragOver[DragPayload](btn); over {
								btn.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
							}
							if payload, ok := ui.Drop[DragPayload](btn); ok {
								focusPane()
								a.handleDropToDir(payload, t.HostID, seg.path)
							}
						}
						if btn.Clicked() {
							focusPane()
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
					focusPane()
					a.startPathEdit(t)
				}
			}

			if t.CategoryID == "" {
				if a.iconBtn(c, theme.IconSparkles, a.t("pane.organize_ai")).Clicked() {
					focusPane()
					a.openOrganizeModal(t)
				}
				if a.iconBtn(c, theme.IconFolderPlus, a.t("pane.new_folder_tip")).Clicked() {
					focusPane()
					a.openNewFolderDialog(t)
				}
				if a.iconBtn(c, theme.IconTerminal, a.t("pane.open_terminal_dir")).Clicked() {
					a.openInTerminal(t.Dir, true)
				}
			}
		})

		// Inline filter / quick-jump trigger input
		borderCol := p.BorderDefault
		if a.dualPane && isFocusedPane {
			borderCol = p.BorderStrong
		}
		ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).Gap(8).
			Background(p.BgInput).Border(1, borderCol).Radius(7).Children(func() {
			ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(p.TextMuted)
			prev := t.FilterText
			inp := ui.TextInput(c, &t.FilterText).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder(a.t("pane.filter_placeholder"))
			if t.FilterText != prev {
				a.markWindowInteracted()
				focusPane()
				a.applyFilterAndSort(t)
				a.syncPreview()
			}
			_ = inp
			kbd := ui.Box(c).Padding(2, 6).Radius(4).Background(p.BgKbd).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "⌘K").FontSize(11).TextColor(p.TextMuted)
			})
			if kbd.Clicked() {
				a.markWindowInteracted()
				focusPane()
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
		if len(t.Filtered) == 0 {
			emptyBox := ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("pane.empty")).FontSize(13).TextColor(p.TextMuted)
			})
			emptyBox.ContextMenu(func(m *ui.Menu) {
				a.buildDirContextMenu(m, t)
			})
			return
		}

		if a.viewMode == ViewGrid {
			a.viewGridEntries(c, t, focusPane)
			return
		}

		// List view: clickable sort headers + virtual list
		compactCols := a.dualPane
		ui.Row(c).FillWidth().Height(26).PaddingX(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			if a.sortHeaderBtn(c, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Clicked() {
				a.toggleSort(SortName)
			}
			if !compactCols {
				ui.Text(c, a.t("pane.col_tag")).FontSize(11.5).TextColor(p.TextMuted).Width(74)
			}
			if a.sortHeaderBtn(c, a.t("pane.col_size"), SortSize, ui.End).Width(64).Clicked() {
				a.toggleSort(SortSize)
			}
			if !compactCols {
				if a.sortHeaderBtn(c, a.t("pane.col_modified"), SortModified, ui.End).Width(78).Clicked() {
					a.toggleSort(SortModified)
				}
			}
		})

		ui.List(c, &t.ListState, len(t.Filtered), func(i int) {
			ent := t.Filtered[i]
			selected := t.isPathSelected(ent.Path, i)
			multiActive := len(t.SelectedSet) > 1
			row := ui.Row(c).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
				Drag(a.dragPayloadFor(t, ent, i))
			if selected {
				row.Background(p.BgActive)
			}
			if ent.IsDir {
				if _, over := ui.DragOver[DragPayload](row); over {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
				if payload, ok := ui.Drop[DragPayload](row); ok {
					a.handleDropToDir(payload, ent.HostID, ent.Path)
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
						ui.Icon(c, theme.IconImage).Size(15, 15).TextColor(p.TextSecondary)
					}
				} else {
					ic := entryIcon(ent)
					icCol := p.TextSecondary
					if selected {
						icCol = p.TextPrimary
					}
					ui.Icon(c, ic).Size(15, 15).TextColor(icCol)
				}
				ui.Text(c, ent.Name).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)

				if !compactCols {
					tagBox := ui.Box(c).Width(74).AlignItems(ui.Start)
					tagBox.Children(func() {
						if tag := entryTag(ent); tag != "" {
							ui.Box(c).Padding(1, 6).Radius(99).Border(1, p.BorderDefault).Children(func() {
								ui.Text(c, "#"+tag).FontSize(10.5).TextColor(p.TextSecondary)
							})
						}
					})
				}

				sizeTxt := "--"
				if !ent.IsDir {
					sizeTxt = formatSize(ent.Size)
				}
				ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(64).TextAlign(ui.End)
				if !compactCols {
					ui.Text(c, a.tr.RelTime(ent.ModTime)).FontSize(12).TextColor(p.TextMuted).Width(78).TextAlign(ui.End)
				}
			})
			row.ContextMenu(func(m *ui.Menu) {
				a.markWindowInteracted()
				focusPane()
				if !t.isPathSelected(ent.Path, i) {
					t.clearSelection()
					t.SelectedIdx = i
					t.AnchorIdx = i
					a.syncPreview()
				}
				a.buildEntryContextMenu(c, m, t, ent)
			})
			if row.DoubleClicked() {
				focusPane()
				t.clearSelection()
				t.SelectedIdx = i
				a.openEntry(t, ent)
			} else if row.Clicked() {
				focusPane()
				a.handleRowClick(t, i, row.ClickModifiers())
			}
		}).Grow(1).FillWidth()
	})
}

func (a *App) viewGridEntries(c *ui.Context, t *Tab, focusPane func()) {
	p := a.palette
	syncLoad := a.win == nil
	ui.GridView(c, &t.GridState, len(t.Filtered), 152, 138, func(i int) {
		ent := t.Filtered[i]
		selected := t.isPathSelected(ent.Path, i)
		isImg := ent.HostID == provider.LocalHostID && !ent.IsDir && IsRasterImageExt(ent.Ext)

		card := ui.Column(c).Fill().Padding(8, 8, 6, 8).Gap(7).AlignItems(ui.Center).
			Radius(9).Cursor(ui.CursorPointer).
			Drag(a.dragPayloadFor(t, ent, i))
		if selected {
			card.Background(p.BgActive).Border(1, p.BorderDefault)
		} else {
			card.Background(ui.Color{}).Border(1, ui.Color{})
		}
		if ent.IsDir {
			if _, over := ui.DragOver[DragPayload](card); over {
				card.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
			}
			if payload, ok := ui.Drop[DragPayload](card); ok {
				a.handleDropToDir(payload, ent.HostID, ent.Path)
			}
		}
		card.Children(func() {
			if isImg {
				thumbFrame := ui.Box(c).FillWidth().Height(86).Radius(7).
					Background(p.BgSidebar).Border(1, p.BorderSubtle).
					AlignItems(ui.Center).Justify(ui.Center).Clip()
				thumbFrame.Children(func() {
					if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 320, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Fill().Fit(ui.Cover).Radius(6)
					} else {
						ui.Icon(c, theme.IconImage).Size(24, 24).TextColor(p.TextMuted)
					}
				})
			} else {
				iconBox := ui.Box(c).FillWidth().Height(86).Radius(7).
					Background(p.BgSidebar).Border(1, p.BorderSubtle).
					AlignItems(ui.Center).Justify(ui.Center)
				iconBox.Children(func() {
					icCol := p.TextSecondary
					if selected {
						icCol = p.TextPrimary
					}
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
		card.ContextMenu(func(m *ui.Menu) {
			a.markWindowInteracted()
			focusPane()
			if !t.isPathSelected(ent.Path, i) {
				t.clearSelection()
				t.SelectedIdx = i
				t.AnchorIdx = i
				a.syncPreview()
			}
			a.buildEntryContextMenu(c, m, t, ent)
		})
		if card.DoubleClicked() {
			focusPane()
			t.clearSelection()
			t.SelectedIdx = i
			a.openEntry(t, ent)
		} else if card.Clicked() {
			focusPane()
			a.handleRowClick(t, i, card.ClickModifiers())
		}
	}).Grow(1).FillWidth().Gap(10).PaddingY(6)
}

func (a *App) sortHeaderBtn(c *ui.Context, label string, field SortField, align ui.Align) ui.Element {
	p := a.palette
	txt := label
	col := p.TextMuted
	if a.sortField == field {
		col = p.TextSecondary
		if a.sortDesc {
			txt = label + " ↓"
		} else {
			txt = label + " ↑"
		}
	}
	return ui.Box(c).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, txt).FontSize(11.5).TextColor(col).TextAlign(align).FillWidth()
	})
}

func (a *App) viewPreviewPane(c *ui.Context) {
	p := a.palette
	plan := a.previewPlan
	ent := plan.Entry

	ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
		// Top Preview Header (42px tall, aligned with workspace tab bar & window controls)
		pvPadRight := float32(14)
		if !a.isMacChrome() {
			pvPadRight = 8
		}
		ui.Row(c).FillWidth().Height(42).Padding(0, pvPadRight, 0, 14).AlignItems(ui.Center).Gap(8).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			title := a.t("preview.title")
			if ent.Name != "" {
				title = ent.Name
			}
			ui.Row(c).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).DragWindow().Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
			})
			if plan.PluginName != "" {
				ui.Box(c).Padding(2, 7).Radius(5).Border(1, p.BorderDefault).Children(func() {
					ui.Text(c, plan.PluginName).FontSize(11).TextColor(p.TextSecondary)
				})
			}
			if !a.isMacChrome() {
				a.viewWinLinuxControls(c)
			}
		})

		isRasterImg := ent.Path != "" && !ent.IsDir && ent.HostID == provider.LocalHostID && IsRasterImageExt(ent.Ext)

		// Secondary Action Strip
		if ent.Path != "" {
			ui.Row(c).FillWidth().Height(36).PaddingX(14).AlignItems(ui.Center).Gap(8).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				if plan.Editable {
					ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
						if a.segBtn(c, a.t("preview.tab_preview"), !a.editMode).Clicked() {
							a.setEditMode(false)
						}
						if a.segBtn(c, a.t("preview.tab_edit"), a.editMode).Clicked() {
							a.setEditMode(true)
						}
					})
				} else if isRasterImg {
					ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
						if a.segBtn(c, a.t("preview.tab_inspector"), !a.imageZoomWebView).Clicked() {
							a.markWindowInteracted()
							a.imageZoomWebView = false
						}
						if a.segBtn(c, a.t("preview.tab_zoom"), a.imageZoomWebView).Clicked() {
							a.markWindowInteracted()
							a.imageZoomWebView = true
						}
					})
				} else {
					meta := ent.MimeType
					if !ent.IsDir {
						meta = fmt.Sprintf("%s · %s", formatSize(ent.Size), ent.MimeType)
					}
					ui.Text(c, meta).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				}
				ui.Spacer(c)
				if a.iconBtn(c, theme.IconExternal, a.t("preview.open_default_app")).Clicked() && ent.HostID == provider.LocalHostID {
					a.markWindowInteracted()
					_ = mygo.Shell.OpenPath(ent.Path)
				}
				if a.iconBtn(c, theme.IconTerminal, a.t("preview.open_terminal")).Clicked() {
					a.openInTerminal(ent.Path, ent.IsDir)
				}
			})
		}

		// AI Classification & Summary strip (v0.2)
		if ent.Path != "" && !ent.IsDir {
			a.viewPreviewAIMetaStrip(c, ent)
		}

		// Preview Content Area:
		// - Raster images default to instant native GPU Image Preview + General/Permissions Inspector
		//   (and switch to WebView interactive Zoom/Pan/Rotate when "Zoom" is selected).
		// - Other rich formats mount the reused embedded ui.WebView.
		if isRasterImg && (!a.imageZoomWebView || a.wv == nil) {
			a.viewNativeImageInspector(c, ent)
		} else if (plan.Kind == preview.KindWebView || plan.Kind == preview.KindCLI) && a.wv != nil {
			ui.WebView(c, a.wv).Grow(1).FillWidth()
		} else {
			a.viewNativePreviewFallback(c, ent)
		}
	})
}

func (a *App) viewNativePreviewFallback(c *ui.Context, ent provider.Entry) {
	p := a.palette
	if a.nativeTextBody != "" {
		lines := strings.Split(a.nativeTextBody, "\n")
		if len(lines) > 40 {
			lines = lines[:40]
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 14).Gap(2).Children(func() {
				for idx, line := range lines {
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Text(c, fmt.Sprintf("%3d", idx+1)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).Width(28).TextAlign(ui.End)
						ui.Text(c, strings.ReplaceAll(line, "\t", "    ")).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine().Grow(1)
					})
				}
			})
		})
		return
	}

	ui.Column(c).Grow(1).FillWidth().Padding(24).Gap(12).AlignItems(ui.Start).Children(func() {
		if ent.Path == "" {
			ui.Text(c, a.t("preview.no_selection")).FontSize(13).TextColor(p.TextMuted)
			return
		}
		ui.Box(c).Padding(12).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
			ui.Icon(c, entryIcon(ent)).Size(28, 28).TextColor(p.TextSecondary)
		})
		ui.Text(c, ent.Name).FontSize(15).FontWeight(500).TextColor(p.TextPrimary)
		if ent.IsDir && a.dirSummary != "" {
			ui.Text(c, a.dirSummary).FontSize(12.5).TextColor(p.TextSecondary)
		}
		a.kvRow(c, a.t("inspector.path"), ent.Path)
		if !ent.IsDir {
			a.kvRow(c, a.t("inspector.size"), formatSize(ent.Size))
		}
		a.kvRow(c, a.t("inspector.type"), ent.MimeType)
		a.kvRow(c, a.t("inspector.modified"), ent.ModTime.Format("2006-01-02 15:04:05"))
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
	t := a.activePaneTab()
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
		ui.Text(c, a.tf("status.items", len(t.Filtered))).FontSize(11).TextColor(p.TextMuted)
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
		helpBtn := ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgKbd).Cursor(ui.CursorPointer).Tooltip(a.t("status.shortcuts_tip")).Children(func() {
			ui.Text(c, a.t("status.shortcuts_btn")).FontSize(10.5).TextColor(p.TextSecondary)
		})
		if helpBtn.Clicked() {
			a.shortcutsQuery = ""
			a.shortcutsOpen = true
		}
		ui.Text(c, a.t("status.quick_jump")).FontSize(11).TextColor(p.TextMuted)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	return ui.Box(c).Padding(5).Radius(6).Cursor(ui.CursorPointer).Tooltip(tip).Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(a.palette.TextSecondary)
	})
}

func (a *App) navArrowBtn(c *ui.Context, icon *ui.SVG, tip string, enabled bool) ui.Element {
	col := a.palette.TextSecondary
	if !enabled {
		col = a.palette.BorderStrong
	}
	b := ui.Box(c).Padding(3).Radius(5).Tooltip(tip)
	if enabled {
		b.Cursor(ui.CursorPointer)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
	})
}

func (a *App) segIconBtn(c *ui.Context, icon *ui.SVG, tip string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(4, 6).Radius(4).Cursor(ui.CursorPointer).Tooltip(tip)
	col := p.TextMuted
	if active {
		b.Background(p.BgActive)
		col = p.TextPrimary
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(col)
	})
}

func (a *App) pillToggle(c *ui.Context, label string, active bool) ui.Element {
	p := a.palette
	fg := p.TextMuted
	if active {
		fg = p.TextPrimary
	}
	b := ui.Box(c).Padding(3, 8).Radius(5).Border(1, p.BorderSubtle).Cursor(ui.CursorPointer)
	if active {
		b.Background(p.BgActive)
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(fg)
	})
}

func (a *App) segBtn(c *ui.Context, label string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(2, 9).Radius(5).Cursor(ui.CursorPointer)
	fg := p.TextMuted
	if active {
		b.Background(p.BgActive)
		fg = p.TextPrimary
	}
	return b.Children(func() {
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

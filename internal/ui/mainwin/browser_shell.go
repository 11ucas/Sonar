package mainwin

import (
	"fmt"
	"strings"

	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type sidebarTabRef struct {
	pane *DirPane
	idx  int
	tab  *Tab
}

func (a *App) sidebarTabRefs() []sidebarTabRef {
	a.ensureDirTree()
	var out []sidebarTabRef
	if a.dirRoot == nil {
		return out
	}
	a.dirRoot.walkPanes(func(dp *DirPane) {
		for i, t := range dp.Tabs {
			if t != nil {
				out = append(out, sidebarTabRef{pane: dp, idx: i, tab: t})
			}
		}
	})
	return out
}

// viewSidebar renders the browser-like vertical tab strip.
func (a *App) viewSidebar(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Background(p.BgSidebar).Children(func() {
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
		})

		ui.Row(c).FillWidth().Padding(4, 16, 5, 16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t("sidebar.tabs")).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})

		ui.Box(c).FillWidth().Padding(0, 8, 6, 8).Children(func() {
			newTab := ui.Row(c.Key("sidebar:new-tab")).FillWidth().Height(34).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(7).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("sidebar.new_tab"))
			if newTab.Hovered() {
				newTab.Background(p.BgHover)
			}
			newTab.Children(func() {
				ui.Icon(c, theme.IconPlus).Size(15, 15).TextColor(p.TextMuted)
				ui.Text(c, a.t("sidebar.new_tab")).FontSize(13).TextColor(p.TextSecondary).SingleLine().Grow(1)
				if hint := a.ShortcutDisplay("new_tab"); hint != "" {
					ui.Text(c, hint).FontSize(11).TextColor(p.TextMuted).SingleLine()
				}
			})
			if newTab.Clicked() {
				a.openNewTab()
			}
		})

		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(0, 8, 12, 8).Gap(2).Children(func() {
				for _, ref := range a.sidebarTabRefs() {
					a.viewSidebarTabRow(c, ref)
				}
				blank := ui.Box(c.Key("sidebar:tabs-blank")).FillWidth().Height(72)
				if blank.DoubleClicked() {
					a.openNewTab()
				}
			})
		})

		// Original bottom-pinned Settings entry (unchanged, no divider line).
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
				if a.settingsOpen {
					a.CloseSettingsModal()
				} else {
					a.OpenSettingsModal(SettingsTabGeneral)
				}
			}
		})
	})
}

func (a *App) viewSidebarTabRow(c *ui.Context, ref sidebarTabRef) {
	p := a.palette
	t := ref.tab
	active := t == a.curTab()
	row := ui.Row(c.Key(fmt.Sprintf("sidebar:tab:%d", t.ID))).
		FillWidth().Height(34).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(7).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.tabDisplayTitle(t)).
		Drag(DirTabDragPayload{PaneID: ref.pane.ID, TabID: t.ID})
	if drop, ok := ui.Drop[DirTabDragPayload](row); ok && drop.PaneID == ref.pane.ID && drop.TabID != t.ID {
		if srcIdx, _ := ref.pane.findTabByID(drop.TabID); srcIdx >= 0 {
			insert := ref.idx
			if srcIdx < ref.idx {
				insert = ref.idx + 1
			}
			a.reorderDirTab(ref.pane.ID, srcIdx, insert)
		}
	}
	if !t.Onboarding && t.CategoryID == "" && t.Dir != "" {
		if _, over := ui.DragOver[DragPayload](row); over {
			row.Background(p.BgHover)
		}
		if payload, ok := ui.Drop[DragPayload](row); ok {
			a.handleDropToDir(payload, t.HostID, t.Dir)
		}
	}

	targetBg := transparentOf(p.BgHover)
	targetFg := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetFg = p.TextPrimary
	} else if row.Hovered() {
		targetBg = p.BgHover
		targetFg = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	fg := row.AnimateColor("fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}

	var closeClicked bool
	row.Children(func() {
		if t.Onboarding {
			orb := ui.Box(c).Size(16, 16).Radius(5).Background(p.AccentInfoBg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
			orb.Children(func() {
				ui.Icon(c, theme.IconSparkles).Size(11, 11).TextColor(p.AccentInfo)
			})
		} else {
			ui.Box(c).Size(16, 16).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				col := p.IconFolderT
				if active {
					col = p.IconBlue
				}
				ui.Icon(c, a.dirTabIcon(t)).Size(15, 15).TextColor(col)
			})
		}
		title := ui.Text(c, a.tabDisplayTitle(t)).FontSize(13).TextColor(fg).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
		if active {
			title.FontWeight(500)
		}
		closeBtn := ui.Box(c.Key("close")).Size(18, 18).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("menu.close_tab"))
		if active || row.Hovered() {
			closeBtn.Children(func() {
				iconCol := p.TextMuted
				if closeBtn.Hovered() {
					closeBtn.Background(p.BgHover)
					iconCol = p.TextPrimary
				}
				ui.Icon(c, theme.IconClose).Size(10, 10).TextColor(iconCol)
			})
		}
		if closeBtn.Clicked() {
			closeClicked = true
			a.closeDirTab(ref.pane.ID, t.ID)
		}
	})
	if closeClicked {
		return
	}
	row.PopoverMenu(func(m *ui.Menu) {
		paneID, tabID := ref.pane.ID, t.ID
		if m.Item(a.t("menu.close_tab")).Chosen() {
			a.closeDirTab(paneID, tabID)
		}
		if m.Item(a.t("preview.menu_close_others")).Disabled(len(ref.pane.Tabs) <= 1).Chosen() {
			a.closeOtherDirTabs(paneID, tabID)
		}
		if m.Item(a.t("preview.menu_close_right")).Disabled(ref.idx >= len(ref.pane.Tabs)-1).Chosen() {
			a.closeDirTabsToRight(paneID, tabID)
		}
		if !t.Onboarding && t.CategoryID == "" && t.Dir != "" {
			m.Separator()
			if m.Item(a.t("menu.copy_path")).Chosen() {
				c.WriteClipboard(t.Dir)
				a.statusNote = a.t("note.copied_path")
			}
		}
	}, a.contextMenuOptions())
	if row.Clicked() {
		if a.settingsOpen {
			a.CloseSettingsModal()
		}
		a.focusPaneForTab(t)
		a.switchDirTab(ref.pane.ID, ref.idx)
	}
}

// viewContentPanel wraps the workspace and settings stage inside the rounded
// content panel, inset 5px from the outer window shell.
func (a *App) viewContentPanel(c *ui.Context) {
	p := a.palette
	ui.Box(c.Key("content-frame")).Fill().Background(p.BgSidebar).Padding(5, 5, 5, 5).Children(func() {
		shadow := ui.RGBA(0, 0, 0, 0.24)
		if !p.Dark {
			shadow = ui.RGBA(20, 21, 24, 0.08)
		}
		panel := ui.Box(c.Key("content-panel")).Fill().Background(p.BgCanvas).Radius(12).Clip().Border(1, p.BorderSubtle).Shadow(0, 10, 30, 0, shadow)
		panel.Children(func() {
			a.viewContentStage(c)
		})
	})
}

func (a *App) viewBrowserNavButton(c *ui.Context, key string, ico *ui.SVG, tip string, enabled bool, onClick func()) ui.Element {
	p := a.palette
	b := ui.Box(c.Key(key)).Size(28, 28).Shrink(0).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleButton).Label(tip)
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetFg := p.TextMuted
	if enabled {
		b.Cursor(ui.CursorPointer)
		targetFg = p.TextSecondary
		if b.Hovered() {
			targetBg = p.BgHover
			targetFg = p.TextPrimary
		}
	} else {
		b.Opacity(0.42)
	}
	bg := b.AnimateColor("nav-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("nav-fg", targetFg, hoverColorAnim)
	b.Background(bg).Children(func() {
		ui.Icon(c, ico).Size(15, 15).TextColor(fg)
	})
	if enabled && b.Clicked() {
		onClick()
	}
	return b
}

func (a *App) canNavigateUp(t *Tab) bool {
	if t == nil || t.Onboarding || t.CategoryID != "" || t.trashView() || a.isTrashDirListing(t) {
		return false
	}
	if t.workspaceView() {
		return false
	}
	parent := a.parentDirForTab(t)
	return parent != "" && parent != t.Dir
}

// viewBrowserTopBar renders the shared URL/navigation bar that spans both the
// content pane and its embedded preview pane.
func (a *App) viewBrowserTopBar(c *ui.Context, pane *DirPane, t *Tab, pos dirPanePos, leafCount int) {
	if t == nil {
		return
	}
	p := a.palette
	headerKey := fmt.Sprintf("pane-header:%d", pane.ID)
	header := ui.Box(c.Key(headerKey)).
		Absolute().Top(0).Left(0).Right(0).Height(dirPaneTabsHeaderHeight).
		Background(p.BgCanvas).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).
		PassThrough().ZIndex(2)
	header.Children(func() {
		wsPadLeft := dirPaneFeatureInset
		wsPadRight := dirPaneFeatureInset
		if pos.topLeft && a.isMacChrome() {
			wsPadLeft = dirPaneFeatureInset * a.sidebarOpenProgress
		}
		topBar := ui.Row(c.Key(fmt.Sprintf("pane-topbar:%d", pane.ID))).
			Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(dirPaneTabsTopPad, wsPadRight, dirPaneFeatureBottomPad, wsPadLeft).AlignItems(ui.Center).Gap(2)
		if pos.topEdge {
			topBar.DragWindow()
		}
		if _, over := ui.DragOver[DragPayload](topBar); over {
			topBar.Background(p.BgHover)
		}
		if payload, ok := ui.Drop[DragPayload](topBar); ok && payload.IsDir && len(payload.Paths) == 1 {
			a.openFolderPayloadAsTabInPane(payload, pane.ID)
		}
		topBar.Children(func() {
			if pos.topLeft {
				a.viewCollapsedSidebarControls(c, wsPadLeft)
			}
			canBack := len(t.BackStack) > 0
			canForward := len(t.ForwardStack) > 0
			canUp := a.canNavigateUp(t)
			a.viewBrowserNavButton(c, fmt.Sprintf("feature-back:%d", t.ID), theme.IconBack, a.t("pane.back"), canBack, func() {
				a.focusPaneForTab(t)
				a.goBack(t)
			})
			a.viewBrowserNavButton(c, fmt.Sprintf("feature-forward:%d", t.ID), theme.IconForward, a.t("pane.forward"), canForward, func() {
				a.focusPaneForTab(t)
				a.goForward(t)
			})
			a.viewBrowserNavButton(c, fmt.Sprintf("feature-up:%d", t.ID), theme.IconArrowUp, a.t("shortcuts.item.parent_dir"), canUp, func() {
				a.focusPaneForTab(t)
				parent := a.parentDirForTab(t)
				if parent != "" && parent != t.Dir {
					a.navigateTo(t, t.HostID, parent, t.Dir)
				}
			})
			reload := a.viewBrowserNavButton(c, fmt.Sprintf("feature-refresh:%d", t.ID), theme.IconRefresh, a.t("appmenu.refresh"), !t.Onboarding, func() {
				a.markWindowInteracted()
				if t.Onboarding {
					a.ensureOnboardingRecentLoaded()
					return
				}
				a.reloadAllOpenTabs()
				a.refreshLocationsAsync()
			})
			_ = reload

			if t.Onboarding {
				addr := ui.Row(c.Key(fmt.Sprintf("onboarding-address:%d", t.ID))).Grow(1).MinWidth(0).Height(topbarControlSize).PaddingX(8).AlignItems(ui.Center).Gap(6)
				addr.Children(func() {
					ui.Icon(c, theme.IconSparkles).Size(13, 13).TextColor(p.TextMuted)
					ui.Text(c, a.t("sidebar.new_tab")).FontSize(12.5).TextColor(p.TextMuted).SingleLine()
				})
				a.viewOnboardingTopBarActions(c, pane, t)
				if pos.topRight && !a.isMacChrome() {
					a.viewWinLinuxControls(c)
				}
				return
			}

			if t.PathEditing {
				field := ui.Row(c.Key(fmt.Sprintf("feature-path-field:%d", t.ID))).
					Grow(1).MinWidth(0).Height(topbarControlSize).PaddingX(8).Radius(6).
					Background(p.BgInput).Border(1, p.AccentInfo).Gap(6).AlignItems(ui.Center)
				if t.PathErr != "" {
					field.Border(1, p.AccentDanger)
				}
				field.Children(func() {
					inp := a.styledTextInput(c, &t.PathInput).
						Placeholder(a.t("pane.path_placeholder")).
						FontSize(13)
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
				})
				if t.PathErr != "" {
					a.glassTooltip(c, field, t.PathErr)
				}
			} else {
				addr := ui.Row(c.Key(fmt.Sprintf("browser-address:%d", t.ID))).Grow(1).MinWidth(0).Height(topbarControlSize).PaddingX(6).AlignItems(ui.Center)
				addr.Children(func() {
					a.viewFeatureBreadcrumbs(c, t)
				})
			}

			a.viewFeatureRightControls(c, pane, t)
			if pos.topRight && !a.isMacChrome() {
				a.viewWinLinuxControls(c)
			}
		})
	})
}

func (a *App) viewOnboardingTopBarActions(c *ui.Context, pane *DirPane, t *Tab) {
	p := a.palette
	ui.Row(c).Shrink(0).Height(topbarControlSize).AlignItems(ui.Center).Gap(2).Children(func() {
		searchBtn := ui.Box(c.Key("onboarding-top-search")).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("onboarding.search_placeholder"))
		a.glassTooltip(c, searchBtn, a.t("onboarding.search_placeholder"))
		if searchBtn.Hovered() {
			searchBtn.Background(p.BgHover)
		}
		searchBtn.Children(func() {
			col := p.TextSecondary
			if searchBtn.Hovered() {
				col = p.TextPrimary
			}
			ui.Icon(c, theme.IconSearch).Size(15, 15).TextColor(col)
		})
		if searchBtn.Clicked() {
			t.OnboardingFocusReq = true
		}
		more := ui.Box(c.Key("onboarding-top-more")).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("pane.more_actions"))
		a.glassTooltip(c, more, a.t("pane.more_actions"))
		if more.Hovered() {
			more.Background(p.BgHover)
		}
		more.Children(func() {
			col := p.TextSecondary
			if more.Hovered() {
				col = p.TextPrimary
			}
			ui.Icon(c, theme.IconMore).Size(15, 15).TextColor(col)
		})
		more.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("sidebar.new_tab")).Chosen() {
				a.openNewTab()
			}
			if m.Item(a.t("sidebar.quick_jump")).Chosen() {
				a.openQuickJump()
			}
			m.Separator()
			if m.Item(a.t("sidebar.settings")).Chosen() {
				a.OpenSettingsModal(SettingsTabGeneral)
			}
		}, a.contextMenuOptions())
	})
}

// compactMenuPath keeps a path readable without depending on window state.
func compactMenuPath(path, home string) string {
	if home != "" && strings.HasPrefix(path, home) {
		rest := strings.TrimPrefix(path, home)
		if rest == "" {
			return "~"
		}
		if strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "\\") {
			return "~" + rest
		}
	}
	return path
}

var _ = compactMenuPath

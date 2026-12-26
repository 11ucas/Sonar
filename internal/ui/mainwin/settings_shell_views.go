package mainwin

import (
	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	// The whole settings page (in-content menu + detail) is centered in the
	// content area. Two columns are used from 760px up to 1048px; below that
	// the menu folds into the detail header picker. The detail column never
	// exceeds 840px, so the widest layout is 208 + 840.
	settingsMenuColumnWidth          float32 = 208
	settingsContentMaxWidth          float32 = 840
	settingsContentHorizontalPadding float32 = 28
	settingsLayoutMinWidth           float32 = 760
	settingsLayoutMaxWidth           float32 = settingsMenuColumnWidth + settingsContentMaxWidth
	settingsOuterGutter              float32 = 24
)

type settingsNavItem struct {
	id       string
	labelKey string
	icon     *ui.SVG
	dot      bool
}

// settingsContentWidth returns the width available to the main content slot
// (everything to the right of the app sidebar) for this frame.
func (a *App) settingsContentWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	if w <= 0 {
		w = a.lastWindowWidth
	}
	contentW := w - a.sidebarRenderedSpan
	if contentW < 0 {
		return 0
	}
	return contentW
}

func (a *App) settingsTransfersDot() bool {
	if a.eng != nil && a.eng.Transfers != nil {
		s := a.eng.Transfers.Summary("")
		if s.ActiveCount > 0 || s.FailedCount > 0 {
			return true
		}
	}
	if a.eng != nil && a.eng.FileOps != nil {
		for _, jv := range a.eng.FileOps.Jobs() {
			if !jv.Status.IsTerminal() || jv.Status == fileops.JobFailed {
				return true
			}
		}
	}
	return false
}

func (a *App) settingsNavGroups() [][]settingsNavItem {
	transferDot := a.settingsTransfersDot()
	return [][]settingsNavItem{
		{
			{SettingsTabGeneral, "settings.cat_general", theme.IconSliders, false},
			{SettingsTabAppearance, "settings.cat_appearance", theme.IconPalette, false},
			{SettingsTabShortcuts, "settings.cat_shortcuts", theme.IconKeyboard, false},
			{SettingsTabDefaultApps, "settings.cat_default_apps", theme.IconApps, false},
		},
		{
			{SettingsTabDevices, "settings.cat_devices", theme.IconDevice, false},
			{SettingsTabTransfers, "settings.cat_transfers", theme.IconArrowUpDown, transferDot},
			{SettingsTabConnect, "settings.cat_connect", theme.IconConnect, false},
			{SettingsTabSync, "settings.cat_sync", syncFeatureIcon(), false},
			{SettingsTabMount, "settings.cat_mount", theme.IconHardDrive, false},
			{SettingsTabMCP, "settings.cat_mcp", theme.IconSparkles, a.mcpSettingsRunning()},
			{SettingsTabSemantic, "settings.cat_semantic", theme.IconSparkles, false},
		},
		{
			{SettingsTabTimeline, "settings.cat_timeline", theme.IconClock, false},
			{SettingsTabAppResources, "settings.cat_app_resources", theme.IconSparkles, false},
			{SettingsTabAbout, "settings.cat_about", theme.IconInfo, a.updateState().HasUpdate()},
		},
	}
}

func (a *App) settingsSectionTitleKey(tab string) string {
	if tab == SettingsTabSync && a.settingsSyncHistoryOpen {
		return "sync.history_title"
	}
	switch tab {
	case SettingsTabAppearance:
		return "settings.cat_appearance"
	case SettingsTabDevices:
		return "settings.cat_devices"
	case SettingsTabTransfers:
		return "settings.cat_transfers"
	case SettingsTabConnect:
		return "settings.cat_connect"
	case SettingsTabSync:
		return "settings.cat_sync"
	case SettingsTabTimeline:
		return "settings.cat_timeline"
	case SettingsTabShortcuts:
		return "settings.cat_shortcuts"
	case SettingsTabDefaultApps:
		return "settings.cat_default_apps"
	case SettingsTabAppResources:
		return "settings.cat_app_resources"
	case SettingsTabMCP:
		return "settings.cat_mcp"
	case SettingsTabSemantic:
		return "settings.cat_semantic"
	case SettingsTabMount:
		return "settings.cat_mount"
	case SettingsTabAbout:
		return "settings.cat_about"
	default:
		return "settings.cat_general"
	}
}

// viewSettingsTopbar keeps native window chrome inside the settings content
// pane. macOS traffic lights live in the fixed app sidebar; when that sidebar
// is collapsed they slide into the content top bar just like the workspace.
func (a *App) viewSettingsTopbar(c *ui.Context) {
	leftPad := dirPaneFeatureInset
	if a.isMacChrome() {
		leftPad = dirPaneFeatureInset * a.sidebarOpenProgress
	}
	topbar := ui.Row(c.Key("settings-topbar")).FillWidth().Height(dirPaneTabsHeaderHeight).
		Padding(dirPaneTabsTopPad, dirPaneFeatureInset, dirPaneFeatureBottomPad, leftPad).
		AlignItems(ui.Center).Gap(8).DragWindow()
	topbar.Children(func() {
		if a.isMacChrome() {
			a.viewCollapsedSidebarControls(c, leftPad)
		}
		ui.Box(c).Grow(1).FillHeight().DragWindow()
		if !a.isMacChrome() {
			a.viewWinLinuxControls(c)
		}
	})
}

func (a *App) viewSettingsModal(c *ui.Context) {
	p := a.palette
	tab := normalizeSettingsTab(a.settingsTab)
	innerW := a.settingsContentWidth(c) - 2*settingsOuterGutter
	if innerW < 0 {
		innerW = 0
	}
	compact := innerW < settingsLayoutMinWidth
	a.settingsCompactLayout = compact
	if !compact {
		a.settingsCompactMenuOpen = false
	}

	root := ui.Column(c.Key("settings-page-root")).Fill().Background(p.SettingsPage)
	if a.timelineSelected != nil {
		a.cacheTimelineDrawer()
	}
	drawerTarget := float32(0)
	drawerAnim := timelineDrawerExitAnim
	if tab == SettingsTabTimeline && a.timelineSelected != nil {
		drawerTarget = 1
		drawerAnim = timelineDrawerEnterAnim
	}
	drawerProg := root.AnimateTo("timeline-drawer", drawerTarget, drawerAnim)
	if drawerTarget == 0 && drawerProg <= 0.001 {
		drawerProg = root.Jump("timeline-drawer", 0)
	}
	if drawerProg < 0 {
		drawerProg = 0
	} else if drawerProg > 1 {
		drawerProg = 1
	}
	drawerSettled := root.Settled("timeline-drawer")
	drawerVisible := a.timelineDrawer != nil && (drawerTarget == 1 || !drawerSettled || drawerProg > 0.001)
	if !drawerVisible {
		a.timelineDrawer = nil
		drawerProg = 0
	}
	a.timelineDrawerProgress = drawerProg

	root.Children(func() {
		a.viewSettingsTopbar(c)
		ui.Row(c.Key("settings-layout-host")).Grow(1).FillWidth().MinHeight(0).Justify(ui.Center).
			Padding(0, settingsOuterGutter, 0, settingsOuterGutter).Children(func() {
			ui.Row(c.Key("settings-layout")).Grow(1).MinWidth(0).MaxWidth(settingsLayoutMaxWidth).FillHeight().Children(func() {
				if !compact {
					a.viewSettingsMenu(c, tab)
				}
				a.viewSettingsDetail(c, tab, compact)
			})
		})
		if drawerVisible {
			a.viewTimelineDrawerOverlay(c, drawerProg, drawerTarget == 1)
		}
	})
}

// viewSettingsMenu is the in-content category navigation column. It shares
// the settings page surface so it reads as part of the content pane rather
// than as a second global sidebar.
func (a *App) viewSettingsMenu(c *ui.Context, tab string) {
	p := a.palette
	ui.Column(c.Key("settings-menu")).Width(settingsMenuColumnWidth).FillHeight().Shrink(0).
		Background(p.SettingsPage).Children(func() {
		ui.Box(c.Key("settings-menu-back-host")).FillWidth().Padding(2, 12, 8, 12).Children(func() {
			back := ui.Row(c.Key("settings-back")).FillWidth().Height(32).PaddingX(10).Gap(8).
				Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("settings.back"))
			a.glassTooltip(c, back, a.t("settings.back"))
			targetBg := transparentOf(p.SettingsCardHover)
			targetFg := p.TextSecondary
			if back.Hovered() {
				targetBg = p.SettingsCardHover
				targetFg = p.TextPrimary
			}
			bg := back.AnimateColor("bg", targetBg, hoverColorAnim)
			fg := back.AnimateColor("fg", targetFg, hoverColorAnim)
			if bg.A > 0 {
				back.Background(bg)
			}
			back.Children(func() {
				ui.Icon(c, theme.IconChevronLeft).Size(15, 15).TextColor(fg)
				ui.Text(c, a.t("settings.back")).FontSize(12.5).FontWeight(500).TextColor(fg).SingleLine()
			})
			if back.Clicked() {
				a.CloseSettingsModal()
			}
		})

		ui.Scroll(c.Key("settings-menu-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c.Key("settings-menu-list")).FillWidth().Padding(0, 12, 16, 12).Gap(2).Children(func() {
				for gi, group := range a.settingsNavGroups() {
					if gi > 0 {
						ui.Box(c).FillWidth().Height(10)
					}
					for _, cat := range group {
						a.viewSettingsMenuItem(c, tab, cat)
					}
				}
			})
		})
	})
}

func (a *App) viewSettingsMenuItem(c *ui.Context, tab string, item settingsNavItem) {
	p := a.palette
	active := tab == item.id
	row := ui.Row(c.Key("settings-nav:" + item.id)).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).
		Radius(7).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.SettingsCardHover)
	targetFg := p.TextSecondary
	targetIcon := p.TextMuted
	weight := 400
	if active {
		targetFg = p.TextPrimary
		targetIcon = p.TextPrimary
		weight = 500
	} else if row.Hovered() {
		targetBg = p.SettingsCardHover
		targetFg = p.TextPrimary
		targetIcon = p.TextSecondary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	fg := row.AnimateColor("fg", targetFg, hoverColorAnim)
	iconCol := row.AnimateColor("icon", targetIcon, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	row.Children(func() {
		if active {
			ui.Box(c.Key("indicator")).
				Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Radius(7).Background(p.BgActive).
				ZIndex(-1).PassThrough().
				Transition(settingsNavIndicatorTransition)
		}
		ui.Icon(c, item.icon).Size(15, 15).TextColor(iconCol)
		ui.Text(c, a.t(item.labelKey)).FontSize(13).FontWeight(weight).TextColor(fg).SingleLine().Grow(1)
		if item.dot {
			ui.Box(c).Size(6, 6).Radius(99).Background(p.TechBlue)
		}
	})
	if row.Clicked() {
		a.selectSettingsTab(item.id)
	}
}

func (a *App) viewSettingsCompactCategorySelect(c *ui.Context, tab string) ui.Element {
	groups := make([]lg.SelectGroup, 0, 3)
	for _, group := range a.settingsNavGroups() {
		opts := make([]lg.SelectOption, 0, len(group))
		for _, item := range group {
			opts = append(opts, lg.SelectOption{Value: item.id, Label: a.t(item.labelKey), Icon: item.icon})
		}
		groups = append(groups, lg.SelectGroup{Options: opts})
	}
	scope := a.glassScope(c)
	val := tab
	sel := lg.Select(c.Key("settings-compact-category"), &val, groups, lg.SelectOptions{
		Scope: &scope,
		Label: a.t("settings.compact_menu_label"),
		Width: 196,
		OnOpenChange: func(open bool) {
			a.settingsCompactMenuOpen = open
		},
	})
	if val != tab {
		a.selectSettingsTab(val)
	}
	return sel
}

func (a *App) viewSettingsDetail(c *ui.Context, tab string, compact bool) {
	p := a.palette
	ui.Column(c.Key("settings-detail")).Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Row(c.Key("settings-detail-header-host")).FillWidth().Shrink(0).Justify(ui.Center).Children(func() {
			ui.Column(c.Key("settings-detail-header")).Grow(1).MinWidth(0).MaxWidth(settingsContentMaxWidth).
				Padding(6, 28, 10, 28).Gap(3).Children(func() {
				if compact {
					ui.Row(c.Key("settings-compact-bar")).FillWidth().AlignItems(ui.Center).Gap(8).Padding(0, 0, 8, 0).Children(func() {
						back := a.glassButton(c, "settings-back-compact", a.t("settings.back"), glassControlNeutral, theme.IconChevronLeft, true)
						if back.Clicked() {
							a.CloseSettingsModal()
						}
						ui.Spacer(c)
						a.viewSettingsCompactCategorySelect(c, tab)
					})
				}
				// Show the current category as the page title. A persistent
				// "Settings" heading with generic subtitle above every category
				// duplicated the in-content menu and left too little room.
				ui.Row(c.Key("settings-page-heading")).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					if tab == SettingsTabSync && a.settingsSyncHistoryOpen {
						back := ui.Box(c.Key("sync-history-back")).Size(26, 26).Radius(7).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
							Role(ui.RoleButton).Label(a.t("sync.history_back"))
						a.glassTooltip(c, back, a.t("sync.history_back"))
						if back.Hovered() {
							back.Background(p.SettingsCardHover)
						}
						back.Children(func() {
							ui.Icon(c, theme.IconChevronLeft).Size(15, 15).TextColor(p.TextSecondary)
						})
						if back.Clicked() {
							a.resetSyncHistory()
						}
					}
					ui.Text(c, a.t(a.settingsSectionTitleKey(tab))).FontSize(20).FontWeight(600).TextColor(p.TextPrimary).SingleLine().Grow(1)
				})
			})
		})

		// Category page body: centered at the same max width as the header and
		// in-content menu contract, including the Connect onboarding hero.
		bodyHost := ui.Row(c.Key("settings-body-host")).Grow(1).MinHeight(0).FillWidth().Justify(ui.Center)
		bodyHost.Children(func() {
			pageWrap := ui.Box(c.Key("settings-page:" + tab)).Grow(1).MinWidth(0).FillHeight().
				MaxWidth(settingsContentMaxWidth).Transition(settingsTabTransition)
			pageWrap.Children(func() {
				switch tab {
				case SettingsTabAppearance:
					a.viewSettingsAppearance(c)
				case SettingsTabDevices:
					a.viewSettingsDevices(c)
				case SettingsTabTransfers:
					a.viewSettingsTransfers(c)
				case SettingsTabConnect:
					a.viewSettingsConnect(c)
				case SettingsTabSync:
					if a.settingsSyncHistoryOpen {
						a.viewSyncHistory(c)
					} else {
						a.viewSettingsSync(c)
					}
				case SettingsTabTimeline:
					a.viewSettingsTimeline(c)
				case SettingsTabShortcuts:
					a.viewSettingsShortcuts(c)
				case SettingsTabDefaultApps:
					a.viewSettingsDefaultApps(c)
				case SettingsTabAppResources:
					a.viewSettingsAppResources(c)
				case SettingsTabMCP:
					a.viewSettingsMCP(c)
				case SettingsTabSemantic:
					a.viewSettingsSemantic(c)
				case SettingsTabMount:
					a.viewSettingsMount(c)
				case SettingsTabAbout:
					a.viewSettingsAbout(c)
				default:
					a.viewSettingsGeneral(c)
				}
			})
		})
	})
}

package mainwin

import (
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	settingsNavColumnWidth  float32 = 224
	settingsContentMaxWidth float32 = 760
)

func (a *App) viewSettingsModal(c *ui.Context) {
	p := a.palette
	tab := normalizeSettingsTab(a.settingsTab)

	ui.Row(c).Fill().Background(p.BgElevated).Children(func() {
		// Left category navigation column aligned with main sidebar width & window chrome
		ui.Column(c).Width(settingsNavColumnWidth).FillHeight().Shrink(0).Background(p.BgSidebar).
			BorderWidth(0, 1, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			// Top window chrome band matching the main sidebar height so macOS traffic lights stay anchored.
			// The circular '<' back button sits right-aligned inside the sidebar edge.
			ui.Row(c).FillWidth().Height(dirPaneTabsHeaderHeight).
				Padding(dirPaneTabsTopPad, 12, dirPaneFeatureBottomPad, 0).
				AlignItems(ui.Center).Gap(4).DragWindow().Children(func() {
				if a.isMacChrome() {
					a.viewMacTrafficLights(c)
				}
				ui.Box(c).Grow(1).FillHeight().DragWindow()

				backBtn := ui.Box(c.Key("settings-back")).Size(topbarControlSize, topbarControlSize).Radius(99).
					AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer).
					Role(ui.RoleButton).Label(a.t("settings.back"))
				a.glassTooltip(c, backBtn, a.t("settings.back"))
				backState := topbarControlDefault
				if backBtn.Hovered() {
					backState = topbarControlHover
				}
				backStyle := topbarControlStyleFor(p, c.Preferences(), backState)
				backBtn = a.styleTopbarGlassSurface(c, backBtn, backStyle.surface, topbarControlGlassMaterialFor(p, backState, true), true)
				backFg := backBtn.AnimateColor("fg", backStyle.foreground, hoverColorAnim)
				backBtn.Children(func() {
					ui.Icon(c, theme.IconChevronLeft).Size(15, 15).TextColor(backFg)
				})
				if backBtn.Clicked() {
					a.CloseSettingsModal()
				}
			})

			ui.Column(c).Grow(1).FillWidth().Padding(4, 12, 16, 12).Gap(3).Children(func() {
				ui.Box(c).FillWidth().Padding(2, 10, 8, 10).Children(func() {
					ui.Text(c, a.t("settings.nav_title")).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted)
				})

				transferDot := false
				if a.eng != nil && a.eng.Transfers != nil {
					s := a.eng.Transfers.Summary("")
					transferDot = s.ActiveCount > 0 || s.FailedCount > 0
				}
				if !transferDot && a.eng != nil && a.eng.FileOps != nil {
					for _, jv := range a.eng.FileOps.Jobs() {
						if !jv.Status.IsTerminal() || jv.Status == fileops.JobFailed {
							transferDot = true
							break
						}
					}
				}
				cats := []struct {
					id    string
					label string
					icon  *ui.SVG
					dot   bool
				}{
					{SettingsTabGeneral, a.t("settings.cat_general"), theme.IconSliders, false},
					{SettingsTabAppearance, a.t("settings.cat_appearance"), theme.IconPalette, false},
					{SettingsTabDevices, a.t("settings.cat_devices"), theme.IconDevice, false},
					{SettingsTabTransfers, a.t("settings.cat_transfers"), theme.IconArrowUpDown, transferDot},
					{SettingsTabConnect, a.t("settings.cat_connect"), theme.IconConnect, false},
					{SettingsTabSync, a.t("settings.cat_sync"), syncFeatureIcon(), false},
					{SettingsTabTimeline, a.t("settings.cat_timeline"), theme.IconClock, false},
					{SettingsTabShortcuts, a.t("settings.cat_shortcuts"), theme.IconKeyboard, false},
					{SettingsTabDefaultApps, a.t("settings.cat_default_apps"), theme.IconApps, false},
					{SettingsTabAppResources, a.t("settings.cat_app_resources"), theme.IconSparkles, false},
					{SettingsTabMCP, a.t("settings.cat_mcp"), theme.IconSparkles, a.mcpSettingsRunning()},
					{SettingsTabSemantic, a.t("settings.cat_semantic"), theme.IconSparkles, false},
					{SettingsTabAbout, a.t("settings.cat_about"), theme.IconInfo, a.updateState().HasUpdate()},
				}
				for _, cat := range cats {
					item := cat
					active := tab == item.id
					row := ui.Row(c.Key("settings-nav:" + item.id)).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).
						Radius(7).Cursor(ui.CursorPointer)
					targetBg := transparentOf(p.BgHover)
					targetFg := p.TextSecondary
					targetIcon := p.TextMuted
					weight := 400
					if active {
						targetFg = p.TextPrimary
						targetIcon = p.TextPrimary
						weight = 500
					} else if row.Hovered() {
						targetBg = p.BgHover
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
						ui.Text(c, item.label).FontSize(13).FontWeight(weight).TextColor(fg).SingleLine().Grow(1)
						if item.dot {
							ui.Box(c).Size(6, 6).Radius(99).Background(p.TechBlue)
						}
					})
					if row.Clicked() {
						if a.settingsTab == SettingsTabShortcuts && item.id != SettingsTabShortcuts {
							a.stopShortcutCapture()
							a.shortcutErr = nil
							a.shortcutErrAction = ""
							a.shortcutErrSlot = -1
							a.shortcutPageErr = nil
						}
						a.settingsTab = item.id
						a.settingsLangOpen = false
						a.settingsDefaultAppOpen = [9]bool{}
						a.syncSelectOpen = map[string]*bool{}
						a.timelineSelectOpen = map[string]*bool{}
						if item.id == SettingsTabDevices {
							a.refreshSettingsDevices()
						}
						if item.id == SettingsTabConnect {
							a.connectTab = connectTabLink
							a.refreshSettingsConnect()
						}
						if item.id == SettingsTabTransfers {
							a.initTransferSettingsInput()
						}
						if item.id == SettingsTabSync {
							a.resetSyncHistory()
						}
						if item.id == SettingsTabTimeline {
							a.enterOperationTimeline()
						}
						if item.id == SettingsTabDefaultApps {
							a.refreshDefaultFolderStatus()
						}
						if item.id == SettingsTabAbout {
							a.refreshAboutAlphas()
						}
						if item.id == SettingsTabMCP {
							a.settingsMCPSubTab = mcpSettingsTabGateway
							a.settingsMCPAuditLoaded = false
							a.refreshSettingsMCP()
						}
						if item.id == SettingsTabSemantic {
							a.initSemanticSettingsInput()
						}
					}
				}
			})
		})

		// Right settings detail pane
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(p.BgElevated).Children(func() {
			// Top window chrome bar: DragWindow spacer, Win/Linux controls on right
			ui.Row(c.Key("settings-topbar")).FillWidth().Height(dirPaneTabsHeaderHeight).
				Padding(dirPaneTabsTopPad, dirPaneFeatureInset, dirPaneFeatureBottomPad, dirPaneFeatureInset).
				AlignItems(ui.Center).Gap(8).DragWindow().Children(func() {
				ui.Box(c).Grow(1).FillHeight().DragWindow()

				if !a.isMacChrome() {
					a.viewWinLinuxControls(c)
				}
			})

			// Category title row (centered to settingsContentMaxWidth so it aligns with body cards)
			var titleKey string
			switch tab {
			case SettingsTabAppearance:
				titleKey = "settings.cat_appearance"
			case SettingsTabDevices:
				titleKey = "settings.cat_devices"
			case SettingsTabTransfers:
				titleKey = "settings.cat_transfers"
			case SettingsTabConnect:
				titleKey = "settings.cat_connect"
			case SettingsTabSync:
				titleKey = "settings.cat_sync"
				if a.settingsSyncHistoryOpen {
					titleKey = "sync.history_title"
				}
			case SettingsTabTimeline:
				titleKey = "settings.cat_timeline"
			case SettingsTabShortcuts:
				titleKey = "settings.cat_shortcuts"
			case SettingsTabDefaultApps:
				titleKey = "settings.cat_default_apps"
			case SettingsTabAppResources:
				titleKey = "settings.cat_app_resources"
			case SettingsTabMCP:
				titleKey = "settings.cat_mcp"
			case SettingsTabSemantic:
				titleKey = "settings.cat_semantic"
			case SettingsTabAbout:
				titleKey = "settings.cat_about"
			default:
				titleKey = "settings.cat_general"
			}

			if tab != SettingsTabMCP {
				ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).MaxWidth(settingsContentMaxWidth).
						Padding(4, 28, 12, 28).AlignItems(ui.Center).Gap(12).Children(func() {
						if tab == SettingsTabSync && a.settingsSyncHistoryOpen {
							back := ui.Box(c.Key("sync-history-back")).Size(28, 28).Radius(7).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
								Role(ui.RoleButton).Label(a.t("sync.history_back"))
							a.glassTooltip(c, back, a.t("sync.history_back"))
							if back.Hovered() {
								back.Background(p.BgHover)
							}
							back.Children(func() {
								ui.Icon(c, theme.IconChevronLeft).Size(15, 15).TextColor(p.TextSecondary)
							})
							if back.Clicked() {
								a.resetSyncHistory()
							}
						}
						ui.Text(c, a.t(titleKey)).FontSize(18).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
					})
				})
			}

			// Category page body: centered max-width column (full-bleed for Connect onboarding hero)
			fullBleed := tab == SettingsTabConnect && !a.connectStatus.Enabled
			bodyHost := ui.Row(c).Grow(1).MinHeight(0).FillWidth()
			if !fullBleed {
				bodyHost.Justify(ui.Center)
			}
			bodyHost.Children(func() {
				pageWrap := ui.Box(c.Key("settings-page:" + tab)).Grow(1).MinWidth(0).FillHeight().Transition(settingsTabTransition)
				if !fullBleed {
					pageWrap.MaxWidth(settingsContentMaxWidth)
				}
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
					case SettingsTabAbout:
						a.viewSettingsAbout(c)
					default:
						a.viewSettingsGeneral(c)
					}
				})
			})
		})
	})
}

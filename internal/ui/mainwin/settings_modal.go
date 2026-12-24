package mainwin

import (
	"fmt"
	"math"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo/ui"
)

const (
	SettingsTabGeneral      = "general"
	SettingsTabAppearance   = "appearance"
	SettingsTabDevices      = "devices"
	SettingsTabConnect      = "connect"
	SettingsTabSync         = "sync"
	SettingsTabShortcuts    = "shortcuts"
	SettingsTabDefaultApps  = "default_apps"
	SettingsTabAppResources = "app_resources"
	SettingsTabMCP          = "mcp"
	SettingsTabAbout        = "about"
)

func normalizeSettingsTab(tab string) string {
	switch tab {
	case SettingsTabAppearance, SettingsTabDevices, SettingsTabTransfers, SettingsTabConnect, SettingsTabSync, SettingsTabShortcuts, SettingsTabDefaultApps, SettingsTabAppResources, SettingsTabMCP, SettingsTabAbout, SettingsTabGeneral:
		return tab
	default:
		return SettingsTabGeneral
	}
}

func (a *App) updateState() updater.State {
	if a.eng != nil && a.eng.Updater != nil {
		return a.eng.Updater.State()
	}
	return updater.State{
		Status:         updater.StatusIdle,
		CurrentVersion: version.Version,
	}
}

// OpenSettingsModal opens the unified two-pane Settings modal on the requested category tab.
func (a *App) OpenSettingsModal(tab string) {
	a.deviceMenuOpen = false
	a.settingsTab = normalizeSettingsTab(tab)
	a.settingsLangOpen = false
	a.icloudSettingsErr = ""
	a.settingsOpen = true
	a.resetSyncHistory()
	a.syncRulePicker = ""
	a.syncDeviceSelectOpen = false
	if a.settingsTab == SettingsTabDevices {
		a.refreshSettingsDevices()
	}
	if a.settingsTab == SettingsTabTransfers {
		if t := a.curTab(); t != nil && t.HostID != provider.LocalHostID {
			a.transferScopeAll = false
		} else {
			a.transferScopeAll = true
		}
	}
	if a.settingsTab == SettingsTabConnect {
		a.connectTab = connectTabLink
		a.refreshSettingsConnect()
	}
	if a.settingsTab == SettingsTabDefaultApps {
		a.refreshDefaultFolderStatus()
	}
	if a.settingsTab == SettingsTabAppResources {
		a.settingsAppResourceTab = ""
	}
	if a.settingsTab == SettingsTabMCP {
		a.refreshSettingsMCP()
	}
	if a.settingsTab == SettingsTabAbout {
		a.refreshAboutAlphas()
	}
	if a.macPermission != nil && a.win != nil {
		go a.evaluateMacOSPermissionForWindow(a.win)
	}
}

// CloseSettingsModal closes the Settings modal.
func (a *App) CloseSettingsModal() {
	a.settingsOpen = false
	a.onSettingsModalClosed()
}

func (a *App) onSettingsModalClosed() {
	a.stopShortcutCapture()
	a.shortcutErr = nil
	a.shortcutErrAction = ""
	a.shortcutErrSlot = -1
	a.shortcutPageErr = nil
	a.settingsLangOpen = false
	a.closeAppPickerModal()
	a.resetSyncHistory()
	a.closeSyncFolderPicker()
	a.closeSyncEditModal()
}

func (a *App) LocalPathIndexEnabled() bool {
	if a.eng == nil || a.eng.Config == nil {
		return true
	}
	return config.NormalizeSearchIndexMode(a.eng.Config.SearchIndexMode) != config.SearchIndexOff
}

func (a *App) SetLocalPathIndexEnabled(enabled bool) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.LocalPathIndexEnabled() == enabled {
		return
	}
	a.eng.SetLocalSearchIndexEnabled(enabled)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func formattedVersionShort() string {
	v := strings.TrimSpace(version.Version)
	if v == "" {
		v = "dev"
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		v = "v" + v
	}
	commit := strings.TrimSpace(version.Commit)
	if commit != "" && commit != "none" && commit != "unknown" {
		if len(commit) > 7 {
			commit = commit[:7]
		}
		return fmt.Sprintf("%s (%s)", v, commit)
	}
	return v
}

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
					{SettingsTabShortcuts, a.t("settings.cat_shortcuts"), theme.IconKeyboard, false},
					{SettingsTabDefaultApps, a.t("settings.cat_default_apps"), theme.IconApps, false},
					{SettingsTabAppResources, a.t("settings.cat_app_resources"), theme.IconSparkles, false},
					{SettingsTabMCP, a.t("settings.cat_mcp"), theme.IconSparkles, a.mcpSettingsRunning()},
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
						if item.id == SettingsTabDevices {
							a.refreshSettingsDevices()
						}
						if item.id == SettingsTabConnect {
							a.connectTab = connectTabLink
							a.refreshSettingsConnect()
						}
						if item.id == SettingsTabSync {
							a.resetSyncHistory()
						}
						if item.id == SettingsTabDefaultApps {
							a.refreshDefaultFolderStatus()
						}
						if item.id == SettingsTabMCP {
							a.refreshSettingsMCP()
						}
						if item.id == SettingsTabAbout {
							a.refreshAboutAlphas()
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
			case SettingsTabShortcuts:
				titleKey = "settings.cat_shortcuts"
			case SettingsTabDefaultApps:
				titleKey = "settings.cat_default_apps"
			case SettingsTabAppResources:
				titleKey = "settings.cat_app_resources"
			case SettingsTabMCP:
				titleKey = "settings.cat_mcp"
			case SettingsTabAbout:
				titleKey = "settings.cat_about"
			default:
				titleKey = "settings.cat_general"
			}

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
					case SettingsTabShortcuts:
						a.viewSettingsShortcuts(c)
					case SettingsTabDefaultApps:
						a.viewSettingsDefaultApps(c)
					case SettingsTabAppResources:
						a.viewSettingsAppResources(c)
					case SettingsTabMCP:
						a.viewSettingsMCP(c)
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

func (a *App) viewSettingsGeneral(c *ui.Context) {
	p := a.palette

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Grouped card: Language + Device Switch
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				// Language Select row
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.language")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.language_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})

					a.viewLanguageSelect(c)
				})

				// Divider
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Device Switch row
				switchMode := a.DeviceSwitchMode()
				hintKey := "settings.device_switch_hint_auto"
				switch switchMode {
				case config.DeviceSwitchCurrentWindow:
					hintKey = "settings.device_switch_hint_cur"
				case config.DeviceSwitchNewWindow:
					hintKey = "settings.device_switch_hint_new"
				}
				ui.Column(c).FillWidth().Padding(13, 16).Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Text(c, a.t("settings.device_switch")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).Grow(1)
						modeIdx := 0
						modes := []string{config.DeviceSwitchAuto, config.DeviceSwitchCurrentWindow, config.DeviceSwitchNewWindow}
						switch switchMode {
						case config.DeviceSwitchCurrentWindow:
							modeIdx = 1
						case config.DeviceSwitchNewWindow:
							modeIdx = 2
						}
						if a.glassSegmented(c, "device-switch", &modeIdx, []string{
							a.t("settings.device_switch_auto"),
							a.t("settings.device_switch_current"),
							a.t("settings.device_switch_new"),
						}, a.t("settings.device_switch")) {
							a.SetDeviceSwitchMode(modes[modeIdx])
						}
					})
					ui.Text(c, a.t(hintKey)).FontSize(11.5).TextColor(p.TextMuted)
				})

				// Divider
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Git Repository Tree View toggle row
				gitAuto := a.GitAutoTree()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.git_auto_tree")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.git_auto_tree_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:git-auto-tree", a.t("settings.git_auto_tree"), gitAuto); changed {
						a.SetGitAutoTree(next)
					}
				})

				imageGrid := a.ImageAutoGrid()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.image_auto_grid")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.image_auto_grid_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:image-auto-grid", a.t("settings.image_auto_grid"), imageGrid); changed {
						a.SetImageAutoGrid(next)
					}
				})

				autoFolderSize := a.AutoFolderSize()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.auto_folder_size")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.auto_folder_size_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:auto-folder-size", a.t("settings.auto_folder_size"), autoFolderSize); changed {
						a.setAutoFolderSizeFromSettings(next)
					}
				})

				showHiddenDefault := a.ShowHiddenDefault()
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.show_hidden_default")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.show_hidden_default_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:show-hidden-default", a.t("settings.show_hidden_default"), showHiddenDefault); changed {
						a.SetShowHiddenDefault(next)
					}
				})

				if a.eng != nil && a.eng.LocalSearchIndexSupported() {
					pathIndexEnabled := a.LocalPathIndexEnabled()
					ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.linux_path_index")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.linux_path_index_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if next, changed := a.viewSwitch(c, "switch:linux-path-index", a.t("settings.linux_path_index"), pathIndexEnabled); changed {
							a.SetLocalPathIndexEnabled(next)
						}
					})
				}

				if a.effectivePlatform() == "darwin" {
					spaceNotch := a.SpaceNotchEnabled()
					ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.space_notch")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.space_notch_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if next, changed := a.viewSwitch(c, "switch:space-notch", a.t("settings.space_notch"), spaceNotch); changed {
							a.SetSpaceNotchEnabled(next)
						}
					})
				}
			})

			a.viewICloudSettings(c)
			a.viewMacOSPermissionSettings(c)
		})
	})
}

func (a *App) viewLanguageSelect(c *ui.Context) {
	curLang := a.Language()
	langVal := curLang

	labelFor := func(code string) string {
		if code == i18n.LangZH {
			return a.t("settings.lang_zh")
		}
		return a.t("settings.lang_en")
	}

	scope := a.glassScope(c)
	lg.Select(c.Key("settings-language"), &langVal, []lg.SelectGroup{{
		Options: []lg.SelectOption{
			{Value: i18n.LangZH, Label: labelFor(i18n.LangZH)},
			{Value: i18n.LangEN, Label: labelFor(i18n.LangEN)},
		},
	}}, lg.SelectOptions{
		Scope:        &scope,
		Label:        a.t("settings.language"),
		Width:        150,
		OnOpenChange: func(open bool) { a.settingsLangOpen = open },
	})

	if langVal != curLang {
		a.SetLanguage(langVal)
	}
}

func (a *App) viewSettingsAppearance(c *ui.Context) {
	p := a.palette
	mode := a.ThemeMode()

	ui.Column(c).Fill().Padding(6, 28, 22, 28).Gap(14).Children(func() {
		ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
			ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, a.t("settings.theme")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.theme_desc")).FontSize(11.5).TextColor(p.TextMuted)
				})

				modeIdx := 0
				modes := []string{config.ThemeSystem, config.ThemeDark, config.ThemeLight}
				switch mode {
				case config.ThemeDark:
					modeIdx = 1
				case config.ThemeLight:
					modeIdx = 2
				}
				if a.glassSegmented(c, "theme-mode", &modeIdx, []string{
					a.t("settings.theme_system"),
					a.t("settings.theme_dark"),
					a.t("settings.theme_light"),
				}, a.t("settings.theme")) {
					a.SetThemeMode(modes[modeIdx])
				}
			})
		})
	})
}

func (a *App) viewSettingsAbout(c *ui.Context) {
	p := a.palette
	upd := a.updateState()
	verShort := formattedVersionShort()

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Card 1: App identity + moved Version row (with click-to-copy)
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				// App Identity Header
				ui.Row(c).FillWidth().Padding(16, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Image(c, theme.AppLogo).Size(60, 60).Fit(ui.Contain)
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						ui.Image(c, theme.BrandLogo(p.Dark)).Size(106, 26).Fit(ui.Contain)
						ui.Text(c, a.t("about.tagline")).FontSize(12).TextColor(p.TextMuted)
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Version row (moved from General, click to copy full version info)
				verRow := ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(10).
					Cursor(ui.CursorPointer)
				a.glassTooltip(c, verRow, a.t("settings.version_copy_tip"))
				if verRow.Hovered() {
					verRow.Background(p.BgHover)
				}
				verRow.Children(func() {
					ui.Text(c, a.t("settings.version")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Spacer(c)
					if !a.versionCopiedAt.IsZero() && time.Since(a.versionCopiedAt) < 2*time.Second {
						ui.Box(c).Padding(1, 7).Radius(4).Background(p.BgActive).Children(func() {
							ui.Text(c, a.t("settings.version_copied")).FontSize(10.5).FontWeight(500).TextColor(p.AccentSuccess)
						})
					}
					ui.Text(c, verShort).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).SingleLine()
				})
				if verRow.Clicked() {
					c.WriteClipboard(version.String())
					a.versionCopiedAt = time.Now()
					a.statusNote = a.t("note.copied_version")
				}
			})

			// Card 2: Software Update status, Update button, and Circular Progress Ring
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Row(c).FillWidth().Padding(15, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					if version.IsLocalSigned() {
						ui.Box(c).Size(32, 32).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, theme.IconLock).Size(15, 15).TextColor(p.TextMuted)
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Text(c, a.t("about.local_signing_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("about.local_signing_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
					} else {
						switch upd.Status {
						case updater.StatusAvailable:
							latestTag := formatReleaseTag(upd.Latest)
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
									ui.Text(c, a.tf("about.new_version_title", latestTag)).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
									ui.Box(c).Padding(1, 6).Radius(99).Background(p.TechBlueBg).Children(func() {
										ui.Text(c, a.t("sidebar.new_version")).FontSize(10).FontWeight(600).TextColor(p.TechBlueText).SingleLine()
									})
								})
								ui.Text(c, a.t("about.new_version_desc")).FontSize(11.5).TextColor(p.TextMuted)
							})
							updateBtn := a.glassButton(c, "about-update", a.t("about.update_btn"), glassControlAccent, theme.IconDownload, false)
							if updateBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
								a.eng.Updater.StartUpdate()
							}

						case updater.StatusDownloading:
							latestTag := formatReleaseTag(upd.Latest)
							sub := a.t("about.downloading_unknown")
							if upd.TotalBytes > 0 {
								sub = fmt.Sprintf("%s / %s", formatUpdateBytes(upd.DownloadedBytes), formatUpdateBytes(upd.TotalBytes))
							} else if upd.DownloadedBytes > 0 {
								sub = formatUpdateBytes(upd.DownloadedBytes)
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.tf("about.downloading_title", latestTag)).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, sub).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 42, 3.2, upd.Progress, upd.TotalBytes <= 0, false)

						case updater.StatusInstalling:
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.installing_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, a.t("about.installing_desc")).FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 42, 3.2, 1.0, true, false)

						case updater.StatusRestarting:
							latestTag := formatReleaseTag(upd.Latest)
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.restarting_title")).FontSize(13).FontWeight(600).TextColor(p.AccentSuccess)
								ui.Text(c, a.tf("about.restarting_desc", latestTag)).FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 42, 3.2, 1.0, false, true)

						case updater.StatusChecking:
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.update_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, a.t("about.checking")).FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 26, 2.5, 0, true, false)

						case updater.StatusError:
							errText := upd.Err
							if errText == "" {
								errText = a.t("about.error_title")
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.error_title")).FontSize(13).FontWeight(500).TextColor(p.AccentDanger)
								ui.Text(c, errText).FontSize(11.5).TextColor(p.TextMuted)
							})
							if upd.Latest != nil {
								retryBtn := a.glassButton(c, "about-retry-update", a.t("about.retry_update"), glassControlAccent, nil, true)
								if retryBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
									a.eng.Updater.StartUpdate()
								}
							} else {
								retryBtn := a.glassButton(c, "about-retry-check", a.t("about.retry_check"), glassControlNeutral, nil, true)
								if retryBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
									a.eng.Updater.CheckNow()
								}
							}

						default: // StatusIdle or StatusUpToDate
							if upd.Status == updater.StatusUpToDate && upd.StableOffer != nil {
								stableTag := formatReleaseTag(upd.StableOffer)
								ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
									ui.Text(c, a.tf("about.stable_switch_title", stableTag)).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
									ui.Text(c, a.t("about.stable_switch_desc")).FontSize(11.5).TextColor(p.TextMuted)
								})
								switchBtn := a.glassButton(c, "about-stable-switch", a.t("about.stable_switch_btn"), glassControlAccent, theme.IconDownload, false)
								if switchBtn.Clicked() && a.eng != nil && a.eng.Updater != nil && !upd.IsBusy() {
									a.eng.Updater.SwitchTo(upd.StableOffer)
								}
								break
							}
							desc := a.t("about.update_idle_desc")
							if upd.Status == updater.StatusUpToDate {
								desc = a.t("about.up_to_date")
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.update_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
							})
							checkBtn := a.glassButton(c, "about-check", a.t("about.check_btn"), glassControlNeutral, theme.IconRefresh, true)
							if checkBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
								a.eng.Updater.CheckNow()
							}
						}
					}
				})
			})

			if version.IsAlpha() && !version.IsLocalSigned() {
				a.viewSettingsAlphaCard(c, upd)
			}
		})
	})
}

func (a *App) refreshAboutAlphas() {
	if !version.IsAlpha() || version.IsLocalSigned() {
		return
	}
	if a.eng == nil || a.eng.Updater == nil {
		return
	}
	a.eng.Updater.RefreshAlphas()
}

func (a *App) viewSettingsAlphaCard(c *ui.Context, upd updater.State) {
	p := a.palette
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().Padding(15, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, a.t("about.alpha_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("about.alpha_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			refreshBtn := a.glassButton(c, "about-alpha-refresh", a.t("about.alpha_refresh"), glassControlNeutral, theme.IconRefresh, true)
			if refreshBtn.Clicked() {
				a.refreshAboutAlphas()
			}
		})

		if upd.AlphasErr != "" {
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			ui.Column(c).FillWidth().Padding(12, 16).Gap(2).Children(func() {
				ui.Text(c, a.t("about.alpha_error")).FontSize(12).FontWeight(500).TextColor(p.AccentDanger)
				ui.Text(c, upd.AlphasErr).FontSize(11.5).TextColor(p.TextMuted)
			})
		}

		switch {
		case len(upd.Alphas) == 0 && upd.AlphasErr == "" && (!upd.AlphasLoaded || upd.AlphasLoading):
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			ui.Row(c).FillWidth().Padding(12, 16).Children(func() {
				ui.Text(c, a.t("about.alpha_loading")).FontSize(11.5).TextColor(p.TextMuted)
			})
		case len(upd.Alphas) == 0 && upd.AlphasLoaded && upd.AlphasErr == "":
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			ui.Row(c).FillWidth().Padding(12, 16).Children(func() {
				ui.Text(c, a.t("about.alpha_empty")).FontSize(11.5).TextColor(p.TextMuted)
			})
		}

		busy := upd.IsBusy()
		for _, rel := range upd.Alphas {
			item := rel
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			ui.Row(c).FillWidth().Padding(12, 16).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, formatReleaseTag(&item)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine()
					if date := formatAlphaDate(item.PublishedAt); date != "" {
						ui.Text(c, date).FontSize(11).TextColor(p.TextMuted).SingleLine()
					}
				})
				if updater.SameReleaseVersion(version.Version, item.Version) {
					ui.Box(c).Padding(1, 7).Radius(4).Background(p.BgActive).Children(func() {
						ui.Text(c, a.t("about.alpha_current")).FontSize(10.5).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
					})
					return
				}
				btn := a.glassButton(c, "about-alpha-switch:"+formatReleaseTag(&item), a.t("about.alpha_switch"), glassControlNeutral, nil, true).Disabled(busy)
				if btn.Clicked() && !busy && a.eng != nil && a.eng.Updater != nil {
					a.eng.Updater.SwitchTo(&item)
				}
			})
		}
	})
}

func formatAlphaDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02")
}

// viewCircularProgressRing renders a GPU-stroked circular progress ring with centered percentage or completion check.
func (a *App) viewCircularProgressRing(c *ui.Context, size, strokeWidth float32, progress float64, indeterminate, done bool) {
	p := a.palette
	clamped := math.Max(0, math.Min(1, progress))
	trackColor := p.BorderDefault
	arcColor := p.TechBlue
	if done {
		arcColor = p.AccentSuccess
	}

	ring := ui.Box(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Draw(func(painter *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		rad := r.W / 2
		if r.H/2 < rad {
			rad = r.H / 2
		}
		rad = rad - strokeWidth/2 - 1
		if rad <= 1 {
			return
		}

		// Background track ring
		track := (&ui.Path{}).Circle(cx, cy, rad)
		painter.StrokePath(track, strokeWidth, trackColor)

		if done || (!indeterminate && clamped >= 0.999) {
			full := (&ui.Path{}).Circle(cx, cy, rad)
			painter.StrokePath(full, strokeWidth, arcColor)
			return
		}

		var startAngle, sweep float64
		if indeterminate {
			painter.AnimationFrame()
			sec := float64(painter.Now().UnixNano()) / float64(time.Second)
			startAngle = -math.Pi/2 + math.Mod(sec*4.2, 2*math.Pi)
			sweep = 0.28 * 2 * math.Pi
		} else {
			if clamped <= 0.001 {
				return
			}
			startAngle = -math.Pi / 2
			sweep = clamped * 2 * math.Pi
		}

		steps := int(math.Ceil(sweep * 20))
		if steps < 12 {
			steps = 12
		}
		arc := (&ui.Path{}).Cap(ui.RoundCap)
		for i := 0; i <= steps; i++ {
			ang := startAngle + sweep*(float64(i)/float64(steps))
			x := cx + rad*float32(math.Cos(ang))
			y := cy + rad*float32(math.Sin(ang))
			if i == 0 {
				arc.MoveTo(x, y)
			} else {
				arc.LineTo(x, y)
			}
		}
		painter.StrokePath(arc, strokeWidth, arcColor)
	})

	ring.Children(func() {
		if done {
			ui.Text(c, "✓").FontSize(13).FontWeight(700).TextColor(p.AccentSuccess)
		} else if !indeterminate && size >= 34 {
			pct := int(math.Round(clamped * 100))
			ui.Text(c, fmt.Sprintf("%d%%", pct)).Font("DejaVu Sans Mono").FontSize(9.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
		}
	})
}

func formatReleaseTag(rel *updater.ReleaseInfo) string {
	if rel == nil {
		return ""
	}
	if strings.TrimSpace(rel.Tag) != "" {
		return rel.Tag
	}
	v := strings.TrimSpace(rel.Version)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		return "v" + v
	}
	return v
}

func formatUpdateBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024.0
		mb = 1024.0 * 1024.0
	)
	switch {
	case float64(n) >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case float64(n) >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

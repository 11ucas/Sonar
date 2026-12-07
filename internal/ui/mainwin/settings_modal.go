package mainwin

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo/ui"
)

const (
	SettingsTabGeneral    = "general"
	SettingsTabAppearance = "appearance"
	SettingsTabDevices    = "devices"
	SettingsTabConnect    = "connect"
	SettingsTabShortcuts  = "shortcuts"
	SettingsTabAI         = "ai"
	SettingsTabAbout      = "about"
)

func normalizeSettingsTab(tab string) string {
	switch tab {
	case SettingsTabAppearance, SettingsTabDevices, SettingsTabTransfers, SettingsTabConnect, SettingsTabShortcuts, SettingsTabAI, SettingsTabAbout, SettingsTabGeneral:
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
	a.loadAIDraftFromEngine()
	a.settingsOpen = true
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
		a.loadConnectDrafts()
		a.refreshSettingsConnect()
	}
	if a.settingsTab == SettingsTabAbout {
		a.refreshAboutAlphas()
	}
	if a.macPermission != nil && a.win != nil {
		go a.evaluateMacOSPermissionForWindow(a.win)
	}
}

// CloseSettingsModal flushes any pending AI text edits and closes the Settings modal.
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
	a.commitAIDraftIfDirty()
}

func (a *App) loadAIDraftFromEngine() {
	cfg := a.eng.AI.Config()
	a.aiCfgDraft = cfg
	a.aiNeverUploadCSV = strings.Join(cfg.NeverUploadPaths, ", ")
	a.aiSavedSnapshot = cfg
	a.aiSavedNeverUpload = a.aiNeverUploadCSV
}

func (a *App) isAIDraftDirty() bool {
	return a.aiCfgDraft.Enabled != a.aiSavedSnapshot.Enabled ||
		a.aiCfgDraft.Provider != a.aiSavedSnapshot.Provider ||
		a.aiCfgDraft.BaseURL != a.aiSavedSnapshot.BaseURL ||
		a.aiCfgDraft.APIKey != a.aiSavedSnapshot.APIKey ||
		a.aiCfgDraft.Model != a.aiSavedSnapshot.Model ||
		a.aiCfgDraft.PrivacyMode != a.aiSavedSnapshot.PrivacyMode ||
		a.aiNeverUploadCSV != a.aiSavedNeverUpload
}

func (a *App) commitAIDraftIfDirty() {
	if !a.isAIDraftDirty() {
		return
	}
	parts := strings.Split(a.aiNeverUploadCSV, ",")
	var clean []string
	for _, s := range parts {
		s = strings.TrimSpace(s)
		if s != "" {
			clean = append(clean, s)
		}
	}
	a.aiCfgDraft.NeverUploadPaths = clean
	a.eng.Config.AI = a.aiCfgDraft
	a.eng.AI.UpdateConfig(a.aiCfgDraft)
	a.aiSavedSnapshot = a.aiCfgDraft
	a.aiSavedNeverUpload = a.aiNeverUploadCSV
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

func (a *App) viewSettingsModal(c *ui.Context) {
	p := a.palette
	tab := normalizeSettingsTab(a.settingsTab)

	ui.Row(c).Width(760).Height(520).Background(p.BgElevated).Children(func() {
		// Left category navigation column (matches reference layout)
		ui.Column(c).Width(196).FillHeight().Background(p.BgSidebar).
			BorderWidth(0, 1, 0, 0).BorderColor(p.BorderSubtle).
			Padding(18, 12, 16, 12).Gap(3).Children(func() {
			ui.Box(c).FillWidth().Padding(2, 10, 8, 10).Children(func() {
				ui.Text(c, a.t("settings.nav_title")).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted)
			})

			transferDot := false
			if a.eng != nil && a.eng.Transfers != nil {
				s := a.eng.Transfers.Summary("")
				transferDot = s.ActiveCount > 0 || s.FailedCount > 0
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
				{SettingsTabShortcuts, a.t("settings.cat_shortcuts"), theme.IconKeyboard, false},
				{SettingsTabAI, a.t("settings.cat_ai"), theme.IconSparkles, false},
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
					if a.settingsTab == SettingsTabAI && item.id != SettingsTabAI {
						a.commitAIDraftIfDirty()
					}
					a.settingsTab = item.id
					a.settingsLangOpen = false
					if item.id == SettingsTabAI {
						a.loadAIDraftFromEngine()
					}
					if item.id == SettingsTabDevices {
						a.refreshSettingsDevices()
					}
					if item.id == SettingsTabConnect {
						a.loadConnectDrafts()
						a.refreshSettingsConnect()
					}
					if item.id == SettingsTabAbout {
						a.refreshAboutAlphas()
					}
				}
			}
		})

		// Right settings detail pane
		ui.Column(c).Grow(1).FillHeight().Background(p.BgElevated).Children(func() {
			// Header: category title + description on left, circular close button on top-right
			var titleKey, descKey string
			switch tab {
			case SettingsTabAppearance:
				titleKey = "settings.cat_appearance"
				descKey = "settings.appearance_desc"
			case SettingsTabDevices:
				titleKey = "settings.cat_devices"
				descKey = "settings.devices_desc"
			case SettingsTabTransfers:
				titleKey = "settings.cat_transfers"
				descKey = "settings.transfers_desc"
			case SettingsTabConnect:
				titleKey = "settings.cat_connect"
				descKey = "settings.connect_desc"
			case SettingsTabShortcuts:
				titleKey = "settings.cat_shortcuts"
				descKey = "settings.shortcuts_desc"
			case SettingsTabAI:
				titleKey = "settings.cat_ai"
				descKey = "settings.ai_desc"
			case SettingsTabAbout:
				titleKey = "settings.cat_about"
				descKey = "settings.about_desc"
			default:
				titleKey = "settings.cat_general"
				descKey = "settings.general_desc"
			}

			ui.Row(c).FillWidth().Padding(22, 24, 14, 28).AlignItems(ui.Start).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, a.t(titleKey)).FontSize(18).FontWeight(600).TextColor(p.TextPrimary)
					ui.Text(c, a.t(descKey)).FontSize(12.5).TextColor(p.TextMuted)
				})

				closeBtn := ui.Box(c.Key("settings-close")).Size(30, 30).Radius(99).
					AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer).Tooltip(a.t("settings.close"))
				targetCloseBg := transparentOf(p.BgHover)
				targetCloseBorder := p.BorderDefault
				targetCloseFg := p.TextSecondary
				if closeBtn.Hovered() {
					targetCloseBg = p.BgHover
					targetCloseBorder = p.BorderStrong
					targetCloseFg = p.TextPrimary
				}
				closeBg := closeBtn.AnimateColor("bg", targetCloseBg, hoverColorAnim)
				closeBorder := closeBtn.AnimateColor("border", targetCloseBorder, hoverColorAnim)
				closeFg := closeBtn.AnimateColor("fg", targetCloseFg, hoverColorAnim)
				if closeBg.A > 0 {
					closeBtn.Background(closeBg)
				}
				closeBtn.Border(1, closeBorder).Children(func() {
					ui.Icon(c, theme.IconClose).Size(14, 14).TextColor(closeFg)
				})
				if closeBtn.Clicked() {
					a.CloseSettingsModal()
				}
			})

			// Category page body
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				ui.Box(c.Key("settings-page:" + tab)).Fill().Transition(settingsTabTransition).Children(func() {
					switch tab {
					case SettingsTabAppearance:
						a.viewSettingsAppearance(c)
					case SettingsTabDevices:
						a.viewSettingsDevices(c)
					case SettingsTabTransfers:
						a.viewSettingsTransfers(c)
					case SettingsTabConnect:
						a.viewSettingsConnect(c)
					case SettingsTabShortcuts:
						a.viewSettingsShortcuts(c)
					case SettingsTabAI:
						a.viewSettingsAI(c)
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
						ui.Row(c).Padding(2).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
							if a.segBtn(c, "device-switch", "auto", a.t("settings.device_switch_auto"), switchMode == config.DeviceSwitchAuto).Clicked() {
								a.SetDeviceSwitchMode(config.DeviceSwitchAuto)
							}
							if a.segBtn(c, "device-switch", "current", a.t("settings.device_switch_current"), switchMode == config.DeviceSwitchCurrentWindow).Clicked() {
								a.SetDeviceSwitchMode(config.DeviceSwitchCurrentWindow)
							}
							if a.segBtn(c, "device-switch", "new", a.t("settings.device_switch_new"), switchMode == config.DeviceSwitchNewWindow).Clicked() {
								a.SetDeviceSwitchMode(config.DeviceSwitchNewWindow)
							}
						})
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
			})

			a.viewICloudSettings(c)
			a.viewMacOSPermissionSettings(c)
		})
	})
}

func (a *App) viewLanguageSelect(c *ui.Context) {
	p := a.palette
	curLang := a.Language()
	langVal := curLang

	labelFor := func(code string) string {
		if code == i18n.LangZH {
			return a.t("settings.lang_zh")
		}
		return a.t("settings.lang_en")
	}

	sel := ui.SelectBaseOpen(c, &langVal, &a.settingsLangOpen)

	targetTriggerBg := p.BgHover
	targetTriggerBorder := p.BorderDefault
	if a.settingsLangOpen {
		targetTriggerBg = p.BgActive
		targetTriggerBorder = p.BorderStrong
	} else if sel.Trigger.Hovered() {
		targetTriggerBorder = p.BorderStrong
	}
	triggerBg := sel.Trigger.AnimateColor("bg", targetTriggerBg, hoverColorAnim)
	triggerBorder := sel.Trigger.AnimateColor("border", targetTriggerBorder, hoverColorAnim)

	sel.Trigger.Width(136).Height(30).PaddingX(10).Radius(7).
		Background(triggerBg).Border(1, triggerBorder).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, labelFor(curLang)).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
		a.viewAnimatedChevron(c, "lang-select-chevron", a.settingsLangOpen, 12, p.TextMuted)
	})

	sel.Popup(func(panel ui.Element) {
		panel.Width(136).Margin(4, 0, 0, 0).Padding(4).Radius(8).
			Background(p.BgElevated).Border(1, p.BorderDefault).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.24)).
			Transition(dropdownTransition)
		options := []string{i18n.LangZH, i18n.LangEN}
		for _, code := range options {
			optCode := code
			isSelected := optCode == curLang
			item := sel.Item(optCode).FillWidth().Height(28).PaddingX(9).Radius(6).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Cursor(ui.CursorPointer)
			targetBg := transparentOf(p.BgHover)
			targetFg := p.TextSecondary
			weight := 400
			if isSelected {
				targetBg = p.BgActive
				targetFg = p.TextPrimary
				weight = 500
			} else if item.Highlighted() || item.Hovered() {
				targetBg = p.BgHover
				targetFg = p.TextPrimary
			}
			bg := item.AnimateColor("bg", targetBg, hoverColorAnim)
			fg := item.AnimateColor("fg", targetFg, hoverColorAnim)
			if bg.A > 0 {
				item.Background(bg)
			}
			item.Children(func() {
				ui.Text(c, labelFor(optCode)).FontSize(12.5).FontWeight(weight).TextColor(fg).SingleLine()
				if isSelected {
					ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
				}
			})
		}
	})

	if sel.Trigger.Changed() || langVal != curLang {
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

				ui.Row(c).Padding(2).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
					if a.segBtn(c, "theme-mode", "system", a.t("settings.theme_system"), mode == config.ThemeSystem).Clicked() {
						a.SetThemeMode(config.ThemeSystem)
					}
					if a.segBtn(c, "theme-mode", "dark", a.t("settings.theme_dark"), mode == config.ThemeDark).Clicked() {
						a.SetThemeMode(config.ThemeDark)
					}
					if a.segBtn(c, "theme-mode", "light", a.t("settings.theme_light"), mode == config.ThemeLight).Clicked() {
						a.SetThemeMode(config.ThemeLight)
					}
				})
			})
		})
	})
}

func (a *App) viewSettingsAI(c *ui.Context) {
	p := a.palette
	st := a.eng.AI.Status(context.Background())

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Card 1: Auto-categorization toggle + Privacy Mode
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.ai_auto_cat")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.ai_auto_cat_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:ai-auto-cat", a.t("settings.ai_auto_cat"), a.aiCfgDraft.Enabled); changed {
						a.aiCfgDraft.Enabled = next
						a.commitAIDraftIfDirty()
					}
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.privacy_mode")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.privacy_mode_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					ui.Row(c).Padding(2).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
						if a.segBtn(c, "ai-privacy", "local_only", a.t("settings.local_only"), a.aiCfgDraft.PrivacyMode != "hybrid").Clicked() {
							a.aiCfgDraft.PrivacyMode = "local_only"
							a.commitAIDraftIfDirty()
						}
						if a.segBtn(c, "ai-privacy", "hybrid", a.t("settings.hybrid"), a.aiCfgDraft.PrivacyMode == "hybrid").Clicked() {
							a.aiCfgDraft.PrivacyMode = "hybrid"
							a.commitAIDraftIfDirty()
						}
					})
				})
			})

			// Card 2: Endpoint + Model + Never Upload
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				// API Endpoint + quick presets
				ui.Column(c).FillWidth().Padding(13, 16).Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.api_endpoint")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.api_endpoint_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if a.pillToggle(c, a.t("settings.ollama_local"), ai.IsLocalEndpoint(a.aiCfgDraft.BaseURL)).Clicked() {
							a.aiCfgDraft.Provider = "ollama"
							a.aiCfgDraft.BaseURL = "http://127.0.0.1:11434/v1"
							a.aiCfgDraft.Model = "qwen2.5:7b"
							a.commitAIDraftIfDirty()
						}
						if a.pillToggle(c, a.t("settings.openai_api"), strings.Contains(a.aiCfgDraft.BaseURL, "openai.com")).Clicked() {
							a.aiCfgDraft.Provider = "openai_compatible"
							a.aiCfgDraft.BaseURL = "https://api.openai.com/v1"
							a.aiCfgDraft.Model = "gpt-4o-mini"
							a.aiCfgDraft.PrivacyMode = "hybrid"
							a.commitAIDraftIfDirty()
						}
					})
					endpointField := ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
					endpointField.Children(func() {
						inp := a.styledTextInput(c, &a.aiCfgDraft.BaseURL).
							Placeholder("http://127.0.0.1:11434/v1")
						if inp.Submitted() || inp.FocusLeft() {
							a.commitAIDraftIfDirty()
						}
					})
					a.highlightFocusedInputFrame(endpointField)
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Model
				ui.Column(c).FillWidth().Padding(13, 16).Gap(6).Children(func() {
					ui.Text(c, a.t("settings.model")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.model_desc")).FontSize(11.5).TextColor(p.TextMuted)
					modelField := ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
					modelField.Children(func() {
						inp := a.styledTextInput(c, &a.aiCfgDraft.Model).
							Placeholder("qwen2.5:7b")
						if inp.Submitted() || inp.FocusLeft() {
							a.commitAIDraftIfDirty()
						}
					})
					a.highlightFocusedInputFrame(modelField)
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Never Upload
				ui.Column(c).FillWidth().Padding(13, 16).Gap(6).Children(func() {
					ui.Text(c, a.t("settings.never_upload")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.never_upload_desc")).FontSize(11.5).TextColor(p.TextMuted)
					neverUploadField := ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
					neverUploadField.Children(func() {
						inp := a.styledTextInput(c, &a.aiNeverUploadCSV).
							Placeholder("~/.ssh, ~/Finance, ~/Documents/Keys")
						if inp.Submitted() || inp.FocusLeft() {
							a.commitAIDraftIfDirty()
						}
					})
					a.highlightFocusedInputFrame(neverUploadField)
				})
			})

			// Card 3: Live queue stats + Scan Current Folder
			ui.Row(c).FillWidth().Padding(11, 14).Radius(9).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Gap(12).Children(func() {
				q := st.Queue
				ui.Text(c, a.tf("settings.queue_stats", q.Done, q.Pending, q.Skipped, q.Failed)).
					FontSize(11.5).TextColor(p.TextMuted).Grow(1)
				scanBtn := ui.Box(c).Padding(5, 11).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, a.t("settings.scan_folder")).FontSize(11.5).TextColor(p.TextPrimary)
				})
				if scanBtn.Clicked() && !st.Running && a.curTab().HostID == provider.LocalHostID && a.curTab().CategoryID == "" {
					a.commitAIDraftIfDirty()
					dir := a.curTab().Dir
					go func() {
						stats, err := a.eng.AI.ClassifyDirectories(context.Background(), []string{dir})
						if a.win != nil {
							a.win.Update(func() {
								a.statusNote = a.tf("note.classification_scan", stats.Classified, stats.Skipped, stats.Failed)
								if err != nil {
									a.statusNote = a.tf("note.classification_failed", err.Error())
								}
								a.refreshCategories()
							})
						}
					}()
					a.statusNote = a.t("note.ai_scanning")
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
					ui.Column(c).Grow(1).Gap(3).Children(func() {
						ui.Text(c, "Sonar").FontSize(16).FontWeight(600).TextColor(p.TextPrimary)
						ui.Text(c, a.t("about.tagline")).FontSize(12).TextColor(p.TextMuted)
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Version row (moved from General, click to copy full version info)
				verRow := ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(10).
					Cursor(ui.CursorPointer).Tooltip(a.t("settings.version_copy_tip"))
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
							updateBtn := ui.Row(c).Height(32).PaddingX(14).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
								Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer)
							if updateBtn.Hovered() {
								updateBtn.Background(p.TechBlueHover)
							}
							updateBtn.Children(func() {
								ui.Icon(c, theme.IconDownload).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
								ui.Text(c, a.t("about.update_btn")).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).SingleLine()
							})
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
								retryBtn := ui.Row(c).Height(30).PaddingX(12).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
									Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer)
								if retryBtn.Hovered() {
									retryBtn.Background(p.TechBlueHover)
								}
								retryBtn.Children(func() {
									ui.Text(c, a.t("about.retry_update")).FontSize(12).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).SingleLine()
								})
								if retryBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
									a.eng.Updater.StartUpdate()
								}
							} else {
								retryBtn := ui.Row(c).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
									Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
								if retryBtn.Hovered() {
									retryBtn.Background(p.BgHover).Border(1, p.BorderStrong)
								}
								retryBtn.Children(func() {
									ui.Text(c, a.t("about.retry_check")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
								})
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
								switchBtn := ui.Row(c).Height(32).PaddingX(14).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
									Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer)
								if switchBtn.Hovered() {
									switchBtn.Background(p.TechBlueHover)
								}
								switchBtn.Children(func() {
									ui.Icon(c, theme.IconDownload).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
									ui.Text(c, a.t("about.stable_switch_btn")).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).SingleLine()
								})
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
							checkBtn := ui.Row(c).Height(30).PaddingX(12).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
								Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
							if checkBtn.Hovered() {
								checkBtn.Background(p.BgHover).Border(1, p.BorderStrong)
							}
							checkBtn.Children(func() {
								ui.Icon(c, theme.IconRefresh).Size(12, 12).TextColor(p.TextSecondary)
								ui.Text(c, a.t("about.check_btn")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
							})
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
			refreshBtn := ui.Row(c).Height(30).PaddingX(12).Gap(6).AlignItems(ui.Center).Justify(ui.Center).
				Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
			if refreshBtn.Hovered() {
				refreshBtn.Background(p.BgHover).Border(1, p.BorderStrong)
			}
			refreshBtn.Children(func() {
				ui.Icon(c, theme.IconRefresh).Size(12, 12).TextColor(p.TextSecondary)
				ui.Text(c, a.t("about.alpha_refresh")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			})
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
				btn := ui.Row(c).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
					Radius(7).Background(p.BgActive).Border(1, p.BorderDefault)
				if !busy {
					btn.Cursor(ui.CursorPointer)
					if btn.Hovered() {
						btn.Background(p.BgHover).Border(1, p.BorderStrong)
					}
				}
				btn.Children(func() {
					ui.Text(c, a.t("about.alpha_switch")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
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

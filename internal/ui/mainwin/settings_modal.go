package mainwin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo/ui"
)

const (
	SettingsTabGeneral    = "general"
	SettingsTabAppearance = "appearance"
	SettingsTabAI         = "ai"
)

func normalizeSettingsTab(tab string) string {
	switch tab {
	case SettingsTabAppearance, SettingsTabAI, SettingsTabGeneral:
		return tab
	default:
		return SettingsTabGeneral
	}
}

// OpenSettingsModal opens the unified two-pane Settings modal on the requested category tab.
func (a *App) OpenSettingsModal(tab string) {
	a.deviceMenuOpen = false
	a.settingsTab = normalizeSettingsTab(tab)
	a.settingsLangOpen = false
	a.loadAIDraftFromEngine()
	a.settingsOpen = true
}

// CloseSettingsModal flushes any pending AI text edits and closes the Settings modal.
func (a *App) CloseSettingsModal() {
	a.settingsOpen = false
	a.onSettingsModalClosed()
}

func (a *App) onSettingsModalClosed() {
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

			cats := []struct {
				id    string
				label string
				icon  *ui.SVG
			}{
				{SettingsTabGeneral, a.t("settings.cat_general"), theme.IconSliders},
				{SettingsTabAppearance, a.t("settings.cat_appearance"), theme.IconPalette},
				{SettingsTabAI, a.t("settings.cat_ai"), theme.IconSparkles},
			}
			for _, cat := range cats {
				item := cat
				active := tab == item.id
				row := ui.Row(c).FillWidth().Height(32).PaddingX(10).Gap(8).AlignItems(ui.Center).
					Radius(7).Cursor(ui.CursorPointer)
				fg := p.TextSecondary
				iconCol := p.TextMuted
				weight := 400
				if active {
					row.Background(p.BgActive)
					fg = p.TextPrimary
					iconCol = p.TextPrimary
					weight = 500
				} else if row.Hovered() {
					row.Background(p.BgHover)
					fg = p.TextPrimary
					iconCol = p.TextSecondary
				}
				row.Children(func() {
					ui.Icon(c, item.icon).Size(15, 15).TextColor(iconCol)
					ui.Text(c, item.label).FontSize(13).FontWeight(weight).TextColor(fg).SingleLine().Grow(1)
				})
				if row.Clicked() {
					if a.settingsTab == SettingsTabAI && item.id != SettingsTabAI {
						a.commitAIDraftIfDirty()
					}
					a.settingsTab = item.id
					a.settingsLangOpen = false
					if item.id == SettingsTabAI {
						a.loadAIDraftFromEngine()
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
			case SettingsTabAI:
				titleKey = "settings.cat_ai"
				descKey = "settings.ai_desc"
			default:
				titleKey = "settings.cat_general"
				descKey = "settings.general_desc"
			}

			ui.Row(c).FillWidth().Padding(22, 24, 14, 28).AlignItems(ui.Start).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, a.t(titleKey)).FontSize(18).FontWeight(600).TextColor(p.TextPrimary)
					ui.Text(c, a.t(descKey)).FontSize(12.5).TextColor(p.TextMuted)
				})

				closeBtn := ui.Box(c).Size(30, 30).Radius(99).
					Border(1, p.BorderDefault).AlignItems(ui.Center).Justify(ui.Center).
					Cursor(ui.CursorPointer).Tooltip(a.t("settings.close"))
				closeFg := p.TextSecondary
				if closeBtn.Hovered() {
					closeBtn.Background(p.BgHover).Border(1, p.BorderStrong)
					closeFg = p.TextPrimary
				}
				closeBtn.Children(func() {
					ui.Icon(c, theme.IconClose).Size(14, 14).TextColor(closeFg)
				})
				if closeBtn.Clicked() {
					a.CloseSettingsModal()
				}
			})

			// Category page body
			ui.Box(c).Grow(1).FillWidth().Children(func() {
				switch tab {
				case SettingsTabAppearance:
					a.viewSettingsAppearance(c)
				case SettingsTabAI:
					a.viewSettingsAI(c)
				default:
					a.viewSettingsGeneral(c)
				}
			})
		})
	})
}

func (a *App) viewSettingsGeneral(c *ui.Context) {
	p := a.palette

	ui.Column(c).Fill().Padding(6, 28, 22, 28).Gap(14).Children(func() {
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
						if a.segBtn(c, a.t("settings.device_switch_auto"), switchMode == config.DeviceSwitchAuto).Clicked() {
							a.SetDeviceSwitchMode(config.DeviceSwitchAuto)
						}
						if a.segBtn(c, a.t("settings.device_switch_current"), switchMode == config.DeviceSwitchCurrentWindow).Clicked() {
							a.SetDeviceSwitchMode(config.DeviceSwitchCurrentWindow)
						}
						if a.segBtn(c, a.t("settings.device_switch_new"), switchMode == config.DeviceSwitchNewWindow).Clicked() {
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
				statusLbl := a.t("settings.enabled")
				if !gitAuto {
					statusLbl = a.t("settings.disabled")
				}
				if a.pillToggle(c, statusLbl, gitAuto).Clicked() {
					a.SetGitAutoTree(!gitAuto)
				}
			})
		})

		ui.Spacer(c)

		// Version info pinned at the bottom of General settings
		verShort := formattedVersionShort()
		verRow := ui.Row(c).FillWidth().Padding(11, 16).Radius(9).
			Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer).
			Tooltip(a.t("settings.version_copy_tip"))
		if verRow.Hovered() {
			verRow.Background(p.BgHover).Border(1, p.BorderDefault)
		}
		verRow.Children(func() {
			ui.Text(c, a.t("settings.version")).FontSize(12.5).FontWeight(500).TextColor(p.TextSecondary)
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

	triggerBg := p.BgHover
	triggerBorder := p.BorderDefault
	if a.settingsLangOpen {
		triggerBg = p.BgActive
		triggerBorder = p.BorderStrong
	} else if sel.Trigger.Hovered() {
		triggerBorder = p.BorderStrong
	}

	sel.Trigger.Width(136).Height(30).PaddingX(10).Radius(7).
		Background(triggerBg).Border(1, triggerBorder).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, labelFor(curLang)).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
		ui.Icon(c, theme.IconChevronDown).Size(12, 12).TextColor(p.TextMuted)
	})

	sel.Popup(func(panel ui.Element) {
		panel.Width(136).Padding(4).Radius(8).Background(p.BgElevated).Border(1, p.BorderDefault)
		options := []string{i18n.LangZH, i18n.LangEN}
		for _, code := range options {
			optCode := code
			isSelected := optCode == curLang
			item := sel.Item(optCode).FillWidth().Height(28).PaddingX(9).Radius(6).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Cursor(ui.CursorPointer)
			fg := p.TextSecondary
			weight := 400
			if isSelected {
				item.Background(p.BgActive)
				fg = p.TextPrimary
				weight = 500
			} else if item.Highlighted() || item.Hovered() {
				item.Background(p.BgHover)
				fg = p.TextPrimary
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
					if a.segBtn(c, a.t("settings.theme_system"), mode == config.ThemeSystem).Clicked() {
						a.SetThemeMode(config.ThemeSystem)
					}
					if a.segBtn(c, a.t("settings.theme_dark"), mode == config.ThemeDark).Clicked() {
						a.SetThemeMode(config.ThemeDark)
					}
					if a.segBtn(c, a.t("settings.theme_light"), mode == config.ThemeLight).Clicked() {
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
					statusLbl := a.t("settings.enabled")
					if !a.aiCfgDraft.Enabled {
						statusLbl = a.t("settings.paused")
					}
					if a.pillToggle(c, statusLbl, a.aiCfgDraft.Enabled).Clicked() {
						a.aiCfgDraft.Enabled = !a.aiCfgDraft.Enabled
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
						if a.segBtn(c, a.t("settings.local_only"), a.aiCfgDraft.PrivacyMode != "hybrid").Clicked() {
							a.aiCfgDraft.PrivacyMode = "local_only"
							a.commitAIDraftIfDirty()
						}
						if a.segBtn(c, a.t("settings.hybrid"), a.aiCfgDraft.PrivacyMode == "hybrid").Clicked() {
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
					ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
						inp := ui.TextInput(c, &a.aiCfgDraft.BaseURL).Grow(1).
							Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
							Placeholder("http://127.0.0.1:11434/v1")
						if inp.Submitted() || inp.FocusLeft() {
							a.commitAIDraftIfDirty()
						}
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Model
				ui.Column(c).FillWidth().Padding(13, 16).Gap(6).Children(func() {
					ui.Text(c, a.t("settings.model")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.model_desc")).FontSize(11.5).TextColor(p.TextMuted)
					ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
						inp := ui.TextInput(c, &a.aiCfgDraft.Model).Grow(1).
							Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
							Placeholder("qwen2.5:7b")
						if inp.Submitted() || inp.FocusLeft() {
							a.commitAIDraftIfDirty()
						}
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Never Upload
				ui.Column(c).FillWidth().Padding(13, 16).Gap(6).Children(func() {
					ui.Text(c, a.t("settings.never_upload")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.never_upload_desc")).FontSize(11.5).TextColor(p.TextMuted)
					ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
						inp := ui.TextInput(c, &a.aiNeverUploadCSV).Grow(1).
							Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
							Placeholder("~/.ssh, ~/Finance, ~/Documents/Keys")
						if inp.Submitted() || inp.FocusLeft() {
							a.commitAIDraftIfDirty()
						}
					})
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
				if scanBtn.Clicked() {
					a.commitAIDraftIfDirty()
					dir := a.curTab().Dir
					go func() {
						stats := a.eng.AI.ScanContentAndEnqueue(context.Background(), []string{dir})
						a.eng.AI.ProcessBatch(context.Background(), 12)
						if a.win != nil {
							a.win.Update(func() {
								a.statusNote = a.tf("note.ai_extracted", stats.Extracted, stats.Enqueued)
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

package mainwin

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openOrganizeModal(t *Tab) {
	if t == nil || t.CategoryID != "" {
		return
	}
	a.markWindowInteracted()
	plan, err := a.eng.AI.BuildOrganizePlan(context.Background(), t.HostID, t.Dir)
	if err != nil {
		a.statusNote = a.tf("note.organize_scan_failed", err.Error())
		return
	}
	a.organizePlan = plan
	a.organizeErr = ""
	a.organizeOpen = true
}

func (a *App) executeOrganizePlan() {
	if a.organizePlan == nil {
		a.organizeOpen = false
		return
	}
	moved, err := a.eng.AI.ExecuteOrganizePlan(context.Background(), a.organizePlan, a.eng.FileOps)
	if err != nil {
		a.organizeErr = err.Error()
		return
	}
	a.organizeOpen = false
	a.organizePlan = nil
	if moved > 0 {
		a.statusNote = a.tf("note.organized_files", moved)
	} else {
		a.statusNote = a.t("note.organize_none")
	}
	a.reloadVisibleTabs()
	go a.eng.Indexer.ScanAll(context.Background())
}

func (a *App) openAISettingsModal() {
	cfg := a.eng.AI.Config()
	a.aiCfgDraft = cfg
	a.aiNeverUploadCSV = strings.Join(cfg.NeverUploadPaths, ", ")
	a.aiSettingsOpen = true
}

func (a *App) saveAISettings() {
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
	a.saveConfigAsync()
	a.aiSettingsOpen = false
	a.statusNote = a.t("note.ai_settings_saved")
}

func (a *App) loadPreviewAIMeta(ent provider.Entry) {
	if ent.Path == "" || ent.IsDir {
		a.previewAIMeta = store.AIMeta{}
		a.previewHasAI = false
		return
	}
	meta, ok, err := a.eng.Store.GetFileAIMeta(context.Background(), string(ent.HostID), ent.Path)
	if err != nil || !ok {
		a.previewAIMeta = store.AIMeta{}
		a.previewHasAI = false
		return
	}
	a.previewAIMeta = meta
	a.previewHasAI = true
}

func (a *App) categoryDisplayName(id string) string {
	for _, c := range a.cats {
		if c.ID == id {
			return a.tr.CategoryName(c.ID, c.Name)
		}
	}
	return a.tr.CategoryName(id, id)
}

func (a *App) viewPreviewAIMetaStrip(c *ui.Context, ent provider.Entry) {
	if !a.previewHasAI || a.previewAIMeta.CategoryID == "" {
		return
	}
	p := a.palette
	meta := a.previewAIMeta
	catName := a.categoryDisplayName(meta.CategoryID)

	ui.Column(c).FillWidth().Padding(8, 14).Gap(5).
		Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, theme.IconSparkles).Size(12, 12).TextColor(p.TextSecondary)
			ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg).Children(func() {
				ui.Text(c, catName).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
			})
			for _, tag := range meta.Tags {
				ui.Box(c).Padding(1, 6).Radius(4).Border(1, p.BorderDefault).Children(func() {
					ui.Text(c, "#"+tag).FontSize(10.5).TextColor(p.TextSecondary)
				})
			}
			ui.Spacer(c)
			if meta.IsLocked {
				ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
					ui.Icon(c, theme.IconLock).Size(11, 11).TextColor(p.TextMuted)
					ui.Text(c, a.t("preview.locked")).FontSize(10.5).TextColor(p.TextMuted)
				})
			} else if meta.Source != "" {
				ui.Text(c, meta.Source).FontSize(10.5).TextColor(p.TextMuted)
			}
		})
		if meta.Summary != "" {
			ui.Text(c, meta.Summary).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
		}
	})
}

// viewOrganizeModal renders the monochrome Diff Plan modal for organizing a messy folder.
func (a *App) viewOrganizeModal(c *ui.Context) {
	p := a.palette
	plan := a.organizePlan

	selectedCount := 0
	if plan != nil {
		for _, prop := range plan.Proposals {
			if prop.Selected {
				selectedCount++
			}
		}
	}

	ui.Column(c).Width(680).MaxHeight(500).Background(p.BgElevated).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconSparkles).Size(16, 16).TextColor(p.TextPrimary)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				dirName := a.t("organize.folder_default")
				if plan != nil {
					dirName = filepath.Base(plan.RootDir)
				}
				ui.Text(c, a.tf("organize.title", dirName)).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
				if plan != nil {
					ui.Text(c, a.tf("organize.subtitle", plan.RootDir)).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				}
			})
			if plan != nil && len(plan.Proposals) > 0 {
				if a.pillToggle(c, a.t("organize.all"), selectedCount == len(plan.Proposals)).Clicked() {
					setAll := selectedCount != len(plan.Proposals)
					for i := range plan.Proposals {
						plan.Proposals[i].Selected = setAll
					}
				}
			}
		})

		// Proposal diff list
		if plan == nil || len(plan.Proposals) == 0 {
			ui.Box(c).FillWidth().Padding(32).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("organize.empty")).FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			ui.Row(c).FillWidth().Padding(8, 18, 4, 18).Children(func() {
				ui.Text(c, a.t("organize.col_original")).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Width(240)
				ui.Text(c, a.t("organize.col_dest")).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Grow(1)
				ui.Text(c, a.t("organize.col_category")).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Width(100).TextAlign(ui.End)
			})
			ui.List(c, &a.organizeList, len(plan.Proposals), func(i int) {
				prop := &plan.Proposals[i]
				row := ui.Row(c).FillWidth().Height(38).PaddingX(10).Gap(10).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
				if prop.Selected {
					row.Background(p.BgHover)
				}
				row.Children(func() {
					// Minimal monochrome checkbox
					chk := ui.Box(c).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					if prop.Selected {
						chk.Background(p.TextPrimary).Children(func() {
							ui.Text(c, "✓").FontSize(11).FontWeight(700).TextColor(p.BgCanvas)
						})
					} else {
						chk.Border(1, p.BorderStrong)
					}

					ui.Text(c, prop.FileName).FontSize(12.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Width(205)
					ui.Text(c, "→").FontSize(12).TextColor(p.TextMuted)
					targetDisp := prop.TargetFolder + "/" + filepath.Base(prop.DstPath)
					dstCol := p.TextMuted
					if prop.Selected {
						dstCol = p.TextPrimary
					}
					ui.Text(c, targetDisp).FontSize(12.5).TextColor(dstCol).SingleLine().TruncateMiddle().Grow(1)
					ui.Box(c).Padding(1, 7).Radius(4).Border(1, p.BorderDefault).Children(func() {
						ui.Text(c, a.tr.CategoryName(prop.CategoryID, prop.CategoryName)).FontSize(10.5).TextColor(p.TextSecondary)
					})
				})
				if row.Clicked() {
					prop.Selected = !prop.Selected
				}
			}).Height(290).FillWidth().PaddingX(8).PaddingY(4)
		}

		if a.organizeErr != "" {
			ui.Box(c).Padding(4, 18).Children(func() {
				ui.Text(c, a.tf("pane.error_prefix", a.organizeErr)).FontSize(11.5).TextColor(p.AccentDanger)
			})
		}

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Text(c, a.tf("organize.selected_count", selectedCount, lenOrZero(plan))).FontSize(11.5).TextColor(p.TextMuted)
			ui.Spacer(c)
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.organizeOpen = false
			}
			confirmBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.tf("organize.move_files", selectedCount)).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if confirmBtn.Clicked() && selectedCount > 0 {
				a.executeOrganizePlan()
			}
		})
	})
}

func lenOrZero(p *ai.OrganizePlan) int {
	if p == nil {
		return 0
	}
	return len(p.Proposals)
}

// viewAISettingsModal renders the monochrome AI backend & privacy configuration dialog.
func (a *App) viewAISettingsModal(c *ui.Context) {
	p := a.palette
	st := a.eng.AI.Status(context.Background())

	ui.Column(c).Width(560).Background(p.BgElevated).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconSparkles).Size(16, 16).TextColor(p.TextPrimary)
			ui.Text(c, a.t("settings.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			statusLbl := a.t("settings.enabled")
			if !a.aiCfgDraft.Enabled {
				statusLbl = a.t("settings.paused")
			}
			if a.pillToggle(c, statusLbl, a.aiCfgDraft.Enabled).Clicked() {
				a.aiCfgDraft.Enabled = !a.aiCfgDraft.Enabled
			}
		})

		// Body
		ui.Column(c).FillWidth().Padding(16, 18).Gap(12).Children(func() {
			// Language selector (instant hot-switch)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, a.t("settings.language")).FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
					if a.segBtn(c, a.t("settings.lang_en"), !a.tr.IsZH()).Clicked() {
						a.SetLanguage(i18n.LangEN)
					}
					if a.segBtn(c, a.t("settings.lang_zh"), a.tr.IsZH()).Clicked() {
						a.SetLanguage(i18n.LangZH)
					}
				})
			})

			// Device switching behavior selector (auto / current window / new window)
			switchMode := a.DeviceSwitchMode()
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, a.t("settings.device_switch")).FontSize(12.5).TextColor(p.TextSecondary).Width(130)
					ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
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
				hintKey := "settings.device_switch_hint_auto"
				switch switchMode {
				case config.DeviceSwitchCurrentWindow:
					hintKey = "settings.device_switch_hint_cur"
				case config.DeviceSwitchNewWindow:
					hintKey = "settings.device_switch_hint_new"
				}
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.Box(c).Width(130)
					ui.Text(c, a.t(hintKey)).FontSize(11).TextColor(p.TextMuted).Grow(1)
				})
			})

			// Privacy mode selector
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, a.t("settings.privacy_mode")).FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
					if a.segBtn(c, a.t("settings.local_only"), a.aiCfgDraft.PrivacyMode != "hybrid").Clicked() {
						a.aiCfgDraft.PrivacyMode = "local_only"
					}
					if a.segBtn(c, a.t("settings.hybrid"), a.aiCfgDraft.PrivacyMode == "hybrid").Clicked() {
						a.aiCfgDraft.PrivacyMode = "hybrid"
					}
				})
			})

			// Endpoint quick presets
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, a.t("settings.api_endpoint")).FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
					Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
					ui.TextInput(c, &a.aiCfgDraft.BaseURL).Grow(1).
						Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
						Placeholder("http://127.0.0.1:11434/v1")
				})
			})

			// Presets row
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Box(c).Width(130)
				if a.pillToggle(c, a.t("settings.ollama_local"), ai.IsLocalEndpoint(a.aiCfgDraft.BaseURL)).Clicked() {
					a.aiCfgDraft.Provider = "ollama"
					a.aiCfgDraft.BaseURL = "http://127.0.0.1:11434/v1"
					a.aiCfgDraft.Model = "qwen2.5:7b"
				}
				if a.pillToggle(c, a.t("settings.openai_api"), strings.Contains(a.aiCfgDraft.BaseURL, "openai.com")).Clicked() {
					a.aiCfgDraft.Provider = "openai_compatible"
					a.aiCfgDraft.BaseURL = "https://api.openai.com/v1"
					a.aiCfgDraft.Model = "gpt-4o-mini"
					a.aiCfgDraft.PrivacyMode = "hybrid"
				}
			})

			// Model input
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, a.t("settings.model")).FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
					Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
					ui.TextInput(c, &a.aiCfgDraft.Model).Grow(1).
						Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
						Placeholder("qwen2.5:7b")
				})
			})

			// Never-upload privacy fence paths
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, a.t("settings.never_upload")).FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
					Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
					ui.TextInput(c, &a.aiNeverUploadCSV).Grow(1).
						Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
						Placeholder("~/.ssh, ~/Finance, ~/Documents/Keys")
				})
			})

			// Live queue & FTS stats card
			ui.Row(c).FillWidth().Padding(10, 12).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Gap(12).Children(func() {
				q := st.Queue
				ui.Text(c, a.tf("settings.queue_stats", q.Done, q.Pending, q.Skipped, q.Failed)).
					FontSize(11.5).TextColor(p.TextMuted).Grow(1)
				scanBtn := ui.Box(c).Padding(4, 10).Radius(5).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, a.t("settings.scan_folder")).FontSize(11.5).TextColor(p.TextPrimary)
				})
				if scanBtn.Clicked() {
					dir := a.activePaneTab().Dir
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

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).Justify(ui.End).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.aiSettingsOpen = false
			}
			saveBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("settings.save")).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if saveBtn.Clicked() {
				a.saveAISettings()
			}
		})
	})
}

func (a *App) setManualCategory(t *Tab, ent provider.Entry, catID string) {
	a.markWindowInteracted()
	if err := a.eng.Store.SetManualCategory(context.Background(), string(ent.HostID), ent.Path, catID); err != nil {
		a.statusNote = a.tf("note.cat_update_failed", err.Error())
		return
	}
	_ = a.eng.Search.Reload(context.Background())
	a.refreshCategories()
	a.loadPreviewAIMeta(ent)
	a.statusNote = a.tf("note.cat_set_locked", a.categoryDisplayName(catID))
	if t != nil && t.CategoryID != "" {
		a.loadTab(t)
	}
}

func (a *App) unlockFileCategory(ent provider.Entry) {
	a.markWindowInteracted()
	if err := a.eng.Store.UnlockAIMeta(context.Background(), string(ent.HostID), ent.Path); err != nil {
		a.statusNote = a.tf("note.unlock_failed", err.Error())
		return
	}
	a.loadPreviewAIMeta(ent)
	a.statusNote = a.tf("note.unlocked_cat", ent.Name)
}

func (a *App) reclassifyFileNow(ent provider.Entry) {
	a.markWindowInteracted()
	go func() {
		_, _ = a.eng.AI.ClassifyPath(context.Background(), ent.HostID, ent.Path)
		if a.win != nil {
			a.win.Update(func() {
				a.refreshCategories()
				a.loadPreviewAIMeta(ent)
				a.statusNote = a.tf("note.classified", ent.Name)
			})
		}
	}()
	a.statusNote = a.tf("note.classifying", ent.Name)
}

func (a *App) isCurrentEntryLocked(ent provider.Entry) bool {
	if a.previewHasAI && a.previewPlan.Entry.Path == ent.Path {
		return a.previewAIMeta.IsLocked
	}
	meta, ok, _ := a.eng.Store.GetFileAIMeta(context.Background(), string(ent.HostID), ent.Path)
	return ok && meta.IsLocked
}

func (a *App) currentEntryCategoryID(ent provider.Entry) string {
	if a.previewHasAI && a.previewPlan.Entry.Path == ent.Path {
		return a.previewAIMeta.CategoryID
	}
	meta, ok, _ := a.eng.Store.GetFileAIMeta(context.Background(), string(ent.HostID), ent.Path)
	if ok {
		return meta.CategoryID
	}
	return ""
}

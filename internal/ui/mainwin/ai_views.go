package mainwin

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openOrganizeModal(t *Tab) {
	if t == nil || t.CategoryID != "" {
		return
	}
	plan, err := a.eng.AI.BuildOrganizePlan(context.Background(), t.HostID, t.Dir)
	if err != nil {
		a.statusNote = "Organize scan failed: " + err.Error()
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
		a.statusNote = fmt.Sprintf("Organized %d files (⌘Z to undo)", moved)
	} else {
		a.statusNote = "No files selected to organize"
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
	a.statusNote = "AI settings saved"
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
			return c.Name
		}
	}
	return id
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
					ui.Text(c, "Locked").FontSize(10.5).TextColor(p.TextMuted)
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
				dirName := "Folder"
				if plan != nil {
					dirName = filepath.Base(plan.RootDir)
				}
				ui.Text(c, "Organize "+dirName).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
				if plan != nil {
					ui.Text(c, plan.RootDir+" · Non-destructive preview (⌘Z undoable)").FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				}
			})
			if plan != nil && len(plan.Proposals) > 0 {
				if a.pillToggle(c, "All", selectedCount == len(plan.Proposals)).Clicked() {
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
				ui.Text(c, "No top-level files need organizing in this folder.").FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			ui.Row(c).FillWidth().Padding(8, 18, 4, 18).Children(func() {
				ui.Text(c, "ORIGINAL FILE").FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Width(240)
				ui.Text(c, "PROPOSED DESTINATION").FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Grow(1)
				ui.Text(c, "CATEGORY").FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Width(100).TextAlign(ui.End)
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
						ui.Text(c, prop.CategoryName).FontSize(10.5).TextColor(p.TextSecondary)
					})
				})
				if row.Clicked() {
					prop.Selected = !prop.Selected
				}
			}).Height(290).FillWidth().PaddingX(8).PaddingY(4)
		}

		if a.organizeErr != "" {
			ui.Box(c).Padding(4, 18).Children(func() {
				ui.Text(c, "Error: "+a.organizeErr).FontSize(11.5).TextColor(p.AccentDanger)
			})
		}

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Text(c, fmt.Sprintf("%d of %d selected", selectedCount, lenOrZero(plan))).FontSize(11.5).TextColor(p.TextMuted)
			ui.Spacer(c)
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "Cancel").FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.organizeOpen = false
			}
			confirmBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, fmt.Sprintf("Move %d Files", selectedCount)).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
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
			ui.Text(c, "AI Auto-Categorization & Privacy").FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			statusLbl := "Enabled"
			if !a.aiCfgDraft.Enabled {
				statusLbl = "Paused"
			}
			if a.pillToggle(c, statusLbl, a.aiCfgDraft.Enabled).Clicked() {
				a.aiCfgDraft.Enabled = !a.aiCfgDraft.Enabled
			}
		})

		// Body
		ui.Column(c).FillWidth().Padding(16, 18).Gap(12).Children(func() {
			// Privacy mode selector
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "Privacy Mode").FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
					if a.segBtn(c, "Local Only", a.aiCfgDraft.PrivacyMode != "hybrid").Clicked() {
						a.aiCfgDraft.PrivacyMode = "local_only"
					}
					if a.segBtn(c, "Hybrid (Local + Cloud)", a.aiCfgDraft.PrivacyMode == "hybrid").Clicked() {
						a.aiCfgDraft.PrivacyMode = "hybrid"
					}
				})
			})

			// Endpoint quick presets
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "API Endpoint").FontSize(12.5).TextColor(p.TextSecondary).Width(130)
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
				if a.pillToggle(c, "Ollama Local", ai.IsLocalEndpoint(a.aiCfgDraft.BaseURL)).Clicked() {
					a.aiCfgDraft.Provider = "ollama"
					a.aiCfgDraft.BaseURL = "http://127.0.0.1:11434/v1"
					a.aiCfgDraft.Model = "qwen2.5:7b"
				}
				if a.pillToggle(c, "OpenAI API", strings.Contains(a.aiCfgDraft.BaseURL, "openai.com")).Clicked() {
					a.aiCfgDraft.Provider = "openai_compatible"
					a.aiCfgDraft.BaseURL = "https://api.openai.com/v1"
					a.aiCfgDraft.Model = "gpt-4o-mini"
					a.aiCfgDraft.PrivacyMode = "hybrid"
				}
			})

			// Model input
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "Model").FontSize(12.5).TextColor(p.TextSecondary).Width(130)
				ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
					Background(p.BgInput).Border(1, p.BorderDefault).Radius(6).Children(func() {
					ui.TextInput(c, &a.aiCfgDraft.Model).Grow(1).
						Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
						Placeholder("qwen2.5:7b")
				})
			})

			// Never-upload privacy fence paths
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "Never Upload").FontSize(12.5).TextColor(p.TextSecondary).Width(130)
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
				ui.Text(c, fmt.Sprintf("Queue: %d done · %d pending · %d skipped · %d failed", q.Done, q.Pending, q.Skipped, q.Failed)).
					FontSize(11.5).TextColor(p.TextMuted).Grow(1)
				scanBtn := ui.Box(c).Padding(4, 10).Radius(5).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, "Scan Current Folder").FontSize(11.5).TextColor(p.TextPrimary)
				})
				if scanBtn.Clicked() {
					dir := a.activePaneTab().Dir
					go func() {
						stats := a.eng.AI.ScanContentAndEnqueue(context.Background(), []string{dir})
						a.eng.AI.ProcessBatch(context.Background(), 12)
						if a.win != nil {
							a.win.Update(func() {
								a.statusNote = fmt.Sprintf("Extracted %d files, enqueued %d AI jobs", stats.Extracted, stats.Enqueued)
								a.refreshCategories()
							})
						}
					}()
					a.statusNote = "Scanning content & classifying..."
				}
			})
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).Justify(ui.End).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "Cancel").FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.aiSettingsOpen = false
			}
			saveBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "Save Settings").FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if saveBtn.Clicked() {
				a.saveAISettings()
			}
		})
	})
}

func (a *App) setManualCategory(t *Tab, ent provider.Entry, catID string) {
	if err := a.eng.Store.SetManualCategory(context.Background(), string(ent.HostID), ent.Path, catID); err != nil {
		a.statusNote = "Category update failed: " + err.Error()
		return
	}
	_ = a.eng.Search.Reload(context.Background())
	a.refreshCategories()
	a.loadPreviewAIMeta(ent)
	a.statusNote = fmt.Sprintf("Set category '%s' (locked)", a.categoryDisplayName(catID))
	if t != nil && t.CategoryID != "" {
		a.loadTab(t)
	}
}

func (a *App) unlockFileCategory(ent provider.Entry) {
	if err := a.eng.Store.UnlockAIMeta(context.Background(), string(ent.HostID), ent.Path); err != nil {
		a.statusNote = "Unlock failed: " + err.Error()
		return
	}
	a.loadPreviewAIMeta(ent)
	a.statusNote = "Unlocked AI category for " + ent.Name
}

func (a *App) reclassifyFileNow(ent provider.Entry) {
	go func() {
		_, _ = a.eng.AI.ClassifyPath(context.Background(), ent.HostID, ent.Path)
		if a.win != nil {
			a.win.Update(func() {
				a.refreshCategories()
				a.loadPreviewAIMeta(ent)
				a.statusNote = "Classified " + ent.Name
			})
		}
	}()
	a.statusNote = "Classifying " + ent.Name + "..."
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

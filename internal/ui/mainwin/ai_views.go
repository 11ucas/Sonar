package mainwin

import (
	"context"
	"path/filepath"

	"github.com/11ucas/sonar/internal/ai"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openOrganizeModal(t *Tab) {
	if t == nil || t.CategoryID != "" || isS3Host(t.HostID) {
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

func (a *App) categoryDisplayName(id string) string {
	for _, c := range a.cats {
		if c.ID == id {
			return a.tr.CategoryName(c.ID, c.Name)
		}
	}
	return a.tr.CategoryName(id, id)
}

func (a *App) viewPreviewTabAIMetaStrip(c *ui.Context, pt *PreviewTab) {
	if pt == nil || !pt.HasAI || pt.AIMeta.CategoryID == "" {
		return
	}
	p := a.palette
	meta := pt.AIMeta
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

func (a *App) setManualCategory(t *Tab, ent provider.Entry, catID string) {
	a.markWindowInteracted()
	if err := a.eng.Store.SetManualCategory(context.Background(), string(ent.HostID), ent.Path, catID); err != nil {
		a.statusNote = a.tf("note.cat_update_failed", err.Error())
		return
	}
	if a.win != nil {
		go func() { _ = a.eng.Search.Reload(context.Background()) }()
	} else {
		_ = a.eng.Search.Reload(context.Background())
	}
	a.refreshCategories()
	a.refreshAIMetaForPath(ent)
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
	a.refreshAIMetaForPath(ent)
	a.statusNote = a.tf("note.unlocked_cat", ent.Name)
}

func (a *App) reclassifyFileNow(ent provider.Entry) {
	a.markWindowInteracted()
	go func() {
		_, _ = a.eng.AI.ClassifyPath(context.Background(), ent.HostID, ent.Path)
		if a.win != nil {
			a.win.Update(func() {
				a.refreshCategories()
				a.refreshAIMetaForPath(ent)
				a.statusNote = a.tf("note.classified", ent.Name)
			})
		}
	}()
	a.statusNote = a.tf("note.classifying", ent.Name)
}

func (a *App) isCurrentEntryLocked(ent provider.Entry) bool {
	if act := a.activePreviewTab(); act != nil && act.HasAI && act.Plan.Entry.Path == ent.Path {
		return act.AIMeta.IsLocked
	}
	meta, ok, _ := a.eng.Store.GetFileAIMeta(context.Background(), string(ent.HostID), ent.Path)
	return ok && meta.IsLocked
}

func (a *App) currentEntryCategoryID(ent provider.Entry) string {
	if act := a.activePreviewTab(); act != nil && act.HasAI && act.Plan.Entry.Path == ent.Path {
		return act.AIMeta.CategoryID
	}
	meta, ok, _ := a.eng.Store.GetFileAIMeta(context.Background(), string(ent.HostID), ent.Path)
	if ok {
		return meta.CategoryID
	}
	return ""
}

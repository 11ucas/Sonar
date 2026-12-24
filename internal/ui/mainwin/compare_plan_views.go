package mainwin

import (
	"fmt"
	"strings"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewComparePlanModal(c *ui.Context) {
	p := a.palette
	st := &a.comparePlan
	stepLabel := a.t("compare_plan.step_compare")
	switch st.Step {
	case comparePlanStepResults:
		stepLabel = a.t("compare_plan.step_results")
	case comparePlanStepPlan:
		stepLabel = a.t("compare_plan.step_plan")
	case comparePlanStepResult:
		stepLabel = a.t("compare_plan.step_result")
	}

	ui.Column(c.Key("compare-plan-modal")).Width(960).Children(func() {
		// Header
		ui.Row(c.Key("compare-plan-header")).FillWidth().Padding(13, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconArrowUpDown).Size(15, 15).TextColor(p.AccentInfo)
			})
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, a.t("compare_plan.title")).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.t("compare_plan.subtitle")).FontSize(11).TextColor(p.TextMuted).SingleLine()
			})
			ui.Spacer(c)
			a.comparePlanBadge(c, "step", a.tf("compare_plan.step_fmt", stepLabel), p.AccentInfo, p.AccentInfo.Alpha(0.12))
			a.viewModalCloseButton(c, "compare-plan-close", false, a.closeComparePlan)
		})

		switch st.Step {
		case comparePlanStepResults:
			a.viewComparePlanResults(c)
		case comparePlanStepPlan:
			a.viewComparePlanPlan(c)
		case comparePlanStepResult:
			a.viewComparePlanExecResult(c)
		default:
			a.viewComparePlanSetup(c)
		}
	})
}

func (a *App) comparePlanBadge(c *ui.Context, key, label string, fg, bg ui.Color) {
	ui.Box(c.Key("cmp-badge:"+key)).Padding(1.5, 6).Radius(5).Background(bg).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(600).TextColor(fg).SingleLine()
	})
}

func (a *App) comparePlanCheckbox(c *ui.Context, key, label string, value *bool, disabled bool) bool {
	p := a.palette
	cb := ui.CheckboxBase(c.Key("cmp-chk:"+key), value).
		AlignItems(ui.Center).Gap(7).Padding(3, 2).Radius(5).
		Cursor(ui.CursorPointer).Label(label).Disabled(disabled)
	checked := *value
	hovered := cb.Hovered() && !disabled
	boxBorder := p.BorderDefault
	if hovered {
		boxBorder = p.BorderStrong
	}
	fg := p.TextSecondary
	if checked || hovered {
		fg = p.TextPrimary
	}
	if disabled {
		fg = p.TextMuted
	}
	cb.Children(func() {
		box := ui.Box(c).Size(15, 15).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
		if checked {
			box.Background(p.TextPrimary).Children(func() {
				ui.Icon(c, theme.IconCheck).Size(10, 10).TextColor(p.BgCanvas)
			})
		} else {
			box.Background(p.BgInput).Border(1, boxBorder)
		}
		ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
	})
	return cb.Changed() && !disabled
}

func (a *App) comparePlanRowCheckbox(c *ui.Context, key string, checked, disabled bool, accessibleLabel string) bool {
	p := a.palette
	v := checked
	cb := ui.CheckboxBase(c.Key("cmp-row-chk:"+key), &v).
		Size(17, 17).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Label(accessibleLabel).Disabled(disabled)
	boxBorder := p.BorderDefault
	if cb.Hovered() && !disabled {
		boxBorder = p.BorderStrong
	}
	cb.Children(func() {
		box := ui.Box(c).Size(15, 15).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
		if checked {
			box.Background(p.TextPrimary).Children(func() {
				ui.Icon(c, theme.IconCheck).Size(10, 10).TextColor(p.BgCanvas)
			})
		} else {
			box.Background(p.BgInput).Border(1, boxBorder)
		}
	})
	return cb.Changed() && !disabled
}

func (a *App) comparePlanCard(c *ui.Context, key string) ui.Element {
	p := a.palette
	return ui.Column(c.Key(key)).Grow(1).MinWidth(0).Padding(12, 14).Gap(8).Radius(10).
		Background(p.BgCanvas).Border(1, p.BorderSubtle)
}

func (a *App) comparePlanHostSelect(c *ui.Context, key string, side int, current provider.HostID, width float32) {
	st := &a.comparePlan
	if st.SelectOpen == nil {
		st.SelectOpen = map[string]*bool{}
	}
	openPtr := st.SelectOpen[key]
	if openPtr == nil {
		openPtr = new(bool)
		st.SelectOpen[key] = openPtr
	}
	options := a.comparePlanHostOptions(current)
	opts := make([]lg.SelectOption, 0, len(options))
	for _, opt := range options {
		opts = append(opts, lg.SelectOption{Value: opt.Value, Label: opt.Label})
	}
	val := string(current)
	a.glassSelect(c, key, &val, opts, width, a.t("compare_plan.host"), nil, func(open bool) {
		*openPtr = open
	})
	if val != string(current) {
		a.comparePlanSetHost(side, provider.HostID(val))
		if a.win != nil {
			a.win.Invalidate()
		}
	}
}

func (a *App) viewComparePlanSideCard(c *ui.Context, key, titleKey string, side int) {
	p := a.palette
	st := &a.comparePlan
	card := a.comparePlanCard(c, "cmp-side:"+key)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, a.t(titleKey)).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			var sideVal comparePlanSide
			if side == 0 {
				sideVal = st.Left
			} else {
				sideVal = st.Right
			}
			if sideVal.HostID != "" {
				a.comparePlanBadge(c, "host-"+key, a.comparePlanHostName(sideVal.HostID), p.TextSecondary, p.BgSidebar)
			}
		})
		ui.Text(c, a.t("compare_plan.host")).FontSize(11).FontWeight(500).TextColor(p.TextMuted)
		if side == 0 {
			a.comparePlanHostSelect(c, "cmp-host-left", side, st.Left.HostID, 340)
		} else {
			a.comparePlanHostSelect(c, "cmp-host-right", side, st.Right.HostID, 340)
		}
		ui.Text(c, a.t("compare_plan.path")).FontSize(11).FontWeight(500).TextColor(p.TextMuted)
		oldPath := ""
		if side == 0 {
			oldPath = st.Left.Path
			field := a.glassTextField(c, "cmp-path-left", &st.Left.Path, a.t("compare_plan.path"), a.t("compare_plan.path_placeholder")).Grow(1).MinWidth(0)
			_ = field
			if st.Left.Path != oldPath {
				st.LeftErr = ""
				st.CompareErr = ""
			}
			if st.LeftErr != "" {
				ui.Text(c, st.LeftErr).FontSize(11).TextColor(p.AccentDanger)
			}
		} else {
			oldPath = st.Right.Path
			field := a.glassTextField(c, "cmp-path-right", &st.Right.Path, a.t("compare_plan.path"), a.t("compare_plan.path_placeholder")).Grow(1).MinWidth(0)
			_ = field
			if st.Right.Path != oldPath {
				st.RightErr = ""
				st.CompareErr = ""
			}
			if st.RightErr != "" {
				ui.Text(c, st.RightErr).FontSize(11).TextColor(p.AccentDanger)
			}
		}
	})
}

func (a *App) viewComparePlanSetup(c *ui.Context) {
	p := a.palette
	st := &a.comparePlan
	ui.Column(c.Key("compare-plan-setup")).FillWidth().Height(590).Children(func() {
		ui.Scroll(c.Key("cmp-setup-scroll")).FillWidth().Height(522).Children(func() {
			ui.Column(c).FillWidth().Padding(16, 20, 12, 20).Gap(12).Children(func() {
				if st.HostsErr != "" {
					ui.Box(c).FillWidth().Padding(8, 11).Radius(7).Background(p.BgSidebar).Border(1, p.AccentWarning).Children(func() {
						ui.Text(c, st.HostsErr).FontSize(11.5).TextColor(p.AccentWarning)
					})
				}
				ui.Row(c.Key("cmp-sides-row")).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
					a.viewComparePlanSideCard(c, "left", "compare_plan.left", 0)
					swap := a.glassIconButton(c, "cmp-swap", a.t("compare_plan.swap"), theme.IconArrowUpDown, 32)
					a.glassTooltip(c, swap, a.t("compare_plan.swap"))
					swap.AlignSelf(ui.Center)
					if swap.Clicked() {
						a.SwapComparePlanSides()
						if a.win != nil {
							a.win.Invalidate()
						}
					}
					a.viewComparePlanSideCard(c, "right", "compare_plan.right", 1)
				})

				ui.Column(c).FillWidth().Padding(10, 12).Gap(7).Radius(9).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
					hash := st.Hash
					if a.comparePlanCheckbox(c, "cmp-hash", a.t("compare_plan.hash"), &hash, st.Busy) {
						st.Hash = hash
					}
					ui.Text(c, a.t("compare_plan.hash_hint")).FontSize(11).TextColor(p.TextMuted)
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Icon(c, theme.IconFolder).Size(12, 12).TextColor(p.TextMuted)
						ui.Text(c, a.t("compare_plan.scope")).FontSize(11).TextColor(p.TextSecondary)
						ui.Text(c, a.tf("compare_plan.scope_fmt",
							a.comparePlanHostName(st.Left.HostID), strings.TrimSpace(st.Left.Path),
							a.comparePlanHostName(st.Right.HostID), strings.TrimSpace(st.Right.Path))).
							FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
					})
				})

				if st.CompareErr != "" {
					ui.Box(c).FillWidth().Padding(9, 12).Radius(7).Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
							ui.Icon(c, theme.IconWarning).Size(13, 13).TextColor(p.AccentDanger)
							ui.Text(c, st.CompareErr).FontSize(11.5).TextColor(p.AccentDanger).Grow(1).MinWidth(0)
						})
					})
				}
				if st.SaveNotice != "" {
					ui.Box(c).FillWidth().Padding(9, 12).Radius(7).Background(p.BgSidebar).Border(1, p.AccentSuccess).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
							ui.Icon(c, theme.IconCheck).Size(13, 13).TextColor(p.AccentSuccess)
							ui.Text(c, st.SaveNotice).FontSize(11.5).TextColor(p.AccentSuccess).Grow(1).MinWidth(0)
						})
					})
				}
				if st.Busy {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(p.AccentInfo)
						ui.Text(c, a.t("compare_plan.comparing")).FontSize(12).TextColor(p.TextSecondary)
					})
				}
			})
		})
		ui.Row(c.Key("compare-plan-setup-footer")).FillWidth().Padding(12, 20).AlignItems(ui.Center).Gap(9).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Spacer(c)
			if st.Busy {
				stop := a.glassButton(c, "cmp-cancel-compare", a.t("compare_plan.cancel"), glassControlNeutral, nil, true)
				if stop.Clicked() {
					a.cancelComparePlanCompare()
				}
			} else {
				closeBtn := a.glassButton(c, "cmp-setup-close", a.t("compare_plan.close"), glassControlNeutral, nil, true)
				if closeBtn.Clicked() {
					a.closeComparePlan()
				}
				savePlan := a.glassButton(c, "cmp-save-plan", a.t("compare_plan.save_as_plan"), glassControlNeutral, nil, true)
				if savePlan.Clicked() {
					a.openComparePlanSavePlan()
					if a.win != nil {
						a.win.Invalidate()
					}
				}
				start := a.glassPrimaryButton(c, "cmp-start", a.t("compare_plan.compare_btn"), nil, true)
				if start.Clicked() {
					a.startComparePlan()
				}
			}
		})
	})
}

func (a *App) comparePlanCategoryBadge(c *ui.Context, key string, cat compare.Category) ui.Element {
	p := a.palette
	fg := p.TextSecondary
	bg := p.BgSidebar
	switch cat {
	case compare.LeftOnly, compare.RightOnly:
		fg = p.AccentInfo
		bg = p.AccentInfo.Alpha(0.12)
	case compare.ModifiedStrong, compare.ModifiedWeak:
		fg = p.AccentWarning
		bg = p.AccentWarning.Alpha(0.13)
	case compare.Conflict:
		fg = p.AccentDanger
		bg = p.AccentDanger.Alpha(0.13)
	case compare.Identical, compare.IdenticalWeak:
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
	case compare.TypeMismatch:
		fg = p.AccentDanger
		bg = p.AccentDanger.Alpha(0.13)
	}
	keyLabel := comparePlanCategoryLabelKey(cat)
	label := string(cat)
	if keyLabel != "" {
		label = a.t(keyLabel)
	}
	return ui.Box(c.Key("cmp-cat-badge:"+key)).Padding(1.5, 6).Radius(5).Background(bg).
		Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(600).TextColor(fg).SingleLine()
	})
}

func (a *App) comparePlanConfidenceBadge(c *ui.Context, key string, item compare.Item) {
	p := a.palette
	if item.Confidence == "" {
		return
	}
	label := a.t("compare_plan.conf_weak")
	fg := p.AccentWarning
	bg := p.AccentWarning.Alpha(0.14)
	if item.Confidence == provider.HashConfidenceStrong {
		label = a.t("compare_plan.conf_strong")
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
	}
	a.comparePlanBadge(c, "conf-"+key, label, fg, bg)
}

func (a *App) comparePlanEntryMeta(ent *provider.Entry) string {
	if ent == nil {
		return a.t("compare_plan.results.missing")
	}
	if ent.IsDir {
		return a.t("compare_plan.results.dir")
	}
	meta := formatSize(ent.Size)
	if !ent.ModTime.IsZero() {
		meta += " · " + comparePlanFormatTime(ent.ModTime)
	}
	return meta
}

func (a *App) viewComparePlanResults(c *ui.Context) {
	p := a.palette
	st := &a.comparePlan
	res := st.Result
	if res == nil {
		ui.Box(c).Padding(24).Children(func() {
			ui.Text(c, a.t("compare_plan.err_no_result")).FontSize(12).TextColor(p.TextMuted)
		})
		return
	}
	visible := comparePlanVisibleItems(res, st.CategoryFilter, st.NameFilter)

	ui.Column(c.Key("compare-plan-results")).FillWidth().Height(590).Children(func() {
		ui.Column(c).FillWidth().Padding(12, 20, 8, 20).Gap(8).Children(func() {
			ui.Text(c, a.tf("compare_plan.scope_fmt",
				a.comparePlanHostName(res.Left.HostID), res.Left.Path,
				a.comparePlanHostName(res.Right.HostID), res.Right.Path)).
				FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			if len(res.Errors) > 0 {
				ui.Column(c).FillWidth().Padding(8, 10).Gap(3).Radius(7).Background(p.BgSidebar).Border(1, p.AccentWarning).Children(func() {
					ui.Text(c, a.tf("compare_plan.results.errors_title", len(res.Errors))).FontSize(11.5).FontWeight(600).TextColor(p.AccentWarning)
					ui.Text(c, a.t("compare_plan.results.errors_note")).FontSize(10.5).TextColor(p.TextMuted)
					limit := len(res.Errors)
					if limit > 4 {
						limit = 4
					}
					for i := 0; i < limit; i++ {
						issue := res.Errors[i]
						ui.Text(c, fmt.Sprintf("%s %s %s: %s", issue.Side, issue.Operation, issue.Path, issue.Message)).
							FontSize(10.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
					}
					if len(res.Errors) > limit {
						ui.Text(c, a.tf("compare_plan.results.errors_more", len(res.Errors)-limit)).FontSize(10.5).TextColor(p.TextMuted)
					}
				})
			}

			// Category summary chips (click to filter)
			filterRow := ui.Row(c.Key("cmp-filter-row")).FillWidth().AlignItems(ui.Center).Gap(5)
			filterRow.Children(func() {
				chip := func(key string, cat compare.Category, label string, count int) {
					selected := st.CategoryFilter == cat
					fg := p.TextSecondary
					bg := p.BgSidebar
					border := p.BorderSubtle
					if selected {
						fg = p.AccentInfo
						bg = p.AccentInfo.Alpha(0.14)
						border = p.AccentInfo.Alpha(0.45)
					}
					el := ui.Row(c.Key("cmp-chip:"+key)).Padding(2, 7).Radius(6).Background(bg).Border(1, border).
						Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label).Gap(4).AlignItems(ui.Center)
					el.Children(func() {
						ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(fg).SingleLine()
						ui.Text(c, fmt.Sprintf("%d", count)).FontSize(10).TextColor(fg).SingleLine()
					})
					if el.Clicked() {
						st.CategoryFilter = cat
					}
				}
				chip("all", "", a.t("compare_plan.cat_all"), res.Summary.Total)
				for _, cat := range comparePlanCategoryOrder {
					key := string(cat)
					chip(key, cat, a.t(comparePlanCategoryLabelKey(cat)), comparePlanCategoryCount(res.Summary, cat))
				}
			})

			ui.Row(c.Key("cmp-filter-tools")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				a.glassSearchField(c, "cmp-name-filter", &st.NameFilter, a.t("compare_plan.results.search_placeholder"), a.t("compare_plan.results.search_placeholder")).Width(230)
				selAll := a.glassButton(c, "cmp-select-visible", a.t("compare_plan.results.select_all"), glassControlNeutral, nil, true)
				if selAll.Clicked() {
					a.comparePlanSelectVisible(true)
				}
				clear := a.glassButton(c, "cmp-clear-visible", a.t("compare_plan.results.clear"), glassControlNeutral, nil, true)
				if clear.Clicked() {
					a.comparePlanSelectVisible(false)
				}
				ui.Spacer(c)
				ui.Text(c, a.tf("compare_plan.results.selected", a.comparePlanSelectedItemCount())).FontSize(11.5).TextColor(p.TextSecondary)
			})
		})

		ui.Scroll(c.Key("cmp-results-scroll")).FillWidth().Height(388).Children(func() {
			ui.Column(c).FillWidth().Padding(2, 20, 8, 20).Gap(3).Children(func() {
				if len(visible) == 0 {
					ui.Box(c).FillWidth().Padding(26).AlignItems(ui.Center).Children(func() {
						msg := a.t("compare_plan.results.no_match")
						if len(res.Items) == 0 {
							msg = a.t("compare_plan.results.empty")
						}
						ui.Text(c, msg).FontSize(12).TextColor(p.TextMuted)
					})
					return
				}
				for i, item := range visible {
					rowKey := fmt.Sprintf("%d:%s", i, item.RelPath)
					row := ui.Column(c.Key("cmp-result-row:"+rowKey)).FillWidth().Padding(6, 8).Gap(3).Radius(7).
						Background(p.BgCanvas).Border(1, p.BorderSubtle)
					row.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							checked := st.SelectedCompare[item.RelPath]
							if a.comparePlanRowCheckbox(c, rowKey, checked, false, item.RelPath) {
								a.comparePlanToggleItem(item.RelPath, !checked)
							}
							a.comparePlanCategoryBadge(c, rowKey, item.Category)
							ui.Text(c, item.RelPath).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).
								SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
							a.comparePlanConfidenceBadge(c, rowKey, item)
						})
						meta := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 22, 0, 0)
						meta.Children(func() {
							ui.Text(c, a.tf("compare_plan.results.item_left", a.comparePlanEntryMeta(item.Left))).
								FontSize(10.5).TextColor(p.TextMuted).SingleLine()
							ui.Text(c, a.tf("compare_plan.results.item_right", a.comparePlanEntryMeta(item.Right))).
								FontSize(10.5).TextColor(p.TextMuted).SingleLine()
						})
						if item.Confidence == provider.HashConfidenceWeak && strings.TrimSpace(item.Reason) != "" {
							ui.Text(c, a.tf("compare_plan.results.weak_reason", item.Reason)).
								FontSize(10.5).TextColor(p.AccentWarning).Padding(0, 22, 0, 0)
						}
					})
				}
			})
		})

		ui.Row(c.Key("cmp-results-footer")).FillWidth().Padding(12, 20).AlignItems(ui.Center).Gap(9).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			if st.PlanErr != "" {
				ui.Text(c, st.PlanErr).FontSize(11.5).TextColor(p.AccentDanger).Grow(1).MinWidth(0)
			} else {
				ui.Spacer(c)
			}
			back := a.glassButton(c, "cmp-results-back", a.t("compare_plan.back"), glassControlNeutral, nil, true)
			if back.Clicked() {
				st.Step = comparePlanStepSetup
				st.PlanErr = ""
			}
			gen := a.glassPrimaryButton(c, "cmp-generate-plan", a.t("compare_plan.results.generate_plan"), nil, true).
				Disabled(a.comparePlanSelectedItemCount() == 0)
			if gen.Clicked() && a.comparePlanSelectedItemCount() > 0 {
				a.comparePlanGeneratePlan()
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		})
	})
}

func (a *App) comparePlanBlockExplanation(act apply.Action) string {
	switch comparePlanBlockedReasonKey(act) {
	case "compare_plan.plan.block_type_mismatch":
		return a.t("compare_plan.plan.block_type_mismatch")
	case "compare_plan.plan.block_conflict_weak":
		return a.t("compare_plan.plan.block_conflict") + " " + a.t("compare_plan.plan.block_weak")
	case "compare_plan.plan.block_conflict":
		return a.t("compare_plan.plan.block_conflict")
	case "compare_plan.plan.block_weak":
		return a.t("compare_plan.plan.block_weak")
	}
	if act.Blocked && act.BlockReason != "" {
		return a.tf("compare_plan.plan.block_generic", act.BlockReason)
	}
	return ""
}

func (a *App) viewComparePlanPlan(c *ui.Context) {
	p := a.palette
	st := &a.comparePlan
	plan := st.Plan
	if plan == nil {
		ui.Box(c).Padding(24).Children(func() {
			ui.Text(c, a.t("compare_plan.err_no_result")).FontSize(12).TextColor(p.TextMuted)
		})
		return
	}
	ui.Column(c.Key("compare-plan-plan")).FillWidth().Height(590).Children(func() {
		ui.Column(c).FillWidth().Padding(12, 20, 8, 20).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Text(c, a.t("compare_plan.plan.direction")).FontSize(11.5).FontWeight(600).TextColor(p.TextSecondary)
				dirSelected := 0
				if st.Direction == apply.RightToLeft {
					dirSelected = 1
				}
				prevDir := dirSelected
				labels := []string{a.t("compare_plan.plan.dir_lr"), a.t("compare_plan.plan.dir_rl")}
				seg := a.glassSegmentedEl(c, "cmp-direction", &dirSelected, labels, a.t("compare_plan.plan.direction"))
				if st.ExecBusy {
					seg.Disabled(true)
				}
				if dirSelected != prevDir {
					if dirSelected == 1 {
						a.comparePlanSetDirection(apply.RightToLeft)
					} else {
						a.comparePlanSetDirection(apply.LeftToRight)
					}
				}
				ui.Spacer(c)
				ui.Text(c, a.tf("compare_plan.scope_fmt",
					a.comparePlanHostName(plan.Left.HostID), plan.Left.Path,
					a.comparePlanHostName(plan.Right.HostID), plan.Right.Path)).
					FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Width(380)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				del := st.DeleteExtras
				if a.comparePlanCheckbox(c, "cmp-delete-extras", a.t("compare_plan.plan.delete_extras"), &del, st.ExecBusy) {
					st.DeleteExtras = del
					st.ExecResult = nil
					st.ExecErr = ""
					a.comparePlanRebuildPlan()
				}
				ui.Text(c, a.t("compare_plan.plan.delete_extras_hint")).FontSize(10.5).TextColor(p.TextMuted).Grow(1).MinWidth(0)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				weak := st.AllowWeak
				if a.comparePlanCheckbox(c, "cmp-allow-weak", a.t("compare_plan.plan.allow_weak"), &weak, st.ExecBusy) {
					a.comparePlanRequestAllow("weak")
				}
				conf := st.AllowConflicts
				if a.comparePlanCheckbox(c, "cmp-allow-conflicts", a.t("compare_plan.plan.allow_conflicts"), &conf, st.ExecBusy) {
					a.comparePlanRequestAllow("conflicts")
				}
				ui.Spacer(c)
				ui.Text(c, a.tf("compare_plan.plan.summary_fmt",
					plan.Summary.Copy, plan.Summary.Delete, plan.Summary.Skip, plan.Summary.Blocked)).
					FontSize(11).TextColor(p.TextSecondary)
				ui.Text(c, a.tf("compare_plan.plan.summary_extra", plan.Summary.Weak, plan.Summary.Conflict)).
					FontSize(11).TextColor(p.TextMuted)
			})

			if plan.Summary.Blocked > 0 {
				ui.Box(c).FillWidth().Padding(7, 10).Radius(7).Background(p.AccentWarning.Alpha(0.10)).
					Border(1, p.AccentWarning.Alpha(0.45)).Children(func() {
					ui.Text(c, a.tf("compare_plan.plan.blocked_banner", plan.Summary.Blocked)).
						FontSize(11).TextColor(p.AccentWarning)
				})
			}

			if st.ConfirmAllow == "weak" || st.ConfirmAllow == "conflicts" {
				kind := st.ConfirmAllow
				title := a.t("compare_plan.plan.allow_weak_confirm_title")
				descKey := "compare_plan.plan.allow_weak_confirm_desc"
				if kind == "conflicts" {
					title = a.t("compare_plan.plan.allow_conflicts_confirm_title")
					descKey = "compare_plan.plan.allow_conflicts_confirm_desc"
				}
				count := a.comparePlanAllowCandidateCount(kind)
				ui.Column(c.Key("cmp-confirm-allow")).FillWidth().Padding(9, 12).Gap(7).Radius(8).
					Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
						ui.Icon(c, theme.IconWarning).Size(14, 14).TextColor(p.AccentDanger)
						ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
					})
					ui.Text(c, a.tf(descKey, count)).FontSize(11).TextColor(p.TextSecondary)
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Spacer(c)
						cancel := a.glassButton(c, "cmp-confirm-allow-cancel", a.t("dialog.cancel"), glassControlNeutral, nil, true)
						if cancel.Clicked() {
							a.comparePlanConfirmAllow(false)
						}
						confirm := a.glassButton(c, "cmp-confirm-allow-yes", a.t("compare_plan.plan.confirm_allow"), glassControlDanger, nil, true)
						if confirm.Clicked() {
							a.comparePlanConfirmAllow(true)
							if a.win != nil {
								a.win.Invalidate()
							}
						}
					})
				})
			}
			if st.PlanErr != "" {
				ui.Text(c, st.PlanErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
			if st.ExecErr != "" {
				ui.Text(c, st.ExecErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
			if st.ExecBusy {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(p.AccentInfo)
					ui.Text(c, a.t("compare_plan.plan.executing")).FontSize(11.5).TextColor(p.TextSecondary)
				})
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				selAll := a.glassButton(c, "cmp-plan-select-all", a.t("compare_plan.plan.select_all"), glassControlNeutral, nil, true).Disabled(st.ExecBusy)
				if selAll.Clicked() && !st.ExecBusy {
					a.comparePlanSelectAllActions(true)
				}
				clear := a.glassButton(c, "cmp-plan-clear", a.t("compare_plan.results.clear"), glassControlNeutral, nil, true).Disabled(st.ExecBusy)
				if clear.Clicked() && !st.ExecBusy {
					a.comparePlanSelectAllActions(false)
				}
				ui.Spacer(c)
				ui.Text(c, a.tf("compare_plan.plan.selected", a.comparePlanSelectedActionCount(), len(plan.Actions))).
					FontSize(11.5).TextColor(p.TextSecondary)
			})
		})

		ui.Scroll(c.Key("cmp-plan-scroll")).FillWidth().Height(338).Children(func() {
			ui.Column(c).FillWidth().Padding(2, 20, 8, 20).Gap(3).Children(func() {
				for i, act := range plan.Actions {
					rowKey := fmt.Sprintf("%d:%s", i, act.ID)
					executable := comparePlanActionExecutable(act)
					row := ui.Column(c.Key("cmp-plan-row:"+rowKey)).FillWidth().Padding(6, 8).Gap(3).Radius(7).
						Background(p.BgCanvas).Border(1, p.BorderSubtle)
					row.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							checked := executable && st.PlanSelected[act.ID]
							if a.comparePlanRowCheckbox(c, rowKey, checked, !executable || st.ExecBusy, act.RelPath) {
								a.comparePlanToggleAction(act.ID, !checked)
							}
							kindFg := p.AccentInfo
							kindBg := p.AccentInfo.Alpha(0.12)
							if act.Kind == apply.ActionDelete {
								kindFg = p.AccentDanger
								kindBg = p.AccentDanger.Alpha(0.12)
							} else if act.Kind == apply.ActionSkip {
								kindFg = p.TextMuted
								kindBg = p.BgSidebar
							}
							a.comparePlanBadge(c, "kind-"+rowKey, a.t(comparePlanActionKindKey(act.Kind)), kindFg, kindBg)
							ui.Text(c, act.RelPath).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).
								SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
							if act.Weak {
								a.comparePlanBadge(c, "weak-"+rowKey, a.t("compare_plan.plan.weak_badge"), p.AccentWarning, p.AccentWarning.Alpha(0.14))
							}
							if act.Conflict {
								a.comparePlanBadge(c, "conflict-"+rowKey, a.t("compare_plan.plan.conflict_badge"), p.AccentDanger, p.AccentDanger.Alpha(0.13))
							}
							if act.Blocked {
								a.comparePlanBadge(c, "blocked-"+rowKey, a.t("compare_plan.plan.blocked_badge"), p.AccentDanger, p.AccentDanger.Alpha(0.13))
							}
						})
						if strings.TrimSpace(act.Reason) != "" && !act.Blocked {
							ui.Text(c, act.Reason).FontSize(10.5).TextColor(p.TextMuted).Padding(0, 22, 0, 0)
						}
						if act.Blocked {
							explanation := a.comparePlanBlockExplanation(act)
							ui.Text(c, explanation).FontSize(10.5).TextColor(p.AccentDanger).Padding(0, 22, 0, 0)
						}
					})
				}
			})
		})

		ui.Row(c.Key("cmp-plan-footer")).FillWidth().Padding(12, 20).AlignItems(ui.Center).Gap(9).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Spacer(c)
			if st.ExecBusy {
				stop := a.glassButton(c, "cmp-stop-apply", a.t("compare_plan.plan.cancel_exec"), glassControlNeutral, nil, true)
				if stop.Clicked() {
					a.cancelComparePlanApply()
				}
				return
			}
			back := a.glassButton(c, "cmp-plan-back", a.t("compare_plan.back"), glassControlNeutral, nil, true)
			if back.Clicked() {
				st.Step = comparePlanStepResults
				st.PlanErr = ""
				st.ExecErr = ""
				st.ConfirmAllow = ""
			}
			closeBtn := a.glassButton(c, "cmp-plan-close", a.t("compare_plan.close"), glassControlNeutral, nil, true)
			if closeBtn.Clicked() {
				a.closeComparePlan()
			}
			savePlan := a.glassButton(c, "cmp-plan-save-plan", a.t("compare_plan.save_as_plan"), glassControlNeutral, nil, true)
			if savePlan.Clicked() {
				a.openComparePlanSavePlan()
				if a.win != nil {
					a.win.Invalidate()
				}
			}
			selected := a.comparePlanSelectedActionCount()
			exec := a.glassPrimaryButton(c, "cmp-plan-execute", a.t("compare_plan.plan.execute"), nil, true).Disabled(selected == 0)
			if exec.Clicked() && selected > 0 {
				a.startComparePlanApply()
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		})
	})
}

func (a *App) comparePlanActionStatusBadge(c *ui.Context, key string, status apply.ActionStatus) {
	p := a.palette
	label := a.t(comparePlanStatusKey(status))
	fg := p.TextSecondary
	bg := p.BgSidebar
	switch status {
	case apply.StatusSuccess:
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
	case apply.StatusConflict:
		fg = p.AccentWarning
		bg = p.AccentWarning.Alpha(0.13)
	case apply.StatusFailed:
		fg = p.AccentDanger
		bg = p.AccentDanger.Alpha(0.13)
	case apply.StatusCanceled:
		fg = p.TextMuted
		bg = p.BgSidebar
	}
	a.comparePlanBadge(c, key, label, fg, bg)
}

func (a *App) viewComparePlanExecResult(c *ui.Context) {
	p := a.palette
	st := &a.comparePlan
	res := st.ExecResult
	if res == nil {
		ui.Box(c).Padding(24).Children(func() {
			ui.Text(c, a.t("compare_plan.result.no_changes")).FontSize(12).TextColor(p.TextMuted)
		})
		return
	}
	statusFg := p.AccentSuccess
	statusBg := p.AccentSuccess.Alpha(0.12)
	switch res.Status {
	case apply.BatchFailed:
		statusFg = p.AccentDanger
		statusBg = p.AccentDanger.Alpha(0.13)
	case apply.BatchPartial:
		statusFg = p.AccentWarning
		statusBg = p.AccentWarning.Alpha(0.13)
	case apply.BatchCanceled:
		statusFg = p.TextMuted
		statusBg = p.BgSidebar
	}
	failedCount := comparePlanFailedActionCount(res)

	ui.Column(c.Key("compare-plan-result")).FillWidth().Height(590).Children(func() {
		ui.Column(c).FillWidth().Padding(12, 20, 8, 20).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(9).Children(func() {
				a.comparePlanBadge(c, "batch-status", a.t(comparePlanBatchStatusKey(res.Status)), statusFg, statusBg)
				if res.BatchID != "" {
					ui.Text(c, a.tf("compare_plan.result.batch", res.BatchID, res.Status)).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				}
				ui.Spacer(c)
				ui.Text(c, a.tf("compare_plan.result.summary_fmt",
					res.Summary.Success, res.Summary.Skipped, res.Summary.Conflict, res.Summary.Failed, res.Summary.Canceled)).
					FontSize(11).TextColor(p.TextSecondary)
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Text(c, a.tf("compare_plan.result.bytes", comparePlanFormatSize(res.Summary.BytesCopied))).
					FontSize(11).TextColor(p.TextSecondary)
				ui.Text(c, a.tf("compare_plan.result.logged", res.Summary.Logged, res.Summary.Undoable)).
					FontSize(11).TextColor(p.TextSecondary)
			})
			if st.ExecErr != "" {
				ui.Text(c, st.ExecErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
			if st.ExecBusy {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(p.AccentInfo)
					ui.Text(c, a.t("compare_plan.result.retry_executing")).FontSize(11.5).TextColor(p.TextSecondary)
				})
			}
		})

		ui.Scroll(c.Key("cmp-result-scroll")).FillWidth().Height(430).Children(func() {
			ui.Column(c).FillWidth().Padding(2, 20, 8, 20).Gap(3).Children(func() {
				if len(res.Actions) == 0 {
					ui.Box(c).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.t("compare_plan.result.no_changes")).FontSize(12).TextColor(p.TextMuted)
					})
					return
				}
				for i, r := range res.Actions {
					rowKey := fmt.Sprintf("%d:%s", i, r.Action.ID)
					row := ui.Column(c.Key("cmp-exec-row:"+rowKey)).FillWidth().Padding(6, 8).Gap(3).Radius(7).
						Background(p.BgCanvas).Border(1, p.BorderSubtle)
					row.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							a.comparePlanActionStatusBadge(c, "status-"+rowKey, r.Status)
							kindFg := p.TextSecondary
							if r.Action.Kind == apply.ActionDelete {
								kindFg = p.AccentDanger
							}
							ui.Text(c, a.t(comparePlanActionKindKey(r.Action.Kind))).FontSize(10.5).FontWeight(600).TextColor(kindFg)
							ui.Text(c, r.Action.RelPath).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).
								SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
							if r.Attempts > 0 {
								ui.Text(c, a.tf("compare_plan.result.attempts", r.Attempts)).FontSize(10.5).TextColor(p.TextMuted)
							}
							if r.ChecksumVerified {
								a.comparePlanBadge(c, "checksum-"+rowKey, a.t("compare_plan.result.checksum_ok"), p.AccentSuccess, p.AccentSuccess.Alpha(0.12))
							}
						})
						details := ui.Column(c).FillWidth().Padding(0, 4, 0, 0).Gap(2)
						details.Children(func() {
							if r.Reason != "" {
								ui.Text(c, a.tf("compare_plan.result.error_reason", r.Reason)).FontSize(10.5).TextColor(p.TextSecondary)
							}
							if r.Error != "" {
								ui.Text(c, a.tf("compare_plan.result.error_msg", r.Error)).FontSize(10.5).TextColor(p.AccentDanger)
							}
							metaParts := make([]string, 0, 4)
							if r.OperationID > 0 {
								metaParts = append(metaParts, a.tf("compare_plan.result.operation_id", r.OperationID))
							}
							if r.Undoable {
								metaParts = append(metaParts, a.t("compare_plan.result.undo_available"))
							} else if r.Status == apply.StatusSuccess {
								metaParts = append(metaParts, a.t("compare_plan.result.undo_unreversible"))
							}
							if len(metaParts) > 0 {
								ui.Text(c, strings.Join(metaParts, " · ")).FontSize(10.5).TextColor(p.TextMuted)
							}
							if r.Backup != nil && r.Backup.BackupPath != "" {
								ui.Text(c, a.tf("compare_plan.result.backup", r.Backup.BackupPath)).
									FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
							}
							if r.LogError != "" {
								ui.Text(c, a.tf("compare_plan.result.log_error", r.LogError)).FontSize(10.5).TextColor(p.AccentDanger)
							}
						})
					})
				}
			})
		})

		ui.Row(c.Key("cmp-result-footer")).FillWidth().Padding(12, 20).AlignItems(ui.Center).Gap(9).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Spacer(c)
			if st.ExecBusy {
				stop := a.glassButton(c, "cmp-stop-retry", a.t("compare_plan.plan.cancel_exec"), glassControlNeutral, nil, true)
				if stop.Clicked() {
					a.cancelComparePlanApply()
				}
				return
			}
			back := a.glassButton(c, "cmp-result-back", a.t("compare_plan.result.back_to_plan"), glassControlNeutral, nil, true)
			if back.Clicked() {
				if st.Plan != nil {
					st.Step = comparePlanStepPlan
				} else {
					st.Step = comparePlanStepResults
				}
				st.ExecErr = ""
			}
			if failedCount > 0 {
				retry := a.glassButton(c, "cmp-result-retry", a.tf("compare_plan.result.retry_failed", failedCount), glassControlNeutral, theme.IconRefresh, true)
				if retry.Clicked() {
					a.retryComparePlanFailures()
					if a.win != nil {
						a.win.Invalidate()
					}
				}
			}
			closeBtn := a.glassPrimaryButton(c, "cmp-result-close", a.t("compare_plan.close"), nil, true)
			if closeBtn.Clicked() {
				a.closeComparePlan()
			}
		})
	})
}

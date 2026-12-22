package mainwin

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var syncSizeOpOptions = []syncSelectOption{
	{Value: sonarsync.SizeGE, Label: "≥"},
	{Value: sonarsync.SizeGT, Label: ">"},
	{Value: sonarsync.SizeLE, Label: "≤"},
	{Value: sonarsync.SizeLT, Label: "<"},
}

var syncSizeUnitOptions = []syncSelectOption{
	{Value: "KB", Label: "KB"},
	{Value: "MB", Label: "MB"},
	{Value: "GB", Label: "GB"},
}

func syncRuleToDraft(r sonarsync.Rule) syncRuleDraft {
	switch r.Type {
	case sonarsync.RuleGlob:
		return syncRuleDraft{Type: r.Type, Pattern: r.Pattern}
	case sonarsync.RuleSuffix:
		return syncRuleDraft{Type: r.Type, Suffix: r.Suffix}
	case sonarsync.RuleSize:
		unit := r.Unit
		if unit == "" {
			unit = "MB"
		}
		return syncRuleDraft{Type: r.Type, Op: r.Op, Value: strconv.FormatFloat(r.Value, 'f', -1, 64), Unit: unit}
	}
	return syncRuleDraft{Type: r.Type}
}

func syncRulesToDraft(in []sonarsync.Rule) []syncRuleDraft {
	if len(in) == 0 {
		return nil
	}
	out := make([]syncRuleDraft, 0, len(in))
	for _, r := range in {
		out = append(out, syncRuleToDraft(r))
	}
	return out
}

func syncDraftRuleToRule(d syncRuleDraft) (sonarsync.Rule, error) {
	switch d.Type {
	case sonarsync.RuleGlob:
		return sonarsync.Rule{Type: sonarsync.RuleGlob, Pattern: d.Pattern}, nil
	case sonarsync.RuleSuffix:
		return sonarsync.Rule{Type: sonarsync.RuleSuffix, Suffix: d.Suffix}, nil
	case sonarsync.RuleSize:
		txt := strings.TrimSpace(d.Value)
		v, err := strconv.ParseFloat(txt, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return sonarsync.Rule{}, fmt.Errorf("invalid size")
		}
		unit := d.Unit
		if unit == "" {
			unit = "MB"
		}
		op := d.Op
		if op == "" {
			op = sonarsync.SizeGE
		}
		return sonarsync.Rule{Type: sonarsync.RuleSize, Op: op, Value: v, Unit: unit}, nil
	}
	return sonarsync.Rule{}, fmt.Errorf("unknown rule type")
}

func (a *App) openSyncNewModal() {
	a.syncEditID = ""
	a.syncDraft = syncDraftState{Mode: sonarsync.ModeRealtime, DailyTime: "02:00"}
	a.syncDraftErr = ""
	a.syncRulePicker = ""
	a.syncSelectOpen = map[string]*bool{}
	a.syncDeviceSelectOpen = false
	a.syncEditOpen = true
}

// connectSyncTargetAsync establishes an on-demand connection to an offline
// sync target (S3, SSH, Sonar Connect) and optionally runs onConnected after
// the provider becomes online.
func (a *App) syncTargetConnectingFor(hostID provider.HostID) bool {
	a.syncTargetConnectingMu.Lock()
	defer a.syncTargetConnectingMu.Unlock()
	return a.syncTargetConnecting[hostID]
}

func (a *App) beginSyncTargetConnect(hostID provider.HostID) bool {
	a.syncTargetConnectingMu.Lock()
	defer a.syncTargetConnectingMu.Unlock()
	if a.syncTargetConnecting == nil {
		a.syncTargetConnecting = map[provider.HostID]bool{}
	}
	if a.syncTargetConnecting[hostID] {
		return false
	}
	a.syncTargetConnecting[hostID] = true
	return true
}

func (a *App) finishSyncTargetConnect(hostID provider.HostID) {
	a.syncTargetConnectingMu.Lock()
	delete(a.syncTargetConnecting, hostID)
	a.syncTargetConnectingMu.Unlock()
}

func (a *App) connectSyncTargetAsync(hostID provider.HostID, onConnected func()) {
	if a == nil || hostID == "" || a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok || prov == nil || prov.Online() {
		return
	}
	if _, ok := prov.(provider.Connector); !ok {
		return
	}
	if !a.beginSyncTargetConnect(hostID) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := provider.EnsureOnline(ctx, prov)
		finish := func() {
			a.finishSyncTargetConnect(hostID)
			if err == nil && onConnected != nil && a.syncEditOpen && provider.HostID(a.syncDraft.TargetHostID) == hostID {
				onConnected()
			}
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) syncTargetConnectable(hostID provider.HostID) bool {
	if a.eng == nil || a.eng.Registry == nil || hostID == "" {
		return false
	}
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok || prov == nil {
		return false
	}
	_, ok = prov.(provider.Connector)
	return ok
}

func (a *App) openSyncEditModal(id string) {
	m := a.syncManager()
	if m == nil {
		return
	}
	var found *sonarsync.ConfigView
	views := m.Configs()
	for i := range views {
		if views[i].ID == id {
			v := views[i]
			found = &v
			break
		}
	}
	if found == nil {
		return
	}
	cfg := found.Config
	targetName := found.TargetHostName
	if targetName == "" {
		targetName = cfg.TargetHostName
	}
	targetDisp := found.TargetDisplayPath
	if targetDisp == "" {
		targetDisp = cfg.TargetDisplayPath
	}
	a.syncEditID = id
	a.syncDraft = syncDraftState{
		SourcePath: cfg.SourcePath, TargetHostID: string(cfg.TargetHostID),
		TargetHostName: targetName, TargetKind: found.TargetKind,
		TargetPath: cfg.TargetPath, TargetDisplayPath: targetDisp,
		Mode: cfg.Mode, DailyTime: cfg.DailyTime,
		Match: syncRulesToDraft(cfg.Match), Ignore: syncRulesToDraft(cfg.Ignore),
	}
	if a.syncDraft.TargetKind == "" {
		a.syncDraft.TargetKind = cfg.TargetKind
	}
	if a.syncDraft.DailyTime == "" {
		a.syncDraft.DailyTime = "02:00"
	}
	if a.syncDraft.Mode == "" {
		a.syncDraft.Mode = sonarsync.ModeRealtime
	}
	a.syncDraftErr = ""
	a.syncRulePicker = ""
	a.syncSelectOpen = map[string]*bool{}
	a.syncDeviceSelectOpen = false
	a.syncEditOpen = true
	a.connectSyncTargetAsync(provider.HostID(a.syncDraft.TargetHostID), nil)
}

func (a *App) closeSyncEditModal() {
	a.syncEditOpen = false
	a.syncEditID = ""
	a.syncDraftErr = ""
	a.syncRulePicker = ""
	a.syncDeviceSelectOpen = false
	a.closeSyncFolderPicker()
}

func (a *App) pickSyncSourceFolder() {
	defaultDir := a.syncDraft.SourcePath
	if defaultDir == "" {
		if t := a.curTab(); t != nil && t.HostID == provider.LocalHostID && t.Dir != "" {
			defaultDir = t.Dir
		} else {
			defaultDir = a.homeDir
		}
	}
	if a.pickSyncSourceDirFn != nil {
		if picked, ok := a.pickSyncSourceDirFn(defaultDir); ok && strings.TrimSpace(picked) != "" {
			a.syncDraft.SourcePath = picked
			a.syncDraftErr = ""
		}
		return
	}
	if a.win == nil {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            a.win,
		Title:             a.t("sync.source_picker_title"),
		DefaultPath:       defaultDir,
		Directory:         true,
		CreateDirectories: false,
	})
	if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		return
	}
	a.syncDraft.SourcePath = paths[0]
	a.syncDraftErr = ""
}

func (a *App) saveSyncEdit() {
	m := a.syncManager()
	if m == nil {
		a.syncDraftErr = a.t("sync.err.generic")
		return
	}
	draft := a.syncDraft
	match := make([]sonarsync.Rule, 0, len(draft.Match))
	for _, d := range draft.Match {
		r, err := syncDraftRuleToRule(d)
		if err != nil {
			a.syncDraftErr = a.t("sync.err.invalid_rule") + "：" + a.t("sync.rule_size_invalid")
			return
		}
		match = append(match, r)
	}
	ignore := make([]sonarsync.Rule, 0, len(draft.Ignore))
	for _, d := range draft.Ignore {
		r, err := syncDraftRuleToRule(d)
		if err != nil {
			a.syncDraftErr = a.t("sync.err.invalid_rule") + "：" + a.t("sync.rule_size_invalid")
			return
		}
		ignore = append(ignore, r)
	}
	in := sonarsync.ConfigInput{
		SourcePath: draft.SourcePath, TargetHostID: provider.HostID(draft.TargetHostID),
		TargetPath: draft.TargetPath, Match: match, Ignore: ignore,
		Mode: draft.Mode, DailyTime: draft.DailyTime,
	}
	var err error
	if a.syncEditID == "" {
		_, err = m.CreateConfig(context.Background(), in)
	} else {
		_, err = m.UpdateConfig(context.Background(), a.syncEditID, in)
	}
	if err != nil {
		a.syncDraftErr = a.syncErrText(err)
		return
	}
	a.closeSyncEditModal()
}

func (a *App) syncInputFrame(c *ui.Context, key string, value *string, placeholder string, width float32) ui.Element {
	p := a.palette
	frame := ui.Row(c.Key(key+"-frame")).Height(28).PaddingX(8).AlignItems(ui.Center).
		Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
	if width > 0 {
		frame.Width(width)
	} else {
		frame.Grow(1).MinWidth(0)
	}
	frame.Children(func() {
		a.styledTextInput(c, value).Placeholder(placeholder)
	})
	a.highlightFocusedInputFrame(frame)
	return frame
}

func (a *App) syncSecondaryButton(c *ui.Context, key, label string, disabled bool, onClick func()) ui.Element {
	p := a.palette
	btn := ui.Row(c.Key(key)).Height(30).PaddingX(11).AlignItems(ui.Center).Justify(ui.Center).
		Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).
		Role(ui.RoleButton).Label(label)
	if disabled {
		btn.Opacity(0.45)
	} else {
		btn.Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(p.BgHover).Border(1, p.BorderStrong)
		}
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
	})
	if !disabled && btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

func (a *App) viewSyncEditModal(c *ui.Context) {
	p := a.palette
	title := a.t("sync.modal_new_title")
	if a.syncEditID != "" {
		title = a.t("sync.modal_edit_title")
	}
	draft := &a.syncDraft

	ui.Column(c.Key("sync-edit-modal")).Width(640).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(13, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, syncFeatureIcon()).Size(14, 14).TextColor(p.AccentSuccess)
			})
			ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			a.viewModalCloseButton(c, "sync-edit-close", false, a.closeSyncEditModal)
		})

		// Body
		ui.Scroll(c.Key("sync-edit-scroll")).Height(565).Children(func() {
			ui.Column(c).FillWidth().Padding(13, 20, 12, 20).Gap(13).Children(func() {
				// 1. Source folder
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, a.t("sync.field_source")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary)
					srcRow := ui.Row(c.Key("sync-source-row")).FillWidth().Height(36).PaddingX(9).Gap(8).
						AlignItems(ui.Center).Radius(8).Background(p.BgCanvas).Border(1, p.BorderSubtle)
					srcRow.Children(func() {
						ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(p.TextSecondary)
						if draft.SourcePath != "" {
							ui.Text(c, a.compactLocalPath(draft.SourcePath)).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
						} else {
							ui.Text(c, a.t("sync.source_placeholder")).FontSize(12.5).TextColor(p.TextMuted).SingleLine().Grow(1).MinWidth(0)
						}
						label := a.t("sync.choose_folder")
						if draft.SourcePath != "" {
							label = a.t("sync.change_folder")
						}
						a.syncSecondaryButton(c, "sync-source-choose", label, false, a.pickSyncSourceFolder)
					})
				})

				// 2. Target device + folder
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, a.t("sync.field_target_device")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary)
					targets := map[provider.HostID]provider.HostInfo{}
					var options []syncSelectOption
					if m := a.syncManager(); m != nil {
						for _, h := range m.ListTargets() {
							targets[h.ID] = h
							label := h.Name
							if h.Badge != "" {
								label += " (" + h.Badge + ")"
							}
							options = append(options, syncSelectOption{Value: string(h.ID), Label: label})
						}
					}
					if draft.TargetHostID != "" {
						if _, ok := targets[provider.HostID(draft.TargetHostID)]; !ok {
							name := draft.TargetHostName
							if name == "" {
								name = draft.TargetHostID
							}
							options = append(options, syncSelectOption{Value: draft.TargetHostID, Label: a.tf("sync.target_unavailable_option", name)})
						}
					}
					if len(options) == 0 {
						ui.Text(c, a.t("sync.no_targets")).FontSize(12).TextColor(p.TextMuted)
					} else {
						if next, changed := a.activeSyncSelect(c, "sync-target-device", draft.TargetHostID, options, 300); changed && next != draft.TargetHostID {
							draft.TargetHostID = next
							draft.TargetPath = ""
							draft.TargetDisplayPath = ""
							draft.TargetHostName = ""
							draft.TargetKind = ""
							if h, ok := targets[provider.HostID(next)]; ok {
								draft.TargetHostName = h.Name
								draft.TargetKind = h.Kind
							} else if a.eng != nil && a.eng.Registry != nil {
								if prov, ok := a.eng.Registry.Get(provider.HostID(next)); ok {
									draft.TargetHostName = prov.DisplayName()
									draft.TargetKind = prov.Kind()
								}
							}
							a.syncDraftErr = ""
							a.closeSyncFolderPicker()
							a.syncSelectOpen["sync-target-device"] = new(bool)
							a.connectSyncTargetAsync(provider.HostID(next), nil)
						}
					}

					ui.Text(c, a.t("sync.field_target_folder")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).Padding(6, 0, 0, 0)
					online, writable, exists := a.syncDraftTargetBrowseInfo()
					targetHostID := provider.HostID(draft.TargetHostID)
					connecting := exists && a.syncTargetConnectingFor(targetHostID)
					canBrowse := draft.TargetHostID != "" && exists && online && writable
					canRequestConnect := exists && writable && !online && a.syncTargetConnectable(targetHostID) && !connecting
					tgtRow := ui.Row(c.Key("sync-target-row")).FillWidth().Height(36).PaddingX(9).Gap(8).
						AlignItems(ui.Center).Radius(8).Background(p.BgCanvas).Border(1, p.BorderSubtle)
					tgtRow.Children(func() {
						ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(p.TextSecondary)
						if draft.TargetPath != "" {
							disp := draft.TargetDisplayPath
							if disp == "" {
								disp = draft.TargetPath
							}
							ui.Text(c, disp).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
						} else {
							ui.Text(c, a.t("sync.target_folder_placeholder")).FontSize(12.5).TextColor(p.TextMuted).SingleLine().Grow(1).MinWidth(0)
						}
						label := a.t("sync.choose_folder")
						if draft.TargetPath != "" {
							label = a.t("sync.change_folder")
						}
						a.syncSecondaryButton(c, "sync-target-choose", label, !canBrowse && !canRequestConnect, func() {
							a.openSyncFolderPickerForDraft()
						})
					})
					if draft.TargetHostID != "" && !canBrowse {
						hint := a.t("sync.target_folder_unavailable_hint")
						if connecting {
							hint = a.t("sync.target_connecting_hint")
						} else if exists && writable && !online {
							hint = a.t("sync.target_offline_keep_hint")
						}
						ui.Text(c, hint).FontSize(11.5).TextColor(p.TextMuted)
					}
				})

				// 3. Match rules
				a.viewSyncRuleEditor(c, "match", a.t("sync.field_match"), a.t("sync.match_desc"), a.t("sync.match_empty"), &draft.Match)
				// 4. Ignore rules
				a.viewSyncRuleEditor(c, "ignore", a.t("sync.field_ignore"), a.t("sync.ignore_desc"), a.t("sync.ignore_empty"), &draft.Ignore)

				// 5. Timing
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, a.t("sync.field_timing")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						a.viewSyncTimingCard(c, "sync-mode-realtime", sonarsync.ModeRealtime, a.t("sync.timing_realtime"), a.t("sync.timing_realtime_desc"), draft.Mode == sonarsync.ModeRealtime, func() {
							draft.Mode = sonarsync.ModeRealtime
							a.syncDraftErr = ""
						})
						a.viewSyncTimingCard(c, "sync-mode-scheduled", sonarsync.ModeScheduled, a.t("sync.timing_scheduled"), a.t("sync.timing_scheduled_desc"), draft.Mode == sonarsync.ModeScheduled, func() {
							draft.Mode = sonarsync.ModeScheduled
							if strings.TrimSpace(draft.DailyTime) == "" {
								draft.DailyTime = "02:00"
							}
							a.syncDraftErr = ""
						})
					})
					if draft.Mode == sonarsync.ModeScheduled {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, a.t("sync.daily_at")).FontSize(12).TextColor(p.TextSecondary)
							a.syncInputFrame(c, "sync-daily-time", &draft.DailyTime, "02:00", 74)
							ui.Text(c, "HH:mm").FontSize(11.5).TextColor(p.TextMuted)
						})
					}
				})
			})
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			if a.syncDraftErr != "" {
				ui.Text(c, a.syncDraftErr).FontSize(11.5).TextColor(p.AccentDanger).Grow(1).MinWidth(0)
			} else {
				ui.Spacer(c)
			}
			cancel := ui.Row(c.Key("sync-edit-cancel")).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
				Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("dialog.cancel"))
			if cancel.Hovered() {
				cancel.Background(p.BgHover)
			}
			cancel.Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
			})
			if cancel.Clicked() {
				a.closeSyncEditModal()
			}
			save := ui.Row(c.Key("sync-edit-save")).Height(30).PaddingX(14).AlignItems(ui.Center).Justify(ui.Center).
				Radius(7).Background(p.TextPrimary).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("sync.save"))
			if save.Hovered() {
				save.Opacity(0.88)
			}
			save.Children(func() {
				ui.Text(c, a.t("sync.save")).FontSize(12).FontWeight(600).TextColor(p.BgCanvas).SingleLine()
			})
			if save.Clicked() {
				a.saveSyncEdit()
			}
		})
	})
}

func (a *App) syncDraftTargetBrowseInfo() (online bool, writable bool, exists bool) {
	if a.eng == nil || a.eng.Registry == nil || a.syncDraft.TargetHostID == "" {
		return false, false, false
	}
	prov, ok := a.eng.Registry.Get(provider.HostID(a.syncDraft.TargetHostID))
	if !ok || prov == nil {
		return false, false, false
	}
	return prov.Online(), prov.Capabilities().Writable, true
}

func (a *App) viewSyncTimingCard(c *ui.Context, key, value, title, desc string, selected bool, onClick func()) {
	p := a.palette
	card := ui.Column(c.Key(key)).Grow(1).MinWidth(0).Padding(10, 12).Gap(3).Radius(8).
		Background(p.BgCanvas).Border(1, p.BorderSubtle).Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Label(title)
	if selected {
		card.Background(p.BgActive).Border(1, p.TechBlue)
	} else if card.Hovered() {
		card.Border(1, p.BorderStrong)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			radio := ui.Box(c).Size(12, 12).Radius(99).Border(1, p.BorderStrong)
			if selected {
				radio.Border(1, p.TechBlue).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Box(c).Size(6, 6).Radius(99).Background(p.TechBlue)
				})
			}
			ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
		})
		ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
	})
	if card.Clicked() && onClick != nil {
		onClick()
	}
}

func (a *App) viewSyncRuleEditor(c *ui.Context, key, title, desc, emptyText string, rules *[]syncRuleDraft) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
		if len(*rules) == 0 {
			ui.Text(c, emptyText).FontSize(11.5).TextColor(p.TextMuted).Padding(2, 0, 0, 0)
		}
		removeIdx := -1
		for idx := range *rules {
			rule := &(*rules)[idx]
			rowKey := fmt.Sprintf("sync-rule:%s:%d", key, idx)
			row := ui.Row(c.Key(rowKey)).FillWidth().Height(36).PaddingX(8).Gap(6).AlignItems(ui.Center).
				Radius(7).Background(p.BgCanvas).Border(1, p.BorderSubtle)
			row.Children(func() {
				typeLabel := a.t("sync.rule_type_glob")
				switch rule.Type {
				case sonarsync.RuleSuffix:
					typeLabel = a.t("sync.rule_type_suffix")
				case sonarsync.RuleSize:
					typeLabel = a.t("sync.rule_type_size")
				}
				ui.Box(c).Padding(2, 6).Radius(4).Background(p.BgActive).Children(func() {
					ui.Text(c, typeLabel).FontSize(10.5).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
				})
				switch rule.Type {
				case sonarsync.RuleGlob:
					a.syncInputFrame(c, rowKey+":glob", &rule.Pattern, a.t("sync.rule_glob_placeholder"), 0)
				case sonarsync.RuleSuffix:
					a.syncInputFrame(c, rowKey+":suffix", &rule.Suffix, a.t("sync.rule_suffix_placeholder"), 0)
				case sonarsync.RuleSize:
					if next, changed := a.activeSyncSelect(c, "sync-rule-op:"+key+":"+strconv.Itoa(idx), rule.Op, syncSizeOpOptions, 58); changed {
						rule.Op = next
					}
					a.syncInputFrame(c, rowKey+":value", &rule.Value, a.t("sync.rule_size_placeholder"), 0)
					if next, changed := a.activeSyncSelect(c, "sync-rule-unit:"+key+":"+strconv.Itoa(idx), rule.Unit, syncSizeUnitOptions, 72); changed {
						rule.Unit = next
					}
				}
				removeBtn := ui.Box(c.Key(rowKey+":remove")).Size(24, 24).Radius(5).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
					Role(ui.RoleButton).Label(a.t("sync.rule_remove"))
				a.glassTooltip(c, removeBtn, a.t("sync.rule_remove"))
				if removeBtn.Hovered() {
					removeBtn.Background(p.BgHover)
				}
				removeBtn.Children(func() {
					ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(p.TextMuted)
				})
				if removeBtn.Clicked() {
					removeIdx = idx
				}
			})
		}
		if removeIdx >= 0 && removeIdx < len(*rules) {
			*rules = append((*rules)[:removeIdx], (*rules)[removeIdx+1:]...)
			a.syncDraftErr = ""
		}

		// Add rule flow: first choose the rule type, then fill the new row.
		addKey := "sync-add-rule:" + key
		addBtn := ui.Row(c.Key(addKey)).Height(28).PaddingX(8).Gap(5).Radius(6).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).AlignSelf(ui.Start).
			Role(ui.RoleButton).Label(a.t("sync.add_rule"))
		if addBtn.Hovered() || a.syncRulePicker == key {
			addBtn.Background(p.BgHover)
		}
		addBtn.Children(func() {
			ui.Icon(c, theme.IconPlus).Size(12, 12).TextColor(p.TextSecondary)
			ui.Text(c, a.t("sync.add_rule")).FontSize(12).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
		})
		if addBtn.Clicked() {
			if a.syncRulePicker == key {
				a.syncRulePicker = ""
			} else {
				a.syncRulePicker = key
			}
		}
		if a.syncRulePicker == key {
			ui.Row(c).Padding(2, 0, 0, 0).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, a.t("sync.rule_pick_type")).FontSize(11.5).TextColor(p.TextMuted)
				addType := func(ruleType, labelKey string) {
					chip := ui.Row(c.Key(addKey+":"+ruleType)).Height(26).PaddingX(9).AlignItems(ui.Center).Justify(ui.Center).
						Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
						Role(ui.RoleButton).Label(a.t(labelKey))
					if chip.Hovered() {
						chip.Background(p.BgHover).Border(1, p.BorderStrong)
					}
					chip.Children(func() {
						ui.Text(c, a.t(labelKey)).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
					})
					if chip.Clicked() {
						draft := syncRuleDraft{Type: ruleType}
						if ruleType == sonarsync.RuleSize {
							draft.Op = sonarsync.SizeGE
							draft.Unit = "MB"
						}
						*rules = append(*rules, draft)
						a.syncRulePicker = ""
						a.syncDraftErr = ""
					}
				}
				addType(sonarsync.RuleGlob, "sync.rule_type_glob")
				addType(sonarsync.RuleSuffix, "sync.rule_type_suffix")
				addType(sonarsync.RuleSize, "sync.rule_type_size")
			})
		}
	})
}

// ---- Target folder picker modal ----

func (a *App) openSyncFolderPickerForDraft() {
	if a.eng == nil || a.eng.Registry == nil || a.syncDraft.TargetHostID == "" {
		return
	}
	hostID := provider.HostID(a.syncDraft.TargetHostID)
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok || prov == nil || !prov.Capabilities().Writable {
		return
	}
	if !prov.Online() {
		a.connectSyncTargetAsync(hostID, a.openSyncFolderPickerForDraft)
		return
	}
	start := prov.HomeDir()
	if start == "" {
		start = "/"
	}
	st := &syncFolderPickerState{
		HostID: prov.HostID(), HostName: prov.DisplayName(), Loading: true,
	}
	a.syncFolderPicker = st
	a.syncFolderPickerOpen = true
	a.loadSyncPickerDir(start)
}

func (a *App) closeSyncFolderPicker() {
	a.syncFolderPickerOpen = false
	a.syncFolderPicker = nil
}

func (a *App) loadSyncPickerDir(dir string) {
	st := a.syncFolderPicker
	if st == nil || st.HostID == "" || a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok || prov == nil {
		st.Err = a.t("sync.picker_host_missing")
		return
	}
	if strings.TrimSpace(dir) == "" {
		dir = prov.HomeDir()
		if dir == "" {
			dir = "/"
		}
	}
	st.CurrentDir = dir
	st.PathInput = a.remotePickerDisplayPath(prov, dir)
	st.SelectedSubPath = ""
	st.Loading = true
	st.Err = ""
	st.Gen++
	gen := st.Gen
	hostID := st.HostID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		entries, err := prov.ListDir(ctx, dir)
		cancel()
		var dirs []provider.Entry
		if err == nil {
			for _, e := range entries {
				if e.IsDir {
					dirs = append(dirs, e)
				}
			}
		}
		apply := func() {
			if a.syncFolderPicker == nil || a.syncFolderPicker.Gen != gen || a.syncFolderPicker.HostID != hostID {
				return
			}
			a.syncFolderPicker.Loading = false
			a.syncFolderPicker.Offline = !prov.Online()
			a.syncFolderPicker.ReadOnly = !prov.Capabilities().Writable || a.isReadOnlyPathForHost(hostID, dir)
			if err != nil {
				a.syncFolderPicker.Err = err.Error()
				a.syncFolderPicker.Entries = nil
			} else {
				a.syncFolderPicker.Err = ""
				a.syncFolderPicker.Entries = dirs
			}
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) confirmSyncFolderPicker() {
	st := a.syncFolderPicker
	if st == nil || st.HostID == "" || a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok || prov == nil || st.ReadOnly || st.Offline {
		return
	}
	chosen := st.CurrentDir
	if st.SelectedSubPath != "" {
		chosen = st.SelectedSubPath
	}
	a.syncDraft.TargetHostID = string(st.HostID)
	a.syncDraft.TargetHostName = prov.DisplayName()
	a.syncDraft.TargetKind = prov.Kind()
	a.syncDraft.TargetPath = chosen
	a.syncDraft.TargetDisplayPath = a.remotePickerDisplayPath(prov, chosen)
	a.syncDraftErr = ""
	a.closeSyncFolderPicker()
}

func (a *App) viewSyncFolderPickerModal(c *ui.Context) {
	st := a.syncFolderPicker
	if st == nil {
		return
	}
	p := a.palette
	var prov provider.FileProvider
	if a.eng != nil && a.eng.Registry != nil {
		prov, _ = a.eng.Registry.Get(st.HostID)
	}
	ui.Column(c.Key("sync-folder-picker")).Width(580).Height(480).Padding(18).Gap(10).Children(func() {
		// Header
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, theme.IconFolder).Size(16, 16).TextColor(p.AccentSuccess)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, a.t("sync.picker_title")).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, st.HostName).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			})
			a.viewModalCloseButton(c, "sync-picker-close", false, a.closeSyncFolderPicker)
		})

		// Path bar
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			upBtn := ui.Box(c.Key("sync-picker-up")).Size(28, 28).Radius(6).Background(p.BgCanvas).
				Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			a.glassTooltip(c, upBtn, a.t("transfer.picker_up"))
			upBtn.Children(func() {
				ui.Icon(c, theme.IconBack).Size(13, 13).TextColor(p.TextSecondary)
			})
			if upBtn.Clicked() && prov != nil {
				a.loadSyncPickerDir(formatRemoteParentDir(prov, st.CurrentDir))
			}
			pathFrame := ui.Row(c.Key("sync-picker-path-frame")).Grow(1).MinWidth(0).Height(28).PaddingX(8).
				AlignItems(ui.Center).Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
			pathFrame.Children(func() {
				inp := a.styledTextInput(c, &st.PathInput).Placeholder(a.t("transfer.picker_path_placeholder")).Height(28)
				if inp.Submitted() && prov != nil {
					a.loadSyncPickerDir(a.remotePickerParseInput(prov, st.PathInput))
				}
			})
			a.highlightFocusedInputFrame(pathFrame)
			refBtn := ui.Box(c.Key("sync-picker-refresh")).Size(28, 28).Radius(6).Background(p.BgCanvas).
				Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			refBtn.Children(func() {
				ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(p.TextSecondary)
			})
			if refBtn.Clicked() {
				a.loadSyncPickerDir(st.CurrentDir)
			}
		})

		if st.Offline || st.ReadOnly || st.Err != "" {
			msg := st.Err
			if msg == "" {
				if st.Offline {
					msg = a.t("transfer.picker_offline")
				} else {
					msg = a.t("transfer.picker_readonly")
				}
			}
			ui.Row(c).FillWidth().Padding(7, 10).Gap(8).AlignItems(ui.Center).Radius(6).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, msg).FontSize(11.5).TextColor(p.AccentDanger).Grow(1)
				reconn := ui.Box(c.Key("sync-picker-reconnect")).Padding(3, 8).Radius(5).Background(p.BgActive).Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, a.t("transfer.picker_reconnect")).FontSize(11).TextColor(p.TextPrimary).SingleLine()
				})
				if reconn.Clicked() {
					a.loadSyncPickerDir(st.CurrentDir)
				}
			})
		}

		// Folder list
		ui.Box(c).Grow(1).FillWidth().Radius(8).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
			if st.Loading {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, a.t("transfer.picker_loading")).FontSize(12).TextColor(p.TextMuted)
				})
			} else if len(st.Entries) == 0 {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, a.t("sync.picker_empty")).FontSize(12).TextColor(p.TextMuted)
				})
			} else {
				ui.Scroll(c).Fill().Padding(6).Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for i, ent := range st.Entries {
							item := ent
							selected := st.SelectedSubPath == item.Path
							row := ui.Row(c.Key(fmt.Sprintf("sync-picker-dir:%d:%s", i, item.Path))).
								FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).
								Radius(6).Cursor(ui.CursorPointer)
							if selected {
								row.Background(p.BgActive)
							} else if row.Hovered() {
								row.Background(p.BgHover)
							}
							row.Children(func() {
								ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(p.TextSecondary)
								ui.Text(c, item.Name).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().Grow(1)
								ui.Icon(c, theme.IconChevronRight).Size(12, 12).TextColor(p.TextMuted)
							})
							if row.DoubleClicked() {
								a.loadSyncPickerDir(item.Path)
							} else if row.Clicked() {
								st.SelectedSubPath = item.Path
							}
						}
					})
				})
			}
		})

		// Footer
		targetDir := st.CurrentDir
		if st.SelectedSubPath != "" {
			targetDir = st.SelectedSubPath
		}
		targetDisplay := a.remotePickerDisplayPath(prov, targetDir)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, targetDisplay).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			cancel := ui.Row(c.Key("sync-picker-cancel")).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
				Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("dialog.cancel"))
			cancel.Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary).SingleLine()
			})
			if cancel.Clicked() {
				a.closeSyncFolderPicker()
			}
			confirmLabel := a.t("sync.picker_confirm")
			confirm := ui.Row(c.Key("sync-picker-confirm")).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
				Radius(6).Background(p.TextPrimary).Role(ui.RoleButton).Label(confirmLabel)
			if st.ReadOnly || st.Offline || st.Err != "" || st.Loading {
				confirm.Opacity(0.45)
			} else {
				confirm.Cursor(ui.CursorPointer)
				if confirm.Clicked() {
					a.confirmSyncFolderPicker()
				}
			}
			confirm.Children(func() {
				ui.Text(c, confirmLabel).FontSize(12.5).FontWeight(600).TextColor(p.BgCanvas).SingleLine()
			})
		})
	})
}

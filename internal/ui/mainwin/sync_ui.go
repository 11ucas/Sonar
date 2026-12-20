package mainwin

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// ---- Shared draft/picker state ----

type syncRuleDraft struct {
	Type    string
	Pattern string
	Suffix  string
	Op      string
	Value   string
	Unit    string
}

type syncDraftState struct {
	SourcePath        string
	TargetHostID      string
	TargetHostName    string
	TargetKind        string
	TargetPath        string
	TargetDisplayPath string
	Mode              string
	DailyTime         string
	Match             []syncRuleDraft
	Ignore            []syncRuleDraft
}

type syncFolderPickerState struct {
	HostID          provider.HostID
	HostName        string
	CurrentDir      string
	PathInput       string
	Entries         []provider.Entry
	SelectedSubPath string
	Loading         bool
	Err             string
	Offline         bool
	ReadOnly        bool
	Gen             uint64
}

type syncSelectOption struct {
	Value string
	Label string
}

// ---- App-level Sync helpers ----

func (a *App) syncManager() *sonarsync.Manager {
	if a == nil || a.eng == nil {
		return nil
	}
	return a.eng.Sync
}

func (a *App) handleSyncChange() {
	if a == nil {
		return
	}
	apply := func() {
		if a.settingsSyncHistoryOpen {
			a.reloadSyncHistory()
		}
	}
	if a.win == nil {
		apply()
		return
	}
	a.win.Update(func() {
		if a.win == nil {
			return
		}
		apply()
		a.win.Invalidate()
	})
}

func (a *App) compactLocalPath(p string) string {
	if p == "" {
		return ""
	}
	if a.homeDir != "" && (p == a.homeDir || strings.HasPrefix(p, a.homeDir+string(filepath.Separator))) {
		return "~" + p[len(a.homeDir):]
	}
	return p
}

func (a *App) syncGlobalBadge() sonarsync.Badge {
	if m := a.syncManager(); m != nil {
		return m.GlobalBadge()
	}
	return sonarsync.Badge{}
}

func (a *App) syncEntryBadge(ent provider.Entry) sonarsync.Badge {
	if ent.HostID != provider.LocalHostID || ent.Path == "" {
		return sonarsync.Badge{}
	}
	m := a.syncManager()
	if m == nil {
		return sonarsync.Badge{}
	}
	return m.PathBadge(ent.Path, ent.IsDir)
}

func (a *App) syncBadgeTooltip(badge sonarsync.Badge, forFile bool) string {
	switch badge.Kind {
	case sonarsync.BadgeFailed:
		if forFile {
			return a.t("sync.file_failed")
		}
		return a.tf("sync.files_failed", badge.Count)
	case sonarsync.BadgeSyncing:
		if forFile {
			return a.t("sync.file_syncing")
		}
		return a.tf("sync.files_syncing", badge.Count)
	}
	return ""
}

func lerpColor(from, to ui.Color, t float32) ui.Color {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	lerp := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*float64(t))) }
	return ui.RGBA(lerp(from.R, to.R), lerp(from.G, to.G), lerp(from.B, to.B), 1)
}

// syncFeatureIcon is the shared glyph for Sonar Sync status and settings surfaces.
func syncFeatureIcon() *ui.SVG {
	return theme.IconArrowUpDown
}

// viewSyncStatusIcon renders the breathing sync icon or failure exclamation.
func (a *App) viewSyncStatusIcon(c *ui.Context, key string, badge sonarsync.Badge, tip string, size float32) ui.Element {
	p := a.palette
	box := ui.Box(c.Key("sync-status:"+key)).Size(size+2, size+2).AlignItems(ui.Center).Justify(ui.Center)
	if tip != "" {
		a.glassTooltip(c, box, tip)
		box.Role(ui.RoleButton).Label(tip)
	}
	switch badge.Kind {
	case sonarsync.BadgeSyncing:
		c.AnimationFrame()
		phase := float32(0.5 + 0.5*math.Sin(float64(time.Now().UnixNano())/float64(time.Second)*2*math.Pi/1.6-math.Pi/2))
		col := lerpColor(p.AccentSuccess, p.TextPrimary, phase)
		box.Children(func() {
			ui.Icon(c, syncFeatureIcon()).Size(size, size).TextColor(col)
		})
	case sonarsync.BadgeFailed:
		box.Children(func() {
			ui.Icon(c, theme.IconWarning).Size(size, size).TextColor(p.AccentDanger)
		})
	}
	return box
}

func (a *App) viewEntrySyncIcon(c *ui.Context, key string, ent provider.Entry) (ui.Element, bool) {
	badge := a.syncEntryBadge(ent)
	if badge.Kind == sonarsync.BadgeNone {
		return ui.Element{}, false
	}
	tip := a.syncBadgeTooltip(badge, !ent.IsDir)
	el := a.viewSyncStatusIcon(c, key, badge, tip, 14)
	if el.Clicked() {
		a.openSyncHistoryForEntry(ent)
		return el, true
	}
	return el, false
}

// ---- History state / navigation ----

func (a *App) resetSyncHistory() {
	a.settingsSyncHistoryOpen = false
	a.settingsSyncHistoryConfigID = ""
	a.settingsSyncHistoryPath = ""
	a.settingsSyncHistoryIsDir = false
	a.settingsSyncHistoryRows = nil
	a.settingsSyncHistoryLimit = 0
}

func (a *App) reloadSyncHistory() {
	m := a.syncManager()
	if m == nil || !a.settingsSyncHistoryOpen {
		a.settingsSyncHistoryRows = nil
		return
	}
	a.settingsSyncHistoryRows = m.History(a.settingsSyncHistoryConfigID, a.settingsSyncHistoryPath, a.settingsSyncHistoryIsDir)
}

func (a *App) openSyncHistoryForConfig(configID string) {
	a.settingsTab = SettingsTabSync
	a.settingsSyncHistoryOpen = true
	a.settingsSyncHistoryConfigID = configID
	a.settingsSyncHistoryPath = ""
	a.settingsSyncHistoryIsDir = false
	a.settingsSyncHistoryLimit = 100
	if m := a.syncManager(); m != nil {
		m.MarkRead(configID, "", false)
	}
	a.reloadSyncHistory()
}

func (a *App) openSyncHistoryForEntry(ent provider.Entry) {
	if ent.HostID != provider.LocalHostID || ent.Path == "" {
		return
	}
	a.settingsOpen = true
	a.settingsTab = SettingsTabSync
	a.settingsSyncHistoryOpen = true
	a.settingsSyncHistoryConfigID = ""
	a.settingsSyncHistoryPath = ent.Path
	a.settingsSyncHistoryIsDir = ent.IsDir
	a.settingsSyncHistoryLimit = 100
	if m := a.syncManager(); m != nil {
		m.MarkRead("", ent.Path, ent.IsDir)
	}
	a.reloadSyncHistory()
}

// ---- Error text / labels ----

func (a *App) syncErrText(err error) string {
	if err == nil {
		return ""
	}
	var ve *sonarsync.ValidationError
	if errors.As(err, &ve) {
		base := a.t("sync.err." + ve.Code)
		if strings.HasPrefix(base, "sync.err.") {
			base = a.t("sync.err.generic")
		}
		if strings.TrimSpace(ve.Detail) != "" {
			return base + "：" + ve.Detail
		}
		return base
	}
	return err.Error()
}

func (a *App) syncUnavailableText(code, detail string) string {
	key := "sync.unavailable." + code
	text := a.t(key)
	if strings.HasPrefix(text, "sync.unavailable.") {
		text = a.t("sync.unavailable.target_error")
	}
	if detail != "" && (code == sonarsync.UnavailableTargetError || code == sonarsync.UnavailableSourceUnreadable) {
		return text + "：" + detail
	}
	return text
}

func (a *App) syncModeLabel(mode, dailyTime string) string {
	if mode == sonarsync.ModeScheduled {
		return a.tf("sync.mode_scheduled", dailyTime)
	}
	return a.t("sync.mode_realtime")
}

func (a *App) syncStateWord(status string) string {
	switch status {
	case "syncing":
		return a.t("sync.meta_syncing")
	case "success":
		return a.t("sync.meta_synced")
	case "failed":
		return a.t("sync.meta_failed")
	default:
		return a.t("sync.meta_none")
	}
}

func (a *App) syncStateColor(status string) ui.Color {
	switch status {
	case "success":
		return a.palette.AccentSuccess
	case "failed":
		return a.palette.AccentDanger
	case "syncing":
		return a.palette.TechBlue
	default:
		return a.palette.TextMuted
	}
}

func (a *App) formatSyncTime(ms int64, withSeconds bool) string {
	if ms <= 0 {
		return "—"
	}
	t := time.UnixMilli(ms).Local()
	if withSeconds {
		return t.Format("2006-01-02 15:04:05")
	}
	return t.Format("2006-01-02 15:04")
}

func (a *App) activeSyncSelect(c *ui.Context, key, current string, options []syncSelectOption, width float32) (string, bool) {
	p := a.palette
	if a.syncSelectOpen == nil {
		a.syncSelectOpen = map[string]*bool{}
	}
	openPtr := a.syncSelectOpen[key]
	if openPtr == nil {
		openPtr = new(bool)
		a.syncSelectOpen[key] = openPtr
	}
	val := current
	sel := ui.SelectBaseOpen(c, &val, openPtr)
	label := current
	foundOpt := false
	for _, opt := range options {
		if opt.Value == current {
			label = opt.Label
			foundOpt = true
			break
		}
	}
	if !foundOpt && current == "" {
		label = a.t("sync.target_device_placeholder")
	}
	targetBg := p.BgInput
	targetBorder := p.BorderDefault
	if *openPtr {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
	} else if sel.Trigger.Hovered() {
		targetBorder = p.BorderStrong
	}
	bg := sel.Trigger.AnimateColor("bg", targetBg, hoverColorAnim)
	border := sel.Trigger.AnimateColor("border", targetBorder, hoverColorAnim)
	trigWidth := width
	if trigWidth <= 0 {
		trigWidth = 160
	}
	sel.Trigger.Width(trigWidth).Height(32).PaddingX(10).Radius(7).
		Background(bg).Border(1, border).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
		a.viewAnimatedChevron(c, "sync-select-chevron:"+key, *openPtr, 12, p.TextMuted)
	})

	sel.Popup(func(panel ui.Element) {
		panel.MinWidth(trigWidth).MaxWidth(360).Margin(4, 0, 0, 0).Padding(4).Radius(8).
			Transition(dropdownTransition)
		a.styleGlassPanel(panel)
		for _, opt := range options {
			option := opt
			isSelected := option.Value == current
			item := sel.Item(option.Value).FillWidth().Height(30).PaddingX(9).Radius(6).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Cursor(ui.CursorPointer)
			targetItemBg := transparentOf(p.BgHover)
			targetItemFg := p.TextSecondary
			weight := 400
			if isSelected {
				targetItemBg = popupSelectedBackground(p)
				targetItemFg = p.TextPrimary
				weight = 500
			} else if item.Highlighted() || item.Hovered() {
				targetItemBg = popupHoverBackground(p)
				targetItemFg = p.TextPrimary
			}
			ibg := item.AnimateColor("bg", targetItemBg, hoverColorAnim)
			ifg := item.AnimateColor("fg", targetItemFg, hoverColorAnim)
			if ibg.A > 0 {
				item.Background(ibg)
			}
			item.Children(func() {
				ui.Text(c, option.Label).FontSize(12.5).FontWeight(weight).TextColor(ifg).SingleLine().TruncateMiddle().Grow(1)
				if isSelected {
					ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
				}
			})
		}
	})
	if sel.Trigger.Changed() || val != current {
		return val, true
	}
	return current, false
}

// ---- Settings > Sync list ----

func (a *App) viewSettingsSync(c *ui.Context) {
	p := a.palette
	m := a.syncManager()

	ui.Column(c).Fill().Children(func() {
		// Top action row
		ui.Row(c).FillWidth().Padding(4, 28, 12, 28).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("sync.list_desc")).FontSize(12).TextColor(p.TextMuted)
			})
			newBtn := ui.Row(c.Key("sync-new-btn")).Height(30).PaddingX(12).Gap(6).
				AlignItems(ui.Center).Justify(ui.Center).Radius(7).
				Background(p.TextPrimary).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("sync.new"))
			if newBtn.Hovered() {
				newBtn.Opacity(0.88)
			}
			newBtn.Children(func() {
				ui.Icon(c, theme.IconPlus).Size(13, 13).TextColor(p.BgCanvas)
				ui.Text(c, a.t("sync.new")).FontSize(12.5).FontWeight(600).TextColor(p.BgCanvas).SingleLine()
			})
			if newBtn.Clicked() {
				a.openSyncNewModal()
			}
		})

		var configs []sonarsync.ConfigView
		if m != nil {
			configs = m.Configs()
		}
		if len(configs) == 0 {
			ui.Column(c.Key("sync-empty")).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Padding(20, 40, 60, 40).Children(func() {
				ui.Box(c).Size(46, 46).Radius(14).Background(p.BgCanvas).Border(1, p.BorderSubtle).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, syncFeatureIcon()).Size(22, 22).TextColor(p.TextMuted)
				})
				ui.Text(c, a.t("sync.empty_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.t("sync.empty_desc")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
				emptyBtn := ui.Row(c.Key("sync-empty-new")).Height(30).PaddingX(12).Gap(6).
					AlignItems(ui.Center).Justify(ui.Center).Radius(7).
					Background(p.TextPrimary).Cursor(ui.CursorPointer).
					Role(ui.RoleButton).Label(a.t("sync.new"))
				emptyBtn.Children(func() {
					ui.Icon(c, theme.IconPlus).Size(13, 13).TextColor(p.BgCanvas)
					ui.Text(c, a.t("sync.new")).FontSize(12.5).FontWeight(600).TextColor(p.BgCanvas).SingleLine()
				})
				if emptyBtn.Clicked() {
					a.openSyncNewModal()
				}
			})
			return
		}

		ui.Scroll(c.Key("sync-list-scroll")).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(4, 28, 22, 28).Gap(10).Children(func() {
				for _, cv := range configs {
					a.viewSyncConfigRow(c, cv)
				}
			})
		})
	})
}

func (a *App) viewSyncConfigRow(c *ui.Context, cv sonarsync.ConfigView) {
	p := a.palette
	cfg := cv.Config
	row := ui.Row(c.Key("sync-row:"+cfg.ID)).FillWidth().Padding(12, 14).Gap(10).AlignItems(ui.Center).
		Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle)
	if row.Hovered() {
		row.Border(1, p.BorderStrong)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, theme.IconFolder).Size(15, 15).TextColor(p.TextSecondary)
				ui.Text(c, filepath.Base(cfg.SourcePath)).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().Shrink(0)
				ui.Text(c, a.compactLocalPath(cfg.SourcePath)).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			})
			targetName := cv.TargetHostName
			if targetName == "" {
				targetName = cfg.TargetHostName
			}
			targetDisp := cv.TargetDisplayPath
			if targetDisp == "" {
				targetDisp = cfg.TargetDisplayPath
			}
			if targetDisp == "" {
				targetDisp = cfg.TargetPath
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, a.tf("sync.row_target", targetName, targetDisp)).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
				ui.Text(c, "·").FontSize(11.5).TextColor(p.TextMuted).Shrink(0)
				ui.Text(c, a.syncModeLabel(cfg.Mode, cfg.DailyTime)).FontSize(11.5).TextColor(p.TextMuted).SingleLine().Shrink(0)
				if status, col := a.syncConfigRowStatus(cv); status != "" {
					ui.Text(c, "·").FontSize(11.5).TextColor(p.TextMuted)
					ui.Text(c, status).FontSize(11.5).FontWeight(500).TextColor(col).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
				}
			})
		})

		// Hover-revealed actions remain in layout (transparent when idle) so the menu anchor stays stable.
		actions := ui.Row(c.Key("sync-row-actions:" + cfg.ID)).Gap(2).AlignItems(ui.Center)
		actions.Children(func() {
			editTip := a.t("sync.edit")
			editBtn := ui.Box(c.Key("sync-edit-btn:"+cfg.ID)).Size(28, 28).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(editTip)
			a.glassTooltip(c, editBtn, editTip)
			if editBtn.Hovered() {
				editBtn.Background(p.BgHover)
			}
			editBtn.Children(func() {
				ui.Icon(c, theme.IconEdit).Size(14, 14).TextColor(p.TextSecondary)
			})
			if editBtn.Clicked() {
				a.openSyncEditModal(cfg.ID)
			}

			moreTip := a.t("sync.more")
			moreBtn := ui.Box(c.Key("sync-more-btn:"+cfg.ID)).Size(28, 28).Radius(6).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(moreTip)
			a.glassTooltip(c, moreBtn, moreTip)
			if moreBtn.Hovered() {
				moreBtn.Background(p.BgHover)
			}
			moreBtn.Children(func() {
				ui.Icon(c, theme.IconMore).Size(15, 15).TextColor(p.TextSecondary)
			})
			moreBtn.PopoverMenuButton(func(menu *ui.Menu) {
				enableLabel := a.t("sync.menu_enable")
				if cfg.Enabled {
					enableLabel = a.t("sync.menu_disable")
				}
				if menu.Item(enableLabel).Chosen() {
					if m := a.syncManager(); m != nil {
						_ = m.SetEnabled(cfg.ID, !cfg.Enabled)
					}
				}
				if menu.Item(a.t("sync.menu_history")).Chosen() {
					a.openSyncHistoryForConfig(cfg.ID)
				}
				menu.Separator()
				if menu.Item(a.t("sync.menu_delete")).Chosen() {
					a.confirmDeleteSyncConfig(cfg)
				}
			}, a.previewToolbarMenuButtonOptions())
		})
		if !row.Hovered() && !row.FocusWithin() {
			actions.Opacity(0)
		}
	})
}

func (a *App) syncConfigRowStatus(cv sonarsync.ConfigView) (string, ui.Color) {
	p := a.palette
	if !cv.Enabled {
		return a.t("sync.status_disabled"), p.TextMuted
	}
	if cv.UnavailableCode != "" {
		return a.tf("sync.status_unavailable", a.syncUnavailableText(cv.UnavailableCode, cv.UnavailableDetail)), p.AccentDanger
	}
	if cv.Checking {
		return a.t("sync.status_checking"), p.TechBlue
	}
	return "", p.TextMuted
}

func (a *App) confirmDeleteSyncConfig(cfg sonarsync.Config) {
	name := filepath.Base(cfg.SourcePath)
	a.confirmThen(&confirmRequest{
		title:       a.t("sync.delete_title"),
		message:     a.tf("sync.delete_message", name),
		detail:      a.t("sync.delete_detail"),
		action:      a.t("sync.delete_action"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if !confirmed {
			return
		}
		if m := a.syncManager(); m != nil {
			_ = m.DeleteConfig(cfg.ID)
		}
		if a.settingsSyncHistoryOpen && a.settingsSyncHistoryConfigID == cfg.ID {
			a.resetSyncHistory()
		}
	})
}

// ---- History page ----

func (a *App) viewSyncHistory(c *ui.Context) {
	p := a.palette
	rows := a.settingsSyncHistoryRows
	limit := a.settingsSyncHistoryLimit
	if limit <= 0 {
		limit = 100
	}
	if len(rows) == 0 {
		ui.Column(c.Key("sync-history-empty")).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Padding(20, 40, 60, 40).Children(func() {
			ui.Box(c).Size(44, 44).Radius(13).Background(p.BgCanvas).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconClock).Size(21, 21).TextColor(p.TextMuted)
			})
			ui.Text(c, a.t("sync.history_empty_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Text(c, a.t("sync.history_empty_desc")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
		})
		return
	}

	shown := rows
	if len(shown) > limit {
		shown = shown[:limit]
	}
	ui.Scroll(c.Key("sync-history-scroll")).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(4, 28, 22, 28).Gap(2).Children(func() {
			for i, h := range shown {
				a.viewSyncHistoryRow(c, h, i)
				if i < len(shown)-1 {
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}
			}
			if len(rows) > len(shown) {
				more := ui.Row(c.Key("sync-history-more")).FillWidth().Height(36).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				if more.Hovered() {
					more.Background(p.BgHover)
				}
				more.Children(func() {
					ui.Text(c, a.t("sync.history_more")).FontSize(12).FontWeight(500).TextColor(p.TechBlueText).SingleLine()
				})
				if more.Clicked() {
					a.settingsSyncHistoryLimit += 100
				}
			}
		})
	})
}

func (a *App) viewSyncHistoryRow(c *ui.Context, h store.SyncHistoryRecord, idx int) {
	p := a.palette
	failed := h.Status == store.SyncStatusFailed
	statusLabel := a.t("sync.history_success")
	statusColor := p.AccentSuccess
	if failed {
		statusLabel = a.t("sync.history_failure")
		statusColor = p.AccentDanger
	}
	targetName := h.TargetHostName
	if targetName == "" {
		targetName = h.TargetHostID
	}
	targetDisp := h.TargetDisplayPath
	if targetDisp == "" {
		targetDisp = h.TargetHostID
	}
	ui.Column(c.Key(fmt.Sprintf("sync-history-row:%d:%d", h.ID, idx))).FillWidth().Padding(10, 2).Gap(3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Size(7, 7).Radius(99).Background(statusColor)
			ui.Text(c, h.FileName).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().Shrink(1)
			ui.Text(c, h.RelPath).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			ui.Text(c, a.formatSyncTime(h.CompletedAt, true)).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted).SingleLine()
			ui.Text(c, statusLabel).FontSize(11.5).FontWeight(600).TextColor(statusColor).SingleLine()
		})
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(6).Padding(0, 15, 0, 15).Children(func() {
			ui.Text(c, a.tf("sync.history_target", targetName, targetDisp)).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
		})
		if failed && strings.TrimSpace(h.Error) != "" {
			ui.Box(c).FillWidth().Padding(0, 15, 0, 15).Children(func() {
				ui.Text(c, h.Error).FontSize(11.5).TextColor(p.AccentDanger)
			})
		}
	})
}

// ---- Inspector sync metadata block ----

func (a *App) viewSyncInspectorSection(c *ui.Context, ent provider.Entry) {
	if ent.HostID != provider.LocalHostID || ent.IsDir || ent.Path == "" {
		return
	}
	m := a.syncManager()
	if m == nil {
		return
	}
	rows := m.FileStates(ent.Path)
	if len(rows) == 0 {
		return
	}
	p := a.palette
	ui.Column(c.Key("inspector-sync-section")).FillWidth().Gap(7).Children(func() {
		ui.Text(c, a.t("sync.meta_title")).FontSize(13).FontWeight(600).TextColor(p.TextPrimary)
		for _, row := range rows {
			targetName := row.TargetHostName
			if targetName == "" {
				targetName = "—"
			}
			targetDisp := row.TargetDisplayPath
			statusText := a.syncStateWord(row.Status)
			statusColor := a.syncStateColor(row.Status)
			ui.Column(c.Key("inspector-sync:"+row.ConfigID)).FillWidth().Padding(8, 10).Radius(8).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(4).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, a.tf("sync.history_target", targetName, targetDisp)).FontSize(12).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0).Grow(1)
					if !row.Enabled {
						ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgActive).Children(func() {
							ui.Text(c, a.t("sync.meta_disabled")).FontSize(10).FontWeight(500).TextColor(p.TextMuted).SingleLine()
						})
					}
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, statusText).FontSize(11.5).FontWeight(600).TextColor(statusColor).SingleLine()
					ui.Text(c, "·").FontSize(11.5).TextColor(p.TextMuted)
					ui.Text(c, a.formatSyncTime(row.LastAttemptAt, false)).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
				})
			})
		}
	})
}

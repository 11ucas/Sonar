package mainwin

import (
	"context"
	"errors"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/plans"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// savedPlanDraft is the editable form state for creating or editing a plan.
type savedPlanDraft struct {
	Name           string
	LeftHostID     string
	LeftPath       string
	RightHostID    string
	RightPath      string
	Direction      apply.Direction
	DeleteExtras   bool
	IncludeText    string
	ExcludeText    string
	AllowWeak      bool
	AllowConflicts bool
	Hash           bool
	VerifyRetries  string
	ScheduleMode   string
	DailyTime      string
	Enabled        bool
}

func (a *App) refreshSettingsPlans() {
	if a == nil {
		return
	}
	if a.eng == nil || a.eng.SavedPlans == nil {
		a.savedPlans = nil
		a.savedPlansErr = a.t("plans.err_unavailable")
		return
	}
	a.savedPlans = a.eng.SavedPlans.Plans()
	a.savedPlansErr = ""
}

func (a *App) handleSavedPlansChange() {
	if a == nil {
		return
	}
	win := a.win
	update := func() {
		if a.settingsOpen && a.settingsTab == SettingsTabPlans {
			a.refreshSettingsPlans()
		}
		if win != nil && a.win != nil {
			a.win.Invalidate()
		}
	}
	if win != nil {
		go win.Update(update)
		return
	}
	update()
}

func (a *App) savedPlanPathBase(hostID provider.HostID, p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if hostID == provider.LocalHostID {
		return filepath.Base(filepath.Clean(p))
	}
	p = strings.TrimRight(strings.ReplaceAll(p, "\\", "/"), "/")
	base := pathpkg.Base(p)
	if base == "." || base == "/" {
		return p
	}
	return base
}

func (a *App) savedPlanHostName(id provider.HostID) string {
	if id == "" {
		return ""
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(id); ok && p != nil {
			if name := strings.TrimSpace(p.DisplayName()); name != "" {
				return name
			}
		}
	}
	if id == provider.LocalHostID {
		return a.t("compare_plan.local_device")
	}
	return string(id)
}

func (a *App) savedPlanHostHome(id provider.HostID) string {
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(id); ok && p != nil {
			if home := strings.TrimSpace(p.HomeDir()); home != "" {
				return home
			}
		}
	}
	if id == provider.LocalHostID {
		return a.homeDir
	}
	return ""
}

func (a *App) savedPlanHostOptions(current string) []syncSelectOption {
	seen := map[string]bool{}
	var opts []syncSelectOption
	add := func(id, label string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		opts = append(opts, syncSelectOption{Value: id, Label: label})
	}
	if a.eng != nil && a.eng.Registry != nil {
		for _, info := range a.eng.Registry.Hosts() {
			label := strings.TrimSpace(info.Name)
			if label == "" {
				label = string(info.ID)
			}
			if info.Badge != "" {
				label += " (" + info.Badge + ")"
			}
			if !info.Online {
				label += " · " + a.t("compare_plan.offline_suffix")
			}
			add(string(info.ID), label)
		}
	}
	locLabel := a.t("compare_plan.local_device")
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(provider.LocalHostID); ok && p != nil && strings.TrimSpace(p.DisplayName()) != "" {
			locLabel = p.DisplayName()
		}
	}
	add(string(provider.LocalHostID), locLabel)
	if current != "" && !seen[current] {
		add(current, a.tf("compare_plan.host_missing_label", current))
	}
	if len(opts) > 1 && opts[len(opts)-1].Value == string(provider.LocalHostID) {
		// Keep the local device first for quick manual plans.
		local := opts[len(opts)-1]
		copy(opts[1:], opts[:len(opts)-1])
		opts[0] = local
	}
	return opts
}

func (a *App) savedPlanHostSelect(c *ui.Context, key string, value *string, width float32) {
	if a.savedPlanSelectOpen == nil {
		a.savedPlanSelectOpen = map[string]*bool{}
	}
	openPtr := a.savedPlanSelectOpen[key]
	if openPtr == nil {
		openPtr = new(bool)
		a.savedPlanSelectOpen[key] = openPtr
	}
	options := a.savedPlanHostOptions(*value)
	lgOpts := make([]lg.SelectOption, 0, len(options))
	for _, opt := range options {
		lgOpts = append(lgOpts, lg.SelectOption{Value: opt.Value, Label: opt.Label})
	}
	a.glassSelect(c, key, value, lgOpts, width, a.t("compare_plan.host"), nil, func(open bool) {
		*openPtr = open
	})
}

func parsePlanRuleText(text string) ([]compare.Rule, error) {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	if len(parts) == 0 {
		return nil, nil
	}
	rules := make([]compare.Rule, 0, len(parts))
	for _, raw := range parts {
		pattern := strings.TrimSpace(raw)
		if pattern == "" {
			continue
		}
		rules = append(rules, compare.Rule{Type: compare.RuleGlob, Pattern: pattern})
	}
	if len(rules) == 0 {
		return nil, nil
	}
	normalized, err := compare.NormalizeRules(rules)
	if err != nil {
		return nil, &plans.ValidationError{Code: "invalid_rule", Detail: err.Error()}
	}
	return normalized, nil
}

func planRulesText(rules []compare.Rule) string {
	if len(rules) == 0 {
		return ""
	}
	parts := make([]string, 0, len(rules))
	for _, r := range rules {
		switch r.Type {
		case compare.RuleGlob:
			if strings.TrimSpace(r.Pattern) != "" {
				parts = append(parts, r.Pattern)
			}
		case compare.RuleSuffix:
			if strings.TrimSpace(r.Suffix) != "" {
				parts = append(parts, "*."+r.Suffix)
			}
		}
	}
	return strings.Join(parts, ", ")
}

func (a *App) savedPlanErrText(err error) string {
	if err == nil {
		return ""
	}
	var ve *plans.ValidationError
	if errors.As(err, &ve) {
		switch ve.Code {
		case "name_required":
			return a.t("plans.err.name_required")
		case "name_too_long":
			return a.t("plans.err.name_too_long")
		case "host_required":
			return a.t("plans.err.host_required")
		case "path_required":
			return a.t("plans.err.path_required")
		case "path_absolute":
			return a.t("plans.err.path_absolute")
		case "same_side":
			return a.t("plans.err.same_side")
		case "invalid_direction":
			return a.t("plans.err.invalid_direction")
		case "invalid_rule":
			return a.tf("plans.err.invalid_rule", ve.Detail)
		case "invalid_mode":
			return a.t("plans.err.invalid_mode")
		case "invalid_schedule":
			return a.t("plans.err.invalid_schedule")
		case "invalid_verify_retries":
			return a.t("plans.err.invalid_verify_retries")
		case "manual_schedule":
			return a.t("plans.err.manual_schedule")
		case "not_found":
			return a.t("plans.err.not_found")
		}
	}
	switch {
	case errors.Is(err, plans.ErrPlanRunning):
		return a.t("plans.err.running")
	case errors.Is(err, plans.ErrPlanNotFound):
		return a.t("plans.err.not_found")
	case errors.Is(err, plans.ErrManagerClosed):
		return a.t("plans.err_unavailable")
	}
	return a.tf("plans.err.generic", err.Error())
}

func (a *App) newSavedPlanDraft() savedPlanDraft {
	leftHost := provider.LocalHostID
	leftPath := a.homeDir
	if t := a.curTab(); t != nil && t.CategoryID == "" && !t.trashView() && strings.TrimSpace(t.Dir) != "" {
		leftHost = t.HostID
		leftPath = t.Dir
	}
	rightHost := provider.LocalHostID
	rightPath := ""
	if leftHost != provider.LocalHostID || filepath.Clean(leftPath) != filepath.Clean(a.homeDir) {
		rightPath = a.homeDir
	}
	return savedPlanDraft{
		LeftHostID: string(leftHost), LeftPath: leftPath,
		RightHostID: string(rightHost), RightPath: rightPath,
		Direction: apply.LeftToRight, Hash: true,
		VerifyRetries: strconv.Itoa(plans.DefaultVerifyRetries),
		ScheduleMode:  plans.ScheduleManual, DailyTime: plans.DefaultDailyTime,
	}
}

func (a *App) openSavedPlanNew() {
	a.savedPlanDraftID = ""
	a.savedPlanDraft = a.newSavedPlanDraft()
	a.savedPlanDraftErr = ""
	a.savedPlanDraftConfirm = ""
	a.savedPlanDraftFromCompare = false
	a.savedPlanSelectOpen = map[string]*bool{}
	a.savedPlanDraftOpen = true
}

func (a *App) openSavedPlanEdit(id string) {
	if a.eng == nil || a.eng.SavedPlans == nil {
		return
	}
	plan, ok := a.eng.SavedPlans.Get(id)
	if !ok {
		if a.savedPlanRunErr == nil {
			a.savedPlanRunErr = map[string]string{}
		}
		a.savedPlanRunErr[id] = a.t("plans.err.not_found")
		return
	}
	mode := plan.ScheduleMode
	if mode == "" {
		mode = plans.ScheduleManual
	}
	timeOfDay := plan.DailyTime
	if timeOfDay == "" {
		timeOfDay = plans.DefaultDailyTime
	}
	retries := plan.VerifyRetries
	if retries <= 0 {
		retries = plans.DefaultVerifyRetries
	}
	a.savedPlanDraftID = id
	a.savedPlanDraft = savedPlanDraft{
		Name:       plan.Name,
		LeftHostID: string(plan.Left.HostID), LeftPath: plan.Left.Path,
		RightHostID: string(plan.Right.HostID), RightPath: plan.Right.Path,
		Direction: plan.Direction, DeleteExtras: plan.DeleteExtras,
		IncludeText: planRulesText(plan.Include), ExcludeText: planRulesText(plan.Exclude),
		AllowWeak: plan.AllowWeak, AllowConflicts: plan.AllowConflicts,
		Hash: plan.Hash, VerifyRetries: strconv.Itoa(retries),
		ScheduleMode: mode, DailyTime: timeOfDay, Enabled: plan.Enabled,
	}
	a.savedPlanDraftErr = ""
	a.savedPlanDraftConfirm = ""
	a.savedPlanDraftFromCompare = false
	a.savedPlanSelectOpen = map[string]*bool{}
	a.savedPlanDraftOpen = true
}

func (a *App) closeSavedPlanDraft() {
	a.savedPlanDraftOpen = false
	a.savedPlanDraftID = ""
	a.savedPlanDraft = savedPlanDraft{}
	a.savedPlanDraftErr = ""
	a.savedPlanDraftConfirm = ""
	a.savedPlanDraftFromCompare = false
	a.savedPlanSelectOpen = nil
}

func (a *App) openComparePlanSavePlan() {
	st := &a.comparePlan
	if !a.validateComparePlanForm() {
		st.CompareErr = ""
		return
	}
	dir := st.Direction
	if !dir.Valid() {
		dir = apply.LeftToRight
	}
	leftPath := strings.TrimSpace(st.Left.Path)
	rightPath := strings.TrimSpace(st.Right.Path)
	name := a.tf("plans.default_name_fmt",
		a.comparePlanHostName(st.Left.HostID), a.savedPlanPathBase(st.Left.HostID, leftPath),
		a.comparePlanHostName(st.Right.HostID), a.savedPlanPathBase(st.Right.HostID, rightPath))
	a.savedPlanDraftID = ""
	a.savedPlanDraft = savedPlanDraft{
		Name:       name,
		LeftHostID: string(st.Left.HostID), LeftPath: leftPath,
		RightHostID: string(st.Right.HostID), RightPath: rightPath,
		Direction: dir, DeleteExtras: st.DeleteExtras,
		AllowWeak: st.AllowWeak, AllowConflicts: st.AllowConflicts,
		Hash: st.Hash, VerifyRetries: strconv.Itoa(plans.DefaultVerifyRetries),
		ScheduleMode: plans.ScheduleManual, DailyTime: plans.DefaultDailyTime,
	}
	a.savedPlanDraftErr = ""
	a.savedPlanDraftConfirm = ""
	a.savedPlanDraftFromCompare = true
	a.savedPlanSelectOpen = map[string]*bool{}
	a.savedPlanDraftOpen = true
}

func (a *App) savedPlanDraftInput() (plans.Input, error) {
	d := a.savedPlanDraft
	include, err := parsePlanRuleText(d.IncludeText)
	if err != nil {
		return plans.Input{}, err
	}
	exclude, err := parsePlanRuleText(d.ExcludeText)
	if err != nil {
		return plans.Input{}, err
	}
	retries := 0
	if txt := strings.TrimSpace(d.VerifyRetries); txt != "" {
		v, convErr := strconv.Atoi(txt)
		if convErr != nil || v < 0 {
			return plans.Input{}, &plans.ValidationError{Code: "invalid_verify_retries"}
		}
		retries = v
	}
	dir := d.Direction
	if !dir.Valid() {
		dir = apply.LeftToRight
	}
	return plans.NormalizeInput(plans.Input{
		Name:      d.Name,
		Left:      compare.Side{HostID: provider.HostID(d.LeftHostID), Path: d.LeftPath},
		Right:     compare.Side{HostID: provider.HostID(d.RightHostID), Path: d.RightPath},
		Direction: dir, DeleteExtras: d.DeleteExtras,
		Include: include, Exclude: exclude,
		AllowWeak: d.AllowWeak, AllowConflicts: d.AllowConflicts,
		Hash: d.Hash, VerifyRetries: retries,
		ScheduleMode: d.ScheduleMode, DailyTime: d.DailyTime, Enabled: d.Enabled,
	})
}

func (a *App) saveSavedPlanDraft() {
	if a.eng == nil || a.eng.SavedPlans == nil {
		a.savedPlanDraftErr = a.t("plans.err_unavailable")
		return
	}
	in, err := a.savedPlanDraftInput()
	if err != nil {
		a.savedPlanDraftErr = a.savedPlanErrText(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	id := a.savedPlanDraftID
	fromCompare := a.savedPlanDraftFromCompare
	var saved plans.Plan
	if id == "" {
		saved, err = a.eng.CreateSavedPlan(ctx, in)
	} else {
		saved, err = a.eng.UpdateSavedPlan(ctx, id, in)
	}
	if err != nil {
		a.savedPlanDraftErr = a.savedPlanErrText(err)
		return
	}
	a.closeSavedPlanDraft()
	a.refreshSettingsPlans()
	if fromCompare {
		a.comparePlan.SaveNotice = a.tf("compare_plan.saved_plan", saved.Name)
	}
}

func (a *App) savedPlanConfirmAllow(confirm bool) {
	kind := a.savedPlanDraftConfirm
	a.savedPlanDraftConfirm = ""
	if !confirm || kind == "" {
		return
	}
	switch kind {
	case "weak":
		a.savedPlanDraft.AllowWeak = true
	case "conflicts":
		a.savedPlanDraft.AllowConflicts = true
	}
}

func (a *App) savedPlanOnUI(fn func()) {
	if a == nil || fn == nil {
		return
	}
	if a.win != nil {
		a.win.Update(func() {
			fn()
			if a.win != nil {
				a.win.Invalidate()
			}
		})
		return
	}
	fn()
}

func (a *App) runSavedPlanAsync(fn func()) {
	if a.savedPlanAsyncFn != nil {
		a.savedPlanAsyncFn(fn)
		return
	}
	go fn()
}

func (a *App) runSavedPlan(id string) {
	if a.eng == nil || a.eng.SavedPlans == nil {
		if a.savedPlanRunErr == nil {
			a.savedPlanRunErr = map[string]string{}
		}
		a.savedPlanRunErr[id] = a.t("plans.err_unavailable")
		return
	}
	if a.savedPlanBusy == nil {
		a.savedPlanBusy = map[string]bool{}
	}
	if a.savedPlanRunErr == nil {
		a.savedPlanRunErr = map[string]string{}
	}
	if a.savedPlanBusy[id] || a.eng.SavedPlans.IsRunning(id) {
		return
	}
	a.savedPlanBusy[id] = true
	delete(a.savedPlanRunErr, id)
	manager := a.eng.SavedPlans
	a.runSavedPlanAsync(func() {
		res, err := manager.Run(context.Background(), id)
		a.savedPlanOnUI(func() {
			delete(a.savedPlanBusy, id)
			if a.savedPlanRunErr == nil {
				a.savedPlanRunErr = map[string]string{}
			}
			if res != nil && res.Error != "" {
				a.savedPlanRunErr[id] = res.Error
			} else if err != nil {
				a.savedPlanRunErr[id] = a.savedPlanErrText(err)
			} else {
				delete(a.savedPlanRunErr, id)
			}
			a.refreshSettingsPlans()
		})
	})
}

func (a *App) setSavedPlanEnabled(id string, enabled bool) {
	if a.eng == nil || a.eng.SavedPlans == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.eng.SetSavedPlanEnabled(ctx, id, enabled); err != nil {
		if a.savedPlanRunErr == nil {
			a.savedPlanRunErr = map[string]string{}
		}
		a.savedPlanRunErr[id] = a.savedPlanErrText(err)
	}
	a.refreshSettingsPlans()
}

func (a *App) confirmDeleteSavedPlan(pl plans.Plan) {
	a.confirmThen(&confirmRequest{
		title:       a.t("plans.delete_title"),
		message:     a.tf("plans.delete_message", pl.Name),
		action:      a.t("plans.delete_action"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if !confirmed || a.eng == nil || a.eng.SavedPlans == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.eng.DeleteSavedPlan(ctx, pl.ID); err != nil {
			if a.savedPlanRunErr == nil {
				a.savedPlanRunErr = map[string]string{}
			}
			a.savedPlanRunErr[pl.ID] = a.savedPlanErrText(err)
		} else {
			delete(a.savedPlanRunErr, pl.ID)
		}
		a.refreshSettingsPlans()
		if a.win != nil {
			a.win.Invalidate()
		}
	})
}

func (a *App) savedPlanStatusLabel(status string) string {
	switch status {
	case plans.StatusSuccess:
		return a.t("compare_plan.result.status_completed")
	case plans.StatusPartial:
		return a.t("compare_plan.result.status_partial")
	case plans.StatusFailed:
		return a.t("compare_plan.result.status_failed")
	case plans.StatusCanceled:
		return a.t("compare_plan.result.status_canceled")
	case plans.StatusBlocked:
		return a.t("plans.status_blocked")
	default:
		return ""
	}
}

func (a *App) savedPlanScheduleLabel(pl plans.Plan) string {
	if pl.ScheduleMode == plans.ScheduleDaily {
		if pl.Enabled {
			return a.tf("plans.schedule_daily", pl.DailyTime)
		}
		return a.tf("plans.schedule_daily_paused", pl.DailyTime)
	}
	return a.t("plans.schedule_manual")
}

func (a *App) viewSettingsPlans(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Padding(4, 28, 12, 28).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("plans.desc")).FontSize(12).TextColor(p.TextMuted)
			})
			newBtn := a.glassPrimaryButton(c, "plans-new-btn", a.t("plans.new"), theme.IconPlus, true)
			if newBtn.Clicked() {
				a.openSavedPlanNew()
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		})

		if a.savedPlansErr != "" {
			ui.Row(c.Key("plans-unavailable")).FillWidth().Padding(8, 28, 10, 28).Children(func() {
				ui.Box(c).FillWidth().Padding(9, 12).Radius(8).Background(p.BgCanvas).Border(1, p.AccentDanger).Children(func() {
					ui.Text(c, a.savedPlansErr).FontSize(11.5).TextColor(p.AccentDanger)
				})
			})
		}

		if len(a.savedPlans) == 0 {
			ui.Column(c.Key("plans-empty")).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Padding(20, 40, 60, 40).Children(func() {
				ui.Box(c).Size(46, 46).Radius(14).Background(p.BgCanvas).Border(1, p.BorderSubtle).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, theme.IconClock).Size(22, 22).TextColor(p.TextMuted)
				})
				ui.Text(c, a.t("plans.empty_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.t("plans.empty_desc")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
				emptyBtn := a.glassPrimaryButton(c, "plans-empty-new", a.t("plans.new"), theme.IconPlus, true)
				if emptyBtn.Clicked() {
					a.openSavedPlanNew()
					if a.win != nil {
						a.win.Invalidate()
					}
				}
			})
			return
		}

		ui.Scroll(c.Key("plans-list-scroll")).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(4, 28, 22, 28).Gap(10).Children(func() {
				for _, pl := range a.savedPlans {
					a.viewSavedPlanRow(c, pl)
				}
			})
		})
	})
}

func (a *App) viewSavedPlanRow(c *ui.Context, pl plans.Plan) {
	p := a.palette
	running := a.savedPlanBusy[pl.ID] || (a.eng != nil && a.eng.SavedPlans != nil && a.eng.SavedPlans.IsRunning(pl.ID))
	row := ui.Row(c.Key("plan-row:"+pl.ID)).FillWidth().Padding(12, 14).Gap(10).AlignItems(ui.Center).
		Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle)
	if row.Hovered() {
		row.Border(1, p.BorderStrong)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, theme.IconClock).Size(14, 14).TextColor(p.TextSecondary)
				ui.Text(c, pl.Name).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().Shrink(0)
				dirLabel := a.t("compare_plan.plan.dir_lr")
				if pl.Direction == apply.RightToLeft {
					dirLabel = a.t("compare_plan.plan.dir_rl")
				}
				a.comparePlanBadge(c, "plan-dir:"+pl.ID, dirLabel, p.TextSecondary, p.BgSidebar)
				if pl.ScheduleMode == plans.ScheduleDaily {
					schedFg := p.TextMuted
					if pl.Enabled {
						schedFg = p.AccentInfo
					}
					a.comparePlanBadge(c, "plan-sched:"+pl.ID, a.savedPlanScheduleLabel(pl), schedFg, p.BgSidebar)
				}
			})
			ui.Text(c, a.tf("plans.row_scope", a.savedPlanHostName(pl.Left.HostID), pl.Left.Path, a.savedPlanHostName(pl.Right.HostID), pl.Right.Path)).
				FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
				if pl.ScheduleMode != plans.ScheduleDaily {
					ui.Text(c, a.savedPlanScheduleLabel(pl)).FontSize(11.5).TextColor(p.TextMuted).SingleLine().Shrink(0)
					ui.Text(c, "·").FontSize(11.5).TextColor(p.TextMuted).Shrink(0)
				}
				if pl.LastRunAt == 0 {
					ui.Text(c, a.t("plans.never_run")).FontSize(11.5).TextColor(p.TextMuted).SingleLine().Shrink(0)
				} else {
					statusLabel := a.savedPlanStatusLabel(pl.LastStatus)
					statusFg := p.TextSecondary
					statusBg := p.BgSidebar
					switch pl.LastStatus {
					case plans.StatusSuccess:
						statusFg = p.AccentSuccess
						statusBg = p.AccentSuccess.Alpha(0.12)
					case plans.StatusPartial:
						statusFg = p.AccentWarning
						statusBg = p.AccentWarning.Alpha(0.13)
					case plans.StatusFailed:
						statusFg = p.AccentDanger
						statusBg = p.AccentDanger.Alpha(0.13)
					case plans.StatusBlocked:
						statusFg = p.AccentWarning
						statusBg = p.AccentWarning.Alpha(0.13)
					}
					if statusLabel != "" {
						a.comparePlanBadge(c, "plan-status:"+pl.ID, statusLabel, statusFg, statusBg)
					}
					ui.Text(c, comparePlanFormatTime(time.UnixMilli(pl.LastRunAt))).FontSize(11.5).TextColor(p.TextMuted).SingleLine().Shrink(0)
					if pl.LastSummary.Total > 0 || pl.LastSummary.Success > 0 || pl.LastSummary.Failed > 0 || pl.LastSummary.Skipped > 0 {
						ui.Text(c, a.tf("plans.last_summary_fmt", pl.LastSummary.Success, pl.LastSummary.Skipped, pl.LastSummary.Failed)).
							FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
					}
				}
			})
			errText := ""
			if msg := a.savedPlanRunErr[pl.ID]; msg != "" {
				errText = msg
			} else if pl.LastError != "" {
				errText = pl.LastError
			}
			if errText != "" {
				ui.Text(c, a.tf("plans.last_error", errText)).FontSize(11).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
			}
		})

		actions := ui.Row(c.Key("plan-row-actions:" + pl.ID)).Gap(4).AlignItems(ui.Center)
		actions.Children(func() {
			runLabel := a.t("plans.run")
			if running {
				runLabel = a.t("plans.running")
			}
			runBtn := a.glassButton(c, "plan-run:"+pl.ID, runLabel, glassControlNeutral, theme.IconPlay, true).Disabled(running)
			if !running && runBtn.Clicked() {
				a.runSavedPlan(pl.ID)
				if a.win != nil {
					a.win.Invalidate()
				}
			}
			if pl.ScheduleMode == plans.ScheduleDaily {
				toggleLabel := a.t("plans.pause")
				if !pl.Enabled {
					toggleLabel = a.t("plans.resume")
				}
				toggleBtn := a.glassButton(c, "plan-toggle:"+pl.ID, toggleLabel, glassControlNeutral, nil, true)
				if toggleBtn.Clicked() {
					a.setSavedPlanEnabled(pl.ID, !pl.Enabled)
					if a.win != nil {
						a.win.Invalidate()
					}
				}
			}
			editTip := a.t("plans.edit")
			editBtn := a.glassIconButton(c, "plan-edit:"+pl.ID, editTip+" "+pl.Name, theme.IconEdit, 28)
			a.glassTooltip(c, editBtn, editTip)
			if editBtn.Clicked() {
				a.openSavedPlanEdit(pl.ID)
				if a.win != nil {
					a.win.Invalidate()
				}
			}
			deleteTip := a.t("plans.delete")
			deleteBtn := a.glassIconButton(c, "plan-delete:"+pl.ID, deleteTip+" "+pl.Name, theme.IconTrash, 28)
			a.glassTooltip(c, deleteBtn, deleteTip)
			if deleteBtn.Clicked() {
				a.confirmDeleteSavedPlan(pl)
			}
		})
	})
}

func (a *App) viewSavedPlanDraftModal(c *ui.Context) {
	p := a.palette
	d := &a.savedPlanDraft
	title := a.t("plans.draft_new_title")
	if a.savedPlanDraftID != "" {
		title = a.t("plans.draft_edit_title")
	}
	ui.Column(c.Key("saved-plan-edit-modal")).Width(720).Children(func() {
		ui.Row(c).FillWidth().Padding(13, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconClock).Size(14, 14).TextColor(p.AccentInfo)
			})
			ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			a.viewModalCloseButton(c, "saved-plan-edit-close", false, a.closeSavedPlanDraft)
		})

		ui.Scroll(c.Key("saved-plan-edit-scroll")).Height(545).Children(func() {
			ui.Column(c).FillWidth().Padding(13, 20, 12, 20).Gap(12).Children(func() {
				// Name
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, a.t("plans.field_name")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
					nameField := a.glassTextField(c, "plan-name", &d.Name, a.t("plans.field_name"), a.t("plans.field_name_placeholder")).Grow(1).MinWidth(0)
					_ = nameField
				})

				// Left and right sides
				for _, side := range []int{0, 1} {
					ui.Column(c).FillWidth().Gap(5).Children(func() {
						titleKey := "plans.field_left"
						if side == 1 {
							titleKey = "plans.field_right"
						}
						ui.Text(c, a.t(titleKey)).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
						if side == 0 {
							oldHost := d.LeftHostID
							a.savedPlanHostSelect(c, "plan-host-left", &d.LeftHostID, 300)
							if d.LeftHostID != oldHost {
								if home := a.savedPlanHostHome(provider.HostID(d.LeftHostID)); home != "" {
									d.LeftPath = home
								}
								a.savedPlanDraftErr = ""
							}
							pathField := a.glassTextField(c, "plan-left-path", &d.LeftPath, a.t("compare_plan.path"), a.t("compare_plan.path_placeholder")).Grow(1).MinWidth(0)
							_ = pathField
						} else {
							oldHost := d.RightHostID
							a.savedPlanHostSelect(c, "plan-host-right", &d.RightHostID, 300)
							if d.RightHostID != oldHost {
								if home := a.savedPlanHostHome(provider.HostID(d.RightHostID)); home != "" {
									d.RightPath = home
								}
								a.savedPlanDraftErr = ""
							}
							pathField := a.glassTextField(c, "plan-right-path", &d.RightPath, a.t("compare_plan.path"), a.t("compare_plan.path_placeholder")).Grow(1).MinWidth(0)
							_ = pathField
						}
					})
				}

				// Direction
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, a.t("plans.field_direction")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
					dirIdx := 0
					if d.Direction == apply.RightToLeft {
						dirIdx = 1
					}
					prev := dirIdx
					a.glassSegmentedEl(c, "plan-direction", &dirIdx, []string{a.t("compare_plan.plan.dir_lr"), a.t("compare_plan.plan.dir_rl")}, a.t("plans.field_direction"))
					if dirIdx != prev {
						if dirIdx == 1 {
							d.Direction = apply.RightToLeft
						} else {
							d.Direction = apply.LeftToRight
						}
					}
				})

				// Filters
				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Text(c, a.t("plans.field_filters")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
					ui.Text(c, a.t("plans.field_include")).FontSize(11).TextColor(p.TextSecondary)
					incField := a.glassTextField(c, "plan-include", &d.IncludeText, a.t("plans.field_include"), a.t("plans.field_include_placeholder")).Grow(1).MinWidth(0)
					_ = incField
					ui.Text(c, a.t("plans.field_exclude")).FontSize(11).TextColor(p.TextSecondary)
					excField := a.glassTextField(c, "plan-exclude", &d.ExcludeText, a.t("plans.field_exclude"), a.t("plans.field_exclude_placeholder")).Grow(1).MinWidth(0)
					_ = excField
					ui.Text(c, a.t("plans.field_filters_hint")).FontSize(10.5).TextColor(p.TextMuted)
				})

				// Safety & execution
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, a.t("plans.field_options")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
					del := d.DeleteExtras
					if a.comparePlanCheckbox(c, "plan-chk-delete-extras", a.t("plans.field_delete_extras"), &del, false) {
						d.DeleteExtras = !d.DeleteExtras
					}
					hash := d.Hash
					if a.comparePlanCheckbox(c, "plan-chk-hash", a.t("plans.field_hash"), &hash, false) {
						d.Hash = !d.Hash
					}
					weak := d.AllowWeak
					if a.comparePlanCheckbox(c, "plan-chk-allow-weak", a.t("plans.field_allow_weak"), &weak, false) {
						if d.AllowWeak {
							d.AllowWeak = false
							a.savedPlanDraftConfirm = ""
						} else {
							a.savedPlanDraftConfirm = "weak"
						}
					}
					conf := d.AllowConflicts
					if a.comparePlanCheckbox(c, "plan-chk-allow-conflicts", a.t("plans.field_allow_conflicts"), &conf, false) {
						if d.AllowConflicts {
							d.AllowConflicts = false
							a.savedPlanDraftConfirm = ""
						} else {
							a.savedPlanDraftConfirm = "conflicts"
						}
					}
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, a.t("plans.field_verify_retries")).FontSize(11.5).TextColor(p.TextSecondary)
						retryField := a.glassTextField(c, "plan-verify-retries", &d.VerifyRetries, a.t("plans.field_verify_retries"), a.t("plans.field_verify_retries_placeholder")).Width(100)
						_ = retryField
					})
					if a.savedPlanDraftConfirm == "weak" || a.savedPlanDraftConfirm == "conflicts" {
						kind := a.savedPlanDraftConfirm
						titleKey := "plans.allow_weak_confirm_title"
						descKey := "plans.allow_weak_confirm_desc"
						if kind == "conflicts" {
							titleKey = "plans.allow_conflicts_confirm_title"
							descKey = "plans.allow_conflicts_confirm_desc"
						}
						ui.Column(c.Key("plan-confirm-allow")).FillWidth().Padding(9, 12).Gap(7).Radius(8).
							Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
								ui.Icon(c, theme.IconWarning).Size(14, 14).TextColor(p.AccentDanger)
								ui.Text(c, a.t(titleKey)).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
							})
							ui.Text(c, a.t(descKey)).FontSize(11).TextColor(p.TextSecondary)
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Spacer(c)
								cancel := a.glassButton(c, "plan-confirm-allow-cancel", a.t("dialog.cancel"), glassControlNeutral, nil, true)
								if cancel.Clicked() {
									a.savedPlanConfirmAllow(false)
								}
								confirm := a.glassButton(c, "plan-confirm-allow-yes", a.t("plans.confirm_allow"), glassControlDanger, nil, true)
								if confirm.Clicked() {
									a.savedPlanConfirmAllow(true)
									if a.win != nil {
										a.win.Invalidate()
									}
								}
							})
						})
					}
				})

				// Schedule
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, a.t("plans.field_schedule")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
					modeIdx := 0
					if d.ScheduleMode == plans.ScheduleDaily {
						modeIdx = 1
					}
					prev := modeIdx
					a.glassSegmentedEl(c, "plan-schedule-mode", &modeIdx, []string{a.t("plans.schedule_mode_manual"), a.t("plans.schedule_mode_daily")}, a.t("plans.field_schedule"))
					if modeIdx != prev {
						if modeIdx == 1 {
							d.ScheduleMode = plans.ScheduleDaily
							d.Enabled = true
							if strings.TrimSpace(d.DailyTime) == "" {
								d.DailyTime = plans.DefaultDailyTime
							}
						} else {
							d.ScheduleMode = plans.ScheduleManual
							d.Enabled = false
						}
					}
					if d.ScheduleMode == plans.ScheduleDaily {
						ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Text(c, a.t("plans.field_daily_time")).FontSize(11.5).TextColor(p.TextSecondary)
							dayField := a.glassTextField(c, "plan-daily-time", &d.DailyTime, a.t("plans.field_daily_time"), a.t("plans.field_daily_time_placeholder")).Width(120)
							_ = dayField
						})
						enabled := d.Enabled
						if a.comparePlanCheckbox(c, "plan-chk-enabled", a.t("plans.field_enabled"), &enabled, false) {
							d.Enabled = !d.Enabled
						}
					} else {
						ui.Text(c, a.t("plans.schedule_manual_hint")).FontSize(10.5).TextColor(p.TextMuted)
					}
				})

				if a.savedPlanDraftErr != "" {
					ui.Text(c, a.savedPlanDraftErr).FontSize(11.5).TextColor(p.AccentDanger)
				}
			})
		})

		ui.Row(c.Key("saved-plan-edit-footer")).FillWidth().Padding(12, 20).AlignItems(ui.Center).Gap(9).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Spacer(c)
			cancel := a.glassButton(c, "plan-draft-cancel", a.t("plans.cancel"), glassControlNeutral, nil, true)
			if cancel.Clicked() {
				a.closeSavedPlanDraft()
				if a.win != nil {
					a.win.Invalidate()
				}
			}
			save := a.glassPrimaryButton(c, "plan-draft-save", a.t("plans.save"), nil, true)
			if save.Clicked() {
				a.saveSavedPlanDraft()
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		})
	})
}

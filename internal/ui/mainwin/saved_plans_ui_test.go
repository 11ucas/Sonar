package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/plans"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newSavedPlanUITestApp(t *testing.T, tmp string) (*App, *engine.Engine) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             filepath.Join(tmp, "plans-ui.db"),
		IdentityDir:        filepath.Join(tmp, "identity"),
		UserPluginsDir:     filepath.Join(tmp, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(eng, tmp)
	t.Cleanup(func() {
		app.Close()
		_ = eng.Close()
	})
	return app, eng
}

func TestSavedPlanDraftHelpersAndValidationErrors(t *testing.T) {
	rules, err := parsePlanRuleText("*.txt; docs/**\n*.md")
	if err != nil || len(rules) != 3 {
		t.Fatalf("parse rules = %+v err=%v", rules, err)
	}
	if rules[0].Type != compare.RuleGlob || rules[0].Pattern != "*.txt" || rules[2].Pattern != "*.md" {
		t.Fatalf("unexpected rules: %+v", rules)
	}
	if got := planRulesText(rules); got != "*.txt, docs/**, *.md" {
		t.Fatalf("rules text = %q", got)
	}
	if _, err := parsePlanRuleText("*.txt, *.txt"); err == nil {
		t.Fatal("duplicate glob rules should fail validation")
	}
	if got, err := parsePlanRuleText(" , ; "); err != nil || len(got) != 0 {
		t.Fatalf("empty rule text = %+v err=%v", got, err)
	}

	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	leftPath := t.TempDir()
	rightPath := t.TempDir()
	app.savedPlanDraft = savedPlanDraft{
		Name:       "",
		LeftHostID: string(provider.LocalHostID), LeftPath: leftPath,
		RightHostID: string(provider.LocalHostID), RightPath: rightPath,
		Direction: apply.LeftToRight, Hash: true, VerifyRetries: "1",
		ScheduleMode: plans.ScheduleDaily, DailyTime: "02:00", Enabled: true,
	}
	if _, err := app.savedPlanDraftInput(); err == nil {
		t.Fatal("empty name should fail")
	} else if msg := app.savedPlanErrText(err); msg != app.t("plans.err.name_required") {
		t.Fatalf("empty name error = %q", msg)
	}
	app.savedPlanDraft.Name = "Plan"
	app.savedPlanDraft.RightPath = leftPath
	_, err = app.savedPlanDraftInput()
	if msg := app.savedPlanErrText(err); msg != app.t("plans.err.same_side") {
		t.Fatalf("same side error = %q", msg)
	}
	app.savedPlanDraft.RightPath = rightPath
	app.savedPlanDraft.VerifyRetries = "-1"
	_, err = app.savedPlanDraftInput()
	if msg := app.savedPlanErrText(err); msg != app.t("plans.err.invalid_verify_retries") {
		t.Fatalf("retries error = %q", msg)
	}
	app.savedPlanDraft.VerifyRetries = ""
	in, err := app.savedPlanDraftInput()
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := plans.NormalizeInput(in)
	if err != nil || normalized.VerifyRetries != plans.DefaultVerifyRetries || normalized.ScheduleMode != plans.ScheduleDaily || !normalized.Enabled {
		t.Fatalf("normalized input = %+v err=%v", normalized, err)
	}
	// Missing paths and relative paths produce localized validation copy.
	for code, key := range map[string]string{
		"name_too_long":     "plans.err.name_too_long",
		"host_required":     "plans.err.host_required",
		"path_required":     "plans.err.path_required",
		"path_absolute":     "plans.err.path_absolute",
		"invalid_direction": "plans.err.invalid_direction",
		"invalid_rule":      "plans.err.invalid_rule",
		"invalid_mode":      "plans.err.invalid_mode",
		"invalid_schedule":  "plans.err.invalid_schedule",
		"manual_schedule":   "plans.err.manual_schedule",
		"not_found":         "plans.err.not_found",
	} {
		if msg := app.savedPlanErrText(&plans.ValidationError{Code: code, Detail: "detail"}); msg == "" || (code != "invalid_rule" && msg != app.t(key)) {
			t.Fatalf("code %q -> %q (want key %q)", code, msg, key)
		}
	}
	if msg := app.savedPlanErrText(plans.ErrPlanRunning); msg != app.t("plans.err.running") {
		t.Fatalf("running error = %q", msg)
	}
}

func TestSavedPlanSettingsLifecycleRuleConfirmationAndManualRun(t *testing.T) {
	tmp := t.TempDir()
	left := filepath.Join(tmp, "left-dir")
	right := filepath.Join(tmp, "right-dir")
	writeComparePlanFixture(t, filepath.Join(left, "a.txt"), "hello plan")
	writeComparePlanFixture(t, filepath.Join(left, "same.txt"), "same")
	writeComparePlanFixture(t, filepath.Join(right, "same.txt"), "same")
	writeComparePlanFixture(t, filepath.Join(right, "extra.txt"), "extra")
	app, eng := newSavedPlanUITestApp(t, tmp)
	app.savedPlanAsyncFn = func(fn func()) { fn() }

	app.OpenSettingsModal(SettingsTabPlans)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if app.settingsTab != SettingsTabPlans || !tt.HasText(app.t("plans.empty_title")) {
		t.Fatalf("plans tab empty state missing: %v", tt.Texts())
	}

	clickNthRoleButton(t, tt, app.t("plans.new"), 0)
	if !app.savedPlanDraftOpen || app.savedPlanDraftID != "" {
		t.Fatalf("new plan modal did not open: open=%v id=%q", app.savedPlanDraftOpen, app.savedPlanDraftID)
	}
	if !tt.HasText(app.t("plans.draft_new_title")) || !tt.HasText(app.t("plans.field_filters")) || !tt.HasText(app.t("plans.field_schedule")) {
		t.Fatalf("draft modal labels missing: %v", tt.Texts())
	}

	// Fill model fields then save through the rendered button.
	app.savedPlanDraft.Name = "Nightly backup"
	app.savedPlanDraft.LeftHostID = string(provider.LocalHostID)
	app.savedPlanDraft.LeftPath = left
	app.savedPlanDraft.RightHostID = string(provider.LocalHostID)
	app.savedPlanDraft.RightPath = right
	app.savedPlanDraft.IncludeText = "*.txt"
	app.savedPlanDraft.DeleteExtras = true
	app.savedPlanDraft.Hash = true
	app.savedPlanDraft.ScheduleMode = plans.ScheduleDaily
	app.savedPlanDraft.DailyTime = "03:30"
	app.savedPlanDraft.Enabled = true
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.save"))
	if app.savedPlanDraftOpen || app.savedPlanDraftErr != "" {
		t.Fatalf("save draft failed: open=%v err=%q", app.savedPlanDraftOpen, app.savedPlanDraftErr)
	}
	created := eng.ListSavedPlans()
	if len(created) != 1 {
		t.Fatalf("created plans = %+v", created)
	}
	pl := created[0]
	if pl.Name != "Nightly backup" || pl.ScheduleMode != plans.ScheduleDaily || pl.DailyTime != "03:30" || !pl.Enabled ||
		pl.Left.Path != left || pl.Right.Path != right || !pl.DeleteExtras || !pl.Hash || len(pl.Include) != 1 || pl.Include[0].Pattern != "*.txt" {
		t.Fatalf("created plan = %+v", pl)
	}
	if pl.AllowWeak || pl.AllowConflicts {
		t.Fatalf("safety allowances should default off: %+v", pl)
	}
	tt.Frame()
	if !tt.HasText("Nightly backup") || !tt.HasText("Daily at 03:30") || !tt.HasText(app.t("plans.never_run")) {
		t.Fatalf("plan list row missing: %v", tt.Texts())
	}

	// Manual run shares the apply pipeline and refreshes the displayed result.
	clickRoleButton(t, tt, app.t("plans.run"))
	if got := app.savedPlanRunErr[pl.ID]; got != "" {
		t.Fatalf("manual run error = %q", got)
	}
	if got := readComparePlanFixture(t, filepath.Join(right, "a.txt")); got != "hello plan" {
		t.Fatalf("target a.txt = %q", got)
	}
	if _, err := os.Stat(filepath.Join(right, "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("target extra should be removed, err=%v", err)
	}
	ran, ok := eng.GetSavedPlan(pl.ID)
	if !ok || ran.LastStatus != plans.StatusSuccess || ran.LastBatchID == "" || ran.LastRunAt == 0 || ran.LastSummary.Success != 2 {
		t.Fatalf("ran plan = %+v ok=%v", ran, ok)
	}
	ops, err := eng.Store.ListOperationsByBatch(context.Background(), ran.LastBatchID)
	if err != nil || len(ops) != 2 {
		t.Fatalf("operation logs = %d err=%v", len(ops), err)
	}
	tt.Frame()
	if !tt.HasText(app.t("compare_plan.result.status_completed")) || !tt.HasText(app.tf("plans.last_summary_fmt", 2, 1, 0)) {
		t.Fatalf("last result missing from row: %v", tt.Texts())
	}

	// Edit preserves last result and updates scheduled time.
	clickRoleButton(t, tt, app.t("plans.edit")+" "+pl.Name)
	if !app.savedPlanDraftOpen || app.savedPlanDraftID != pl.ID || app.savedPlanDraft.Name != pl.Name || app.savedPlanDraft.DailyTime != "03:30" {
		t.Fatalf("edit draft not prefilled: %+v open=%v id=%q", app.savedPlanDraft, app.savedPlanDraftOpen, app.savedPlanDraftID)
	}
	tt.Frame()
	if !tt.HasText(app.t("plans.draft_edit_title")) {
		t.Fatalf("edit title missing: %v", tt.Texts())
	}
	app.savedPlanDraft.DailyTime = "04:15"
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.save"))
	updated, _ := eng.GetSavedPlan(pl.ID)
	if updated.DailyTime != "04:15" || updated.LastStatus != plans.StatusSuccess || updated.LastBatchID != ran.LastBatchID {
		t.Fatalf("updated plan = %+v, want preserved last run", updated)
	}

	// Pause / resume the daily schedule.
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.pause"))
	paused, _ := eng.GetSavedPlan(pl.ID)
	if paused.Enabled || paused.DailyTime != "04:15" || paused.LastBatchID != ran.LastBatchID {
		t.Fatalf("paused plan = %+v", paused)
	}
	tt.Frame()
	if !tt.HasText("Daily at 04:15 (paused)") {
		t.Fatalf("paused schedule label missing: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("plans.resume"))
	resumed, _ := eng.GetSavedPlan(pl.ID)
	if !resumed.Enabled {
		t.Fatalf("resumed plan = %+v", resumed)
	}

	// Weak allowance requires explicit confirmation inside the plan editor.
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.edit")+" "+pl.Name)
	tt.Frame()
	tt.Move(640, 400)
	tt.Wheel(640, 400, 0, 600)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if err := tt.Click(app.t("plans.field_allow_weak")); err != nil {
		t.Fatalf("click allow weak checkbox: %v", err)
	}
	tt.Frame()
	if app.savedPlanDraft.AllowWeak || app.savedPlanDraftConfirm != "weak" {
		t.Fatalf("weak flag must wait for confirmation: allow=%v confirm=%q", app.savedPlanDraft.AllowWeak, app.savedPlanDraftConfirm)
	}
	if !tt.HasText(app.t("plans.allow_weak_confirm_title")) || !tt.HasText(app.t("plans.confirm_allow")) {
		t.Fatalf("confirmation card missing: %v", tt.Texts())
	}
	tt.Move(640, 400)
	tt.Wheel(640, 400, 0, 600)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.confirm_allow"))
	tt.Frame()
	if !app.savedPlanDraft.AllowWeak || app.savedPlanDraftConfirm != "" {
		t.Fatalf("weak confirmation failed: allow=%v confirm=%q", app.savedPlanDraft.AllowWeak, app.savedPlanDraftConfirm)
	}
	clickRoleButton(t, tt, app.t("plans.save"))
	confirmed, _ := eng.GetSavedPlan(pl.ID)
	if !confirmed.AllowWeak || confirmed.LastStatus != plans.StatusSuccess {
		t.Fatalf("confirmed plan = %+v", confirmed)
	}

	// Invalid daily time is rejected inline and keeps the editor open.
	tt.Frame()
	clickNthRoleButton(t, tt, app.t("plans.new"), 0)
	app.savedPlanDraft.Name = "Bad schedule"
	app.savedPlanDraft.LeftHostID = string(provider.LocalHostID)
	app.savedPlanDraft.LeftPath = left
	app.savedPlanDraft.RightHostID = string(provider.LocalHostID)
	app.savedPlanDraft.RightPath = right
	app.savedPlanDraft.ScheduleMode = plans.ScheduleDaily
	app.savedPlanDraft.DailyTime = "25:99"
	app.savedPlanDraft.Enabled = true
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.save"))
	if !app.savedPlanDraftOpen || app.savedPlanDraftErr != app.t("plans.err.invalid_schedule") {
		t.Fatalf("invalid schedule accepted: open=%v err=%q", app.savedPlanDraftOpen, app.savedPlanDraftErr)
	}
	if !tt.HasText(app.t("plans.err.invalid_schedule")) {
		t.Fatalf("invalid schedule error not visible: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("plans.cancel"))
	if app.savedPlanDraftOpen || len(eng.ListSavedPlans()) != 1 {
		t.Fatalf("cancel should discard invalid draft: open=%v plans=%d", app.savedPlanDraftOpen, len(eng.ListSavedPlans()))
	}

	// Delete requires confirmation; files on disk stay untouched.
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.delete")+" "+pl.Name)
	tt.Frame()
	if !tt.HasText(app.t("plans.delete_title")) {
		t.Fatalf("delete confirmation missing: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("plans.delete_action"))
	tt.Frame()
	if len(eng.ListSavedPlans()) != 0 || !tt.HasText(app.t("plans.empty_title")) {
		t.Fatalf("plan not deleted or empty state missing: plans=%d texts=%v", len(eng.ListSavedPlans()), tt.Texts())
	}
	if got := readComparePlanFixture(t, filepath.Join(right, "a.txt")); got != "hello plan" {
		t.Fatalf("deleting a plan must not touch target files: %q", got)
	}
}

func TestComparePlanSaveAsPlanEntryAndStore(t *testing.T) {
	tmp := t.TempDir()
	left := filepath.Join(tmp, "left-save")
	right := filepath.Join(tmp, "right-save")
	writeComparePlanFixture(t, filepath.Join(left, "a.txt"), "a")
	writeComparePlanFixture(t, filepath.Join(right, "a.txt"), "b")
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.comparePlanAsyncFn = func(fn func()) { fn() }
	app.savedPlanAsyncFn = func(fn func()) { fn() }

	app.OpenComparePlan()
	st := &app.comparePlan
	st.Left = comparePlanSide{HostID: provider.LocalHostID, Path: left}
	st.Right = comparePlanSide{HostID: provider.LocalHostID, Path: right}
	st.Hash = true
	st.Direction = apply.RightToLeft
	st.DeleteExtras = true
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	clickRoleButton(t, tt, app.t("compare_plan.save_as_plan"))
	if !app.savedPlanDraftOpen || !app.savedPlanDraftFromCompare {
		t.Fatalf("Save as Plan did not open prefilled draft: open=%v fromCompare=%v", app.savedPlanDraftOpen, app.savedPlanDraftFromCompare)
	}
	if app.savedPlanDraft.LeftPath != left || app.savedPlanDraft.RightPath != right ||
		app.savedPlanDraft.Direction != apply.RightToLeft || !app.savedPlanDraft.DeleteExtras ||
		app.savedPlanDraft.Name == "" || app.savedPlanDraft.ScheduleMode != plans.ScheduleManual {
		t.Fatalf("save draft not prefilled from compare: %+v", app.savedPlanDraft)
	}
	app.savedPlanDraft.Name = "From compare"
	tt.Frame()
	clickRoleButton(t, tt, app.t("plans.save"))
	if app.savedPlanDraftOpen {
		t.Fatal("draft should close after saving")
	}
	if !strings.Contains(app.comparePlan.SaveNotice, "From compare") {
		t.Fatalf("compare save notice = %q", app.comparePlan.SaveNotice)
	}
	plansList := app.eng.ListSavedPlans()
	if len(plansList) != 1 {
		t.Fatalf("saved plans = %+v", plansList)
	}
	pl := plansList[0]
	if pl.Name != "From compare" || pl.Direction != apply.RightToLeft || !pl.DeleteExtras ||
		pl.Left.Path != left || pl.Right.Path != right || !pl.Hash {
		t.Fatalf("saved plan from compare = %+v", pl)
	}
	// The plan manager is reachable from the settings Plans tab.
	app.closeComparePlan()
	app.OpenSettingsModal(SettingsTabPlans)
	tt.Frame()
	if !tt.HasText("From compare") || !tt.HasText(app.t("plans.schedule_manual")) {
		t.Fatalf("saved plan not listed in settings: %v", tt.Texts())
	}
}

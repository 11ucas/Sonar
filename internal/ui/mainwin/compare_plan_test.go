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
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type comparePlanOfflineProvider struct {
	provider.FileProvider
	id string
}

func (p *comparePlanOfflineProvider) HostID() provider.HostID { return provider.HostID(p.id) }
func (p *comparePlanOfflineProvider) DisplayName() string     { return "Offline Host" }
func (p *comparePlanOfflineProvider) Kind() string            { return "ssh" }
func (p *comparePlanOfflineProvider) HomeDir() string         { return "/home/offline" }
func (p *comparePlanOfflineProvider) Online() bool            { return false }
func (p *comparePlanOfflineProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}

func localStrongHash(size int64, mod time.Time, digest string) *provider.HashResult {
	return &provider.HashResult{
		Algorithm: provider.HashAlgorithmSHA256, Digest: digest, Size: size, ModTime: mod,
		Confidence: provider.HashConfidenceStrong, Reason: "content digest",
	}
}

func localWeakHash(size int64, mod time.Time, reason string) *provider.HashResult {
	return &provider.HashResult{
		Algorithm: provider.HashAlgorithmSizeMtime, Size: size, ModTime: mod,
		Confidence: provider.HashConfidenceWeak, Reason: reason,
	}
}

func sampleCompareResult() *compare.Result {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	leftEntry := func(name string, size int64) *provider.Entry {
		return &provider.Entry{HostID: provider.LocalHostID, Path: "/left/" + name, Name: name, Size: size, ModTime: mod}
	}
	rightEntry := func(name string, size int64) *provider.Entry {
		return &provider.Entry{HostID: provider.LocalHostID, Path: "/right/" + name, Name: name, Size: size, ModTime: mod}
	}
	items := []compare.Item{
		{
			RelPath: "weak.txt", Category: compare.ModifiedWeak, Confidence: provider.HashConfidenceWeak,
			Left: leftEntry("weak.txt", 3), Right: rightEntry("weak.txt", 3),
			LeftHash: localWeakHash(3, mod, "content hashing disabled"), RightHash: localWeakHash(3, mod, "content hashing disabled"),
			Reason: "content hashing disabled",
		},
		{
			RelPath: "conflict.txt", Category: compare.Conflict, Confidence: provider.HashConfidenceStrong,
			Left: leftEntry("conflict.txt", 2), Right: rightEntry("conflict.txt", 2),
			LeftHash: localStrongHash(2, mod, "aaa"), RightHash: localStrongHash(2, mod, "bbb"),
			Reason: "both sides changed from baseline", LeftChanged: true, RightChanged: true,
		},
		{
			RelPath: "left.txt", Category: compare.LeftOnly, Confidence: provider.HashConfidenceStrong,
			Left: leftEntry("left.txt", 5), LeftHash: localStrongHash(5, mod, "ccc"),
		},
		{
			RelPath: "right.txt", Category: compare.RightOnly, Confidence: provider.HashConfidenceStrong,
			Right: rightEntry("right.txt", 4), RightHash: localStrongHash(4, mod, "ddd"),
		},
		{
			RelPath: "identical.txt", Category: compare.Identical, Confidence: provider.HashConfidenceStrong,
			Left: leftEntry("identical.txt", 7), Right: rightEntry("identical.txt", 7),
			LeftHash: localStrongHash(7, mod, "eee"), RightHash: localStrongHash(7, mod, "eee"),
		},
		{
			RelPath: "mismatch", Category: compare.TypeMismatch,
			Left:   &provider.Entry{HostID: provider.LocalHostID, Path: "/left/mismatch", Name: "mismatch", IsDir: true},
			Right:  rightEntry("mismatch", 1),
			Reason: "left is a directory, right is a file",
		},
	}
	res := &compare.Result{
		Left:  compare.Side{HostID: provider.LocalHostID, Path: "/left"},
		Right: compare.Side{HostID: provider.LocalHostID, Path: "/right"},
		Items: items,
		Summary: compare.Summary{
			Total: len(items), ModifiedWeak: 1, Conflict: 1, LeftOnly: 1,
			RightOnly: 1, Identical: 1, TypeMismatch: 1,
		},
	}
	return res
}

func TestComparePlanDefaultsSwapAndValidationErrors(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.comparePlanAsyncFn = func(fn func()) { fn() }

	// Add a second tab with a different folder so defaults prefer another target.
	otherDir := filepath.Join(tmp, "other")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pane := app.activeDirPane()
	other := app.newWorkspaceTab(provider.LocalHostID, otherDir)
	pane.Tabs = append(pane.Tabs, other)

	app.OpenComparePlan()
	st := &app.comparePlan
	if !st.Open || st.Step != comparePlanStepSetup {
		t.Fatalf("open state = %+v", st)
	}
	if st.Left.HostID != provider.LocalHostID || cleanPathForHost(st.Left.HostID, st.Left.Path) != cleanPathForHost(provider.LocalHostID, tmp) {
		t.Fatalf("default left = %+v, want current pane %s", st.Left, tmp)
	}
	if st.Right.HostID != provider.LocalHostID || cleanPathForHost(st.Right.HostID, st.Right.Path) != cleanPathForHost(provider.LocalHostID, otherDir) {
		t.Fatalf("default right = %+v, want other tab %s", st.Right, otherDir)
	}
	if !st.Hash || st.Direction != apply.LeftToRight || st.DeleteExtras || st.AllowWeak || st.AllowConflicts {
		t.Fatalf("default options = hash:%v dir:%s delete:%v allowWeak:%v allowConflicts:%v",
			st.Hash, st.Direction, st.DeleteExtras, st.AllowWeak, st.AllowConflicts)
	}
	if len(st.Hosts) == 0 || st.Hosts[0].ID != provider.LocalHostID {
		t.Fatalf("hosts should include local first: %+v", st.Hosts)
	}

	app.SwapComparePlanSides()
	if st.Left.Path != otherDir || st.Right.Path != tmp {
		t.Fatalf("after swap left=%+v right=%+v", st.Left, st.Right)
	}

	// Validation: empty path, relative path, missing provider, offline, same location.
	st.Left.Path = ""
	if app.validateComparePlanForm() || st.LeftErr != app.t("compare_plan.err_path_required") {
		t.Fatalf("empty path validation leftErr=%q", st.LeftErr)
	}
	st.Left.Path = "relative/path"
	app.validateComparePlanForm()
	if st.LeftErr != app.t("compare_plan.err_path_absolute") {
		t.Fatalf("relative path leftErr=%q", st.LeftErr)
	}
	st.Left = comparePlanSide{HostID: "missing-host", Path: "/x"}
	app.validateComparePlanForm()
	if st.LeftErr != app.t("compare_plan.err_provider_missing") {
		t.Fatalf("missing provider leftErr=%q", st.LeftErr)
	}
	st.Hosts = append(st.Hosts, engineHostDevice(provider.HostID("offline-host"), "Offline Host", false))
	app.eng.Registry.Register(&comparePlanOfflineProvider{id: "offline-host"})
	st.Left = comparePlanSide{HostID: "offline-host", Path: "/x"}
	app.validateComparePlanForm()
	if st.LeftErr != app.t("compare_plan.err_offline") {
		t.Fatalf("offline provider leftErr=%q", st.LeftErr)
	}
	st.Left = comparePlanSide{HostID: provider.LocalHostID, Path: tmp}
	st.Right = comparePlanSide{HostID: provider.LocalHostID, Path: tmp}
	app.validateComparePlanForm()
	if st.LeftErr != "" || st.RightErr != app.t("compare_plan.err_same_side") {
		t.Fatalf("same side validation left=%q right=%q", st.LeftErr, st.RightErr)
	}

	// Missing path becomes a friendly compare error instead of blocking the UI.
	st.Left = comparePlanSide{HostID: provider.LocalHostID, Path: filepath.Join(tmp, "does-not-exist")}
	st.Right = comparePlanSide{HostID: provider.LocalHostID, Path: tmp}
	app.startComparePlan()
	if st.Busy {
		t.Fatal("sync test hook should finish compare")
	}
	if st.Step != comparePlanStepSetup || !strings.Contains(st.CompareErr, app.t("compare_plan.err_not_found")) {
		t.Fatalf("missing path compareErr=%q step=%q", st.CompareErr, st.Step)
	}

	// Error classification covers offline, permission, canceled and access denied.
	if got := app.comparePlanErrText(provider.ErrHostOffline); got != app.t("compare_plan.err_offline") {
		t.Fatalf("offline error text = %q", got)
	}
	if got := app.comparePlanErrText(os.ErrPermission); got != app.t("compare_plan.err_permission") {
		t.Fatalf("permission error text = %q", got)
	}
	if got := app.comparePlanErrText(context.Canceled); got != app.t("compare_plan.err_canceled") {
		t.Fatalf("canceled error text = %q", got)
	}
	if got := app.comparePlanErrText(provider.ErrHostAccessDenied); got != app.t("compare_plan.err_access_denied") {
		t.Fatalf("access denied error text = %q", got)
	}
	// Chinese localization exists for the same error path.
	app.tr = i18n.New(i18n.LangZH)
	if got := app.validateComparePlanSide(comparePlanSide{HostID: provider.LocalHostID}); got != "请输入文件夹路径" {
		t.Fatalf("zh empty path error = %q", got)
	}
}

func engineHostDevice(id provider.HostID, name string, online bool) engine.HostDevice {
	return engine.HostDevice{ID: id, Name: name, Online: online, Kind: "ssh", HomeDir: "/"}
}

func TestComparePlanFilteringAndConfidenceDisplay(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	res := sampleCompareResult()

	if got := len(comparePlanVisibleItems(res, "", "")); got != len(res.Items) {
		t.Fatalf("all items = %d, want %d", got, len(res.Items))
	}
	if got := comparePlanVisibleItems(res, compare.Conflict, ""); len(got) != 1 || got[0].RelPath != "conflict.txt" {
		t.Fatalf("conflict filter = %+v", got)
	}
	if got := comparePlanVisibleItems(res, "", "WEAK"); len(got) != 1 || got[0].RelPath != "weak.txt" {
		t.Fatalf("name filter = %+v", got)
	}
	if got := comparePlanVisibleItems(res, compare.LeftOnly, "missing"); len(got) != 0 {
		t.Fatalf("combined filter = %+v", got)
	}
	if comparePlanCategoryCount(res.Summary, "") != 6 || comparePlanCategoryCount(res.Summary, compare.Conflict) != 1 {
		t.Fatal("category count mismatch")
	}
	if comparePlanCategoryLabelKey(compare.ModifiedWeak) != "compare_plan.cat_modified_weak" {
		t.Fatal("category label key mismatch")
	}

	// Render the results step and assert confidence badges plus weak reason.
	app.comparePlan = comparePlanState{
		Open:            true,
		Step:            comparePlanStepResults,
		Hash:            false,
		Direction:       apply.LeftToRight,
		Result:          res,
		SelectedCompare: comparePlanDefaultSelection(res),
		SelectOpen:      map[string]*bool{},
	}
	if len(app.comparePlan.SelectedCompare) != 5 {
		t.Fatalf("default selection = %v, want all non-identical", app.comparePlan.SelectedCompare)
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	for _, want := range []string{
		app.t("compare_plan.step_results"),
		app.t("compare_plan.conf_strong"),
		app.t("compare_plan.conf_weak"),
		"content hashing disabled",
		"weak.txt",
	} {
		if !tt.HasText(want) {
			t.Fatalf("results modal missing %q", want)
		}
	}
}

func TestComparePlanBlockedWeakConflictConfirmAndActionSelection(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	res := sampleCompareResult()
	app.comparePlan = comparePlanState{
		Open:            true,
		Step:            comparePlanStepResults,
		Hash:            false,
		Direction:       apply.LeftToRight,
		Result:          res,
		SelectedCompare: map[string]bool{},
		SelectOpen:      map[string]*bool{},
	}
	for _, item := range res.Items {
		app.comparePlan.SelectedCompare[item.RelPath] = true
	}
	app.comparePlanGeneratePlan()
	st := &app.comparePlan
	if st.Step != comparePlanStepPlan || st.Plan == nil {
		t.Fatalf("plan not generated: step=%q err=%q", st.Step, st.PlanErr)
	}
	plan := st.Plan
	if plan.Summary.Blocked != 3 || plan.Summary.Weak != 1 || plan.Summary.Conflict != 2 {
		t.Fatalf("plan summary = %+v", plan.Summary)
	}
	byID := map[string]apply.Action{}
	for _, act := range plan.Actions {
		byID[act.ID] = act
	}
	if !byID["weak.txt"].Blocked || !strings.Contains(byID["weak.txt"].BlockReason, "weak") {
		t.Fatalf("weak action should be blocked: %+v", byID["weak.txt"])
	}
	if !byID["conflict.txt"].Blocked || !strings.Contains(byID["conflict.txt"].BlockReason, "conflict") {
		t.Fatalf("conflict action should be blocked: %+v", byID["conflict.txt"])
	}
	if !byID["mismatch"].Blocked || comparePlanBlockedReasonKey(byID["mismatch"]) != "compare_plan.plan.block_type_mismatch" {
		t.Fatalf("type mismatch action = %+v", byID["mismatch"])
	}
	if byID["left.txt"].Blocked || !comparePlanActionExecutable(byID["left.txt"]) {
		t.Fatalf("strong left-only action should be executable: %+v", byID["left.txt"])
	}
	if byID["right.txt"].Kind != apply.ActionSkip {
		t.Fatalf("right-only should skip when DeleteExtras=false: %+v", byID["right.txt"])
	}
	if got := app.comparePlanSelectedActionCount(); got != 1 {
		t.Fatalf("default selected actions = %d, want 1 (left.txt)", got)
	}
	if !strings.Contains(app.comparePlanBlockExplanation(byID["weak.txt"]), "Weak") {
		t.Fatalf("weak block explanation = %q", app.comparePlanBlockExplanation(byID["weak.txt"]))
	}

	// Weak allow requires explicit secondary confirmation.
	app.comparePlanRequestAllow("weak")
	if st.ConfirmAllow != "weak" || st.AllowWeak {
		t.Fatalf("weak request state confirm=%q allow=%v", st.ConfirmAllow, st.AllowWeak)
	}
	app.comparePlanConfirmAllow(false)
	if st.AllowWeak || st.ConfirmAllow != "" {
		t.Fatalf("cancel weak confirmation changed state allow=%v confirm=%q", st.AllowWeak, st.ConfirmAllow)
	}
	// Still blocked until confirmed.
	if !actionByID(st.Plan, "weak.txt").Blocked {
		t.Fatal("weak action unblocked before confirmation")
	}
	app.comparePlanRequestAllow("weak")
	app.comparePlanConfirmAllow(true)
	if !st.AllowWeak {
		t.Fatal("weak allow not enabled after confirmation")
	}
	if actionByID(st.Plan, "weak.txt").Blocked {
		t.Fatal("weak action still blocked after explicit allow")
	}
	if got := app.comparePlanSelectedActionCount(); got != 2 {
		t.Fatalf("selected actions after allow weak = %d, want 2", got)
	}

	app.comparePlanRequestAllow("conflicts")
	if st.ConfirmAllow != "conflicts" || st.AllowConflicts {
		t.Fatal("conflict confirmation should be pending")
	}
	app.comparePlanConfirmAllow(true)
	if !st.AllowConflicts || actionByID(st.Plan, "conflict.txt").Blocked {
		t.Fatal("conflict allow not applied after confirmation")
	}
	if !actionByID(st.Plan, "mismatch").Blocked {
		t.Fatal("type mismatch should remain blocked even after allows")
	}
	if got := app.comparePlanSelectedActionCount(); got != 3 {
		t.Fatalf("selected actions after allows = %d, want 3", got)
	}

	// Action checkbox selection and execution-plan mapping.
	app.comparePlanToggleAction("left.txt", false)
	if st.PlanSelected["left.txt"] || app.comparePlanSelectedActionCount() != 2 {
		t.Fatalf("uncheck left.txt failed: %v count=%d", st.PlanSelected, app.comparePlanSelectedActionCount())
	}
	execPlan := app.comparePlanExecutionPlan()
	if !actionByID(execPlan, "left.txt").Disabled {
		t.Fatal("unchecked action should be disabled in execution plan")
	}
	if actionByID(execPlan, "weak.txt").Disabled || actionByID(execPlan, "conflict.txt").Blocked {
		t.Fatal("selected/unblocked actions should remain executable")
	}
	if actionByID(execPlan, "mismatch").Disabled {
		t.Fatal("blocked action should keep Blocked state for explainable skipped result")
	}
	app.comparePlanSelectAllActions(false)
	if app.comparePlanSelectedActionCount() != 0 {
		t.Fatal("clear action selection failed")
	}
	app.comparePlanSelectAllActions(true)
	if got := app.comparePlanSelectedActionCount(); got != 3 {
		t.Fatalf("select all actions = %d, want 3 (blocked excluded)", got)
	}

	// DeleteExtras defaults to skip, then becomes delete after opt-in.
	st.DeleteExtras = true
	app.comparePlanRebuildPlan()
	if act := actionByID(st.Plan, "right.txt"); act.Kind != apply.ActionDelete || act.Blocked {
		t.Fatalf("right-only with DeleteExtras = %+v", act)
	}
	// Direction switch rebuilds plan with flipped source/target paths.
	app.comparePlanSetDirection(apply.RightToLeft)
	leftAct := actionByID(st.Plan, "left.txt")
	if leftAct.TargetHostID != st.Result.Left.HostID || leftAct.SourceHostID != st.Result.Right.HostID {
		t.Fatalf("direction flip action = %+v", leftAct)
	}
}

func actionByID(plan *apply.Plan, id string) apply.Action {
	if plan == nil {
		return apply.Action{}
	}
	for _, act := range plan.Actions {
		if act.ID == id {
			return act
		}
	}
	return apply.Action{}
}

func TestComparePlanResultRenderingAndRetryPlan(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	successAct := apply.Action{ID: "ok.txt", Kind: apply.ActionCopy, RelPath: "ok.txt"}
	failedAct := apply.Action{ID: "fail.txt", Kind: apply.ActionCopy, RelPath: "fail.txt"}
	conflictAct := apply.Action{ID: "conflict.txt", Kind: apply.ActionCopy, RelPath: "conflict.txt"}
	res := &apply.Result{
		BatchID:   "apply-test",
		Status:    apply.BatchPartial,
		Direction: apply.LeftToRight,
		Actions: []apply.ActionResult{
			{
				Action: successAct, Status: apply.StatusSuccess, Attempts: 1, ChecksumVerified: true,
				OperationID: 42, Undoable: true, UndoState: "available",
				Backup: &apply.BackupInfo{BackupPath: "/tmp/backup/ok.bak", SHA256: "abc"},
			},
			{
				Action: failedAct, Status: apply.StatusFailed, Attempts: 2,
				Error: "verification failed after 2 attempts",
			},
			{Action: conflictAct, Status: apply.StatusSkipped, Reason: "blocked: weak"},
		},
		Summary: apply.ResultSummary{Total: 3, Success: 1, Failed: 1, Skipped: 1, Logged: 1, Undoable: 1, BytesCopied: 128},
	}
	if comparePlanFailedActionCount(res) != 1 {
		t.Fatalf("failed count = %d", comparePlanFailedActionCount(res))
	}
	base := &apply.Plan{
		Direction: apply.LeftToRight,
		Left:      compare.Side{HostID: provider.LocalHostID, Path: "/left"},
		Right:     compare.Side{HostID: provider.LocalHostID, Path: "/right"},
	}
	retry := comparePlanRetryPlan(res, base)
	if retry == nil || len(retry.Actions) != 1 || retry.Actions[0].ID != "fail.txt" {
		t.Fatalf("retry plan = %+v", retry)
	}
	if retry.Direction != apply.LeftToRight || retry.Left.Path != "/left" || retry.Right.Path != "/right" {
		t.Fatalf("retry plan metadata = %+v", retry)
	}
	if got := comparePlanRetryPlan(&apply.Result{Direction: apply.LeftToRight}, base); got != nil {
		t.Fatalf("retry plan without failures = %+v", got)
	}
	if got := comparePlanStatusKey(apply.StatusFailed); got != "compare_plan.result.action_failed" {
		t.Fatalf("failed status key = %q", got)
	}
	if got := comparePlanBatchStatusKey(apply.BatchPartial); got != "compare_plan.result.status_partial" {
		t.Fatalf("partial batch key = %q", got)
	}

	app.comparePlan = comparePlanState{
		Open:       true,
		Step:       comparePlanStepResult,
		Direction:  apply.LeftToRight,
		Plan:       base,
		ExecResult: res,
		SelectOpen: map[string]*bool{},
		Hash:       false,
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	for _, want := range []string{
		app.t("compare_plan.result.status_partial"),
		app.t("compare_plan.result.action_success"),
		app.t("compare_plan.result.action_failed"),
		app.t("compare_plan.result.action_skipped"),
		"Attempts: 2",
		app.t("compare_plan.result.checksum_ok"),
		"Operation #42",
		"/tmp/backup/ok.bak",
		app.t("compare_plan.result.undo_available"),
		"verification failed after 2 attempts",
		app.tf("compare_plan.result.retry_failed", 1),
	} {
		if !tt.HasText(want) {
			t.Fatalf("result view missing %q", want)
		}
	}

	// No failed actions -> retry returns a clear error.
	app.comparePlan.ExecResult = &apply.Result{Status: apply.BatchCompleted}
	app.retryComparePlanFailures()
	if app.comparePlan.ExecErr != app.t("compare_plan.err_no_failed") {
		t.Fatalf("retry without failures execErr=%q", app.comparePlan.ExecErr)
	}

	// Render plan confirmation UI for explicit weak allow.
	planRes := sampleCompareResult()
	app.comparePlan = comparePlanState{
		Open: true, Step: comparePlanStepResults, Hash: false, Direction: apply.LeftToRight,
		Result: planRes, SelectedCompare: map[string]bool{}, SelectOpen: map[string]*bool{},
	}
	for _, item := range planRes.Items {
		app.comparePlan.SelectedCompare[item.RelPath] = true
	}
	app.comparePlanGeneratePlan()
	app.comparePlanRequestAllow("weak")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	for _, want := range []string{
		app.t("compare_plan.plan.allow_weak_confirm_title"),
		app.t("compare_plan.plan.confirm_allow"),
		app.t("compare_plan.plan.blocked_badge"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("plan confirmation view missing %q", want)
		}
	}
}

func TestComparePlanSetupModalRenders(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.OpenComparePlan()
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	for _, want := range []string{
		app.t("compare_plan.title"),
		app.t("compare_plan.left"),
		app.t("compare_plan.right"),
		app.t("compare_plan.hash"),
		app.t("compare_plan.compare_btn"),
		app.t("compare_plan.swap"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("setup modal missing %q", want)
		}
	}
}

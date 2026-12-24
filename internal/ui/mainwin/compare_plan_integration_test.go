package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func writeComparePlanFixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readComparePlanFixture(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestComparePlanIntegrationLocalComparePlanApplyRetry(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	leftDir := filepath.Join(tmp, "left")
	rightDir := filepath.Join(tmp, "right")
	writeComparePlanFixture(t, filepath.Join(leftDir, "a.txt"), "from-left")
	writeComparePlanFixture(t, filepath.Join(leftDir, "mod.txt"), "new-mod")
	writeComparePlanFixture(t, filepath.Join(leftDir, "same.txt"), "same")
	writeComparePlanFixture(t, filepath.Join(rightDir, "mod.txt"), "old-mod")
	writeComparePlanFixture(t, filepath.Join(rightDir, "same.txt"), "same")
	writeComparePlanFixture(t, filepath.Join(rightDir, "extra.txt"), "extra")

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{leftDir, rightDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(tmp, "index.db"),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(eng, leftDir)
	t.Cleanup(func() {
		app.Close()
		_ = eng.Close()
	})
	app.comparePlanAsyncFn = func(fn func()) { fn() }

	app.OpenComparePlan()
	st := &app.comparePlan
	st.Left = comparePlanSide{HostID: provider.LocalHostID, Path: leftDir}
	st.Right = comparePlanSide{HostID: provider.LocalHostID, Path: rightDir}
	st.Hash = true

	app.startComparePlan()
	if st.Busy || st.CompareErr != "" || st.Result == nil {
		t.Fatalf("compare failed: busy=%v err=%q", st.Busy, st.CompareErr)
	}
	if st.Step != comparePlanStepResults {
		t.Fatalf("step = %q, want results", st.Step)
	}
	if st.Result.Summary.LeftOnly != 1 || st.Result.Summary.RightOnly != 1 ||
		st.Result.Summary.ModifiedStrong != 1 || st.Result.Summary.Identical != 1 {
		t.Fatalf("compare summary = %+v", st.Result.Summary)
	}
	if st.SelectedCompare["same.txt"] {
		t.Fatal("identical item should not be selected by default")
	}
	if got := app.comparePlanSelectedItemCount(); got != 3 {
		t.Fatalf("default selected compare items = %d, want 3", got)
	}

	// Default plan keeps target-only extras as skip; opt in to delete.
	app.comparePlanGeneratePlan()
	if st.Plan == nil || st.Plan.Summary.Copy != 2 || st.Plan.Summary.Delete != 0 || st.Plan.Summary.Skip != 1 {
		t.Fatalf("default plan summary = %+v plan=%+v", st.Plan.Summary, st.Plan)
	}
	st.DeleteExtras = true
	app.comparePlanRebuildPlan()
	if st.Plan.Summary.Copy != 2 || st.Plan.Summary.Delete != 1 || st.Plan.Summary.Blocked != 0 {
		t.Fatalf("plan with delete extras summary = %+v", st.Plan.Summary)
	}
	if got := app.comparePlanSelectedActionCount(); got != 3 {
		t.Fatalf("selected plan actions = %d, want 3", got)
	}

	app.startComparePlanApply()
	if st.ExecBusy || st.ExecErr != "" || st.ExecResult == nil {
		t.Fatalf("apply failed: busy=%v err=%q res=%+v", st.ExecBusy, st.ExecErr, st.ExecResult)
	}
	if st.Step != comparePlanStepResult {
		t.Fatalf("step after apply = %q", st.Step)
	}
	res := st.ExecResult
	if res.Status != apply.BatchCompleted || res.Summary.Success != 3 || res.Summary.Failed != 0 ||
		res.Summary.Logged != 3 || res.Summary.Undoable != 3 || res.Summary.BytesCopied == 0 {
		t.Fatalf("apply result status=%s summary=%+v", res.Status, res.Summary)
	}
	if got := readComparePlanFixture(t, filepath.Join(rightDir, "a.txt")); got != "from-left" {
		t.Fatalf("a.txt = %q", got)
	}
	if got := readComparePlanFixture(t, filepath.Join(rightDir, "mod.txt")); got != "new-mod" {
		t.Fatalf("mod.txt = %q", got)
	}
	if _, err := os.Stat(filepath.Join(rightDir, "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("extra.txt should be deleted, err=%v", err)
	}
	backups := 0
	for _, r := range res.Actions {
		if r.OperationID <= 0 {
			t.Fatalf("action %s missing operation id: %+v", r.Action.RelPath, r)
		}
		if r.Action.Kind == apply.ActionCopy && !r.ChecksumVerified {
			t.Fatalf("copy %s not checksum verified", r.Action.RelPath)
		}
		if r.Backup != nil {
			backups++
			if _, err := os.Stat(r.Backup.BackupPath); err != nil {
				t.Fatalf("backup missing: %v", err)
			}
		}
	}
	if backups != 2 {
		t.Fatalf("backups = %d, want 2 (overwrite + delete)", backups)
	}
	for _, r := range res.Actions {
		if r.Action.RelPath == "mod.txt" && readComparePlanFixture(t, r.Backup.BackupPath) != "old-mod" {
			t.Fatal("mod.txt backup does not contain previous content")
		}
		if r.Action.RelPath == "extra.txt" && readComparePlanFixture(t, r.Backup.BackupPath) != "extra" {
			t.Fatal("extra.txt backup does not contain deleted content")
		}
	}

	// Headless UI mapping renders the apply result rows.
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(320 * 1e6)
	for _, want := range []string{
		app.t("compare_plan.result.status_completed"),
		app.t("compare_plan.result.checksum_ok"),
		"a.txt",
		"mod.txt",
	} {
		if !tt.HasText(want) {
			t.Fatalf("result UI missing %q", want)
		}
	}

	// Retry failed actions through the real Apply engine: a synthetic failed
	// action for a real file is retried and copied successfully.
	retrySrc := filepath.Join(leftDir, "retry.txt")
	retryDst := filepath.Join(rightDir, "retry.txt")
	writeComparePlanFixture(t, retrySrc, "retry-payload")
	localProv, ok := eng.Registry.Get(provider.LocalHostID)
	if !ok || localProv == nil {
		t.Fatal("local provider missing")
	}
	entry, err := localProv.Stat(context.Background(), retrySrc)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := provider.HashFile(context.Background(), localProv, retrySrc)
	if err != nil {
		t.Fatal(err)
	}
	retryAction := apply.Action{
		ID: "retry.txt", Kind: apply.ActionCopy, RelPath: "retry.txt",
		SourceHostID: provider.LocalHostID, TargetHostID: provider.LocalHostID,
		SourcePath: retrySrc, TargetPath: retryDst,
		Source:     &apply.Snapshot{Entry: &entry, Hash: &hash},
		Confidence: hash.Confidence,
	}
	st.Plan = &apply.Plan{
		Direction: apply.LeftToRight,
		Left:      compare.Side{HostID: provider.LocalHostID, Path: leftDir},
		Right:     compare.Side{HostID: provider.LocalHostID, Path: rightDir},
		Actions:   []apply.Action{retryAction},
	}
	st.ExecResult = &apply.Result{
		BatchID: "failed-batch", Status: apply.BatchPartial, Direction: apply.LeftToRight,
		Actions: []apply.ActionResult{{
			Action: retryAction, Status: apply.StatusFailed, Error: "simulated transient failure",
		}},
	}
	st.Step = comparePlanStepResult
	app.retryComparePlanFailures()
	if st.ExecBusy || st.ExecErr != "" || st.ExecResult == nil {
		t.Fatalf("retry failed: busy=%v err=%q", st.ExecBusy, st.ExecErr)
	}
	if st.ExecResult.Status != apply.BatchCompleted || st.ExecResult.Summary.Success != 1 {
		t.Fatalf("retry result = %+v summary=%+v", st.ExecResult, st.ExecResult.Summary)
	}
	if got := readComparePlanFixture(t, retryDst); got != "retry-payload" {
		t.Fatalf("retry target = %q", got)
	}

	// Weak comparison without content hashes still produces visible weak
	// confidence and blocked actions that require explicit confirmation.
	writeComparePlanFixture(t, filepath.Join(leftDir, "mod.txt"), "new-mod-longer-content")
	app.OpenComparePlan()
	st = &app.comparePlan
	st.Left = comparePlanSide{HostID: provider.LocalHostID, Path: leftDir}
	st.Right = comparePlanSide{HostID: provider.LocalHostID, Path: rightDir}
	st.Hash = false
	app.startComparePlan()
	if st.Result == nil || st.Result.Summary.ModifiedWeak == 0 {
		t.Fatalf("weak compare result = %+v", st.Result)
	}
	app.comparePlanGeneratePlan()
	weakBlocked := false
	for _, act := range st.Plan.Actions {
		if act.RelPath == "mod.txt" {
			weakBlocked = act.Weak && act.Blocked && strings.Contains(act.BlockReason, "weak")
		}
	}
	if !weakBlocked {
		t.Fatalf("weak modified action should be blocked by default: %+v", st.Plan.Actions)
	}
	app.comparePlanRequestAllow("weak")
	if st.ConfirmAllow != "weak" || st.AllowWeak {
		t.Fatal("weak allow must wait for explicit confirmation")
	}
	app.comparePlanConfirmAllow(true)
	if !st.AllowWeak {
		t.Fatal("weak allow confirmation did not apply")
	}
	unblocked := false
	for _, act := range st.Plan.Actions {
		if act.RelPath == "mod.txt" && !act.Blocked {
			unblocked = true
		}
	}
	if !unblocked {
		t.Fatal("weak action should be unblocked after confirmation")
	}
}

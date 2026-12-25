package plans

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
	sonarsync "github.com/11ucas/sonar/internal/sync"
)

type planEnv struct {
	root   string
	left   string
	right  string
	backup string
	cache  string
	dbPath string
	st     *store.Store
	reg    *provider.Registry
	mgr    *Manager
}

func writePlanFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readPlanFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newPlanEnv(t *testing.T, dbPath string) *planEnv {
	t.Helper()
	root := t.TempDir()
	if dbPath == "" {
		dbPath = filepath.Join(root, "plans.db")
	}
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	for _, d := range []string{left, right} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	env := &planEnv{root: root, left: left, right: right,
		backup: filepath.Join(root, "backups"), cache: filepath.Join(root, "cache"),
		dbPath: dbPath, st: st, reg: reg}
	env.mgr = NewManager(st, compare.FromRegistry(reg), Options{BackupDir: env.backup, CacheDir: env.cache})
	env.mgr.SetNowForTest(func() time.Time { return time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) })
	if err := env.mgr.Start(); err != nil {
		t.Fatal(err)
	}
	return env
}

func (e *planEnv) close(t *testing.T) {
	t.Helper()
	if e.mgr != nil {
		e.mgr.Close()
	}
	if e.st != nil {
		_ = e.st.Close()
	}
}

func TestNormalizeInputDefaultsAndValidation(t *testing.T) {
	leftPath := t.TempDir()
	rightPath := t.TempDir()
	base := Input{
		Name:    "  Backup  ",
		Left:    compare.Side{HostID: provider.LocalHostID, Path: leftPath},
		Right:   compare.Side{HostID: provider.LocalHostID, Path: rightPath},
		Hash:    true,
		Include: []compare.Rule{{Type: compare.RuleGlob, Pattern: " *.txt "}},
	}
	normalized, err := NormalizeInput(base)
	if err != nil {
		t.Fatalf("normalize failed: %v", err)
	}
	if normalized.Name != "Backup" || normalized.Direction != apply.LeftToRight ||
		normalized.ScheduleMode != ScheduleManual || normalized.DailyTime != "02:00" ||
		normalized.VerifyRetries != DefaultVerifyRetries || normalized.Enabled ||
		normalized.AllowWeak || normalized.AllowConflicts || normalized.DeleteExtras {
		t.Fatalf("unexpected defaults: %+v", normalized)
	}
	if len(normalized.Include) != 1 || normalized.Include[0].Pattern != "*.txt" {
		t.Fatalf("include rules not normalized: %+v", normalized.Include)
	}

	daily := base
	daily.ScheduleMode = " DAILY "
	daily.DailyTime = " 03:30 "
	daily.Enabled = true
	daily.AllowWeak = true
	daily.AllowConflicts = true
	daily.DeleteExtras = true
	daily.VerifyRetries = 3
	got, err := NormalizeInput(daily)
	if err != nil || got.ScheduleMode != ScheduleDaily || got.DailyTime != "03:30" || !got.Enabled ||
		!got.AllowWeak || !got.AllowConflicts || !got.DeleteExtras || got.VerifyRetries != 3 {
		t.Fatalf("daily normalize = %+v err=%v", got, err)
	}
	manualEnabled := base
	manualEnabled.ScheduleMode = ScheduleManual
	manualEnabled.Enabled = true
	if got, err := NormalizeInput(manualEnabled); err != nil || got.Enabled {
		t.Fatalf("manual plan must not stay enabled: %+v err=%v", got, err)
	}

	bad := []struct {
		name string
		mod  func(*Input) error
	}{}
	_ = bad
	checkCode := func(name string, in Input, code string) {
		t.Helper()
		_, err := NormalizeInput(in)
		var ve *ValidationError
		if !errors.As(err, &ve) || ve.Code != code {
			t.Fatalf("%s: err=%v, want ValidationError %q", name, err, code)
		}
	}
	emptyName := base
	emptyName.Name = "  "
	checkCode("name", emptyName, "name_required")
	missingHost := base
	missingHost.Left.HostID = ""
	checkCode("host", missingHost, "host_required")
	relPath := base
	relPath.Right.Path = "relative/path"
	checkCode("relative", relPath, "path_absolute")
	same := base
	same.Right = same.Left
	checkCode("same", same, "same_side")
	badDir := base
	badDir.Direction = "sideways"
	checkCode("direction", badDir, "invalid_direction")
	badRule := base
	badRule.Include = []compare.Rule{{Type: compare.RuleGlob, Pattern: ""}}
	checkCode("rule", badRule, "invalid_rule")
	dupRule := base
	dupRule.Exclude = []compare.Rule{{Type: compare.RuleSuffix, Suffix: ".log"}, {Type: compare.RuleSuffix, Suffix: "log"}}
	checkCode("duplicate", dupRule, "invalid_rule")
	badTime := base
	badTime.ScheduleMode = ScheduleDaily
	badTime.DailyTime = "25:99"
	checkCode("time", badTime, "invalid_schedule")
	badMode := base
	badMode.ScheduleMode = "hourly"
	checkCode("mode", badMode, "invalid_mode")
}

func TestNextDailyOccurrenceMatchesSyncSemantics(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 25, 1, 30, 0, 0, loc)
	next := NextDailyOccurrence(now, "02:00")
	if !next.Equal(time.Date(2026, 12, 25, 2, 0, 0, 0, loc)) {
		t.Fatalf("next = %v", next)
	}
	now = time.Date(2026, 12, 25, 2, 0, 0, 0, loc)
	next = NextDailyOccurrence(now, "02:00")
	if !next.Equal(time.Date(2026, 12, 26, 2, 0, 0, 0, loc)) {
		t.Fatalf("next equal-time = %v", next)
	}
	// Compatibility with existing Sonar Sync daily scheduling semantics.
	for _, tc := range []struct {
		now  time.Time
		time string
	}{
		{time.Date(2026, 12, 25, 1, 30, 0, 0, loc), "02:00"},
		{time.Date(2026, 12, 25, 2, 0, 0, 0, loc), "02:00"},
		{time.Date(2026, 12, 25, 23, 59, 0, 0, loc), "00:15"},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, loc), "02:00"},
	} {
		if got, want := NextDailyOccurrence(tc.now, tc.time), sonarsync.NextDailyOccurrence(tc.now, tc.time); !got.Equal(want) {
			t.Fatalf("NextDailyOccurrence(%v, %q) = %v, sync = %v", tc.now, tc.time, got, want)
		}
	}
}

func TestManualRunExecutesApplyLogsBatchAndPersistsResult(t *testing.T) {
	env := newPlanEnv(t, "")
	defer env.close(t)
	writePlanFile(t, filepath.Join(env.left, "a.txt"), "from-left")
	writePlanFile(t, filepath.Join(env.left, "mod.txt"), "new-mod")
	writePlanFile(t, filepath.Join(env.left, "same.txt"), "same")
	writePlanFile(t, filepath.Join(env.right, "mod.txt"), "old-mod")
	writePlanFile(t, filepath.Join(env.right, "same.txt"), "same")
	writePlanFile(t, filepath.Join(env.right, "extra.txt"), "extra")
	ctx := context.Background()
	p, err := env.mgr.Create(ctx, Input{
		Name:      "Local backup",
		Left:      compare.Side{HostID: provider.LocalHostID, Path: env.left},
		Right:     compare.Side{HostID: provider.LocalHostID, Path: env.right},
		Direction: apply.LeftToRight, DeleteExtras: true, Hash: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.ScheduleMode != ScheduleManual || p.Enabled {
		t.Fatalf("created plan defaults = %+v", p)
	}
	res, err := env.mgr.Run(ctx, p.ID)
	if err != nil {
		t.Fatalf("run failed: %v (res=%+v)", err, res)
	}
	if res.Status != StatusSuccess || res.BatchID == "" || res.Summary.Success != 3 ||
		res.Summary.Failed != 0 || res.Summary.Blocked != 0 || res.Summary.Total != 4 ||
		res.Summary.Logged != 3 || res.Summary.BytesCopied == 0 {
		t.Fatalf("unexpected run result: %+v", res)
	}
	if readPlanFile(t, filepath.Join(env.right, "a.txt")) != "from-left" ||
		readPlanFile(t, filepath.Join(env.right, "mod.txt")) != "new-mod" ||
		readPlanFile(t, filepath.Join(env.right, "same.txt")) != "same" {
		t.Fatal("target files were not updated correctly")
	}
	if _, err := os.Stat(filepath.Join(env.right, "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("extra target should be deleted, stat err=%v", err)
	}
	ops, err := env.st.ListOperationsByBatch(ctx, res.BatchID)
	if err != nil || len(ops) != 3 {
		t.Fatalf("operation logs = %d err=%v", len(ops), err)
	}
	for _, op := range ops {
		if op.BatchID != res.BatchID || op.ClientName != "apply" {
			t.Fatalf("unexpected op log row: %+v", op)
		}
		var meta apply.OperationMeta
		if err := json.Unmarshal([]byte(op.MetaJSON), &meta); err != nil || meta.BatchID != res.BatchID || meta.RelPath == "" {
			t.Fatalf("batch metadata missing: %q err=%v", op.MetaJSON, err)
		}
	}
	stored, ok, err := env.st.GetSavedPlan(ctx, p.ID)
	if err != nil || !ok {
		t.Fatalf("get stored plan ok=%v err=%v", ok, err)
	}
	if stored.LastStatus != StatusSuccess || stored.LastBatchID != res.BatchID ||
		stored.LastRunAt == 0 || stored.LastError != "" {
		t.Fatalf("stored last run = %+v", stored)
	}
	var lastSummary RunSummary
	if err := json.Unmarshal([]byte(stored.LastSummaryJSON), &lastSummary); err != nil || lastSummary.Success != 3 {
		t.Fatalf("stored summary = %+v err=%v", lastSummary, err)
	}
	cached, ok := env.mgr.Get(p.ID)
	if !ok || cached.LastStatus != StatusSuccess || cached.LastBatchID != res.BatchID || cached.LastSummary.Success != 3 {
		t.Fatalf("manager cache not refreshed: %+v", cached)
	}

	// A second run with nothing to change completes without mutating.
	res2, err := env.mgr.Run(ctx, p.ID)
	if err != nil || res2.Status != StatusSuccess || res2.Summary.Success != 0 || res2.Summary.Skipped != 3 {
		t.Fatalf("second run = %+v err=%v", res2, err)
	}
}

func TestRunSafetyDefaultsBlockWeakActionsUntilExplicitlyAllowed(t *testing.T) {
	env := newPlanEnv(t, "")
	defer env.close(t)
	writePlanFile(t, filepath.Join(env.left, "weak.txt"), "aaaa")
	writePlanFile(t, filepath.Join(env.right, "weak.txt"), "bb")
	ctx := context.Background()
	in := Input{
		Name:      "Weak change",
		Left:      compare.Side{HostID: provider.LocalHostID, Path: env.left},
		Right:     compare.Side{HostID: provider.LocalHostID, Path: env.right},
		Direction: apply.LeftToRight, Hash: false,
	}
	p, err := env.mgr.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	res, err := env.mgr.Run(ctx, p.ID)
	if err == nil || res == nil || res.Status != StatusBlocked || res.Summary.Blocked == 0 || res.Summary.Success != 0 {
		t.Fatalf("weak action should be blocked without explicit allow: res=%+v err=%v", res, err)
	}
	if got := readPlanFile(t, filepath.Join(env.right, "weak.txt")); got != "bb" {
		t.Fatalf("blocked run modified target: %q", got)
	}
	if ops, err := env.st.ListOperationsByBatch(ctx, res.BatchID); err != nil || len(ops) != 1 || ops[0].Result != string(apply.StatusSkipped) || ops[0].Undoable {
		t.Fatalf("blocked run should only log a skipped audit row: ops=%+v err=%v", ops, err)
	}
	stored, _, _ := env.st.GetSavedPlan(ctx, p.ID)
	if stored.LastStatus != StatusBlocked || stored.LastError == "" {
		t.Fatalf("blocked result not persisted: %+v", stored)
	}

	// Explicitly allowing weak comparisons makes the action executable.
	in.AllowWeak = true
	if _, err := env.mgr.Update(ctx, p.ID, in); err != nil {
		t.Fatal(err)
	}
	res, err = env.mgr.Run(ctx, p.ID)
	if err != nil || res.Status != StatusSuccess || res.Summary.Success != 1 {
		t.Fatalf("allowed weak run = %+v err=%v", res, err)
	}
	if got := readPlanFile(t, filepath.Join(env.right, "weak.txt")); got != "aaaa" {
		t.Fatalf("allowed run target = %q", got)
	}
}

func TestRunFailureRecordsFailureAndNeverFakesSuccess(t *testing.T) {
	env := newPlanEnv(t, "")
	defer env.close(t)
	ctx := context.Background()
	missing := filepath.Join(env.root, "does-not-exist")
	p, err := env.mgr.Create(ctx, Input{
		Name:  "Broken source",
		Left:  compare.Side{HostID: provider.LocalHostID, Path: missing},
		Right: compare.Side{HostID: provider.LocalHostID, Path: env.right},
		Hash:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := env.mgr.Run(ctx, p.ID)
	if err == nil || res == nil || res.Status != StatusFailed || res.BatchID != "" || res.Error == "" {
		t.Fatalf("failed run = %+v err=%v", res, err)
	}
	stored, _, _ := env.st.GetSavedPlan(ctx, p.ID)
	if stored.LastStatus != StatusFailed || stored.LastError == "" || stored.LastBatchID != "" || stored.LastRunAt == 0 {
		t.Fatalf("failure not persisted: %+v", stored)
	}
	cached, _ := env.mgr.Get(p.ID)
	if cached.LastStatus != StatusFailed || cached.LastError == "" {
		t.Fatalf("failure not in cache: %+v", cached)
	}
}

type blockingLocalProvider struct {
	*local.Provider
	blockPath string
	started   chan struct{}
	release   chan struct{}
	once      sync.Once
	blocked   atomic.Int32
}

func (p *blockingLocalProvider) ListDir(ctx context.Context, path string) ([]provider.Entry, error) {
	if path == p.blockPath {
		p.blocked.Add(1)
		p.once.Do(func() { close(p.started) })
		select {
		case <-p.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return p.Provider.ListDir(ctx, path)
}

func TestRunRejectsConcurrentDuplicateExecution(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	for _, d := range []string{left, right} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writePlanFile(t, filepath.Join(left, "a.txt"), "a")
	st, err := store.Open(filepath.Join(root, "plans.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	inner := local.New(nil)
	blocking := &blockingLocalProvider{Provider: inner, blockPath: left, started: make(chan struct{}), release: make(chan struct{})}
	reg := provider.NewRegistry()
	reg.Register(blocking)
	m := NewManager(st, compare.FromRegistry(reg), Options{BackupDir: filepath.Join(root, "b"), CacheDir: filepath.Join(root, "c")})
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx := context.Background()
	p, err := m.Create(ctx, Input{Name: "Concurrent", Left: compare.Side{HostID: provider.LocalHostID, Path: left}, Right: compare.Side{HostID: provider.LocalHostID, Path: right}, Hash: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan *RunResult, 1)
	go func() {
		r, _ := m.Run(ctx, p.ID)
		done <- r
	}()
	select {
	case <-blocking.started:
	case <-time.After(3 * time.Second):
		t.Fatal("first run did not block")
	}
	if _, err := m.Run(ctx, p.ID); !errors.Is(err, ErrPlanRunning) {
		t.Fatalf("second concurrent run err=%v, want ErrPlanRunning", err)
	}
	if err := m.Delete(ctx, p.ID); !errors.Is(err, ErrPlanRunning) {
		t.Fatalf("delete while running err=%v, want ErrPlanRunning", err)
	}
	close(blocking.release)
	select {
	case res := <-done:
		if res == nil || res.Status != StatusSuccess {
			t.Fatalf("first run result = %+v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first run did not finish")
	}
	if got := blocking.blocked.Load(); got != 1 {
		t.Fatalf("compare ran %d times, want 1", got)
	}
}

func waitPlanCondition(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDailySchedulerTriggersOnceAndSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "plans.db")
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	for _, d := range []string{left, right} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writePlanFile(t, filepath.Join(left, "daily.txt"), "v1")
	loc := time.FixedZone("CST", 8*3600)
	var nowMu sync.Mutex
	now := time.Date(2026, 12, 25, 1, 59, 0, 0, loc)
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	setNow := func(tm time.Time) {
		nowMu.Lock()
		now = tm
		nowMu.Unlock()
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	m := NewManager(st, compare.FromRegistry(reg), Options{BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"), Now: getNow})
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := m.Create(ctx, Input{
		Name:  "Nightly",
		Left:  compare.Side{HostID: provider.LocalHostID, Path: left},
		Right: compare.Side{HostID: provider.LocalHostID, Path: right},
		Hash:  true, ScheduleMode: ScheduleDaily, DailyTime: "02:00", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var changes atomic.Int32
	unsub := m.Subscribe(func() { changes.Add(1) })
	defer unsub()
	// Before 02:00 nothing runs.
	m.Kick()
	time.Sleep(40 * time.Millisecond)
	if got, _ := m.Get(p.ID); got.LastRunAt != 0 {
		t.Fatalf("plan ran before scheduled time: %+v", got)
	}
	// At 02:00 the scheduler triggers the shared run path.
	setNow(time.Date(2026, 12, 25, 2, 0, 1, 0, loc))
	m.Kick()
	waitPlanCondition(t, 5*time.Second, "first scheduled run", func() bool {
		got, _ := m.Get(p.ID)
		return got.LastStatus == StatusSuccess && got.LastBatchID != ""
	})
	if got := readPlanFile(t, filepath.Join(right, "daily.txt")); got != "v1" {
		t.Fatalf("scheduled run target = %q", got)
	}
	first, _ := m.Get(p.ID)
	if first.LastSummary.Success != 1 || first.LastRunAt != time.Date(2026, 12, 25, 2, 0, 1, 0, loc).UnixMilli() {
		t.Fatalf("scheduled result = %+v", first)
	}
	// Repeated kicks on the same day must not run twice.
	setNow(time.Date(2026, 12, 25, 2, 0, 2, 0, loc))
	m.Kick()
	time.Sleep(80 * time.Millisecond)
	after, _ := m.Get(p.ID)
	if after.LastRunAt != first.LastRunAt || after.LastBatchID != first.LastBatchID {
		t.Fatalf("duplicate scheduled run occurred: before=%+v after=%+v", first, after)
	}
	m.Close()
	_ = st.Close()

	// Restart with the same DB: plan, last result and schedule are restored.
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	reg2 := provider.NewRegistry()
	reg2.Register(local.New(nil))
	setNow(time.Date(2026, 12, 26, 1, 59, 0, 0, loc))
	m2 := NewManager(st2, compare.FromRegistry(reg2), Options{BackupDir: filepath.Join(root, "backups"), CacheDir: filepath.Join(root, "cache"), Now: getNow})
	if err := m2.Start(); err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	restored, ok := m2.Get(p.ID)
	if !ok || restored.Name != "Nightly" || restored.LastStatus != StatusSuccess ||
		restored.LastBatchID != first.LastBatchID || restored.DailyTime != "02:00" || !restored.Enabled {
		t.Fatalf("restored plan = %+v ok=%v", restored, ok)
	}
	writePlanFile(t, filepath.Join(left, "daily.txt"), "v2")
	setNow(time.Date(2026, 12, 26, 2, 0, 0, 0, loc))
	m2.Kick()
	waitPlanCondition(t, 5*time.Second, "restored scheduled run", func() bool {
		got, _ := m2.Get(p.ID)
		return got.LastBatchID != first.LastBatchID && got.LastStatus == StatusSuccess
	})
	if got := readPlanFile(t, filepath.Join(right, "daily.txt")); got != "v2" {
		t.Fatalf("restored run target = %q", got)
	}
}

func TestSchedulerRespectsPauseAndManualMode(t *testing.T) {
	env := newPlanEnv(t, "")
	defer env.close(t)
	writePlanFile(t, filepath.Join(env.left, "a.txt"), "a")
	var nowMu sync.Mutex
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	env.mgr.SetNowForTest(func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	})
	ctx := context.Background()
	manual, err := env.mgr.Create(ctx, Input{
		Name: "Manual", Left: compare.Side{HostID: provider.LocalHostID, Path: env.left},
		Right: compare.Side{HostID: provider.LocalHostID, Path: env.right}, Hash: true,
		ScheduleMode: ScheduleManual, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if manual.Enabled {
		t.Fatalf("manual plan should not be enabled: %+v", manual)
	}
	var ve *ValidationError
	if err := env.mgr.SetEnabled(ctx, manual.ID, true); !errors.As(err, &ve) || ve.Code != "manual_schedule" {
		t.Fatalf("SetEnabled manual err=%v", err)
	}
	daily, err := env.mgr.Create(ctx, Input{
		Name: "Daily", Left: compare.Side{HostID: provider.LocalHostID, Path: env.left},
		Right: compare.Side{HostID: provider.LocalHostID, Path: env.right}, Hash: true,
		ScheduleMode: ScheduleDaily, DailyTime: "02:00", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.mgr.SetEnabled(ctx, daily.ID, false); err != nil {
		t.Fatal(err)
	}
	nowMu.Lock()
	now = time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)
	nowMu.Unlock()
	env.mgr.Kick()
	time.Sleep(80 * time.Millisecond)
	if got, _ := env.mgr.Get(daily.ID); got.LastRunAt != 0 {
		t.Fatalf("paused plan ran: %+v", got)
	}
	if err := env.mgr.SetEnabled(ctx, daily.ID, true); err != nil {
		t.Fatal(err)
	}
	nowMu.Lock()
	now = time.Date(2026, 12, 27, 2, 0, 0, 0, time.UTC)
	nowMu.Unlock()
	env.mgr.Kick()
	waitPlanCondition(t, 5*time.Second, "re-enabled plan run", func() bool {
		got, _ := env.mgr.Get(daily.ID)
		return got.LastStatus == StatusSuccess
	})
}

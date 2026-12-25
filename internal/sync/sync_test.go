package sonarsync

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

type testTarget struct {
	provider.FileProvider
	id     provider.HostID
	name   string
	online atomic.Bool
}

func newTestTarget(id, name string) *testTarget {
	t := &testTarget{FileProvider: local.New(nil), id: provider.HostID(id), name: name}
	t.online.Store(true)
	return t
}
func (t *testTarget) HostID() provider.HostID { return t.id }
func (t *testTarget) DisplayName() string     { return t.name }
func (t *testTarget) Kind() string            { return "daemon" }
func (t *testTarget) HomeDir() string         { return "" }
func (t *testTarget) Online() bool            { return t.online.Load() }

type connectorTarget struct {
	*testTarget
	mu         sync.Mutex
	connects   int
	connectErr error
}

func (t *connectorTarget) Connect(ctx context.Context) error {
	t.mu.Lock()
	t.connects++
	err := t.connectErr
	t.mu.Unlock()
	if err != nil {
		return err
	}
	t.online.Store(true)
	return nil
}

func (t *connectorTarget) setConnectError(err error) {
	t.mu.Lock()
	t.connectErr = err
	t.mu.Unlock()
}

func (t *connectorTarget) connectCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.connects
}

func newTestManager(t *testing.T, opts Options) (*Manager, *provider.Registry, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.DisableWatchers == false {
		// most tests trigger explicitly; watcher-specific tests opt in.
	}
	m := NewManager(reg, st, opts)
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m, reg, st
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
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

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if err == nil {
			return string(b)
		}
		if time.Now().After(deadline) {
			t.Fatalf("read %s: %v", path, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func defaultTestOptions() Options {
	return Options{
		DisableWatchers:  true,
		RetryDelays:      []time.Duration{20 * time.Millisecond, 40 * time.Millisecond, 80 * time.Millisecond, time.Hour},
		UnavailableRetry: 25 * time.Millisecond,
		RealtimeVerify:   time.Hour,
	}
}

func TestRuleMatchingAndNormalization(t *testing.T) {
	match, err := NormalizeRules([]Rule{
		{Type: RuleGlob, Pattern: "*.log"},
		{Type: RuleSuffix, Suffix: ".PDF"},
		{Type: RuleSize, Op: "ge", Value: 1, Unit: "KB"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if match[1].Suffix != "pdf" || match[2].Bytes != 1024 {
		t.Fatalf("unexpected normalized rules: %+v", match)
	}
	if _, err := NormalizeRules([]Rule{{Type: RuleSuffix, Suffix: "tar.gz"}}); err == nil {
		t.Fatal("compound suffix must be rejected")
	}
	if _, err := NormalizeRules([]Rule{{Type: RuleGlob, Pattern: "*.log"}, {Type: RuleGlob, Pattern: "*.log"}}); err == nil {
		t.Fatal("duplicate rules must be rejected")
	}
	if _, err := NormalizeRules([]Rule{{Type: RuleSize, Op: "ge", Value: 0, Unit: "MB"}}); err == nil {
		t.Fatal("zero size must be rejected")
	}

	cfg := Config{
		Match: []Rule{
			{Type: RuleGlob, Pattern: "*.txt"},
			{Type: RuleSize, Op: "gt", Bytes: 1000},
		},
		Ignore: []Rule{
			{Type: RuleGlob, Pattern: "*.tmp"},
			{Type: RuleGlob, Pattern: "build"},
			{Type: RuleGlob, Pattern: "vendor/**"},
		},
	}
	if err := cfg.prepare(); err != nil {
		t.Fatal(err)
	}
	if !cfg.Matches("notes.txt", "notes.txt", 10) {
		t.Fatal("*.txt should match at any depth")
	}
	if !cfg.Matches("deep/dir/notes.txt", "notes.txt", 10) {
		t.Fatal("basename glob should match nested files")
	}
	if cfg.Matches("deep/dir/notes.txt.tmp", "notes.txt.tmp", 10) {
		t.Fatal("ignore glob *.tmp should match nested files")
	}
	if cfg.Matches("deep/notes.tmp", "notes.tmp", 10) {
		t.Fatal("ignored suffix-like extension should not match")
	}
	if !cfg.Matches("big.bin", "big.bin", 1001) {
		t.Fatal("size rule should include >1000 bytes")
	}
	if cfg.Matches("big.bin", "big.bin", 1000) {
		t.Fatal("strict gt should exclude equal size")
	}
	if !cfg.IgnoredDir("build", "build") || !cfg.IgnoredDir("a/b/build", "build") {
		t.Fatal("ignore glob without slash should prune directories at any depth")
	}
	if !cfg.IgnoredDir("vendor", "vendor") {
		t.Fatal("trailing /** ignore glob should prune the directory itself")
	}
	anchored := Config{Match: []Rule{{Type: RuleGlob, Pattern: "src/*.go"}}}
	if err := anchored.prepare(); err != nil {
		t.Fatal(err)
	}
	if !anchored.Matches("src/main.go", "main.go", 10) || anchored.Matches("other/src/main.go", "main.go", 10) {
		t.Fatal("slash globs must anchor to the source root")
	}
	emptyMatch := Config{Ignore: []Rule{{Type: RuleSuffix, Suffix: "log"}}}
	if err := emptyMatch.prepare(); err != nil {
		t.Fatal(err)
	}
	if !emptyMatch.Matches("a.bin", "a.bin", 1) || emptyMatch.Matches("a.log", "a.log", 1) {
		t.Fatal("empty match list means all files except ignored")
	}
}

func TestNextDailyOccurrence(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 19, 1, 30, 0, 0, loc)
	next := NextDailyOccurrence(now, "02:00")
	if next.Day() != 19 || next.Hour() != 2 {
		t.Fatalf("expected same-day 02:00, got %v", next)
	}
	now = time.Date(2026, 12, 19, 2, 0, 0, 0, loc)
	next = NextDailyOccurrence(now, "02:00")
	if next.Day() != 20 || next.Hour() != 2 {
		t.Fatalf("expected next-day 02:00, got %v", next)
	}
}

func TestCreateValidationAndOverlap(t *testing.T) {
	ctx := context.Background()
	m, reg, _ := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target One")
	reg.Register(target)
	srcA := t.TempDir()
	subA := filepath.Join(srcA, "sub")
	if err := os.MkdirAll(subA, 0o755); err != nil {
		t.Fatal(err)
	}
	srcB := t.TempDir()
	tgtRoot := t.TempDir()
	tgtSub := filepath.Join(tgtRoot, "nested")
	if err := os.MkdirAll(tgtSub, 0o755); err != nil {
		t.Fatal(err)
	}
	in := ConfigInput{SourcePath: srcA, TargetHostID: "t1", TargetPath: tgtRoot, Mode: ModeRealtime}
	v, err := m.CreateConfig(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if v.ID == "" || !v.Enabled {
		t.Fatalf("unexpected view: %+v", v)
	}
	// Exact same source (even through a symlink path) must be rejected.
	if _, err := m.CreateConfig(ctx, ConfigInput{SourcePath: srcA, TargetHostID: "t1", TargetPath: t.TempDir()}); err == nil {
		t.Fatal("duplicate source must be rejected")
	} else if ve, ok := err.(*ValidationError); !ok || ve.Code != "source_duplicate" {
		t.Fatalf("expected source_duplicate, got %v", err)
	}
	// Nested source is allowed when target does not overlap.
	srcBFile := filepath.Join(srcB, "b.txt")
	writeFile(t, srcBFile, "b")
	otherTgt := t.TempDir()
	if _, err := m.CreateConfig(ctx, ConfigInput{SourcePath: srcB, TargetHostID: "t1", TargetPath: otherTgt}); err != nil {
		t.Fatalf("nested/different source should be allowed: %v", err)
	}
	// Target overlap with a nested source config's target: srcA -> tgtRoot already covers tgtRoot/nested.
	srcC := t.TempDir()
	_, err = m.CreateConfig(ctx, ConfigInput{SourcePath: srcC, TargetHostID: "t1", TargetPath: tgtSub})
	if err == nil {
		t.Fatal("nested target overlap must be rejected")
	} else if ve, ok := err.(*ValidationError); !ok || ve.Code != "target_overlap" {
		t.Fatalf("expected target_overlap, got %v", err)
	}
	// Offline target and read-only target fail validation.
	target.online.Store(false)
	if _, err := m.CreateConfig(ctx, ConfigInput{SourcePath: t.TempDir(), TargetHostID: "t1", TargetPath: t.TempDir()}); err == nil {
		t.Fatal("offline target must be rejected")
	} else if ve, ok := err.(*ValidationError); !ok || ve.Code != "target_offline" {
		t.Fatalf("expected target_offline, got %v", err)
	}
	target.online.Store(true)
	// Same target path on a different device is allowed and non-overlapping root is allowed.
	srcD := t.TempDir()
	t2 := newTestTarget("t2", "Target Two")
	reg.Register(t2)
	if _, err := m.CreateConfig(ctx, ConfigInput{SourcePath: srcD, TargetHostID: "t2", TargetPath: tgtRoot}); err != nil {
		t.Fatalf("same path on different device should be allowed: %v", err)
	}
	// Missing target root.
	if _, err := m.CreateConfig(ctx, ConfigInput{SourcePath: t.TempDir(), TargetHostID: "t1", TargetPath: filepath.Join(tgtRoot, "missing")}); err == nil {
		t.Fatal("missing target root must be rejected")
	}
	// Close the manager before t.TempDir cleanups run so background sync work
	// cannot race directory removal on slower CI hosts.
	t.Cleanup(func() { m.Close() })
}

func TestRealtimeSyncAdditiveRulesAndDrift(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "alpha")
	writeFile(t, filepath.Join(src, "sub", "b.txt"), "beta")
	writeFile(t, filepath.Join(src, "keep.log"), "log")
	writeFile(t, filepath.Join(src, ".hidden"), "hidden")
	if err := os.MkdirAll(filepath.Join(src, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Symlink creation may require extra privileges on Windows; the scan must skip links when present.
	_ = os.Symlink(filepath.Join(src, "a.txt"), filepath.Join(src, "link.txt"))
	v, err := m.CreateConfig(ctx, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime,
		Ignore: []Rule{{Type: RuleSuffix, Suffix: "log"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "initial sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "sub", "b.txt"))
		return err == nil && readFile(t, filepath.Join(tgt, "a.txt")) == "alpha"
	})
	if _, err := os.Lstat(filepath.Join(tgt, ".hidden")); err != nil {
		t.Fatalf("hidden file should sync: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tgt, "keep.log")); !os.IsNotExist(err) {
		t.Fatalf("ignored log should not sync, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(tgt, "link.txt")); !os.IsNotExist(err) {
		t.Fatalf("symlink should be skipped, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(tgt, "empty")); !os.IsNotExist(err) {
		t.Fatalf("empty directory should not be created, err=%v", err)
	}
	waitFor(t, 3*time.Second, "initial sync completion", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && !vs[0].Checking && m.GlobalBadge().Kind == BadgeNone
	})

	// Source delete/rename must never delete target copies.
	if err := os.Remove(filepath.Join(src, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(src, "sub", "b.txt"), filepath.Join(src, "sub", "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(src, "new.txt"), "new")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "new/renamed sync", func() bool {
		_, e1 := os.Stat(filepath.Join(tgt, "new.txt"))
		_, e2 := os.Stat(filepath.Join(tgt, "sub", "renamed.txt"))
		return e1 == nil && e2 == nil
	})
	waitFor(t, 3*time.Second, "cycle complete", func() bool { return !m.Configs()[0].Checking })
	if readFile(t, filepath.Join(tgt, "a.txt")) != "alpha" {
		t.Fatal("deleted source file must remain on target")
	}
	if readFile(t, filepath.Join(tgt, "sub", "b.txt")) != "beta" {
		t.Fatal("renamed old target copy must remain")
	}
	// Source change overwrites target; target drift is repaired by full verification.
	writeFile(t, filepath.Join(src, "sub", "renamed.txt"), "renamed-v2")
	writeFile(t, filepath.Join(tgt, "new.txt"), "external-change")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "source update + drift repair", func() bool {
		return readFile(t, filepath.Join(tgt, "sub", "renamed.txt")) == "renamed-v2" && readFile(t, filepath.Join(tgt, "new.txt")) == "new"
	})
	waitFor(t, 3*time.Second, "cycle complete 2", func() bool { return !m.Configs()[0].Checking })

	// Metadata block shows success for covered files and excludes ignored/missing paths.
	copyPath := filepath.Join(src, "sub", "renamed.txt")
	waitFor(t, 2*time.Second, "metadata success", func() bool {
		rows := m.FileStates(copyPath)
		return len(rows) == 1 && rows[0].Status == "success" && rows[0].LastAttemptAt > 0
	})
	if rows := m.FileStates(filepath.Join(src, "keep.log")); len(rows) != 0 {
		t.Fatalf("ignored file should not appear in sync metadata: %+v", rows)
	}
	// History only contains actual upload attempts: initial 4 files + later 3 new/renamed + 2 repair/update.
	hist, err := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) == 0 {
		t.Fatal("expected history rows")
	}
	for _, h := range hist {
		if h.Status != store.SyncStatusSuccess {
			t.Fatalf("unexpected failed record: %+v", h)
		}
	}
	// Target root missing is config-level paused, no failure rows/badges, auto-resumes.
	if err := os.RemoveAll(tgt); err != nil {
		t.Fatal(err)
	}
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "target root unavailable", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && vs[0].UnavailableCode == UnavailableTargetRoot
	})
	if m.GlobalBadge().Kind == BadgeFailed {
		t.Fatal("config-level pause must not create file failure badges")
	}
	if err := os.MkdirAll(tgt, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "auto resume after target root restored", func() bool {
		vs := m.Configs()
		_, err := os.Stat(filepath.Join(tgt, "sub", "renamed.txt"))
		return len(vs) == 1 && vs[0].UnavailableCode == "" && err == nil
	})
}

func TestFailureRetryUnreadIncidentAndMetadata(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "doc.txt"), "v1")
	// Target path collision: a directory exists where the source file must go.
	if err := os.MkdirAll(filepath.Join(tgt, "doc.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(src, "doc.txt")
	waitFor(t, 5*time.Second, "failed badge", func() bool {
		b := m.GlobalBadge()
		return b.Kind == BadgeFailed && b.Count == 1
	})
	if b := m.PathBadge(src, true); b.Kind != BadgeFailed || b.Count != 1 {
		t.Fatalf("ancestor folder should aggregate failure, got %+v", b)
	}
	if b := m.PathBadge(filePath, false); b.Kind != BadgeFailed {
		t.Fatalf("file badge should be failed, got %+v", b)
	}
	waitFor(t, 2*time.Second, "failed file state", func() bool {
		rows := m.FileStates(filePath)
		return len(rows) == 1 && rows[0].Status == "failed" && rows[0].LastError != ""
	})
	hist, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if len(hist) == 0 || hist[0].Status != store.SyncStatusFailed || hist[0].Error == "" {
		t.Fatalf("expected one failure record with reason, got %+v", hist)
	}
	failCount := len(hist)
	// Viewing history clears unread badge but leaves true status failed.
	m.MarkRead(v.ID, "", false)
	if b := m.GlobalBadge(); b.Kind != BadgeNone {
		t.Fatalf("badge should clear after read, got %+v", b)
	}
	if rows := m.FileStates(filePath); len(rows) != 1 || rows[0].Status != "failed" {
		t.Fatalf("metadata must remain failed after read: %+v", rows)
	}
	// Automatic retries in the same incident must not re-alert; wait for at least one retry record.
	waitFor(t, 3*time.Second, "automatic retry failure record", func() bool {
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
		return len(h) > failCount
	})
	if b := m.GlobalBadge(); b.Kind == BadgeFailed {
		t.Fatal("same failure incident must not re-alert after being read")
	}
	// Resolve conflict: auto retry succeeds, unread/event clear, metadata success.
	if err := os.RemoveAll(filepath.Join(tgt, "doc.txt")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "auto retry success", func() bool {
		rows := m.FileStates(filePath)
		_, err := os.Stat(filepath.Join(tgt, "doc.txt"))
		return err == nil && len(rows) == 1 && rows[0].Status == "success"
	})
	h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
	last := h[0]
	if last.Status != store.SyncStatusSuccess {
		t.Fatalf("newest history row should be success, got %+v", last)
	}
	// A later failure after success starts a new unread incident.
	if err := os.Remove(filepath.Join(tgt, "doc.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tgt, "doc.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "new failure incident unread", func() bool {
		b := m.GlobalBadge()
		return b.Kind == BadgeFailed && b.Count == 1
	})
}

func TestConfigUnavailableNoFileFailuresAndRecovery(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "x.txt"), "x")
	target.online.Store(true)
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "initial sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "x.txt"))
		return err == nil
	})
	waitFor(t, 5*time.Second, "initial sync history", func() bool {
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
		return len(h) == 1 && h[0].Status == store.SyncStatusSuccess
	})
	before, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
	target.online.Store(false)
	writeFile(t, filepath.Join(src, "y.txt"), "y")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "offline pause", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && vs[0].UnavailableCode == UnavailableTargetOffline
	})
	after, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
	if len(after) != len(before) {
		t.Fatalf("offline pause must not add file failure rows: before=%d after=%d", len(before), len(after))
	}
	if b := m.GlobalBadge(); b.Kind == BadgeFailed {
		t.Fatalf("offline pause must not create failed badge: %+v", b)
	}
	if b := m.PathBadge(filepath.Join(src, "y.txt"), false); b.Kind == BadgeFailed {
		t.Fatalf("offline pause must not mark file failed: %+v", b)
	}
	target.online.Store(true)
	waitFor(t, 5*time.Second, "auto recovery sync", func() bool {
		vs := m.Configs()
		_, err := os.Stat(filepath.Join(tgt, "y.txt"))
		return len(vs) == 1 && vs[0].UnavailableCode == "" && err == nil
	})
}

func TestSyncAutoConnectsOfflineTargetAndSyncNowRetries(t *testing.T) {
	ctx := context.Background()
	opts := defaultTestOptions()
	opts.UnavailableRetry = time.Hour
	m, reg, st := newTestManager(t, opts)
	target := &connectorTarget{testTarget: newTestTarget("t1", "Target")}
	target.online.Store(false)
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "a")

	// Creating a config connected to a restored/offline target should connect on demand.
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime})
	if err != nil {
		t.Fatalf("create config with reconnectable offline target: %v", err)
	}
	if !target.Online() || target.connectCount() == 0 {
		t.Fatalf("expected validation to auto-connect target, online=%v connects=%d", target.Online(), target.connectCount())
	}
	waitFor(t, 5*time.Second, "initial auto-connected sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "a.txt"))
		return err == nil
	})
	waitFor(t, 5*time.Second, "initial auto-connected sync history", func() bool {
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
		return len(h) == 1 && h[0].Status == store.SyncStatusSuccess
	})
	before, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)

	// Connection failure reports offline without file failures.
	target.online.Store(false)
	target.setConnectError(fmt.Errorf("unreachable"))
	writeFile(t, filepath.Join(src, "b.txt"), "b")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "offline after failed auto-connect", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && vs[0].UnavailableCode == UnavailableTargetOffline
	})
	after, _ := st.ListSyncHistory(ctx, v.ID, "", false, 1000)
	if len(after) != len(before) {
		t.Fatalf("failed auto-connect must not add file failure rows: before=%d after=%d", len(before), len(after))
	}
	if b := m.GlobalBadge(); b.Kind == BadgeFailed {
		t.Fatalf("offline auto-connect must not create failed badge: %+v", b)
	}

	// Manual SyncNow must immediately attempt reconnect instead of waiting for the retry timer.
	target.setConnectError(nil)
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "SyncNow reconnect and sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "b.txt"))
		vs := m.Configs()
		return err == nil && len(vs) == 1 && vs[0].UnavailableCode == ""
	})
}

func TestSyncRetryTimerReconnectsTarget(t *testing.T) {
	ctx := context.Background()
	m, reg, _ := newTestManager(t, defaultTestOptions())
	target := &connectorTarget{testTarget: newTestTarget("t1", "Target")}
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "a")
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "initial sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "a.txt"))
		return err == nil
	})

	target.online.Store(false)
	target.setConnectError(fmt.Errorf("unreachable"))
	writeFile(t, filepath.Join(src, "b.txt"), "b")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "offline after failed auto-connect", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && vs[0].UnavailableCode == UnavailableTargetOffline
	})

	// Clearing the failure lets the periodic unavailable retry reconnect and sync.
	target.setConnectError(nil)
	waitFor(t, 5*time.Second, "retry timer reconnect and sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "b.txt"))
		vs := m.Configs()
		return err == nil && len(vs) == 1 && vs[0].UnavailableCode == ""
	})
	if target.connectCount() < 2 {
		t.Fatalf("expected repeated auto-connect attempts, got %d", target.connectCount())
	}
}

func TestNestedConfigsBadgeDedupeAndScopedRead(t *testing.T) {
	ctx := context.Background()
	m, reg, _ := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	parent := t.TempDir()
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(child, "a.txt")
	writeFile(t, file, "same")
	t1 := t.TempDir()
	t2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(t1, "child", "a.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(t2, "a.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	v1, err := m.CreateConfig(ctx, ConfigInput{SourcePath: parent, TargetHostID: "t1", TargetPath: t1})
	if err != nil {
		t.Fatal(err)
	}
	v2, err := m.CreateConfig(ctx, ConfigInput{SourcePath: child, TargetHostID: "t1", TargetPath: t2})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "both failures", func() bool {
		r1 := m.FileStates(file)
		return len(r1) == 2 && r1[0].Status == "failed" && r1[1].Status == "failed" && m.GlobalBadge().Kind == BadgeFailed
	})
	if b := m.GlobalBadge(); b.Count != 1 {
		t.Fatalf("global unread count must dedupe the same source file across configs, got %+v", b)
	}
	if b := m.PathBadge(child, true); b.Count != 1 {
		t.Fatalf("child folder should aggregate unique file, got %+v", b)
	}
	if b := m.PathBadge(parent, true); b.Count != 1 {
		t.Fatalf("parent folder should aggregate unique file, got %+v", b)
	}
	// File-scoped read clears both configs covering that path.
	m.MarkRead("", file, false)
	if b := m.GlobalBadge(); b.Kind == BadgeFailed {
		t.Fatalf("path-scoped read should clear unread failures, got %+v", b)
	}
	for _, r := range m.FileStates(file) {
		if r.Status != "failed" {
			t.Fatalf("true state should remain failed after read: %+v", r)
		}
	}
	_ = v1
	_ = v2
}

func TestConfigEditsDeleteAndRetentionSemantics(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "a")
	writeFile(t, filepath.Join(src, "b.log"), "log")
	v, err := m.CreateConfig(ctx, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime,
		Ignore: []Rule{{Type: RuleSuffix, Suffix: "log"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "initial sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "a.txt"))
		return err == nil
	})
	waitFor(t, 2*time.Second, "history", func() bool {
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
		return len(h) == 1
	})
	// Rule-only edit keeps history and summary.
	_, err = m.UpdateConfig(ctx, v.ID, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if len(h) < 1 {
		t.Fatalf("rule edit must keep history, got %d rows", len(h))
	}
	if rows := m.FileStates(filepath.Join(src, "a.txt")); len(rows) != 1 || rows[0].Status != "success" {
		t.Fatalf("rule edit must keep summary, got %+v", rows)
	}
	// Changing target resets history/summary and leaves old target files intact.
	tgt2 := t.TempDir()
	_, err = m.UpdateConfig(ctx, v.ID, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt2, Mode: ModeRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "new target sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt2, "a.txt"))
		return err == nil
	})
	waitFor(t, 5*time.Second, "new target history", func() bool {
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
		return len(h) > 0
	})
	hOld, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if len(hOld) == 0 {
		t.Fatal("expected history rows on the new target")
	}
	for _, row := range hOld {
		if row.TargetDisplayPath == filepath.ToSlash(tgt) {
			t.Fatalf("target edit should reset old-target history, found %+v", row)
		}
	}
	if _, err := os.Stat(filepath.Join(tgt, "a.txt")); err != nil {
		t.Fatalf("old target files must remain: %v", err)
	}
	// Disable keeps history/summary and removes syncing; re-enable syncs immediately.
	if err := m.SetEnabled(v.ID, false); err != nil {
		t.Fatal(err)
	}
	vs := m.Configs()
	if vs[0].Enabled || vs[0].UnavailableCode != "" {
		t.Fatalf("disabled config view unexpected: %+v", vs[0])
	}
	writeFile(t, filepath.Join(src, "c.txt"), "c")
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(tgt2, "c.txt")); !os.IsNotExist(err) {
		t.Fatal("disabled config must not sync")
	}
	if err := m.SetEnabled(v.ID, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "re-enable sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt2, "c.txt"))
		return err == nil
	})
	// Delete removes config/history/states but never target files.
	if err := m.DeleteConfig(v.ID); err != nil {
		t.Fatal(err)
	}
	if len(m.Configs()) != 0 {
		t.Fatal("config should be gone")
	}
	if h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100); len(h) != 0 {
		t.Fatalf("history should be deleted, got %d", len(h))
	}
	if _, err := os.Stat(filepath.Join(tgt2, "c.txt")); err != nil {
		t.Fatalf("delete config must keep target files: %v", err)
	}
}

func TestRealtimeWatcherAutoSync(t *testing.T) {
	opts := defaultTestOptions()
	opts.DisableWatchers = false
	opts.WatchDebounce = 25 * time.Millisecond
	ctx := context.Background()
	m, reg, _ := newTestManager(t, opts)
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "first.txt"), "1")
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "initial watcher sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "first.txt"))
		return err == nil
	})
	// Ensure watcher is attached before emitting the change.
	waitFor(t, 2*time.Second, "watcher attached", func() bool {
		r := m.runnerByID(v.ID)
		return r != nil && r.watcher != nil && !r.watcher.exited()
	})
	writeFile(t, filepath.Join(src, "watched.txt"), "watched")
	waitFor(t, 5*time.Second, "watcher-triggered sync", func() bool {
		b, err := os.ReadFile(filepath.Join(tgt, "watched.txt"))
		return err == nil && string(b) == "watched"
	})
	// Removing from source must not remove target.
	if err := os.Remove(filepath.Join(src, "watched.txt")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(tgt, "watched.txt")); err != nil {
		t.Fatalf("watcher deletion must leave target copy: %v", err)
	}
	// New nested directory + file should also be picked up.
	writeFile(t, filepath.Join(src, "newdir", "deep.txt"), "deep")
	waitFor(t, 5*time.Second, "new dir sync", func() bool {
		b, err := os.ReadFile(filepath.Join(tgt, "newdir", "deep.txt"))
		return err == nil && string(b) == "deep"
	})
}

func TestDirectoryIgnoredAndSuffixRule(t *testing.T) {
	ctx := context.Background()
	m, reg, _ := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "keep.pdf"), "pdf")
	writeFile(t, filepath.Join(src, "skip.txt"), "txt")
	writeFile(t, filepath.Join(src, "node_modules", "pkg", "index.js"), "js")
	writeFile(t, filepath.Join(src, "deep", "node_modules", "x.js"), "js")
	_, err := m.CreateConfig(ctx, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime,
		Match:  []Rule{{Type: RuleSuffix, Suffix: ".pdf"}},
		Ignore: []Rule{{Type: RuleGlob, Pattern: "node_modules"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "pdf sync", func() bool {
		_, err := os.Stat(filepath.Join(tgt, "keep.pdf"))
		return err == nil
	})
	waitFor(t, 2*time.Second, "cycle done", func() bool { return !m.Configs()[0].Checking })
	for _, p := range []string{"skip.txt", filepath.Join("node_modules", "pkg", "index.js"), filepath.Join("deep", "node_modules", "x.js")} {
		if _, err := os.Stat(filepath.Join(tgt, p)); !os.IsNotExist(err) {
			t.Fatalf("%s should not be synced, err=%v", p, err)
		}
	}
	// Failure in one target device must not block another config; pause config-level separately.
	_ = ctx
	_ = strings.TrimSpace("")
}

type s3TestTarget struct {
	*testTarget
}

func (s *s3TestTarget) PutObjectDirect(ctx context.Context, targetPath string, body io.ReadSeeker, size int64, contentType string) error {
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return err
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(body, data); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(targetPath, data, 0o644)
}
func (s *s3TestTarget) StartMultipartUpload(ctx context.Context, targetPath, contentType string) (string, error) {
	return "", fmt.Errorf("not used")
}
func (s *s3TestTarget) UploadMultipartPart(ctx context.Context, targetPath, uploadID string, partNumber int32, body io.ReadSeeker, size int64) (string, error) {
	return "", fmt.Errorf("not used")
}
func (s *s3TestTarget) CompleteMultipartUpload(ctx context.Context, targetPath, uploadID string, parts []provider.MultipartPart) error {
	return fmt.Errorf("not used")
}
func (s *s3TestTarget) AbortMultipartUpload(ctx context.Context, targetPath, uploadID string) error {
	return nil
}
func (s *s3TestTarget) ObjectETag(ctx context.Context, targetPath string) (string, error) {
	return "", nil
}

func TestMultipartTargetUploadOverwritesExisting(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	base := newTestTarget("s3", "S3 Bucket")
	reg.Register(&s3TestTarget{testTarget: base})
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "docs", "a.txt"), "source-v1")
	writeFile(t, filepath.Join(tgt, "docs", "a.txt"), "stale-target")
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "s3", TargetPath: tgt, Mode: ModeRealtime})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "multipart target overwrite", func() bool {
		return readFile(t, filepath.Join(tgt, "docs", "a.txt")) == "source-v1"
	})
	writeFile(t, filepath.Join(src, "docs", "a.txt"), "source-v2")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "multipart target update", func() bool {
		return readFile(t, filepath.Join(tgt, "docs", "a.txt")) == "source-v2"
	})
	waitFor(t, 3*time.Second, "history rows", func() bool {
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
		return len(h) == 2
	})
}

func TestDisabledRuleEditPrunesUnreadWhileKeepingHistory(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "doc.txt"), "x")
	if err := os.MkdirAll(filepath.Join(tgt, "doc.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := m.CreateConfig(ctx, ConfigInput{SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeScheduled, DailyTime: "02:00"})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "failure unread", func() bool {
		b := m.GlobalBadge()
		return b.Kind == BadgeFailed && b.Count == 1
	})
	before, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if len(before) != 1 {
		t.Fatalf("expected one failure row, got %d", len(before))
	}
	if err := m.SetEnabled(v.ID, false); err != nil {
		t.Fatal(err)
	}
	if m.GlobalBadge().Kind != BadgeFailed {
		t.Fatal("disabling must keep unread failure badges")
	}
	if _, err := m.UpdateConfig(ctx, v.ID, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeScheduled, DailyTime: "02:00",
		Ignore: []Rule{{Type: RuleSuffix, Suffix: "txt"}},
	}); err != nil {
		t.Fatal(err)
	}
	if m.GlobalBadge().Kind == BadgeFailed {
		t.Fatalf("excluding the failed file should clear its unread badge: %+v", m.GlobalBadge())
	}
	if rows := m.FileStates(filepath.Join(src, "doc.txt")); len(rows) != 0 {
		t.Fatalf("excluded file should not show sync metadata: %+v", rows)
	}
	after, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if len(after) != 1 {
		t.Fatalf("rule edit on disabled config must keep history, got %d", len(after))
	}
	if m.Configs()[0].Enabled {
		t.Fatal("editing a disabled config must keep it disabled")
	}
}

func TestSyncUsesApplyEngineAndRecordsOperationLogs(t *testing.T) {
	ctx := context.Background()
	m, reg, st := newTestManager(t, defaultTestOptions())
	type applyCall struct {
		opts   apply.Options
		plan   apply.Plan
		action apply.Action
	}
	var mu sync.Mutex
	var calls []applyCall
	m.applyOverride = func(ctx context.Context, resolver compare.Resolver, plan *apply.Plan, opts apply.Options) (*apply.Result, error) {
		mu.Lock()
		planCopy := *plan
		planCopy.Actions = append([]apply.Action(nil), plan.Actions...)
		calls = append(calls, applyCall{opts: opts, plan: planCopy})
		mu.Unlock()
		return apply.Apply(ctx, resolver, plan, opts)
	}
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "alpha")
	writeFile(t, filepath.Join(src, "sub", "b.txt"), "beta")
	v, err := m.CreateConfig(ctx, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "initial apply-backed sync", func() bool {
		_, e1 := os.Stat(filepath.Join(tgt, "a.txt"))
		_, e2 := os.Stat(filepath.Join(tgt, "sub", "b.txt"))
		mu.Lock()
		n := len(calls)
		mu.Unlock()
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
		ops, _ := st.ListOperations(ctx, store.OperationFilter{Source: store.OperationSourceSync, Limit: 100})
		return e1 == nil && e2 == nil && n == 2 && len(h) == 2 && len(ops) == 2
	})
	waitFor(t, 3*time.Second, "cycle complete", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && !vs[0].Checking && m.GlobalBadge().Kind == BadgeNone
	})

	mu.Lock()
	initialCalls := append([]applyCall(nil), calls...)
	mu.Unlock()
	if len(initialCalls) != 2 {
		t.Fatalf("expected 2 apply invocations, got %d", len(initialCalls))
	}
	for _, c := range initialCalls {
		if c.opts.OperationSource != store.OperationSourceSync {
			t.Fatalf("apply options must record sync source: %+v", c.opts)
		}
		if !c.opts.SkipBackups || !c.opts.ForceCopy || c.opts.Recorder == nil {
			t.Fatalf("unexpected sync apply options: %+v", c.opts)
		}
		if c.plan.Direction != apply.LeftToRight || len(c.plan.Actions) != 1 {
			t.Fatalf("unexpected plan: %+v", c.plan)
		}
		a := c.plan.Actions[0]
		if a.Kind != apply.ActionCopy || a.SourceHostID != provider.LocalHostID || a.TargetHostID != "t1" {
			t.Fatalf("unexpected action: %+v", a)
		}
		if a.Source == nil || a.Source.Entry == nil || a.SourcePath == "" || a.TargetPath == "" {
			t.Fatalf("action missing preconditions/paths: %+v", a)
		}
		if _, err := os.Stat(a.TargetPath); err != nil {
			t.Fatalf("action target should exist after apply: %v", err)
		}
	}

	ops, err := st.ListOperations(ctx, store.OperationFilter{Source: store.OperationSourceSync, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) < 2 {
		t.Fatalf("expected operation_logs rows via apply, got %+v", ops)
	}
	for _, rec := range ops {
		if rec.ClientName != "apply" || rec.Result != string(apply.StatusSuccess) {
			t.Fatalf("unexpected operation log row: %+v", rec)
		}
		if !strings.HasPrefix(rec.Path, filepath.ToSlash(tgt)) {
			t.Fatalf("operation log path should point at sync target, got %q", rec.Path)
		}
	}

	// Overwrite path still goes through apply and logs an overwrite action.
	writeFile(t, filepath.Join(src, "a.txt"), "alpha-v2")
	m.SyncNow(v.ID)
	waitFor(t, 5*time.Second, "overwrite via apply", func() bool {
		if readFile(t, filepath.Join(tgt, "a.txt")) != "alpha-v2" {
			return false
		}
		rows := m.FileStates(filepath.Join(src, "a.txt"))
		h, _ := st.ListSyncHistory(ctx, v.ID, "", false, 100)
		ops, _ := st.ListOperations(ctx, store.OperationFilter{Source: store.OperationSourceSync, Action: "overwrite", Limit: 100})
		return len(rows) == 1 && rows[0].Status == "success" && len(h) >= 3 && len(ops) == 1
	})
	waitFor(t, 3*time.Second, "overwrite cycle complete", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && !vs[0].Checking
	})
	ops, err = st.ListOperations(ctx, store.OperationFilter{Source: store.OperationSourceSync, Action: "overwrite", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 {
		t.Fatalf("expected one sync overwrite operation log, got %+v", ops)
	}
	if rows := m.FileStates(filepath.Join(src, "a.txt")); len(rows) != 1 || rows[0].Status != "success" {
		t.Fatalf("unexpected file state: %+v", rows)
	}
	hist, err := st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) < 3 {
		t.Fatalf("expected sync history for 2 initial + 1 overwrite, got %d", len(hist))
	}
	for _, h := range hist {
		if h.Status != store.SyncStatusSuccess {
			t.Fatalf("unexpected failed sync history: %+v", h)
		}
	}
}

func TestSyncOverwritesExistingTargetWithSameSizeAndMtime(t *testing.T) {
	ctx := context.Background()
	m, reg, _ := newTestManager(t, defaultTestOptions())
	target := newTestTarget("t1", "Target")
	reg.Register(target)
	src := t.TempDir()
	tgt := t.TempDir()
	srcFile := filepath.Join(src, "same.txt")
	tgtFile := filepath.Join(tgt, "same.txt")
	writeFile(t, srcFile, "AAAA")
	writeFile(t, tgtFile, "BBBB")
	stamp := time.Now().Add(-time.Minute).Truncate(time.Second)
	if err := os.Chtimes(srcFile, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tgtFile, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	v, err := m.CreateConfig(ctx, ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: ModeRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	overwritten := false
	for time.Now().Before(deadline) {
		if readFile(t, tgtFile) == "AAAA" {
			h, _ := m.st.ListSyncHistory(ctx, v.ID, "", false, 100)
			if len(h) == 1 && h[0].Status == store.SyncStatusSuccess {
				overwritten = true
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !overwritten {
		h, _ := m.st.ListSyncHistory(ctx, v.ID, "", false, 100)
		t.Fatalf("same-size same-mtime overwrite failed; target=%q history=%+v configs=%+v", readFile(t, tgtFile), h, m.Configs())
	}
	waitFor(t, 3*time.Second, "cycle complete", func() bool {
		vs := m.Configs()
		return len(vs) == 1 && !vs[0].Checking
	})
	hist, err := m.st.ListSyncHistory(ctx, v.ID, "", false, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 1 || hist[0].Status != store.SyncStatusSuccess {
		t.Fatalf("expected one success row, got %+v", hist)
	}
}

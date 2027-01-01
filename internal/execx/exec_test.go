package execx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/policy"
	"github.com/11ucas/sonar/internal/provider"
	localprov "github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

func openExecTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "exec-audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func execPolicy(cfg config.PolicyConfig, hosts ...string) config.PolicyConfig {
	for _, host := range hosts {
		cfg.SetHostRule(config.PolicyHostRule{HostID: host, Permission: config.PolicyHostPermExec})
	}
	return cfg
}

func enabledExecPolicy(hosts ...string) config.PolicyConfig {
	cfg := config.DefaultPolicyConfig()
	cfg.Enabled = true
	cfg.Exec.Enabled = true
	return execPolicy(cfg, hosts...)
}

func newExecTestService(t *testing.T, cfg config.PolicyConfig) (*Service, *store.Store, *policy.Guard, *localprov.Provider, string) {
	t.Helper()
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	guard := policy.NewGuard(policy.GuardOptions{
		Config:    cfg,
		HomeDir:   filepath.Join(root, "home"),
		ConfigDir: filepath.Join(root, "config"),
		DataDir:   filepath.Join(root, "data"),
		GOOS:      runtime.GOOS,
	})
	st := openExecTestStore(t)
	local := localprov.New(nil)
	registry := provider.NewRegistry()
	registry.Register(local)
	svc := NewService(guard, st, registry)
	return svc, st, guard, local, workDir
}

func testEchoBothCommand() string {
	if runtime.GOOS == "windows" {
		return `Write-Output 'hello'; [Console]::Error.WriteLine('warn')`
	}
	return `printf 'hello\n'; printf 'warn\n' >&2`
}

func testLongCommand() string {
	if runtime.GOOS == "windows" {
		return "Start-Sleep -Seconds 30"
	}
	return "sleep 30"
}

func testMarkerCommand(path string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`Set-Content -Path "%s" -Value x`, path)
	}
	return fmt.Sprintf(`touch "%s"`, path)
}

func testDeleteDirCommand(path string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`Remove-Item -Recurse -Force "%s"`, path)
	}
	return fmt.Sprintf(`rm -rf "%s"`, path)
}

func unmarshalAuditMeta(t *testing.T, raw string) auditMetadata {
	t.Helper()
	var meta auditMetadata
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		t.Fatalf("unmarshal audit meta %q: %v", raw, err)
	}
	return meta
}

func TestExecDisabledByDefaultAndNoBypassHint(t *testing.T) {
	cfg := config.DefaultPolicyConfig()
	cfg.Enabled = true // shared policy on, but exec still disabled
	svc, st, _, _, workDir := newExecTestService(t, cfg)
	marker := filepath.Join(t.TempDir(), "should-not-exist")
	command := testMarkerCommand(marker)

	if _, err := svc.Check("local", command); !errors.Is(err, policy.ErrExecDisabled) {
		t.Fatalf("Check err = %v, want ErrExecDisabled", err)
	}
	res, err := svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: command})
	if !errors.Is(err, policy.ErrExecDisabled) {
		t.Fatalf("Exec err = %v, want ErrExecDisabled", err)
	}
	if res.Outcome != OutcomeBlocked || res.AuditID == 0 {
		t.Fatalf("result = %+v", res)
	}
	if strings.Contains(strings.ToLower(err.Error()), "enable") || strings.Contains(err.Error(), "--") {
		t.Fatalf("disabled error must not hint at a bypass: %q", err.Error())
	}
	if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("command must not execute while disabled: stat err=%v", statErr)
	}
	rows, err := st.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Result != OutcomeBlocked || rows[0].HostID != "local" {
		t.Fatalf("audit rows = %+v", rows)
	}
}

func TestExecLocalStreamsResultAndWritesAudit(t *testing.T) {
	svc, st, _, _, workDir := newExecTestService(t, enabledExecPolicy("local"))
	cmd := testEchoBothCommand()
	var mu sync.Mutex
	var events []provider.ExecStream
	res, err := svc.Exec(context.Background(), Request{
		HostID:  "local",
		Dir:     workDir,
		Command: cmd,
		OnOutput: func(stream provider.ExecStream, data []byte) {
			mu.Lock()
			events = append(events, stream)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("Exec local: %v", err)
	}
	if res.Outcome != OutcomeSuccess || res.ExitCode != 0 || res.AuditID == 0 {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains(res.Stdout, "hello") || !strings.Contains(res.Stderr, "warn") {
		t.Fatalf("output stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
	mu.Lock()
	seenOut, seenErr := false, false
	for _, ev := range events {
		if ev == provider.ExecStdout {
			seenOut = true
		}
		if ev == provider.ExecStderr {
			seenErr = true
		}
	}
	mu.Unlock()
	if !seenOut || !seenErr {
		t.Fatalf("stream events = %+v", events)
	}

	verdict, err := svc.Check("local", "echo hi")
	if err != nil || !verdict.Allowed {
		t.Fatalf("Check allowed verdict = %+v err=%v", verdict, err)
	}

	rows, err := st.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.Source != store.OperationSourceExec || row.HostID != "local" || row.Path != workDir ||
		row.Action != ActionExec || row.ParamsSummary != cmd || row.Result != OutcomeSuccess ||
		row.Reason != "ok" || row.RiskLevel != "L1" || row.ID != res.AuditID ||
		row.DurationMs != res.DurationMs {
		t.Fatalf("audit row = %+v result=%+v", row, res)
	}
	meta := unmarshalAuditMeta(t, row.MetaJSON)
	if meta.ExitCode != 0 || meta.TimedOut || meta.Canceled || !strings.Contains(meta.StdoutSummary, "hello") ||
		!strings.Contains(meta.StderrSummary, "warn") {
		t.Fatalf("audit meta = %+v", meta)
	}

	exitRes, err := svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: "exit 4"})
	if err != nil {
		t.Fatalf("non-zero exit should not error: %v", err)
	}
	if exitRes.Outcome != OutcomeExitError || exitRes.ExitCode != 4 {
		t.Fatalf("exit result = %+v", exitRes)
	}
	rows, err = st.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec, Result: OutcomeExitError})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Reason != "exit code 4" ||
		unmarshalAuditMeta(t, rows[0].MetaJSON).ExitCode != 4 {
		t.Fatalf("exit audit rows = %+v", rows)
	}
}

func TestExecDangerousBlockConfirmAndAllowlist(t *testing.T) {
	svc, st, guard, _, workDir := newExecTestService(t, enabledExecPolicy("local"))
	target := filepath.Join(workDir, "danger-target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(target, "keep.txt")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	deleteCmd := testDeleteDirCommand(target)

	// Block mode: dangerous command is rejected before execution.
	res, err := svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: deleteCmd})
	if !errors.Is(err, policy.ErrDangerousCommand) {
		t.Fatalf("block err = %v, want ErrDangerousCommand", err)
	}
	if res.Outcome != OutcomeBlocked || res.Category != "destructive_delete" {
		t.Fatalf("block result = %+v", res)
	}
	if _, statErr := os.Stat(victim); statErr != nil {
		t.Fatalf("dangerous command must not execute in block mode: %v", statErr)
	}

	// Confirm mode without confirmation: still rejected before execution.
	confirmCfg := enabledExecPolicy("local")
	confirmCfg.Exec.DangerousMode = config.ExecDangerousConfirm
	guard.UpdateConfig(confirmCfg)
	res, err = svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: deleteCmd})
	if !errors.Is(err, policy.ErrCommandNeedsConfirm) {
		t.Fatalf("confirm err = %v, want ErrCommandNeedsConfirm", err)
	}
	if res.Outcome != OutcomeNeedsConfirmation || res.Category != "destructive_delete" {
		t.Fatalf("confirm result = %+v", res)
	}
	if _, statErr := os.Stat(victim); statErr != nil {
		t.Fatalf("unconfirmed command must not execute: %v", statErr)
	}
	verdict, err := svc.Check("local", deleteCmd)
	if err != nil || !verdict.NeedsConfirmation || verdict.Category != "destructive_delete" {
		t.Fatalf("Check confirm verdict = %+v err=%v", verdict, err)
	}

	// Explicit confirmation allows execution and records L2 audit risk.
	res, err = svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: deleteCmd, Confirmed: true})
	if err != nil {
		t.Fatalf("confirmed dangerous command: %v", err)
	}
	if res.Outcome != OutcomeSuccess || res.ExitCode != 0 {
		t.Fatalf("confirmed result = %+v", res)
	}
	if _, statErr := os.Stat(target); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("confirmed command should remove target: %v", statErr)
	}
	rows, err := st.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec, Result: OutcomeSuccess})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].RiskLevel != "L2" {
		t.Fatalf("confirmed audit rows = %+v", rows)
	}
	meta := unmarshalAuditMeta(t, rows[0].MetaJSON)
	if !meta.Confirmed || meta.Category != "destructive_delete" {
		t.Fatalf("confirmed audit meta = %+v", meta)
	}

	// Allowlist: only listed command basenames are allowed.
	allowCfg := enabledExecPolicy("local")
	allowCfg.Exec.AllowedCommands = []string{"echo"}
	guard.UpdateConfig(allowCfg)
	okRes, err := svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: "echo hi"})
	if err != nil {
		t.Fatalf("allowlisted echo: %v", err)
	}
	if okRes.Outcome != OutcomeSuccess || !strings.Contains(okRes.Stdout, "hi") {
		t.Fatalf("allowlisted result = %+v", okRes)
	}
	denied, err := svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: "whoami"})
	if !errors.Is(err, policy.ErrCommandNotAllowed) {
		t.Fatalf("allowlist deny err = %v, want ErrCommandNotAllowed", err)
	}
	if denied.Outcome != OutcomeBlocked || denied.Category != "command_not_allowed" {
		t.Fatalf("allowlist denied result = %+v", denied)
	}

	// Custom denied patterns are enforced even in confirm mode.
	denyCfg := enabledExecPolicy("local")
	denyCfg.Exec.DangerousMode = config.ExecDangerousConfirm
	denyCfg.Exec.DeniedPatterns = []string{"go *"}
	guard.UpdateConfig(denyCfg)
	if _, err := svc.Exec(context.Background(), Request{HostID: "local", Dir: workDir, Command: "go version"}); !errors.Is(err, policy.ErrCommandNotAllowed) {
		t.Fatalf("denied pattern err = %v, want ErrCommandNotAllowed", err)
	}
}

func TestExecTimeoutCancelAuditAndUnsupportedHost(t *testing.T) {
	svc, st, _, _, workDir := newExecTestService(t, enabledExecPolicy("local"))
	res, err := svc.Exec(context.Background(), Request{
		HostID:  "local",
		Dir:     workDir,
		Command: testLongCommand(),
		Timeout: 120 * time.Millisecond,
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout err = %v, want DeadlineExceeded", err)
	}
	if res.Outcome != OutcomeTimeout || !res.TimedOut || res.AuditID == 0 {
		t.Fatalf("timeout result = %+v", res)
	}
	rows, err := st.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec, Result: OutcomeTimeout})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Reason != context.DeadlineExceeded.Error() {
		t.Fatalf("timeout audit rows = %+v", rows)
	}
	if meta := unmarshalAuditMeta(t, rows[0].MetaJSON); !meta.TimedOut || meta.DurationMs < 0 {
		t.Fatalf("timeout audit meta = %+v", meta)
	}

	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(120*time.Millisecond, cancel)
	defer timer.Stop()
	res, err = svc.Exec(ctx, Request{HostID: "local", Dir: workDir, Command: testLongCommand()})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v, want Canceled", err)
	}
	if res.Outcome != OutcomeCanceled || !res.Canceled {
		t.Fatalf("cancel result = %+v", res)
	}
	rows, err = st.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec, Result: OutcomeCanceled})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || unmarshalAuditMeta(t, rows[0].MetaJSON).Canceled != true {
		t.Fatalf("cancel audit rows = %+v", rows)
	}

	// A host whose provider does not implement CommandExecutor (Daemon/Connect,
	// S3) is rejected explicitly with ErrUnsupported.
	resolver := &staticResolver{providers: map[provider.HostID]provider.FileProvider{
		"local":    localprov.New(nil),
		"daemon-1": nonExecProvider{id: "daemon-1", kind: "daemon"},
	}}
	guardCfg := enabledExecPolicy("local", "daemon-1")
	svc.guard.UpdateConfig(guardCfg)
	unsupportedSvc := NewService(svc.guard, st, resolver)
	if _, err := unsupportedSvc.Check("daemon-1", "echo hi"); !errors.Is(err, provider.ErrUnsupported) {
		t.Fatalf("Check unsupported err = %v, want ErrUnsupported", err)
	}
	res, err = unsupportedSvc.Exec(context.Background(), Request{HostID: "daemon-1", Dir: "/srv", Command: "echo hi"})
	if !errors.Is(err, provider.ErrUnsupported) {
		t.Fatalf("unsupported err = %v, want ErrUnsupported", err)
	}
	if res.Outcome != OutcomeUnsupported || res.AuditID == 0 {
		t.Fatalf("unsupported result = %+v", res)
	}
	// Host permission is still required before support is revealed.
	if _, err := unsupportedSvc.Exec(context.Background(), Request{HostID: "daemon-2", Dir: "/srv", Command: "echo hi"}); !errors.Is(err, policy.ErrHostNotAllowed) {
		t.Fatalf("ungranted host err = %v, want ErrHostNotAllowed", err)
	}
}

type staticResolver struct {
	providers map[provider.HostID]provider.FileProvider
}

func (r *staticResolver) Get(id provider.HostID) (provider.FileProvider, bool) {
	p, ok := r.providers[id]
	return p, ok
}

type nonExecProvider struct {
	provider.FileProvider
	id   provider.HostID
	kind string
}

func (p nonExecProvider) HostID() provider.HostID { return p.id }
func (p nonExecProvider) DisplayName() string     { return string(p.id) }
func (p nonExecProvider) Kind() string            { return p.kind }
func (p nonExecProvider) Online() bool            { return true }
func (p nonExecProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}

func TestExecAvailability(t *testing.T) {
	disabledCfg := config.DefaultPolicyConfig()
	disabledCfg.Enabled = true
	svc, _, guard, _, _ := newExecTestService(t, disabledCfg)
	if err := svc.Availability("local"); !errors.Is(err, policy.ErrExecDisabled) {
		t.Fatalf("disabled availability = %v, want ErrExecDisabled", err)
	}

	guard.UpdateConfig(enabledExecPolicy("local"))
	if err := svc.Availability("local"); err != nil {
		t.Fatalf("enabled local availability = %v", err)
	}
	if err := svc.Availability("ssh-other"); !errors.Is(err, policy.ErrHostNotAllowed) {
		t.Fatalf("ungranted host availability = %v, want ErrHostNotAllowed", err)
	}

	resolver := &staticResolver{providers: map[provider.HostID]provider.FileProvider{
		"local":    localprov.New(nil),
		"daemon-1": nonExecProvider{id: "daemon-1", kind: "daemon"},
	}}
	guard.UpdateConfig(enabledExecPolicy("local", "daemon-1"))
	svc = NewService(guard, nil, resolver)
	if err := svc.Availability("daemon-1"); !errors.Is(err, provider.ErrUnsupported) {
		t.Fatalf("unsupported host availability = %v, want ErrUnsupported", err)
	}
	var nilSvc *Service
	if err := nilSvc.Availability("local"); !errors.Is(err, policy.ErrExecDisabled) {
		t.Fatalf("nil service availability = %v, want ErrExecDisabled", err)
	}
}

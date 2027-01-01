package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/execx"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func newCommandPanelTestApp(t *testing.T, configure func(*config.Config)) (*App, *engine.Engine, string, func()) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{dir}
	if configure != nil {
		configure(cfg)
	}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eng.Indexer.ScanAll(context.Background())
	_ = eng.Search.Reload(context.Background())
	app := NewApp(eng, dir)
	cleanup := func() {
		app.Close()
		_ = eng.Close()
	}
	return app, eng, dir, cleanup
}

func enableLocalExecPolicy(cfg *config.Config) {
	cfg.Policy = config.DefaultPolicyConfig()
	cfg.Policy.Enabled = true
	cfg.Policy.Exec.Enabled = true
	cfg.Policy.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermExec})
}

func testEchoCommand(text string) string {
	if runtime.GOOS == "windows" {
		return "Write-Output '" + text + "'"
	}
	return "echo " + text
}

func testStreamingCommand() string {
	if runtime.GOOS == "windows" {
		return "Write-Output 'first'; Start-Sleep -Milliseconds 600; Write-Output 'second'"
	}
	return "printf 'first\n'; sleep 0.6; printf 'second\n'"
}

func testDangerousDeleteCommand(target string) string {
	if runtime.GOOS == "windows" {
		return "Remove-Item -Recurse -Force \"" + target + "\""
	}
	return "rm -rf \"" + target + "\""
}

func waitCommandSnapshot(t *testing.T, pt *PreviewTab) commandTabSnapshot {
	t.Helper()
	if pt == nil || pt.command == nil {
		t.Fatal("expected a command output tab")
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		snap := pt.command.snapshot()
		if !snap.Running {
			return snap
		}
		if time.Now().After(deadline) {
			t.Fatalf("command did not finish in time: %+v", snap)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitExecAuditRows(t *testing.T, eng *engine.Engine, wantResult string, minCount int) []store.OperationRecord {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		rows, err := eng.Store.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		if wantResult == "" {
			if len(rows) >= minCount {
				return rows
			}
		} else {
			matching := 0
			for _, row := range rows {
				if row.Result == wantResult {
					matching++
				}
			}
			if matching >= minCount {
				return rows
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for exec audit result=%q count>=%d, rows=%+v", wantResult, minCount, rows)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestResolveQuickCommandCandidates(t *testing.T) {
	actions := config.NormalizeToolActions([]config.ToolActionConfig{
		{Name: "Build", Aliases: []string{"b", "compile"}, Command: "go build ./..."},
		{Name: "Lint", Aliases: []string{"l"}, Command: "go vet ./..."},
	})

	all := resolveQuickCommandCandidates("", actions)
	if len(all) != 2 || !all[0].IsAction || all[0].ActionName != "Build" || all[1].ActionName != "Lint" {
		t.Fatalf("empty query candidates = %+v", all)
	}
	byName := resolveQuickCommandCandidates("build", actions)
	if len(byName) != 1 || !byName[0].IsAction || byName[0].Command != "go build ./..." {
		t.Fatalf("exact name candidates = %+v", byName)
	}
	byAlias := resolveQuickCommandCandidates(" B ", actions)
	if len(byAlias) != 1 || byAlias[0].ActionName != "Build" {
		t.Fatalf("exact alias candidates = %+v", byAlias)
	}
	raw := resolveQuickCommandCandidates("echo hi", actions)
	if len(raw) != 1 || raw[0].IsAction || raw[0].Command != "echo hi" || raw[0].Label != "echo hi" {
		t.Fatalf("raw command candidates = %+v", raw)
	}
	partial := resolveQuickCommandCandidates("lin", actions)
	if len(partial) != 2 || partial[0].IsAction || partial[0].Command != "lin" || !partial[1].IsAction || partial[1].ActionName != "Lint" {
		t.Fatalf("partial candidates = %+v", partial)
	}
}

func TestQuickJumpCommandModeDisabledAndUnsupportedReasons(t *testing.T) {
	app, eng, _, cleanup := newCommandPanelTestApp(t, nil)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("$ echo hi")
	tt.Frame()
	if !app.quickOpen {
		t.Fatal("expected Quick Jump to stay open in $ mode")
	}
	if !tt.HasText(app.t("quick.pill_command")) {
		t.Fatal("expected $ Command pill")
	}
	if !tt.HasText(app.t("command.disabled_reason")) {
		t.Fatalf("expected disabled reason, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !app.quickOpen || app.activePreviewTab() != nil {
		t.Fatal("disabled command must not open an output tab")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// A Daemon/Connect-style host without CommandExecutor reports unsupported.
	eng.Registry.Register(noExecMainwinProvider{id: "daemon-test", kind: "daemon"})
	cfg := app.eng.PolicyGuard.Config()
	cfg.SetHostRule(config.PolicyHostRule{HostID: "daemon-test", Permission: config.PolicyHostPermExec})
	app.eng.UpdatePolicyConfig(cfg)
	if got := app.commandAvailabilityReason("daemon-test", "/srv"); got != app.t("command.unsupported_reason") {
		t.Fatalf("daemon reason = %q, want %q", got, app.t("command.unsupported_reason"))
	}
	if got := app.commandAvailabilityReason(provider.LocalHostID, ""); got != app.t("command.no_dir_reason") {
		t.Fatalf("empty dir reason = %q, want %q", got, app.t("command.no_dir_reason"))
	}
}

type noExecMainwinProvider struct {
	provider.FileProvider
	id   provider.HostID
	kind string
}

func (p noExecMainwinProvider) HostID() provider.HostID { return p.id }
func (p noExecMainwinProvider) HomeDir() string         { return "/" }
func (p noExecMainwinProvider) DisplayName() string     { return string(p.id) }
func (p noExecMainwinProvider) Kind() string            { return p.kind }
func (p noExecMainwinProvider) Online() bool            { return true }
func (p noExecMainwinProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}

func TestQuickJumpCommandRunsOutputTabRiskGateAndAudit(t *testing.T) {
	app, eng, _, cleanup := newCommandPanelTestApp(t, enableLocalExecPolicy)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("$ " + testEchoCommand("hello"))
	tt.Frame()
	if !tt.HasText("$ " + testEchoCommand("hello")) {
		t.Fatalf("expected raw command candidate to render, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	// First use requires the risk explanation and must not execute yet.
	if app.quickOpen {
		t.Fatal("submitting a command should close Quick Jump")
	}
	if !app.hasConfirmRequests() {
		t.Fatal("first command use should show the risk confirmation")
	}
	if app.commandRiskAcked {
		t.Fatal("risk ack must wait for confirmation")
	}
	if app.activePreviewTab() != nil {
		t.Fatal("command must not start before risk confirmation")
	}
	if !tt.HasText(app.t("command.risk_title")) || !tt.HasText(app.t("command.risk_message")) {
		t.Fatalf("risk confirmation copy missing, texts=%v", tt.Texts())
	}
	req := app.currentConfirm()
	app.resolveConfirm(req, true)
	tt.Frame()
	if !app.commandRiskAcked {
		t.Fatal("confirming risk should ack command panel for this session")
	}

	pt := app.activePreviewTab()
	if pt == nil || pt.command == nil {
		t.Fatalf("expected active command output tab, got %+v", pt)
	}
	snap := waitCommandSnapshot(t, pt)
	if snap.Outcome != execx.OutcomeSuccess || snap.ExitCode != 0 || !strings.Contains(snap.OutputText(), "hello") {
		t.Fatalf("command snapshot = %+v output=%q", snap, snap.OutputText())
	}
	if snap.AuditID == 0 {
		t.Fatal("command output tab should retain audit id")
	}
	tt.Frame()
	if !tt.HasText(testEchoCommand("hello")) || !tt.HasText("hello") {
		t.Fatalf("expected command and output rendered, texts=%v", tt.Texts())
	}
	if !tt.HasText(app.tf("command.exit_code", 0)) {
		t.Fatalf("expected exit code badge, texts=%v", tt.Texts())
	}
	if !tt.HasText(app.t("command.copy_output")) || !tt.HasText(app.t("command.save_action")) {
		t.Fatal("expected copy and save action controls on output tab")
	}
	if app.curTab().PreviewRoot.totalTabCount() == 0 || !app.curTab().ShowPreview {
		t.Fatal("output tab should open the preview pane")
	}
	rows := waitExecAuditRows(t, eng, execx.OutcomeSuccess, 1)
	if rows[0].HostID != "local" || rows[0].Path != app.curTab().Dir || rows[0].Action != execx.ActionExec ||
		rows[0].ParamsSummary != testEchoCommand("hello") || rows[0].ClientName != "command-panel" {
		t.Fatalf("audit row = %+v", rows[0])
	}

	// Copy output updates the status note via the visible button.
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click(app.t("command.copy_output")); err != nil {
		t.Fatalf("click copy output: %v", err)
	}
	tt.Frame()
	if app.statusNote != app.t("command.copied_output") {
		t.Fatalf("statusNote = %q, want %q", app.statusNote, app.t("command.copied_output"))
	}
}

func TestQuickJumpCommandRiskCancelDoesNotRun(t *testing.T) {
	app, eng, dir, cleanup := newCommandPanelTestApp(t, enableLocalExecPolicy)
	defer cleanup()

	marker := filepath.Join(dir, "risk-cancel-marker")
	app.startCommandExecution(provider.LocalHostID, dir, testMarkerCommand(marker), "")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !app.hasConfirmRequests() {
		t.Fatal("expected first-use risk confirmation")
	}
	app.resolveConfirm(app.currentConfirm(), false)
	tt.Frame()
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("canceling risk confirmation must not execute command: %v", err)
	}
	if app.activePreviewTab() != nil {
		t.Fatal("canceling risk confirmation must not open an output tab")
	}
	rows, err := eng.Store.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("canceling first-use risk should not execute or audit: %+v", rows)
	}
}

func testMarkerCommand(path string) string {
	if runtime.GOOS == "windows" {
		return "Set-Content -Path \"" + path + "\" -Value x"
	}
	return "touch \"" + path + "\""
}

func TestCommandOutputStreamingCancelAndAudit(t *testing.T) {
	app, eng, dir, cleanup := newCommandPanelTestApp(t, enableLocalExecPolicy)
	defer cleanup()
	app.commandRiskAcked = true

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.startCommandExecution(provider.LocalHostID, dir, testStreamingCommand(), "")
	pt := app.activePreviewTab()
	if pt == nil || pt.command == nil {
		t.Fatal("expected output tab immediately after dispatch")
	}

	// Streaming output should appear while the command is still running.
	deadline := time.Now().Add(8 * time.Second)
	for {
		snap := pt.command.snapshot()
		if strings.Contains(snap.OutputText(), "first") && snap.Running {
			break
		}
		if !snap.Running {
			t.Fatalf("command finished before streaming check: %+v output=%q", snap, snap.OutputText())
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for first streamed chunk: %+v", snap)
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if !tt.HasText("first") || !tt.HasText(app.t("command.running")) {
		t.Fatalf("expected live output and running badge, texts=%v", tt.Texts())
	}
	if !tt.HasText(app.t("command.cancel")) {
		t.Fatal("expected cancel button while running")
	}

	app.cancelActiveCommandTab()
	snap := waitCommandSnapshot(t, pt)
	if !snap.Canceled || snap.Outcome != execx.OutcomeCanceled {
		t.Fatalf("canceled snapshot = %+v", snap)
	}
	tt.Frame()
	if !tt.HasText(app.t("command.canceled")) {
		t.Fatalf("expected canceled badge, texts=%v", tt.Texts())
	}
	waitExecAuditRows(t, eng, execx.OutcomeCanceled, 1)
}

func TestCommandDangerousConfirmBeforeExecution(t *testing.T) {
	app, eng, dir, cleanup := newCommandPanelTestApp(t, func(cfg *config.Config) {
		enableLocalExecPolicy(cfg)
		cfg.Policy.Exec.DangerousMode = config.ExecDangerousConfirm
	})
	defer cleanup()
	app.commandRiskAcked = true

	victimDir := filepath.Join(dir, "victim")
	if err := os.MkdirAll(victimDir, 0o755); err != nil {
		t.Fatal(err)
	}
	victimFile := filepath.Join(victimDir, "keep.txt")
	if err := os.WriteFile(victimFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := testDangerousDeleteCommand(victimDir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.startCommandExecution(provider.LocalHostID, dir, cmd, "")
	tt.Frame()
	if !app.hasConfirmRequests() {
		t.Fatal("dangerous command in confirm mode must queue confirmation")
	}
	if app.activePreviewTab() != nil {
		t.Fatal("dangerous command must not open/run before confirmation")
	}
	if !tt.HasText(app.t("command.confirm_title")) {
		t.Fatalf("expected dangerous command confirmation, texts=%v", tt.Texts())
	}
	if _, err := os.Stat(victimFile); err != nil {
		t.Fatalf("unconfirmed dangerous command ran: %v", err)
	}

	// Canceling records a needs_confirmation audit and leaves the target intact.
	app.resolveConfirm(app.currentConfirm(), false)
	tt.Frame()
	waitExecAuditRows(t, eng, execx.OutcomeNeedsConfirmation, 1)
	if _, err := os.Stat(victimFile); err != nil {
		t.Fatalf("canceling confirmation must not execute command: %v", err)
	}
	if app.activePreviewTab() != nil {
		t.Fatal("canceling dangerous command should not open an output tab")
	}

	// Confirming executes and records an L2 success audit.
	app.startCommandExecution(provider.LocalHostID, dir, cmd, "")
	tt.Frame()
	if !app.hasConfirmRequests() {
		t.Fatal("second attempt should also require confirmation")
	}
	app.resolveConfirm(app.currentConfirm(), true)
	tt.Frame()
	pt := app.activePreviewTab()
	snap := waitCommandSnapshot(t, pt)
	if snap.Outcome != execx.OutcomeSuccess || snap.ExitCode != 0 {
		t.Fatalf("confirmed dangerous snapshot = %+v", snap)
	}
	if _, err := os.Stat(victimDir); !os.IsNotExist(err) {
		t.Fatalf("confirmed dangerous command should remove target: %v", err)
	}
	rows := waitExecAuditRows(t, eng, execx.OutcomeSuccess, 1)
	if rows[0].RiskLevel != "L2" {
		t.Fatalf("confirmed audit risk = %q, want L2 (row %+v)", rows[0].RiskLevel, rows[0])
	}
}

func TestCommandSaveToolActionAndRerunFromQuickJump(t *testing.T) {
	app, eng, dir, cleanup := newCommandPanelTestApp(t, enableLocalExecPolicy)
	defer cleanup()
	app.commandRiskAcked = true

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	pt := app.executeCommandInTab(provider.LocalHostID, dir, testEchoCommand("first-run"), "", false)
	snap := waitCommandSnapshot(t, pt)
	if snap.Outcome != execx.OutcomeSuccess || !strings.Contains(snap.OutputText(), "first-run") {
		t.Fatalf("initial command snapshot = %+v", snap)
	}
	tt.Frame()

	app.openCommandSaveModal(pt)
	tt.Frame()
	if !app.commandSaveOpen || !tt.HasText(app.t("command.save_title")) || !tt.HasText(app.t("command.save_risk_note")) {
		t.Fatalf("save action modal missing copy, texts=%v", tt.Texts())
	}
	// Validation: blank name stays open with an error.
	app.commandSaveName = ""
	app.submitCommandSave()
	tt.Frame()
	if !app.commandSaveOpen || app.commandSaveErr != app.t("command.save_err_name") {
		t.Fatalf("blank name save: open=%v err=%q", app.commandSaveOpen, app.commandSaveErr)
	}
	app.commandSaveName = "Greet"
	app.commandSaveAliases = "hi, g"
	app.commandSaveCommand = testEchoCommand("saved-action")
	app.submitCommandSave()
	tt.Frame()
	if app.commandSaveOpen || app.commandSaveErr != "" {
		t.Fatalf("save action failed: open=%v err=%q", app.commandSaveOpen, app.commandSaveErr)
	}
	actions := eng.ToolActions()
	if len(actions) != 1 || actions[0].Name != "Greet" || actions[0].Command != testEchoCommand("saved-action") ||
		strings.Join(actions[0].Aliases, ",") != "hi,g" {
		t.Fatalf("saved tool actions = %+v", actions)
	}

	// Re-open Quick Jump, invoke by alias, and verify the saved command runs.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("$ hi")
	tt.Frame()
	if !tt.HasText("Greet") || !tt.HasText("$ "+testEchoCommand("saved-action")) {
		t.Fatalf("expected saved action candidate, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	pt2 := app.activePreviewTab()
	if pt2 == nil || pt2.command == nil || pt2 == pt {
		t.Fatalf("expected a new command output tab, got %+v", pt2)
	}
	snap2 := waitCommandSnapshot(t, pt2)
	if snap2.ActionName != "Greet" || snap2.Outcome != execx.OutcomeSuccess || !strings.Contains(snap2.OutputText(), "saved-action") {
		t.Fatalf("saved action snapshot = %+v output=%q", snap2, snap2.OutputText())
	}
	rows := waitExecAuditRows(t, eng, execx.OutcomeSuccess, 2)
	if rows[0].ParamsSummary != testEchoCommand("saved-action") {
		t.Fatalf("latest audit row = %+v", rows[0])
	}
}

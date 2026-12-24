package mainwin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/execx"
	"github.com/11ucas/sonar/internal/policy"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
)

const maxCommandOutputBytes = 512 * 1024

// commandOutputChunk is one streamed stdout/stderr segment, coalesced by stream.
type commandOutputChunk struct {
	Stream provider.ExecStream
	Text   string
}

// commandTabSnapshot is a concurrency-safe copy of command output state for UI rendering.
type commandTabSnapshot struct {
	HostID     provider.HostID
	Dir        string
	Command    string
	ActionName string
	Running    bool
	Canceling  bool
	Chunks     []commandOutputChunk
	Truncated  bool
	ExitCode   int
	Duration   time.Duration
	Outcome    string
	Reason     string
	Error      string
	Canceled   bool
	TimedOut   bool
	AuditID    int64
}

func (s commandTabSnapshot) OutputText() string {
	var b strings.Builder
	for _, chunk := range s.Chunks {
		b.WriteString(chunk.Text)
	}
	return b.String()
}

// commandTabState is the per-tab state for a running or completed command.
type commandTabState struct {
	mu sync.Mutex

	hostID     provider.HostID
	dir        string
	command    string
	actionName string

	running    bool
	canceling  bool
	cancel     context.CancelFunc
	chunks     []commandOutputChunk
	outputSize int
	truncated  bool

	exitCode int
	duration time.Duration
	outcome  string
	reason   string
	errText  string
	canceled bool
	timedOut bool
	auditID  int64
}

func newCommandTabState(hostID provider.HostID, dir, command, actionName string) *commandTabState {
	return &commandTabState{
		hostID:     hostID,
		dir:        dir,
		command:    command,
		actionName: actionName,
		running:    true,
		exitCode:   -1,
	}
}

func (s *commandTabState) setCancel(cancel context.CancelFunc) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
}

func (s *commandTabState) appendOutput(stream provider.ExecStream, data []byte) bool {
	if s == nil || len(data) == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return false
	}
	if s.outputSize >= maxCommandOutputBytes {
		if !s.truncated {
			s.truncated = true
			return true
		}
		return false
	}
	remaining := maxCommandOutputBytes - s.outputSize
	if len(data) > remaining {
		data = data[:remaining]
		s.truncated = true
	}
	text := string(data)
	if n := len(s.chunks); n > 0 && s.chunks[n-1].Stream == stream {
		s.chunks[n-1].Text += text
	} else {
		s.chunks = append(s.chunks, commandOutputChunk{Stream: stream, Text: text})
	}
	s.outputSize += len(data)
	return true
}

func (s *commandTabState) finish(res execx.Result, err error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.chunks) == 0 && s.outputSize == 0 {
		if res.Stdout != "" {
			s.chunks = append(s.chunks, commandOutputChunk{Stream: provider.ExecStdout, Text: res.Stdout})
		}
		if res.Stderr != "" {
			s.chunks = append(s.chunks, commandOutputChunk{Stream: provider.ExecStderr, Text: res.Stderr})
		}
	}
	s.running = false
	s.canceling = false
	s.cancel = nil
	s.exitCode = res.ExitCode
	s.duration = res.Duration
	if s.duration <= 0 && res.DurationMs > 0 {
		s.duration = time.Duration(res.DurationMs) * time.Millisecond
	}
	s.outcome = res.Outcome
	s.reason = res.Reason
	s.canceled = res.Canceled
	s.timedOut = res.TimedOut
	s.auditID = res.AuditID
	if err != nil {
		s.errText = err.Error()
	}
	if s.outcome == "" {
		if err != nil {
			s.outcome = execx.OutcomeError
		} else {
			s.outcome = execx.OutcomeSuccess
		}
	}
}

func (s *commandTabState) cancelRun() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	if !s.running || s.canceling || s.cancel == nil {
		s.mu.Unlock()
		return false
	}
	s.canceling = true
	cancel := s.cancel
	s.mu.Unlock()
	cancel()
	return true
}

func (s *commandTabState) snapshot() commandTabSnapshot {
	if s == nil {
		return commandTabSnapshot{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := commandTabSnapshot{
		HostID:     s.hostID,
		Dir:        s.dir,
		Command:    s.command,
		ActionName: s.actionName,
		Running:    s.running,
		Canceling:  s.canceling,
		Truncated:  s.truncated,
		ExitCode:   s.exitCode,
		Duration:   s.duration,
		Outcome:    s.outcome,
		Reason:     s.reason,
		Error:      s.errText,
		Canceled:   s.canceled,
		TimedOut:   s.timedOut,
		AuditID:    s.auditID,
	}
	if len(s.chunks) > 0 {
		snap.Chunks = make([]commandOutputChunk, len(s.chunks))
		copy(snap.Chunks, s.chunks)
	}
	return snap
}

// quickCommandCandidate is one selectable row in Quick Jump's "$" mode.
type quickCommandCandidate struct {
	Label      string
	Command    string
	ActionName string
	Aliases    []string
	IsAction   bool
}

func actionCandidate(action config.ToolActionConfig) quickCommandCandidate {
	return quickCommandCandidate{
		Label:      action.Name,
		Command:    action.Command,
		ActionName: action.Name,
		Aliases:    append([]string(nil), action.Aliases...),
		IsAction:   true,
	}
}

func actionMatchesQuery(action config.ToolActionConfig, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	if strings.Contains(strings.ToLower(action.Name), lowerQuery) ||
		strings.Contains(strings.ToLower(action.Command), lowerQuery) {
		return true
	}
	for _, alias := range action.Aliases {
		if strings.Contains(strings.ToLower(alias), lowerQuery) {
			return true
		}
	}
	return false
}

// resolveQuickCommandCandidates builds the command-mode list for query (the
// text after "$"). An exact name/alias match wins so "$ build" runs the saved
// action; otherwise the raw shell command is offered first and matching saved
// actions follow as alternatives. An empty query lists saved actions.
func resolveQuickCommandCandidates(query string, actions []config.ToolActionConfig) []quickCommandCandidate {
	query = strings.TrimSpace(query)
	if query == "" {
		out := make([]quickCommandCandidate, 0, len(actions))
		for _, action := range actions {
			out = append(out, actionCandidate(action))
		}
		return out
	}
	if action, ok := config.FindToolAction(actions, query); ok {
		return []quickCommandCandidate{actionCandidate(action)}
	}
	out := make([]quickCommandCandidate, 0, 1+len(actions))
	out = append(out, quickCommandCandidate{Label: query, Command: query})
	lower := strings.ToLower(query)
	for _, action := range actions {
		if actionMatchesQuery(action, lower) {
			out = append(out, actionCandidate(action))
		}
	}
	return out
}

func (a *App) quickCommandCandidates() []quickCommandCandidate {
	if a == nil {
		return nil
	}
	pq := search.ParseQuery(a.quickQuery)
	if pq.Mode != search.ModeCommand {
		return nil
	}
	var actions []config.ToolActionConfig
	if a.eng != nil {
		actions = a.eng.ToolActions()
	}
	return resolveQuickCommandCandidates(pq.Terms, actions)
}

func (a *App) quickCommandSelectedCandidate() (quickCommandCandidate, bool) {
	candidates := a.quickCommandCandidates()
	if len(candidates) == 0 {
		return quickCommandCandidate{}, false
	}
	a.quickCommandSel = clampInt(a.quickCommandSel, 0, len(candidates)-1)
	return candidates[a.quickCommandSel], true
}

func (a *App) moveQuickCommandSelection(delta int) {
	if delta == 0 {
		return
	}
	candidates := a.quickCommandCandidates()
	if len(candidates) == 0 {
		a.quickCommandSel = 0
		return
	}
	a.quickInputEditing = false
	a.quickCommandSel = clampInt(a.quickCommandSel+delta, 0, len(candidates)-1)
}

func (a *App) quickCommandTarget() (provider.HostID, string, bool) {
	t := a.curTab()
	if t == nil || t.CategoryID != "" || t.TrashView || t.readOnlyVirtualView() || t.Dir == "" {
		return "", "", false
	}
	host := t.HostID
	if host == "" {
		host = provider.LocalHostID
	}
	return host, t.Dir, true
}

func (a *App) commandDeviceLabel(hostID provider.HostID) string {
	if a != nil && a.eng != nil {
		if info, ok := a.hostInfoByID(hostID); ok {
			if name := strings.TrimSpace(a.hostDisplayName(info)); name != "" {
				return name
			}
		}
	}
	return string(hostID)
}

// commandAvailabilityReason returns an empty string when hostID can run
// commands inside dir, or a localized explanation otherwise.
func (a *App) commandAvailabilityReason(hostID provider.HostID, dir string) string {
	if a == nil {
		return "command execution is unavailable"
	}
	if strings.TrimSpace(dir) == "" {
		return a.t("command.no_dir_reason")
	}
	if a.eng == nil || a.eng.Exec == nil {
		return a.t("command.disabled_reason")
	}
	if a.eng.Registry != nil {
		p, ok := a.eng.Registry.Get(hostID)
		if !ok || p == nil {
			return a.t("command.not_found_reason")
		}
		if _, err := provider.ExecutorFor(p); err != nil {
			if errors.Is(err, provider.ErrUnsupported) {
				return a.t("command.unsupported_reason")
			}
			return err.Error()
		}
	}
	err := a.eng.Exec.Availability(string(hostID))
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, policy.ErrExecDisabled):
		return a.t("command.disabled_reason")
	case errors.Is(err, policy.ErrHostNotAllowed):
		return a.t("command.host_not_allowed_reason")
	case errors.Is(err, provider.ErrUnsupported):
		return a.t("command.unsupported_reason")
	case errors.Is(err, execx.ErrHostNotFound):
		return a.t("command.not_found_reason")
	default:
		return err.Error()
	}
}

func (a *App) quickCommandScope() (provider.HostID, string, bool, string) {
	host, dir, ok := a.quickCommandTarget()
	if !ok {
		return "", "", false, a.t("command.no_dir_reason")
	}
	reason := a.commandAvailabilityReason(host, dir)
	return host, dir, reason == "", reason
}

func (a *App) quickCommandSubmit() {
	if a == nil || !a.quickOpen || search.ParseQuery(a.quickQuery).Mode != search.ModeCommand {
		return
	}
	host, dir, ok, _ := a.quickCommandScope()
	if !ok {
		return
	}
	candidate, ok := a.quickCommandSelectedCandidate()
	if !ok || strings.TrimSpace(candidate.Command) == "" {
		return
	}
	a.runQuickCommandCandidate(host, dir, candidate)
}

func (a *App) runQuickCommandCandidate(host provider.HostID, dir string, candidate quickCommandCandidate) {
	command := strings.TrimSpace(candidate.Command)
	if command == "" {
		return
	}
	a.closeQuickJump()
	a.startCommandExecution(host, dir, command, candidate.ActionName)
}

func (a *App) startCommandExecution(hostID provider.HostID, dir, command, actionName string) {
	command = strings.TrimSpace(command)
	if command == "" {
		return
	}
	if reason := a.commandAvailabilityReason(hostID, dir); reason != "" {
		a.showCommandUnavailable(reason)
		return
	}
	if !a.commandRiskAcked {
		a.confirmThen(&confirmRequest{
			title:   a.t("command.risk_title"),
			message: a.t("command.risk_message"),
			fields: []confirmField{
				{Label: a.t("command.field_device"), Value: a.commandDeviceLabel(hostID)},
				{Label: a.t("command.field_directory"), Value: dir},
				{Label: a.t("command.field_command"), Value: command},
			},
			action: a.t("command.risk_action"),
			cancel: a.t("dialog.cancel"),
		}, func(confirmed bool) {
			if !confirmed {
				return
			}
			a.commandRiskAcked = true
			a.dispatchCommandWithPolicy(hostID, dir, command, actionName)
		})
		return
	}
	a.dispatchCommandWithPolicy(hostID, dir, command, actionName)
}

func (a *App) showCommandUnavailable(reason string) {
	a.statusNote = reason
	a.showNotice(a.t("command.unavailable_title"), reason)
}

func (a *App) dispatchCommandWithPolicy(hostID provider.HostID, dir, command, actionName string) {
	if a.eng == nil || a.eng.Exec == nil {
		a.showCommandUnavailable(a.t("command.disabled_reason"))
		return
	}
	verdict, err := a.eng.Exec.Check(string(hostID), command)
	if err == nil && verdict.NeedsConfirmation {
		reason := strings.TrimSpace(verdict.Reason)
		if reason == "" {
			reason = verdict.Category
		}
		a.confirmThen(&confirmRequest{
			title:   a.t("command.confirm_title"),
			message: a.tf("command.confirm_message", reason),
			fields: []confirmField{
				{Label: a.t("command.field_device"), Value: a.commandDeviceLabel(hostID)},
				{Label: a.t("command.field_directory"), Value: dir},
				{Label: a.t("command.field_command"), Value: command},
			},
			action:      a.t("command.confirm_action"),
			cancel:      a.t("dialog.cancel"),
			destructive: true,
		}, func(confirmed bool) {
			if confirmed {
				a.executeCommandInTab(hostID, dir, command, actionName, true)
				return
			}
			a.auditUnconfirmedCommand(hostID, dir, command)
		})
		return
	}
	// Allowed commands and hard denials both go through execx so policy blocks
	// and starts land in the operation audit log through one path.
	a.executeCommandInTab(hostID, dir, command, actionName, false)
}

func (a *App) auditUnconfirmedCommand(hostID provider.HostID, dir, command string) {
	if a.eng == nil || a.eng.Exec == nil {
		return
	}
	svc := a.eng.Exec
	go func() {
		_, _ = svc.Exec(context.Background(), execx.Request{
			HostID:     string(hostID),
			Dir:        dir,
			Command:    command,
			Confirmed:  false,
			ClientName: "command-panel",
		})
	}()
}

func (a *App) executeCommandInTab(hostID provider.HostID, dir, command, actionName string, confirmed bool) *PreviewTab {
	if a.eng == nil || a.eng.Exec == nil {
		return nil
	}
	t := a.curTab()
	if t == nil {
		return nil
	}
	if a.isGalleryActive(t) {
		a.SetViewMode(ViewList)
	}
	a.markWindowInteracted()
	a.ensureTabPreviewTree(t)
	pane := a.activePreviewPaneFor(t)
	if pane == nil {
		return nil
	}

	pt := a.newPreviewTab(true)
	pt.HostID = hostID
	pt.Path = fmt.Sprintf("command://%d", pt.ID)
	pt.DisplayTitle = "$ " + command
	tip := "$ " + command
	if actionName != "" {
		tip = actionName + " · " + tip
	}
	tip += "\n" + a.commandDeviceLabel(hostID) + " · " + dir
	pt.DisplayTooltip = tip
	state := newCommandTabState(hostID, dir, command, actionName)
	pt.command = state

	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	pane.Tabs = append(pane.Tabs, pt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	t.ActivePreviewPaneID = pane.ID
	a.syncTabAdaptivePreviewWidth(t, 0)

	ctx, cancel := context.WithCancel(context.Background())
	state.setCancel(cancel)
	svc := a.eng.Exec
	go func() {
		res, err := svc.Exec(ctx, execx.Request{
			HostID:     string(hostID),
			Dir:        dir,
			Command:    command,
			Confirmed:  confirmed,
			ClientName: "command-panel",
			OnOutput: func(stream provider.ExecStream, data []byte) {
				if state.appendOutput(stream, data) {
					a.invalidateCommandTab()
				}
			},
		})
		state.finish(res, err)
		a.invalidateCommandTab()
	}()
	return pt
}

func (a *App) invalidateCommandTab() {
	if a == nil {
		return
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) cancelCommandTab(pt *PreviewTab) {
	if pt == nil || pt.command == nil {
		return
	}
	if pt.command.cancelRun() {
		a.invalidateCommandTab()
	}
}

func (a *App) cancelActiveCommandTab() {
	pt := a.activePreviewTab()
	if pt == nil || pt.command == nil {
		return
	}
	a.cancelCommandTab(pt)
}

func (a *App) openCommandSaveModal(pt *PreviewTab) {
	if pt == nil || pt.command == nil {
		return
	}
	snap := pt.command.snapshot()
	a.commandSaveOpen = true
	a.commandSaveName = ""
	a.commandSaveAliases = ""
	a.commandSaveCommand = snap.Command
	a.commandSaveHost = snap.HostID
	a.commandSaveDir = snap.Dir
	a.commandSaveErr = ""
}

func splitCommandAliases(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (a *App) submitCommandSave() {
	name := strings.TrimSpace(a.commandSaveName)
	command := strings.TrimSpace(a.commandSaveCommand)
	if name == "" {
		a.commandSaveErr = a.t("command.save_err_name")
		return
	}
	if command == "" {
		a.commandSaveErr = a.t("command.save_err_command")
		return
	}
	action := config.ToolActionConfig{
		Name:    name,
		Aliases: splitCommandAliases(a.commandSaveAliases),
		Command: command,
	}
	if a.eng != nil {
		a.eng.UpsertToolAction(action)
	}
	a.commandSaveOpen = false
	a.commandSaveErr = ""
	a.statusNote = a.tf("command.save_saved", name)
	a.saveConfigAsync()
}

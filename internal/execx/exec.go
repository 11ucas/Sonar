// Package execx exposes policy-guarded command execution on local and SSH
// hosts. It wraps the provider CommandExecutor capability with the shared
// policy guard (host permission, allowlist/denylist, dangerous-command
// handling) and writes every attempt to the operation audit log.
package execx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/policy"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// ErrHostNotFound reports that the requested host is not registered.
var ErrHostNotFound = errors.New("execx: host not found")

// ActionExec is stored in operation_logs.action for command executions.
const ActionExec = "exec"

// Audited outcome values stored in operation_logs.result.
const (
	OutcomeSuccess           = "success"
	OutcomeExitError         = "exit_error"
	OutcomeError             = "error"
	OutcomeTimeout           = "timeout"
	OutcomeCanceled          = "canceled"
	OutcomeBlocked           = "blocked"
	OutcomeNeedsConfirmation = "needs_confirmation"
	OutcomeUnsupported       = "unsupported"
)

const (
	auditCommandLimit = 4096
	auditOutputLimit  = 512
	auditTimeout      = 3 * time.Second
)

// Resolver returns a host provider by ID. provider.Registry satisfies it.
type Resolver interface {
	Get(id provider.HostID) (provider.FileProvider, bool)
}

// Request describes one command execution request.
type Request struct {
	HostID    string
	Dir       string
	Command   string
	Timeout   time.Duration
	Confirmed bool
	// ClientName optionally identifies the caller for the audit log.
	ClientName string
	// OnOutput receives streamed stdout/stderr chunks from the provider.
	OnOutput func(stream provider.ExecStream, data []byte)
}

// Result is the outcome of Exec, including streamed output collected in full
// and the audit row ID when the store is configured.
type Result struct {
	HostID     string        `json:"hostId"`
	Dir        string        `json:"dir"`
	Command    string        `json:"command"`
	ExitCode   int           `json:"exitCode"`
	Stdout     string        `json:"stdout"`
	Stderr     string        `json:"stderr"`
	Duration   time.Duration `json:"-"`
	DurationMs int64         `json:"durationMs"`
	TimedOut   bool          `json:"timedOut,omitempty"`
	Canceled   bool          `json:"canceled,omitempty"`
	Outcome    string        `json:"outcome"`
	Category   string        `json:"category,omitempty"`
	Reason     string        `json:"reason,omitempty"`
	AuditID    int64         `json:"auditId,omitempty"`
}

// Service is the high-level command execution facade for UI and automation.
type Service struct {
	guard    *policy.Guard
	store    *store.Store
	resolver Resolver
}

// NewService builds a guarded execution service.
func NewService(guard *policy.Guard, st *store.Store, resolver Resolver) *Service {
	return &Service{guard: guard, store: st, resolver: resolver}
}

// Availability reports whether hostID can execute commands at all, without
// evaluating a specific command: the shared policy and exec switch must be on,
// the host must hold the exec permission, and its provider must implement
// CommandExecutor. Unsupported hosts return provider.ErrUnsupported.
func (s *Service) Availability(hostID string) error {
	hostID = strings.TrimSpace(hostID)
	if s == nil || s.guard == nil {
		return policy.ErrExecDisabled
	}
	if err := s.guard.CheckExecHost(hostID); err != nil {
		return err
	}
	if _, _, err := s.resolveExecutor(hostID); err != nil {
		return err
	}
	return nil
}

// Check evaluates whether command may run on hostID without executing it.
// Hard denials (disabled exec, missing host permission, allowlist/blocked
// dangerous command) return an error. A dangerous command in confirm mode
// returns a nil error with verdict.NeedsConfirmation set. Unsupported hosts
// (Daemon/Connect, S3) return provider.ErrUnsupported.
func (s *Service) Check(hostID, command string) (policy.CommandVerdict, error) {
	hostID = strings.TrimSpace(hostID)
	if s == nil || s.guard == nil {
		return policy.CommandVerdict{Category: "exec_disabled", Reason: policy.ErrExecDisabled.Error()}, policy.ErrExecDisabled
	}
	verdict, err := s.guard.EvaluateCommand(hostID, command)
	if err != nil {
		return verdict, err
	}
	if _, _, err := s.resolveExecutor(hostID); err != nil {
		return verdict, err
	}
	return verdict, nil
}

// Exec runs command on hostID after policy authorization and writes an audit
// record for every attempt. Dangerous commands in confirm mode require
// Request.Confirmed=true; without it ErrCommandNeedsConfirm is returned.
func (s *Service) Exec(ctx context.Context, req Request) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	start := time.Now()
	result := Result{
		HostID:   strings.TrimSpace(req.HostID),
		Dir:      strings.TrimSpace(req.Dir),
		Command:  req.Command,
		ExitCode: -1,
	}
	if s == nil || s.guard == nil {
		result.Outcome = OutcomeBlocked
		result.Reason = policy.ErrExecDisabled.Error()
		return s.auditFailure(req, result, start, "L1", policy.ErrExecDisabled)
	}

	verdict, err := s.guard.EvaluateCommand(result.HostID, req.Command)
	result.Category = verdict.Category
	if err != nil {
		result.Outcome = OutcomeBlocked
		result.Reason = verdict.Reason
		if result.Reason == "" {
			result.Reason = err.Error()
		}
		cause := err
		if verdict.Reason != "" {
			cause = fmt.Errorf("%w: %s", err, verdict.Reason)
		}
		return s.auditFailure(req, result, start, "L1", cause)
	}
	if verdict.NeedsConfirmation && !req.Confirmed {
		result.Outcome = OutcomeNeedsConfirmation
		result.Reason = verdict.Reason
		if result.Reason == "" {
			result.Reason = policy.ErrCommandNeedsConfirm.Error()
		}
		cause := error(policy.ErrCommandNeedsConfirm)
		if verdict.Reason != "" {
			cause = fmt.Errorf("%w: %s", policy.ErrCommandNeedsConfirm, verdict.Reason)
		}
		return s.auditFailure(req, result, start, "L2", cause)
	}

	executor, _, err := s.resolveExecutor(result.HostID)
	if err != nil {
		if errors.Is(err, provider.ErrUnsupported) {
			result.Outcome = OutcomeUnsupported
		} else {
			result.Outcome = OutcomeError
		}
		result.Reason = err.Error()
		return s.auditFailure(req, result, start, "L1", err)
	}
	if strings.ContainsRune(req.Dir, 0) {
		result.Outcome = OutcomeError
		result.Reason = "execx: invalid working directory"
		return s.auditFailure(req, result, start, "L1", errors.New(result.Reason))
	}

	risk := "L1"
	if verdict.NeedsConfirmation {
		risk = "L2"
	}
	execResult, execErr := executor.Exec(ctx, req.Dir, req.Command, provider.ExecOptions{
		Timeout:  req.Timeout,
		OnOutput: req.OnOutput,
	})
	result.ExitCode = execResult.ExitCode
	result.Stdout = execResult.Stdout
	result.Stderr = execResult.Stderr
	result.Duration = execResult.Duration
	if result.Duration <= 0 {
		result.Duration = time.Since(start)
	}
	result.DurationMs = result.Duration.Milliseconds()
	result.TimedOut = execResult.TimedOut
	result.Canceled = execResult.Canceled
	switch {
	case result.TimedOut || errors.Is(execErr, context.DeadlineExceeded):
		result.TimedOut = true
		result.Outcome = OutcomeTimeout
		result.Reason = context.DeadlineExceeded.Error()
	case result.Canceled || errors.Is(execErr, context.Canceled):
		result.Canceled = true
		result.Outcome = OutcomeCanceled
		result.Reason = context.Canceled.Error()
	case execErr != nil:
		result.Outcome = OutcomeError
		result.Reason = execErr.Error()
	case result.ExitCode != 0:
		result.Outcome = OutcomeExitError
		result.Reason = fmt.Sprintf("exit code %d", result.ExitCode)
	default:
		result.Outcome = OutcomeSuccess
		result.Reason = "ok"
	}

	if execErr == nil {
		id, auditErr := s.writeAudit(req, result, risk, result.Reason)
		result.AuditID = id
		if auditErr != nil {
			return result, fmt.Errorf("execx: audit: %w", auditErr)
		}
		return result, nil
	}
	return s.auditFailure(req, result, start, risk, execErr)
}

func (s *Service) resolveExecutor(hostID string) (provider.CommandExecutor, provider.FileProvider, error) {
	if s == nil || s.resolver == nil {
		return nil, nil, fmt.Errorf("%w: %q", ErrHostNotFound, hostID)
	}
	p, ok := s.resolver.Get(provider.HostID(hostID))
	if !ok || p == nil {
		return nil, nil, fmt.Errorf("%w: %q", ErrHostNotFound, hostID)
	}
	executor, err := provider.ExecutorFor(p)
	if err != nil {
		return nil, p, err
	}
	return executor, p, nil
}

// auditFailure stamps duration and writes the audit row, joining any audit
// error with the original cause while preserving errors.Is.
func (s *Service) auditFailure(req Request, result Result, start time.Time, risk string, cause error) (Result, error) {
	if result.Duration <= 0 {
		result.Duration = time.Since(start)
	}
	result.DurationMs = result.Duration.Milliseconds()
	id, auditErr := s.writeAudit(req, result, risk, result.Reason)
	result.AuditID = id
	if auditErr != nil {
		wrapped := fmt.Errorf("execx: audit: %w", auditErr)
		if cause != nil {
			return result, errors.Join(cause, wrapped)
		}
		return result, wrapped
	}
	return result, cause
}

type auditMetadata struct {
	ExitCode      int    `json:"exitCode"`
	TimedOut      bool   `json:"timedOut"`
	Canceled      bool   `json:"canceled"`
	DurationMs    int64  `json:"durationMs"`
	Confirmed     bool   `json:"confirmed,omitempty"`
	Category      string `json:"category,omitempty"`
	Reason        string `json:"reason,omitempty"`
	StdoutSummary string `json:"stdoutSummary,omitempty"`
	StderrSummary string `json:"stderrSummary,omitempty"`
}

func (s *Service) writeAudit(req Request, result Result, risk, reason string) (int64, error) {
	if s == nil || s.store == nil {
		return 0, nil
	}
	meta := auditMetadata{
		ExitCode:      result.ExitCode,
		TimedOut:      result.TimedOut,
		Canceled:      result.Canceled,
		DurationMs:    result.DurationMs,
		Confirmed:     req.Confirmed,
		Category:      result.Category,
		Reason:        result.Reason,
		StdoutSummary: summarizeOutput(result.Stdout, auditOutputLimit),
		StderrSummary: summarizeOutput(result.Stderr, auditOutputLimit),
	}
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		return 0, err
	}
	// Audits must still land when the caller's context timed out or was
	// canceled, so use an independent bounded context.
	auditCtx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	defer cancel()
	return s.store.InsertOperation(auditCtx, store.OperationRecord{
		Source:        store.OperationSourceExec,
		HostID:        result.HostID,
		Path:          result.Dir,
		Action:        ActionExec,
		ParamsSummary: truncateText(req.Command, auditCommandLimit),
		Result:        result.Outcome,
		Reason:        reason,
		RiskLevel:     risk,
		ClientName:    req.ClientName,
		DurationMs:    result.DurationMs,
		MetaJSON:      string(rawMeta),
	})
}

func summarizeOutput(text string, limit int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	return truncateText(text, limit)
}

func truncateText(text string, limit int) string {
	if limit <= 0 || len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

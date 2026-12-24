package provider

import (
	"context"
	"fmt"
	"time"
)

// ExecStream identifies which output stream produced an exec chunk.
type ExecStream uint8

const (
	ExecStdout ExecStream = iota + 1
	ExecStderr
)

// ExecOptions configures one provider command execution.
type ExecOptions struct {
	// Timeout bounds the total command runtime. Zero means no provider-level
	// timeout; callers may still cancel via ctx.
	Timeout time.Duration
	// OnOutput, when non-nil, receives stdout/stderr chunks as they arrive.
	// Implementations must serialize calls; data is only valid for the
	// duration of the callback.
	OnOutput func(stream ExecStream, data []byte)
}

// ExecResult reports the outcome of one provider command execution.
// ExitCode is the process exit status (0 on success, -1 when unknown or the
// process did not exit normally). A non-zero exit code is a completed command
// and is returned with a nil error; transport/start/cancellation failures are
// returned as errors.
type ExecResult struct {
	ExitCode int           `json:"exitCode"`
	Stdout   string        `json:"stdout"`
	Stderr   string        `json:"stderr"`
	Duration time.Duration `json:"-"`
	TimedOut bool          `json:"timedOut,omitempty"`
	Canceled bool          `json:"canceled,omitempty"`
}

// CommandExecutor is optionally implemented by providers that can run shell
// commands on their host. Local and SSH providers implement it; daemon,
// Connect and object-storage providers intentionally do not, so callers must
// treat a missing implementation as ErrUnsupported.
type CommandExecutor interface {
	Exec(ctx context.Context, dir, command string, opts ExecOptions) (ExecResult, error)
}

// ExecutorFor returns the command executor capability of p, or an error
// wrapping ErrUnsupported when the host does not support command execution.
func ExecutorFor(p FileProvider) (CommandExecutor, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: host does not support command execution", ErrUnsupported)
	}
	executor, ok := p.(CommandExecutor)
	if !ok {
		return nil, fmt.Errorf("%w: host %q (%s) does not support command execution", ErrUnsupported, p.HostID(), p.Kind())
	}
	return executor, nil
}

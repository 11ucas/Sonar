package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

var _ provider.CommandExecutor = (*Provider)(nil)

// shellForGOOS returns the shell binary and leading arguments used to run a
// command on goos. Unix uses /bin/sh -c. Windows uses PowerShell so commands
// follow the modern Windows shell instead of cmd.exe quirks.
func shellForGOOS(goos, command string) (string, []string) {
	if goos == "windows" {
		return "powershell", []string{"-NoProfile", "-NonInteractive", "-Command", command}
	}
	return "/bin/sh", []string{"-c", command}
}

// Exec runs command with the platform shell inside dir. Cancellation and
// timeouts terminate the whole process group. A non-zero exit code is a
// completed command (nil error).
func (p *Provider) Exec(ctx context.Context, dir, command string, opts provider.ExecOptions) (provider.ExecResult, error) {
	start := time.Now()
	result := provider.ExecResult{ExitCode: -1}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(command) == "" {
		return result, errors.New("exec: command is required")
	}
	if strings.ContainsRune(command, 0) {
		return result, errors.New("exec: command contains NUL")
	}
	if strings.ContainsRune(dir, 0) {
		return result, errors.New("exec: working directory contains NUL")
	}
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	if strings.TrimSpace(dir) == "" {
		dir = p.HomeDir()
	}
	if !filepath.IsAbs(dir) {
		return result, fmt.Errorf("exec: working directory %q must be absolute", dir)
	}
	if err := ctx.Err(); err != nil {
		result.Duration = time.Since(start)
		markContextFailure(&result, ctx, err)
		return result, err
	}

	shell, args := shellForGOOS(runtime.GOOS, command)
	cmd := exec.Command(shell, args...)
	cmd.Dir = filepath.Clean(dir)

	var stdoutBuf, stderrBuf bytes.Buffer
	var outputMu sync.Mutex
	cmd.Stdout = &execOutputWriter{buf: &stdoutBuf, mu: &outputMu, stream: provider.ExecStdout, onOutput: opts.OnOutput}
	cmd.Stderr = &execOutputWriter{buf: &stderrBuf, mu: &outputMu, stream: provider.ExecStderr, onOutput: opts.OnOutput}
	configureCommand(cmd)

	if err := cmd.Start(); err != nil {
		result.Duration = time.Since(start)
		return result, fmt.Errorf("exec: start command: %w", err)
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	var waitErr error
	contextHit := false
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		// Prefer a command that already finished right at the deadline.
		select {
		case waitErr = <-waitCh:
		default:
			contextHit = true
			killCommand(cmd)
			waitErr = <-waitCh
		}
	}

	result.Duration = time.Since(start)
	result.Stdout = stdoutBuf.String()
	result.Stderr = stderrBuf.String()
	if contextHit {
		err := ctx.Err()
		if err == nil {
			err = context.Canceled
		}
		markContextFailure(&result, ctx, err)
		return result, err
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
			return result, nil
		}
		return result, fmt.Errorf("exec: wait command: %w", waitErr)
	}
	result.ExitCode = 0
	return result, nil
}

func markContextFailure(result *provider.ExecResult, ctx context.Context, err error) {
	result.ExitCode = -1
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.TimedOut = true
		return
	}
	result.Canceled = true
}

type execOutputWriter struct {
	buf      *bytes.Buffer
	mu       *sync.Mutex
	stream   provider.ExecStream
	onOutput func(provider.ExecStream, []byte)
}

func (w *execOutputWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.buf.Write(p)
	if w.onOutput != nil {
		chunk := append([]byte(nil), p...)
		w.mu.Lock()
		w.onOutput(w.stream, chunk)
		w.mu.Unlock()
	}
	return len(p), nil
}

package sshprov

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/crypto/ssh"
)

var _ provider.CommandExecutor = (*Provider)(nil)

// sshExecSession is the minimal *ssh.Session surface used for command
// execution. It exists so tests can inject a deterministic in-memory session
// without a real sshd.
type sshExecSession interface {
	StdoutPipe() (io.Reader, error)
	StderrPipe() (io.Reader, error)
	Start(cmd string) error
	Wait() error
	Close() error
}

type sshSessionAdapter struct{ session *ssh.Session }

func (s sshSessionAdapter) StdoutPipe() (io.Reader, error) { return s.session.StdoutPipe() }
func (s sshSessionAdapter) StderrPipe() (io.Reader, error) { return s.session.StderrPipe() }
func (s sshSessionAdapter) Start(cmd string) error         { return s.session.Start(cmd) }
func (s sshSessionAdapter) Wait() error                    { return s.session.Wait() }
func (s sshSessionAdapter) Close() error                   { return s.session.Close() }

func (p *Provider) openExecSession(ctx context.Context) (sshExecSession, error) {
	if p.execSessionFactory != nil {
		return p.execSessionFactory(ctx)
	}
	if _, err := p.ensureClient(ctx); err != nil {
		return nil, err
	}
	p.mu.Lock()
	cli := p.sshConn
	p.mu.Unlock()
	if cli == nil {
		return nil, errors.New("SSH connection is not available")
	}
	session, err := cli.NewSession()
	if err != nil {
		return nil, err
	}
	return sshSessionAdapter{session: session}, nil
}

// Exec runs command on the remote SSH host in dir (remote filesystem path).
// Empty dir uses the remote login shell's default directory. Cancellation and
// timeouts close the SSH session, which terminates the remote command channel.
func (p *Provider) Exec(ctx context.Context, dir, command string, opts provider.ExecOptions) (provider.ExecResult, error) {
	start := time.Now()
	result := provider.ExecResult{ExitCode: -1}
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(command) == "" {
		return result, errors.New("ssh exec: command is required")
	}
	if strings.ContainsRune(command, 0) {
		return result, errors.New("ssh exec: command contains NUL")
	}
	if strings.ContainsRune(dir, 0) {
		return result, errors.New("ssh exec: working directory contains NUL")
	}
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		result.Duration = time.Since(start)
		markSSHContextFailure(&result, ctx, err)
		return result, err
	}

	session, err := p.openExecSession(ctx)
	if err != nil {
		result.Duration = time.Since(start)
		if ctx.Err() != nil {
			markSSHContextFailure(&result, ctx, ctx.Err())
			return result, ctx.Err()
		}
		return result, err
	}
	defer func() { _ = session.Close() }()
	rawCommand, err := buildRemoteExecCommand(p.HostOS(), dir, command)
	if err != nil {
		result.Duration = time.Since(start)
		return result, err
	}
	return runExecSession(ctx, session, rawCommand, opts, start)
}

func runExecSession(ctx context.Context, session sshExecSession, rawCommand string, opts provider.ExecOptions, start time.Time) (provider.ExecResult, error) {
	result := provider.ExecResult{ExitCode: -1}
	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		result.Duration = time.Since(start)
		return result, fmt.Errorf("ssh exec: stdout pipe: %w", err)
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		_ = session.Close()
		result.Duration = time.Since(start)
		return result, fmt.Errorf("ssh exec: stderr pipe: %w", err)
	}
	if err := session.Start(rawCommand); err != nil {
		_ = session.Close()
		result.Duration = time.Since(start)
		return result, fmt.Errorf("ssh exec: start command: %w", err)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	var outputMu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&sshExecOutputWriter{buf: &stdoutBuf, mu: &outputMu, stream: provider.ExecStdout, onOutput: opts.OnOutput}, stdoutPipe)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&sshExecOutputWriter{buf: &stderrBuf, mu: &outputMu, stream: provider.ExecStderr, onOutput: opts.OnOutput}, stderrPipe)
	}()

	waitCh := make(chan error, 1)
	go func() { waitCh <- session.Wait() }()

	var waitErr error
	contextHit := false
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		select {
		case waitErr = <-waitCh:
		default:
			contextHit = true
			_ = session.Close()
			waitErr = <-waitCh
		}
	}
	wg.Wait()

	result.Duration = time.Since(start)
	result.Stdout = stdoutBuf.String()
	result.Stderr = stderrBuf.String()
	if contextHit {
		ctxErr := ctx.Err()
		if ctxErr == nil {
			ctxErr = context.Canceled
		}
		markSSHContextFailure(&result, ctx, ctxErr)
		return result, ctxErr
	}
	if waitErr != nil {
		if code, ok := sshExitStatusCode(waitErr); ok {
			result.ExitCode = code
			return result, nil
		}
		return result, fmt.Errorf("ssh exec: wait command: %w", waitErr)
	}
	result.ExitCode = 0
	return result, nil
}

func markSSHContextFailure(result *provider.ExecResult, ctx context.Context, err error) {
	result.ExitCode = -1
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.TimedOut = true
		return
	}
	result.Canceled = true
}

type exitStatuser interface {
	ExitStatus() int
}

func sshExitStatusCode(err error) (int, bool) {
	if err == nil {
		return 0, true
	}
	var statuser exitStatuser
	if errors.As(err, &statuser) {
		return statuser.ExitStatus(), true
	}
	return -1, false
}

// buildRemoteExecCommand wraps command with a working-directory change and
// the remote shell selection. POSIX hosts use /bin/sh-compatible cd; Windows
// hosts run an encoded PowerShell script so paths and quoting survive cmd.exe
// or PowerShell login shells.
func buildRemoteExecCommand(hostOS, dir, command string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", errors.New("ssh exec: command is required")
	}
	if strings.ContainsRune(command, 0) {
		return "", errors.New("ssh exec: command contains NUL")
	}
	if strings.ContainsRune(dir, 0) {
		return "", errors.New("ssh exec: working directory contains NUL")
	}
	dir = strings.TrimSpace(dir)
	if isWindowsExecTarget(hostOS, dir) {
		script := command
		if dir != "" {
			script = fmt.Sprintf("Set-Location -LiteralPath %s; %s", powershellSingleQuote(dir), command)
		}
		return "powershell -NoProfile -NonInteractive -EncodedCommand " + encodePowerShellCommand(script), nil
	}
	if dir == "" {
		return command, nil
	}
	return fmt.Sprintf("cd -- %s && %s", shellArg(dir), command), nil
}

func isWindowsExecTarget(hostOS, dir string) bool {
	if strings.EqualFold(strings.TrimSpace(hostOS), "windows") {
		return true
	}
	return hasWindowsVolume(dir) || isSlashWindowsVolume(dir) || strings.ContainsRune(dir, '\\')
}

func powershellSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func encodePowerShellCommand(script string) string {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, len(units)*2)
	for i, unit := range units {
		raw[2*i] = byte(unit)
		raw[2*i+1] = byte(unit >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

type sshExecOutputWriter struct {
	buf      *bytes.Buffer
	mu       *sync.Mutex
	stream   provider.ExecStream
	onOutput func(provider.ExecStream, []byte)
}

func (w *sshExecOutputWriter) Write(p []byte) (int, error) {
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

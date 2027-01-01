package sshprov

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/crypto/ssh"
)

type fakeExitError struct{ code int }

func (e fakeExitError) Error() string   { return "exit status " + string(rune('0'+e.code)) }
func (e fakeExitError) ExitStatus() int { return e.code }

type fakeSSHExecSession struct {
	mu        sync.Mutex
	stdout    io.Reader
	stderr    io.Reader
	startErr  error
	waitErr   error
	blockWait bool
	started   string

	closeOnce sync.Once
	closed    chan struct{}
}

func newFakeSSHExecSession() *fakeSSHExecSession {
	return &fakeSSHExecSession{closed: make(chan struct{})}
}

func (f *fakeSSHExecSession) StdoutPipe() (io.Reader, error) {
	if f.stdout == nil {
		return strings.NewReader(""), nil
	}
	return f.stdout, nil
}

func (f *fakeSSHExecSession) StderrPipe() (io.Reader, error) {
	if f.stderr == nil {
		return strings.NewReader(""), nil
	}
	return f.stderr, nil
}

func (f *fakeSSHExecSession) Start(cmd string) error {
	f.mu.Lock()
	f.started = cmd
	f.mu.Unlock()
	return f.startErr
}

func (f *fakeSSHExecSession) Wait() error {
	if f.blockWait {
		<-f.closed
		return &ssh.ExitMissingError{}
	}
	return f.waitErr
}

func (f *fakeSSHExecSession) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeSSHExecSession) command() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started
}

func (f *fakeSSHExecSession) isClosed() bool {
	select {
	case <-f.closed:
		return true
	default:
		return false
	}
}

func testSSHExecProvider(fake *fakeSSHExecSession, hostOS string) *Provider {
	p := New(Config{HostID: "ssh-test", Name: "test-host", HostOS: hostOS})
	p.execSessionFactory = func(context.Context) (sshExecSession, error) { return fake, nil }
	return p
}

func decodePowerShellEncoded(t *testing.T, command string) string {
	t.Helper()
	fields := strings.Fields(command)
	if len(fields) == 0 {
		t.Fatal("empty remote command")
	}
	raw, err := base64.StdEncoding.DecodeString(fields[len(fields)-1])
	if err != nil {
		t.Fatalf("decode encoded command: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("odd UTF-16LE length %d", len(raw))
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	return string(utf16.Decode(units))
}

func TestBuildRemoteExecCommand(t *testing.T) {
	raw, err := buildRemoteExecCommand("linux", "/srv/my app/o'brien", "echo ok")
	if err != nil {
		t.Fatalf("build posix command: %v", err)
	}
	want := "cd -- '/srv/my app/o'\\''brien' && echo ok"
	if raw != want {
		t.Fatalf("posix command = %q, want %q", raw, want)
	}

	raw, err = buildRemoteExecCommand("", "", "pwd")
	if err != nil || raw != "pwd" {
		t.Fatalf("empty dir command = %q, %v", raw, err)
	}

	raw, err = buildRemoteExecCommand("windows", `C:\Users\me\proj's`, "Get-ChildItem")
	if err != nil {
		t.Fatalf("build windows command: %v", err)
	}
	if !strings.HasPrefix(raw, "powershell -NoProfile -NonInteractive -EncodedCommand ") {
		t.Fatalf("windows command prefix: %q", raw)
	}
	if got := decodePowerShellEncoded(t, raw); got != `Set-Location -LiteralPath 'C:\Users\me\proj''s'; Get-ChildItem` {
		t.Fatalf("windows script = %q", got)
	}

	// A Windows-style directory selects PowerShell even before host OS detection.
	raw, err = buildRemoteExecCommand("", `C:\work`, "dir")
	if err != nil || !strings.Contains(raw, "-EncodedCommand") {
		t.Fatalf("windows dir detection = %q, %v", raw, err)
	}
	if got := decodePowerShellEncoded(t, raw); got != `Set-Location -LiteralPath 'C:\work'; dir` {
		t.Fatalf("windows detected script = %q", got)
	}

	if _, err := buildRemoteExecCommand("linux", "/tmp", "   "); err == nil {
		t.Fatal("empty command must fail")
	}
	if _, err := buildRemoteExecCommand("linux", "/tmp", "echo \x00"); err == nil {
		t.Fatal("NUL command must fail")
	}
}

func TestSSHExecStreamsOutputAndBuildsCommand(t *testing.T) {
	fake := newFakeSSHExecSession()
	fake.stdout = strings.NewReader("hello\n")
	fake.stderr = strings.NewReader("warn\n")
	p := testSSHExecProvider(fake, "linux")

	var mu sync.Mutex
	var events []provider.ExecStream
	res, err := p.Exec(context.Background(), "/srv/app", "echo hello", provider.ExecOptions{
		OnOutput: func(stream provider.ExecStream, data []byte) {
			mu.Lock()
			events = append(events, stream)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("SSH Exec: %v", err)
	}
	if res.ExitCode != 0 || res.Stdout != "hello\n" || res.Stderr != "warn\n" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got, want := fake.command(), "cd -- '/srv/app' && echo hello"; got != want {
		t.Fatalf("remote command = %q, want %q", got, want)
	}
	if !fake.isClosed() {
		t.Fatal("SSH session must be closed after execution")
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
}

func TestSSHExecExitStatusAndErrors(t *testing.T) {
	fake := newFakeSSHExecSession()
	fake.waitErr = fakeExitError{code: 3}
	p := testSSHExecProvider(fake, "linux")
	res, err := p.Exec(context.Background(), "/srv", "false", provider.ExecOptions{})
	if err != nil {
		t.Fatalf("non-zero exit should not error: %v", err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("ExitCode = %d, want 3", res.ExitCode)
	}

	fake = newFakeSSHExecSession()
	fake.waitErr = &ssh.ExitMissingError{}
	p = testSSHExecProvider(fake, "linux")
	res, err = p.Exec(context.Background(), "/srv", "false", provider.ExecOptions{})
	if err == nil {
		t.Fatal("missing exit status must error")
	}
	if res.ExitCode != -1 {
		t.Fatalf("missing status ExitCode = %d", res.ExitCode)
	}

	fake = newFakeSSHExecSession()
	fake.startErr = errors.New("start boom")
	p = testSSHExecProvider(fake, "linux")
	if _, err := p.Exec(context.Background(), "/srv", "echo hi", provider.ExecOptions{}); err == nil || !strings.Contains(err.Error(), "start boom") {
		t.Fatalf("start error = %v", err)
	}
	if !fake.isClosed() {
		t.Fatal("session should close on start failure")
	}
}

func TestSSHExecTimeoutAndCancel(t *testing.T) {
	fake := newFakeSSHExecSession()
	fake.stdout = strings.NewReader("partial")
	fake.blockWait = true
	p := testSSHExecProvider(fake, "linux")
	res, err := p.Exec(context.Background(), "/srv", "sleep 30", provider.ExecOptions{Timeout: 80 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout err = %v", err)
	}
	if !res.TimedOut || res.Canceled || res.ExitCode != -1 {
		t.Fatalf("timeout result = %+v", res)
	}
	if !fake.isClosed() {
		t.Fatal("timeout must close the SSH session")
	}

	fake = newFakeSSHExecSession()
	fake.blockWait = true
	p = testSSHExecProvider(fake, "linux")
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(80*time.Millisecond, cancel)
	defer timer.Stop()
	res, err = p.Exec(ctx, "/srv", "sleep 30", provider.ExecOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v", err)
	}
	if !res.Canceled || res.TimedOut {
		t.Fatalf("cancel result = %+v", res)
	}
	if !fake.isClosed() {
		t.Fatal("cancel must close the SSH session")
	}
}

func TestSSHExecWindowsCommandAndValidation(t *testing.T) {
	fake := newFakeSSHExecSession()
	p := testSSHExecProvider(fake, "windows")
	if _, err := p.Exec(context.Background(), `C:\work dir`, "dir", provider.ExecOptions{}); err != nil {
		t.Fatalf("windows SSH Exec: %v", err)
	}
	if got := decodePowerShellEncoded(t, fake.command()); got != `Set-Location -LiteralPath 'C:\work dir'; dir` {
		t.Fatalf("windows remote script = %q", got)
	}

	if _, err := p.Exec(context.Background(), `C:\work`, "   ", provider.ExecOptions{}); err == nil {
		t.Fatal("empty command must fail")
	}
	if _, err := p.Exec(context.Background(), `C:\work`, "dir\x00", provider.ExecOptions{}); err == nil {
		t.Fatal("NUL command must fail")
	}
}

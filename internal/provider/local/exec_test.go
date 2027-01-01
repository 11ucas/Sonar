package local

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestShellForGOOS(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		shell, args := shellForGOOS(goos, "echo hi")
		if shell != "/bin/sh" || len(args) != 2 || args[0] != "-c" || args[1] != "echo hi" {
			t.Fatalf("%s shell = %q %v", goos, shell, args)
		}
	}
	shell, args := shellForGOOS("windows", "Get-ChildItem")
	if shell != "powershell" || len(args) != 4 || args[0] != "-NoProfile" || args[1] != "-NonInteractive" || args[2] != "-Command" || args[3] != "Get-ChildItem" {
		t.Fatalf("windows shell = %q %v", shell, args)
	}
}

func localEchoBothCommand() string {
	if runtime.GOOS == "windows" {
		return `Write-Output 'hello'; [Console]::Error.WriteLine('oops'); (Get-Location).Path`
	}
	return `printf 'hello\n'; printf 'oops\n' >&2; pwd`
}

func TestLocalExecStreamsOutputWorkingDirAndExitCode(t *testing.T) {
	p := New(nil)
	dir := t.TempDir()
	wantDir := dir
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		wantDir = resolved
	}

	var mu sync.Mutex
	var events []provider.ExecStream
	var streamedOut, streamedErr strings.Builder
	res, err := p.Exec(context.Background(), dir, localEchoBothCommand(), provider.ExecOptions{
		OnOutput: func(stream provider.ExecStream, data []byte) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, stream)
			switch stream {
			case provider.ExecStdout:
				streamedOut.Write(data)
			case provider.ExecStderr:
				streamedErr.Write(data)
			}
		},
	})
	if err != nil {
		t.Fatalf("Exec echo: %v", err)
	}
	if res.ExitCode != 0 || res.TimedOut || res.Canceled {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.Contains(res.Stdout, "hello") {
		t.Fatalf("stdout missing hello: %q", res.Stdout)
	}
	stdoutLower := strings.ToLower(res.Stdout)
	if !strings.Contains(stdoutLower, strings.ToLower(filepath.Clean(dir))) &&
		!strings.Contains(stdoutLower, strings.ToLower(wantDir)) {
		t.Fatalf("stdout missing working dir %q: %q", dir, res.Stdout)
	}
	if !strings.Contains(res.Stderr, "oops") {
		t.Fatalf("stderr missing oops: %q", res.Stderr)
	}
	mu.Lock()
	seenStdout, seenStderr := false, false
	for _, stream := range events {
		if stream == provider.ExecStdout {
			seenStdout = true
		}
		if stream == provider.ExecStderr {
			seenStderr = true
		}
	}
	gotOut, gotErr := streamedOut.String(), streamedErr.String()
	mu.Unlock()
	if !seenStdout || !seenStderr {
		t.Fatalf("stream events missing stdout/stderr: %+v", events)
	}
	if gotOut != res.Stdout || gotErr != res.Stderr {
		t.Fatalf("streamed output mismatch: out=%q/%q err=%q/%q", gotOut, res.Stdout, gotErr, res.Stderr)
	}

	exitRes, err := p.Exec(context.Background(), dir, "exit 7", provider.ExecOptions{})
	if err != nil {
		t.Fatalf("Exit non-zero should be a completed command, got error: %v", err)
	}
	if exitRes.ExitCode != 7 {
		t.Fatalf("ExitCode = %d, want 7", exitRes.ExitCode)
	}
}

func TestLocalExecStreamsBeforeCompletion(t *testing.T) {
	p := New(nil)
	dir := t.TempDir()
	command := `printf 'first\n'; sleep 1; printf 'second\n'`
	if runtime.GOOS == "windows" {
		command = `Write-Output 'first'; Start-Sleep -Milliseconds 900; Write-Output 'second'`
	}
	firstSeen := make(chan struct{}, 1)
	var once sync.Once
	type outcome struct {
		res provider.ExecResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := p.Exec(context.Background(), dir, command, provider.ExecOptions{
			OnOutput: func(_ provider.ExecStream, data []byte) {
				if strings.Contains(string(data), "first") {
					once.Do(func() { firstSeen <- struct{}{} })
				}
			},
		})
		done <- outcome{res: res, err: err}
	}()
	select {
	case <-firstSeen:
	case out := <-done:
		t.Fatalf("command finished before first chunk was streamed: %+v err=%v", out.res, out.err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for streamed first chunk")
	}
	out := <-done
	if out.err != nil {
		t.Fatalf("Exec streaming: %v", out.err)
	}
	if !strings.Contains(out.res.Stdout, "first") || !strings.Contains(out.res.Stdout, "second") {
		t.Fatalf("stdout missing chunks: %q", out.res.Stdout)
	}
}

func TestLocalExecTimeoutAndCancel(t *testing.T) {
	p := New(nil)
	dir := t.TempDir()
	longCommand := "sleep 30"
	if runtime.GOOS == "windows" {
		longCommand = "Start-Sleep -Seconds 30"
	}

	start := time.Now()
	res, err := p.Exec(context.Background(), dir, longCommand, provider.ExecOptions{Timeout: 120 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout err = %v, want DeadlineExceeded", err)
	}
	if !res.TimedOut || res.Canceled || res.ExitCode != -1 {
		t.Fatalf("timeout result = %+v", res)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}

	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(120*time.Millisecond, cancel)
	defer timer.Stop()
	res, err = p.Exec(ctx, dir, longCommand, provider.ExecOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err = %v, want Canceled", err)
	}
	if !res.Canceled || res.TimedOut || res.ExitCode != -1 {
		t.Fatalf("cancel result = %+v", res)
	}
}

func TestLocalExecRejectsInvalidInput(t *testing.T) {
	p := New(nil)
	dir := t.TempDir()
	if _, err := p.Exec(context.Background(), dir, "   ", provider.ExecOptions{}); err == nil {
		t.Fatal("empty command must fail")
	}
	if _, err := p.Exec(context.Background(), dir, "echo hi\x00", provider.ExecOptions{}); err == nil {
		t.Fatal("NUL command must fail")
	}
	if _, err := p.Exec(context.Background(), "relative", "echo hi", provider.ExecOptions{}); err == nil {
		t.Fatal("relative working directory must fail")
	}
}

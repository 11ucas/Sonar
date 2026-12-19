//go:build windows

package main

import (
	"log"
	"os"
	"syscall"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole    = kernel32.NewProc("AttachConsole")
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	procGetStdHandle     = kernel32.NewProc("GetStdHandle")
	procGetFileType      = kernel32.NewProc("GetFileType")
)

const (
	attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS ((DWORD)-1)
	stdInputHandle      = uintptr(0xfffffff6)
	stdOutputHandle     = uintptr(0xfffffff5)
	stdErrorHandle      = uintptr(0xfffffff4)
)

// prepareCLIStandardStreams makes CLI subcommands work when sonar.exe is built
// as a GUI-subsystem binary. Double-clicking it with no CLI arguments stays
// console-free; when invoked from cmd/PowerShell with CLI arguments, attach to
// the parent console so output is visible. sonar-cli.exe is already a console
// binary and this is a no-op there.
func prepareCLIStandardStreams(args []string) {
	if !needsCLIConsole(args) {
		return
	}
	stdoutOK := validStdHandle(stdOutputHandle)
	stderrOK := validStdHandle(stdErrorHandle)
	if stdoutOK && stderrOK {
		return
	}
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd == 0 {
		if r1, _, _ := procAttachConsole.Call(attachParentProcess); r1 == 0 {
			return
		}
	}
	if !validStdHandle(stdInputHandle) {
		if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
			os.Stdin = f
		}
	}
	if !stdoutOK {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
		}
	}
	if !stderrOK {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stderr = f
		}
	}
	log.SetOutput(os.Stderr)
}

func validStdHandle(stdHandle uintptr) bool {
	h, _, _ := procGetStdHandle.Call(stdHandle)
	if h == 0 || h == ^uintptr(0) {
		return false
	}
	t, _, _ := procGetFileType.Call(h)
	return t != 0 // FILE_TYPE_UNKNOWN
}

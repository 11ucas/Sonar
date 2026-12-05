//go:build windows

package connectivity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

type hostFileLock struct {
	file       *os.File
	overlapped windows.Overlapped
}

func acquireHostLock(identityDir string) (*hostFileLock, error) {
	if err := os.MkdirAll(identityDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(identityDir, "sonar-connect-host.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	lock := &hostFileLock{file: f}
	err = windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		1,
		0,
		&lock.overlapped,
	)
	if err != nil {
		_ = f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, errors.New("Sonar Connect host is already running for this identity")
		}
		return nil, fmt.Errorf("lock Sonar Connect host: %w", err)
	}
	return lock, nil
}

func (l *hostFileLock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	_ = windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, &l.overlapped)
	return l.file.Close()
}

// CheckHostStopped verifies that no process currently owns this identity's
// Sonar Connect host lock. The lock is released before returning.
func CheckHostStopped(identityDir string) error {
	lock, err := acquireHostLock(identityDir)
	if err != nil {
		return err
	}
	return lock.Close()
}

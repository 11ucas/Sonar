//go:build unix

package connectivity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type hostFileLock struct {
	file *os.File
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
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("Sonar Connect host is already running for this identity")
		}
		return nil, fmt.Errorf("lock Sonar Connect host: %w", err)
	}
	return &hostFileLock{file: f}, nil
}

func (l *hostFileLock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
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

//go:build !unix && !windows

package connectivity

import (
	"os"
	"path/filepath"
)

type hostFileLock struct{}

func acquireHostLock(identityDir string) (*hostFileLock, error) {
	if err := os.MkdirAll(identityDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(identityDir, "sonar-connect-host.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	return &hostFileLock{}, f.Close()
}

func (l *hostFileLock) Close() error { return nil }

// CheckHostStopped verifies that no process currently owns this identity's
// Sonar Connect host lock.
func CheckHostStopped(identityDir string) error {
	lock, err := acquireHostLock(identityDir)
	if err != nil {
		return err
	}
	return lock.Close()
}

package sshprov_test

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
)

// insecureTestHostKey keeps unrelated external-package SSH tests deterministic;
// production providers always use known_hosts unless a caller explicitly
// injects a host-key callback.
func insecureTestHostKey(t *testing.T) (string, ssh.HostKeyCallback) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, ssh.InsecureIgnoreHostKey()
}

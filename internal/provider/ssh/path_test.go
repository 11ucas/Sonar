package sshprov_test

import (
	"path"
	"path/filepath"
	"testing"

	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
)

func remoteTestPath(t *testing.T, path string) string {
	t.Helper()
	return filepath.ToSlash(path)
}

func remoteJoin(t *testing.T, dir, name string) string {
	t.Helper()
	return path.Join(remoteTestPath(t, dir), name)
}

func localTestFilesystemPath(t *testing.T, remote string) string {
	t.Helper()
	if sshprov.RemoteIsWindowsTransport(remote) {
		return sshprov.RemoteToBackslash(remote)
	}
	return remote
}

func TestCleanRemotePath(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{"posix", "/srv/app/../deploy/./config.yaml", "/srv/deploy/config.yaml"},
		{"posix root", "/", "/"},
		{"windows drive", `C:\Users\sonar\..\deploy\.\config.yaml`, `C:\Users\deploy\config.yaml`},
		{"windows forward slashes", "C:/Users/sonar/config.yaml", `C:\Users\sonar\config.yaml`},
		{"windows slash drive", "/C:/Users/sonar/../config.yaml", "/C:/Users/config.yaml"},
		{"windows drive root", `C:\`, `C:\`},
		{"UNC", `\\server\share\..\share\dir\file.txt`, `\\server\share\dir\file.txt`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sshprov.RemoteTransportPath(tc.in); got != wantTransport(tc.want) {
				t.Fatalf("transport(%q) = %q, want %q", tc.in, got, wantTransport(tc.want))
			}
		})
	}
}

func wantTransport(p string) string {
	if sshprov.RemoteHasWindowsVolume(p) {
		return "/" + p[:1] + ":" + sshprov.RemoteToSlash(p[2:])
	}
	return sshprov.RemoteTransportPath(p)
}

package sshprov

import "testing"

func TestCleanRemotePath(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{"posix", "/srv/app/../deploy/./config.yaml", "/srv/deploy/config.yaml"},
		{"posix root", "/", "/"},
		{"windows drive", `C:\Users\sonar\..\deploy\.\config.yaml`, `C:\Users\deploy\config.yaml`},
		{"windows forward slashes", "C:/Users/sonar/config.yaml", `C:\Users\sonar\config.yaml`},
		{"windows drive root", `C:\`, `C:\`},
		{"UNC", `\\server\share\..\share\dir\file.txt`, `\\server\share\dir\file.txt`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := cleanRemotePath(tc.in); got != tc.want {
				t.Fatalf("cleanRemotePath(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

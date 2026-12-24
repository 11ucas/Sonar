package sshprov

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseSSHConfigIncludesWildcardsAndIdentityTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(filepath.Join(sshDir, "conf.d"), 0o700); err != nil {
		t.Fatal(err)
	}
	config := []byte(`Host *
  User fallback
  Port 2200
  IdentityFile ~/.ssh/id_common

Host prod-*
  User deploys

Host prod-api
  HostName 10.0.0.9
  ProxyJump bastion

Host bastion
  HostName 10.0.0.2
  User jumpsmith
  Port 2222
  IdentityFile "~/.ssh/id_jump # key"

Include conf.d/*.conf
`)
	if err := os.WriteFile(filepath.Join(sshDir, "config"), config, 0o600); err != nil {
		t.Fatal(err)
	}
	include := []byte(`Host staging
  HostName staging.example.com
`)
	if err := os.WriteFile(filepath.Join(sshDir, "conf.d", "staging.conf"), include, 0o600); err != nil {
		t.Fatal(err)
	}

	hosts, err := ParseSSHConfig(filepath.Join(sshDir, "config"))
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 3 {
		t.Fatalf("concrete hosts = %+v, want prod-api, bastion, staging", hosts)
	}
	prod, ok := FindSSHConfigHost(hosts, "prod-api")
	if !ok {
		t.Fatal("prod-api missing")
	}
	if prod.HostName != "10.0.0.9" || prod.User != "deploys" || prod.Port != "2200" ||
		prod.ProxyJump != "bastion" || filepath.Clean(prod.IdentityFile) != filepath.Join(home, ".ssh", "id_common") {
		t.Fatalf("unexpected prod-api merge: %+v", prod)
	}
	bastion, ok := FindSSHConfigHost(hosts, "bastion")
	if !ok || bastion.User != "jumpsmith" || bastion.Port != "2222" ||
		filepath.Clean(bastion.IdentityFile) != filepath.Join(home, ".ssh", "id_jump # key") {
		t.Fatalf("unexpected bastion config: %+v ok=%v", bastion, ok)
	}
	staging, ok := FindSSHConfigHost(hosts, "staging")
	if !ok || staging.HostName != "staging.example.com" || staging.User != "fallback" {
		t.Fatalf("unexpected included host: %+v ok=%v", staging, ok)
	}
	if _, ok := FindSSHConfigHost(hosts, "*"); ok {
		t.Fatal("wildcard block must not become an importable host")
	}
}

func TestParseSSHConfigMissingAndIncludeCycleDoNotFail(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(sshDir, "config")
	body := []byte("Include config\nHost self\n  HostName localhost\n")
	if err := os.WriteFile(configPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	hosts, err := ParseSSHConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || hosts[0].Alias != "self" || hosts[0].HostName != "localhost" {
		t.Fatalf("unexpected cycle result: %+v", hosts)
	}
	missing, err := ParseSSHConfig(filepath.Join(sshDir, "missing"))
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing config should be empty, got %+v err=%v", missing, err)
	}
}

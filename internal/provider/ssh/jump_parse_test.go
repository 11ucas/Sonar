package sshprov

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseJumpHostsAddressForms(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	p := New(Config{Addr: "target.example.com:22", User: "default"})
	p.cfg.ProxyJump = "jump,ops@bastion.example.com:2222,[::1]:2200,sonar@10.0.0.5"
	jumps, err := p.parseJumpHosts()
	if err != nil {
		t.Fatal(err)
	}
	want := []jumpHost{
		{Addr: "jump:22", User: "default"},
		{Addr: "bastion.example.com:2222", User: "ops"},
		{Addr: "[::1]:2200", User: "default"},
		{Addr: "10.0.0.5:22", User: "sonar"},
	}
	if len(jumps) != len(want) {
		t.Fatalf("jumps = %+v, want %+v", jumps, want)
	}
	for i := range want {
		if jumps[i] != want[i] {
			t.Fatalf("jump %d = %+v, want %+v", i, jumps[i], want[i])
		}
	}
}

func TestParseJumpHostsResolvesConfigAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := []byte(`Host bastion
  HostName 192.0.2.10
  User jumper
  Port 2201
  IdentityFile ~/.ssh/id_jump
`)
	if err := os.WriteFile(filepath.Join(sshDir, "config"), config, 0o600); err != nil {
		t.Fatal(err)
	}
	p := New(Config{Addr: "target:22", User: "target-user", ProxyJump: "bastion"})
	jumps, err := p.parseJumpHosts()
	if err != nil {
		t.Fatal(err)
	}
	if len(jumps) != 1 {
		t.Fatalf("jumps = %+v", jumps)
	}
	if jumps[0].Addr != "192.0.2.10:2201" || jumps[0].User != "jumper" ||
		filepath.Clean(jumps[0].KeyPath) != filepath.Join(home, ".ssh", "id_jump") {
		t.Fatalf("alias not resolved: %+v", jumps[0])
	}
}

func TestParseJumpHostsAliasExplicitPortOverridesConfigPort(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := []byte(`Host bastion
  HostName 192.0.2.10
  User jumper
  Port 2201
  IdentityFile ~/.ssh/id_jump
`)
	if err := os.WriteFile(filepath.Join(sshDir, "config"), config, 0o600); err != nil {
		t.Fatal(err)
	}
	p := New(Config{Addr: "target:22", User: "target-user", ProxyJump: "ops@bastion:2222"})
	jumps, err := p.parseJumpHosts()
	if err != nil {
		t.Fatal(err)
	}
	if len(jumps) != 1 {
		t.Fatalf("jumps = %+v", jumps)
	}
	if jumps[0].Addr != "192.0.2.10:2222" || jumps[0].User != "ops" ||
		filepath.Clean(jumps[0].KeyPath) != filepath.Join(home, ".ssh", "id_jump") {
		t.Fatalf("explicit alias port should override config port: %+v", jumps[0])
	}
}

func TestNormalizeSSHAddrHandlesIPv6AndLists(t *testing.T) {
	cases := map[string]string{
		"host":        "host:22",
		"host:2200":   "host:2200",
		"::1":         "[::1]:22",
		"[::1]":       "[::1]:22",
		"[::1]:2222":  "[::1]:2222",
		"2001:db8::1": "[2001:db8::1]:22",
		"jump1,jump2": "jump1,jump2",
	}
	for in, want := range cases {
		if got := normalizeSSHAddr(in, "22"); got != want {
			t.Errorf("normalizeSSHAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

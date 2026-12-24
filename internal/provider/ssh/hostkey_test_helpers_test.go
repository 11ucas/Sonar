package sshprov

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// insecureTestHostKey isolates legacy SSH tests that exercise unrelated file
// operations. Production providers never fall back to this callback.
func insecureTestHostKey(t *testing.T) (string, ssh.HostKeyCallback) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, ssh.InsecureIgnoreHostKey()
}

func TestDefaultKnownHostsPathFallbackAndPermissions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	path, err := DefaultKnownHostsPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "sonar", "known_hosts")
	if runtime.GOOS == "windows" {
		want = filepath.Join(home, ".ssh", "known_hosts")
	}
	if path != want {
		t.Fatalf("fallback known_hosts path = %q, want %q", path, want)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("fallback known_hosts mode = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestDefaultKnownHostsPathPrefersSSHDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}

	path, err := DefaultKnownHostsPath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(filepath.ToSlash(path), ".ssh/known_hosts") {
		t.Fatalf("expected ~/.ssh/known_hosts, got %q", path)
	}
	if err := os.WriteFile(path, []byte("example.com ssh-ed25519 AAAA\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewHostKeyCallback("", "example.com:22"); err != nil {
		t.Fatalf("existing ~/.ssh known_hosts should be accepted by default: %v", err)
	}
}

func TestResolveKnownHostsPathExpandsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	rel := filepath.Join(".config", "sonar", "known_hosts")
	path, err := resolveKnownHostsPath("~/" + filepath.ToSlash(rel))
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(home, rel) {
		t.Fatalf("expanded path = %q, want %q", path, filepath.Join(home, rel))
	}
}

func TestReplaceHostKeyPreservesOtherPlainHosts(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	oldSigner := testSigner(t)
	newSigner := testSigner(t)
	oldLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey())))
	if err := os.WriteFile(knownHosts, []byte("ops.example.com,peer.example.com "+oldLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceHostKey(knownHosts, "ops.example.com:22", newSigner.PublicKey()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "peer.example.com "+oldLine) {
		t.Fatalf("replace removed the unrelated peer host's shared key:\n%s", data)
	}
	if strings.Contains(string(data), "ops.example.com,peer.example.com") {
		t.Fatalf("replace kept the changed host in the shared host list:\n%s", data)
	}
}

func TestReplaceHostKeyPreservesOtherPorts(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	oldSigner := testSigner(t)
	otherPortSigner := testSigner(t)
	newSigner := testSigner(t)
	line := func(host string, signer ssh.Signer) string {
		return host + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	}
	body := strings.Join([]string{
		line("ops.example.com", oldSigner),
		line("[ops.example.com]:2222", otherPortSigner),
	}, "\n") + "\n"
	if err := os.WriteFile(knownHosts, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := ReplaceHostKey(knownHosts, "ops.example.com:22", newSigner.PublicKey()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey())))) {
		t.Fatalf("replace kept the old default-port key:\n%s", got)
	}
	if !strings.Contains(got, line("[ops.example.com]:2222", otherPortSigner)) {
		t.Fatalf("replace removed another port's host key:\n%s", got)
	}
	if !strings.Contains(got, line("ops.example.com", newSigner)) {
		t.Fatalf("replace did not write the new default-port key:\n%s", got)
	}
}

func TestReplaceHostKeyDefaultPortVariants(t *testing.T) {
	for _, addr := range []string{"example.com:22", "example.com", "[example.com]:22"} {
		t.Run(addr, func(t *testing.T) {
			knownHosts := filepath.Join(t.TempDir(), "known_hosts")
			oldSigner := testSigner(t)
			newSigner := testSigner(t)
			body := "example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey()))) + "\n"
			if err := os.WriteFile(knownHosts, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := ReplaceHostKey(knownHosts, addr, newSigner.PublicKey()); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(knownHosts)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey()))) {
				t.Fatalf("replace with %q kept the old entry:\n%s", addr, data)
			}
		})
	}
}

func TestTrustHostKeyRefusesDifferentExistingKey(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	existingSigner := testSigner(t)
	approvedSigner := testSigner(t)
	existing := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(existingSigner.PublicKey())))
	if err := os.WriteFile(knownHosts, []byte("example.com "+existing+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := TrustHostKey(knownHosts, "example.com:22", approvedSigner.PublicKey())
	if err == nil {
		t.Fatal("trusting a different key for an existing host must fail")
	}
	data, readErr := os.ReadFile(knownHosts)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got := strings.TrimSpace(string(data)); got != "example.com "+existing {
		t.Fatalf("known_hosts must keep only the previously trusted key:\n%s", got)
	}
}

func TestTrustHostKeyIsIdempotent(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	signer := testSigner(t)
	for i := 0; i < 3; i++ {
		if err := TrustHostKey(knownHosts, "example.com:22", signer.PublicKey()); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.TrimSpace(string(data)), "\n") + 1; got != 1 {
		t.Fatalf("repeated trust wrote %d entries, want 1:\n%s", got, data)
	}
}

func testSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

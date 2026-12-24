package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/store"
	"golang.org/x/crypto/ssh"
)

const legacyTestPassword = "legacy-" + "test-password"

func TestLegacySSHPasswordMigratesToKeychainAfterRestore(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetSSHSecretStore(secrets)
	root := t.TempDir()
	addr, keyPath, _, stop := startRotatingDeviceSSHServer(t, root)
	defer stop()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	knownHosts := filepath.Join(sshDir, "known_hosts")

	hostID := "ssh-legacy"
	legacy := sshprov.Config{
		HostID:  hostID,
		Name:    "legacy",
		Addr:    addr,
		User:    "sonar",
		KeyPath: keyPath,
		RootDir: root,
	}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertHost(context.Background(), store.HostRecord{
		ID: hostID, Name: "legacy", Kind: "ssh", Endpoint: addr, ConfigJSON: string(data),
		Fingerprint: "legacy",
	}); err != nil {
		t.Fatal(err)
	}
	trustTestSSHHostKey(t, knownHosts, addr)
	// Simulate an old database row that still contains a plaintext password.
	var stored map[string]any
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	stored["password"] = legacyTestPassword
	data, _ = json.Marshal(stored)
	_ = st.UpsertHost(context.Background(), store.HostRecord{
		ID: hostID, Name: "legacy", Kind: "ssh", Endpoint: addr, ConfigJSON: string(data),
	})

	eng.Registry.Unregister(provider.HostID(hostID))
	eng.loadSavedRemoteHosts(context.Background())
	p, ok := eng.Registry.Get(provider.HostID(hostID))
	if !ok {
		t.Fatal("legacy host was not restored")
	}
	if _, err := p.(*sshprov.Provider).ListDir(context.Background(), root); err != nil {
		t.Fatalf("legacy plaintext password should still connect and list: %v", err)
	}
	if value, err := secrets.Get(sshPasswordService, hostID); err != nil || value != legacyTestPassword {
		t.Fatalf("legacy password was not migrated: value=%q err=%v", value, err)
	}
	saved, ok, err := eng.findHostRecord(context.Background(), provider.HostID(hostID))
	if err != nil || !ok {
		t.Fatalf("read migrated host: ok=%v err=%v", ok, err)
	}
	if strings.Contains(saved.ConfigJSON, legacyTestPassword) {
		t.Fatalf("plaintext password remained in config_json: %s", saved.ConfigJSON)
	}
}

func trustTestSSHHostKey(t *testing.T, knownHosts, addr string) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var key ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User: "sonar",
		HostKeyCallback: func(_ string, _ net.Addr, publicKey ssh.PublicKey) error {
			key = publicKey
			return nil
		},
		Auth: []ssh.AuthMethod{ssh.Password("probe")},
	}
	_, _, _, _ = ssh.NewClientConn(conn, addr, cfg)
	if key == nil {
		t.Fatal("SSH server did not present a host key")
	}
	if err := sshprov.TrustHostKey(knownHosts, addr, key); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveSSHHostDeletesSavedPassword(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetSSHSecretStore(secrets)
	root := t.TempDir()
	addr, keyPath, stop := startDeviceSSHServer(t, root)
	defer stop()

	host, err := eng.AddSSHHost(context.Background(), sshprov.Config{
		Name: "deletable", Addr: addr, User: "sonar", KeyPath: keyPath,
		Password:        "SI_SECRET_PASSWORD_DELETE",
		KnownHostsPath:  filepath.Join(t.TempDir(), "known_hosts"),
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hostID := string(host.HostID())
	if value, err := secrets.Get(sshPasswordService, hostID); err != nil || value == "" {
		t.Fatalf("expected password in store, value=%q err=%v", value, err)
	}
	if eng.SSHPasswordSessionOnly(host.HostID()) {
		t.Fatal("keychain-backed password must not be reported as session-only")
	}
	if err := eng.RemoveHost(context.Background(), host.HostID()); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Get(sshPasswordService, hostID); !errors.Is(err, sshprov.ErrSecretNotFound) {
		t.Fatalf("expected password removed, got %v", err)
	}
}

func TestSSHPasswordStaysInKeychainWhenStoreUnavailable(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	unavailable := &failingSecretStore{}
	eng.SetSSHSecretStore(unavailable)
	root := t.TempDir()
	addr, keyPath, stop := startDeviceSSHServer(t, root)
	defer stop()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	knownHosts := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.MkdirAll(filepath.Dir(knownHosts), 0o700); err != nil {
		t.Fatal(err)
	}
	trustTestSSHHostKey(t, knownHosts, addr)

	const password = "SI_SECRET_PASSWORD_UNAVAIL"
	host, err := eng.AddSSHHost(context.Background(), sshprov.Config{
		Name:     "headless",
		Addr:     addr,
		User:     "sonar",
		KeyPath:  keyPath,
		Password: password,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := eng.loadSSHPassword(string(host.HostID())); got != password {
		t.Fatalf("session fallback lost the password, got %q", got)
	}
	if !eng.SSHPasswordSessionOnly(host.HostID()) {
		t.Fatal("expected session-only password fallback to be reported to the UI")
	}
	saved := sshprov.Config{}
	hosts, err := st.ListHosts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range hosts {
		if record.ID == string(host.HostID()) {
			if err := json.Unmarshal([]byte(record.ConfigJSON), &saved); err != nil {
				t.Fatal(err)
			}
		}
	}
	if saved.Password != "" || strings.Contains(fmtJSON(t, saved), password) {
		t.Fatalf("plaintext password leaked into config_json: %+v", saved)
	}

	// An edit that keeps the password must not resurrect plaintext SQLite
	// storage just because the keychain is unavailable.
	edit := saved
	edit.Name = "headless-renamed"
	if _, err := eng.UpdateSSHHost(context.Background(), host.HostID(), edit, SecretKeep); err != nil {
		t.Fatal(err)
	}
	after := readSSHHostConfig(t, st, host.HostID())
	if after.Password != "" || strings.Contains(fmtJSON(t, after), password) {
		t.Fatalf("SecretKeep re-persisted plaintext while keychain was down: %+v", after)
	}
}

type failingSecretStore struct{}

func (failingSecretStore) Get(string, string) (string, error) {
	return "", errors.New("keychain unavailable")
}

func (failingSecretStore) Set(string, string, string) error {
	return errors.New("keychain unavailable")
}

func (failingSecretStore) Delete(string, string) error {
	return errors.New("keychain unavailable")
}

func fmtJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

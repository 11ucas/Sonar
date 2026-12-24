package mainwin

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
)

func TestSSHHostKeyUnknownDialogShowsFingerprintAndRetries(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	keyType, fingerprint, line := testSSHPublicKey(t)
	retries := 0
	challenge := newSSHHostKeyChallenge(&sshprov.HostKeyUnknownError{
		Host:              "prod-box",
		Addr:              "prod-box:22",
		KeyType:           keyType,
		FingerprintSHA256: fingerprint,
		AuthorizedKeyLine: line,
		KnownHostsPath:    knownHosts,
	})
	app.resolveSSHHostKeyChallenge(context.Background(), challenge, func() {
		retries++
	})
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	if !tt.HasText(app.t("remote.hostkey_unknown_title")) ||
		!tt.HasText(fingerprint) ||
		!tt.HasText(keyType) ||
		!tt.HasText(knownHosts) {
		t.Fatalf("TOFU dialog is missing host-key details; texts=%v", tt.Texts())
	}
	if !tt.Focused(app.t("dialog.cancel")) {
		t.Fatal("TOFU dialog must focus Cancel by default")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if retries != 0 || app.hasConfirmRequests() {
		t.Fatalf("Enter on the default focus must cancel TOFU, retries=%d pending=%v", retries, app.hasConfirmRequests())
	}
	if _, err := os.Stat(knownHosts); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancel must not write known_hosts, err=%v", err)
	}

	app.resolveSSHHostKeyChallenge(context.Background(), challenge, func() { retries++ })
	tt.Frame()
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.hostkey_trust"))
	if retries != 1 {
		t.Fatalf("trusting the key should retry the original operation once, got %d", retries)
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatalf("trusting should write known_hosts: %v", err)
	}
	if !strings.Contains(string(data), keyType) {
		t.Fatalf("known_hosts missing trusted key:\n%s", data)
	}
}

func TestSSHHostKeyMismatchDialogRequiresExplicitDangerAction(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	_, _, oldLine := testSSHPublicKey(t)
	if err := os.WriteFile(knownHosts, []byte("prod-box "+oldLine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	keyType, fingerprint, line := testSSHPublicKey(t)
	retries := 0
	challenge := newSSHHostKeyChallenge(&sshprov.HostKeyMismatchError{
		Host:              "prod-box",
		Addr:              "prod-box:22",
		KeyType:           keyType,
		FingerprintSHA256: fingerprint,
		KnownHostsPath:    knownHosts,
		ExistingKeyTypes:  []string{"ssh-ed25519"},
		AuthorizedKeyLine: line,
	})
	app.resolveSSHHostKeyChallenge(context.Background(), challenge, func() { retries++ })
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	if !tt.HasText(app.t("remote.hostkey_mismatch_title")) ||
		!tt.HasText("has changed") ||
		!tt.HasText(fingerprint) {
		t.Fatalf("MITM dialog is missing warning copy or fingerprint; texts=%v", tt.Texts())
	}
	if !tt.Focused(app.t("dialog.cancel")) {
		t.Fatal("MITM dialog must focus Cancel by default")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if retries != 0 || app.hasConfirmRequests() {
		t.Fatalf("Enter must cancel the dangerous action, retries=%d pending=%v", retries, app.hasConfirmRequests())
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil || !strings.Contains(string(data), oldLine) {
		t.Fatalf("cancel must keep the old key, data=%s err=%v", data, err)
	}

	app.resolveSSHHostKeyChallenge(context.Background(), challenge, func() { retries++ })
	tt.Frame()
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.hostkey_replace"))
	if retries != 1 {
		t.Fatalf("explicit replacement should retry once, got %d", retries)
	}
	data, err = os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), oldLine) || !strings.Contains(string(data), keyType) {
		t.Fatalf("known_hosts was not atomically replaced:\n%s", data)
	}
}

func TestSSHHostKeyDirLoadErrorOpensDialogAndReloads(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	keyType, fingerprint, line := testSSHPublicKey(t)
	hostID := provider.HostID("ssh-dir-tofu")
	srv := &hostKeyErrorProvider{
		id:      hostID,
		homeDir: "/home/ops",
		err: &sshprov.HostKeyUnknownError{
			Host:              "ops-box",
			Addr:              "ops-box:22",
			KeyType:           keyType,
			FingerprintSHA256: fingerprint,
			AuthorizedKeyLine: line,
			KnownHostsPath:    knownHosts,
		},
	}
	app.eng.Registry.Register(srv)
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	tab := app.curTab()
	app.loadDirInternal(tab, hostID, "/home/ops", "")
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	if !tt.HasText(app.t("remote.hostkey_unknown_title")) {
		t.Fatalf("directory reconnect must open the TOFU dialog; texts=%v", tt.Texts())
	}
	before := srv.calls()
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.hostkey_trust"))
	if srv.calls() <= before {
		t.Fatalf("trusting a directory-load key must reload the tab, calls=%d -> %d", before, srv.calls())
	}
	if tab.RemoteUnavailable != "" || len(tab.Filtered) == 0 {
		t.Fatalf("reload should recover the directory, unavailable=%q entries=%d", tab.RemoteUnavailable, len(tab.Filtered))
	}
	if !strings.HasPrefix(tab.Dir, "/home/ops") {
		t.Fatalf("reload should keep the original directory, got %q", tab.Dir)
	}
}

func TestSSHHostKeyConfirmationDeduplicatesSameChallenge(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	keyType, fingerprint, line := testSSHPublicKey(t)
	challenge := newSSHHostKeyChallenge(&sshprov.HostKeyUnknownError{
		Host:              "prod-box",
		Addr:              "prod-box:22",
		KeyType:           keyType,
		FingerprintSHA256: fingerprint,
		AuthorizedKeyLine: line,
		KnownHostsPath:    filepath.Join(t.TempDir(), "known_hosts"),
	})
	retries := 0
	app.resolveSSHHostKeyChallenge(t.Context(), challenge, func() { retries++ })
	app.resolveSSHHostKeyChallenge(t.Context(), challenge, func() { retries++ })
	app.confirmMu.Lock()
	pending := len(app.confirmQueue)
	keys := make([]string, 0, pending)
	for _, req := range app.confirmQueue {
		keys = append(keys, req.hostKeyKey)
	}
	app.confirmMu.Unlock()
	if pending != 1 {
		t.Fatalf("duplicate host-key challenges queued %d dialogs, want 1 (keys=%q)", pending, keys)
	}
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()
	clickAccessRole(t, tt, ui.RoleButton, app.t("remote.hostkey_trust"))
	if retries != 2 {
		t.Fatalf("one confirmation should retry both callers, got %d", retries)
	}
}

func TestSSHHostKeyMismatchDirLoadErrorUsesDangerState(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	keyType, fingerprint, line := testSSHPublicKey(t)
	hostID := provider.HostID("ssh-dir-mitm")
	srv := &hostKeyErrorProvider{
		id:      hostID,
		homeDir: "/home/ops",
		err: &sshprov.HostKeyMismatchError{
			Host:              "ops-box",
			Addr:              "ops-box:22",
			KeyType:           keyType,
			FingerprintSHA256: fingerprint,
			KnownHostsPath:    knownHosts,
			ExistingKeyTypes:  []string{"ssh-ed25519"},
			AuthorizedKeyLine: line,
		},
	}
	app.eng.Registry.Register(srv)
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	tab := app.curTab()
	app.loadDirInternal(tab, hostID, "/home/ops", "")
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	if !tt.HasText(app.t("remote.hostkey_mismatch_title")) || !tt.HasText(app.t("remote_offline.key_changed_hint")) {
		t.Fatalf("expected MITM dialog and fallback warning; texts=%v", tt.Texts())
	}
	if !tt.Focused(app.t("dialog.cancel")) {
		t.Fatal("MITM dialog must focus Cancel")
	}
}

// testSSHPublicKey produces a key pair plus its authorized_keys line.
func testSSHPublicKey(t *testing.T) (keyType, fingerprint, line string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pub := signer.PublicKey()
	return pub.Type(), ssh.FingerprintSHA256(pub), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
}

// hostKeyErrorProvider reports a host-key failure on the first ListDir and
// succeeds afterwards, mirroring a retry after the user trusts the key.
type hostKeyErrorProvider struct {
	id      provider.HostID
	homeDir string
	err     error

	mu    sync.Mutex
	count int
}

func (p *hostKeyErrorProvider) calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

func (p *hostKeyErrorProvider) HostID() provider.HostID { return p.id }
func (p *hostKeyErrorProvider) DisplayName() string     { return "ssh-dir" }
func (p *hostKeyErrorProvider) Kind() string            { return "ssh" }
func (p *hostKeyErrorProvider) HomeDir() string         { return p.homeDir }
func (p *hostKeyErrorProvider) Online() bool            { return false }
func (p *hostKeyErrorProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}
func (p *hostKeyErrorProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	p.mu.Lock()
	p.count++
	calls := p.count
	p.mu.Unlock()
	if calls == 1 {
		return nil, p.err
	}
	return []provider.Entry{{HostID: p.id, Path: "/home/ops/notes", Name: "notes", IsDir: true}}, nil
}
func (p *hostKeyErrorProvider) Stat(context.Context, string) (provider.Entry, error) {
	return provider.Entry{}, os.ErrNotExist
}
func (p *hostKeyErrorProvider) OpenRead(context.Context, string, provider.ReadRange) (io.ReadCloser, int64, error) {
	return nil, 0, os.ErrNotExist
}
func (p *hostKeyErrorProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return nil
}
func (p *hostKeyErrorProvider) Mkdir(context.Context, string) error          { return nil }
func (p *hostKeyErrorProvider) Rename(context.Context, string, string) error { return nil }
func (p *hostKeyErrorProvider) Copy(context.Context, string, string) error   { return nil }
func (p *hostKeyErrorProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", nil
}
func (p *hostKeyErrorProvider) DeletePermanent(context.Context, string) error { return nil }

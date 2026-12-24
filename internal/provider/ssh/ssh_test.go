package sshprov_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func startInProcessSFTPServer(t *testing.T, rootDir, wantUser, wantPass string) (string, func()) {
	addr, _, stop := startRotatingSFTPServer(t, rootDir, wantUser, wantPass)
	return addr, stop
}

// startRotatingSFTPServer is startInProcessSFTPServer with a handle that can
// rotate the advertised host key for known_hosts tests.
func startRotatingSFTPServer(t *testing.T, rootDir, wantUser, wantPass string) (string, *rotatingSSHServer, func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}

	srv := &rotatingSSHServer{rootDir: rootDir}
	srv.setKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, chans, reqs, err := ssh.NewServerConn(c, srv.serverConfig(wantUser, wantPass))
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					if newChan.ChannelType() != "session" {
						_ = newChan.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, chReqs, err := newChan.Accept()
					if err != nil {
						return
					}
					go func(in <-chan *ssh.Request) {
						for req := range in {
							ok := req.Type == "subsystem" && len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp"
							_ = req.Reply(ok, nil)
						}
					}(chReqs)
					srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(rootDir))
					if err != nil {
						ch.Close()
						return
					}
					_ = srv.Serve()
					_ = srv.Close()
				}
			}(conn)
		}
	}()

	return ln.Addr().String(), srv, func() { _ = ln.Close() }
}

// rotatingSSHServer lets a test swap the advertised host key between
// connections to simulate a reinstalled server or an MITM.
type rotatingSSHServer struct {
	rootDir string
	mu      sync.RWMutex
	signers []ssh.Signer
}

func (s *rotatingSSHServer) setKey(signer ssh.Signer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signers = []ssh.Signer{signer}
}

func (s *rotatingSSHServer) hostKey() ssh.PublicKey {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.signers[0].PublicKey()
}

func (s *rotatingSSHServer) serverConfig(wantUser, wantPass string) *ssh.ServerConfig {
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == wantUser && string(pass) == wantPass {
				return &ssh.Permissions{}, nil
			}
			return nil, os.ErrPermission
		},
	}
	s.mu.RLock()
	signers := append([]ssh.Signer(nil), s.signers...)
	s.mu.RUnlock()
	for _, signer := range signers {
		cfg.AddHostKey(signer)
	}
	return cfg
}

func TestSSHProviderZeroInstallOperations(t *testing.T) {
	root := t.TempDir()
	remoteRoot := remoteTestPath(t, root)
	sample := filepath.Join(root, "deploy.yaml")
	if err := os.WriteFile(sample, []byte("service: sonar\nreplicas: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	addr, stop := startInProcessSFTPServer(t, root, "sonar", "secret-pass")
	defer stop()

	ctx := context.Background()
	knownHosts, insecureKey := insecureTestHostKey(t)
	p := sshprov.New(sshprov.Config{
		Name:            "prod-ssh",
		Addr:            addr,
		User:            "sonar",
		Password:        "secret-pass",
		RootDir:         remoteRoot,
		KnownHostsPath:  knownHosts,
		HostKeyCallback: insecureKey,
	})
	defer p.Close()

	if err := p.Connect(ctx); err != nil {
		t.Fatalf("SSH connect failed: %v", err)
	}
	if !p.Online() || p.Kind() != "ssh" {
		t.Fatalf("expected online ssh provider")
	}
	if p.Capabilities().NativeTags {
		t.Fatal("SFTP-only server without exec must not advertise native tags")
	}

	// ListDir
	entries, err := p.ListDir(ctx, remoteRoot)
	if err != nil || len(entries) != 1 || entries[0].Name != "deploy.yaml" {
		t.Fatalf("unexpected SSH ListDir: %+v err=%v", entries, err)
	}

	// Ranged OpenRead (streaming preview support!)
	rc, total, err := p.OpenRead(ctx, remoteJoin(t, remoteRoot, "deploy.yaml"), provider.ReadRange{Offset: 9, Length: 5})
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(rc)
	rc.Close()
	if string(part) != "sonar" || total == 0 {
		t.Fatalf("expected range 'sonar', got %q total=%d", string(part), total)
	}

	// Mkdir + WriteFile + Rename + DeletePermanent
	subDir := remoteJoin(t, remoteRoot, "configs")
	if err := p.Mkdir(ctx, subDir); err != nil {
		t.Fatal(err)
	}
	newFile := remoteJoin(t, subDir, "app.toml")
	if err := p.WriteFile(ctx, newFile, strings.NewReader("port = 9842\n"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	renamed := remoteJoin(t, subDir, "sonar.toml")
	if err := p.Rename(ctx, newFile, renamed); err != nil {
		t.Fatal(err)
	}
	if st, err := p.Stat(ctx, renamed); err != nil || filepath.Base(st.Path) != "sonar.toml" {
		t.Fatalf("expected renamed file sonar.toml, got %+v err=%v", st, err)
	}
	if err := p.DeletePermanent(ctx, subDir); err != nil {
		t.Fatal(err)
	}
}

func newKnownHostsTestProvider(root, addr, knownHosts string) *sshprov.Provider {
	return sshprov.New(sshprov.Config{
		Name:           "tofu-test",
		Addr:           addr,
		User:           "sonar",
		Password:       "SI_SECRET_PASSWORD_TOFU1234",
		RootDir:        root,
		KnownHostsPath: knownHosts,
	})
}

// TestSSHHostKeyTOFUTrustAndReconnect covers first contact, trust persistence,
// and a normal reconnect after known_hosts has the key.
func TestSSHHostKeyTOFUTrustAndReconnect(t *testing.T) {
	root := t.TempDir()
	addr, srv, stop := startRotatingSFTPServer(t, root, "sonar", "SI_SECRET_PASSWORD_TOFU1234")
	defer stop()
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	ctx := context.Background()

	first := newKnownHostsTestProvider(root, addr, knownHosts)
	err := first.Connect(ctx)
	_ = first.Close()
	var unknown *sshprov.HostKeyUnknownError
	if !errors.As(err, &unknown) {
		t.Fatalf("first connection must return HostKeyUnknownError, got %v", err)
	}
	if unknown.KeyType != srv.hostKey().Type() ||
		unknown.FingerprintSHA256 != ssh.FingerprintSHA256(srv.hostKey()) ||
		unknown.AuthorizedKeyLine == "" ||
		unknown.KnownHostsPath != knownHosts {
		t.Fatalf("unexpected unknown-key details: %+v", unknown)
	}

	key, err := sshprov.ParseAuthorizedKeyLine(unknown.AuthorizedKeyLine)
	if err != nil {
		t.Fatal(err)
	}
	if err := sshprov.TrustHostKey(knownHosts, addr, key); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); runtime.GOOS != "windows" && got != 0o600 {
		t.Fatalf("known_hosts mode = %o, want 600", got)
	}

	second := newKnownHostsTestProvider(root, addr, knownHosts)
	if err := second.Connect(ctx); err != nil {
		t.Fatalf("trusted reconnect failed: %v", err)
	}
	_ = second.Close()

	third := newKnownHostsTestProvider(root, addr, knownHosts)
	if err := third.Connect(ctx); err != nil {
		t.Fatalf("subsequent reconnect failed: %v", err)
	}
	_ = third.Close()
}

// TestSSHHostKeyMismatchAndReplace simulates a server host-key rotation and
// verifies Sonar surfaces MITM-shaped errors until the user replaces the key.
func TestSSHHostKeyMismatchAndReplace(t *testing.T) {
	root := t.TempDir()
	addr, srv, stop := startRotatingSFTPServer(t, root, "sonar", "SI_SECRET_PASSWORD_TOFU1234")
	defer stop()
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	ctx := context.Background()

	if err := sshprov.TrustHostKey(knownHosts, addr, srv.hostKey()); err != nil {
		t.Fatal(err)
	}
	trusted := newKnownHostsTestProvider(root, addr, knownHosts)
	if err := trusted.Connect(ctx); err != nil {
		t.Fatalf("trusted connection failed: %v", err)
	}
	_ = trusted.Close()

	oldKey := srv.hostKey()
	_, newPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	newSigner, err := ssh.NewSignerFromKey(newPriv)
	if err != nil {
		t.Fatal(err)
	}
	srv.setKey(newSigner)

	rotated := newKnownHostsTestProvider(root, addr, knownHosts)
	err = rotated.Connect(ctx)
	_ = rotated.Close()
	var mismatch *sshprov.HostKeyMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("rotated key must return HostKeyMismatchError, got %v", err)
	}
	if mismatch.FingerprintSHA256 != ssh.FingerprintSHA256(newSigner.PublicKey()) ||
		mismatch.KnownHostsPath != knownHosts ||
		len(mismatch.ExistingKeyTypes) == 0 ||
		mismatch.KnownHostsLine == "" {
		t.Fatalf("unexpected mismatch details: %+v", mismatch)
	}

	key, err := sshprov.ParseAuthorizedKeyLine(mismatch.AuthorizedKeyLine)
	if err != nil {
		t.Fatal(err)
	}
	if err := sshprov.ReplaceHostKey(knownHosts, addr, key); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), string(ssh.MarshalAuthorizedKey(oldKey))) {
		t.Fatalf("old host key entry was not removed:\n%s", data)
	}

	replaced := newKnownHostsTestProvider(root, addr, knownHosts)
	if err := replaced.Connect(ctx); err != nil {
		t.Fatalf("connection after replacing host key failed: %v", err)
	}
	_ = replaced.Close()
}

// TestSSHHostKeyTrustConcurrentWrites checks concurrent writes from multiple
// windows cannot corrupt known_hosts or duplicate the same entry.
func TestSSHHostKeyTrustConcurrentWrites(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	key := signer.PublicKey()
	const workers = 24
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- sshprov.TrustHostKey(knownHosts, "example.com:22", key)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.TrimSpace(string(data)), "\n"); got != 0 {
		t.Fatalf("concurrent trust should write one line, got %d extra lines:\n%s", got, data)
	}
	if _, _, err := sshprov.NewHostKeyCallback(knownHosts, "example.com:22"); err != nil {
		t.Fatalf("known_hosts is not parseable after concurrent writes: %v", err)
	}
}

func TestSSHHostKeyNormalizesNonStandardPortAndIPv6(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "nested", "known_hosts")
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	key := signer.PublicKey()
	if err := sshprov.TrustHostKey(knownHosts, "[::1]:2222", key); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "[::1]:2222 ") {
		t.Fatalf("IPv6 entry not normalized: %s", data)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Dir(knownHosts))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("known_hosts parent mode = %o, want 700", info.Mode().Perm())
		}
	}
}

func TestSSHHostKeyReplaceHandlesHashedEntriesAndKeepsSharedRules(t *testing.T) {
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	_, oldPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	oldSigner, err := ssh.NewSignerFromKey(oldPriv)
	if err != nil {
		t.Fatal(err)
	}
	_, newPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	newSigner, err := ssh.NewSignerFromKey(newPriv)
	if err != nil {
		t.Fatal(err)
	}
	_, otherPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	otherSigner, err := ssh.NewSignerFromKey(otherPriv)
	if err != nil {
		t.Fatal(err)
	}

	hashed := knownhosts.HashHostname("ops.example.com")
	wildcard := "*.example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(otherSigner.PublicKey())))
	ca := "@cert-authority *.example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(otherSigner.PublicKey())))
	sharedHosts := "ops.example.com,peer.example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey())))
	body := strings.Join([]string{
		hashed + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey()))),
		sharedHosts,
		"other.example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(otherSigner.PublicKey()))),
		wildcard,
		ca,
		"# keep this comment",
	}, "\n") + "\n"
	if err := os.WriteFile(knownHosts, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := sshprov.ReplaceHostKey(knownHosts, "ops.example.com:22", newSigner.PublicKey()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, hashed) {
		t.Fatalf("hashed entry for the replaced host was kept:\n%s", got)
	}
	for _, want := range []string{
		"peer.example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(oldSigner.PublicKey()))),
		"other.example.com ",
		wildcard,
		ca,
		"# keep this comment",
		"ops.example.com " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(newSigner.PublicKey()))),
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("replace dropped unrelated/shared entry %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "ops.example.com,peer.example.com") {
		t.Fatalf("replace kept the replaced host in a shared host list:\n%s", got)
	}
	if _, _, err := sshprov.NewHostKeyCallback(knownHosts, "ops.example.com:22"); err != nil {
		t.Fatalf("known_hosts is not parseable after replacing a hashed entry: %v", err)
	}
}

package sshprov_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const testKeyPassphrase = "correct horse battery staple"

func writeEncryptedTestKey(t *testing.T) (string, ssh.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(testKeyPassphrase))
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "id_ed25519_encrypted")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	return keyPath, publicKey
}

// startEncryptedKeySFTPServer accepts only the given public key and serves
// SFTP for the encrypted-key tests.
func startEncryptedKeySFTPServer(t *testing.T, root string, allowed ssh.PublicKey) (string, func()) {
	t.Helper()
	hostSigner := mustEd25519Signer(t)
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if conn.User() == "sonar" && string(key.Marshal()) == string(allowed.Marshal()) {
				return &ssh.Permissions{}, nil
			}
			return nil, os.ErrPermission
		},
	}
	cfg.AddHostKey(hostSigner)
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
			go func(raw net.Conn) {
				defer raw.Close()
				_, chans, reqs, err := ssh.NewServerConn(raw, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newChannel := range chans {
					if newChannel.ChannelType() != "session" {
						_ = newChannel.Reject(ssh.UnknownChannelType, "unsupported")
						continue
					}
					ch, chReqs, err := newChannel.Accept()
					if err != nil {
						return
					}
					go func(in <-chan *ssh.Request) {
						for req := range in {
							ok := req.Type == "subsystem" && len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp"
							_ = req.Reply(ok, nil)
						}
					}(chReqs)
					go func(ch ssh.Channel) {
						server, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(root))
						if err != nil {
							_ = ch.Close()
							return
						}
						_ = server.Serve()
						_ = server.Close()
					}(ch)
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), func() { _ = ln.Close() }
}

func passphraseTestConfig(t *testing.T, addr, keyPath string, secrets sshprov.SecretStore) sshprov.Config {
	t.Helper()
	return sshprov.Config{
		Name:            "encrypted-key",
		Addr:            addr,
		User:            "sonar",
		KeyPath:         keyPath,
		RootDir:         filepath.Dir(keyPath),
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		SecretStore:     secrets,
	}
}

func TestEncryptedKeyRequiresPassphraseThenConnects(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	root := t.TempDir()
	keyPath, publicKey := writeEncryptedTestKey(t)
	addr, stop := startEncryptedKeySFTPServer(t, root, publicKey)
	defer stop()
	secrets := sshprov.NewMemorySecretStore()

	ctx := context.Background()
	p := sshprov.New(passphraseTestConfig(t, addr, keyPath, secrets))
	err := p.Connect(ctx)
	var required *sshprov.KeyPassphraseRequiredError
	if !errors.As(err, &required) {
		t.Fatalf("expected KeyPassphraseRequiredError, got %v", err)
	}
	if required.KeyPath != keyPath {
		t.Fatalf("required error lost key path: %+v", required)
	}

	wrong := sshprov.New(passphraseTestConfig(t, addr, keyPath, secrets))
	wrong.SetSessionPassphrase("not the passphrase")
	err = wrong.Connect(ctx)
	var invalid *sshprov.KeyPassphraseInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected KeyPassphraseInvalidError, got %v", err)
	}
	_ = wrong.Close()

	if err := secrets.Set(sshprov.KeyPassphraseService, sshprov.SecretNameForKey(keyPath), testKeyPassphrase); err != nil {
		t.Fatal(err)
	}
	saved := sshprov.New(passphraseTestConfig(t, addr, keyPath, secrets))
	defer saved.Close()
	if err := saved.Connect(ctx); err != nil {
		t.Fatalf("connect with saved passphrase: %v", err)
	}
	if entries, err := saved.ListDir(ctx, root); err != nil || len(entries) != 0 {
		t.Fatalf("list through encrypted key: %+v err=%v", entries, err)
	}

	session := sshprov.New(passphraseTestConfig(t, addr, keyPath, nil))
	defer session.Close()
	session.SetSessionPassphrase(testKeyPassphrase)
	if err := session.Connect(ctx); err != nil {
		t.Fatalf("connect with session passphrase: %v", err)
	}
}

func TestEncryptedKeySessionPassphraseDoesNotPersist(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	root := t.TempDir()
	keyPath, publicKey := writeEncryptedTestKey(t)
	addr, stop := startEncryptedKeySFTPServer(t, root, publicKey)
	defer stop()
	secrets := sshprov.NewMemorySecretStore()

	p := sshprov.New(passphraseTestConfig(t, addr, keyPath, secrets))
	p.SetSessionPassphrase(testKeyPassphrase)
	if err := p.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Get(sshprov.KeyPassphraseService, sshprov.SecretNameForKey(keyPath)); !errors.Is(err, sshprov.ErrSecretNotFound) {
		t.Fatalf("session passphrase must not be stored automatically, got %v", err)
	}
	if got := p.Config().KeyPassphrase; got != "" {
		t.Fatalf("Config() must not expose the passphrase, got %q", got)
	}
	if got := p.SessionPassphrase(); got != testKeyPassphrase {
		t.Fatalf("SessionPassphrase() = %q, want the in-memory passphrase", got)
	}
}

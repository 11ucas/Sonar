//go:build e2e

package e2e_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// TestE2ESSHHostKeyTOFUAndRotation exercises the real provider + engine
// boundary: unknown key, trust, reconnect, server key rotation, replace, and a
// successful listing. It is part of the three-platform lightweight E2E gate.
func TestE2ESSHHostKeyTOFUAndRotation(t *testing.T) {
	ctx := context.Background()
	remoteRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(remoteRoot, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	addr, setHostKey, stop := startE2ESSHServer(t, remoteRoot)
	defer stop()

	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	remoteDir := sftpVirtualPath(remoteRoot)
	sshCfg := sshprov.Config{
		Name:           "e2e-tofu",
		Addr:           addr,
		User:           "sonar",
		Password:       "SI_SECRET_PASSWORD_E2ETOFU",
		RootDir:        remoteDir,
		KnownHostsPath: knownHosts,
	}

	_, err = eng.AddSSHHost(ctx, sshCfg)
	var unknown *sshprov.HostKeyUnknownError
	if !errors.As(err, &unknown) {
		t.Fatalf("first contact must surface HostKeyUnknownError, got %v", err)
	}
	if err := eng.TrustSSHHostKey(unknown.KnownHostsPath, unknown.Addr, unknown.AuthorizedKeyLine); err != nil {
		t.Fatal(err)
	}
	host, err := eng.AddSSHHost(ctx, sshCfg)
	if err != nil {
		t.Fatalf("trusted add failed: %v", err)
	}
	entries, err := host.ListDir(ctx, remoteDir)
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("trusted listing failed: entries=%+v err=%v", entries, err)
	}
	hostID := host.HostID()
	if err := host.Close(); err != nil {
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
	setHostKey(newSigner)

	rotated := sshprov.New(sshCfg)
	err = rotated.Connect(ctx)
	_ = rotated.Close()
	var mismatch *sshprov.HostKeyMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("rotation must surface HostKeyMismatchError, got %v", err)
	}
	if err := eng.ReplaceSSHHostKey(mismatch.KnownHostsPath, mismatch.Addr, mismatch.AuthorizedKeyLine); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.UpdateSSHHost(ctx, hostID, sshCfg, engine.SecretKeep); err != nil {
		t.Fatalf("replace + reconnect failed: %v", err)
	}
}

// sftpVirtualPath converts a native server root into the absolute POSIX-style
// path the SFTP protocol exposes. On Windows, pkg/sftp maps "/C:/dir" to
// "C:\dir"; a bare "C:/dir" would instead be treated as relative to workDir.
func sftpVirtualPath(native string) string {
	virtual := filepath.ToSlash(native)
	if runtime.GOOS == "windows" && !path.IsAbs(virtual) {
		virtual = "/" + strings.TrimLeft(virtual, "/")
	}
	return path.Clean(virtual)
}

func startE2ESSHServer(t *testing.T, root string) (string, func(ssh.Signer), func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	hostSigners := []ssh.Signer{signer}
	configFor := func() *ssh.ServerConfig {
		cfg := &ssh.ServerConfig{
			PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
				if c.User() == "sonar" && string(pass) == "SI_SECRET_PASSWORD_E2ETOFU" {
					return &ssh.Permissions{}, nil
				}
				return nil, os.ErrPermission
			},
		}
		for _, s := range hostSigners {
			cfg.AddHostKey(s)
		}
		return cfg
	}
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
				_, chans, reqs, err := ssh.NewServerConn(c, configFor())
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
					server, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(root))
					if err != nil {
						_ = ch.Close()
						continue
					}
					_ = server.Serve()
					_ = server.Close()
				}
			}(conn)
		}
	}()
	setKey := func(s ssh.Signer) {
		hostSigners = []ssh.Signer{s}
	}
	return ln.Addr().String(), setKey, func() { _ = ln.Close() }
}

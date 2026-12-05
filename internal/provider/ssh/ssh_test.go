package sshprov_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func startInProcessSFTPServer(t *testing.T, rootDir, wantUser, wantPass string) (string, func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == wantUser && string(pass) == wantPass {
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
			go func(c net.Conn) {
				defer c.Close()
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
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

	return ln.Addr().String(), func() { _ = ln.Close() }
}

func TestSSHProviderZeroInstallOperations(t *testing.T) {
	root := t.TempDir()
	sample := filepath.Join(root, "deploy.yaml")
	if err := os.WriteFile(sample, []byte("service: sonar\nreplicas: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	addr, stop := startInProcessSFTPServer(t, root, "sonar", "secret-pass")
	defer stop()

	ctx := context.Background()
	p := sshprov.New(sshprov.Config{
		Name:     "prod-ssh",
		Addr:     addr,
		User:     "sonar",
		Password: "secret-pass",
		RootDir:  root,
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
	entries, err := p.ListDir(ctx, root)
	if err != nil || len(entries) != 1 || entries[0].Name != "deploy.yaml" {
		t.Fatalf("unexpected SSH ListDir: %+v err=%v", entries, err)
	}

	// Ranged OpenRead (streaming preview support!)
	rc, total, err := p.OpenRead(ctx, sample, provider.ReadRange{Offset: 9, Length: 5})
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(rc)
	rc.Close()
	if string(part) != "sonar" || total == 0 {
		t.Fatalf("expected range 'sonar', got %q total=%d", string(part), total)
	}

	// Mkdir + WriteFile + Rename + DeletePermanent
	subDir := filepath.Join(root, "configs")
	if err := p.Mkdir(ctx, subDir); err != nil {
		t.Fatal(err)
	}
	newFile := filepath.Join(subDir, "app.toml")
	if err := p.WriteFile(ctx, newFile, strings.NewReader("port = 9842\n"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(subDir, "sonar.toml")
	if err := p.Rename(ctx, newFile, renamed); err != nil {
		t.Fatal(err)
	}
	if st, err := p.Stat(ctx, renamed); err != nil || st.Name != "sonar.toml" {
		t.Fatalf("expected renamed file sonar.toml, got %+v err=%v", st, err)
	}
	if err := p.DeletePermanent(ctx, subDir); err != nil {
		t.Fatal(err)
	}
}

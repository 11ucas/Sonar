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
	"strconv"
	"sync"
	"testing"

	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"golang.org/x/crypto/ssh"
)

// startForwardingSSHServer starts an SSH server that only forwards TCP
// channels, which is enough to act as a ProxyJump bastion.
func startForwardingSSHServer(t *testing.T, wantUser, wantPass string) (string, *rotatingSSHServer, func()) {
	t.Helper()
	hostSigner := mustEd25519Signer(t)
	srv := &rotatingSSHServer{rootDir: t.TempDir()}
	srv.setKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer c.Close()
				_, chans, reqs, err := ssh.NewServerConn(c, srv.serverConfig(wantUser, wantPass))
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for newChan := range chans {
					if newChan.ChannelType() != "direct-tcpip" {
						_ = newChan.Reject(ssh.UnknownChannelType, "forwarding only")
						continue
					}
					var target struct {
						Host       string
						Port       uint32
						OriginHost string
						OriginPort uint32
					}
					if err := ssh.Unmarshal(newChan.ExtraData(), &target); err != nil {
						_ = newChan.Reject(ssh.ConnectionFailed, "bad target")
						continue
					}
					upstream, err := net.Dial("tcp", net.JoinHostPort(target.Host, strconv.FormatUint(uint64(target.Port), 10)))
					if err != nil {
						_ = newChan.Reject(ssh.ConnectionFailed, err.Error())
						continue
					}
					downstream, downReqs, err := newChan.Accept()
					if err != nil {
						upstream.Close()
						continue
					}
					go ssh.DiscardRequests(downReqs)
					go func() {
						_, _ = io.Copy(upstream, downstream)
						_ = upstream.Close()
					}()
					_, _ = io.Copy(downstream, upstream)
					_ = downstream.Close()
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), srv, func() {
		_ = ln.Close()
		wg.Wait()
	}
}

func mustEd25519Signer(t *testing.T) ssh.Signer {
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

func proxyJumpTestConfig(addr, jump, knownHosts, root string) sshprov.Config {
	return sshprov.Config{
		Name:           "through-jump",
		Addr:           addr,
		User:           "sonar",
		Password:       "SI_SECRET_PASSWORD_JUMPTEST",
		ProxyJump:      jump,
		RootDir:        root,
		KnownHostsPath: knownHosts,
	}
}

func TestProxyJumpSingleHopListsDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "through-jump.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetAddr, _, stopTarget := startRotatingSFTPServer(t, root, "sonar", "SI_SECRET_PASSWORD_JUMPTEST")
	defer stopTarget()
	jumpAddr, _, stopJump := startForwardingSSHServer(t, "sonar", "SI_SECRET_PASSWORD_JUMPTEST")
	defer stopJump()

	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	p := sshprov.New(proxyJumpTestConfig(targetAddr, "sonar@"+jumpAddr, knownHosts, root))
	defer p.Close()

	ctx := context.Background()
	err := p.Connect(ctx)
	var unknown *sshprov.HostKeyUnknownError
	if !errors.As(err, &unknown) {
		t.Fatalf("first hop should challenge the jump host key, got %v", err)
	}
	jumpHost, _, _ := net.SplitHostPort(jumpAddr)
	if unknown.Host != jumpHost && unknown.Host != jumpAddr {
		t.Fatalf("challenge should identify jump %q, got %+v", jumpAddr, unknown)
	}

	trustUnknown := func(err error) {
		t.Helper()
		var next *sshprov.HostKeyUnknownError
		if !errors.As(err, &next) {
			t.Fatalf("expected another unknown host key, got %v", err)
		}
		key, parseErr := sshprov.ParseAuthorizedKeyLine(next.AuthorizedKeyLine)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		target := next.Addr
		if target == "" {
			target = next.Host
		}
		if err := sshprov.TrustHostKey(knownHosts, target, key); err != nil {
			t.Fatal(err)
		}
	}
	trustUnknown(err)
	err = p.Connect(ctx)
	if err != nil {
		trustUnknown(err)
		if err := p.Connect(ctx); err != nil {
			t.Fatalf("connect after trusting jump and target: %v", err)
		}
	}
	entries, err := p.ListDir(ctx, root)
	if err != nil || len(entries) != 1 || entries[0].Name != "through-jump.txt" {
		t.Fatalf("unexpected directory through jump: %+v err=%v", entries, err)
	}
	if p.JumpConnectionCount() != 1 {
		t.Fatalf("expected one live jump connection, got %d", p.JumpConnectionCount())
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if p.JumpConnectionCount() != 0 {
		t.Fatalf("Close leaked %d jump connections", p.JumpConnectionCount())
	}
}

// TestProxyJumpMultiHopFailureReleasesEarlierHops verifies a failed second
// hop rolls back the first connection instead of leaking it.
func TestProxyJumpMultiHopFailureReleasesEarlierHops(t *testing.T) {
	root := t.TempDir()
	jumpAddr, _, stopJump := startForwardingSSHServer(t, "sonar", "SI_SECRET_PASSWORD_JUMPTEST")
	defer stopJump()

	firstJump, _, stopFirst := startForwardingSSHServer(t, "sonar", "SI_SECRET_PASSWORD_JUMPTEST")
	defer stopFirst()

	// Point the inner hop at a closed port so the second Dial fails.
	deadListen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := deadListen.Addr().String()
	_ = deadListen.Close()

	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	cfg := proxyJumpTestConfig("127.0.0.1:1", "sonar@"+jumpAddr+","+"sonar@"+deadAddr, knownHosts, root)
	cfg.HostKeyCallback = func(string, net.Addr, ssh.PublicKey) error { return nil }
	p := sshprov.New(cfg)
	err = p.Connect(context.Background())
	if err == nil {
		t.Fatalf("multi-hop dial to a closed hop must fail, jump1=%s", firstJump)
	}
	if p.JumpConnectionCount() != 0 {
		t.Fatalf("failed dial leaked %d jump connections", p.JumpConnectionCount())
	}
}

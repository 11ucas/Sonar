package sshprov

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type hashTestSSHServer struct {
	ln      net.Listener
	signer  ssh.Signer
	rootDir string
	mode    atomic.Value
	mu      sync.Mutex
	conns   []net.Conn
}

func startHashTestSSHServer(t testing.TB, rootDir string) (string, *hashTestSSHServer) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &hashTestSSHServer{ln: ln, signer: signer, rootDir: rootDir}
	srv.mode.Store("ok")
	t.Cleanup(func() {
		_ = ln.Close()
		srv.mu.Lock()
		for _, c := range srv.conns {
			_ = c.Close()
		}
		srv.mu.Unlock()
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			srv.mu.Lock()
			srv.conns = append(srv.conns, conn)
			srv.mu.Unlock()
			go srv.serveConn(conn)
		}
	}()
	return ln.Addr().String(), srv
}

func (s *hashTestSSHServer) serverConfig() *ssh.ServerConfig {
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "sonar" && string(pass) == "secret" {
				return &ssh.Permissions{}, nil
			}
			return nil, os.ErrPermission
		},
	}
	cfg.AddHostKey(s.signer)
	return cfg
}

func (s *hashTestSSHServer) serveConn(conn net.Conn) {
	defer conn.Close()
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, s.serverConfig())
	if err != nil {
		return
	}
	defer sshConn.Close()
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
		go s.handleSession(ch, chReqs)
	}
}

func (s *hashTestSSHServer) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	for req := range reqs {
		switch req.Type {
		case "subsystem":
			if len(req.Payload) >= 4 && string(req.Payload[4:]) == "sftp" {
				_ = req.Reply(true, nil)
				server, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(s.rootDir))
				if err != nil {
					_ = ch.Close()
					return
				}
				_ = server.Serve()
				_ = server.Close()
				_ = ch.Close()
				return
			}
			_ = req.Reply(false, nil)
		case "exec":
			var payload struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
				_ = req.Reply(false, nil)
				return
			}
			_ = req.Reply(true, nil)
			go s.handleExec(ch, payload.Command)
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

func sendSSHExit(ch ssh.Channel, status uint32) {
	_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{Status: status}))
	_ = ch.Close()
}

func (s *hashTestSSHServer) handleExec(ch ssh.Channel, command string) {
	mode, _ := s.mode.Load().(string)
	switch mode {
	case "hang":
		time.Sleep(2 * time.Second)
		sendSSHExit(ch, 1)
		return
	case "unavailable":
		_, _ = ch.Stderr().Write([]byte("sha256sum: not found\n"))
		sendSSHExit(ch, 127)
		return
	}
	if strings.HasPrefix(command, "set -- ") {
		end := strings.Index(command, "; i=0;")
		if end > len("set -- ") {
			paths := parseHashTestScriptPaths(command[len("set -- "):end])
			var out strings.Builder
			for i, p := range paths {
				data, err := os.ReadFile(p)
				if err != nil {
					fmt.Fprintf(&out, "%d\t!\n", i)
					continue
				}
				sum := sha256.Sum256(data)
				fmt.Fprintf(&out, "%d\t%s\n", i, hex.EncodeToString(sum[:]))
			}
			_, _ = ch.Write([]byte(out.String()))
		}
	}
	sendSSHExit(ch, 0)
}

func parseHashTestScriptPaths(raw string) []string {
	var out []string
	for i := 0; i < len(raw); {
		if raw[i] == ' ' || raw[i] == '\t' {
			i++
			continue
		}
		if raw[i] != '\'' {
			i++
			continue
		}
		i++
		var b strings.Builder
		for i < len(raw) {
			if raw[i] == '\'' {
				if i+3 < len(raw) && raw[i+1] == '\\' && raw[i+2] == '\'' && raw[i+3] == '\'' {
					b.WriteByte('\'')
					i += 4
					continue
				}
				i++
				break
			}
			b.WriteByte(raw[i])
			i++
		}
		out = append(out, b.String())
	}
	return out
}

func remoteHashTestPath(t testing.TB, path string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return filepath.ToSlash(path)
	}
	return path
}

func TestSSHHashStrongAndBatch(t *testing.T) {
	root := t.TempDir()
	fileA := filepath.Join(root, "a.txt")
	fileB := filepath.Join(root, "b.txt")
	if err := os.WriteFile(fileA, []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	addr, srv := startHashTestSSHServer(t, root)
	p := New(Config{
		Name: "hash-ssh", Addr: addr, User: "sonar", Password: "secret",
		RootDir: remoteHashTestPath(t, root), HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	defer p.Close()
	if err := p.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv.mode.Store("ok")
	remoteA := remoteHashTestPath(t, fileA)
	remoteB := remoteHashTestPath(t, fileB)

	res, err := p.Hash(context.Background(), remoteA)
	if err != nil {
		t.Fatal(err)
	}
	sumA := sha256.Sum256([]byte("alpha"))
	if !res.Strong() || res.Algorithm != provider.HashAlgorithmSHA256 || res.Digest != hex.EncodeToString(sumA[:]) ||
		res.Size != 5 || res.Confidence != provider.HashConfidenceStrong {
		t.Fatalf("unexpected SSH hash result: %+v", res)
	}

	batch, err := p.HashMany(context.Background(), []string{remoteA, remoteB})
	if err != nil {
		t.Fatal(err)
	}
	sumB := sha256.Sum256([]byte("beta"))
	if got := batch[remoteA]; got.Digest != hex.EncodeToString(sumA[:]) || !got.Strong() {
		t.Fatalf("batch A = %+v", got)
	}
	if got := batch[remoteB]; got.Digest != hex.EncodeToString(sumB[:]) || !got.Strong() {
		t.Fatalf("batch B = %+v", got)
	}

	// Missing files fail instead of silently returning weak comparison data.
	if _, err := p.Hash(context.Background(), remoteHashTestPath(t, filepath.Join(root, "missing"))); err == nil {
		t.Fatal("expected error for missing remote file")
	}
}

func TestSSHHashUnavailableFallsBackWeak(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "fallback.txt")
	if err := os.WriteFile(file, []byte("fallback-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	addr, srv := startHashTestSSHServer(t, root)
	p := New(Config{
		Name: "hash-ssh", Addr: addr, User: "sonar", Password: "secret",
		RootDir: remoteHashTestPath(t, root), HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	defer p.Close()
	if err := p.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv.mode.Store("unavailable")
	remoteFile := remoteHashTestPath(t, file)
	res, err := p.Hash(context.Background(), remoteFile)
	if err != nil {
		t.Fatal(err)
	}
	st, err := p.Stat(context.Background(), remoteFile)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Weak() || res.Algorithm != provider.HashAlgorithmSizeMtime || res.Confidence != provider.HashConfidenceWeak ||
		res.Size != st.Size || !res.ModTime.Equal(st.ModTime) || !strings.Contains(res.Reason, "sha256sum unavailable") {
		t.Fatalf("unexpected weak SSH fallback: %+v (stat=%+v)", res, st)
	}
}

func TestSSHHashTimeoutPropagates(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "slow.txt")
	if err := os.WriteFile(file, []byte("slow"), 0o644); err != nil {
		t.Fatal(err)
	}
	addr, srv := startHashTestSSHServer(t, root)
	p := New(Config{
		Name: "hash-ssh", Addr: addr, User: "sonar", Password: "secret",
		RootDir: remoteHashTestPath(t, root), HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	defer p.Close()
	if err := p.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv.mode.Store("hang")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, err := p.Hash(ctx, remoteHashTestPath(t, file))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
}

func TestParseRemoteHashOutput(t *testing.T) {
	valid := strings.Repeat("a", 64)
	valid2 := strings.Repeat("B", 64)
	out := []byte("0\t" + valid + "\n1\t!\n2\t\\" + valid2 + "\n3\tnot-a-digest\nbad-line\n")
	got := parseRemoteHashOutput(out)
	if got[0] != valid || got[2] != strings.ToLower(valid2) {
		t.Fatalf("parsed digests = %+v", got)
	}
	if _, ok := got[1]; ok {
		t.Fatal("failed digest line must not be parsed")
	}
	if _, ok := got[3]; ok {
		t.Fatal("malformed digest must not be parsed")
	}
	if _, ok := got[99]; ok {
		t.Fatal("missing index must not be parsed")
	}

	script := buildRemoteHashScript([]string{"/tmp/a file", "/tmp/o'brien"})
	if !strings.Contains(script, "sha256sum") || !strings.Contains(script, "shasum") || !strings.Contains(script, "-a 256") {
		t.Fatalf("hash script missing remote command fallbacks: %s", script)
	}
	if !strings.Contains(script, "'/tmp/o'\\''brien'") {
		t.Fatalf("hash script did not shell-quote path: %s", script)
	}
}

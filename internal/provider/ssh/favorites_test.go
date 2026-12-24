package sshprov

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func remoteTestPath(t *testing.T, p string) string {
	t.Helper()
	if len(p) >= 3 && p[1] == ':' && (p[2] == '/' || p[2] == '\\') {
		return "/" + p[:1] + ":" + filepath.ToSlash(p[2:])
	}
	return filepath.ToSlash(p)
}

func remoteJoin(t *testing.T, dir, name string) string {
	t.Helper()
	return path.Join(remoteTestPath(t, dir), name)
}

func startProbeSFTPServer(t *testing.T, rootDir, remoteOS string, allowExec bool) (string, func()) {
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
			if c.User() == "sonar" && string(pass) == "secret-pass" {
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
					go func(ch ssh.Channel, reqs <-chan *ssh.Request) {
						for req := range reqs {
							switch req.Type {
							case "exec":
								if !allowExec {
									_ = req.Reply(false, nil)
									continue
								}
								_ = req.Reply(true, nil)
								_, _ = ch.Write([]byte(remoteOS + "|1\n"))
								_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
								_ = ch.Close()
								return
							case "subsystem":
								if len(req.Payload) < 4 || string(req.Payload[4:]) != "sftp" {
									_ = req.Reply(false, nil)
									continue
								}
								_ = req.Reply(true, nil)
								srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(rootDir))
								if err != nil {
									_ = ch.Close()
									return
								}
								_ = srv.Serve()
								_ = srv.Close()
								return
							default:
								_ = req.Reply(false, nil)
							}
						}
					}(ch, chReqs)
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), func() { _ = ln.Close() }
}

func mustMkdirAll(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSSHDefaultFavoriteCandidates(t *testing.T) {
	darwin := sshDefaultFavoriteCandidates("darwin", "/Users/alice", false, nil)
	wantDarwin := []struct{ kind, path string }{
		{favorites.KindHome, "/Users/alice"},
		{favorites.KindDesktop, "/Users/alice/Desktop"},
		{favorites.KindDownloads, "/Users/alice/Downloads"},
		{favorites.KindDocuments, "/Users/alice/Documents"},
		{favorites.KindApplications, "/Applications"},
		{favorites.KindProjects, "/Users/alice/projects"},
		{favorites.KindProjects, "/Users/alice/Projects"},
	}
	if len(darwin) != len(wantDarwin) {
		t.Fatalf("darwin candidates = %+v", darwin)
	}
	for i, want := range wantDarwin {
		if darwin[i].Kind != want.kind || darwin[i].Path != want.path {
			t.Fatalf("darwin candidate[%d] = %+v, want %+v", i, darwin[i], want)
		}
	}

	darwinCustom := sshDefaultFavoriteCandidates("darwin", "/srv/app", true, nil)
	for _, cand := range darwinCustom {
		if cand.Kind == favorites.KindApplications {
			t.Fatalf("custom root must not probe /Applications: %+v", darwinCustom)
		}
	}
	if len(darwinCustom) != 6 || darwinCustom[0].Path != "/srv/app" {
		t.Fatalf("unexpected custom root darwin candidates: %+v", darwinCustom)
	}

	xdg := map[string]string{
		"XDG_DESKTOP_DIR":   "/home/ops/桌面",
		"XDG_DOCUMENTS_DIR": "/home/ops/MyDocs",
	}
	linux := sshDefaultFavoriteCandidates("linux", "/home/ops", false, xdg)
	if len(linux) != 7 {
		t.Fatalf("linux candidates = %+v", linux)
	}
	if linux[1].Path != "/home/ops/桌面" || linux[3].Path != "/home/ops/MyDocs" || linux[2].Path != "/home/ops/Downloads" {
		t.Fatalf("linux XDG candidates not resolved correctly: %+v", linux)
	}
	linuxCustom := sshDefaultFavoriteCandidates("linux", "/srv/app", true, xdg)
	if len(linuxCustom) != 7 || linuxCustom[1].Path != "/srv/app/Desktop" || linuxCustom[3].Path != "/srv/app/Documents" {
		t.Fatalf("custom root should ignore XDG dirs: %+v", linuxCustom)
	}
}

func TestSSHProbeDefaultFavoritesLinuxXDGAndFiltering(t *testing.T) {
	root := t.TempDir()
	remoteRoot := remoteTestPath(t, root)
	mustMkdirAll(t,
		filepath.Join(root, "Desktop"),
		filepath.Join(root, "MyDocs"),
		filepath.Join(root, "Pictures"),
		filepath.Join(root, ".config"),
	)
	if err := os.WriteFile(filepath.Join(root, "Downloads"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	xdg := "XDG_DESKTOP_DIR=\"$HOME/Desktop\"\n" +
		"XDG_DOWNLOAD_DIR=\"$HOME/Downloads\"\n" +
		"XDG_DOCUMENTS_DIR=\"$HOME/MyDocs\"\n" +
		"XDG_PICTURES_DIR=\"$HOME/Pictures\"\n"
	if err := os.WriteFile(filepath.Join(root, ".config", "user-dirs.dirs"), []byte(xdg), 0o600); err != nil {
		t.Fatal(err)
	}

	addr, stop := startProbeSFTPServer(t, root, "Linux", true)
	defer stop()
	ctx := context.Background()
	knownHosts, insecureKey := insecureTestHostKey(t)
	p := New(Config{
		Name:            "prod",
		Addr:            addr,
		User:            "sonar",
		Password:        "secret-pass",
		RootDir:         remoteRoot,
		KnownHostsPath:  knownHosts,
		HostKeyCallback: insecureKey,
	})
	defer p.Close()
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if p.HostOS() != "linux" || p.Config().HostOS != "linux" {
		t.Fatalf("detected host OS = %q / config %q, want linux", p.HostOS(), p.Config().HostOS)
	}
	if New(p.Config()).HostOS() != "linux" {
		t.Fatal("restored SSH provider lost persisted HostOS")
	}
	if p.ConnectionGeneration() == 0 {
		t.Fatal("expected nonzero connection generation after connect")
	}
	favs, err := p.ProbeDefaultFavorites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []provider.Favorite{
		{Kind: favorites.KindHome, Label: "Home", Path: remoteRoot},
		{Kind: favorites.KindDesktop, Label: "Desktop", Path: remoteJoin(t, remoteRoot, "Desktop")},
		{Kind: favorites.KindDocuments, Label: "Documents", Path: remoteJoin(t, remoteRoot, "MyDocs")},
		{Kind: favorites.KindPictures, Label: "Pictures", Path: remoteJoin(t, remoteRoot, "Pictures")},
	}
	if len(favs) != len(want) {
		t.Fatalf("probed favorites = %+v, want %+v", favs, want)
	}
	for i := range want {
		if favs[i] != want[i] {
			t.Fatalf("probed favorite[%d] = %+v, want %+v", i, favs[i], want[i])
		}
	}

	// Reconnecting advances the connection generation so callers can retry failed probes.
	gen := p.ConnectionGeneration()
	_ = p.Close()
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if p.ConnectionGeneration() <= gen {
		t.Fatalf("expected connection generation to advance, got %d -> %d", gen, p.ConnectionGeneration())
	}
}

func TestSSHProbeDefaultFavoritesCustomRoot(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "app")
	remoteSub := remoteTestPath(t, sub)
	mustMkdirAll(t,
		filepath.Join(root, "OutsideDocs"),
		filepath.Join(root, ".config"),
		filepath.Join(sub, "Desktop"),
		filepath.Join(sub, "Documents"),
	)
	if err := os.WriteFile(filepath.Join(root, ".config", "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/OutsideDocs\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr, stop := startProbeSFTPServer(t, root, "Linux", true)
	defer stop()
	ctx := context.Background()
	knownHosts, insecureKey := insecureTestHostKey(t)
	p := New(Config{
		Name:            "custom-root",
		Addr:            addr,
		User:            "sonar",
		Password:        "secret-pass",
		RootDir:         remoteSub,
		KnownHostsPath:  knownHosts,
		HostKeyCallback: insecureKey,
	})
	defer p.Close()
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	favs, err := p.ProbeDefaultFavorites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []provider.Favorite{
		{Kind: favorites.KindHome, Label: "Home", Path: remoteSub},
		{Kind: favorites.KindDesktop, Label: "Desktop", Path: remoteJoin(t, remoteSub, "Desktop")},
		{Kind: favorites.KindDocuments, Label: "Documents", Path: remoteJoin(t, remoteSub, "Documents")},
	}
	if len(favs) != len(want) {
		t.Fatalf("custom root probed favorites = %+v, want %+v", favs, want)
	}
	for i := range want {
		if favs[i] != want[i] {
			t.Fatalf("custom root favorite[%d] = %+v, want %+v", i, favs[i], want[i])
		}
	}
}

func TestSSHProbeDefaultFavoritesDarwinCustomRootOmitsApplications(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "app")
	remoteSub := remoteTestPath(t, sub)
	mustMkdirAll(t,
		filepath.Join(root, ".config"),
		filepath.Join(sub, "Desktop"),
		filepath.Join(sub, "Documents"),
	)
	addr, stop := startProbeSFTPServer(t, root, "Darwin", true)
	defer stop()
	ctx := context.Background()
	knownHosts, insecureKey := insecureTestHostKey(t)
	p := New(Config{
		Name:            "mac-root",
		Addr:            addr,
		User:            "sonar",
		Password:        "secret-pass",
		RootDir:         remoteSub,
		KnownHostsPath:  knownHosts,
		HostKeyCallback: insecureKey,
	})
	defer p.Close()
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	favs, err := p.ProbeDefaultFavorites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(favs) != 3 {
		t.Fatalf("custom root darwin favorites = %+v", favs)
	}
	for _, fav := range favs {
		if fav.Kind == favorites.KindApplications || fav.Path == "/Applications" {
			t.Fatalf("custom root must not include /Applications: %+v", favs)
		}
	}
	if favs[0].Path != remoteSub || favs[1].Path != remoteJoin(t, remoteSub, "Desktop") || favs[2].Path != remoteJoin(t, remoteSub, "Documents") {
		t.Fatalf("unexpected custom root darwin favorites: %+v", favs)
	}
}

func TestSSHProbeDefaultFavoritesUnsupportedOS(t *testing.T) {
	root := t.TempDir()
	addr, stop := startProbeSFTPServer(t, root, "FreeBSD", true)
	defer stop()
	ctx := context.Background()
	knownHosts, insecureKey := insecureTestHostKey(t)
	p := New(Config{
		Name:            "bsd",
		Addr:            addr,
		User:            "sonar",
		Password:        "secret-pass",
		RootDir:         root,
		KnownHostsPath:  knownHosts,
		HostKeyCallback: insecureKey,
	})
	defer p.Close()
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if p.HostOS() != "freebsd" {
		t.Fatalf("HostOS = %q, want freebsd", p.HostOS())
	}
	if _, err := p.ProbeDefaultFavorites(ctx); err == nil {
		t.Fatal("expected probe error for unsupported remote OS")
	}
}

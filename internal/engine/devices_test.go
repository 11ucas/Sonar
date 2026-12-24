package engine

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/provider/remote"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/pkg/sftp"
	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
)

func newDeviceTestEngine(t *testing.T) (*Engine, *store.Store) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	registry := provider.NewRegistry()
	registry.Register(local.New(nil))
	eng := &Engine{
		Store:    st,
		Registry: registry,
		Search:   search.New(st),
	}
	t.Cleanup(func() { _ = st.Close() })
	return eng, st
}

func newDeviceS3Server(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<ListBucketResult/>")
	}))
	t.Cleanup(server.Close)
	return server
}

func TestListHostDevicesIncludesPersistedOfflineAndSessionS3(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	server := newDeviceS3Server(t)
	ctx := context.Background()

	persisted, sessionOnly, err := eng.AddS3(ctx, s3prov.Config{
		Name:      "zulu-bucket",
		Bucket:    "zulu",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "access", SecretKey: "secret"})
	if err != nil || sessionOnly {
		t.Fatalf("add persisted S3: session=%v err=%v", sessionOnly, err)
	}

	daemonCfg, _ := json.Marshal(remote.DaemonConfig{
		HostID:      "daemon-alpha",
		Name:        "alpha-nas",
		Endpoint:    "127.0.0.1:9842",
		Fingerprint: "fingerprint",
	})
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID:         "daemon-alpha",
		Name:       "alpha-nas",
		Kind:       "daemon",
		Endpoint:   "127.0.0.1:9842",
		ConfigJSON: string(daemonCfg),
	}); err != nil {
		t.Fatal(err)
	}

	keyring.MockInitWithError(errors.New("keychain unavailable"))
	session, sessionOnly, err := eng.AddS3(ctx, s3prov.Config{
		Name:      "beta-bucket",
		Bucket:    "beta",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "session-access", SecretKey: "session-secret"})
	if err != nil || !sessionOnly {
		t.Fatalf("add session S3: session=%v err=%v", sessionOnly, err)
	}
	missingCredentialCfg, _ := json.Marshal(s3prov.Config{
		ID:     "s3-missing-credentials",
		Name:   "missing-bucket",
		Bucket: "missing",
		Region: "us-east-1",
		Manual: true,
	})
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID:         "s3-missing-credentials",
		Name:       "missing-bucket",
		Kind:       "s3",
		ConfigJSON: string(missingCredentialCfg),
	}); err != nil {
		t.Fatal(err)
	}

	devices, err := eng.ListHostDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 5 {
		t.Fatalf("expected local + four remote devices, got %+v", devices)
	}
	if devices[0].ID != provider.LocalHostID || devices[0].Editable {
		t.Fatalf("expected read-only local device first, got %+v", devices[0])
	}
	if devices[1].ID != "daemon-alpha" || devices[1].Persisted == false || devices[1].Online {
		t.Fatalf("expected persisted offline daemon second, got %+v", devices[1])
	}
	var foundPersisted, foundSession, foundMissingCredentials bool
	for _, device := range devices {
		switch device.ID {
		case persisted.HostID():
			foundPersisted = device.Persisted && !device.SessionOnly
		case session.HostID():
			foundSession = device.SessionOnly && !device.Persisted
		case "s3-missing-credentials":
			foundMissingCredentials = device.Persisted && !device.SessionOnly && device.NeedsCredentials
		}
	}
	if !foundPersisted || !foundSession || !foundMissingCredentials {
		t.Fatalf("expected persisted and session-only S3 states, got %+v", devices)
	}
}

func TestListHostDevicesDetectsMissingManualS3Credentials(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	ctx := context.Background()
	availableCfg, _ := json.Marshal(s3prov.Config{
		ID: "s3-available", Name: "available", Bucket: "available", Region: "us-east-1", Manual: true,
	})
	missingCfg, _ := json.Marshal(s3prov.Config{
		ID: "s3-missing", Name: "missing", Bucket: "missing", Region: "us-east-1", Manual: true,
	})
	for _, host := range []store.HostRecord{
		{ID: "s3-available", Name: "available", Kind: "s3", ConfigJSON: string(availableCfg)},
		{ID: "s3-missing", Name: "missing", Kind: "s3", ConfigJSON: string(missingCfg)},
	} {
		if err := st.UpsertHost(ctx, host); err != nil {
			t.Fatal(err)
		}
	}
	value, _ := json.Marshal(s3prov.Credentials{AccessKey: "access", SecretKey: "secret"})
	if err := keyring.Set(s3CredentialService, "s3-available", string(value)); err != nil {
		t.Fatal(err)
	}

	devices, err := eng.ListHostDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	states := make(map[provider.HostID]HostDevice, len(devices))
	for _, device := range devices {
		states[device.ID] = device
	}
	if available := states["s3-available"]; available.NeedsCredentials || available.Online {
		t.Fatalf("expected stored credentials to satisfy an offline S3 host, got %+v", available)
	}
	if missing := states["s3-missing"]; !missing.NeedsCredentials || missing.Online {
		t.Fatalf("expected missing credentials on an offline S3 host, got %+v", missing)
	}
}

func TestUpdateS3HostPreservesIDAndCredentials(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	server := newDeviceS3Server(t)
	ctx := context.Background()
	t.Setenv("AWS_ACCESS_KEY_ID", "profile-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "profile-secret")

	var changes []HostChange
	unsubscribe := eng.AddOnHostChange(func(change HostChange) {
		changes = append(changes, change)
	})
	defer unsubscribe()

	original := s3prov.Config{
		Name:      "photos",
		Bucket:    "photos-bucket",
		Prefix:    "photos/",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}
	p, session, err := eng.AddS3(ctx, original, &s3prov.Credentials{AccessKey: "old-access", SecretKey: "old-secret"})
	if err != nil || session {
		t.Fatalf("add S3: session=%v err=%v", session, err)
	}
	hostID := p.HostID()

	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	if state.S3 == nil || !state.HasS3Credentials {
		t.Fatalf("expected S3 edit state with saved credentials, got %+v", state)
	}

	next := *state.S3
	next.Name = "photos-renamed"
	updated, err := eng.UpdateS3Host(ctx, hostID, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.HostID() != hostID || updated.DisplayName() != "photos-renamed" {
		t.Fatalf("unexpected updated S3 host: %s %s", updated.HostID(), updated.DisplayName())
	}
	if err := st.ReplaceHostSnapshot(ctx, string(hostID), []store.FileRecord{{
		HostID: string(hostID),
		Path:   "/photo.jpg",
		Name:   "photo.jpg",
	}}); err != nil {
		t.Fatal(err)
	}
	if got := st.TotalFiles(ctx, string(hostID)); got != 1 {
		t.Fatalf("expected one snapshot row before update, got %d", got)
	}

	updatedConfig := updated.Config()
	updatedConfig.Name = "photos-new-credentials"
	if _, err := eng.UpdateS3Host(ctx, hostID, updatedConfig, &s3prov.Credentials{
		AccessKey: "new-access",
		SecretKey: "new-secret",
	}); err != nil {
		t.Fatal(err)
	}
	if got := st.TotalFiles(ctx, string(hostID)); got != 1 {
		t.Fatalf("expected snapshot to survive S3 update, got %d rows", got)
	}
	value, err := keyring.Get(s3CredentialService, string(hostID))
	if err != nil || !strings.Contains(value, "new-access") {
		t.Fatalf("expected replacement credentials in keyring, value=%q err=%v", value, err)
	}

	profileConfig := updated.Config()
	profileConfig.Name = "photos-profile"
	profileConfig.Manual = false
	profileConfig.Profile = ""
	profileConfig.Endpoint = server.URL
	profileConfig.PathStyle = true
	if _, err := eng.UpdateS3Host(ctx, hostID, profileConfig, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(s3CredentialService, string(hostID)); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected keyring credential removal, got %v", err)
	}

	if len(changes) < 3 || changes[0].Kind != HostChangeAdded || changes[1].Kind != HostChangeUpdated {
		t.Fatalf("unexpected host change sequence: %+v", changes)
	}
}

func TestUpdateS3HostFailsWithoutPartialSave(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	server := newDeviceS3Server(t)
	ctx := context.Background()
	original := s3prov.Config{
		Name:      "photos",
		Bucket:    "photos-bucket",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}
	host, session, err := eng.AddS3(ctx, original, &s3prov.Credentials{AccessKey: "old-access", SecretKey: "old-secret"})
	if err != nil || session {
		t.Fatalf("add S3: session=%v err=%v", session, err)
	}

	keyring.MockInitWithError(errors.New("keychain unavailable"))
	next := host.Config()
	next.Name = "must-not-save"
	if _, err := eng.UpdateS3Host(ctx, host.HostID(), next, &s3prov.Credentials{
		AccessKey: "new-access",
		SecretKey: "new-secret",
	}); err == nil {
		t.Fatal("expected credential storage failure")
	}

	hosts, err := st.ListHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || hosts[0].Name != "photos" {
		t.Fatalf("expected persisted host to remain unchanged, got %+v", hosts)
	}
	active, ok := eng.Registry.Get(host.HostID())
	if !ok || active.DisplayName() != "photos" {
		t.Fatalf("expected active host to remain unchanged, got %v %v", active, ok)
	}
}

func TestUpdateDaemonHostKeepsPinnedIdentityWhenRenamingOffline(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	identity, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	eng.Identity = identity
	ctx := context.Background()
	recordCfg := remote.DaemonConfig{
		HostID:      "daemon-nas",
		Name:        "old-name",
		Endpoint:    "127.0.0.1:1",
		Fingerprint: "pinned-fingerprint",
		HomeDir:     "/srv/home",
	}
	raw, _ := json.Marshal(recordCfg)
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID:          "daemon-nas",
		Name:        "old-name",
		Kind:        "daemon",
		Endpoint:    recordCfg.Endpoint,
		Fingerprint: recordCfg.Fingerprint,
		ConfigJSON:  string(raw),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceHostSnapshot(ctx, "daemon-nas", []store.FileRecord{{
		HostID: "daemon-nas",
		Path:   "/srv/home/file.txt",
		Name:   "file.txt",
	}}); err != nil {
		t.Fatal(err)
	}

	updated, err := eng.UpdateDaemonHost(ctx, "daemon-nas", "new-name", "127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	if updated.DisplayName() != "new-name" || updated.Config().Fingerprint != "pinned-fingerprint" {
		t.Fatalf("expected rename with pinned fingerprint, got %+v", updated.Config())
	}
	hosts, err := st.ListHosts(ctx)
	if err != nil || len(hosts) != 1 {
		t.Fatalf("hosts=%+v err=%v", hosts, err)
	}
	if hosts[0].ID != "daemon-nas" || hosts[0].Name != "new-name" || hosts[0].Fingerprint != "pinned-fingerprint" {
		t.Fatalf("unexpected persisted daemon: %+v", hosts[0])
	}
	if got := st.TotalFiles(ctx, "daemon-nas"); got != 1 {
		t.Fatalf("expected offline snapshot to survive daemon update, got %d rows", got)
	}
	if _, ok := eng.Registry.Get("daemon-nas"); ok {
		t.Fatal("did not expect an offline rename to register a new online provider")
	}
	devices, err := eng.ListHostDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, device := range devices {
		if device.ID == "daemon-nas" && device.Online {
			t.Fatalf("expected renamed offline daemon to remain offline, got %+v", device)
		}
	}

	if _, err := eng.UpdateDaemonHost(ctx, "daemon-nas", "new-name", "127.0.0.1:2"); err == nil {
		t.Fatal("expected unreachable endpoint edit to fail")
	}
}

func TestUpdateSSHHostKeepsAndClearsSavedPassword(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	root := t.TempDir()
	addr, keyPath, stop := startDeviceSSHServer(t, root)
	defer stop()

	p, err := eng.AddSSHHost(context.Background(), sshprov.Config{
		Name:            "ssh-prod",
		Addr:            addr,
		User:            "sonar",
		KeyPath:         keyPath,
		Password:        "saved-password",
		RootDir:         root,
		KnownHostsPath:  filepath.Join(t.TempDir(), "known_hosts"),
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hostID := p.HostID()

	state, err := eng.GetHostEditState(context.Background(), hostID)
	if err != nil {
		t.Fatal(err)
	}
	if state.SSH == nil || !state.HasSSHPassword || state.SSH.Password != "" {
		t.Fatalf("expected non-echoed saved password state, got %+v", state)
	}
	if err := st.ReplaceHostSnapshot(context.Background(), string(hostID), []store.FileRecord{{
		HostID: string(hostID),
		Path:   "/home/sonar/keep.txt",
		Name:   "keep.txt",
	}}); err != nil {
		t.Fatal(err)
	}
	cfg := *state.SSH
	unreachable := cfg
	unreachable.Addr = "127.0.0.1:1"
	if _, err := eng.UpdateSSHHost(context.Background(), hostID, unreachable, SecretKeep); err == nil {
		t.Fatal("expected unreachable SSH address edit to fail")
	}
	stored := readSSHHostConfig(t, st, hostID)
	if stored.Addr != addr || stored.Name != "ssh-prod" {
		t.Fatalf("expected failed SSH edit to leave config unchanged, got %+v", stored)
	}
	cfg.Name = "ssh-renamed"
	if _, err := eng.UpdateSSHHost(context.Background(), hostID, cfg, SecretKeep); err != nil {
		t.Fatal(err)
	}
	stored = readSSHHostConfig(t, st, hostID)
	if stored.Password != "" || stored.Name != "ssh-renamed" {
		t.Fatalf("expected plaintext password removed from config_json after rename, got %+v", stored)
	}
	value, err := keyring.Get(sshPasswordService, string(hostID))
	if err != nil || value != "saved-password" {
		t.Fatalf("expected password migrated to keychain, value=%q err=%v", value, err)
	}
	if got := st.TotalFiles(context.Background(), string(hostID)); got != 1 {
		t.Fatalf("expected snapshot to survive SSH update, got %d rows", got)
	}

	cfg.Name = "ssh-cleared"
	if _, err := eng.UpdateSSHHost(context.Background(), hostID, cfg, SecretClear); err != nil {
		t.Fatal(err)
	}
	stored = readSSHHostConfig(t, st, hostID)
	if stored.Password != "" || stored.Name != "ssh-cleared" {
		t.Fatalf("expected password cleared after validated edit, got %+v", stored)
	}
}

func TestEngineSSHHostKeyUnknownTrustAndMismatchReplace(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	root := t.TempDir()
	addr, keyPath, setHostKey, stop := startRotatingDeviceSSHServer(t, root)
	defer stop()
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	ctx := context.Background()
	cfg := sshprov.Config{
		Name:           "tofu",
		Addr:           addr,
		User:           "sonar",
		KeyPath:        keyPath,
		RootDir:        root,
		KnownHostsPath: knownHosts,
	}

	_, err := eng.AddSSHHost(ctx, cfg)
	var unknown *sshprov.HostKeyUnknownError
	if !errors.As(err, &unknown) {
		t.Fatalf("AddSSHHost must preserve HostKeyUnknownError, got %v", err)
	}
	if err := eng.TrustSSHHostKey(unknown.KnownHostsPath, unknown.Addr, unknown.AuthorizedKeyLine); err != nil {
		t.Fatal(err)
	}
	host, err := eng.AddSSHHost(ctx, cfg)
	if err != nil {
		t.Fatalf("AddSSHHost after trusting the key failed: %v", err)
	}
	hostID := host.HostID()
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	closed := sshprov.New(cfg)
	closedCfg := closed.Config()
	closedCfg.HostKeyCallback = nil
	closed = sshprov.New(closedCfg)
	eng.Registry.Register(closed)

	_, newPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	newSigner, err := ssh.NewSignerFromKey(newPriv)
	if err != nil {
		t.Fatal(err)
	}
	setHostKey(newSigner)

	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	edit := *state.SSH
	edit.Name = "tofu-renamed"
	edit.RootDir = filepath.Join(root, "edited-root")
	_, err = eng.UpdateSSHHost(ctx, hostID, edit, SecretKeep)
	var mismatch *sshprov.HostKeyMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("UpdateSSHHost must preserve HostKeyMismatchError, got %v", err)
	}
	if mismatch.KnownHostsPath != knownHosts || mismatch.AuthorizedKeyLine == "" {
		t.Fatalf("unexpected mismatch payload: %+v", mismatch)
	}
	if err := eng.ReplaceSSHHostKey(mismatch.KnownHostsPath, mismatch.Addr, mismatch.AuthorizedKeyLine); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.UpdateSSHHost(ctx, hostID, edit, SecretKeep); err != nil {
		t.Fatalf("UpdateSSHHost after replacing the key failed: %v", err)
	}
}

func readSSHHostConfig(t *testing.T, st *store.Store, hostID provider.HostID) sshprov.Config {
	t.Helper()
	hosts, err := st.ListHosts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range hosts {
		if host.ID == string(hostID) {
			var cfg sshprov.Config
			if err := json.Unmarshal([]byte(host.ConfigJSON), &cfg); err != nil {
				t.Fatal(err)
			}
			return cfg
		}
	}
	t.Fatalf("host %s not found", hostID)
	return sshprov.Config{}
}

func startDeviceSSHServer(t *testing.T, root string) (string, string, func()) {
	addr, keyPath, _, stop := startRotatingDeviceSSHServer(t, root)
	return addr, keyPath, stop
}

func startRotatingDeviceSSHServer(t *testing.T, root string) (string, string, func(ssh.Signer), func()) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	var hostMu sync.RWMutex
	hostSigners := []ssh.Signer{hostSigner}
	serverConfig := func() *ssh.ServerConfig {
		cfg := &ssh.ServerConfig{
			PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
				if conn.User() == "sonar" && bytes.Equal(key.Marshal(), allowed.Marshal()) {
					return &ssh.Permissions{}, nil
				}
				return nil, os.ErrPermission
			},
		}
		hostMu.RLock()
		for _, signer := range hostSigners {
			cfg.AddHostKey(signer)
		}
		hostMu.RUnlock()
		return cfg
	}

	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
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
			go func(raw net.Conn) {
				defer raw.Close()
				_, chans, reqs, err := ssh.NewServerConn(raw, serverConfig())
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
					go func(requests <-chan *ssh.Request) {
						for request := range requests {
							ok := request.Type == "subsystem" && len(request.Payload) >= 4 && string(request.Payload[4:]) == "sftp"
							_ = request.Reply(ok, nil)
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
	setHostKey := func(signer ssh.Signer) {
		hostMu.Lock()
		hostSigners = []ssh.Signer{signer}
		hostMu.Unlock()
	}
	return ln.Addr().String(), keyPath, setHostKey, func() { _ = ln.Close() }
}

func TestRemoveHostEmitsRemovedAndClearsSessionCredentials(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	server := newDeviceS3Server(t)
	keyring.MockInitWithError(errors.New("keychain unavailable"))
	host, session, err := eng.AddS3(context.Background(), s3prov.Config{
		Name:      "session-host",
		Bucket:    "session-bucket",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "access", SecretKey: "secret"})
	if err != nil || !session {
		t.Fatalf("add session host: session=%v err=%v", session, err)
	}
	var removed bool
	unsubscribe := eng.AddOnHostChange(func(change HostChange) {
		removed = change.Kind == HostChangeRemoved && change.HostID == host.HostID()
	})
	defer unsubscribe()
	if err := eng.RemoveHost(context.Background(), host.HostID()); err != nil {
		t.Fatal(err)
	}
	if !removed {
		t.Fatal("expected removed host event")
	}
	if creds, _ := eng.loadS3Credentials(string(host.HostID())); creds != nil {
		t.Fatalf("expected session credentials cleared, got %+v", creds)
	}
}

func TestRemoveHostClearsStoredCredentialsAndSnapshot(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	server := newDeviceS3Server(t)
	ctx := context.Background()
	host, session, err := eng.AddS3(ctx, s3prov.Config{
		Name:      "persisted-host",
		Bucket:    "persisted-bucket",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "access", SecretKey: "secret"})
	if err != nil || session {
		t.Fatalf("add persisted host: session=%v err=%v", session, err)
	}
	if err := st.ReplaceHostSnapshot(ctx, string(host.HostID()), []store.FileRecord{{
		HostID: string(host.HostID()),
		Path:   "/cached.txt",
		Name:   "cached.txt",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := eng.RemoveHost(ctx, host.HostID()); err != nil {
		t.Fatal(err)
	}
	if got := st.TotalFiles(ctx, string(host.HostID())); got != 0 {
		t.Fatalf("expected offline snapshot cleanup, got %d rows", got)
	}
	if _, err := keyring.Get(s3CredentialService, string(host.HostID())); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected stored credentials cleanup, got %v", err)
	}
	hosts, err := st.ListHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 0 {
		t.Fatalf("expected persisted host removal, got %+v", hosts)
	}
}

func TestRemoveProfileS3HostDoesNotRequireKeyring(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	server := newDeviceS3Server(t)
	ctx := context.Background()
	t.Setenv("AWS_ACCESS_KEY_ID", "profile-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "profile-secret")
	host, session, err := eng.AddS3(ctx, s3prov.Config{
		Name:      "profile-host",
		Bucket:    "profile-bucket",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		PathStyle: true,
	}, nil)
	if err != nil || session {
		t.Fatalf("add profile host: session=%v err=%v", session, err)
	}
	keyring.MockInitWithError(errors.New("keychain unavailable"))
	if err := eng.RemoveHost(ctx, host.HostID()); err != nil {
		t.Fatalf("profile host removal should not touch the keyring: %v", err)
	}
	hosts, err := st.ListHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 0 {
		t.Fatalf("expected profile host removal, got %+v", hosts)
	}
}

func TestHostDeviceOrderingAndTimeoutContext(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	for _, host := range []store.HostRecord{
		{ID: "z", Name: "Zulu", Kind: "ssh", Endpoint: "z:22", ConfigJSON: "{}"},
		{ID: "a", Name: "alpha", Kind: "ssh", Endpoint: "a:22", ConfigJSON: "{}"},
	} {
		if err := st.UpsertHost(context.Background(), host); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	devices, err := eng.ListHostDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 || devices[0].ID != provider.LocalHostID || devices[1].Name != "alpha" || devices[2].Name != "Zulu" {
		t.Fatalf("unexpected device ordering: %+v", devices)
	}
	if _, err := eng.GetHostEditState(ctx, provider.LocalHostID); err == nil {
		t.Fatal("expected local host edit state to be rejected")
	}
}

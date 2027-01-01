package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	smbprov "github.com/11ucas/sonar/internal/provider/smb"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/store"
	"golang.org/x/net/webdav"
)

type testDAVAuth struct {
	mu    sync.RWMutex
	user  string
	pass  string
	token string
}

func (a *testDAVAuth) set(user, pass, token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.user, a.pass, a.token = user, pass, token
}

func (a *testDAVAuth) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.RLock()
		user, pass, token := a.user, a.pass, a.token
		a.mu.RUnlock()
		if token != "" {
			if r.Header.Get("Authorization") != "Bearer "+token {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		} else if user != "" || pass != "" {
			u, p, ok := r.BasicAuth()
			if !ok || u != user || p != pass {
				w.Header().Set("WWW-Authenticate", `Basic realm="webdav"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func newEngineTestWebDAVServer(t *testing.T, auth *testDAVAuth) *httptest.Server {
	t.Helper()
	handler := &webdav.Handler{
		Prefix:     "/dav",
		FileSystem: webdav.Dir(t.TempDir()),
		LockSystem: webdav.NewMemLS(),
	}
	var h http.Handler = handler
	if auth != nil {
		h = auth.wrap(h)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts
}

func TestAddUpdateRemoveWebDAVHostUnifiedModel(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetNetworkSecretStore(secrets)
	auth := &testDAVAuth{user: "alice", pass: "secret-pw"}
	server := newEngineTestWebDAVServer(t, auth)
	ctx := context.Background()

	var changes []HostChange
	unsubscribe := eng.AddOnHostChange(func(change HostChange) { changes = append(changes, change) })
	defer unsubscribe()

	host := config.NetworkHost{
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       "team-dav",
		Address:    server.URL + "/dav",
		RootDir:    "/",
		Username:   "alice",
		AuthMethod: config.NetworkAuthPassword,
	}
	creds := config.NetworkCredentials{Password: "secret-pw"}
	p, err := eng.AddNetworkHost(ctx, host, creds)
	if err != nil {
		t.Fatal(err)
	}
	hostID := p.HostID()
	if p.Kind() != "webdav" || !p.Online() || !strings.HasPrefix(string(hostID), "webdav-") {
		t.Fatalf("unexpected provider: id=%q kind=%q online=%v", hostID, p.Kind(), p.Online())
	}
	if active, ok := eng.Registry.Get(hostID); !ok || active != p {
		t.Fatalf("expected provider registered in registry")
	}
	if serialized, err := json.Marshal(host); err != nil || strings.Contains(string(serialized), "secret-pw") {
		t.Fatalf("host model should never hold credentials: %s err=%v", serialized, err)
	}

	record, ok, err := eng.findHostRecord(ctx, hostID)
	if err != nil || !ok {
		t.Fatalf("find record: ok=%v err=%v", ok, err)
	}
	if record.Kind != "webdav" || record.Name != "team-dav" || record.Endpoint != server.URL+"/dav" {
		t.Fatalf("unexpected host record: %+v", record)
	}
	for _, forbidden := range []string{"secret-pw", `"password":`, `"bearerToken":`} {
		if strings.Contains(record.ConfigJSON, forbidden) {
			t.Fatalf("config_json leaked %q: %s", forbidden, record.ConfigJSON)
		}
	}
	var storedHost config.NetworkHost
	if err := json.Unmarshal([]byte(record.ConfigJSON), &storedHost); err != nil {
		t.Fatal(err)
	}
	if storedHost.Protocol != config.NetworkProtocolWebDAV || storedHost.CredentialRef != string(hostID) || storedHost.Username != "alice" {
		t.Fatalf("unexpected stored network host: %+v", storedHost)
	}
	rawSecret, err := secrets.Get(NetworkCredentialService, string(hostID))
	if err != nil {
		t.Fatal(err)
	}
	var storedCreds config.NetworkCredentials
	if err := json.Unmarshal([]byte(rawSecret), &storedCreds); err != nil || storedCreds.Password != "secret-pw" {
		t.Fatalf("keychain creds = %+v err=%v", storedCreds, err)
	}
	if eng.NetworkCredentialsSessionOnly(hostID) {
		t.Fatal("keychain-backed credentials must not be reported as session-only")
	}

	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	if state.Network == nil || state.Network.HostID != string(hostID) || state.Network.Protocol != config.NetworkProtocolWebDAV ||
		!state.HasNetworkPassword || state.HasNetworkBearerToken || state.NetworkDomain != "" {
		t.Fatalf("unexpected WebDAV edit state: %+v", state)
	}
	if data, _ := json.Marshal(state.Network); strings.Contains(string(data), "secret-pw") {
		t.Fatalf("edit state leaked password: %s", data)
	}
	gotHost, gotCreds, err := eng.GetNetworkHost(ctx, hostID)
	if err != nil || gotHost.Protocol != config.NetworkProtocolWebDAV || gotCreds.Password != "secret-pw" {
		t.Fatalf("GetNetworkHost = %+v %+v err=%v", gotHost, gotCreds, err)
	}

	// Rename only: SecretKeep preserves the saved password without echoing it.
	next := *state.Network
	next.Name = "team-dav-renamed"
	updated, err := eng.UpdateNetworkHost(ctx, hostID, next, NetworkCredentialUpdate{Mode: SecretKeep})
	if err != nil {
		t.Fatal(err)
	}
	if updated.HostID() != hostID || updated.DisplayName() != "team-dav-renamed" {
		t.Fatalf("unexpected updated provider: id=%q name=%q", updated.HostID(), updated.DisplayName())
	}
	_, gotCreds, err = eng.GetNetworkHost(ctx, hostID)
	if err != nil || gotCreds.Password != "secret-pw" {
		t.Fatalf("SecretKeep lost password: %+v err=%v", gotCreds, err)
	}

	// Replace credentials: connect must use the new password and update keychain.
	auth.set("alice", "rotated-pw", "")
	replaceHost := *state.Network
	replaceHost.Name = "team-dav-rotated"
	if _, err := eng.UpdateNetworkHost(ctx, hostID, replaceHost, NetworkCredentialUpdate{
		Mode:        SecretReplace,
		Credentials: config.NetworkCredentials{Password: "rotated-pw"},
	}); err != nil {
		t.Fatal(err)
	}
	_, gotCreds, err = eng.GetNetworkHost(ctx, hostID)
	if err != nil || gotCreds.Password != "rotated-pw" {
		t.Fatalf("SecretReplace did not update password: %+v err=%v", gotCreds, err)
	}

	devices, err := eng.ListHostDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, device := range devices {
		if device.ID == hostID {
			found = device.Kind == "webdav" && device.Online && device.Persisted && device.Location == server.URL+"/dav"
		}
	}
	if !found {
		t.Fatalf("expected persisted online WebDAV device, got %+v", devices)
	}

	if err := eng.RemoveHost(ctx, hostID); err != nil {
		t.Fatal(err)
	}
	if _, ok := eng.Registry.Get(hostID); ok {
		t.Fatal("removed host remained registered")
	}
	if _, err := secrets.Get(NetworkCredentialService, string(hostID)); !errors.Is(err, sshprov.ErrSecretNotFound) {
		t.Fatalf("expected keychain credentials removed, got %v", err)
	}
	if hosts, _ := st.ListHosts(ctx); len(hosts) != 0 {
		t.Fatalf("expected host record removed, got %+v", hosts)
	}
	if len(changes) < 3 || changes[0].Kind != HostChangeAdded || changes[1].Kind != HostChangeUpdated || changes[len(changes)-1].Kind != HostChangeRemoved {
		t.Fatalf("unexpected host change sequence: %+v", changes)
	}
}

func TestWebDAVBearerTokenFallbackToSessionMemory(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	eng.SetNetworkSecretStore(failingSecretStore{})
	auth := &testDAVAuth{token: "tok-session"}
	server := newEngineTestWebDAVServer(t, auth)
	ctx := context.Background()

	p, err := eng.AddNetworkHost(ctx, config.NetworkHost{
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       "token-host",
		Address:    server.URL + "/dav",
		AuthMethod: config.NetworkAuthToken,
	}, config.NetworkCredentials{BearerToken: "tok-session"})
	if err != nil {
		t.Fatal(err)
	}
	hostID := p.HostID()
	if !eng.NetworkCredentialsSessionOnly(hostID) {
		t.Fatal("expected session-only credential fallback")
	}
	record, ok, err := eng.findHostRecord(ctx, hostID)
	if err != nil || !ok {
		t.Fatalf("find record: ok=%v err=%v", ok, err)
	}
	if strings.Contains(record.ConfigJSON, "tok-session") || strings.Contains(record.ConfigJSON, `"bearerToken":`) {
		t.Fatalf("token leaked into config_json: %s", record.ConfigJSON)
	}
	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	if state.Network == nil || state.Network.AuthMethod != config.NetworkAuthToken ||
		!state.HasNetworkBearerToken || state.HasNetworkPassword {
		t.Fatalf("unexpected token edit state: %+v", state)
	}
	gotHost, gotCreds, err := eng.GetNetworkHost(ctx, hostID)
	if err != nil || gotHost.AuthMethod != config.NetworkAuthToken || gotCreds.BearerToken != "tok-session" {
		t.Fatalf("session creds lost: %+v %+v err=%v", gotHost, gotCreds, err)
	}

	next := *state.Network
	next.Name = "token-host-renamed"
	if _, err := eng.UpdateNetworkHost(ctx, hostID, next, NetworkCredentialUpdate{Mode: SecretKeep}); err != nil {
		t.Fatal(err)
	}
	if !eng.NetworkCredentialsSessionOnly(hostID) {
		t.Fatal("session-only state should survive a keep edit")
	}
	if err := eng.RemoveHost(ctx, hostID); err != nil {
		t.Fatalf("remove should clear session-only credentials even when keychain is unavailable: %v", err)
	}
	if eng.NetworkCredentialsSessionOnly(hostID) {
		t.Fatal("session credentials should be cleared on removal")
	}
}

func TestWebDAVConnectErrorsAreMapped(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetNetworkSecretStore(secrets)
	auth := &testDAVAuth{user: "alice", pass: "right-pw"}
	server := newEngineTestWebDAVServer(t, auth)
	ctx := context.Background()

	_, err := eng.AddNetworkHost(ctx, config.NetworkHost{
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       "denied",
		Address:    server.URL + "/dav",
		Username:   "alice",
		AuthMethod: config.NetworkAuthPassword,
	}, config.NetworkCredentials{Password: "wrong-pw"})
	if !errors.Is(err, provider.ErrHostAccessDenied) || !strings.Contains(err.Error(), "WebDAV authentication failed") {
		t.Fatalf("expected mapped WebDAV auth error, got %v", err)
	}
	if hosts, _ := st.ListHosts(ctx); len(hosts) != 0 {
		t.Fatalf("failed add must not persist host: %+v", hosts)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	offlineURL := ts.URL + "/dav"
	ts.Close()
	_, err = eng.AddNetworkHost(ctx, config.NetworkHost{
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       "offline",
		Address:    offlineURL,
		AuthMethod: config.NetworkAuthPassword,
	}, config.NetworkCredentials{})
	if !errors.Is(err, provider.ErrHostOffline) || !strings.Contains(err.Error(), "WebDAV host is unreachable") {
		t.Fatalf("expected mapped WebDAV offline error, got %v", err)
	}

	_, err = eng.AddNetworkHost(ctx, config.NetworkHost{
		Protocol: config.NetworkProtocolWebDAV,
		Name:     "bad-url",
		Address:  "ftp://dav.example.com",
	}, config.NetworkCredentials{})
	if err == nil || !strings.Contains(err.Error(), "WebDAV URL must start with http:// or https://") {
		t.Fatalf("expected WebDAV URL validation error, got %v", err)
	}
}

func TestSMBHostRestoreEditAndRemoveUnifiedModel(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetNetworkSecretStore(secrets)
	ctx := context.Background()

	hostID := provider.HostID("smb-nas")
	host := config.NetworkHost{
		HostID:        string(hostID),
		Protocol:      config.NetworkProtocolSMB,
		Name:          "nas",
		Address:       "192.0.2.10",
		Port:          445,
		RootDir:       "/docs",
		Share:         "team",
		Username:      "bob",
		AuthMethod:    config.NetworkAuthPassword,
		CredentialRef: string(hostID),
	}.Normalize()
	rawHost, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID: string(hostID), Name: "nas", Kind: "smb", Endpoint: "192.0.2.10", ConfigJSON: string(rawHost),
	}); err != nil {
		t.Fatal(err)
	}
	rawCreds, _ := json.Marshal(config.NetworkCredentials{Password: "smb-pw", Domain: "CORP"})
	if err := secrets.Set(NetworkCredentialService, string(hostID), string(rawCreds)); err != nil {
		t.Fatal(err)
	}

	eng.loadSavedRemoteHosts(ctx)
	p, ok := eng.Registry.Get(hostID)
	if !ok || p.Kind() != "smb" {
		t.Fatalf("expected restored SMB provider, got %v %v", p, ok)
	}
	smbProvider, ok := p.(*smbprov.Provider)
	if !ok {
		t.Fatalf("unexpected provider type %T", p)
	}
	cfg := smbProvider.Config()
	if cfg.Addr != "192.0.2.10" || cfg.Port != 445 || cfg.Share != "team" || cfg.Root != "/docs" ||
		cfg.Username != "bob" || cfg.Password != "smb-pw" || cfg.Domain != "CORP" {
		t.Fatalf("restored SMB config mismatch: %+v", cfg)
	}

	devices, err := eng.ListHostDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var device HostDevice
	for _, candidate := range devices {
		if candidate.ID == hostID {
			device = candidate
		}
	}
	if device.Kind != "smb" || !device.Persisted || device.NeedsCredentials ||
		!strings.Contains(device.Location, "/team/docs") {
		t.Fatalf("unexpected SMB device view: %+v", device)
	}

	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	if state.Network == nil || state.Network.Protocol != config.NetworkProtocolSMB ||
		state.Network.Address != "192.0.2.10" || state.Network.Port != 445 ||
		state.Network.Share != "team" || state.Network.RootDir != "/docs" ||
		state.NetworkDomain != "CORP" || !state.HasNetworkPassword {
		t.Fatalf("unexpected SMB edit state: %+v", state)
	}
	if data, _ := json.Marshal(state.Network); strings.Contains(string(data), "smb-pw") || strings.Contains(string(data), "CORP") {
		t.Fatalf("SMB edit state leaked credentials: %s", data)
	}

	// Offline rename with SecretKeep does not need a live SMB connection and
	// preserves the saved password and domain.
	next := *state.Network
	next.Name = "nas-renamed"
	if _, err := eng.UpdateNetworkHost(ctx, hostID, next, NetworkCredentialUpdate{
		Mode:        SecretKeep,
		Credentials: config.NetworkCredentials{Domain: "CORP"},
	}); err != nil {
		t.Fatal(err)
	}
	record, ok, err := eng.findHostRecord(ctx, hostID)
	if err != nil || !ok || record.Name != "nas-renamed" || record.Kind != "smb" {
		t.Fatalf("unexpected updated SMB record: %+v ok=%v err=%v", record, ok, err)
	}
	if strings.Contains(record.ConfigJSON, "smb-pw") || strings.Contains(record.ConfigJSON, "CORP") {
		t.Fatalf("SMB credentials leaked into config_json: %s", record.ConfigJSON)
	}
	_, gotCreds, err := eng.GetNetworkHost(ctx, hostID)
	if err != nil || gotCreds.Password != "smb-pw" || gotCreds.Domain != "CORP" {
		t.Fatalf("SMB SecretKeep lost credentials: %+v err=%v", gotCreds, err)
	}

	if err := eng.RemoveHost(ctx, hostID); err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Get(NetworkCredentialService, string(hostID)); !errors.Is(err, sshprov.ErrSecretNotFound) {
		t.Fatalf("expected SMB credentials removed, got %v", err)
	}
	if _, ok := eng.Registry.Get(hostID); ok {
		t.Fatal("removed SMB provider remained registered")
	}
}

func TestAddSMBHostValidationAndConnectError(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetNetworkSecretStore(secrets)
	ctx := context.Background()

	_, err := eng.AddNetworkHost(ctx, config.NetworkHost{
		Protocol: config.NetworkProtocolSMB,
		Name:     "missing-share",
		Address:  "192.0.2.10",
	}, config.NetworkCredentials{})
	if err == nil || !strings.Contains(err.Error(), "SMB share name is required") {
		t.Fatalf("expected understandable SMB share error, got %v", err)
	}
	if hosts, _ := st.ListHosts(ctx); len(hosts) != 0 {
		t.Fatalf("validation failure persisted host: %+v", hosts)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := ln.Addr().String()
	_ = ln.Close()
	host, port := config.SplitNetworkAddress(closed, 445)
	_, err = eng.AddNetworkHost(ctx, config.NetworkHost{
		Protocol: config.NetworkProtocolSMB,
		Name:     "offline-smb",
		Address:  host,
		Port:     port,
		Share:    "team",
	}, config.NetworkCredentials{})
	if !errors.Is(err, provider.ErrHostOffline) || !strings.Contains(err.Error(), "SMB host is unreachable") {
		t.Fatalf("expected mapped SMB offline error, got %v", err)
	}
	if hosts, _ := st.ListHosts(ctx); len(hosts) != 0 {
		t.Fatalf("failed SMB add persisted host: %+v", hosts)
	}
}

func TestGetNetworkHostMigratesLegacySSHRecord(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetSSHSecretStore(secrets)
	ctx := context.Background()

	legacy := sshprov.Config{
		HostID:    "ssh-legacy",
		Name:      "legacy",
		Addr:      "10.0.0.5:2222",
		User:      "ops",
		KeyPath:   "~/.ssh/id_ed25519",
		RootDir:   "/srv/app",
		HostOS:    "Linux",
		ProxyJump: "bastion",
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an old row containing a plaintext password.
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	stored["password"] = "legacy-pw"
	raw, _ = json.Marshal(stored)
	if err := st.UpsertHost(ctx, store.HostRecord{
		ID: "ssh-legacy", Name: "legacy", Kind: "ssh", Endpoint: legacy.Addr, ConfigJSON: string(raw),
	}); err != nil {
		t.Fatal(err)
	}

	host, creds, err := eng.GetNetworkHost(ctx, "ssh-legacy")
	if err != nil {
		t.Fatal(err)
	}
	if host.Protocol != config.NetworkProtocolSSH || host.Address != "10.0.0.5" || host.Port != 2222 ||
		host.Username != "ops" || host.KeyPath != "~/.ssh/id_ed25519" || host.RootDir != "/srv/app" ||
		host.HostOS != "Linux" || host.ProxyJump != "bastion" || host.CredentialRef != "ssh-legacy" {
		t.Fatalf("legacy SSH unified view mismatch: %+v", host)
	}
	if creds.Password != "legacy-pw" {
		t.Fatalf("legacy SSH password not exposed via credential API: %+v", creds)
	}
	if got := config.JoinNetworkAddress(host.Address, host.Port, 22); got != "10.0.0.5:2222" {
		t.Fatalf("legacy SSH address changed: %q", got)
	}
}

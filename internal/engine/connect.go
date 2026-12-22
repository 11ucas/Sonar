package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

const ConnectHostSecretService = "Sonar Connect"

// ConnectStatus is the Settings/CLI view of this device's relay host.
type ConnectStatus struct {
	Enabled    bool
	State      string
	RelayURL   string
	RoomID     string
	Error      string
	NeedsReset bool
	InviteURL  string

	LANAvailable bool
	LANAddr      string
	LANError     string
}

// LoadConnectHostSecret returns the deployment password stored in the OS keyring.
func LoadConnectHostSecret() (string, error) {
	value, err := keyring.Get(ConnectHostSecretService, "host-secret")
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return value, err
}

// SaveConnectHostSecret stores an optional deployment password in the OS keyring.
func SaveConnectHostSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		err := keyring.Delete(ConnectHostSecretService, "host-secret")
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	return keyring.Set(ConnectHostSecretService, "host-secret", secret)
}

func (e *Engine) startAutoConnectHost(ctx context.Context) error {
	secret := strings.TrimSpace(os.Getenv("SONAR_CONNECT_HOST_SECRET"))
	if secret == "" {
		if stored, err := LoadConnectHostSecret(); err == nil {
			secret = stored
		}
	}
	return e.StartConnectHost(ctx, e.Config.Connect.EffectiveRelayURL(), secret, "127.0.0.1:0")
}

// StartConnectHost starts the local mTLS daemon and maintains its relay room.
// The daemon always uses ListenAddr; GUI callers should pass loopback.
func (e *Engine) StartConnectHost(ctx context.Context, relayURL, hostSecret, listenAddr string) error {
	return e.StartConnectHostNamed(ctx, relayURL, hostSecret, listenAddr, "")
}

// StartConnectHostNamed is StartConnectHost with an explicit display name.
func (e *Engine) StartConnectHostNamed(ctx context.Context, relayURL, hostSecret, listenAddr, name string) error {
	return e.StartConnectHostWithFS(ctx, relayURL, hostSecret, listenAddr, name, nil)
}

// StartConnectHostWithFS serves a restricted filesystem when provided by a mobile host.
func (e *Engine) StartConnectHostWithFS(ctx context.Context, relayURL, hostSecret, listenAddr, name string, fs provider.FileProvider) error {
	if e.Store == nil || e.Search == nil || e.Registry == nil || e.Identity == nil {
		return errors.New("engine is not ready for Sonar Connect")
	}
	relayURL = config.NormalizeConnectRelayURL(relayURL)
	if strings.TrimSpace(listenAddr) == "" {
		listenAddr = "127.0.0.1:0"
	}

	e.connectLifecycleMu.Lock()
	defer e.connectLifecycleMu.Unlock()

	e.connectMu.Lock()
	previous := e.connectHost
	e.connectHost = nil
	e.connectStartErr = ""
	e.connectMu.Unlock()
	if previous != nil {
		previous.Stop()
	}

	name = strings.TrimSpace(name)
	if name == "" {
		name, _ = os.Hostname()
	}
	e.mu.RLock()
	candidateAddresses := e.connectLANAddresses
	e.mu.RUnlock()
	host := connectivity.NewHost(connectivity.HostOptions{
		IdentityDir:        e.identityDir,
		RelayURL:           relayURL,
		HostSecret:         hostSecret,
		ListenAddr:         listenAddr,
		CandidateAddresses: candidateAddresses,
	})
	if fs == nil {
		fs = e.Registry.Local()
	}
	var favoritesFn func() ([]provider.Favorite, bool)
	if fp, ok := fs.(provider.HostFavoritesProvider); ok {
		favoritesFn = fp.HostFavorites
	} else if !fs.Capabilities().AndroidShare {
		favoritesFn = func() ([]provider.Favorite, bool) {
			return e.ResolveLocalFavorites(fs.HomeDir()), true
		}
	}
	server, err := daemon.NewServer(daemon.Options{
		IdentityDir: e.identityDir,
		DisplayName: name,
		LocalFS:     fs,
		Store:       e.Store,
		Search:      e.Search,
		PairHook:    host.Pair,
		Favorites:   favoritesFn,
		FileIcon:    e.connectFileIcon(),
	})
	if err != nil {
		e.connectMu.Lock()
		e.connectStartErr = err.Error()
		e.connectMu.Unlock()
		e.notifyConnectChange(connectivity.HostStatus{State: connectivity.HostError, Error: err.Error()})
		return err
	}
	host.SetServer(server)
	host.AddStatusListener(e.notifyConnectChange)
	if err := host.Start(ctx); err != nil {
		e.connectMu.Lock()
		e.connectStartErr = err.Error()
		e.connectMu.Unlock()
		e.notifyConnectChange(host.Status())
		return err
	}
	e.connectMu.Lock()
	e.connectHost = host
	e.connectMu.Unlock()
	e.notifyConnectChange(host.Status())
	return nil
}

// StopConnectHost closes the relay control connection and loopback daemon.
func (e *Engine) StopConnectHost() {
	e.connectLifecycleMu.Lock()
	defer e.connectLifecycleMu.Unlock()

	e.connectMu.Lock()
	host := e.connectHost
	e.connectHost = nil
	e.connectStartErr = ""
	e.connectMu.Unlock()
	if host != nil {
		host.Stop()
	}
}

// ConnectStatus returns the current host state and its active invite.
func (e *Engine) ConnectStatus() ConnectStatus {
	e.connectMu.Lock()
	host := e.connectHost
	startErr := e.connectStartErr
	e.connectMu.Unlock()
	status := ConnectStatus{State: connectivity.HostOffline, Error: startErr}
	if startErr != "" {
		status.State = connectivity.HostError
	}
	if e.Config != nil {
		status.Enabled = e.Config.Connect.Enabled
		status.RelayURL = e.Config.Connect.EffectiveRelayURL()
	}
	if host == nil {
		return status
	}
	hs := host.Status()
	status.State = hs.State
	if hs.RelayURL != "" {
		status.RelayURL = hs.RelayURL
	}
	status.RoomID = hs.RoomID
	status.Error = hs.Error
	status.NeedsReset = hs.NeedsReset
	status.LANAvailable = hs.LANAvailable
	status.LANAddr = hs.LANAddr
	status.LANError = hs.LANError
	if invite := host.ActiveInvite(); invite != nil {
		status.InviteURL = invite.URL
	}
	return status
}

// RetryConnectHost nudges a reconnecting relay host instead of waiting for backoff.
func (e *Engine) RetryConnectHost() error {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host == nil {
		return errors.New("Sonar Connect host is not running")
	}
	return host.Retry()
}

// CreateConnectPairing starts a short-lived, single-use phone pairing session
// on the configured Sonar Connect relay. The desktop shows session.QRURL() as
// a QR code and waits for the phone to return its invitation.
func (e *Engine) CreateConnectPairing(ctx context.Context) (*connectivity.PairingSession, error) {
	relayURL := ""
	if e.Config != nil {
		relayURL = e.Config.Connect.EffectiveRelayURL()
	}
	secret := strings.TrimSpace(os.Getenv("SONAR_CONNECT_HOST_SECRET"))
	if secret == "" {
		if stored, err := LoadConnectHostSecret(); err == nil {
			secret = stored
		}
	}
	name, _ := os.Hostname()
	return connectivity.CreatePairingSession(ctx, relayURL, secret, name, runtime.GOOS)
}

// CreateConnectInvite rotates the invitation and returns the new URL.
func (e *Engine) CreateConnectInvite(ctx context.Context) (connectivity.InviteInfo, error) {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host == nil {
		return connectivity.InviteInfo{}, errors.New("Sonar Connect host is not running")
	}
	return host.CreateInvite(ctx)
}

// ListConnectPeers returns paired client records, including while the host is stopped.
func (e *Engine) ListConnectPeers() []daemon.PeerRecord {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host != nil {
		return host.Peers()
	}
	trust := daemon.NewPeerTrustStore(filepath.Join(e.identityDir, "trusted_peers.json"))
	return relayPeers(trust.Peers())
}

// ConnectPeerActivities returns recent authenticated request paths for paired clients.
func (e *Engine) ConnectPeerActivities() []daemon.PeerActivity {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host == nil {
		return nil
	}
	return host.PeerActivities()
}

// RevokeConnectPeer removes local trust first, then best-effort revokes the relay token.
func (e *Engine) RevokeConnectPeer(ctx context.Context, fingerprint string) error {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host != nil {
		return host.RevokePeer(ctx, fingerprint)
	}
	trust := daemon.NewPeerTrustStore(filepath.Join(e.identityDir, "trusted_peers.json"))
	peer, ok := trust.Peer(fingerprint)
	if !ok || !peer.IsRelayPeer() {
		return errors.New("Sonar Connect client not found")
	}
	if err := trust.RevokePeer(fingerprint); err != nil {
		return err
	}
	return e.revokeRelayPeers(ctx, []daemon.PeerRecord{peer})
}

// RevokeAllConnectPeers removes every paired relay client.
func (e *Engine) RevokeAllConnectPeers(ctx context.Context) error {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host != nil {
		return host.RevokeAll(ctx)
	}
	trust := daemon.NewPeerTrustStore(filepath.Join(e.identityDir, "trusted_peers.json"))
	peers := relayPeers(trust.Peers())
	for _, peer := range peers {
		if err := trust.RevokePeer(peer.Fingerprint); err != nil {
			return err
		}
	}
	return e.revokeRelayPeers(ctx, peers)
}

// ResetConnectHost replaces a relay room whose host credentials were rejected.
func (e *Engine) ResetConnectHost(ctx context.Context) error {
	e.connectMu.Lock()
	host := e.connectHost
	e.connectMu.Unlock()
	if host == nil {
		return errors.New("Sonar Connect host is not running")
	}
	return host.ResetRoom(ctx)
}

func relayPeers(peers []daemon.PeerRecord) []daemon.PeerRecord {
	out := make([]daemon.PeerRecord, 0, len(peers))
	for _, peer := range peers {
		if peer.IsRelayPeer() {
			out = append(out, peer)
		}
	}
	return out
}

func (e *Engine) revokeRelayPeers(ctx context.Context, peers []daemon.PeerRecord) error {
	if len(peers) == 0 {
		return nil
	}
	state, err := connectivity.LoadHostState(e.identityDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("local access revoked, but relay room state is unavailable: %w", err)
	}
	secret := strings.TrimSpace(os.Getenv("SONAR_CONNECT_HOST_SECRET"))
	if secret == "" {
		secret, _ = LoadConnectHostSecret()
	}
	worker, err := connectivity.NewWorkerClient(state.RelayURL, secret)
	if err != nil {
		return fmt.Errorf("local access revoked, but relay cleanup failed: %w", err)
	}
	var firstErr error
	for _, peer := range peers {
		if err := worker.RevokePeer(ctx, state.RoomID, state.HostToken, peer.Fingerprint); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return fmt.Errorf("local access revoked, but relay token cleanup failed: %w", firstErr)
	}
	return nil
}

// AddConnectHost pairs with a relay host using a Sonar Connect invite URL.
func (e *Engine) AddConnectHost(ctx context.Context, inviteURL string) (*remote.DaemonProvider, error) {
	return e.AddConnectHostNamed(ctx, inviteURL, "")
}

// AddConnectHostNamed customizes the pairing display name.
func (e *Engine) AddConnectHostNamed(ctx context.Context, inviteURL, localName string) (*remote.DaemonProvider, error) {
	if localName == "" {
		localName, _ = os.Hostname()
	}
	result, err := connectivity.PairWithInvite(ctx, inviteURL, localName, e.Identity)
	if err != nil {
		return nil, err
	}
	name, err := e.uniqueConnectHostName(ctx, result.HostID, result.Name)
	if err != nil {
		return nil, err
	}
	clientToken := connectivity.ClientToken{
		Token:       result.ClientToken,
		RelayURL:    result.RelayURL,
		RoomID:      result.RoomID,
		Fingerprint: result.Fingerprint,
	}
	if err := connectivity.SaveClientToken(e.identityDir, result.HostID, clientToken); err != nil {
		return nil, fmt.Errorf("store Sonar Connect credentials: %w", err)
	}

	cfg := remote.DaemonConfig{
		HostID:                 result.HostID,
		Name:                   name,
		Transport:              connectivity.TransportRelay,
		Endpoint:               connectDisplayURL(result.RelayURL, result.RoomID),
		Fingerprint:            result.Fingerprint,
		HomeDir:                result.HomeDir,
		OS:                     result.OS,
		Favorites:              favorites.CloneOptional(result.Favorites),
		RelayURL:               result.RelayURL,
		RoomID:                 result.RoomID,
		AdvertisedCapabilities: result.Capabilities,
		IdentityDir:            e.identityDir,
	}
	dp, err := remote.NewDaemonProviderWithToken(cfg, e.Identity, result.ClientToken)
	if err != nil {
		_ = connectivity.RemoveClientToken(e.identityDir, result.HostID)
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_, pingErr := dp.Ping(pingCtx)
	cancel()
	lastSeen := int64(0)
	if pingErr == nil {
		lastSeen = time.Now().Unix()
		cfg = dp.Config()
		cfg.Name = name
	}
	configJSON, err := json.Marshal(cfg)
	if err != nil {
		_ = connectivity.RemoveClientToken(e.identityDir, result.HostID)
		return nil, err
	}
	if err := e.Store.UpsertHost(ctx, store.HostRecord{
		ID:          cfg.HostID,
		Name:        cfg.Name,
		Kind:        "daemon",
		Endpoint:    cfg.Endpoint,
		Fingerprint: cfg.Fingerprint,
		LastSeenAt:  lastSeen,
		ConfigJSON:  string(configJSON),
	}); err != nil {
		_ = connectivity.RemoveClientToken(e.identityDir, result.HostID)
		return nil, err
	}
	dp.SetOnline(pingErr == nil)
	e.registerDaemonPathHook(dp)
	e.Registry.Register(dp)
	e.notifyHostChange(HostChangeAdded, dp.HostID())
	return dp, nil
}

func (e *Engine) uniqueConnectHostName(ctx context.Context, hostID, proposed string) (string, error) {
	proposed = strings.TrimSpace(proposed)
	if proposed == "" {
		proposed = "Sonar Connect " + shortHostID(hostID)
	}
	hosts, err := e.Store.ListHosts(ctx)
	if err != nil {
		return "", err
	}
	for _, host := range hosts {
		if host.ID == hostID || !strings.EqualFold(strings.TrimSpace(host.Name), proposed) {
			continue
		}
		return proposed + " (" + shortHostID(hostID) + ")", nil
	}
	return proposed, nil
}

func shortHostID(hostID string) string {
	hostID = strings.TrimSpace(hostID)
	if len(hostID) > 8 {
		return hostID[:8]
	}
	return hostID
}

func connectDisplayURL(relayURL, roomID string) string {
	base := strings.TrimRight(strings.TrimSpace(relayURL), "/")
	return base + "/c/" + url.PathEscape(roomID)
}

// AddOnConnectChange registers a listener for relay host state changes.
func (e *Engine) AddOnConnectChange(fn func(connectivity.HostStatus)) func() {
	if fn == nil {
		return func() {}
	}
	e.mu.Lock()
	if e.connectHooks == nil {
		e.connectHooks = make(map[uint64]func(connectivity.HostStatus))
	}
	e.nextListenerID++
	id := e.nextListenerID
	e.connectHooks[id] = fn
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		delete(e.connectHooks, id)
		e.mu.Unlock()
	}
}

func (e *Engine) notifyConnectChange(status connectivity.HostStatus) {
	e.mu.RLock()
	hooks := make([]func(connectivity.HostStatus), 0, len(e.connectHooks))
	for _, fn := range e.connectHooks {
		if fn != nil {
			hooks = append(hooks, fn)
		}
	}
	e.mu.RUnlock()
	for _, fn := range hooks {
		fn(status)
	}
}

func (e *Engine) registerDaemonPathHook(dp *remote.DaemonProvider) {
	if dp == nil || !dp.IsRelay() {
		return
	}
	hostID := dp.HostID()
	dp.OnPathChange(func(provider.ConnectionPath) {
		e.notifyHostChange(HostChangePath, hostID)
	})
}

// RelayHostID returns the ID used by Sonar Connect peers for this device.
func (e *Engine) RelayHostID() string {
	if e.Identity == nil {
		return ""
	}
	return e.Identity.ShortID
}

func (e *Engine) PeerByFingerprint(fingerprint string) (daemon.PeerRecord, bool) {
	trust := daemon.NewPeerTrustStore(filepath.Join(e.identityDir, "trusted_peers.json"))
	return trust.Peer(fingerprint)
}

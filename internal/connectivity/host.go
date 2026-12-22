package connectivity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/coder/websocket"
)

const (
	HostOffline      = "offline"
	HostReconnecting = "reconnecting"
	HostOnline       = "online"
	HostError        = "error"
)

type HostOptions struct {
	IdentityDir string
	RelayURL    string
	HostSecret  string
	ListenAddr  string
	Server      *daemon.Server

	// DisableLAN turns off the LAN-facing mTLS listener. Relay remains available.
	DisableLAN bool
	// LANListenAddr optionally overrides the LAN listener bind address
	// (default ":0", dual-stack when available). Useful for tests and restricted environments.
	LANListenAddr string
	// CandidateAddresses optionally overrides the LAN addresses advertised to
	// paired clients. Defaults to enumerating private interface addresses.
	CandidateAddresses func() []string
}

// HostStatus is a snapshot for Settings and CLI output.
type HostStatus struct {
	State      string
	RelayURL   string
	RoomID     string
	Error      string
	NeedsReset bool

	LANAvailable bool
	LANAddr      string
	LANError     string
}

// InviteInfo describes the active connection invitation shown as QR/link.
type InviteInfo struct {
	URL string
}

// Host owns the lifecycle of one relay room and its local daemon listener.
type Host struct {
	opts   HostOptions
	worker *WorkerClient
	lock   *hostFileLock

	mu         sync.RWMutex
	state      HostState
	status     HostStatus
	invite     *InviteInfo
	cancel     context.CancelFunc
	done       chan struct{}
	control    *websocket.Conn
	retry      chan struct{}
	conns      map[uint64]net.Conn
	nextConn   uint64
	listeners  map[uint64]func(HostStatus)
	nextListen uint64

	lanPort      int
	lanIPv4Only  bool
	lanAvailable bool
	lanAddr      string
	lanError     string
}

func NewHost(opts HostOptions) *Host {
	if strings.TrimSpace(opts.ListenAddr) == "" {
		opts.ListenAddr = "127.0.0.1:0"
	}
	return &Host{
		opts:      opts,
		status:    HostStatus{State: HostOffline},
		retry:     make(chan struct{}, 1),
		conns:     make(map[uint64]net.Conn),
		listeners: make(map[uint64]func(HostStatus)),
	}
}

// SetServer attaches the local mTLS daemon before Start. It exists because the
// daemon's pairing hook must call back into this host, creating a construction
// cycle that is broken by attaching the server after both values exist.
func (h *Host) SetServer(server *daemon.Server) {
	h.opts.Server = server
}

// Start acquires the identity lock, keeps the local mTLS daemon alive, and
// maintains the relay control connection until Stop or context cancellation.
func (h *Host) Start(ctx context.Context) error {
	if h.opts.Server == nil {
		return errors.New("Sonar Connect host requires a daemon server")
	}
	if strings.TrimSpace(h.opts.IdentityDir) == "" {
		return errors.New("Sonar Connect host requires an identity directory")
	}
	lock, err := acquireHostLock(h.opts.IdentityDir)
	if err != nil {
		return err
	}
	worker, err := NewWorkerClient(h.opts.RelayURL, h.opts.HostSecret)
	if err != nil {
		_ = lock.Close()
		return err
	}
	h.opts.Server.SetDirectInfoProvider(h.DirectInfo)
	if err := h.opts.Server.Start(h.opts.ListenAddr); err != nil {
		_ = lock.Close()
		return err
	}
	h.startLANListener()

	runCtx, cancel := context.WithCancel(ctx)
	h.mu.Lock()
	h.worker = worker
	h.lock = lock
	h.cancel = cancel
	h.done = make(chan struct{})
	h.status = HostStatus{State: HostReconnecting, RelayURL: worker.BaseURL(), LANAvailable: h.lanAvailable, LANAddr: h.lanAddr, LANError: h.lanError}
	done := h.done
	h.mu.Unlock()
	h.emitStatus()

	go func() {
		defer close(done)
		h.run(runCtx)
	}()
	return nil
}

// Stop shuts down the relay and local listener. Pairing state remains on disk.
func (h *Host) Stop() {
	h.mu.Lock()
	cancel := h.cancel
	control := h.control
	lock := h.lock
	done := h.done
	h.cancel = nil
	h.control = nil
	h.lock = nil
	h.done = nil
	h.invite = nil
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if control != nil {
		_ = control.Close(websocket.StatusNormalClosure, "")
	}
	if h.opts.Server != nil {
		h.opts.Server.ClearPairingCode()
		h.closeActiveTunnels()
		_ = h.opts.Server.Close()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
	if lock != nil {
		_ = lock.Close()
	}
	h.mu.Lock()
	h.status = HostStatus{State: HostOffline}
	h.worker = nil
	h.lanPort = 0
	h.lanIPv4Only = false
	h.lanAvailable = false
	h.lanAddr = ""
	h.lanError = ""
	h.mu.Unlock()
	h.emitStatus()
}

func (h *Host) Status() HostStatus {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.status
}

func (h *Host) ActiveInvite() *InviteInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.invite == nil {
		return nil
	}
	copy := *h.invite
	return &copy
}

// Retry nudges the reconnect loop instead of waiting for its backoff timer.
func (h *Host) Retry() error {
	h.mu.RLock()
	running := h.cancel != nil
	retry := h.retry
	h.mu.RUnlock()
	if !running {
		return errors.New("Sonar Connect host is not running")
	}
	select {
	case retry <- struct{}{}:
	default:
	}
	return nil
}

func (h *Host) AddStatusListener(fn func(HostStatus)) func() {
	if fn == nil {
		return func() {}
	}
	h.mu.Lock()
	h.nextListen++
	id := h.nextListen
	h.listeners[id] = fn
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.listeners, id)
		h.mu.Unlock()
	}
}

// CreateInvite rotates the persistent connection invitation and opens the
// relay guest window for new clients. Previously issued invite links stop
// pairing immediately, while already-paired clients keep their reconnect
// tokens.
func (h *Host) CreateInvite(ctx context.Context) (InviteInfo, error) {
	invite, err := h.rotateInvite(ctx)
	if err != nil {
		return InviteInfo{}, err
	}
	h.emitStatus()
	return invite, nil
}

func (h *Host) rotateInvite(ctx context.Context) (InviteInfo, error) {
	h.mu.RLock()
	worker := h.worker
	state := h.state
	control := h.control
	h.mu.RUnlock()
	if control == nil || worker == nil || state.RoomID == "" || state.HostToken == "" {
		return InviteInfo{}, errors.New("Sonar Connect host is not online")
	}
	secret, err := NewInviteSecret()
	if err != nil {
		return InviteInfo{}, err
	}
	if err := worker.SetGuestWindow(ctx, state.RoomID, state.HostToken, true, 0); err != nil {
		return InviteInfo{}, err
	}
	inviteURL, err := BuildInvite(worker.BaseURL(), state.RoomID, secret, h.opts.Server.Identity().Fingerprint)
	if err != nil {
		return InviteInfo{}, err
	}
	h.opts.Server.SetReusablePairingCode(secret)

	h.mu.Lock()
	h.invite = &InviteInfo{URL: inviteURL}
	h.mu.Unlock()
	return InviteInfo{URL: inviteURL}, nil
}

// ensureInvite makes sure an online host always exposes a usable invitation.
// Reconnects keep the existing secret so a displayed QR code stays valid.
func (h *Host) ensureInvite(ctx context.Context) error {
	h.mu.RLock()
	worker := h.worker
	state := h.state
	active := h.invite
	h.mu.RUnlock()
	if worker == nil || state.RoomID == "" || state.HostToken == "" {
		return errors.New("Sonar Connect relay is unavailable")
	}
	if active != nil {
		return worker.SetGuestWindow(ctx, state.RoomID, state.HostToken, true, 0)
	}
	_, err := h.rotateInvite(ctx)
	return err
}

// ResetRoom forgets the saved relay room and reconnects with fresh room
// credentials. It is used when the relay rejects a stale host token.
func (h *Host) ResetRoom(context.Context) error {
	h.mu.Lock()
	if h.cancel == nil {
		h.mu.Unlock()
		return errors.New("Sonar Connect host is not running")
	}
	h.invite = nil
	h.state = HostState{}
	h.status = HostStatus{State: HostReconnecting, LANAvailable: h.lanAvailable, LANAddr: h.lanAddr, LANError: h.lanError}
	control := h.control
	retry := h.retry
	h.mu.Unlock()
	if h.opts.Server != nil {
		h.opts.Server.ClearPairingCode()
	}
	if err := RemoveHostState(h.opts.IdentityDir); err != nil {
		return err
	}
	h.revokeRelayPeers()
	if control != nil {
		_ = control.Close(websocket.StatusGoingAway, "relay room reset")
	}
	if retry != nil {
		select {
		case retry <- struct{}{}:
		default:
		}
	}
	h.emitStatus()
	return nil
}

// Pair implements daemon.PairHook. It registers the relay token before the
// daemon commits certificate trust and returns the token inside the mTLS response.
func (h *Host) Pair(ctx context.Context, pair daemon.PairContext) (daemon.PairResult, error) {
	h.mu.RLock()
	worker := h.worker
	state := h.state
	h.mu.RUnlock()
	if worker == nil || state.RoomID == "" || state.HostToken == "" {
		return daemon.PairResult{}, errors.New("Sonar Connect relay is unavailable")
	}
	clientToken, err := randomToken(32)
	if err != nil {
		return daemon.PairResult{}, err
	}
	hash := tokenHash(clientToken)
	if err := worker.RegisterPeer(ctx, state.RoomID, state.HostToken, pair.ClientFingerprint, pair.ClientName, hash); err != nil {
		return daemon.PairResult{}, fmt.Errorf("register relay client: %w", err)
	}
	h.emitStatus()
	return daemon.PairResult{
		RelayClientToken: clientToken,
		ClientTokenHash:  hash,
	}, nil
}

func (h *Host) PeerActivities() []daemon.PeerActivity {
	if h.opts.Server == nil {
		return nil
	}
	return h.opts.Server.PeerActivities()
}

func (h *Host) Peers() []daemon.PeerRecord {
	if h.opts.Server == nil || h.opts.Server.TrustStore() == nil {
		return nil
	}
	peers := h.opts.Server.TrustStore().Peers()
	out := peers[:0]
	for _, peer := range peers {
		if peer.IsRelayPeer() {
			out = append(out, peer)
		}
	}
	return out
}

func (h *Host) RevokePeer(ctx context.Context, fingerprint string) error {
	if h.opts.Server == nil || h.opts.Server.TrustStore() == nil {
		return errors.New("Sonar Connect host is unavailable")
	}
	trust := h.opts.Server.TrustStore()
	peer, ok := trust.Peer(fingerprint)
	if !ok || !peer.IsRelayPeer() {
		return errors.New("Sonar Connect client not found")
	}
	if err := trust.RevokePeer(fingerprint); err != nil {
		return err
	}
	h.closeActiveTunnels()
	h.mu.RLock()
	worker := h.worker
	state := h.state
	h.mu.RUnlock()
	var relayErr error
	if worker != nil && state.RoomID != "" && state.HostToken != "" {
		relayErr = worker.RevokePeer(ctx, state.RoomID, state.HostToken, fingerprint)
	}
	h.emitStatus()
	return relayErr
}

func (h *Host) RevokeAll(ctx context.Context) error {
	if h.opts.Server == nil || h.opts.Server.TrustStore() == nil {
		return errors.New("Sonar Connect host is unavailable")
	}
	var peers []daemon.PeerRecord
	for _, peer := range h.opts.Server.TrustStore().Peers() {
		if peer.IsRelayPeer() {
			peers = append(peers, peer)
		}
	}
	for _, peer := range peers {
		if err := h.opts.Server.TrustStore().RevokePeer(peer.Fingerprint); err != nil {
			return err
		}
	}
	if len(peers) > 0 {
		h.closeActiveTunnels()
	}
	h.mu.RLock()
	worker := h.worker
	state := h.state
	h.mu.RUnlock()
	var firstErr error
	if worker != nil {
		for _, peer := range peers {
			if err := worker.RevokePeer(ctx, state.RoomID, state.HostToken, peer.Fingerprint); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	h.emitStatus()
	return firstErr
}

func (h *Host) run(ctx context.Context) {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := h.ensureRoom(ctx)
		if err == nil {
			err = h.runControl(ctx)
		}
		if err != nil {
			if IsRelayAuthError(err) {
				savedRoom := h.hasRoom()
				h.setHostError(err, savedRoom)
				select {
				case <-ctx.Done():
					return
				case <-h.retry:
					backoff = time.Second
					continue
				}
			}
			h.setConnecting(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-h.retry:
			backoff = time.Second
			continue
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

func (h *Host) hasRoom() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.state.RoomID != ""
}

func (h *Host) ensureRoom(ctx context.Context) error {
	h.mu.RLock()
	state := h.state
	worker := h.worker
	h.mu.RUnlock()
	if state.RoomID != "" && strings.TrimRight(state.RelayURL, "/") == strings.TrimRight(worker.BaseURL(), "/") {
		return nil
	}
	if state.RoomID == "" {
		var err error
		state, err = LoadHostState(h.opts.IdentityDir)
		if err == nil && state.RoomID != "" && strings.TrimRight(state.RelayURL, "/") == strings.TrimRight(worker.BaseURL(), "/") {
			h.mu.Lock()
			h.state = state
			h.mu.Unlock()
			return nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	room, err := worker.CreateRoom(ctx)
	if err != nil {
		return err
	}
	next := HostState{RelayURL: worker.BaseURL(), RoomID: room.RoomID, HostToken: room.HostToken}
	if err := saveHostState(h.opts.IdentityDir, next); err != nil {
		return err
	}
	h.mu.Lock()
	h.state = next
	h.mu.Unlock()
	return nil
}

type controlMessage struct {
	Type      string `json:"type"`
	SessionID string `json:"sessionId,omitempty"`
}

func (h *Host) runControl(ctx context.Context) error {
	h.mu.RLock()
	worker := h.worker
	state := h.state
	h.mu.RUnlock()
	ws, err := worker.OpenHostControl(ctx, state.RoomID, state.HostToken)
	if err != nil {
		return err
	}
	h.mu.Lock()
	if h.cancel == nil {
		h.mu.Unlock()
		_ = ws.Close(websocket.StatusGoingAway, "host stopped")
		return context.Canceled
	}
	h.control = ws
	h.mu.Unlock()
	// Build the active invitation before flipping to Online so status pollers
	// never observe an online host without a usable invite.
	if err := h.ensureInvite(ctx); err != nil {
		return err
	}
	h.mu.Lock()
	if h.cancel == nil {
		h.mu.Unlock()
		return context.Canceled
	}
	h.status = HostStatus{State: HostOnline, RelayURL: worker.BaseURL(), RoomID: state.RoomID, LANAvailable: h.lanAvailable, LANAddr: h.lanAddr, LANError: h.lanError}
	h.mu.Unlock()
	h.emitStatus()
	defer func() {
		h.mu.Lock()
		if h.control == ws {
			h.control = nil
		}
		h.mu.Unlock()
		_ = ws.Close(websocket.StatusNormalClosure, "")
	}()

	for {
		typ, data, err := ws.Read(ctx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageText {
			continue
		}
		var msg controlMessage
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		if msg.Type == "open-session" && msg.SessionID != "" {
			go h.serveSession(ctx, msg.SessionID)
		}
	}
}

func (h *Host) serveSession(ctx context.Context, sessionID string) {
	h.mu.RLock()
	worker := h.worker
	state := h.state
	h.mu.RUnlock()
	if worker == nil || state.RoomID == "" {
		return
	}
	ticket, err := worker.CreateHostSession(ctx, state.RoomID, state.HostToken, sessionID)
	if err != nil {
		return
	}
	wsConn, err := worker.DialTunnel(ctx, state.RoomID, ticket.Ticket)
	if err != nil {
		return
	}
	local, err := net.DialTimeout("tcp", h.localDaemonAddr(), 10*time.Second)
	if err != nil {
		_ = wsConn.Close()
		return
	}
	untrack := h.trackConn(local)
	defer untrack()
	defer local.Close()
	defer wsConn.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(local, wsConn)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(wsConn, local)
		done <- struct{}{}
	}()
	<-done
}

func (h *Host) localDaemonAddr() string {
	addr := h.opts.Server.Addr()
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::", "[::]":
		host = "::1"
	}
	return net.JoinHostPort(host, port)
}

func (h *Host) setConnecting(err error) {
	var message string
	if err != nil {
		message = err.Error()
	}
	relayURL := h.opts.RelayURL
	if h.worker != nil {
		relayURL = h.worker.BaseURL()
	}
	h.mu.Lock()
	if h.cancel == nil {
		h.mu.Unlock()
		return
	}
	h.status = HostStatus{
		State:        HostReconnecting,
		RelayURL:     relayURL,
		RoomID:       h.state.RoomID,
		Error:        message,
		LANAvailable: h.lanAvailable,
		LANAddr:      h.lanAddr,
		LANError:     h.lanError,
	}
	h.mu.Unlock()
	h.emitStatus()
}

func (h *Host) setHostError(err error, needsReset bool) {
	message := "Sonar Connect relay error"
	if err != nil {
		message = err.Error()
	}
	h.mu.Lock()
	if h.cancel == nil {
		h.mu.Unlock()
		return
	}
	h.invite = nil
	h.status = HostStatus{
		State:        HostError,
		RelayURL:     h.worker.BaseURL(),
		RoomID:       h.state.RoomID,
		Error:        message,
		NeedsReset:   needsReset,
		LANAvailable: h.lanAvailable,
		LANAddr:      h.lanAddr,
		LANError:     h.lanError,
	}
	h.mu.Unlock()
	if h.opts.Server != nil {
		h.opts.Server.ClearPairingCode()
	}
	h.emitStatus()
}

func (h *Host) trackConn(conn net.Conn) func() {
	h.mu.Lock()
	h.nextConn++
	id := h.nextConn
	if h.conns == nil {
		h.conns = make(map[uint64]net.Conn)
	}
	h.conns[id] = conn
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.conns, id)
		h.mu.Unlock()
	}
}

func (h *Host) closeActiveTunnels() {
	h.mu.Lock()
	conns := make([]net.Conn, 0, len(h.conns))
	for _, conn := range h.conns {
		conns = append(conns, conn)
	}
	h.conns = make(map[uint64]net.Conn)
	h.mu.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
}

func (h *Host) revokeRelayPeers() {
	if h.opts.Server == nil || h.opts.Server.TrustStore() == nil {
		return
	}
	trust := h.opts.Server.TrustStore()
	for _, peer := range trust.Peers() {
		if peer.IsRelayPeer() {
			_ = trust.RevokePeer(peer.Fingerprint)
		}
	}
	h.closeActiveTunnels()
}

func (h *Host) emitStatus() {
	status := h.Status()
	h.mu.RLock()
	listeners := make([]func(HostStatus), 0, len(h.listeners))
	for _, fn := range h.listeners {
		listeners = append(listeners, fn)
	}
	h.mu.RUnlock()
	for _, fn := range listeners {
		fn(status)
	}
}

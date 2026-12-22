package connectivity

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
)

const (
	pathLAN   = "lan"
	pathRelay = "relay"

	defaultDirectDialTimeout = 900 * time.Millisecond
	defaultProbeTimeout      = 1500 * time.Millisecond
	defaultProbeBaseBackoff  = 5 * time.Second
	defaultProbeMaxBackoff   = 60 * time.Second
)

// PathTransport carries HTTP/1.1 mTLS requests over either a direct LAN TCP
// connection or the Sonar Connect relay tunnel. Relay remains the fallback and
// discovery/cache refresher.
type PathTransport struct {
	cfg       RelayConfig
	localID   *daemon.Identity
	worker    *WorkerClient
	tlsConfig *tls.Config
	tr        *http.Transport
	baseCtx   context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup

	now               func() time.Time
	directDialTimeout time.Duration
	probeTimeout      time.Duration
	probeBaseBackoff  time.Duration
	probeMaxBackoff   time.Duration

	mu             sync.Mutex
	info           daemon.DirectInfo
	hasInfo        bool
	legacy         bool
	preferred      string
	lastGood       daemon.DirectCandidate
	fallback       bool
	probing        bool
	failCount      int
	nextProbe      time.Time
	generation     uint64
	path           provider.ConnectionPath
	hooks          map[uint64]func(provider.ConnectionPath)
	nextHook       uint64
	refreshing     bool
	lastRefreshReq time.Time
	closed         bool
}

// NewTransport returns an HTTP transport that prefers direct LAN connections
// when verified candidates are available and falls back to the relay.
func NewTransport(cfg RelayConfig, localID *daemon.Identity) (*PathTransport, error) {
	if localID == nil {
		return nil, errors.New("local identity is required")
	}
	worker, err := NewWorkerClient(cfg.RelayURL, "")
	if err != nil {
		return nil, err
	}
	baseCtx, cancel := context.WithCancel(context.Background())
	t := &PathTransport{
		cfg:               cfg,
		localID:           localID,
		worker:            worker,
		baseCtx:           baseCtx,
		cancel:            cancel,
		now:               time.Now,
		directDialTimeout: defaultDirectDialTimeout,
		probeTimeout:      defaultProbeTimeout,
		probeBaseBackoff:  defaultProbeBaseBackoff,
		probeMaxBackoff:   defaultProbeMaxBackoff,
		preferred:         pathRelay,
		hooks:             make(map[uint64]func(provider.ConnectionPath)),
	}
	t.tlsConfig = &tls.Config{
		MinVersion:            tls.VersionTLS13,
		Certificates:          []tls.Certificate{localID.TLSCert},
		InsecureSkipVerify:    true,
		VerifyPeerCertificate: daemon.VerifyPinnedCert(cfg.Fingerprint),
		NextProtos:            []string{"http/1.1"},
	}
	if cache, err := LoadDirectCache(cfg.IdentityDir, cfg.HostID); err == nil {
		t.info = normalizeDirectInfo(cache.Info)
		t.hasInfo = cache.UpdatedAt > 0 || cache.Info.Version > 0
		t.preferred = pathRelay
		if cache.LastMode == pathLAN && cache.LastCandidate.Port > 0 && candidateInInfo(cache.LastCandidate, t.info) {
			t.preferred = pathLAN
			t.lastGood = cache.LastCandidate
		}
	}
	t.path = t.computePathLocked()
	t.tr = &http.Transport{
		DialTLSContext:        t.dialTLS,
		ForceAttemptHTTP2:     false,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	}
	return t, nil
}

// RoundTrip implements http.RoundTripper.
func (t *PathTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.tr.RoundTrip(req)
}

// CloseIdleConnections closes pooled direct and relay connections.
func (t *PathTransport) CloseIdleConnections() { t.tr.CloseIdleConnections() }

// Close stops background probes and discovery refreshes and closes idle connections.
func (t *PathTransport) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	t.generation++
	cancel := t.cancel
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	t.tr.CloseIdleConnections()
	t.wg.Wait()
}

// ConnectionPath returns the current path used for new connections.
func (t *PathTransport) ConnectionPath() provider.ConnectionPath {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.path
}

// OnPathChange registers a callback fired whenever the effective path changes.
func (t *PathTransport) OnPathChange(fn func(provider.ConnectionPath)) func() {
	if fn == nil {
		return func() {}
	}
	t.mu.Lock()
	t.nextHook++
	id := t.nextHook
	t.hooks[id] = fn
	t.mu.Unlock()
	return func() {
		t.mu.Lock()
		delete(t.hooks, id)
		t.mu.Unlock()
	}
}

func (t *PathTransport) notifyPathLocked() {
	path := t.path
	hooks := make([]func(provider.ConnectionPath), 0, len(t.hooks))
	for _, fn := range t.hooks {
		if fn != nil {
			hooks = append(hooks, fn)
		}
	}
	if len(hooks) == 0 {
		return
	}
	go func() {
		for _, fn := range hooks {
			fn(path)
		}
	}()
}

func (t *PathTransport) setPathLocked() bool {
	next := t.computePathLocked()
	if next == t.path {
		return false
	}
	t.path = next
	return true
}

func (t *PathTransport) computePathLocked() provider.ConnectionPath {
	if t.preferred == pathLAN && t.lastGood.Port > 0 {
		return provider.ConnectionPath{
			Mode:    provider.ConnectionPathLAN,
			Address: net.JoinHostPort(t.lastGood.Address, strconv.Itoa(t.lastGood.Port)),
		}
	}
	reason := provider.ConnectionPathNotSameLAN
	switch {
	case t.legacy:
		reason = provider.ConnectionPathLegacyHost
	case !t.hasInfo:
		reason = provider.ConnectionPathProbing
	case !t.info.Available || len(t.info.Candidates) == 0:
		reason = provider.ConnectionPathHostUnavailable
	case t.fallback:
		reason = provider.ConnectionPathFallback
	case t.probing:
		reason = provider.ConnectionPathProbing
	}
	return provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: reason}
}

func candidateInInfo(candidate daemon.DirectCandidate, info daemon.DirectInfo) bool {
	for _, current := range info.Candidates {
		if current.Address == candidate.Address && current.Port == candidate.Port {
			return true
		}
	}
	return false
}

func (t *PathTransport) candidateFor(address string, port int) (daemon.DirectCandidate, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range t.info.Candidates {
		if c.Address == address && c.Port == port {
			return c, true
		}
	}
	return daemon.DirectCandidate{}, false
}

// RefreshDirect fetches the authenticated LAN candidate advertisement from the
// paired host over the currently active path.
func (t *PathTransport) RefreshDirect(ctx context.Context) error {
	if t == nil {
		return nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	t.mu.Lock()
	t.lastRefreshReq = t.now()
	t.mu.Unlock()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, RelayEndpoint+"/v1/direct", nil)
	if err != nil {
		return err
	}
	resp, err := t.tr.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed ||
		resp.StatusCode == http.StatusNotImplemented || resp.StatusCode == http.StatusGone {
		t.applyDiscovery(daemon.DirectInfo{}, true)
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("direct discovery failed: HTTP %d", resp.StatusCode)
	}
	var info daemon.DirectInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return err
	}
	t.applyDiscovery(info, false)
	return nil
}

func normalizeDirectInfo(info daemon.DirectInfo) daemon.DirectInfo {
	out := daemon.DirectInfo{Version: info.Version, Available: info.Available, UnavailableReason: info.UnavailableReason}
	if out.Version == 0 {
		out.Version = 1
	}
	seen := make(map[string]bool)
	for _, c := range info.Candidates {
		addr := strings.TrimSpace(c.Address)
		ip := net.ParseIP(addr)
		if !isPrivateLANIP(ip) || c.Port <= 0 || c.Port > 65535 {
			continue
		}
		key := net.JoinHostPort(addr, strconv.Itoa(c.Port))
		if seen[key] {
			continue
		}
		seen[key] = true
		out.Candidates = append(out.Candidates, daemon.DirectCandidate{Address: addr, Port: c.Port})
	}
	if out.Available && len(out.Candidates) == 0 {
		out.Available = false
		out.UnavailableReason = "no_lan_address"
	}
	return out
}

func (t *PathTransport) triggerRefreshAsync(force bool) {
	now := t.now()
	t.mu.Lock()
	if t.closed || t.refreshing || (!force && now.Sub(t.lastRefreshReq) < 15*time.Second) {
		t.mu.Unlock()
		return
	}
	t.refreshing = true
	t.lastRefreshReq = now
	t.wg.Add(1)
	t.mu.Unlock()
	go func() {
		defer t.wg.Done()
		defer func() {
			t.mu.Lock()
			t.refreshing = false
			t.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(t.baseCtx, 4*time.Second)
		defer cancel()
		_ = t.RefreshDirect(ctx)
	}()
}

func (t *PathTransport) applyDiscovery(raw daemon.DirectInfo, legacy bool) {
	info := normalizeDirectInfo(raw)
	now := t.now()
	t.mu.Lock()
	t.generation++
	gen := t.generation
	t.hasInfo = true
	t.legacy = legacy
	t.info = info
	t.probing = false
	t.failCount = 0
	t.nextProbe = now
	if legacy {
		t.info = daemon.DirectInfo{Version: 1}
		t.preferred = pathRelay
		t.lastGood = daemon.DirectCandidate{}
		t.fallback = false
	} else if !info.Available || len(info.Candidates) == 0 {
		t.preferred = pathRelay
		t.lastGood = daemon.DirectCandidate{}
	} else if t.preferred == pathLAN && !candidateInInfo(t.lastGood, t.info) {
		t.preferred = pathRelay
		t.lastGood = daemon.DirectCandidate{}
		t.fallback = true
	}
	prev := t.path
	changed := t.setPathLocked()
	modeChanged := prev.Mode != t.path.Mode
	cache := t.cacheSnapshotLocked()
	shouldProbe := len(t.info.Candidates) > 0 && t.info.Available
	if changed {
		t.notifyPathLocked()
	}
	t.mu.Unlock()
	if modeChanged {
		t.tr.CloseIdleConnections()
	}
	t.saveCache(cache)
	if shouldProbe {
		t.maybeStartProbe(gen)
	}
}

func (t *PathTransport) cacheSnapshotLocked() DirectCache {
	cache := DirectCache{
		HostID:   t.cfg.HostID,
		Info:     cloneDirectInfo(t.info),
		LastMode: t.preferred,
	}
	if t.preferred == pathLAN {
		cache.LastCandidate = t.lastGood
	}
	return cache
}

func (t *PathTransport) saveCache(cache DirectCache) {
	if strings.TrimSpace(t.cfg.IdentityDir) == "" || strings.TrimSpace(t.cfg.HostID) == "" {
		return
	}
	_ = SaveDirectCache(t.cfg.IdentityDir, t.cfg.HostID, cache)
}

func (t *PathTransport) markLAN(candidate daemon.DirectCandidate, gen uint64) {
	t.mu.Lock()
	if gen != 0 && gen != t.generation {
		t.mu.Unlock()
		return
	}
	if !candidateInInfo(candidate, t.info) {
		t.mu.Unlock()
		return
	}
	t.preferred = pathLAN
	t.lastGood = candidate
	t.fallback = false
	t.probing = false
	t.failCount = 0
	t.nextProbe = time.Time{}
	prev := t.path
	changed := t.setPathLocked()
	modeChanged := prev.Mode != t.path.Mode
	cache := t.cacheSnapshotLocked()
	if changed {
		t.notifyPathLocked()
	}
	t.mu.Unlock()
	if modeChanged {
		t.tr.CloseIdleConnections()
	}
	t.saveCache(cache)
}

func (t *PathTransport) recordRelayFailure(gen uint64, fallback bool) {
	t.mu.Lock()
	if gen != 0 && gen != t.generation {
		t.mu.Unlock()
		return
	}
	wasLAN := t.preferred == pathLAN
	if fallback || wasLAN {
		t.fallback = true
	}
	t.preferred = pathRelay
	t.lastGood = daemon.DirectCandidate{}
	t.probing = false
	t.failCount++
	backoff := t.probeBaseBackoff
	for i := 1; i < t.failCount && backoff < t.probeMaxBackoff; i++ {
		backoff *= 2
	}
	if backoff > t.probeMaxBackoff {
		backoff = t.probeMaxBackoff
	}
	if backoff <= 0 {
		backoff = time.Second
	}
	t.nextProbe = t.now().Add(backoff)
	prev := t.path
	changed := t.setPathLocked()
	modeChanged := prev.Mode != t.path.Mode
	cache := t.cacheSnapshotLocked()
	if changed {
		t.notifyPathLocked()
	}
	t.mu.Unlock()
	if modeChanged {
		t.tr.CloseIdleConnections()
	}
	t.saveCache(cache)
}

func (t *PathTransport) maybeStartProbe(gen uint64) {
	now := t.now()
	t.mu.Lock()
	if t.closed || t.probing || t.preferred == pathLAN || !t.info.Available || len(t.info.Candidates) == 0 {
		t.mu.Unlock()
		return
	}
	if gen != t.generation {
		t.mu.Unlock()
		return
	}
	if !t.nextProbe.IsZero() && now.Before(t.nextProbe) {
		t.mu.Unlock()
		return
	}
	t.probing = true
	if t.setPathLocked() {
		t.notifyPathLocked()
	}
	t.wg.Add(1)
	t.mu.Unlock()
	go func() {
		defer t.wg.Done()
		t.runProbe(gen)
	}()
}

func (t *PathTransport) orderCandidatesLocked() []daemon.DirectCandidate {
	candidates := append([]daemon.DirectCandidate(nil), t.info.Candidates...)
	if t.lastGood.Port > 0 {
		ordered := make([]daemon.DirectCandidate, 0, len(candidates))
		ordered = append(ordered, t.lastGood)
		for _, c := range candidates {
			if c.Address != t.lastGood.Address || c.Port != t.lastGood.Port {
				ordered = append(ordered, c)
			}
		}
		candidates = ordered
	}
	subnets := localInterfaceSubnets()
	type scored struct {
		candidate daemon.DirectCandidate
		score     int
	}
	items := make([]scored, 0, len(candidates))
	for i, c := range candidates {
		score := i
		if t.lastGood.Port > 0 && c.Address == t.lastGood.Address && c.Port == t.lastGood.Port {
			score = -2
		} else if candidateSameSubnet(c.Address, subnets) {
			score -= 1
		}
		items = append(items, scored{candidate: c, score: score})
	}
	// Stable insertion sort by score keeps host ordering inside equal scores.
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].score < items[j-1].score; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	out := make([]daemon.DirectCandidate, len(items))
	for i, item := range items {
		out[i] = item.candidate
	}
	return out
}

func (t *PathTransport) runProbe(probeGen uint64) {
	t.mu.Lock()
	candidates := make([]daemon.DirectCandidate, len(t.info.Candidates))
	copy(candidates, t.info.Candidates)
	if len(candidates) > 0 {
		candidates = t.orderCandidatesLocked()
	}
	timeout := t.probeTimeout
	t.mu.Unlock()
	if len(candidates) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(t.baseCtx, timeout)
	defer cancel()
	conn, candidate, err := t.dialDirectCandidates(ctx, candidates)
	if err != nil {
		t.recordRelayFailure(probeGen, false)
		t.triggerRefreshAsync(false)
		return
	}
	_ = conn.Close()
	t.markLAN(candidate, probeGen)
}

func (t *PathTransport) dialDirectCandidates(ctx context.Context, candidates []daemon.DirectCandidate) (net.Conn, daemon.DirectCandidate, error) {
	if len(candidates) == 0 {
		return nil, daemon.DirectCandidate{}, errors.New("no direct candidates")
	}
	type result struct {
		conn      net.Conn
		candidate daemon.DirectCandidate
		err       error
	}
	results := make(chan result, len(candidates))
	var wg sync.WaitGroup
	wg.Add(len(candidates))
	for _, candidate := range candidates {
		candidate := candidate
		go func() {
			defer wg.Done()
			conn, err := t.dialDirectOne(ctx, candidate)
			results <- result{conn: conn, candidate: candidate, err: err}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	var firstErr error
	won := false
	defer func() {
		go func() {
			for r := range results {
				if r.conn != nil {
					_ = r.conn.Close()
				}
			}
		}()
	}()
	for r := range results {
		if r.err == nil {
			if !won {
				won = true
				return r.conn, r.candidate, nil
			}
			continue
		}
		if firstErr == nil {
			firstErr = r.err
		}
	}
	if firstErr == nil {
		firstErr = errors.New("direct connection failed")
	}
	return nil, daemon.DirectCandidate{}, firstErr
}

func (t *PathTransport) dialDirectOne(ctx context.Context, candidate daemon.DirectCandidate) (net.Conn, error) {
	addr := net.JoinHostPort(candidate.Address, strconv.Itoa(candidate.Port))
	dialer := &net.Dialer{Timeout: 1500 * time.Millisecond, KeepAlive: 30 * time.Second}
	raw, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return t.wrapTLS(ctx, raw)
}

func (t *PathTransport) wrapTLS(ctx context.Context, raw net.Conn) (net.Conn, error) {
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))
	tlsConn := tls.Client(raw, t.tlsConfig)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	_ = raw.SetDeadline(time.Time{})
	return tlsConn, nil
}

func (t *PathTransport) dialRelay(ctx context.Context) (net.Conn, error) {
	worker := t.worker
	var ticket SessionTicket
	var err error
	if strings.TrimSpace(t.cfg.ClientToken) != "" {
		ticket, err = worker.CreateReconnectSession(ctx, t.cfg.RoomID, t.cfg.ClientToken)
	} else {
		ticket, err = worker.CreateClientSession(ctx, t.cfg.RoomID, "")
	}
	if err != nil {
		return nil, err
	}
	raw, err := worker.DialTunnel(ctx, t.cfg.RoomID, ticket.Ticket)
	if err != nil {
		return nil, err
	}
	return t.wrapTLS(ctx, raw)
}

func (t *PathTransport) dialTLS(ctx context.Context, _, _ string) (net.Conn, error) {
	now := t.now()
	t.mu.Lock()
	preferred := t.preferred
	candidates := []daemon.DirectCandidate(nil)
	if t.info.Available && len(t.info.Candidates) > 0 {
		candidates = t.orderCandidatesLocked()
	}
	gen := t.generation
	lastGood := t.lastGood
	attemptDirectFirst := preferred == pathLAN && lastGood.Port > 0
	canProbe := t.info.Available && len(t.info.Candidates) > 0 && (t.nextProbe.IsZero() || !now.Before(t.nextProbe))
	t.mu.Unlock()

	if attemptDirectFirst {
		directCtx, cancel := context.WithTimeout(ctx, t.directDialTimeout)
		conn, candidate, err := t.dialDirectCandidates(directCtx, candidates)
		cancel()
		if err == nil {
			t.markLAN(candidate, gen)
			return conn, nil
		}
		t.recordRelayFailure(gen, true)
		relayConn, relayErr := t.dialRelay(ctx)
		if relayErr != nil {
			return nil, relayErr
		}
		go t.maybeStartProbe(gen)
		t.triggerRefreshAsync(true)
		return relayConn, nil
	}

	relayConn, relayErr := t.dialRelay(ctx)
	if relayErr == nil {
		if canProbe {
			go t.maybeStartProbe(gen)
		}
		return relayConn, nil
	}
	// Relay may be unavailable while both devices are still on the same LAN.
	if len(candidates) > 0 {
		directCtx, cancel := context.WithTimeout(ctx, t.directDialTimeout)
		conn, candidate, err := t.dialDirectCandidates(directCtx, candidates)
		cancel()
		if err == nil {
			t.markLAN(candidate, gen)
			return conn, nil
		}
	}
	return nil, relayErr
}

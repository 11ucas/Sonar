package remote

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
)

// DaemonConfig stores persisted connection parameters for a paired Sonar daemon.
type DaemonConfig struct {
	HostID                 string                 `json:"hostId"`
	Name                   string                 `json:"name"`
	Transport              string                 `json:"transport,omitempty"` // "" / "direct" / "relay"
	Endpoint               string                 `json:"endpoint"`            // display URL; relay stores relay/c/<room>
	Fingerprint            string                 `json:"fingerprint"`         // pinned SHA-256 hex digest
	HomeDir                string                 `json:"homeDir"`
	OS                     string                 `json:"os,omitempty"`
	Favorites              *[]provider.Favorite   `json:"favorites,omitempty"`
	RelayURL               string                 `json:"relayUrl,omitempty"`
	RoomID                 string                 `json:"roomId,omitempty"`
	AdvertisedCapabilities *provider.Capabilities `json:"capabilities,omitempty"`
	// ClientToken is attached by Engine from a 0600 file and never serialized here.
	ClientToken string `json:"-"`
	// IdentityDir is attached by Engine for direct LAN candidate caching and never serialized here.
	IdentityDir string `json:"-"`
}

// IsRelay reports whether this host is reached through Sonar Connect.
func (cfg DaemonConfig) IsRelay() bool {
	return cfg.Transport == connectivity.TransportRelay
}

// PairWithDaemon performs a one-time 6-digit code pairing handshake against a remote Sonar daemon
// and returns the pinned DaemonConfig ready to persist and connect.
func PairWithDaemon(ctx context.Context, endpoint, pairingCode, clientName string, localID *daemon.Identity) (DaemonConfig, error) {
	baseURL := normalizeEndpoint(endpoint)
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS13,
				Certificates:       []tls.Certificate{localID.TLSCert},
				InsecureSkipVerify: true, // Pairing captures and pins the server's cert fingerprint on first contact.
			},
		},
	}

	payload, _ := json.Marshal(daemon.PairRequest{
		Code:       strings.TrimSpace(pairingCode),
		ClientName: clientName,
		CertPEM:    string(localID.CertPEM),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/pair", bytes.NewReader(payload))
	if err != nil {
		return DaemonConfig{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return DaemonConfig{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return DaemonConfig{}, fmt.Errorf("pair failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var pr daemon.PairResponse
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return DaemonConfig{}, err
	}
	// Verify server certificate matches the fingerprint claimed in PairResponse!
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		actualFP := daemon.CertFingerprint(resp.TLS.PeerCertificates[0].Raw)
		if actualFP != strings.ToLower(pr.Fingerprint) {
			return DaemonConfig{}, errors.New("server TLS certificate fingerprint mismatch during pairing")
		}
	}

	return DaemonConfig{
		HostID:                 pr.HostID,
		Name:                   pr.Name,
		Transport:              connectivity.TransportDirect,
		Endpoint:               baseURL,
		Fingerprint:            strings.ToLower(pr.Fingerprint),
		HomeDir:                pr.HomeDir,
		OS:                     strings.TrimSpace(pr.OS),
		Favorites:              favorites.CloneOptional(pr.Favorites),
		AdvertisedCapabilities: pr.Capabilities,
	}, nil
}

func remoteHTTPStatusError(status int, format string, args ...any) error {
	base := fmt.Errorf(format, args...)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: %v", provider.ErrHostAccessDenied, base)
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("%w: %v", provider.ErrHostOffline, base)
	}
	return base
}

func (p *DaemonProvider) transportError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx != nil && errors.Is(ctx.Err(), context.Canceled) {
		return err
	}
	var relayErr *connectivity.HTTPError
	if errors.As(err, &relayErr) {
		if relayErr.StatusCode == http.StatusUnauthorized || relayErr.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%w: %v", provider.ErrHostAccessDenied, err)
		}
		return fmt.Errorf("%w: %v", provider.ErrHostOffline, err)
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("%w: %v", provider.ErrHostOffline, err)
}

func markTransportFailure(p *DaemonProvider, err error) {
	if errors.Is(err, provider.ErrHostOffline) || errors.Is(err, provider.ErrHostAccessDenied) {
		p.online.Store(false)
	}
}

// DaemonProvider connects to a paired remote Sonar daemon over mTLS with pinned certificate verification.
// Implements file access and negotiated system search.
type DaemonProvider struct {
	cfg           DaemonConfig
	client        *http.Client
	pathTransport *connectivity.PathTransport
	online        atomic.Bool
	initErr       error

	capsMu sync.RWMutex
	caps   provider.Capabilities
}

func NewDaemonProvider(cfg DaemonConfig, localID *daemon.Identity) *DaemonProvider {
	dp, err := NewDaemonProviderWithToken(cfg, localID, cfg.ClientToken)
	if err == nil {
		return dp
	}
	cfg.Favorites = favorites.CloneOptional(cfg.Favorites)
	return &DaemonProvider{
		cfg:     cfg,
		client:  &http.Client{Transport: failingRoundTripper{err: err}},
		initErr: err,
		caps: provider.Capabilities{
			Readable:  true,
			Writable:  true,
			Indexed:   true,
			Watchable: false,
		},
	}
}

// NewDaemonProviderWithToken constructs a relay-aware provider. Relay reconnect
// tokens are kept outside serialized DaemonConfig and supplied explicitly.
func NewDaemonProviderWithToken(cfg DaemonConfig, localID *daemon.Identity, clientToken string) (*DaemonProvider, error) {
	cfg.Endpoint = normalizeEndpoint(cfg.Endpoint)
	var transport http.RoundTripper
	var pathTransport *connectivity.PathTransport
	if cfg.IsRelay() {
		cfg.RelayURL = config.MigrateConnectRelayURL(cfg.RelayURL)
		if cfg.RelayURL == "" {
			cfg.RelayURL = config.DefaultConnectRelayURL
		}
		token := strings.TrimSpace(clientToken)
		if token == "" {
			token = strings.TrimSpace(cfg.ClientToken)
		}
		relayTransport, err := connectivity.NewTransport(connectivity.RelayConfig{
			RelayURL:    cfg.RelayURL,
			RoomID:      cfg.RoomID,
			Fingerprint: cfg.Fingerprint,
			ClientToken: token,
			HostID:      cfg.HostID,
			IdentityDir: cfg.IdentityDir,
		}, localID)
		if err != nil {
			return nil, err
		}
		pathTransport = relayTransport
		transport = relayTransport
	} else {
		transport = &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:            tls.VersionTLS13,
				Certificates:          []tls.Certificate{localID.TLSCert},
				InsecureSkipVerify:    true, // Verified strictly by VerifyPinnedCert below (decentralized mTLS without central CA).
				VerifyPeerCertificate: daemon.VerifyPinnedCert(cfg.Fingerprint),
			},
			MaxIdleConnsPerHost: 8,
		}
	}
	cfg.Favorites = favorites.CloneOptional(cfg.Favorites)
	dp := &DaemonProvider{
		cfg:           cfg,
		pathTransport: pathTransport,
		client: &http.Client{
			Transport: transport,
			Timeout:   20 * time.Second,
		},
		caps: provider.Capabilities{
			Readable:  true,
			Writable:  true,
			Indexed:   true,
			Watchable: false,
		},
	}
	if cfg.AdvertisedCapabilities != nil {
		dp.caps = *cfg.AdvertisedCapabilities
	}
	dp.online.Store(true)
	return dp, nil
}

func (p *DaemonProvider) HostID() provider.HostID { return provider.HostID(p.cfg.HostID) }
func (p *DaemonProvider) DisplayName() string     { return p.cfg.Name }
func (p *DaemonProvider) Kind() string            { return "daemon" }
func (p *DaemonProvider) HomeDir() string {
	p.capsMu.RLock()
	defer p.capsMu.RUnlock()
	return p.cfg.HomeDir
}
func (p *DaemonProvider) Online() bool { return p.online.Load() }
func (p *DaemonProvider) Config() DaemonConfig {
	p.capsMu.RLock()
	defer p.capsMu.RUnlock()
	cfg := p.cfg
	cfg.Favorites = favorites.CloneOptional(p.cfg.Favorites)
	if p.cfg.AdvertisedCapabilities != nil {
		capsCopy := *p.cfg.AdvertisedCapabilities
		cfg.AdvertisedCapabilities = &capsCopy
	}
	return cfg
}
func (p *DaemonProvider) IsRelay() bool { return p.cfg.IsRelay() }

// ConnectionPath reports the active LAN/relay transport for relay-backed hosts.
func (p *DaemonProvider) ConnectionPath() provider.ConnectionPath {
	if p.pathTransport == nil {
		return provider.ConnectionPath{}
	}
	return p.pathTransport.ConnectionPath()
}

// OnPathChange registers a listener for LAN/relay path transitions.
func (p *DaemonProvider) OnPathChange(fn func(provider.ConnectionPath)) func() {
	if p.pathTransport == nil {
		return func() {}
	}
	return p.pathTransport.OnPathChange(fn)
}

// Close stops background transport probes and refreshes for this provider.
func (p *DaemonProvider) Close() {
	if p == nil || p.pathTransport == nil {
		return
	}
	p.pathTransport.Close()
}

// HostOS returns the last known operating system reported by the remote daemon.
func (p *DaemonProvider) HostOS() string {
	p.capsMu.RLock()
	defer p.capsMu.RUnlock()
	if p.caps.AndroidShare {
		return ""
	}
	return p.cfg.OS
}

// HostFavorites returns the last known sidebar favorites reported by the remote
// host, including Android share read-only media locations. known is false for
// older daemons or hosts that do not expose favorites.
func (p *DaemonProvider) HostFavorites() ([]provider.Favorite, bool) {
	p.capsMu.RLock()
	defer p.capsMu.RUnlock()
	if p.cfg.Favorites == nil {
		return nil, false
	}
	out := make([]provider.Favorite, len(*p.cfg.Favorites))
	copy(out, *p.cfg.Favorites)
	return out, true
}

// IsReadOnlyPath reports whether path is covered by a read-only favorite
// advertised by the remote host (for example Android media collections).
func (p *DaemonProvider) IsReadOnlyPath(raw string) bool {
	favs, ok := p.HostFavorites()
	if !ok {
		return false
	}
	clean := path.Clean(raw)
	if clean == "." || clean == "" {
		return false
	}
	for _, fav := range favs {
		if !fav.ReadOnly {
			continue
		}
		base := path.Clean(fav.Path)
		if base == "/" {
			return true
		}
		if clean == base || strings.HasPrefix(clean, strings.TrimSuffix(base, "/")+"/") {
			return true
		}
	}
	return false
}

func (p *DaemonProvider) baseURL() string {
	if p.cfg.IsRelay() {
		return connectivity.RelayEndpoint
	}
	return p.cfg.Endpoint
}

// SetOnline updates the cached connectivity state without performing a network request.
func (p *DaemonProvider) SetOnline(online bool) { p.online.Store(online) }

// Connect probes the daemon and refreshes its cached connectivity state.
// Sync and other background callers use it to restore direct or relay connections on demand.
func (p *DaemonProvider) Connect(ctx context.Context) error {
	_, err := p.Ping(ctx)
	return err
}

func (p *DaemonProvider) Capabilities() provider.Capabilities {
	p.capsMu.RLock()
	defer p.capsMu.RUnlock()
	return p.caps
}

// Ping checks connectivity and refreshes home/online state.
func (p *DaemonProvider) Ping(ctx context.Context) (daemon.InfoResponse, error) {
	var info daemon.InfoResponse
	if err := p.getJSON(ctx, "/v1/info", &info); err != nil {
		p.online.Store(false)
		return daemon.InfoResponse{}, err
	}
	p.online.Store(true)
	if p.pathTransport != nil {
		_ = p.pathTransport.RefreshDirect(ctx)
	}
	p.capsMu.Lock()
	p.caps = info.Capabilities
	capsCopy := info.Capabilities
	p.cfg.AdvertisedCapabilities = &capsCopy
	if info.HomeDir != "" {
		p.cfg.HomeDir = info.HomeDir
	}
	if info.Capabilities.AndroidShare {
		p.cfg.OS = ""
		if info.Favorites != nil {
			p.cfg.Favorites = favorites.CloneOptional(info.Favorites)
		} else {
			p.cfg.Favorites = nil
		}
	} else {
		if osName := strings.TrimSpace(info.OS); osName != "" {
			p.cfg.OS = osName
		}
		if info.Favorites != nil {
			p.cfg.Favorites = favorites.CloneOptional(info.Favorites)
		}
	}
	p.capsMu.Unlock()
	return info, nil
}

func (p *DaemonProvider) ReadNativeTags(ctx context.Context, path string) ([]provider.NativeTag, error) {
	var tags []provider.NativeTag
	if err := p.getJSON(ctx, "/v1/fs/tags?path="+url.QueryEscape(path), &tags); err != nil {
		return nil, err
	}
	return tags, nil
}

func (p *DaemonProvider) WriteNativeTags(ctx context.Context, path string, tags []provider.NativeTag) error {
	return p.postJSON(ctx, "/v1/fs/tags", struct {
		Path string               `json:"path"`
		Tags []provider.NativeTag `json:"tags"`
	}{Path: path, Tags: tags}, nil)
}

func (p *DaemonProvider) ListDir(ctx context.Context, path string) ([]provider.Entry, error) {
	var entries []provider.Entry
	err := p.getJSON(ctx, "/v1/fs/list?path="+url.QueryEscape(path), &entries)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].HostID = p.HostID()
	}
	return entries, nil
}

func (p *DaemonProvider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	var ent provider.Entry
	if err := p.getJSON(ctx, "/v1/fs/stat?path="+url.QueryEscape(path), &ent); err != nil {
		return provider.Entry{}, err
	}
	ent.HostID = p.HostID()
	return ent, nil
}

// FileIconPNG loads the host's native OS icon for path as PNG bytes.
func (p *DaemonProvider) FileIconPNG(ctx context.Context, path string, size int) ([]byte, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("icon path is required")
	}
	if size <= 0 {
		size = 128
	}
	if size > 256 {
		size = 256
	}
	endpoint := fmt.Sprintf("/v1/fs/icon?path=%s&size=%d", url.QueryEscape(path), size)
	return p.getBytes(ctx, endpoint)
}

func (p *DaemonProvider) streamClient() *http.Client {
	return &http.Client{Transport: p.client.Transport}
}

func (p *DaemonProvider) OpenRead(ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	return p.openRead(p.streamClient(), ctx, path, r)
}

// StreamRead uses the transfer's context for the body lifetime.
func (p *DaemonProvider) StreamRead(ctx context.Context, path string) (io.ReadCloser, int64, error) {
	return p.openRead(p.streamClient(), ctx, path, provider.ReadRange{})
}

func (p *DaemonProvider) openRead(client *http.Client, ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL()+"/v1/fs/read?path="+url.QueryEscape(path), nil)
	if err != nil {
		return nil, 0, err
	}
	if r.Offset > 0 || r.Length > 0 {
		if r.Length > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", r.Offset, r.Offset+r.Length-1))
		} else {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", r.Offset))
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return nil, 0, p.transportError(ctx, err)
	}
	p.online.Store(true)
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		statusErr := remoteHTTPStatusError(resp.StatusCode, "remote read (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		markTransportFailure(p, statusErr)
		return nil, 0, statusErr
	}
	total, err := strconv.ParseInt(resp.Header.Get("X-Sonar-Total-Size"), 10, 64)
	if err != nil {
		total = resp.ContentLength
	}
	return resp.Body, total, nil
}

func (p *DaemonProvider) WriteFile(ctx context.Context, path string, r io.Reader, expectedModTime time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v1/fs/write?path="+url.QueryEscape(path), r)
	if err != nil {
		return err
	}
	if !expectedModTime.IsZero() {
		req.Header.Set("X-Sonar-Expected-Mtime", strconv.FormatInt(expectedModTime.UnixMilli(), 10))
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return p.transportError(ctx, err)
	}
	defer resp.Body.Close()
	p.online.Store(true)
	if resp.StatusCode == http.StatusConflict {
		return provider.ErrConflict
	}
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		statusErr := remoteHTTPStatusError(resp.StatusCode, "remote write (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		markTransportFailure(p, statusErr)
		return statusErr
	}
	return nil
}

func (p *DaemonProvider) Mkdir(ctx context.Context, path string) error {
	return p.postJSON(ctx, "/v1/fs/mkdir", map[string]string{"path": path}, nil)
}

func (p *DaemonProvider) Rename(ctx context.Context, oldPath, newPath string) error {
	return p.postJSON(ctx, "/v1/fs/rename", map[string]string{"oldPath": oldPath, "newPath": newPath}, nil)
}

func (p *DaemonProvider) Copy(ctx context.Context, srcPath, dstPath string) error {
	return p.postJSON(ctx, "/v1/fs/copy", map[string]string{"srcPath": srcPath, "dstPath": dstPath}, nil)
}

func (p *DaemonProvider) MoveToTrash(ctx context.Context, path string) (string, error) {
	var resp struct {
		TrashedPath string `json:"trashedPath"`
	}
	if err := p.postJSON(ctx, "/v1/fs/trash", map[string]string{"path": path}, &resp); err != nil {
		return "", err
	}
	return resp.TrashedPath, nil
}

func (p *DaemonProvider) DeletePermanent(ctx context.Context, path string) error {
	return p.postJSON(ctx, "/v1/fs/delete", map[string]string{"path": path}, nil)
}

// RemoteSystemSearch queries the remote device's system file index.
func (p *DaemonProvider) RemoteSystemSearch(ctx context.Context, query string, limit int) (search.Result, error) {
	var result search.Result
	if !p.Capabilities().SystemSearch {
		return result, provider.ErrUnsupported
	}
	endpoint := fmt.Sprintf("/v1/system-search?q=%s&limit=%d", url.QueryEscape(query), limit)
	err := p.getJSON(ctx, endpoint, &result)
	return result, err
}

func (p *DaemonProvider) getBytes(ctx context.Context, pathAndQuery string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL()+pathAndQuery, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return nil, p.transportError(ctx, err)
	}
	defer resp.Body.Close()
	p.online.Store(true)
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		statusErr := remoteHTTPStatusError(resp.StatusCode, "remote HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		markTransportFailure(p, statusErr)
		return nil, statusErr
	}
	const maxBytes = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("remote response exceeds size limit")
	}
	return data, nil
}

func (p *DaemonProvider) getJSON(ctx context.Context, pathAndQuery string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL()+pathAndQuery, nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return p.transportError(ctx, err)
	}
	defer resp.Body.Close()
	p.online.Store(true)
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		statusErr := remoteHTTPStatusError(resp.StatusCode, "remote HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		markTransportFailure(p, statusErr)
		return statusErr
	}
	if dst != nil {
		return json.NewDecoder(resp.Body).Decode(dst)
	}
	return nil
}

func (p *DaemonProvider) postJSON(ctx context.Context, path string, body any, dst any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return p.transportError(ctx, err)
	}
	defer resp.Body.Close()
	p.online.Store(true)
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		statusErr := remoteHTTPStatusError(resp.StatusCode, "remote HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		markTransportFailure(p, statusErr)
		return statusErr
	}
	if dst != nil {
		return json.NewDecoder(resp.Body).Decode(dst)
	}
	return nil
}

func normalizeEndpoint(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
		s = "https://" + s
	}
	return strings.TrimRight(s, "/")
}

type failingRoundTripper struct {
	err error
}

func (f failingRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

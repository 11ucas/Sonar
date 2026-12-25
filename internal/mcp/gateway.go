package mcp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/mcp/policy"
	"github.com/11ucas/sonar/internal/version"
)

const (
	DiscoveryFileName = "mcp-gateway.json"
	IPCNetworkUnix    = "unix"
	IPCNetworkTCP     = "tcp"
	IPCNetworkPipe    = "pipe"
)

// GatewayStatus is safe to surface in Settings and status indicators.
type GatewayStatus struct {
	Running          bool   `json:"running"`
	IPCAddr          string `json:"ipcAddr,omitempty"`
	HTTPAddr         string `json:"httpAddr,omitempty"`
	ConnectedClients int    `json:"connectedClients"`
	Error            string `json:"error,omitempty"`
}

// DiscoveryInfo is the on-disk handshake for the `sonar mcp` bridge. It carries
// the bearer token, so the file is created with 0600 and must never be logged.
type DiscoveryInfo struct {
	PID        int    `json:"pid"`
	IPCNetwork string `json:"ipc_network"`
	IPCAddr    string `json:"ipc_addr"`
	HTTPAddr   string `json:"http_addr"`
	Token      string `json:"token"`
	Version    string `json:"version"`
	StartedAt  string `json:"started_at"`
}

// GatewayOptions overrides defaults used by the desktop and tests.
type GatewayOptions struct {
	DataDir   string
	ClientTag string
	HTTPPort  int
}

// Gateway owns the guarded MCP server, its local IPC transport, the optional
// loopback HTTP transport and the discovery file.
type Gateway struct {
	eng     *engine.Engine
	opts    GatewayOptions
	guard   *policy.Guard
	server  *Server
	handler http.Handler
	httpMux http.Handler

	mu       sync.Mutex
	running  bool
	token    string
	started  time.Time
	ipcNet   string
	ipcAddr  string
	httpAddr string
	ipcLn    net.Listener
	httpLn   net.Listener
	ipcSrv   *http.Server
	httpSrv  *http.Server
	clients  atomic.Int64
	lastErr  string
}

// NewGateway builds a gateway. The server is created lazily on Start so a
// disabled gateway does not allocate document caches.
func NewGateway(eng *engine.Engine, opts GatewayOptions) *Gateway {
	if strings.TrimSpace(opts.DataDir) == "" {
		opts.DataDir = config.DataDir()
	}
	var cfg config.MCPConfig
	if eng != nil && eng.Config != nil {
		cfg = eng.Config.MCP
	}
	return &Gateway{
		eng:   eng,
		opts:  opts,
		guard: policy.NewGuard(policy.GuardOptions{Config: cfg, DataDir: opts.DataDir}),
	}
}

// Guard exposes the gateway's live policy for Settings and the headless CLI.
func (g *Gateway) Guard() *policy.Guard {
	if g == nil {
		return nil
	}
	return g.guard
}

// Server returns the gateway-owned MCP server (nil before Start).
func (g *Gateway) Server() *Server {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.server
}

// Start starts the IPC listener and, when enabled, the loopback HTTP listener.
func (g *Gateway) Start() error {
	if g == nil {
		return errors.New("mcp: gateway is nil")
	}
	g.mu.Lock()
	if g.running {
		g.mu.Unlock()
		return nil
	}
	if g.eng == nil {
		g.lastErr = "engine is unavailable"
		g.mu.Unlock()
		return errors.New("mcp: " + g.lastErr)
	}
	token, err := randomToken()
	if err != nil {
		g.lastErr = err.Error()
		g.mu.Unlock()
		return err
	}
	g.token = token
	g.started = time.Now()
	server := NewServer(g.eng, g.guard)
	handler := newAuthHandler(server.SDKServer(), token, g.counterMiddleware())
	g.server = server
	g.handler = handler
	g.mu.Unlock()

	if err := g.startIPC(); err != nil {
		g.shutdownLocked()
		return err
	}
	if cfg := g.guard.Config(); cfg.HTTPEnabled {
		if g.opts.HTTPPort > 0 {
			cfg.HTTPPort = g.opts.HTTPPort
		}
		if err := g.startHTTP(cfg); err != nil {
			g.shutdownLocked()
			return err
		}
	}
	g.mu.Lock()
	g.running = true
	g.lastErr = ""
	g.mu.Unlock()
	if err := g.writeDiscovery(); err != nil {
		g.shutdownLocked()
		return err
	}
	return nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (g *Gateway) counterMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			g.clients.Add(1)
			defer g.clients.Add(-1)
			next.ServeHTTP(w, r)
		})
	}
}

func newAuthHandler(server *sdkmcp.Server, token string, wrap func(http.Handler) http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return server
	}, &sdkmcp.StreamableHTTPOptions{JSONResponse: false}))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"sonar-mcp"}`))
	})
	var handler http.Handler = mux
	if wrap != nil {
		handler = wrap(handler)
	}
	return requireBearer(handler, token)
}

func requireBearer(next http.Handler, token string) http.Handler {
	expected := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(strings.TrimSpace(r.Header.Get("Authorization")))
		if len(got) != len(expected) || subtle.ConstantTimeCompare(got, expected) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="sonar-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *Gateway) startIPC() error {
	network, addr, listener, err := listenLocalIPC(g.opts.DataDir)
	if err != nil {
		g.setError(err)
		return err
	}
	// Windows has no Unix sockets, so the IPC transport is a loopback TCP
	// listener. Apply the same Origin/Host hardening as the public loopback
	// HTTP listener, keyed to the ephemeral port it actually bound.
	handler := g.handler
	if network == IPCNetworkTCP {
		if port, portErr := listenerPort(listener); portErr == nil {
			handler = hardenHTTP(handler, port)
		}
	}
	g.mu.Lock()
	g.ipcNet, g.ipcAddr, g.ipcLn = network, addr, listener
	g.ipcSrv = &http.Server{Handler: handler}
	srv := g.ipcSrv
	g.mu.Unlock()
	go func() {
		if serveErr := srv.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			g.setError(serveErr)
		}
	}()
	return nil
}

func listenerPort(ln net.Listener) (int, error) {
	if ln == nil {
		return 0, errors.New("mcp: listener is nil")
	}
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok && tcp.Port > 0 {
		return tcp.Port, nil
	}
	_, portText, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 {
		return 0, fmt.Errorf("mcp: invalid listener port %q", portText)
	}
	return port, nil
}

func (g *Gateway) startHTTP(cfg config.MCPConfig) error {
	port := cfg.EffectiveHTTPPort()
	if port <= 0 {
		return fmt.Errorf("mcp: invalid HTTP port")
	}
	addr := "127.0.0.1:" + strconv.Itoa(port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		g.setError(err)
		return err
	}
	mux := newHTTPMux(g.handler, port)
	g.mu.Lock()
	g.httpAddr = ln.Addr().String()
	g.httpLn = ln
	g.httpMux = mux
	g.httpSrv = &http.Server{Handler: mux}
	srv := g.httpSrv
	g.mu.Unlock()
	go func() {
		if serveErr := srv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			g.setError(serveErr)
		}
	}()
	return nil
}

func newHTTPMux(mcpHandler http.Handler, port int) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", hardenHTTP(mcpHandler, port))
	mux.Handle("/health", hardenHTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"sonar-mcp"}`))
	}), port))
	return mux
}

func hardenHTTP(next http.Handler, port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.Header.Get("Origin")) != "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !allowedHTTPHost(r.Host, port) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowedHTTPHost(raw string, port int) bool {
	host := strings.TrimSpace(raw)
	if host == "" {
		return false
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		if p != strconv.Itoa(port) {
			return false
		}
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func (g *Gateway) setError(err error) {
	if err == nil {
		return
	}
	g.mu.Lock()
	g.lastErr = err.Error()
	g.mu.Unlock()
}

// Stop closes both listeners and removes the discovery file.
func (g *Gateway) Stop() error {
	if g == nil {
		return nil
	}
	return g.shutdownLocked()
}

func (g *Gateway) shutdownLocked() error {
	g.mu.Lock()
	wasRunning := g.running
	ipcSrv, httpSrv := g.ipcSrv, g.httpSrv
	ipcLn, httpLn := g.ipcLn, g.httpLn
	server := g.server
	ipcNet, ipcAddr := g.ipcNet, g.ipcAddr
	g.running = false
	g.ipcSrv, g.httpSrv = nil, nil
	g.ipcLn, g.httpLn = nil, nil
	g.server, g.handler, g.httpMux = nil, nil, nil
	g.ipcNet, g.ipcAddr, g.httpAddr = "", "", ""
	g.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if httpSrv != nil {
		_ = httpSrv.Shutdown(ctx)
	}
	if ipcSrv != nil {
		_ = ipcSrv.Shutdown(ctx)
	}
	if httpLn != nil {
		_ = httpLn.Close()
	}
	if ipcLn != nil {
		_ = ipcLn.Close()
	}
	if server != nil {
		_ = server.Close()
	}
	if ipcNet == IPCNetworkUnix && ipcAddr != "" {
		_ = os.Remove(ipcAddr)
	}
	_ = os.Remove(filepath.Join(g.opts.DataDir, DiscoveryFileName))
	if !wasRunning {
		return nil
	}
	return nil
}

// ApplyConfig hot-reloads policy and listener configuration.
func (g *Gateway) ApplyConfig(cfg config.MCPConfig) error {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	running := g.running
	httpSrv := g.httpSrv
	httpLn := g.httpLn
	g.mu.Unlock()
	g.guard.UpdateConfig(cfg)
	if !running {
		if config.NormalizeMCPConfig(cfg).Enabled {
			return g.Start()
		}
		return nil
	}
	normalized := config.NormalizeMCPConfig(cfg)
	if g.opts.HTTPPort > 0 {
		normalized.HTTPEnabled = true
		normalized.HTTPPort = g.opts.HTTPPort
	}
	if !normalized.Enabled {
		return g.Stop()
	}
	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = httpSrv.Shutdown(ctx)
		cancel()
		if httpLn != nil {
			_ = httpLn.Close()
		}
		g.mu.Lock()
		g.httpSrv, g.httpLn, g.httpMux, g.httpAddr = nil, nil, nil, ""
		g.mu.Unlock()
	}
	if normalized.HTTPEnabled {
		port := normalized.EffectiveHTTPPort()
		if port > 0 {
			if err := g.startHTTP(normalized); err != nil {
				return err
			}
		}
	}
	return g.writeDiscovery()
}

// Status reports the live listener addresses and connected-client count.
func (g *Gateway) Status() GatewayStatus {
	if g == nil {
		return GatewayStatus{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return GatewayStatus{
		Running: g.running, IPCAddr: g.ipcAddr, HTTPAddr: g.httpAddr,
		ConnectedClients: int(g.clients.Load()), Error: g.lastErr,
	}
}

// DiscoveryInfo returns the current, non-persisted discovery document.
func (g *Gateway) DiscoveryInfo() (DiscoveryInfo, bool) {
	if g == nil {
		return DiscoveryInfo{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.running {
		return DiscoveryInfo{}, false
	}
	return DiscoveryInfo{
		PID: os.Getpid(), IPCNetwork: g.ipcNet, IPCAddr: g.ipcAddr,
		HTTPAddr: g.httpAddr, Token: g.token, Version: version.Version,
		StartedAt: g.started.UTC().Format(time.RFC3339),
	}, true
}

func (g *Gateway) writeDiscovery() error {
	info, ok := g.DiscoveryInfo()
	if !ok {
		return nil
	}
	if err := os.MkdirAll(g.opts.DataDir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(g.opts.DataDir, ".mcp-gateway-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(g.opts.DataDir, DiscoveryFileName))
}

// DiscoverGateway reads the discovery file and verifies the live listener with
// an authenticated /health request.
func DiscoverGateway(dataDir string) (DiscoveryInfo, bool) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.DataDir()
	}
	data, err := os.ReadFile(filepath.Join(dataDir, DiscoveryFileName))
	if err != nil {
		return DiscoveryInfo{}, false
	}
	var info DiscoveryInfo
	if err := json.Unmarshal(data, &info); err != nil || info.Token == "" || info.IPCAddr == "" {
		return DiscoveryInfo{}, false
	}
	client := HTTPClientForDiscovery(info)
	client.Timeout = 700 * time.Millisecond
	healthURL := healthEndpoint(info)
	req, err := http.NewRequest(http.MethodGet, healthURL, nil)
	if err != nil {
		return DiscoveryInfo{}, false
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err := client.Do(req)
	if err != nil {
		return DiscoveryInfo{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return DiscoveryInfo{}, false
	}
	return info, true
}

// healthEndpoint builds the /health URL for a discovery document. Unix sockets
// use a synthetic host because the custom dialer ignores it; loopback TCP
// needs the real address so the Host header matches the hardening rules.
func healthEndpoint(info DiscoveryInfo) string {
	if strings.EqualFold(info.IPCNetwork, IPCNetworkTCP) {
		return "http://" + info.IPCAddr + "/health"
	}
	if strings.EqualFold(info.IPCNetwork, IPCNetworkPipe) {
		return "http://pipe/health"
	}
	return "http://unix/health"
}

// IPCNetworkName returns the http URL scheme for a Unix socket or TCP listener.
func IPCNetworkName(network string) string {
	if strings.EqualFold(network, IPCNetworkTCP) {
		return "tcp"
	}
	if strings.EqualFold(network, IPCNetworkPipe) {
		return "pipe"
	}
	return "unix"
}

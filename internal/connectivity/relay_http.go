package connectivity

import (
	"net/http"
	"time"

	"github.com/11ucas/sonar/internal/netproxy"
)

const relayHTTPTimeout = 15 * time.Second

// newRelayHTTPClient builds a client for relay HTTP and WebSocket requests.
// It honors the process environment proxy settings and the operating system
// system proxy (for example Clash/v2ray system-proxy mode on Windows and
// macOS), matching browser behavior.
func newRelayHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: netproxy.NewTransport(),
		Timeout:   timeout,
	}
}

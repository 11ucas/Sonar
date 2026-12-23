package updater

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultDialTimeout         = 20 * time.Second
	defaultDialKeepAlive       = 30 * time.Second
	defaultTLSHandshakeTimeout = 20 * time.Second
)

// systemProxyFunc resolves the operating system's configured proxy for a
// request, mirroring what browsers and other GUI apps use.
type systemProxyFunc func(*http.Request) (*url.URL, error)

type systemProxyHolder struct {
	fn systemProxyFunc
}

// systemProxyOverride lets tests substitute the OS system-proxy lookup.
var systemProxyOverride atomic.Pointer[systemProxyHolder]

func setSystemProxyForTest(fn systemProxyFunc) func() {
	prev := systemProxyOverride.Load()
	if fn == nil {
		systemProxyOverride.Store(nil)
	} else {
		systemProxyOverride.Store(&systemProxyHolder{fn: fn})
	}
	return func() { systemProxyOverride.Store(prev) }
}

func systemProxyForRequest(req *http.Request) (*url.URL, error) {
	if holder := systemProxyOverride.Load(); holder != nil && holder.fn != nil {
		return holder.fn(req)
	}
	return platformSystemProxy(req)
}

// transportWithProxy returns a transport for client that resolves proxies
// through proxyFn. It clones an *http.Transport so the caller's client is
// never mutated; non-standard transports (test doubles) pass through.
func transportWithProxy(client *http.Client, proxyFn func(*http.Request) (*url.URL, error)) http.RoundTripper {
	if client == nil {
		return nil
	}
	if transport, ok := client.Transport.(*http.Transport); ok {
		clone := transport.Clone()
		clone.Proxy = proxyFn
		return clone
	}
	if client.Transport != nil {
		return client.Transport
	}
	def := defaultHTTPTransport()
	def.Proxy = proxyFn
	return def
}

// proxyForURL resolves the proxy for a single request. Loopback always
// bypasses. Explicit environment configuration (HTTP_PROXY/no_proxy, via
// http.ProxyFromEnvironment) wins; the operating system's system proxy
// settings are the fallback. The fallback matters for GUI launches from
// Finder or the Dock, which inherit no shell environment, so without it the
// updater tries a direct connection even on networks where GitHub is only
// reachable through the system proxy.
func (m *Manager) proxyForURL(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := req.URL.Hostname()
	if host == "" || strings.EqualFold(host, "localhost") {
		return nil, nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil, nil
	}
	if m != nil && m.envProxy != nil {
		proxyURL, err := m.envProxy(req)
		if err != nil || proxyURL != nil {
			return proxyURL, err
		}
	}
	return systemProxyForRequest(req)
}

// defaultHTTPTransport clones the process-wide default transport so the
// updater can install its own per-request proxy resolution and dial/TLS
// timeouts without mutating http.DefaultTransport for the rest of the app.
func defaultHTTPTransport() *http.Transport {
	var tr *http.Transport
	if def, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = def.Clone()
	} else {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	dialer := &net.Dialer{
		Timeout:   defaultDialTimeout,
		KeepAlive: defaultDialKeepAlive,
	}
	tr.DialContext = dialer.DialContext
	tr.TLSHandshakeTimeout = defaultTLSHandshakeTimeout
	return tr
}

// hostBypassed reports whether hostname matches a macOS system-proxy
// exceptions list entry: an exact hostname, a "*.domain" wildcard, a bare
// domain (matching subdomains too), a CIDR range, or "<local>" for bare
// hostnames without a dot.
func hostBypassed(hostname string, exceptions []string) bool {
	host := strings.ToLower(strings.TrimSpace(hostname))
	if host == "" {
		return false
	}
	ip := net.ParseIP(host)
	for _, raw := range exceptions {
		pattern := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case pattern == "":
			continue
		case pattern == "<local>":
			if !strings.Contains(host, ".") && !strings.Contains(host, ":") {
				return true
			}
		case strings.HasPrefix(pattern, "*."):
			if strings.HasSuffix(host, pattern[1:]) {
				return true
			}
		default:
			if ip != nil {
				if _, cidr, err := net.ParseCIDR(pattern); err == nil && cidr.Contains(ip) {
					return true
				}
				// macOS accepts short CIDR forms like "169.254/16".
				if idx := strings.LastIndexByte(pattern, '/'); idx > 0 {
					prefix := pattern[:idx]
					padded := prefix + strings.Repeat(".0", 3-strings.Count(prefix, "."))
					if _, cidr, err := net.ParseCIDR(padded + pattern[idx:]); err == nil && cidr.Contains(ip) {
						return true
					}
				}
			}
			if host == pattern || strings.HasSuffix(host, "."+pattern) {
				return true
			}
		}
	}
	return false
}

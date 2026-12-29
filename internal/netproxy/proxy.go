// Package netproxy resolves HTTP proxies for outbound requests. Explicit
// process environment configuration wins, followed by the operating system's
// system proxy settings, which GUI launches do not expose as environment
// variables.
package netproxy

import (
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// ProxyForRequest resolves the proxy for req. Loopback targets always bypass
// proxies. Explicit environment configuration (HTTP_PROXY/HTTPS_PROXY/NO_PROXY,
// via envProxy) wins; the operating system's system proxy settings are the
// fallback.
func ProxyForRequest(req *http.Request, envProxy func(*http.Request) (*url.URL, error)) (*url.URL, error) {
	return Resolve(req, envProxy, SystemProxy)
}

// Resolve resolves the proxy for req using the supplied environment and system
// proxy lookups. Loopback targets always bypass.
func Resolve(req *http.Request, envProxy, systemProxy func(*http.Request) (*url.URL, error)) (*url.URL, error) {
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
	if envProxy != nil {
		proxyURL, err := envProxy(req)
		if err != nil || proxyURL != nil {
			return proxyURL, err
		}
	}
	if systemProxy != nil {
		return systemProxy(req)
	}
	return nil, nil
}

// NewTransport returns a clone of the default HTTP transport whose proxy
// resolver honors both environment variables and the system proxy.
func NewTransport() *http.Transport {
	var tr *http.Transport
	if def, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = def.Clone()
	} else {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		return ProxyForRequest(req, http.ProxyFromEnvironment)
	}
	return tr
}

// hostBypassed reports whether hostname matches a system-proxy exceptions list
// entry: an exact hostname, a "*.domain" wildcard, a bare domain (matching
// subdomains too), a wildcard pattern such as "192.168.*", a CIDR range, or
// "<local>" for bare hostnames without a dot.
func hostBypassed(hostname string, exceptions []string) bool {
	host := strings.ToLower(strings.TrimSpace(hostname))
	host = strings.Trim(host, "[]")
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
		case strings.ContainsAny(pattern, "*?"):
			if matched, err := path.Match(pattern, host); err == nil && matched {
				return true
			}
		default:
			if ip != nil {
				if _, cidr, err := net.ParseCIDR(pattern); err == nil && cidr.Contains(ip) {
					return true
				}
				// Accept short CIDR forms like "169.254/16".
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

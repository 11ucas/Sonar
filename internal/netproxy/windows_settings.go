package netproxy

import (
	"net/url"
	"strings"
)

// windowsProxySettings mirrors the per-user Internet Settings proxy values
// shown by the Windows proxy dialog.
type windowsProxySettings struct {
	Enabled       bool
	Server        string
	Override      string
	AutoConfigURL string
}

func resolveWindowsProxy(target *url.URL, settings windowsProxySettings) *url.URL {
	if target == nil || !settings.Enabled || strings.TrimSpace(settings.Server) == "" {
		return nil
	}
	if hostBypassed(target.Hostname(), splitWindowsProxyOverride(settings.Override)) {
		return nil
	}
	return windowsProxyURL(settings.Server, target.Scheme)
}

func splitWindowsProxyOverride(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return strings.Split(raw, ";")
}

// windowsProxyURL turns an Internet Settings ProxyServer value into a proxy
// URL for targetScheme. The value is either a single host:port or a
// semicolon-separated per-protocol list like "http=host:1;https=host:2;
// socks=host:3".
func windowsProxyURL(server, targetScheme string) *url.URL {
	scheme := strings.ToLower(strings.TrimSpace(targetScheme))
	switch scheme {
	case "ws":
		scheme = "http"
	case "wss":
		scheme = "https"
	}
	if scheme != "http" && scheme != "https" {
		return nil
	}

	var protocols map[string]string
	var single string
	for _, raw := range strings.Split(server, ";") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if idx := strings.IndexByte(entry, '='); idx > 0 {
			proto := strings.ToLower(strings.TrimSpace(entry[:idx]))
			value := strings.TrimSpace(entry[idx+1:])
			if proto == "" || value == "" {
				continue
			}
			if protocols == nil {
				protocols = make(map[string]string)
			}
			if _, exists := protocols[proto]; !exists {
				protocols[proto] = value
			}
			continue
		}
		if single == "" {
			single = entry
		}
	}
	if single != "" {
		return proxyEndpointURL(single, "http")
	}
	if len(protocols) == 0 {
		return nil
	}

	order := []string{scheme, "socks"}
	if scheme == "https" {
		order = []string{"https", "socks", "http"}
	} else {
		order = []string{"http", "socks", "https"}
	}
	for _, key := range order {
		value := strings.TrimSpace(protocols[key])
		if value == "" {
			continue
		}
		proxyScheme := "http"
		if key == "socks" {
			proxyScheme = "socks5"
		}
		return proxyEndpointURL(value, proxyScheme)
	}
	return nil
}

func proxyEndpointURL(endpoint, defaultScheme string) *url.URL {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil
	}
	if strings.Contains(endpoint, "://") {
		u, err := url.Parse(endpoint)
		if err != nil || u.Host == "" {
			return nil
		}
		switch strings.ToLower(u.Scheme) {
		case "socks", "socks5", "socks5h":
			u.Scheme = "socks5"
		case "http", "https":
			u.Scheme = "http"
		default:
			return nil
		}
		return u
	}
	return &url.URL{Scheme: defaultScheme, Host: endpoint}
}

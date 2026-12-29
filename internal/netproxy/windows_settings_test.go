package netproxy

import (
	"net/url"
	"testing"
)

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestResolveWindowsProxy(t *testing.T) {
	target := mustParseURL(t, "https://connect.mysonar.app/v1/pair-sessions")

	cases := []struct {
		name     string
		target   *url.URL
		settings windowsProxySettings
		want     string
	}{
		{
			name:     "manual single proxy",
			target:   target,
			settings: windowsProxySettings{Enabled: true, Server: "127.0.0.1:7897"},
			want:     "http://127.0.0.1:7897",
		},
		{
			name:     "disabled proxy",
			target:   target,
			settings: windowsProxySettings{Enabled: false, Server: "127.0.0.1:7897"},
			want:     "",
		},
		{
			name:     "per-protocol proxy selects https",
			target:   target,
			settings: windowsProxySettings{Enabled: true, Server: "http=127.0.0.1:7890;https=127.0.0.1:7891"},
			want:     "http://127.0.0.1:7891",
		},
		{
			name:     "per-protocol proxy selects http",
			target:   mustParseURL(t, "http://connect.mysonar.app/healthz"),
			settings: windowsProxySettings{Enabled: true, Server: "http=127.0.0.1:7890;https=127.0.0.1:7891"},
			want:     "http://127.0.0.1:7890",
		},
		{
			name:     "socks proxy maps to socks5",
			target:   target,
			settings: windowsProxySettings{Enabled: true, Server: "socks=127.0.0.1:1080"},
			want:     "socks5://127.0.0.1:1080",
		},
		{
			name:     "proxy endpoint with scheme",
			target:   target,
			settings: windowsProxySettings{Enabled: true, Server: "http://127.0.0.1:7897"},
			want:     "http://127.0.0.1:7897",
		},
		{
			name:     "ws target treated as http",
			target:   mustParseURL(t, "ws://connect.mysonar.app/v1/rooms"),
			settings: windowsProxySettings{Enabled: true, Server: "127.0.0.1:7897"},
			want:     "http://127.0.0.1:7897",
		},
		{
			name:     "override bypasses wildcard host",
			target:   mustParseURL(t, "http://192.168.1.5/v1"),
			settings: windowsProxySettings{Enabled: true, Server: "127.0.0.1:7897", Override: "localhost;127.*;192.168.*;<local>"},
			want:     "",
		},
		{
			name:     "override does not bypass relay host",
			target:   target,
			settings: windowsProxySettings{Enabled: true, Server: "127.0.0.1:7897", Override: "localhost;127.*;10.*;172.16.*;192.168.*;<local>"},
			want:     "http://127.0.0.1:7897",
		},
		{
			name:     "override bypasses bare local hostname",
			target:   mustParseURL(t, "http://printer/v1"),
			settings: windowsProxySettings{Enabled: true, Server: "127.0.0.1:7897", Override: "<local>"},
			want:     "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveWindowsProxy(tc.target, tc.settings)
			if tc.want == "" {
				if got != nil {
					t.Fatalf("resolveWindowsProxy() = %v, want nil", got)
				}
				return
			}
			if got == nil || got.String() != tc.want {
				t.Fatalf("resolveWindowsProxy() = %v, want %s", got, tc.want)
			}
		})
	}
}

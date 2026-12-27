//go:build windows

package netproxy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestWinHTTPAutoProxyResolvesPAC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		fmt.Fprint(w, `function FindProxyForURL(url, host) {
			if (host == "connect.mysonar.app") {
				return "PROXY 127.0.0.1:7897";
			}
			return "DIRECT";
		}`)
	}))
	defer srv.Close()

	target, _ := url.Parse("https://connect.mysonar.app/v1/pair-sessions")
	got := winHTTPAutoProxy(target, srv.URL+"/proxy.pac")
	if got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("winHTTPAutoProxy(connect.mysonar.app) = %v, want http://127.0.0.1:7897", got)
	}

	direct, _ := url.Parse("https://example.com/")
	if got := winHTTPAutoProxy(direct, srv.URL+"/proxy.pac"); got != nil {
		t.Fatalf("winHTTPAutoProxy(example.com) = %v, want nil (DIRECT)", got)
	}
}

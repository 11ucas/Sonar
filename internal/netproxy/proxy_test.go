package netproxy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestResolvePrefersEnvThenSystemAndBypassesLoopback(t *testing.T) {
	envProxy := func(*http.Request) (*url.URL, error) { return nil, nil }
	systemProxy := func(*http.Request) (*url.URL, error) {
		return &url.URL{Scheme: "http", Host: "127.0.0.1:7897"}, nil
	}
	req := httptest.NewRequest(http.MethodPost, "https://connect.mysonar.app/v1/pair-sessions", nil)
	got, err := Resolve(req, envProxy, systemProxy)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("expected system proxy, got %v", got)
	}

	env := &url.URL{Scheme: "http", Host: "127.0.0.1:9999"}
	got, err = Resolve(req, func(*http.Request) (*url.URL, error) { return env, nil }, systemProxy)
	if err != nil {
		t.Fatalf("Resolve with env: %v", err)
	}
	if got == nil || got.String() != env.String() {
		t.Fatalf("expected env proxy %v, got %v", env, got)
	}

	for _, raw := range []string{"https://127.0.0.1:8080/v1", "http://localhost:8080/v1", "http://[::1]:8080/v1"} {
		loopReq := httptest.NewRequest(http.MethodGet, raw, nil)
		got, err = Resolve(loopReq, func(*http.Request) (*url.URL, error) { return env, nil }, systemProxy)
		if err != nil {
			t.Fatalf("Resolve loopback %s: %v", raw, err)
		}
		if got != nil {
			t.Fatalf("loopback %s must bypass proxy, got %v", raw, got)
		}
	}
}

func TestHostBypassedMatchesExceptionsList(t *testing.T) {
	exceptions := []string{"*.local", "169.254/16", "10.0.0.0/8", "example.com", "<local>", "192.168.*", "127.*"}
	cases := []struct {
		host string
		want bool
	}{
		{"printer.local", true},
		{"169.254.1.2", true},
		{"10.3.4.5", true},
		{"api.example.com", true},
		{"example.com", true},
		{"notexample.com", false},
		{"example.com.evil.com", false},
		{"printer", true}, // <local>: bare hostname without a dot
		{"foo.bar", false},
		{"192.168.1.5", true},
		{"127.0.0.1", true},
		{"connect.mysonar.app", false},
	}
	for _, tc := range cases {
		if got := hostBypassed(tc.host, exceptions); got != tc.want {
			t.Errorf("hostBypassed(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

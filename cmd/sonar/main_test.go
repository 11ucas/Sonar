package main

import (
	"testing"

	"github.com/11ucas/sonar/internal/config"
)

func TestResolveConnectRelayURLDefaultsToHostedRelay(t *testing.T) {
	t.Setenv("SONAR_CONNECT_BASE_URL", "")
	cfg := config.Default()
	if got := resolveConnectRelayURL("", cfg); got != config.DefaultConnectRelayURL {
		t.Fatalf("default relay = %q", got)
	}
}

func TestResolveConnectRelayURLPrecedence(t *testing.T) {
	t.Setenv("SONAR_CONNECT_BASE_URL", "https://env.example.com")
	cfg := config.Default()
	cfg.Connect.RelayURL = "https://config.example.com"
	if got := resolveConnectRelayURL("", cfg); got != "https://env.example.com" {
		t.Fatalf("environment relay = %q", got)
	}
	if got := resolveConnectRelayURL("https://cli.example.com", cfg); got != "https://cli.example.com" {
		t.Fatalf("CLI relay = %q", got)
	}
}

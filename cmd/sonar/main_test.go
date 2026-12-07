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

func TestParseSendArgs(t *testing.T) {
	host, paths, ok := parseSendArgs([]string{"sonar", "send", "--host", "ssh-prod", "a.txt", "/abs/b.txt"}, "/work")
	if !ok || host != "ssh-prod" || len(paths) != 2 || paths[0] != "/work/a.txt" || paths[1] != "/abs/b.txt" {
		t.Fatalf("unexpected parseSendArgs result: host=%q paths=%v ok=%v", host, paths, ok)
	}
	host2, paths2, ok2 := parseSendArgs([]string{"send", "--host=s3-1", "--", "-weird.txt"}, "/tmp")
	if !ok2 || host2 != "s3-1" || len(paths2) != 1 || paths2[0] != "/tmp/-weird.txt" {
		t.Fatalf("unexpected parseSendArgs -- result: host=%q paths=%v ok=%v", host2, paths2, ok2)
	}
	if _, _, ok3 := parseSendArgs([]string{"sonar", "/tmp"}, "/tmp"); ok3 {
		t.Fatalf("expected non-send args to return ok=false")
	}
}

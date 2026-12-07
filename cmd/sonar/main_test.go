package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
)

func TestUsageOmitsRetiredCommands(t *testing.T) {
	usage := usageText()
	for _, command := range []string{"classify", "organize"} {
		if strings.Contains(usage, command) {
			t.Fatalf("usage still advertises retired command %q:\n%s", command, usage)
		}
	}
}

func TestRetiredCommandsFailWithoutLaunchingGUI(t *testing.T) {
	for _, command := range []string{"classify", "organize"} {
		t.Run(command, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			handled, code := handleEarlyCLI([]string{command, t.TempDir()}, &stdout, &stderr)
			if !handled {
				t.Fatalf("retired command %q was not handled before GUI startup", command)
			}
			if code == 0 {
				t.Fatalf("retired command %q exited successfully", command)
			}
			if stdout.Len() != 0 {
				t.Fatalf("retired command %q wrote to stdout: %q", command, stdout.String())
			}
			message := stderr.String()
			for _, want := range []string{
				"sonar " + command + " has been retired",
				"no longer available",
				"Finder tags",
				"#tag search",
			} {
				if !strings.Contains(message, want) {
					t.Fatalf("retired command %q error %q does not contain %q", command, message, want)
				}
			}
		})
	}
}

func TestHelpHandledBeforeLaunchingGUI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	handled, code := handleEarlyCLI([]string{"--help"}, &stdout, &stderr)
	if !handled || code != 0 {
		t.Fatalf("help handled=%v code=%d", handled, code)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Fatalf("help output missing usage:\n%s", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("help wrote to stderr: %q", stderr.String())
	}
}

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

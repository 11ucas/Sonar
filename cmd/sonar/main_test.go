package main

import (
	"bytes"
	"path/filepath"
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

func TestParseSendArgs(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	absDir := filepath.Join(root, "abs")
	tmpDir := filepath.Join(root, "tmp")
	host, paths, ok := parseSendArgs([]string{"sonar", "send", "--host", "ssh-prod", "a.txt", filepath.Join(absDir, "b.txt")}, workDir)
	if !ok || host != "ssh-prod" || len(paths) != 2 || paths[0] != filepath.Join(workDir, "a.txt") || paths[1] != filepath.Join(absDir, "b.txt") {
		t.Fatalf("unexpected parseSendArgs result: host=%q paths=%v ok=%v", host, paths, ok)
	}
	host2, paths2, ok2 := parseSendArgs([]string{"send", "--host=s3-1", "--", "-weird.txt"}, tmpDir)
	if !ok2 || host2 != "s3-1" || len(paths2) != 1 || paths2[0] != filepath.Join(tmpDir, "-weird.txt") {
		t.Fatalf("unexpected parseSendArgs -- result: host=%q paths=%v ok=%v", host2, paths2, ok2)
	}
	if _, _, ok3 := parseSendArgs([]string{"sonar", "/tmp"}, "/tmp"); ok3 {
		t.Fatalf("expected non-send args to return ok=false")
	}
}

func TestDefaultWindowDimensions(t *testing.T) {
	if defaultWindowWidth != 1080 || defaultWindowHeight != 760 {
		t.Fatalf("expected default window size 1080x760, got %dx%d", defaultWindowWidth, defaultWindowHeight)
	}
	if defaultWindowWidth < minWindowWidth || defaultWindowHeight < minWindowHeight {
		t.Fatalf("default window size %dx%d must be at least min size %dx%d", defaultWindowWidth, defaultWindowHeight, minWindowWidth, minWindowHeight)
	}
}

func TestResolveDaemonIndexOptions(t *testing.T) {
	cfg := config.Default()
	enabled, opts, err := resolveDaemonIndexOptions("auto", nil, cfg)
	if err != nil || !enabled || opts.Force || opts.RescanInterval <= 0 {
		t.Fatalf("auto default: enabled=%v opts=%+v err=%v", enabled, opts, err)
	}

	cfgOff := config.Default()
	cfgOff.SearchIndexMode = config.SearchIndexOff
	enabled, _, err = resolveDaemonIndexOptions("auto", nil, cfgOff)
	if err != nil || enabled {
		t.Fatalf("auto with config off should disable: enabled=%v err=%v", enabled, err)
	}
	enabled, opts, err = resolveDaemonIndexOptions("on", nil, cfgOff)
	if err != nil || !enabled || !opts.Force {
		t.Fatalf("explicit on should override config off: enabled=%v opts=%+v err=%v", enabled, opts, err)
	}

	enabled, _, err = resolveDaemonIndexOptions("off", nil, cfg)
	if err != nil || enabled {
		t.Fatalf("explicit off should disable: enabled=%v err=%v", enabled, err)
	}

	rootA := t.TempDir()
	rootB := t.TempDir()
	var flagVal stringSliceFlag
	if err := flagVal.Set(rootA + "," + rootB); err != nil {
		t.Fatal(err)
	}
	enabled, opts, err = resolveDaemonIndexOptions("auto", flagVal, cfg)
	if err != nil || !enabled || len(opts.Roots) != 2 || opts.Roots[0] != rootA || opts.Roots[1] != rootB {
		t.Fatalf("roots parse failed: enabled=%v opts=%+v err=%v", enabled, opts, err)
	}

	if _, _, err := resolveDaemonIndexOptions("invalid", nil, cfg); err == nil {
		t.Fatal("expected error for invalid --index mode")
	}
}

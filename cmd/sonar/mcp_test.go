package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/mcp"
	"github.com/11ucas/sonar/internal/provider"
)

func TestUsageDocumentsMCP(t *testing.T) {
	usage := usageText()
	for _, want := range []string{"sonar mcp", "--when-closed", "MCP Safe File Gateway"} {
		if !strings.Contains(usage, want) {
			t.Fatalf("usage is missing %q:\n%s", want, usage)
		}
	}
}

func TestMCPWhenClosedDefaults(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	got := defaultMCPWhenClosed()
	if runtime.GOOS == "linux" && got != "headless" {
		t.Fatalf("headless Linux default = %q, want headless", got)
	}
	if runtime.GOOS != "linux" && got != "launch" {
		t.Fatalf("desktop default = %q, want launch", got)
	}
	if got != "launch" && got != "headless" {
		t.Fatalf("unexpected default mode %q", got)
	}
}

func TestTrayOnlyArgs(t *testing.T) {
	args := trayOnlyArgs()
	if len(args) != 1 || args[0] != "--tray-only" {
		t.Fatalf("tray-only args = %#v", args)
	}
}

func TestHeadlessRootsMergeConfigAndOverride(t *testing.T) {
	root := t.TempDir()
	extra := t.TempDir()
	cfg := config.Default()
	cfg.IndexRoots = []string{root, "  ", root}

	got := headlessRoots(cfg, extra+string(os.PathListSeparator)+" "+extra)
	if len(got) != 2 {
		t.Fatalf("headless roots = %#v, want deduplicated config+override", got)
	}
	want := map[string]bool{root: true, extra: true}
	for _, candidate := range got {
		if !want[candidate] {
			t.Fatalf("unexpected root %q in %#v", candidate, got)
		}
		if !filepath.IsAbs(candidate) {
			t.Fatalf("root %q is not absolute", candidate)
		}
	}
	if got := headlessRoots(nil, ""); len(got) != 0 {
		t.Fatalf("empty roots = %#v", got)
	}
}

func TestApplyHeadlessMCPConfigKeepsDisabledWithoutOptIn(t *testing.T) {
	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	applyHeadlessMCPConfig(cfg, false, "")
	if cfg.MCP.Enabled {
		t.Fatal("headless MCP must stay disabled without --allow-headless-roots")
	}
	if len(cfg.MCP.Hosts) != 0 {
		t.Fatalf("disabled config gained host rules: %+v", cfg.MCP.Hosts)
	}
}

func TestApplyHeadlessMCPConfigOptInGrantsReadOnlyLocalRoots(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	applyHeadlessMCPConfig(cfg, true, "")
	if !cfg.MCP.Enabled || cfg.MCP.Mode != config.MCPModeReadOnly {
		t.Fatalf("opt-in config = %+v", cfg.MCP)
	}
	rule, ok := cfg.MCP.HostRule(string(provider.LocalHostID))
	if !ok || rule.Permission != config.MCPHostPermRead {
		t.Fatalf("local rule = %+v", rule)
	}
	if len(rule.AllowedRoots) != 1 || rule.AllowedRoots[0] != root {
		t.Fatalf("local roots = %#v", rule.AllowedRoots)
	}
}

func TestApplyHeadlessMCPConfigLeavesEnabledConfigAlone(t *testing.T) {
	cfg := config.Default()
	cfg.MCP.Enabled = true
	cfg.MCP.Mode = config.MCPModeSafeWrite
	cfg.MCP.Hosts = []config.MCPHostRule{{HostID: "s3-bucket", Permission: config.MCPHostPermRead}}
	applyHeadlessMCPConfig(cfg, true, "")
	if cfg.MCP.Mode != config.MCPModeSafeWrite {
		t.Fatalf("mode overwritten: %+v", cfg.MCP)
	}
	if len(cfg.MCP.Hosts) != 1 || cfg.MCP.Hosts[0].HostID != "s3-bucket" {
		t.Fatalf("hosts overwritten: %+v", cfg.MCP.Hosts)
	}
}

func TestBridgeRejectsIncompleteDiscovery(t *testing.T) {
	var out strings.Builder
	err := mcp.RunBridge(t.Context(), strings.NewReader("{}\n"), &out, mcp.BridgeOptions{})
	if err == nil {
		t.Fatal("expected incomplete discovery to be rejected")
	}
}

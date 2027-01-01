package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	mcpgw "github.com/11ucas/sonar/internal/mcp"
	"github.com/11ucas/sonar/internal/mcp/policy"
	"github.com/11ucas/sonar/internal/provider"
)

func runCLIMCP(args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	whenClosed := fs.String("when-closed", "", "launch, headless, or error")
	dataDir := fs.String("data-dir", "", "override Sonar data directory")
	clientName := fs.String("client-name", "", "client label recorded in MCP audit logs")
	allowHeadlessRoots := fs.Bool("allow-headless-roots", false, "in headless mode, allow read access to configured index roots even when MCP is disabled")
	_ = fs.Parse(args)

	dir := strings.TrimSpace(*dataDir)
	if dir == "" {
		dir = config.DataDir()
	}
	mode := strings.ToLower(strings.TrimSpace(*whenClosed))
	if mode == "" {
		mode = defaultMCPWhenClosed()
	}
	if mode != "launch" && mode != "headless" && mode != "error" {
		fmt.Fprintln(os.Stderr, "sonar mcp: --when-closed must be launch, headless, or error")
		os.Exit(2)
	}
	if info, ok := mcpgw.DiscoverGateway(dir); ok {
		if err := mcpgw.RunBridge(context.Background(), os.Stdin, os.Stdout, mcpgw.BridgeOptions{
			Info: info, ClientName: *clientName,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "sonar mcp: bridge failed: %v\n", err)
			os.Exit(1)
		}
		return
	}
	switch mode {
	case "error":
		fmt.Fprintln(os.Stderr, "Sonar desktop is not running; open Sonar and enable AI Gateway (MCP) in Settings, or pass --when-closed=headless")
		os.Exit(1)
	case "headless":
		runHeadlessMCP(dir, *allowHeadlessRoots)
	case "launch":
		launchArgs := trayOnlyArgs()
		if *dataDir != "" {
			launchArgs = append(launchArgs, "--data-dir", dir)
		}
		if err := launchTrayOnly(launchArgs...); err != nil {
			fmt.Fprintf(os.Stderr, "sonar mcp: failed to launch Sonar: %v\n", err)
			os.Exit(1)
		}
		info, ok := mcpgw.WaitForGateway(dir, 8*time.Second)
		if !ok {
			fmt.Fprintln(os.Stderr, "sonar mcp: Sonar desktop started but the AI Gateway did not become ready; enable AI Gateway (MCP) in Settings or use --when-closed=headless")
			os.Exit(1)
		}
		if err := mcpgw.RunBridge(context.Background(), os.Stdin, os.Stdout, mcpgw.BridgeOptions{
			Info: info, ClientName: *clientName,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "sonar mcp: bridge failed: %v\n", err)
			os.Exit(1)
		}
	}
}

func defaultMCPWhenClosed() string {
	if runtime.GOOS == "linux" {
		if strings.TrimSpace(os.Getenv("DISPLAY")) == "" && strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) == "" {
			return "headless"
		}
	}
	return "launch"
}

func runHeadlessMCP(dataDir string, allowHeadlessRoots bool) {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sonar mcp: config load warning: %v\n", err)
	}
	applyHeadlessMCPConfig(cfg, allowHeadlessRoots, os.Getenv("SONAR_MCP_HEADLESS_ROOTS"))
	eng, err := engine.New(cfg, engine.Options{
		DBPath:                 filepath.Join(dataDir, "index.db"),
		IdentityDir:            filepath.Join(dataDir, "identity"),
		UserPluginsDir:         config.PluginsDir(),
		DisablePreviewServer:   true,
		DisableSync:            true,
		DisableTransferRestore: true,
		DisableWatcher:         true,
		DisableConnect:         true,
		DisableRemoteHosts:     false,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "sonar mcp: failed to start engine: %v\n", err)
		os.Exit(1)
	}
	defer eng.Close()

	guard := policy.NewGuard(policy.GuardOptions{Config: cfg.MCP, DataDir: dataDir})
	server := mcpgw.NewServer(eng, guard)
	defer server.Close()
	if err := server.RunStdio(context.Background()); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(os.Stderr, "sonar mcp: MCP server stopped: %v\n", err)
		os.Exit(1)
	}
}

// applyHeadlessMCPConfig mutates cfg for a headless `sonar mcp` session.
//
// When MCP is disabled and --allow-headless-roots was not passed, the config
// stays disabled so the guard keeps answering ErrMCPDisabled: clients get a
// clear, self-correcting error instead of a crashed bridge. Passing the flag
// opts this one session into read-only local access over the configured index
// roots. An already-enabled config is left untouched.
func applyHeadlessMCPConfig(cfg *config.Config, allowHeadlessRoots bool, rootOverride string) {
	if cfg == nil || cfg.MCP.Enabled || !allowHeadlessRoots {
		return
	}
	cfg.MCP.Enabled = true
	cfg.MCP.Mode = config.MCPModeReadOnly
	cfg.MCP.SetHostRule(config.MCPHostRule{
		HostID:       string(provider.LocalHostID),
		Permission:   config.MCPHostPermRead,
		AllowedRoots: headlessRoots(cfg, rootOverride),
	})
}

// headlessRoots resolves the configured index roots plus any explicit
// path-list override for headless MCP sessions.
func headlessRoots(cfg *config.Config, override string) []string {
	var roots []string
	if cfg != nil {
		roots = append(roots, cfg.IndexRoots...)
	}
	for _, root := range strings.FieldsFunc(override, func(r rune) bool {
		return r == ',' || r == os.PathListSeparator
	}) {
		roots = append(roots, root)
	}
	cleaned := make([]string, 0, len(roots))
	seen := make(map[string]struct{}, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if !filepath.IsAbs(root) {
			if expanded, err := filepath.Abs(root); err == nil {
				root = expanded
			}
		}
		if _, ok := seen[root]; ok {
			continue
		}
		seen[root] = struct{}{}
		cleaned = append(cleaned, root)
	}
	return cleaned
}

func launchTrayOnly(extraArgs ...string) error {
	exe := sonarExecutablePath()
	if exe == "" {
		return errors.New("sonar executable path is unavailable")
	}
	args := append(trayOnlyArgs(), extraArgs...)
	cmd := exec.Command(exe, args...)
	cmd.Env = os.Environ()
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	detachProcess(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func sonarExecutablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	return filepath.Clean(exe)
}

func trayOnlyArgs() []string {
	return []string{"--tray-only"}
}

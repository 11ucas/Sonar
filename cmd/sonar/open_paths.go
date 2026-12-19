package main

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/mainwin"
)

type openTarget struct {
	Path  string
	IsDir bool
}

type secondInstanceRequest struct {
	Send        bool
	SendHost    provider.HostID
	SendPaths   []string
	OpenTargets []openTarget
	NewWindow   bool
}

// parseOpenArgs extracts local folder/file paths from GUI launch arguments.
// It ignores flags, resolves relative paths against workingDir, and accepts
// file:// URLs passed by Linux desktop launchers and other applications.
func parseOpenArgs(args []string, workingDir string) []string {
	var out []string
	seen := make(map[string]bool)
	literal := false
	for _, raw := range args {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if !literal {
			if raw == "--" {
				literal = true
				continue
			}
			if strings.HasPrefix(raw, "-") && raw != "-" {
				continue
			}
		}
		p, ok := openPathFromArg(raw)
		if !ok || strings.TrimSpace(p) == "" {
			continue
		}
		if workingDir != "" && !filepath.IsAbs(p) {
			p = filepath.Join(workingDir, p)
		}
		p = filepath.Clean(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func openPathFromArg(arg string) (string, bool) {
	arg = strings.TrimSpace(arg)
	if len(arg) >= 2 && arg[0] == '"' && arg[len(arg)-1] == '"' {
		arg = strings.TrimSpace(arg[1 : len(arg)-1])
	}
	if arg == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(arg), "file:") {
		u, err := url.Parse(arg)
		if err != nil || !strings.EqualFold(u.Scheme, "file") {
			return "", false
		}
		p := u.Path
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			if runtime.GOOS == "windows" {
				p = "\\\\" + u.Host + filepath.FromSlash(p)
			} else {
				p = "//" + u.Host + p
			}
		}
		if runtime.GOOS == "windows" {
			if len(p) >= 3 && (p[0] == '/' || p[0] == '\\') && p[2] == ':' {
				p = p[1:]
			}
			p = filepath.FromSlash(p)
		}
		if p == "" {
			return "", false
		}
		return p, true
	}
	return arg, true
}

func resolveOpenTargets(paths []string, stat func(string) (os.FileInfo, error)) []openTarget {
	if stat == nil {
		stat = os.Stat
	}
	var out []openTarget
	seen := make(map[string]bool)
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if seen[p] {
			continue
		}
		info, err := stat(p)
		if err != nil {
			continue
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			continue
		}
		seen[p] = true
		out = append(out, openTarget{Path: p, IsDir: info.IsDir()})
	}
	return out
}

func openTargetPaths(targets []openTarget) []string {
	paths := make([]string, 0, len(targets))
	for _, target := range targets {
		paths = append(paths, target.Path)
	}
	return paths
}

func windowTargetForOpenTarget(target openTarget) mainwin.WindowTarget {
	if target.IsDir {
		return mainwin.NewDirectoryWindowTarget(provider.LocalHostID, target.Path)
	}
	return mainwin.NewFileWindowTarget(provider.LocalHostID, target.Path)
}

func secondInstanceRequestFromArgs(args []string, workingDir string, stat func(string) (os.FileInfo, error)) secondInstanceRequest {
	if hostID, paths, ok := parseSendArgs(args, workingDir); ok {
		return secondInstanceRequest{Send: true, SendHost: hostID, SendPaths: paths}
	}
	if isSendInvocation(args) {
		return secondInstanceRequest{}
	}
	paths := parseOpenArgs(args, workingDir)
	return secondInstanceRequest{
		OpenTargets: resolveOpenTargets(paths, stat),
		NewWindow:   hasOpenFlag(args, "--new-window"),
	}
}

// hasOpenFlag reports whether flag appears before the literal "--" separator.
func hasOpenFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == flag {
			return true
		}
	}
	return false
}

func isSendInvocation(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if args[0] == "send" {
		return true
	}
	// Support callers that include argv[0], matching parseSendArgs.
	if len(args) > 1 && args[1] == "send" {
		base := strings.ToLower(filepath.Base(args[0]))
		if base == "sonar" || base == "sonar.exe" || base == "sonar-cli" || base == "sonar-cli.exe" {
			return true
		}
	}
	return false
}

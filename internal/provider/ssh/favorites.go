package sshprov

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/pkg/sftp"
)

const maxRemoteUserDirsBytes = 64 * 1024

// ProbeDefaultFavorites discovers the remote host's standard user folders over SFTP.
// It returns an error when the remote OS is unknown or cannot be inspected so the
// caller can retry after a later successful connection.
func (p *Provider) ProbeDefaultFavorites(ctx context.Context) ([]provider.Favorite, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cli, err := p.ensureClient(ctx)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	remoteOS := strings.ToLower(strings.TrimSpace(p.hostOS))
	base := strings.TrimSpace(p.homeDir)
	cfgRoot := strings.TrimSpace(p.cfg.RootDir)
	p.mu.Unlock()
	toTransport := func(p string) string {
		if p == "" {
			return ""
		}
		return sftpTransportPath(cleanRemotePath(p))
	}
	base = toTransport(base)
	cfgRoot = toTransport(cfgRoot)

	if remoteOS != "darwin" && remoteOS != "linux" {
		return nil, fmt.Errorf("unsupported remote OS %q", remoteOS)
	}
	if base == "" {
		base = "/"
	}
	base = path.Clean(base)

	remoteHome := ""
	if wd, err := cli.Getwd(); err == nil && wd != "" {
		remoteHome = path.Clean(wd)
	}
	customRoot := false
	if cfgRoot != "" {
		if remoteHome == "" || path.Clean(cfgRoot) != remoteHome {
			customRoot = true
		}
	}

	var xdg map[string]string
	if remoteOS == "linux" && !customRoot {
		homeForXDG := remoteHome
		if homeForXDG == "" {
			homeForXDG = base
		}
		if data, err := readRemoteFileLimited(cli, path.Join(homeForXDG, ".config", "user-dirs.dirs"), maxRemoteUserDirsBytes); err == nil {
			xdg = favorites.ParsePOSIXXDGUserDirs(string(data), base)
		}
	}

	candidates := sshDefaultFavoriteCandidates(remoteOS, base, customRoot, xdg)
	out := make([]provider.Favorite, 0, len(candidates))
	seen := make(map[string]bool, len(candidates))
	for _, cand := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw := strings.TrimSpace(cand.Path)
		if raw == "" {
			continue
		}
		clean := path.Clean(raw)
		if clean == "." {
			continue
		}
		transportPath := sftpTransportPath(clean)
		dedupeKey := clean
		if remoteOS == "darwin" {
			// Default macOS volumes are case-insensitive; avoid listing projects/Projects twice.
			dedupeKey = strings.ToLower(clean)
		}
		if seen[dedupeKey] {
			continue
		}
		info, err := cli.Stat(transportPath)
		if err != nil || !info.IsDir() {
			continue
		}
		seen[dedupeKey] = true
		out = append(out, provider.Favorite{
			Kind:  favorites.NormalizeKind(cand.Kind),
			Label: cand.Label,
			Path:  clean,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no remote default folders found")
	}
	return out, nil
}

func sshDefaultFavoriteCandidates(remoteOS, home string, customRoot bool, xdg map[string]string) []favorites.Candidate {
	home = strings.TrimSpace(home)
	if home == "" {
		return nil
	}
	home = path.Clean(home)
	out := []favorites.Candidate{
		{Kind: favorites.KindHome, Label: "Home", Path: home},
	}
	switch remoteOS {
	case "darwin":
		out = append(out,
			favorites.Candidate{Kind: favorites.KindDesktop, Label: "Desktop", Path: path.Join(home, "Desktop")},
			favorites.Candidate{Kind: favorites.KindDownloads, Label: "Downloads", Path: path.Join(home, "Downloads")},
			favorites.Candidate{Kind: favorites.KindDocuments, Label: "Documents", Path: path.Join(home, "Documents")},
		)
		if !customRoot {
			out = append(out, favorites.Candidate{Kind: favorites.KindApplications, Label: "Applications", Path: "/Applications"})
		}
		out = append(out,
			favorites.Candidate{Kind: favorites.KindProjects, Label: "Projects", Path: path.Join(home, "projects")},
			favorites.Candidate{Kind: favorites.KindProjects, Label: "Projects", Path: path.Join(home, "Projects")},
		)
	case "linux":
		resolve := func(xdgKey, fallback string) string {
			if !customRoot {
				if p, ok := xdg[xdgKey]; ok && strings.TrimSpace(p) != "" {
					return p
				}
			}
			return path.Join(home, fallback)
		}
		out = append(out,
			favorites.Candidate{Kind: favorites.KindDesktop, Label: "Desktop", Path: resolve("XDG_DESKTOP_DIR", "Desktop")},
			favorites.Candidate{Kind: favorites.KindDownloads, Label: "Downloads", Path: resolve("XDG_DOWNLOAD_DIR", "Downloads")},
			favorites.Candidate{Kind: favorites.KindDocuments, Label: "Documents", Path: resolve("XDG_DOCUMENTS_DIR", "Documents")},
			favorites.Candidate{Kind: favorites.KindPictures, Label: "Pictures", Path: resolve("XDG_PICTURES_DIR", "Pictures")},
			favorites.Candidate{Kind: favorites.KindProjects, Label: "Projects", Path: path.Join(home, "projects")},
			favorites.Candidate{Kind: favorites.KindProjects, Label: "Projects", Path: path.Join(home, "Projects")},
		)
	}
	return out
}

func readRemoteFileLimited(cli *sftp.Client, filePath string, limit int64) ([]byte, error) {
	f, err := cli.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("remote file too large")
	}
	return data, nil
}

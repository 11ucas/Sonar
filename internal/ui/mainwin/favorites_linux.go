//go:build linux

package mainwin

import (
	"os"
	"path/filepath"
)

func platformDefaultFavoriteCandidates(home string) []favoriteCandidate {
	if home == "" {
		return nil
	}

	xdgDirs := loadLinuxXDGUserDirs(home)
	resolveXDG := func(xdgKey, fallbackSub string) string {
		if p, ok := xdgDirs[xdgKey]; ok && p != "" {
			return p
		}
		return filepath.Join(home, fallbackSub)
	}

	return []favoriteCandidate{
		{Kind: FavKindHome, Label: "Home", Path: home},
		{Kind: FavKindDesktop, Label: "Desktop", Path: resolveXDG("XDG_DESKTOP_DIR", "Desktop")},
		{Kind: FavKindDownloads, Label: "Downloads", Path: resolveXDG("XDG_DOWNLOAD_DIR", "Downloads")},
		{Kind: FavKindDocuments, Label: "Documents", Path: resolveXDG("XDG_DOCUMENTS_DIR", "Documents")},
		{Kind: FavKindPictures, Label: "Pictures", Path: resolveXDG("XDG_PICTURES_DIR", "Pictures")},
		{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
		{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
	}
}

func loadLinuxXDGUserDirs(home string) map[string]string {
	cfgBase := os.Getenv("XDG_CONFIG_HOME")
	if cfgBase == "" {
		cfgBase = filepath.Join(home, ".config")
	}
	data, err := os.ReadFile(filepath.Join(cfgBase, "user-dirs.dirs"))
	if err != nil {
		return nil
	}
	return parseXDGUserDirs(string(data), home)
}

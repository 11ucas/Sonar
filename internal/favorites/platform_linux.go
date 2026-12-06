//go:build linux

package favorites

import (
	"os"
	"path/filepath"
)

// PlatformDefaultCandidates returns the Linux default sidebar favorites using XDG user-dirs.
func PlatformDefaultCandidates(home string) []Candidate {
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

	return []Candidate{
		{Kind: KindHome, Label: "Home", Path: home},
		{Kind: KindDesktop, Label: "Desktop", Path: resolveXDG("XDG_DESKTOP_DIR", "Desktop")},
		{Kind: KindDownloads, Label: "Downloads", Path: resolveXDG("XDG_DOWNLOAD_DIR", "Downloads")},
		{Kind: KindDocuments, Label: "Documents", Path: resolveXDG("XDG_DOCUMENTS_DIR", "Documents")},
		{Kind: KindPictures, Label: "Pictures", Path: resolveXDG("XDG_PICTURES_DIR", "Pictures")},
		{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
		{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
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
	return ParseXDGUserDirs(string(data), home)
}

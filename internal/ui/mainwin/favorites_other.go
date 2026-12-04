//go:build !darwin && !linux && !windows

package mainwin

import "path/filepath"

func platformDefaultFavoriteCandidates(home string) []favoriteCandidate {
	if home == "" {
		return nil
	}
	return []favoriteCandidate{
		{Kind: FavKindHome, Label: "Home", Path: home},
		{Kind: FavKindDesktop, Label: "Desktop", Path: filepath.Join(home, "Desktop")},
		{Kind: FavKindDownloads, Label: "Downloads", Path: filepath.Join(home, "Downloads")},
		{Kind: FavKindDocuments, Label: "Documents", Path: filepath.Join(home, "Documents")},
		{Kind: FavKindPictures, Label: "Pictures", Path: filepath.Join(home, "Pictures")},
		{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
		{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
	}
}

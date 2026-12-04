//go:build darwin

package mainwin

import "path/filepath"

func platformDefaultFavoriteCandidates(home string) []favoriteCandidate {
	var out []favoriteCandidate
	if home != "" {
		out = append(out,
			favoriteCandidate{Kind: FavKindHome, Label: "Home", Path: home},
			favoriteCandidate{Kind: FavKindDesktop, Label: "Desktop", Path: filepath.Join(home, "Desktop")},
			favoriteCandidate{Kind: FavKindDownloads, Label: "Downloads", Path: filepath.Join(home, "Downloads")},
			favoriteCandidate{Kind: FavKindDocuments, Label: "Documents", Path: filepath.Join(home, "Documents")},
		)
	}
	out = append(out, favoriteCandidate{Kind: FavKindApplications, Label: "Applications", Path: "/Applications"})
	if home != "" {
		out = append(out,
			favoriteCandidate{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
			favoriteCandidate{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
		)
	}
	return out
}

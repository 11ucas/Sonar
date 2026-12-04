//go:build windows

package mainwin

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func platformDefaultFavoriteCandidates(home string) []favoriteCandidate {
	resolveKnown := func(id *windows.KNOWNFOLDERID, fallbackSub string) string {
		if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
			return filepath.Clean(p)
		}
		if home != "" {
			return filepath.Join(home, fallbackSub)
		}
		return ""
	}

	var out []favoriteCandidate
	if home != "" {
		out = append(out, favoriteCandidate{Kind: FavKindHome, Label: "Home", Path: home})
	}
	out = append(out,
		favoriteCandidate{Kind: FavKindDesktop, Label: "Desktop", Path: resolveKnown(windows.FOLDERID_Desktop, "Desktop")},
		favoriteCandidate{Kind: FavKindDownloads, Label: "Downloads", Path: resolveKnown(windows.FOLDERID_Downloads, "Downloads")},
		favoriteCandidate{Kind: FavKindDocuments, Label: "Documents", Path: resolveKnown(windows.FOLDERID_Documents, "Documents")},
		favoriteCandidate{Kind: FavKindPictures, Label: "Pictures", Path: resolveKnown(windows.FOLDERID_Pictures, "Pictures")},
	)
	if home != "" {
		out = append(out,
			favoriteCandidate{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
			favoriteCandidate{Kind: FavKindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
		)
	}
	return out
}

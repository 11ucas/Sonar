//go:build windows

package favorites

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// PlatformDefaultCandidates returns the Windows default sidebar favorites via KnownFolderPath.
func PlatformDefaultCandidates(home string) []Candidate {
	resolveKnown := func(id *windows.KNOWNFOLDERID, fallbackSub string) string {
		if p, err := windows.KnownFolderPath(id, 0); err == nil && p != "" {
			return filepath.Clean(p)
		}
		if home != "" {
			return filepath.Join(home, fallbackSub)
		}
		return ""
	}

	var out []Candidate
	if home != "" {
		out = append(out, Candidate{Kind: KindHome, Label: "Home", Path: home})
	}
	out = append(out,
		Candidate{Kind: KindDesktop, Label: "Desktop", Path: resolveKnown(windows.FOLDERID_Desktop, "Desktop")},
		Candidate{Kind: KindDownloads, Label: "Downloads", Path: resolveKnown(windows.FOLDERID_Downloads, "Downloads")},
		Candidate{Kind: KindDocuments, Label: "Documents", Path: resolveKnown(windows.FOLDERID_Documents, "Documents")},
		Candidate{Kind: KindPictures, Label: "Pictures", Path: resolveKnown(windows.FOLDERID_Pictures, "Pictures")},
	)
	if home != "" {
		out = append(out,
			Candidate{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
			Candidate{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
		)
	}
	return out
}

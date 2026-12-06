//go:build !darwin && !linux && !windows

package favorites

import "path/filepath"

// PlatformDefaultCandidates returns fallback sidebar favorites on other platforms.
func PlatformDefaultCandidates(home string) []Candidate {
	if home == "" {
		return nil
	}
	return []Candidate{
		{Kind: KindHome, Label: "Home", Path: home},
		{Kind: KindDesktop, Label: "Desktop", Path: filepath.Join(home, "Desktop")},
		{Kind: KindDownloads, Label: "Downloads", Path: filepath.Join(home, "Downloads")},
		{Kind: KindDocuments, Label: "Documents", Path: filepath.Join(home, "Documents")},
		{Kind: KindPictures, Label: "Pictures", Path: filepath.Join(home, "Pictures")},
		{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
		{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
	}
}

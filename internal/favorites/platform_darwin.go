//go:build darwin

package favorites

import "path/filepath"

// PlatformDefaultCandidates returns the macOS default sidebar favorites.
func PlatformDefaultCandidates(home string) []Candidate {
	var out []Candidate
	if home != "" {
		out = append(out,
			Candidate{Kind: KindHome, Label: "Home", Path: home},
			Candidate{Kind: KindDesktop, Label: "Desktop", Path: filepath.Join(home, "Desktop")},
			Candidate{Kind: KindDownloads, Label: "Downloads", Path: filepath.Join(home, "Downloads")},
			Candidate{Kind: KindDocuments, Label: "Documents", Path: filepath.Join(home, "Documents")},
		)
	}
	out = append(out, Candidate{Kind: KindApplications, Label: "Applications", Path: "/Applications"})
	if home != "" {
		out = append(out,
			Candidate{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "projects")},
			Candidate{Kind: KindProjects, Label: "Projects", Path: filepath.Join(home, "Projects")},
		)
	}
	return out
}

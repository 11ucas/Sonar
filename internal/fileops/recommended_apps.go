package fileops

import (
	"net/url"
	"path/filepath"
	"strings"
)

// RecommendedApp describes an application recommended by the OS for opening a file.
type RecommendedApp struct {
	Name string
	ID   string
	Path string
}

// RecommendedAppsForFile returns OS-recommended applications for opening path,
// placing the OS default application first when available.
func RecommendedAppsForFile(path string) []RecommendedApp {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	return recommendedAppsForFile(path)
}

// AppStoreURLForFile returns the macOS App Store deep-link URL to search for apps
// supporting the file's extension, or the App Store home URL when extensionless.
func AppStoreURLForFile(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(path))), ".")
	if ext == "" {
		return "macappstore://"
	}
	return "macappstore://ax.search.itunes.apple.com/WebObjects/MZSearch.woa/wa/search?q=" + url.QueryEscape(ext)
}

//go:build (!darwin && !linux && !windows) || ios || android

package fileops

func recommendedAppsForFile(string) []RecommendedApp {
	return nil
}

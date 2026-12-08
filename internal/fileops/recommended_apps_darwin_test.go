//go:build darwin && !ios

package fileops

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestDarwinRecommendedAppsForFile(t *testing.T) {
	dir := t.TempDir()
	txtPath := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(txtPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			apps := RecommendedAppsForFile(txtPath)
			if len(apps) == 0 {
				t.Errorf("expected at least one recommended app for %s", txtPath)
			}
		}()
	}
	wg.Wait()
}

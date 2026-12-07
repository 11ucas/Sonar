//go:build darwin || windows

package search

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestNativeSystemSearch(t *testing.T) {
	scope := os.Getenv("SONAR_NATIVE_SEARCH_ROOT")
	if scope == "" {
		t.Skip("set SONAR_NATIVE_SEARCH_ROOT to a directory indexed by the OS")
	}
	root, err := os.MkdirTemp(scope, "sonarsearch")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	dir := filepath.Join(root, "预算文件夹")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := writeSearchFixture(t, dir, "report.txt", "sonarquartzneedle\n")
	chineseFile := writeSearchFixture(t, dir, "中文索引测试.txt", "separate fixture\n")
	outside := writeSearchFixture(t, scope, filepath.Base(root)+"outside-report.txt", "sonarquartzneedle\n")
	t.Cleanup(func() { _ = os.Remove(outside) })

	requestSpotlightImport := func() {
		if runtime.GOOS != "darwin" {
			return
		}
		importCtx, stopImport := context.WithTimeout(t.Context(), 15*time.Second)
		defer stopImport()
		if output, err := exec.CommandContext(importCtx, "/usr/bin/mdimport", "-i", root, dir, file, chineseFile, outside).CombinedOutput(); err != nil {
			t.Logf("Spotlight import request: %v %s", err, output)
		}
	}
	requestSpotlightImport()
	e := New(nil)
	e.ConfigureSystemSearch([]string{root})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	waitFor := func(query, want string) {
		t.Helper()
		for attempt := 0; ; attempt++ {
			result := e.QuerySystem(ctx, query, 24)
			if len(result.Hits) == 1 && pathKey(result.Hits[0].Path) == pathKey(want) {
				return
			}
			if attempt > 0 && attempt%5 == 0 {
				requestSpotlightImport()
			}
			select {
			case <-ctx.Done():
				probe, stop := context.WithTimeout(context.Background(), 4*time.Second)
				defer stop()
				paths, err := e.system.paths(probe, e.searchRoots, ParseQuery(query), 24)
				if runtime.GOOS == "darwin" {
					output, probeErr := exec.CommandContext(probe, "/usr/bin/mdutil", "-s", scope).CombinedOutput()
					t.Logf("system mdutil probe: %v %q", probeErr, output)
					output, probeErr = exec.CommandContext(probe, "/usr/bin/mdfind", "-onlyin", root, `kMDItemFSName == "*report*"cd`).CombinedOutput()
					t.Logf("system mdfind probe: %v %q", probeErr, output)
					output, probeErr = exec.CommandContext(probe, "/usr/bin/mdls", "-name", "kMDItemFSName", file).CombinedOutput()
					t.Logf("system mdls probe: %v %q", probeErr, output)
				}
				t.Fatalf("system query %q: want %q, got %+v; native paths=%v error=%v", query, want, result, paths, err)
			case <-time.After(time.Second):
			}
		}
	}
	waitFor("report", file)
	waitFor("中文", chineseFile)
	waitFor("/预算", dir)
	waitFor("?sonarquartzneedle", file)
	if err := os.Rename(file, filepath.Join(dir, "moved-name.txt")); err != nil {
		t.Fatal(err)
	}
	if result := e.QuerySystem(ctx, "report", 24); len(result.Hits) != 0 {
		t.Fatalf("result included stale paths after move: %+v", result)
	}
}

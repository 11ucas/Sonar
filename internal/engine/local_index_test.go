package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/search"
)

func TestLocalSearchIndexLifecycleOnNonNativeHost(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "nas-report.md")
	if err := os.WriteFile(target, []byte("# NAS Report\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(t.TempDir(), "index.db")
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.SearchIndexMode = config.SearchIndexAuto

	eng, err := New(cfg, Options{
		DBPath:         dbPath,
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	// Simulate Linux (no Spotlight / Windows Search backend).
	eng.Search.DisableNativeSystemSearch()
	if !eng.LocalSearchIndexSupported() {
		t.Fatal("expected LocalSearchIndexSupported()=true when native search is absent")
	}

	if !eng.StartLocalSearchIndex(LocalIndexOptions{}) {
		t.Fatal("expected StartLocalSearchIndex to start on non-native host")
	}

	deadline := time.Now().Add(5 * time.Second)
	var res search.Result
	for time.Now().Before(deadline) {
		res = eng.Search.QuerySystem(context.Background(), "nas-report", 10)
		if res.Status == search.Complete && len(res.Hits) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if res.Status != search.Complete || len(res.Hits) != 1 || res.Hits[0].Path != target {
		t.Fatalf("expected indexed hit %q, got %+v", target, res)
	}

	// Disabling stops the worker and turns off global path search immediately.
	eng.SetLocalSearchIndexEnabled(false)
	if eng.Config.SearchIndexMode != config.SearchIndexOff || eng.Search.HasPathIndex() {
		t.Fatalf("expected path index disabled, mode=%q hasPath=%v", eng.Config.SearchIndexMode, eng.Search.HasPathIndex())
	}
	if got := eng.Search.QuerySystem(context.Background(), "nas-report", 10); got.Status != search.Unavailable {
		t.Fatalf("expected Unavailable after disabling local search index, got %+v", got)
	}
	eng.Close()

	// Reopening a fresh CLI-style engine can serve cached SQLite rows immediately.
	cfg2 := config.Default()
	cfg2.IndexRoots = []string{root}
	eng2, err := New(cfg2, Options{
		DBPath:         dbPath,
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng2.Close()
	eng2.Search.DisableNativeSystemSearch()
	if !eng2.EnableCachedLocalSearchIndex(context.Background()) {
		t.Fatal("expected EnableCachedLocalSearchIndex to succeed from persisted DB")
	}
	if got := eng2.Search.QuerySystem(context.Background(), "nas-report", 10); got.Status != search.Complete || len(got.Hits) != 1 || got.Hits[0].Path != target {
		t.Fatalf("expected cached CLI search hit %q, got %+v", target, got)
	}
}

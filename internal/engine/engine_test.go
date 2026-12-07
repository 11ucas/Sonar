package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/search"
)

func TestSearchStartupAndExplicitClassification(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	file := filepath.Join(root, "invoice.txt")
	if err := os.WriteFile(file, []byte("needle"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.AI.Enabled = false
	eng, err := New(cfg, Options{DBPath: ":memory:", IdentityDir: t.TempDir(), DisableConnect: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if count := eng.Store.TotalFiles(ctx, "local"); count != 0 {
		t.Fatalf("startup read or indexed file metadata: %d rows", count)
	}
	result := eng.Search.Query(ctx, search.Request{Directory: root, Query: "?needle"}, nil)
	if len(result.Hits) != 1 || result.Hits[0].Path != file {
		t.Fatalf("live search: %+v", result)
	}
	if count := eng.Store.TotalFiles(ctx, "local"); count != 0 {
		t.Fatalf("live search persisted file metadata: %d rows", count)
	}
	if _, err := eng.AI.ClassifyDirectories(ctx, []string{root}); err != nil {
		t.Fatal(err)
	}
	if count := eng.Store.TotalFiles(ctx, "local"); count != 1 {
		t.Fatalf("explicit classification discovered %d files, want 1", count)
	}
}

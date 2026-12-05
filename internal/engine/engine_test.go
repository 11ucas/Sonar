package engine

import (
	"context"
	"testing"

	"github.com/11ucas/sonar/internal/config"
)

func TestStartIndexingIsIdempotentWhenDeferred(t *testing.T) {
	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	cfg.AI.Enabled = false

	eng, err := New(cfg, Options{
		DBPath:        ":memory:",
		IdentityDir:   t.TempDir(),
		DeferIndexing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	if eng.IndexingStarted() {
		t.Fatal("deferred engine started indexing during construction")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if !eng.StartIndexing(ctx) {
		t.Fatal("first StartIndexing call did not start indexing")
	}
	if !eng.IndexingStarted() {
		t.Fatal("engine did not record that indexing started")
	}
	if eng.StartIndexing(ctx) {
		t.Fatal("second StartIndexing call was not idempotent")
	}
}

func TestIndexingStartsImmediatelyByDefault(t *testing.T) {
	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	cfg.AI.Enabled = false

	eng, err := New(cfg, Options{
		DBPath:      ":memory:",
		IdentityDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	if !eng.IndexingStarted() {
		t.Fatal("default engine did not start indexing")
	}
}

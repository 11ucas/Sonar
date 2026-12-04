package index

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/11ucas/sonar/internal/store"
)

func TestScanAllIncrementalDiffAndIgnorePrefixes(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "index.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed files + an ignored subdir
	f1 := filepath.Join(root, "alpha.go")
	f2 := filepath.Join(root, "beta.md")
	ignoredDir := filepath.Join(root, "internal_data")
	if err := os.MkdirAll(ignoredDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ignoredFile := filepath.Join(ignoredDir, "sonar.db")
	for _, p := range []string{f1, f2, ignoredFile} {
		if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var updateCalls atomic.Int32
	var statusCalls atomic.Int32
	idx := New(st, []string{root}, []string{".git"}, func() {
		updateCalls.Add(1)
	})
	idx.SetOnStatusChanged(func() {
		statusCalls.Add(1)
	})
	idx.SetIgnorePrefixes(ignoredDir)

	// 1st scan: indexes root + alpha.go + beta.md, skips ignoredDir, fires onUpdated once (not twice!).
	idx.ScanAll(ctx)
	if updateCalls.Load() != 1 {
		t.Fatalf("expected 1 onUpdated call after initial scan, got %d", updateCalls.Load())
	}
	if statusCalls.Load() != 2 {
		t.Fatalf("expected 2 onStatusChanged calls (start+finish), got %d", statusCalls.Load())
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", f1); !ok {
		t.Fatalf("expected alpha.go to be indexed")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", ignoredFile); ok {
		t.Fatalf("expected ignored prefix file to be excluded from index")
	}

	// 2nd scan with no filesystem changes: skips unchanged rows and does NOT fire heavy onUpdated!
	idx.ScanAll(ctx)
	if updateCalls.Load() != 1 {
		t.Fatalf("expected 0 extra onUpdated calls when nothing changed, got total=%d", updateCalls.Load())
	}

	// Delete beta.md and create gamma.py -> 3rd scan updates only changed paths and fires onUpdated.
	if err := os.Remove(f2); err != nil {
		t.Fatal(err)
	}
	f3 := filepath.Join(root, "gamma.py")
	if err := os.WriteFile(f3, []byte("print(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	idx.ScanAll(ctx)
	if updateCalls.Load() != 2 {
		t.Fatalf("expected onUpdated after file add/delete, got %d", updateCalls.Load())
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", f2); ok {
		t.Fatalf("expected deleted beta.md to be pruned from index")
	}
	if _, ok, _ := st.GetFileByPath(ctx, "local", f3); !ok {
		t.Fatalf("expected new gamma.py to be indexed")
	}
}

package dircount

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func waitForCount(t *testing.T, m *Manager, path string) (int, bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if count, truncated, ok := m.Lookup(path); ok {
			return count, truncated
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("count for %q did not become available", path)
	return 0, false
}

func TestScanCountsImmediateChildren(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := Scan(context.Background(), root)
	if result.Err != nil || !result.Complete {
		t.Fatalf("Scan() = %+v", result)
	}
	if result.Count != 4 || result.Truncated {
		t.Fatalf("Scan() count = %d truncated=%v, want 4 false", result.Count, result.Truncated)
	}
}

func TestScanTruncatesAtEntryCap(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		name := filepath.Join(root, string(rune('a'+i))+".txt")
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldMax := maxEntries
	maxEntries = 4
	t.Cleanup(func() { maxEntries = oldMax })

	result := Scan(context.Background(), root)
	if result.Err != nil || !result.Complete {
		t.Fatalf("Scan() = %+v", result)
	}
	if result.Count != 3 || !result.Truncated {
		t.Fatalf("Scan() count = %d truncated=%v, want 3 true", result.Count, result.Truncated)
	}
}

func TestManagerDeduplicatesScopes(t *testing.T) {
	root := t.TempDir()
	var scans atomic.Int32
	m := NewManager(Options{
		Workers: 1,
		Scan: func(context.Context, string) Result {
			scans.Add(1)
			return Result{Count: 7, Complete: true}
		},
	})
	defer m.Close()

	m.SetScopes(map[string][]string{
		"a": {root},
		"b": {root},
	})
	if count, truncated := waitForCount(t, m, root); count != 7 || truncated {
		t.Fatalf("count = %d truncated=%v, want 7 false", count, truncated)
	}
	if got := scans.Load(); got != 1 {
		t.Fatalf("scan count = %d, want 1", got)
	}
	m.SetScopes(map[string][]string{"a": {root}, "b": {root}})
	if got := scans.Load(); got != 1 {
		t.Fatalf("cached scope refresh rescanned: %d", got)
	}
}

func TestManagerCancelsUnwantedWork(t *testing.T) {
	root := t.TempDir()
	started := make(chan struct{})
	canceled := make(chan struct{})
	m := NewManager(Options{
		Workers: 1,
		Scan: func(ctx context.Context, _ string) Result {
			close(started)
			<-ctx.Done()
			close(canceled)
			return Result{}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("scan did not start")
	}
	m.SetScopes(nil)
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("scan was not canceled")
	}
}

func TestManagerInvalidatesRelatedCache(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	m := NewManager(Options{
		Workers: 1,
		Scan: func(context.Context, string) Result {
			return Result{Count: 4, Complete: true}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	waitForCount(t, m, root)
	m.SetScopes(nil)
	m.Invalidate(child)
	if _, _, ok := m.Lookup(root); ok {
		t.Fatal("invalidating a child left the parent count cache intact")
	}
}

func TestManagerInvalidatingParentKeepsDescendantCountCache(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	m := NewManager(Options{
		Workers: 1,
		Scan: func(context.Context, string) Result {
			return Result{Count: 4, Complete: true}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root, child}})
	waitForCount(t, m, child)
	m.SetScopes(nil)
	m.Invalidate(root)
	if _, _, ok := m.Lookup(root); ok {
		t.Fatal("invalidating the changed directory left its count cache intact")
	}
	if got, _, ok := m.Lookup(child); !ok || got != 4 {
		t.Fatalf("invalidating a parent should keep unchanged descendant counts, got %d ok=%v", got, ok)
	}
}

func TestManagerRefreshesExpiredVisibleCount(t *testing.T) {
	root := t.TempDir()
	var scans atomic.Int32
	m := NewManager(Options{
		Workers:  1,
		CacheTTL: 10 * time.Millisecond,
		Scan: func(context.Context, string) Result {
			scans.Add(1)
			return Result{Count: 1, Complete: true}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	waitForCount(t, m, root)
	time.Sleep(20 * time.Millisecond)
	if _, _, ok := m.Lookup(root); ok {
		t.Fatal("expired cache was returned")
	}
	waitForCount(t, m, root)
	if got := scans.Load(); got < 2 {
		t.Fatalf("expired visible count was not rescanned: %d scans", got)
	}
}

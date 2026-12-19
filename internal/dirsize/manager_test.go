package dirsize

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func waitForSize(t *testing.T, m *Manager, path string) int64 {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if size, ok := m.Lookup(path); ok {
			return size
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("size for %q did not become available", path)
	return 0
}

func TestManagerDeduplicatesScopesAndPublishesSubtrees(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	var scans atomic.Int32
	m := NewManager(Options{
		Workers: 1,
		Scan: func(context.Context, string, Budget) Result {
			scans.Add(1)
			return Result{Bytes: 10, Complete: true, Sizes: map[string]int64{root: 10, child: 4}}
		},
	})
	defer m.Close()

	m.SetScopes(map[string][]string{
		"a": {root},
		"b": {root},
	})
	if got := waitForSize(t, m, root); got != 10 {
		t.Fatalf("root size = %d, want 10", got)
	}
	if got := waitForSize(t, m, child); got != 4 {
		t.Fatalf("child size = %d, want 4", got)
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
		Scan: func(ctx context.Context, _ string, _ Budget) Result {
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
		Scan: func(context.Context, string, Budget) Result {
			return Result{Bytes: 10, Complete: true, Sizes: map[string]int64{root: 10, child: 4}}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	waitForSize(t, m, child)
	m.SetScopes(nil)
	m.Invalidate(child)
	if _, ok := m.Lookup(root); ok {
		t.Fatal("invalidating a child left the parent cache intact")
	}
}

func TestManagerInvalidatingParentKeepsDescendantCache(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	m := NewManager(Options{
		Workers: 1,
		Scan: func(context.Context, string, Budget) Result {
			return Result{Bytes: 10, Complete: true, Sizes: map[string]int64{root: 10, child: 4}}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	waitForSize(t, m, child)
	m.SetScopes(nil)
	m.Invalidate(root)
	if _, ok := m.Lookup(root); ok {
		t.Fatal("invalidating the changed directory left its cache intact")
	}
	if got, ok := m.Lookup(child); !ok || got != 4 {
		t.Fatalf("invalidating a parent should keep unchanged descendant sizes, got %d ok=%v", got, ok)
	}
}

func TestManagerDisableClearsCache(t *testing.T) {
	root := t.TempDir()
	m := NewManager(Options{
		Workers: 1,
		Scan: func(context.Context, string, Budget) Result {
			return Result{Bytes: 10, Complete: true}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	waitForSize(t, m, root)
	m.SetEnabled(false)
	if _, ok := m.Lookup(root); ok {
		t.Fatal("disabled manager retained a cached size")
	}
}

func TestManagerRefreshesExpiredVisibleSize(t *testing.T) {
	root := t.TempDir()
	var scans atomic.Int32
	m := NewManager(Options{
		Workers:  1,
		CacheTTL: 10 * time.Millisecond,
		Scan: func(context.Context, string, Budget) Result {
			scans.Add(1)
			return Result{Bytes: 10, Complete: true}
		},
	})
	defer m.Close()
	m.SetScopes(map[string][]string{"a": {root}})
	waitForSize(t, m, root)
	time.Sleep(20 * time.Millisecond)
	if _, ok := m.Lookup(root); ok {
		t.Fatal("expired cache was returned")
	}
	waitForSize(t, m, root)
	if got := scans.Load(); got < 2 {
		t.Fatalf("expired visible size was not rescanned: %d scans", got)
	}
}

package space

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st), st
}

func TestAddDedupeAndPersistsPastOldExpiry(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })
	first, err := svc.AddRefs(ctx, []Ref{{HostID: "local", Path: "/a", Name: "a.txt"}})
	if err != nil || len(first.Added) != 1 || first.Skipped != 0 {
		t.Fatalf("first add = %+v, %v", first, err)
	}
	now = now.Add(2 * time.Minute)
	dup, err := svc.AddRefs(ctx, []Ref{{HostID: "local", Path: "/a", Name: "a.txt"}, {HostID: "remote", Path: "/b", Name: "b.txt"}})
	if err != nil || len(dup.Added) != 1 || dup.Skipped != 1 {
		t.Fatalf("dup add = %+v, %v", dup, err)
	}
	// References never expire: even far in the future both entries remain.
	now = now.Add(30 * 24 * time.Hour)
	items, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v, want 2 persistent refs", items)
	}
}

func TestRemoveNeverTouchesSourceFile(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	srcDir := t.TempDir()
	srcFile := filepath.Join(srcDir, "keep.txt")
	if err := os.WriteFile(srcFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.AddRefs(ctx, []Ref{{HostID: "local", Path: srcFile, Name: "keep.txt"}})
	items, _ := svc.List(ctx)
	if len(items) != 1 {
		t.Fatalf("staged = %d, want 1", len(items))
	}
	removed, err := svc.Remove(ctx, []string{items[0].ID})
	if err != nil || len(removed) != 1 {
		t.Fatalf("remove = %+v, %v", removed, err)
	}
	if _, err := os.Stat(srcFile); err != nil {
		t.Fatalf("source file must remain after unstaging: %v", err)
	}
	items, _ = svc.List(ctx)
	if len(items) != 0 {
		t.Fatalf("staged after remove = %+v", items)
	}
}

func TestRemapAndRemoveMatching(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	now := time.Now()
	svc.SetClock(func() time.Time { return now })
	_, _ = svc.AddRefs(ctx, []Ref{
		{HostID: "local", Path: "/src/dir", Name: "dir", IsDir: true},
		{HostID: "local", Path: "/src/dir/a.txt", Name: "a.txt"},
		{HostID: "local", Path: "/other/b.txt", Name: "b.txt"},
	})
	if err := svc.RemapRefs(ctx, "local", "/src/dir", "/dst/dir2", "dir2", true); err != nil {
		t.Fatal(err)
	}
	items, _ := svc.List(ctx)
	paths := map[string]string{}
	for _, it := range items {
		paths[it.Path] = it.Name
	}
	if paths["/dst/dir2"] != "dir2" || paths["/dst/dir2/a.txt"] != "a.txt" || paths["/other/b.txt"] != "b.txt" {
		t.Fatalf("remapped paths = %+v", paths)
	}
	removed, err := svc.RemoveMatching(ctx, "local", []string{"/dst/dir2"}, true)
	if err != nil || len(removed) != 2 {
		t.Fatalf("removed = %d, %v", len(removed), err)
	}
	items, _ = svc.List(ctx)
	if len(items) != 1 || items[0].Path != "/other/b.txt" {
		t.Fatalf("remaining = %+v", items)
	}
}

func TestSubscriberCanReenterServiceWithoutDeadlock(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })
	events := make(chan int, 4)
	svc.Subscribe(func(ev Event) {
		items, err := svc.List(ctx)
		if err != nil {
			t.Errorf("subscriber List: %v", err)
			return
		}
		events <- len(items)
	})
	if _, err := svc.AddRefs(ctx, []Ref{{HostID: "local", Path: "/a", Name: "a"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-events:
		if n != 1 {
			t.Fatalf("subscriber saw %d items, want 1", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("AddRefs deadlocked with a re-entering subscriber")
	}
	items, _ := svc.List(ctx)
	if _, err := svc.Remove(ctx, []string{items[0].ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-events:
		if n != 0 {
			t.Fatalf("subscriber after remove saw %d items, want 0", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Remove deadlocked with a re-entering subscriber")
	}
}

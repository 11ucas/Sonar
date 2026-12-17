package space

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st, t.TempDir()), st
}

func TestGroupBurstsUsesAdjacentGaps(t *testing.T) {
	base := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	items := []Item{
		{ID: "a", AddedAt: base},
		{ID: "b", AddedAt: base.Add(4 * time.Minute)},
		{ID: "c", AddedAt: base.Add(8 * time.Minute)},
		{ID: "d", AddedAt: base.Add(15 * time.Minute)},
	}
	groups := GroupBursts(items, BurstGap)
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(groups))
	}
	if len(groups[0].Items) != 1 || len(groups[1].Items) != 3 {
		t.Fatalf("group sizes = %d,%d, want 1,3", len(groups[0].Items), len(groups[1].Items))
	}
	if !groups[1].Start.Equal(base) || !groups[1].End.Equal(base.Add(8*time.Minute)) {
		t.Fatalf("group range = %v..%v", groups[1].Start, groups[1].End)
	}
}

func TestActiveBurstHidesAfterFiveMinutes(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 10, 0, 0, time.UTC)
	items := []Item{
		{ID: "new", AddedAt: now.Add(-4 * time.Minute)},
		{ID: "old", AddedAt: now.Add(-20 * time.Minute)},
	}
	g, ok := ActiveBurst(items, now, BurstGap, ActiveWindow)
	if !ok || len(g.Items) != 1 || g.Items[0].ID != "new" {
		t.Fatalf("active burst = %+v, %v", g, ok)
	}
	if _, ok := ActiveBurst(items, now.Add(time.Minute), BurstGap, ActiveWindow); ok {
		t.Fatal("burst must hide at the five minute boundary")
	}
}

func TestAddDedupeAndPerItemExpiry(t *testing.T) {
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
	// First item expires 7 days after its own add time; second lives two minutes longer.
	now = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	items, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Path != "/b" {
		t.Fatalf("items after first expiry = %+v", items)
	}
	now = now.Add(2 * time.Minute)
	items, _ = svc.List(ctx)
	if len(items) != 0 {
		t.Fatalf("items after second expiry = %+v", items)
	}
	// References are not source copies and expiry never deletes the source path.
	if _, err := os.Stat("/a"); err == nil {
		t.Fatal("unexpected /a")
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

func TestArchiveCreatesManagedExpiringFile(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return now })
	srcDir := t.TempDir()
	srcFile := filepath.Join(srcDir, "hello.txt")
	if err := os.WriteFile(srcFile, []byte("hello space"), 0o644); err != nil {
		t.Fatal(err)
	}
	lp := local.New(nil)
	reg := provider.NewRegistry()
	reg.Register(lp)
	if _, err := svc.AddRefs(ctx, []Ref{{HostID: provider.LocalHostID, Path: srcFile, Name: "hello.txt"}}); err != nil {
		t.Fatal(err)
	}
	items, _ := svc.List(ctx)
	arch := NewArchiveService(svc, reg)
	item, err := arch.Archive(ctx, items, fileops.ArchiveFormatZip, ArchiveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != KindManaged || item.Name != "hello.zip" {
		t.Fatalf("archive item = %+v", item)
	}
	if info, err := os.Stat(item.Path); err != nil || info.Size() == 0 {
		t.Fatalf("archive file missing: %v", err)
	}
	// Source reference remains staged.
	all, _ := svc.List(ctx)
	if len(all) != 2 {
		t.Fatalf("staged count = %d, want 2", len(all))
	}
	// Archive expires after seven days and removes its real file.
	now = now.Add(DefaultRetention)
	all, _ = svc.List(ctx)
	if len(all) != 0 {
		t.Fatalf("staged after expiry = %+v", all)
	}
	if _, err := os.Stat(item.Path); !os.IsNotExist(err) {
		t.Fatalf("archive file should be removed, err=%v", err)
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
	now = now.Add(DefaultRetention + time.Second)
	if _, err := svc.List(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-events:
		if n != 0 {
			t.Fatalf("subscriber after expiry saw %d items, want 0", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expiry notification deadlocked with a re-entering subscriber")
	}
}

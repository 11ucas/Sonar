package space

import (
	"context"
	"testing"

	"github.com/11ucas/sonar/internal/transfer"
)

func TestScanConflictsAndPerItemPolicies(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, b, c := newOpsFixture(t)
	a.put("/one", "same.txt", "from-a")
	b.put("/two", "same.txt", "from-b")
	c.put("/dest", "same.txt", "existing")
	_, _ = svc.AddRefs(ctx, []Ref{
		{HostID: "host-a", Path: "/one/same.txt", Name: "same.txt"},
		{HostID: "host-b", Path: "/two/same.txt", Name: "same.txt"},
	})
	items, _ := svc.List(ctx)
	conflicts, err := ops.ScanConflicts(ctx, items, "host-c", "/dest")
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) < 1 {
		t.Fatalf("expected conflict for existing destination file, got %+v", conflicts)
	}
	// One item keeps both (rename), the other skips; existing stays untouched.
	policies := map[string]transfer.ConflictPolicy{}
	for _, it := range items {
		if it.HostID == "host-a" {
			policies[it.Path] = transfer.ConflictRename
		} else {
			policies[it.Path] = transfer.ConflictSkip
		}
	}
	res, err := ops.MoveItemsWithPolicies(ctx, items, "host-c", "/dest", transfer.ConflictRename, policies)
	if err != nil {
		t.Fatal(err)
	}
	if res.CompletedCount() != 1 || len(res.Items)-res.CompletedCount() != 1 {
		t.Fatalf("result = %+v", res)
	}
	if got, ok := c.get("/dest/same.txt"); !ok || got != "existing" {
		t.Fatalf("existing target changed: %q %v", got, ok)
	}
	if got, ok := c.get("/dest/same copy.txt"); !ok || got != "from-a" {
		t.Fatalf("renamed copy = %q %v", got, ok)
	}
	if _, ok := a.get("/one/same.txt"); ok {
		t.Fatal("moved source should be gone")
	}
	if _, ok := b.get("/two/same.txt"); !ok {
		t.Fatal("skipped source should remain")
	}
}

func TestSameHostOverwriteReplacesDirectory(t *testing.T) {
	ctx := context.Background()
	ops, svc, _, a, _, _ := newOpsFixture(t)
	a.put("/src/docs", "new.md", "new")
	a.put("/dest/docs", "old.md", "old")
	_, _ = svc.AddRefs(ctx, []Ref{{HostID: "host-a", Path: "/src/docs", Name: "docs", IsDir: true}})
	items, _ := svc.List(ctx)
	res, err := ops.MoveItems(ctx, items, "host-a", "/dest", transfer.ConflictOverwrite)
	if err != nil {
		t.Fatal(err)
	}
	if res.FailedCount() != 0 || res.CompletedCount() != 1 {
		t.Fatalf("result = %+v", res)
	}
	if got, ok := a.get("/dest/docs/new.md"); !ok || got != "new" {
		t.Fatalf("new dir contents = %q %v", got, ok)
	}
	if _, ok := a.get("/dest/docs/old.md"); ok {
		t.Fatal("overwrite should replace existing directory instead of merging")
	}
	if _, ok := a.get("/src/docs/new.md"); ok {
		t.Fatal("source should be moved, not copied")
	}
}

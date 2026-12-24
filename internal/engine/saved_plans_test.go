package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/plans"
	"github.com/11ucas/sonar/internal/provider"
)

func enginePlanSide(p string) compare.Side {
	return compare.Side{HostID: provider.LocalHostID, Path: p}
}

func TestEngineSavedPlanRunPersistsAndReloadsAfterRestart(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	left := filepath.Join(tmp, "left")
	right := filepath.Join(tmp, "right")
	for _, d := range []string{left, right} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(left, "a.txt"), []byte("engine-plan"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Language = "en"
	cfg.IndexRoots = []string{tmp}
	opts := Options{
		DBPath:             filepath.Join(tmp, "index.db"),
		IdentityDir:        filepath.Join(tmp, "identity"),
		UserPluginsDir:     filepath.Join(tmp, "plugins"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	}
	eng, err := New(cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	plan, err := eng.CreateSavedPlan(ctx, plans.Input{
		Name: "Engine backup",
		Left: enginePlanSide(left), Right: enginePlanSide(right),
		Hash: true, DeleteExtras: true,
	})
	if err != nil {
		_ = eng.Close()
		t.Fatal(err)
	}
	res, err := eng.RunSavedPlan(ctx, plan.ID)
	if err != nil || res == nil || res.Status != plans.StatusSuccess || res.BatchID == "" {
		_ = eng.Close()
		t.Fatalf("engine run = %+v err=%v", res, err)
	}
	data, err := os.ReadFile(filepath.Join(right, "a.txt"))
	if err != nil || string(data) != "engine-plan" {
		_ = eng.Close()
		t.Fatalf("target = %q err=%v", data, err)
	}
	ops, err := eng.Store.ListOperationsByBatch(ctx, res.BatchID)
	if err != nil || len(ops) != 1 || ops[0].Source != "transfer" {
		_ = eng.Close()
		t.Fatalf("ops = %+v err=%v", ops, err)
	}
	if err := eng.Close(); err != nil {
		t.Fatal(err)
	}

	// Restart on the same DB: plans and their last run result are restored.
	eng2, err := New(cfg, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer eng2.Close()
	got, ok := eng2.GetSavedPlan(plan.ID)
	if !ok || got.Name != "Engine backup" || got.LastStatus != plans.StatusSuccess ||
		got.LastBatchID != res.BatchID || got.LastSummary.Success != 1 || len(eng2.ListSavedPlans()) != 1 {
		t.Fatalf("restored engine plan = %+v ok=%v list=%+v", got, ok, eng2.ListSavedPlans())
	}
}

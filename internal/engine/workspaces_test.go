package engine_test

import (
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
)

func TestWorkspacesSnapshotIsolation(t *testing.T) {
	cfg := config.Default()
	cfg.Workspaces = []config.WorkspaceConfig{{
		ID: "ws-1", Name: "Alpha",
		Members: []config.WorkspaceMemberConfig{{HostID: "local", Path: "/a"}},
	}}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	snap := eng.WorkspacesSnapshot()
	if len(snap) != 1 || len(snap[0].Members) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	snap[0].Name = "Mutated"
	snap[0].Members[0].Path = "/mutated"
	snap = append(snap, config.WorkspaceConfig{ID: "ws-2", Name: "Beta"})
	_ = snap

	fresh := eng.WorkspacesSnapshot()
	if len(fresh) != 1 || fresh[0].Name != "Alpha" || fresh[0].Members[0].Path != "/a" {
		t.Fatalf("snapshot mutation leaked into engine: %+v", fresh)
	}

	eng.SetWorkspaces([]config.WorkspaceConfig{{ID: "ws-9", Name: "Gamma"}})
	got := eng.WorkspacesSnapshot()
	if len(got) != 1 || got[0].ID != "ws-9" {
		t.Fatalf("SetWorkspaces not applied: %+v", got)
	}
}

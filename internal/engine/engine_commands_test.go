package engine

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/execx"
	"github.com/11ucas/sonar/internal/policy"
	"github.com/11ucas/sonar/internal/store"
)

func TestEngineExecServiceDefaultDisabledAndPolicyUpdate(t *testing.T) {
	cfg := config.Default()
	if cfg.Policy.Enabled || cfg.Policy.Exec.Enabled {
		t.Fatal("default policy must keep exec disabled")
	}
	eng, err := New(cfg, Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	if eng.PolicyGuard == nil || eng.Exec == nil {
		t.Fatal("engine must initialize policy guard and execx service")
	}
	if err := eng.Exec.Availability("local"); !errors.Is(err, policy.ErrExecDisabled) {
		t.Fatalf("default availability = %v, want ErrExecDisabled", err)
	}
	res, err := eng.Exec.Exec(context.Background(), execx.Request{HostID: "local", Dir: t.TempDir(), Command: "echo hi"})
	if !errors.Is(err, policy.ErrExecDisabled) || res.Outcome != execx.OutcomeBlocked {
		t.Fatalf("default exec = %+v, %v", res, err)
	}

	enabled := config.DefaultPolicyConfig()
	enabled.Enabled = true
	enabled.Exec.Enabled = true
	enabled.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermExec})
	eng.UpdatePolicyConfig(enabled)
	if err := eng.Exec.Availability("local"); err != nil {
		t.Fatalf("enabled availability = %v", err)
	}
	cmd := "echo hi"
	if runtime.GOOS == "windows" {
		cmd = "Write-Output 'hi'"
	}
	res, err = eng.Exec.Exec(context.Background(), execx.Request{HostID: "local", Dir: t.TempDir(), Command: cmd})
	if err != nil {
		t.Fatalf("enabled exec: %v", err)
	}
	if res.Outcome != execx.OutcomeSuccess || !strings.Contains(res.Stdout, "hi") {
		t.Fatalf("enabled exec result = %+v", res)
	}
	rows, err := eng.Store.ListOperations(context.Background(), store.OperationFilter{Source: store.OperationSourceExec})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("audit rows = %d, want 2 (blocked + success)", len(rows))
	}

	// Unsupported capability hosts report ErrUnsupported while policy allows them.
	enabled.SetHostRule(config.PolicyHostRule{HostID: "daemon-test", Permission: config.PolicyHostPermExec})
	eng.UpdatePolicyConfig(enabled)
	if err := eng.Exec.Availability("daemon-test"); !errors.Is(err, execx.ErrHostNotFound) {
		t.Fatalf("missing host availability = %v, want ErrHostNotFound", err)
	}
}

func TestEngineToolActionsUpsertAndSnapshot(t *testing.T) {
	cfg := config.Default()
	eng, err := New(cfg, Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	actions := eng.UpsertToolAction(config.ToolActionConfig{Name: " Build ", Aliases: []string{"b"}, Command: " go build ./... "})
	if len(actions) != 1 || actions[0].Name != "Build" || actions[0].Command != "go build ./..." {
		t.Fatalf("upsert action = %+v", actions)
	}
	eng.UpsertToolAction(config.ToolActionConfig{Name: "build", Aliases: []string{"compile"}, Command: "go build -o out"})
	got := eng.ToolActions()
	if len(got) != 1 || got[0].Command != "go build -o out" || len(got[0].Aliases) != 1 || got[0].Aliases[0] != "compile" {
		t.Fatalf("tool actions = %+v", got)
	}
	// Mutating the returned copy must not affect engine config.
	got[0].Aliases[0] = "mutated"
	snap := eng.SnapshotConfig()
	if len(snap.ToolActions) != 1 || snap.ToolActions[0].Aliases[0] != "compile" || snap.ToolActions[0].Command != "go build -o out" {
		t.Fatalf("snapshot tool actions = %+v", snap.ToolActions)
	}
}

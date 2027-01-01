package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeToolActions(t *testing.T) {
	got := NormalizeToolActions([]ToolActionConfig{
		{Name: "  Build  ", Aliases: []string{" build ", "b", "B", "build", ""}, Command: " go build ./... ", Description: " compile "},
		{Name: "build", Aliases: []string{"other"}, Command: "echo dup"},
		{Name: "", Aliases: []string{"x"}, Command: "echo no-name"},
		{Name: "no-command", Command: "   "},
		{Name: "bad\x00name", Command: "echo bad"},
		{Name: "bad-command", Command: "echo\x00bad"},
		{Name: "Deploy", Aliases: []string{"d", "d"}, Command: " ./deploy.sh ", Description: " ship "},
	})
	want := []ToolActionConfig{
		{Name: "Build", Aliases: []string{"b"}, Command: "go build ./...", Description: "compile"},
		{Name: "Deploy", Aliases: []string{"d"}, Command: "./deploy.sh", Description: "ship"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizeToolActions = %#v, want %#v", got, want)
	}
	if NormalizeToolActions(nil) != nil {
		t.Fatal("nil actions should normalize to nil")
	}
}

func TestFindUpsertToolAction(t *testing.T) {
	actions := NormalizeToolActions([]ToolActionConfig{
		{Name: "Build", Aliases: []string{"b"}, Command: "go build"},
		{Name: "Test", Aliases: []string{"t", "check"}, Command: "go test"},
	})
	if a, ok := FindToolAction(actions, " BUILD "); !ok || a.Command != "go build" {
		t.Fatalf("find by name = %+v ok=%v", a, ok)
	}
	if a, ok := FindToolAction(actions, "CHECK"); !ok || a.Name != "Test" {
		t.Fatalf("find by alias = %+v ok=%v", a, ok)
	}
	if _, ok := FindToolAction(actions, "missing"); ok {
		t.Fatal("missing query should not match")
	}
	if _, ok := FindToolAction(actions, "  "); ok {
		t.Fatal("blank query should not match")
	}

	updated := UpsertToolAction(actions, ToolActionConfig{Name: " build ", Aliases: []string{"compile"}, Command: "go build -o bin"})
	if len(updated) != 2 || updated[0].Command != "go build -o bin" || !reflect.DeepEqual(updated[0].Aliases, []string{"compile"}) {
		t.Fatalf("upsert replace = %+v", updated)
	}
	added := UpsertToolAction(updated, ToolActionConfig{Name: "Lint", Aliases: []string{"l"}, Command: "go vet ./..."})
	if len(added) != 3 || added[2].Name != "Lint" {
		t.Fatalf("upsert append = %+v", added)
	}
	unchanged := UpsertToolAction(added, ToolActionConfig{Name: "Broken", Command: "  "})
	if !reflect.DeepEqual(unchanged, added) {
		t.Fatalf("invalid upsert changed list: %+v", unchanged)
	}
}

func TestToolActionsTOMLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ToolActions = []ToolActionConfig{
		{Name: " Build ", Aliases: []string{"b", " build ", "compile"}, Command: " go build ./... ", Description: " compile "},
		{Name: "Deploy", Aliases: []string{"d"}, Command: "./deploy.sh"},
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[[tool_actions]]") || !strings.Contains(string(raw), `aliases = ["b", "compile"]`) {
		t.Fatalf("tool_actions section missing:\n%s", raw)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ToolActionConfig{
		{Name: "Build", Aliases: []string{"b", "compile"}, Command: "go build ./...", Description: "compile"},
		{Name: "Deploy", Aliases: []string{"d"}, Command: "./deploy.sh"},
	}
	if !reflect.DeepEqual(reloaded.ToolActions, want) {
		t.Fatalf("tool_actions roundtrip = %#v, want %#v", reloaded.ToolActions, want)
	}
}

func TestLoadNormalizesToolActions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`[[tool_actions]]
name = "  Lint  "
aliases = ["l", " l ", ""]
command = "  go vet ./...  "

[[tool_actions]]
name = "Broken"
command = "   "
`)
	if err := os.WriteFile(filepath.Join(ConfigDir(), "config.toml"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []ToolActionConfig{{Name: "Lint", Aliases: []string{"l"}, Command: "go vet ./..."}}
	if !reflect.DeepEqual(cfg.ToolActions, want) {
		t.Fatalf("loaded tool_actions = %#v, want %#v", cfg.ToolActions, want)
	}
}

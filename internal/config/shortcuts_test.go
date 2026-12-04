package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/shortcut"
)

func TestShortcutsConfigPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	cfg := Default()
	cfg.Shortcuts = map[string][]string{
		shortcut.ActionQuickJump:       {"Ctrl+J", ""},
		shortcut.ActionGlobalQuickJump: {"Ctrl+Alt+G"},
		"future_action":                {"Ctrl+Alt+U"},
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "[shortcuts]"; !strings.Contains(string(data), want) {
		t.Fatalf("saved config missing %q section:\n%s", want, data)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(reloaded.Shortcuts, cfg.Shortcuts) {
		t.Fatalf("shortcuts changed after reload:\n got %#v\nwant %#v", reloaded.Shortcuts, cfg.Shortcuts)
	}
	if got := reloaded.Shortcuts[shortcut.ActionQuickJump]; len(got) != 2 || got[1] != "" {
		t.Fatalf("empty slot was not preserved: %#v", got)
	}

	km := shortcut.NewKeymap(reloaded.Shortcuts, reloaded.GlobalShortcut)
	if got := km.Accelerator(shortcut.ActionQuickJump); got != "Ctrl+J" {
		t.Fatalf("custom Quick Jump did not survive reload: %q", got)
	}
	if got := km.Accelerator(shortcut.ActionViewGrid); got != "CmdOrCtrl+2" {
		t.Fatalf("missing action should retain its default after reload: %q", got)
	}
}

func TestGlobalShortcutLegacyCompatibilityAndPriority(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")

	if err := os.WriteFile(path, []byte("global_shortcut = \"Ctrl+Alt+L\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	km := shortcut.NewKeymap(cfg.Shortcuts, cfg.GlobalShortcut)
	if got := km.Accelerator(shortcut.ActionGlobalQuickJump); got != "Ctrl+Alt+L" {
		t.Fatalf("legacy global_shortcut not respected: %q", got)
	}

	body := `global_shortcut = "Ctrl+Alt+L"

[shortcuts]
quick_jump_global = ["Ctrl+Alt+G"]
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	km = shortcut.NewKeymap(cfg.Shortcuts, cfg.GlobalShortcut)
	if got := km.Accelerator(shortcut.ActionGlobalQuickJump); got != "Ctrl+Alt+G" {
		t.Fatalf("shortcuts.quick_jump_global should override legacy field: %q", got)
	}
}

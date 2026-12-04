package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGitAutoTreeConfigPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	// Fresh default has GitAutoTree enabled.
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if !cfg.GitAutoTree {
		t.Fatalf("expected GitAutoTree default to be true")
	}

	// Legacy config.toml without git_auto_tree keeps default true.
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("theme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load legacy config failed: %v", err)
	}
	if !cfg.GitAutoTree {
		t.Fatalf("expected legacy config without git_auto_tree to default to true")
	}

	// Explicitly saving false persists across Load.
	cfg.GitAutoTree = false
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if reloaded.GitAutoTree {
		t.Fatalf("expected reloaded GitAutoTree to be false")
	}
}

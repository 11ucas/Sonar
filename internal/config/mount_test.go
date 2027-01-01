package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMountConfigDefaultsDisabledAndRoundTrips(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mount.Enabled {
		t.Fatal("mount must default to disabled")
	}
	cfg.Mount.Enabled = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !contains(string(raw), "[mount]") || !contains(string(raw), "enabled = true") {
		t.Fatalf("saved config missing mount section:\n%s", raw)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Mount.Enabled {
		t.Fatal("mount enabled flag did not round trip")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"
)

func TestLoadRemovesLegacyAISectionAndPreservesOtherKeys(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	const secret = "sk-legacy-secret"
	legacy := []byte(`theme = "dark"
language = "zh-CN"
future_key = "keep-me"

[ai]
endpoint = "https://api.example.com/v1"
api_key = "` + secret + `"
model = "legacy-model"

[future]
enabled = true
`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Theme != ThemeDark || cfg.Language != "zh-CN" {
		t.Fatalf("known config keys changed: theme=%q language=%q", cfg.Theme, cfg.Language)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "[ai]") || strings.Contains(string(raw), secret) || strings.Contains(string(raw), "legacy-model") {
		t.Fatalf("legacy AI config was not removed:\n%s", raw)
	}
	var decoded map[string]any
	if _, err := toml.Decode(string(raw), &decoded); err != nil {
		t.Fatalf("cleaned config is invalid TOML: %v\n%s", err, raw)
	}
	if decoded["future_key"] != "keep-me" {
		t.Fatalf("unknown top-level key was not preserved: %#v", decoded["future_key"])
	}
	future, ok := decoded["future"].(map[string]any)
	if !ok || future["enabled"] != true {
		t.Fatalf("unknown table was not preserved: %#v", decoded["future"])
	}
	if _, ok := decoded["ai"]; ok {
		t.Fatalf("legacy [ai] table remains after Load: %#v", decoded["ai"])
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		got := info.Mode().Perm()
		t.Fatalf("config permissions = %o, want 600", got)
	}
}

func TestLoadWithoutLegacyAISectionDoesNotRewriteConfig(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	original := []byte("# keep this comment\ntheme = \"light\"\n\n[connect]\nenabled = true\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(original) {
		t.Fatalf("config without [ai] was rewritten:\n%s", raw)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Fatalf("config mtime changed from %v to %v", stamp, info.ModTime())
	}
}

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

func TestImageAutoGridConfigPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if !cfg.ImageAutoGrid {
		t.Fatalf("expected ImageAutoGrid default to be true")
	}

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
	if !cfg.ImageAutoGrid {
		t.Fatalf("expected legacy config without image_auto_grid to default to true")
	}

	cfg.ImageAutoGrid = false
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if reloaded.ImageAutoGrid {
		t.Fatalf("expected reloaded ImageAutoGrid to be false")
	}
}

func TestAutoFolderSizeConfigPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if cfg.AutoFolderSize {
		t.Fatal("expected AutoFolderSize default to be false")
	}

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
	if cfg.AutoFolderSize {
		t.Fatal("expected legacy config without auto_folder_size to default to false")
	}

	cfg.AutoFolderSize = true
	cfg.AutoFolderSizeSet = true
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if !reloaded.AutoFolderSize {
		t.Fatal("expected reloaded AutoFolderSize to be true")
	}
	// Legacy configs persisted the old default value without an explicit
	// choice marker and must migrate to the new off default.
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("theme = \"dark\"\nauto_folder_size = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	migrated, err := Load()
	if err != nil {
		t.Fatalf("Load legacy enabled config failed: %v", err)
	}
	if migrated.AutoFolderSize {
		t.Fatal("legacy config without explicit auto_folder_size choice should migrate to off")
	}

	reloaded.AutoFolderSize = false
	if err := Save(reloaded); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloadedAgain, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if reloadedAgain.AutoFolderSize {
		t.Fatal("expected reloaded AutoFolderSize to be false")
	}
}

func TestFavoritesConfigPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if cfg.FavoritesInitialized || len(cfg.Favorites) != 0 {
		t.Fatalf("expected fresh config favorites uninitialized and empty, got init=%v len=%d", cfg.FavoritesInitialized, len(cfg.Favorites))
	}

	dirA := filepath.Join(t.TempDir(), "alpha")
	dirB := filepath.Join(t.TempDir(), "beta")
	cfg.FavoritesInitialized = true
	cfg.Favorites = []FavoriteConfig{
		{Path: dirA + string(filepath.Separator), Kind: "Home"},
		{Path: "   ", Kind: "custom"},
		{Path: dirB, Label: " My Beta ", Kind: "custom"},
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if !reloaded.FavoritesInitialized {
		t.Fatalf("expected FavoritesInitialized=true after reload")
	}
	if len(reloaded.Favorites) != 2 {
		t.Fatalf("expected 2 sanitized favorites, got %+v", reloaded.Favorites)
	}
	if reloaded.Favorites[0].Path != filepath.Clean(dirA) || reloaded.Favorites[0].Kind != "home" {
		t.Fatalf("unexpected first favorite: %+v", reloaded.Favorites[0])
	}
	if reloaded.Favorites[1].Path != filepath.Clean(dirB) || reloaded.Favorites[1].Label != "My Beta" || reloaded.Favorites[1].Kind != "custom" {
		t.Fatalf("unexpected second favorite: %+v", reloaded.Favorites[1])
	}
}

func TestWorkspaceConfigCleaningAndRoundTrip(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	cfg.Workspaces = []WorkspaceConfig{
		{ID: "  ", Name: "NoID"},
		{ID: "ws-1", Name: "  Demo  ", Icon: " folder ", Members: []WorkspaceMemberConfig{
			{HostID: " local ", Path: "/tmp//demo/../demo/a.txt", Name: " a.txt "},
			{HostID: "local", Path: "/tmp/demo/a.txt"},
			{HostID: "", Path: "/tmp/nohost"},
			{HostID: "local", Path: "   "},
		}},
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if len(reloaded.Workspaces) != 1 {
		t.Fatalf("expected 1 cleaned workspace, got %+v", reloaded.Workspaces)
	}
	ws := reloaded.Workspaces[0]
	if ws.Name != "Demo" || ws.Icon != "folder" {
		t.Fatalf("unexpected cleaned workspace header: %+v", ws)
	}
	if len(ws.Members) != 1 {
		t.Fatalf("expected 1 deduped member, got %+v", ws.Members)
	}
	m := ws.Members[0]
	if m.HostID != "local" || m.Path != filepath.Clean("/tmp/demo/a.txt") || m.Name != "a.txt" {
		t.Fatalf("unexpected cleaned member: %+v", m)
	}
}

func TestWorkspaceConfigCleaningRemotePathsAndDuplicateIDs(t *testing.T) {
	got := CleanWorkspaceConfigs([]WorkspaceConfig{
		{ID: "ws-1", Name: " A ", Color: " blue ", Members: []WorkspaceMemberConfig{
			{HostID: "ssh-1", Path: "/srv//a/../b"},
			{HostID: "ssh-1", Path: "/srv/b"},
			{HostID: "ssh-1", Path: "/srv/A"},
			{HostID: "ssh-win", Path: "c:/work//x/../y"},
			{HostID: "ssh-win", Path: `C:\work\y`},
		}},
		{ID: "ws-1", Name: "Duplicate ID"},
		{ID: "ws-2", Name: "B"},
	})
	if len(got) != 2 {
		t.Fatalf("expected 2 workspaces (duplicate ID dropped), got %+v", got)
	}
	if got[0].Name != "A" || got[0].Color != "blue" || got[1].Name != "B" {
		t.Fatalf("unexpected workspace headers: %+v", got)
	}
	if len(got[0].Members) != 3 {
		t.Fatalf("expected 3 cleaned/deduped members, got %+v", got[0].Members)
	}
	if got[0].Members[0].Path != "/srv/b" {
		t.Fatalf("remote posix path not cleaned: %+v", got[0].Members[0])
	}
	if got[0].Members[1].Path != "/srv/A" {
		t.Fatalf("remote posix case must be preserved: %+v", got[0].Members[1])
	}
	if got[0].Members[2].Path != `C:\work\y` {
		t.Fatalf("remote windows path not normalized: %+v", got[0].Members[2])
	}
}

func TestLoadMergesDefaultIgnoreNames(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Simulate an older config.toml with only a legacy subset plus a custom user entry.
	legacy := "ignore_names = [\".git\", \"node_modules\", \"my_custom_scratch\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	has := make(map[string]bool, len(cfg.IgnoreNames))
	for _, n := range cfg.IgnoreNames {
		has[n] = true
	}
	for _, want := range []string{"my_custom_scratch", ".git", "node_modules", ".codex", ".claude", ".worktrees", "worktrees", "vendor"} {
		if !has[want] {
			t.Fatalf("expected %q in merged IgnoreNames", want)
		}
	}
}

func TestMacOSFDAPromptedPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if cfg.MacOSFDAPrompted {
		t.Fatal("expected fresh config not to record the FDA prompt")
	}
	cfg.MacOSFDAPrompted = true
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if !reloaded.MacOSFDAPrompted {
		t.Fatal("expected macos_fda_prompted to persist")
	}
}

func TestConnectRelayUsesMysonarDomainAndMigratesLegacyDefault(t *testing.T) {
	if DefaultConnectRelayURL != "https://connect.mysonar.app" {
		t.Fatalf("default relay = %q", DefaultConnectRelayURL)
	}
	if got := MigrateConnectRelayURL(legacyConnectRelayURL); got != DefaultConnectRelayURL {
		t.Fatalf("legacy relay migrated to %q", got)
	}
	if got := MigrateConnectRelayURL("https://custom.example.com/"); got != "https://custom.example.com" {
		t.Fatalf("custom relay = %q", got)
	}
	if got := NormalizeConnectRelayOverride(legacyConnectRelayURL); got != "" {
		t.Fatalf("legacy built-in relay override = %q, want empty", got)
	}
	if got := NormalizeConnectRelayOverride(DefaultConnectRelayURL); got != "" {
		t.Fatalf("built-in relay override = %q, want empty", got)
	}
}

func TestConnectConfigDefaultsOffWithHostedRelayAndPersists(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Connect.Enabled || cfg.Connect.RelayURL != "" {
		t.Fatalf("expected Sonar Connect to default off, got %+v", cfg.Connect)
	}
	if cfg.Connect.EffectiveRelayURL() != DefaultConnectRelayURL {
		t.Fatalf("effective relay = %q", cfg.Connect.EffectiveRelayURL())
	}
	cfg.Connect.Enabled = true
	cfg.Connect.RelayURL = "https://connect.example.com/"
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.Connect.Enabled || reloaded.Connect.RelayURL != "https://connect.example.com" {
		t.Fatalf("unexpected persisted Connect config: %+v", reloaded.Connect)
	}
}

func TestConnectConfigEmptyRelayFallsBackToHostedDefault(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte("[connect]\nenabled = true\nrelay_url = \"\"\n")
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Connect.Enabled || cfg.Connect.RelayURL != "" {
		t.Fatalf("expected the hosted relay fallback, got %+v", cfg.Connect)
	}
	if cfg.Connect.EffectiveRelayURL() != DefaultConnectRelayURL {
		t.Fatalf("effective relay = %q", cfg.Connect.EffectiveRelayURL())
	}
}

func TestConnectConfigDoesNotPersistBuiltInRelay(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Connect.Enabled = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), DefaultConnectRelayURL) || strings.Contains(string(raw), "relay_url") {
		t.Fatalf("built-in relay leaked into config.toml:\n%s", raw)
	}
}

func TestConnectConfigDropsPersistedBuiltInRelay(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte("[connect]\nenabled = true\nrelay_url = \"" + DefaultConnectRelayURL + "\"\n")
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Connect.RelayURL != "" {
		t.Fatalf("expected the built-in relay override to be dropped, got %q", cfg.Connect.RelayURL)
	}
	if cfg.Connect.EffectiveRelayURL() != DefaultConnectRelayURL {
		t.Fatalf("effective relay = %q", cfg.Connect.EffectiveRelayURL())
	}
}
func TestHostFavoritesConfigRoundTrip(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HostFavorites = []HostFavoritesConfig{
		{
			HostID:      "ssh-prod",
			Initialized: true,
			Items: []FavoriteConfig{
				{Path: "/home/ops", Kind: "home"},
				{Path: "/home/ops/Work App", Kind: "custom", Label: "Work App"},
			},
		},
		{HostID: "s3-test", Initialized: true},
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.HostFavorites) != 2 {
		t.Fatalf("host favorites len = %d, want 2: %+v", len(loaded.HostFavorites), loaded.HostFavorites)
	}
	ssh := loaded.HostFavorites[0]
	if ssh.HostID != "ssh-prod" || !ssh.Initialized || len(ssh.Items) != 2 {
		t.Fatalf("unexpected ssh host favorites: %+v", ssh)
	}
	if ssh.Items[1].Path != "/home/ops/Work App" || ssh.Items[1].Label != "Work App" || ssh.Items[1].Kind != "custom" {
		t.Fatalf("unexpected ssh custom favorite: %+v", ssh.Items[1])
	}
	s3 := loaded.HostFavorites[1]
	if s3.HostID != "s3-test" || !s3.Initialized || len(s3.Items) != 0 {
		t.Fatalf("initialized empty host favorites were not preserved: %+v", s3)
	}
}

func TestLoadNormalizesHostFavorites(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`[[host_favorites]]
host_id = " ssh-prod "
[[host_favorites.items]]
path = " /home/ops/Work/ "
label = " Work "
kind = " CUSTOM "

[[host_favorites]]
host_id = "ssh-prod"
initialized = true

[[host_favorites]]
host_id = "s3-encoded"
[[host_favorites.items]]
path = "/d-logs/d-2026"
kind = "custom"
label = "2026"
`)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.HostFavorites) != 2 {
		t.Fatalf("expected duplicate host entries to be ignored, got %+v", cfg.HostFavorites)
	}
	ssh := cfg.HostFavorites[0]
	if ssh.HostID != "ssh-prod" || !ssh.Initialized || len(ssh.Items) != 1 {
		t.Fatalf("unexpected normalized ssh favorites: %+v", ssh)
	}
	if ssh.Items[0].Path != "/home/ops/Work" || ssh.Items[0].Label != "Work" || ssh.Items[0].Kind != "custom" {
		t.Fatalf("unexpected normalized item: %+v", ssh.Items[0])
	}
	s3 := cfg.HostFavorites[1]
	if s3.HostID != "s3-encoded" || !s3.Initialized || len(s3.Items) != 1 || s3.Items[0].Path != "/d-logs/d-2026" {
		t.Fatalf("unexpected normalized s3 favorites: %+v", s3)
	}
}

func TestSearchIndexModeDefaultAndRoundTrip(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	if got := NormalizeSearchIndexMode(""); got != SearchIndexAuto {
		t.Fatalf("NormalizeSearchIndexMode(\"\") = %q, want %q", got, SearchIndexAuto)
	}
	if got := NormalizeSearchIndexMode(" OFF "); got != SearchIndexOff {
		t.Fatalf("NormalizeSearchIndexMode(\" OFF \") = %q, want %q", got, SearchIndexOff)
	}
	if got := NormalizeSearchIndexMode("bogus"); got != SearchIndexAuto {
		t.Fatalf("NormalizeSearchIndexMode(\"bogus\") = %q, want %q", got, SearchIndexAuto)
	}

	cfg := Default()
	if cfg.SearchIndexMode != SearchIndexAuto {
		t.Fatalf("default SearchIndexMode = %q, want %q", cfg.SearchIndexMode, SearchIndexAuto)
	}
	cfg.SearchIndexMode = SearchIndexOff
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SearchIndexMode != SearchIndexOff {
		t.Fatalf("loaded SearchIndexMode = %q, want %q", loaded.SearchIndexMode, SearchIndexOff)
	}
}

func TestTransferHardeningConfigDefaultsAndPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TransferBandwidthLimitKBps != 0 || cfg.TransferVerifyChecksum {
		t.Fatalf("expected transfer hardening defaults off/unlimited, got kbps=%d verify=%v", cfg.TransferBandwidthLimitKBps, cfg.TransferVerifyChecksum)
	}
	if cfg.TransferBandwidthLimitBytesPerSec() != 0 {
		t.Fatalf("expected 0 bytes/sec default, got %d", cfg.TransferBandwidthLimitBytesPerSec())
	}

	cfg.TransferBandwidthLimitKBps = 512
	cfg.TransferVerifyChecksum = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.TransferBandwidthLimitKBps != 512 || !loaded.TransferVerifyChecksum {
		t.Fatalf("transfer settings did not persist: kbps=%d verify=%v", loaded.TransferBandwidthLimitKBps, loaded.TransferVerifyChecksum)
	}
	if got := loaded.TransferBandwidthLimitBytesPerSec(); got != 512*1024 {
		t.Fatalf("TransferBandwidthLimitBytesPerSec() = %d, want %d", got, 512*1024)
	}

	// Negative legacy/corrupt values normalize to unlimited.
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("transfer_bandwidth_limit_kbps = -5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	normalized, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if normalized.TransferBandwidthLimitKBps != 0 {
		t.Fatalf("negative bandwidth should normalize to 0, got %d", normalized.TransferBandwidthLimitKBps)
	}
	if got := NormalizeTransferBandwidthLimitKBps(-1); got != 0 {
		t.Fatalf("NormalizeTransferBandwidthLimitKBps(-1) = %d, want 0", got)
	}
}

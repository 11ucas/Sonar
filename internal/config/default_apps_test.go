package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultAppCategoriesAndMapping(t *testing.T) {
	cats := DefaultAppCategories()
	wantCats := []string{
		DefaultAppCategoryImage,
		DefaultAppCategoryWord,
		DefaultAppCategoryPPT,
		DefaultAppCategoryExcel,
		DefaultAppCategoryCode,
		DefaultAppCategoryAudio,
		DefaultAppCategoryVideo,
		DefaultAppCategoryWeb,
		DefaultAppCategoryTerminal,
	}
	if !reflect.DeepEqual(cats, wantCats) {
		t.Fatalf("DefaultAppCategories = %v, want %v", cats, wantCats)
	}

	cases := []struct {
		path string
		want string
	}{
		{"/tmp/photo.JPG", DefaultAppCategoryImage},
		{"/tmp/raw.dng", DefaultAppCategoryImage},
		{"/tmp/report.docx", DefaultAppCategoryWord},
		{"/tmp/notes.pages", DefaultAppCategoryWord},
		{"/tmp/deck.pptx", DefaultAppCategoryPPT},
		{"/tmp/slides.key", DefaultAppCategoryPPT},
		{"/tmp/budget.xlsx", DefaultAppCategoryExcel},
		{"/tmp/data.csv", DefaultAppCategoryExcel},
		{"/tmp/main.go", DefaultAppCategoryCode},
		{"/tmp/app.ts", DefaultAppCategoryCode},
		{"/tmp/config.yaml", DefaultAppCategoryCode},
		{"/tmp/README.md", DefaultAppCategoryCode},
		{"/tmp/notes.txt", DefaultAppCategoryCode},
		{"/tmp/Dockerfile", DefaultAppCategoryCode},
		{"/tmp/Makefile", DefaultAppCategoryCode},
		{"/tmp/track.flac", DefaultAppCategoryAudio},
		{"/tmp/clip.mp4", DefaultAppCategoryVideo},
		{"/tmp/index.html", DefaultAppCategoryWeb},
		{"/tmp/page.HTM", DefaultAppCategoryWeb},
		{"/tmp/manual.pdf", ""},
		{"/tmp/archive.zip", ""},
	}
	for _, tc := range cases {
		if got := DefaultAppCategoryForPath(tc.path); got != tc.want {
			t.Errorf("DefaultAppCategoryForPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}

	if got := DefaultAppCategoryForURL("https://example.com"); got != DefaultAppCategoryWeb {
		t.Fatalf("DefaultAppCategoryForURL(https) = %q, want %q", got, DefaultAppCategoryWeb)
	}
	if got := DefaultAppCategoryForURL("http://localhost:8080"); got != DefaultAppCategoryWeb {
		t.Fatalf("DefaultAppCategoryForURL(http) = %q, want %q", got, DefaultAppCategoryWeb)
	}
	if got := DefaultAppCategoryForURL("mailto:test@example.com"); got != "" {
		t.Fatalf("DefaultAppCategoryForURL(mailto) = %q, want empty", got)
	}
}

func TestDefaultAppsAndGitQuickOpenPersistence(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load default failed: %v", err)
	}
	if cfg.GitQuickOpenApp != GitQuickOpenVSCode {
		t.Fatalf("default GitQuickOpenApp = %q, want %q", cfg.GitQuickOpenApp, GitQuickOpenVSCode)
	}
	if len(cfg.DefaultApps) != 0 {
		t.Fatalf("expected empty default apps, got %+v", cfg.DefaultApps)
	}

	cfg.GitQuickOpenApp = GitQuickOpenZed
	cfg.DefaultApps = map[string]DefaultAppConfig{
		DefaultAppCategoryCode: {
			Name: "Zed",
			ID:   "dev.zed.Zed",
			Path: "/Applications/Zed.app",
		},
		"unknown": {
			Name: "Ignored",
			Path: "/Applications/Ignored.app",
		},
		DefaultAppCategoryWeb: {},
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load saved failed: %v", err)
	}
	if reloaded.GitQuickOpenApp != GitQuickOpenZed {
		t.Fatalf("reloaded GitQuickOpenApp = %q, want %q", reloaded.GitQuickOpenApp, GitQuickOpenZed)
	}
	if len(reloaded.DefaultApps) != 1 {
		t.Fatalf("expected only 1 normalized default app, got %+v", reloaded.DefaultApps)
	}
	if got := reloaded.DefaultApps[DefaultAppCategoryCode]; got.Name != "Zed" || got.ID != "dev.zed.Zed" || got.Path != "/Applications/Zed.app" {
		t.Fatalf("unexpected saved code app: %+v", got)
	}

	// Legacy config without git_quick_open_app defaults to vscode.
	if err := os.WriteFile(filepath.Join(ConfigDir(), "config.toml"), []byte("theme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy, err := Load()
	if err != nil {
		t.Fatalf("Load legacy failed: %v", err)
	}
	if legacy.GitQuickOpenApp != GitQuickOpenVSCode {
		t.Fatalf("legacy GitQuickOpenApp = %q, want %q", legacy.GitQuickOpenApp, GitQuickOpenVSCode)
	}
}

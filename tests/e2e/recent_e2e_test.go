//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

// TestE2ERecentViewSubTabsAndRefresh drives the Recent view on real disk and
// verifies Recently Opened, Added, and Modified tabs all load their entries.
func TestE2ERecentViewSubTabsAndRefresh(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	directFile := filepath.Join(root, "direct-e2e.txt")
	nestedFile := filepath.Join(root, "docs", "nested-e2e.txt")
	for _, path := range []string{directFile, nestedFile} {
		if err := os.WriteFile(path, []byte("recent"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Recent.RecordOpen(context.Background(), provider.LocalHostID, nestedFile, now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	app := mainwin.NewApp(eng, root)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("最近使用"); err != nil {
		t.Fatalf("click 最近使用: %v", err)
	}
	tt.Frame()
	if !tt.HasText("最近打开") || !tt.HasText("nested-e2e.txt") {
		t.Fatalf("expected 最近打开 recent entry, texts=%v", tt.Texts())
	}

	if err := tt.Click("最近打开"); err != nil {
		t.Fatalf("open recent sub-tab menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("最近添加"); err != nil {
		t.Fatalf("select 最近添加: %v", err)
	}
	tt.Frame()
	if !tt.HasText("添加时间 ↓") || !tt.HasText("direct-e2e.txt") || !tt.HasText("nested-e2e.txt") {
		t.Fatalf("expected 最近添加 entries, texts=%v", tt.Texts())
	}

	if err := tt.Click("最近添加"); err != nil {
		t.Fatalf("open recent sub-tab menu from 最近添加: %v", err)
	}
	tt.Frame()
	if err := tt.Click("最近修改"); err != nil {
		t.Fatalf("select 最近修改: %v", err)
	}
	tt.Frame()
	if !tt.HasText("修改时间 ↓") || !tt.HasText("direct-e2e.txt") || !tt.HasText("nested-e2e.txt") {
		t.Fatalf("expected 最近修改 entries, texts=%v", tt.Texts())
	}
}

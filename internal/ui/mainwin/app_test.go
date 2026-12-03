package mainwin

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/smart-finder/smart-finder/internal/config"
	"github.com/smart-finder/smart-finder/internal/engine"
)

func TestMainWindowHeadlessRenderAndQuickJump(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, tmp)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if len(app.curTab().Filtered) != 2 {
		t.Fatalf("expected 2 entries in temp dir, got %d", len(app.curTab().Filtered))
	}
	if !tt.HasText("Smart Finder") || !tt.HasText("main.go") {
		t.Fatalf("expected rendered UI to contain Smart Finder and main.go, got texts: %v", tt.Texts())
	}

	// Open Quick-Jump via Cmd+K and verify modal renders cleanly.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("expected quickOpen=true after Cmd+K")
	}
	if !tt.HasText("BEST MATCHES · FRECENCY") {
		t.Fatalf("expected Quick-Jump modal header to render")
	}

	// Toggle theme & split pane without panics.
	app.toggleTheme()
	app.dualPane = true
	tt.Frame()
}

func TestRenderSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_SNAPSHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_SNAPSHOT_DIR to render visual UI snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rootDir, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	previewDir := filepath.Join(rootDir, "internal", "preview")

	cfg := config.Default()
	cfg.IndexRoots = []string{rootDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, previewDir)
	tt := ui.NewTester(app.View, 1320, 840)
	tt.SetScale(2)
	tt.Frame()

	savePNG := func(name string) {
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Main Dark Monochrome 3-pane window
	savePNG("main-dark.png")

	// 2. Quick-Jump Fuzzy Search Modal ("sf/int/pv")
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	app.quickQuery = "sf/int/pv"
	app.runQuickSearch()
	tt.Frame()
	savePNG("quick-jump-dark.png")

	// 3. Light Monochrome + Dual-Pane Split
	tt.Key(0, ui.KeyEscape)
	app.toggleTheme()
	app.dualPane = true
	tt.Frame()
	savePNG("main-light-split.png")
}

package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/search"
	"github.com/egoist/mygo/ui"
)

func TestLinuxPathIndexQuickJumpContentHintAndSettingsToggle(t *testing.T) {
	tmp := t.TempDir()
	notePath := filepath.Join(tmp, "release-notes.md")
	if err := os.WriteFile(notePath, []byte("# Release Notes\nhello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	cfg.SearchIndexMode = config.SearchIndexAuto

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

	// Simulate Linux without Spotlight / Windows Search.
	eng.Search.DisableNativeSystemSearch()
	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	eng.Search.SetPathIndexEnabled(true)

	app := NewApp(eng, tmp)
	defer app.Close()
	app.SetChromePlatform("linux")
	app.quickSearchAsyncFn = func(fn func()) { fn() }

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Quick Jump finds global path via lightweight path index.
	app.OpenQuickJump()
	app.quickQuery = "release-notes"
	app.searchQuickJump("")
	tt.Frame()
	if app.quickStatus != search.Complete || !tt.HasText("release-notes.md") {
		t.Fatalf("expected path index hit in Quick Jump, status=%v hits=%+v", app.quickStatus, app.quickHits)
	}

	// 2. Global ? content query shows the actionable Tab hint instead of generic unavailable.
	app.quickQuery = "?hello"
	app.searchQuickJump("")
	tt.Frame()
	if app.quickStatus != search.Unavailable || !tt.HasText(app.t("quick.content_needs_tab")) {
		t.Fatalf("expected content Tab hint in Quick Jump, status=%v", app.quickStatus)
	}
	app.closeQuickJump()

	// 3. Settings -> General exposes the Linux path index toggle and persists off state.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if !tt.HasText(app.t("settings.linux_path_index")) {
		t.Fatalf("expected %q toggle in General settings on non-native search host", app.t("settings.linux_path_index"))
	}
	app.SetLocalPathIndexEnabled(false)
	tt.Frame()
	if eng.Config.SearchIndexMode != config.SearchIndexOff || eng.Search.HasPathIndex() {
		t.Fatalf("expected disabling toggle to turn off path index, mode=%q hasPath=%v", eng.Config.SearchIndexMode, eng.Search.HasPathIndex())
	}
}

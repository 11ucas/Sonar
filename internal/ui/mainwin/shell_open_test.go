package mainwin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/osmenu"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newShellOpenTestApp(t *testing.T, startDir string) *App {
	t.Helper()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{startDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	app := NewApp(eng, startDir)
	app.persistCfg = false
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	app.categoryLoadAsyncFn = func(fn func()) { fn() }
	t.Cleanup(func() { app.Close() })
	return app
}

func TestOpenLocalPathsOpensTabsAndSelectsFiles(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "项目 folder")
	file := filepath.Join(root, "报告 2026.txt")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("hello sonar"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := newShellOpenTestApp(t, root)
	initialTabs := app.totalTabCount()

	app.OpenLocalPaths([]string{folder, file})

	if got := app.totalTabCount(); got != initialTabs+2 {
		t.Fatalf("tab count = %d, want %d", got, initialTabs+2)
	}
	pane := app.activeDirPane()
	if pane == nil || len(pane.Tabs) < 3 {
		t.Fatalf("active pane tabs = %+v", pane)
	}
	if got := pane.Tabs[len(pane.Tabs)-2].Dir; got != folder {
		t.Fatalf("folder tab dir = %q, want %q", got, folder)
	}
	cur := app.curTab()
	if cur == nil || cur.Dir != root {
		t.Fatalf("active file tab dir = %+v, want %q", cur, root)
	}
	ent, ok := app.selectedEntry(cur)
	if !ok || ent.Path != file {
		t.Fatalf("selected entry = %+v (ok=%v), want %q", ent, ok, file)
	}
}

func TestFocusLocalPathNavigatesInitialTab(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "子 目录")
	file := filepath.Join(root, "notes.txt")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := newShellOpenTestApp(t, root)

	app.FocusLocalPath(file)
	cur := app.curTab()
	if cur == nil || cur.Dir != root {
		t.Fatalf("file focus dir = %+v, want %q", cur, root)
	}
	ent, ok := app.selectedEntry(cur)
	if !ok || ent.Path != file {
		t.Fatalf("focused file = %+v (ok=%v), want %q", ent, ok, file)
	}

	app.FocusLocalPath(folder)
	cur = app.curTab()
	if cur == nil || cur.Dir != folder {
		t.Fatalf("folder focus dir = %+v, want %q", cur, folder)
	}
	if cur.HostID != provider.LocalHostID {
		t.Fatalf("folder focus host = %q", cur.HostID)
	}
}

func TestOpenSendToRemoteModalAppendsPathsWhenAlreadyOpen(t *testing.T) {
	app := newShellOpenTestApp(t, t.TempDir())
	root := t.TempDir()
	first := filepath.Join(root, "first file.txt")
	second := filepath.Join(root, "第二 个文件.txt")
	app.OpenSendToRemoteModal("", []string{first})
	app.OpenSendToRemoteModal("", []string{second})
	if !app.remotePickerOpen || app.remotePicker == nil {
		t.Fatal("send picker did not open")
	}
	if len(app.remotePicker.SourcePaths) != 2 || app.remotePicker.SourcePaths[0] != first || app.remotePicker.SourcePaths[1] != second {
		t.Fatalf("send picker paths = %v, want [%q %q]", app.remotePicker.SourcePaths, first, second)
	}
	// Duplicate paths do not accumulate.
	app.OpenSendToRemoteModal("", []string{second})
	if len(app.remotePicker.SourcePaths) != 2 {
		t.Fatalf("duplicate path changed send picker paths: %v", app.remotePicker.SourcePaths)
	}
}

func TestOSMenuDescriptionKeyPlatforms(t *testing.T) {
	if got := osMenuDescriptionKey("windows", osmenu.Status{Supported: true, Managed: true}); got != "transfer.os_menu_windows_desc" {
		t.Fatalf("windows desc key = %q", got)
	}
	if got := osMenuDescriptionKey("linux", osmenu.Status{Supported: true, Managed: true}); got != "transfer.os_menu_linux_desc" {
		t.Fatalf("linux desc key = %q", got)
	}
	if got := osMenuDescriptionKey("darwin", osmenu.Status{Supported: true}); got != "transfer.os_menu_macos_desc" {
		t.Fatalf("darwin desc key = %q", got)
	}
}

func TestSettingsTransfersRendersOSMenuCard(t *testing.T) {
	app := newShellOpenTestApp(t, t.TempDir())
	tt := ui.NewTester(app.View, 1100, 720)
	app.OpenSettingsModal(SettingsTabTransfers)
	tt.Frame()
	if !tt.HasText(app.t("transfer.os_menu_title")) {
		t.Fatalf("settings transfers missing OS integration card title")
	}
	descKey := osMenuDescriptionKey(runtime.GOOS, osmenu.CurrentStatus())
	if !tt.HasText(app.t(descKey)) {
		t.Fatalf("settings transfers missing OS integration description %q", descKey)
	}
}

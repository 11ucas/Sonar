package mainwin

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func captureSkeletonReveals(t *testing.T, app *App) *[]func() {
	t.Helper()
	var reveals []func()
	app.scheduleSkeletonFn = func(delay time.Duration, reveal func()) func() {
		if delay != 120*time.Millisecond {
			t.Fatalf("expected a 120 ms skeleton delay, got %s", delay)
		}
		reveals = append(reveals, reveal)
		// Allow tests to deliver callbacks already queued before cancellation.
		return func() {}
	}
	return &reveals
}

func TestSkeletonStartupAndAsyncDirNavigation(t *testing.T) {
	root := t.TempDir()
	dirA := filepath.Join(root, "alpha")
	dirB := filepath.Join(root, "beta")
	if err := os.MkdirAll(dirA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "b.md"), []byte("# Beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	// 1. Cold deferred startup starts in a blank loading state.
	app := NewAppForHostDeferred(eng, provider.LocalHostID, root)
	defer app.Close()
	if !app.favoritesLoading || !app.curTab().DirLoading || app.curTab().browsingSkeletonVisible() || app.favoritesSkeleton.visible {
		t.Fatal("expected deferred startup to wait before showing skeletons")
	}

	tt := ui.NewTester(app.View, 1320, 840)
	// The wait before the skeleton should never render an empty-directory message.
	for _, mode := range []ViewMode{ViewList, ViewGrid, ViewTree} {
		app.curTab().ViewMode = mode
		tt.Frame()
		if tt.HasText(app.t("pane.empty")) {
			t.Fatalf("unexpected empty-directory state while loading in mode %v", mode)
		}
	}

	// 2. Async directory navigation updates breadcrumb immediately and discards stale responses.
	var queued []func()
	app.dirLoadAsyncFn = func(fn func()) {
		queued = append(queued, fn)
	}
	reveals := captureSkeletonReveals(t, app)
	tab := app.curTab()
	tab.ViewMode = ViewList

	app.navigateTo(tab, provider.LocalHostID, dirA, "")
	if tab.Dir != dirA {
		t.Fatalf("expected breadcrumb dir updated immediately to %s, got %s", dirA, tab.Dir)
	}
	if !tab.DirLoading || tab.browsingSkeletonVisible() {
		t.Fatal("expected async navigation to start without a skeleton")
	}
	app.openDirectorySearch(tab)
	tt.Frame()
	if tt.HasText(app.t("pane.empty")) || tt.HasText(app.t("pane.no_directory_matches")) {
		t.Fatal("opening Find while listing must not show an empty state")
	}
	if len(queued) != 1 {
		t.Fatalf("expected 1 queued async dir load, got %d", len(queued))
	}

	// Navigate to dirB before dirA finishes; dirA must be discarded as stale.
	app.navigateTo(tab, provider.LocalHostID, dirB, "")
	if tab.Dir != dirB || len(queued) != 2 {
		t.Fatalf("expected tab.Dir=%s and 2 queued loads, got dir=%s queued=%d", dirB, tab.Dir, len(queued))
	}

	// Flush stale dirA first -> must NOT overwrite dirB or clear loading!
	queued[0]()
	(*reveals)[0]()
	if tab.browsingSkeletonVisible() {
		t.Fatal("stale reveal callback must not show a skeleton")
	}
	if !tab.DirLoading || tab.Dir != dirB || len(tab.Entries) != 0 {
		t.Fatalf("stale dirA response must be ignored: loading=%v dir=%s entries=%d", tab.DirLoading, tab.Dir, len(tab.Entries))
	}

	(*reveals)[1]()
	if !tab.browsingSkeletonVisible() {
		t.Fatal("expected a skeleton once the current request passes the delay")
	}
	// Flush current dirB -> populates real entries and clears skeleton!
	queued[1]()
	if tab.DirLoading || tab.dirSkeleton.visible {
		t.Fatalf("expected loading/skeleton cleared after dirB resolved")
	}
	if len(tab.Entries) != 1 || tab.Entries[0].Name != "b.md" {
		t.Fatalf("expected dirB entry b.md, got %+v", tab.Entries)
	}
	tt.Frame()

	// 3. WebView skeleton overlays render cleanly for each built-in plugin layout.
	app.handleRowClick(tab, 0, 0) // b.md auto-expands preview
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	pane := app.activePreviewPane()
	pt := pane.activeTab()
	for _, pluginID := range []string{"builtin.code", "builtin.table", "builtin.archive", "builtin.markdown"} {
		pt.Plan = preview.Plan{
			Kind:     preview.KindWebView,
			PluginID: pluginID,
			Entry:    tab.Entries[0],
		}
		pt.WVSkeleton = true
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}

	// Fast navigation clears old rows immediately and never reveals a skeleton.
	app.navigateTo(tab, provider.LocalHostID, dirA, "")
	tt.Frame()
	if len(tab.Entries) != 0 || len(tab.Filtered) != 0 {
		t.Fatal("previous directory rows remained visible under the new breadcrumb")
	}
	queued[2]()
	(*reveals)[2]()
	if tab.dirSkeleton.visible || tab.DirLoading || len(tab.Filtered) != 1 || tab.Filtered[0].Name != "a.go" {
		t.Fatal("fast navigation must show the result and discard the reveal")
	}

	emptyDir := t.TempDir()
	app.navigateTo(tab, provider.LocalHostID, emptyDir, "")
	queued[3]()
	(*reveals)[3]()
	tt.Frame()
	if tab.dirSkeleton.visible || !tt.HasText(app.t("pane.empty")) {
		t.Fatal("expected the empty-directory message after a fast empty result")
	}

	app.navigateTo(tab, provider.LocalHostID, filepath.Join(root, "missing"), "")
	(*reveals)[4]()
	queued[4]()
	if tab.dirSkeleton.visible || tab.DirLoading || tab.ErrMsg == "" {
		t.Fatal("expected an error to replace the skeleton immediately")
	}

	dirPane := app.activeDirPane()
	closing := app.openNewTabInPane(dirPane.ID)
	if !closing.DirLoading || closing.browsingSkeletonVisible() {
		t.Fatal("new tabs must start loading without showing a skeleton")
	}
	app.closeDirTab(dirPane.ID, closing.ID)
	(*reveals)[5]()
	queued[5]()
	if app.curTab() != tab || closing.DirLoading || closing.dirSkeleton.visible || closing.ErrMsg != "" {
		t.Fatal("a closed tab accepted a delayed reveal or listing result")
	}
}

func TestRenderSkeletonSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_SKELETON_SHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_SKELETON_SHOT_DIR to render skeleton UI snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	for _, sub := range []string{"cmd", "internal", "docs", "plugins"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: .git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Sonar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "metrics.csv"), []byte("a,b,c\n1,2,3\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	save := func(tt *ui.Tester, name string) {
		// Advance into the shimmer wave so the monochrome sheen is visible.
		tt.Advance(420 * time.Millisecond)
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

	// 1. Cold startup 3-pane skeleton (Dark, zh-CN)
	appDark := NewAppForHostDeferred(eng, provider.LocalHostID, root)
	defer appDark.Close()
	appDark.favoritesSkeleton.visible = true
	appDark.curTab().dirSkeleton.visible = true
	appDark.SetChromePlatform("darwin")
	appDark.SetThemeMode(config.ThemeDark)
	ttDark := ui.NewTester(appDark.View, 1320, 840)
	ttDark.SetScale(2)
	ttDark.Frame()
	save(ttDark, "skeleton-startup-dark.png")

	// 2. Cold startup 3-pane skeleton (Light, zh-CN)
	appDark.SetThemeMode(config.ThemeLight)
	ttDark.Frame()
	save(ttDark, "skeleton-startup-light.png")

	// 3. Grid View skeleton + Code plugin WebView skeleton (Dark)
	appGrid := NewApp(eng, root)
	defer appGrid.Close()
	appGrid.SetChromePlatform("darwin")
	appGrid.SetThemeMode(config.ThemeDark)
	gt := appGrid.curTab()
	gt.ViewMode = ViewGrid
	gt.DirLoading = true
	gt.dirSkeleton.visible = true
	codePane := appGrid.activePreviewPane()
	codeTab := appGrid.newPreviewTab(true)
	codeTab.Path = filepath.Join(root, "main.go")
	codeTab.Plan = preview.Plan{
		Kind:       preview.KindWebView,
		PluginID:   "builtin.code",
		PluginName: "Code",
		Editable:   true,
		Entry: provider.Entry{
			HostID:   provider.LocalHostID,
			Path:     filepath.Join(root, "main.go"),
			Name:     "main.go",
			Ext:      ".go",
			Size:     14820,
			MimeType: "text/plain",
		},
	}
	codeTab.WVSkeleton = true
	codePane.Tabs = []*PreviewTab{codeTab}
	codePane.ActiveIdx = 0
	ttGrid := ui.NewTester(appGrid.View, 1320, 840)
	ttGrid.SetScale(2)
	ttGrid.Frame()
	save(ttGrid, "skeleton-grid-code-dark.png")

	// 4. Tree Mode child expansion skeleton + Directory metadata skeleton (Dark)
	appTree := NewApp(eng, root)
	defer appTree.Close()
	appTree.SetChromePlatform("darwin")
	appTree.SetThemeMode(config.ThemeDark)
	appTree.treeLoadAsyncFn = func(fn func()) {
		// Hold async completion so TreeRowLoading indented skeleton stays visible.
	}
	trTab := appTree.curTab()
	trTab.ViewMode = ViewTree
	appTree.rebuildTreeRows(trTab)
	treeReveals := captureSkeletonReveals(t, appTree)
	appTree.expandTreeDir(trTab, filepath.Join(root, "internal"))
	(*treeReveals)[0]()
	if pt := appTree.activePreviewTab(); pt != nil && pt.Plan.Entry.IsDir {
		pt.DirSummary = ""
		pt.MetaLoading = true
		pt.MetaSkeleton = true
	}
	ttTree := ui.NewTester(appTree.View, 1320, 840)
	ttTree.SetScale(2)
	ttTree.Frame()
	save(ttTree, "skeleton-tree-expand-dark.png")

	// 5. Finder tag load-more skeleton + Table WebView skeleton (Light)
	eng.Registry.Register(newFakeNativeProvider(nil))
	appCat := NewApp(eng, root)
	defer appCat.Close()
	appCat.SetChromePlatform("darwin")
	appCat.SetThemeMode(config.ThemeLight)
	catTab := appCat.curTab()
	catTab.CategoryID = nativeTagCategoryID("work")
	catTab.NativeTagKey = "work"
	catTab.NativeTagName = "Work"
	catTab.CategoryLbl = "#Work"
	catTab.CategoryTotal = 240
	catTab.CategoryHasMore = true
	catTab.CategoryLoadingMore = true
	catTab.categorySkeleton.visible = true
	catTab.ViewMode = ViewList
	catTab.Filtered = []provider.Entry{
		{HostID: provider.LocalHostID, Path: filepath.Join(root, "main.go"), Name: "main.go", Ext: ".go", Size: 2048, ModTime: time.Now().Add(-5 * time.Minute),
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work", Color: 4}}},
		{HostID: provider.LocalHostID, Path: filepath.Join(root, "metrics.csv"), Name: "metrics.csv", Ext: ".csv", Size: 18432, ModTime: time.Now().Add(-2 * time.Hour),
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work", Color: 4}, {Name: "Review", Color: 2}}},
		{HostID: provider.LocalHostID, Path: filepath.Join(root, "README.md"), Name: "README.md", Ext: ".md", Size: 4096, ModTime: time.Now().Add(-24 * time.Hour),
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work", Color: 4}}},
	}
	catTab.Entries = catTab.Filtered
	appCat.nativeTags = []store.NativeTagSummary{
		{Key: "work", Name: "Work", Count: 240},
		{Key: "review", Name: "Review", Count: 19},
	}
	appCat.nativeTagsHost = provider.LocalHostID
	appCat.nativeTagsLoaded = true
	tblPane := appCat.activePreviewPane()
	tblTab := appCat.newPreviewTab(true)
	tblTab.Path = filepath.Join(root, "metrics.csv")
	tblTab.Plan = preview.Plan{
		Kind:       preview.KindWebView,
		PluginID:   "builtin.table",
		PluginName: "Table",
		Entry:      catTab.Filtered[1],
	}
	tblTab.WVSkeleton = true
	tblPane.Tabs = []*PreviewTab{tblTab}
	tblPane.ActiveIdx = 0
	ttCat := ui.NewTester(appCat.View, 1320, 840)
	ttCat.SetScale(2)
	ttCat.Frame()
	save(ttCat, "skeleton-tag-table-light.png")
}

package mainwin

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
)

func TestMainWindowHeadlessInteractions(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "alpha.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "zeta.md"), []byte("# Z\nhello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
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

	if len(app.curTab().Filtered) != 3 {
		t.Fatalf("expected 3 entries in temp dir, got %d", len(app.curTab().Filtered))
	}
	if !tt.HasText("Sonar") || !tt.HasText("alpha.go") {
		t.Fatalf("expected rendered UI to contain Sonar and alpha.go")
	}

	// Sort descending by name -> dirs still stay first, zeta.md before alpha.go
	app.toggleSort(SortName)
	tt.Frame()
	if app.curTab().Filtered[0].Name != "subdir" || app.curTab().Filtered[1].Name != "zeta.md" {
		t.Fatalf("unexpected sort order: %+v", app.curTab().Filtered)
	}

	// Switch to Grid view (Cmd+2) and back to List (Cmd+1)
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if app.viewMode != ViewGrid {
		t.Fatalf("expected ViewGrid after Cmd+2")
	}
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if app.viewMode != ViewList {
		t.Fatalf("expected ViewList after Cmd+1")
	}

	// New Folder modal via Cmd+Shift+N
	tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	tt.Frame()
	if !app.dialogOpen || app.dialogKind != DialogNewFolder {
		t.Fatalf("expected New Folder dialog to open")
	}
	app.dialogInput = "created-dir"
	app.submitDialog()
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "created-dir")); err != nil {
		t.Fatalf("expected created-dir on disk: %v", err)
	}

	// Copy & Paste file via clipboard helpers
	for i, e := range app.curTab().Filtered {
		if e.Name == "alpha.go" {
			app.curTab().SelectedIdx = i
			break
		}
	}
	app.copySelectedToClipboard(app.curTab(), false)
	app.pasteClipboard(app.curTab())
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "alpha copy.go")); err != nil {
		t.Fatalf("expected pasted copy 'alpha copy.go': %v", err)
	}

	// Navigate into subdir and test Back/Forward history
	app.navigateTo(app.curTab(), app.curTab().HostID, filepath.Join(tmp, "subdir"), "")
	if filepath.Base(app.curTab().Dir) != "subdir" {
		t.Fatalf("expected dir subdir, got %s", app.curTab().Dir)
	}
	app.goBack(app.curTab())
	if app.curTab().Dir != tmp {
		t.Fatalf("expected Back to return to %s, got %s", tmp, app.curTab().Dir)
	}
	app.goForward(app.curTab())
	if filepath.Base(app.curTab().Dir) != "subdir" {
		t.Fatalf("expected Forward to return to subdir, got %s", app.curTab().Dir)
	}

	// Open Quick-Jump via Cmd+K
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen || !tt.HasText("BEST MATCHES · FRECENCY") {
		t.Fatalf("expected Quick-Jump modal to render")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Open Organize Folder modal and verify proposals render cleanly
	app.openOrganizeModal(app.curTab())
	tt.Frame()
	if !app.organizeOpen || app.organizePlan == nil {
		t.Fatalf("expected Organize modal to open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Open AI Settings modal via Cmd+,
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if !app.aiSettingsOpen || !tt.HasText("AI Auto-Categorization & Preferences") {
		t.Fatalf("expected AI Settings modal to render")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Verify permission toggle updates real file mode & symbolic string
	app.goBack(app.curTab())
	alphaPath := filepath.Join(tmp, "alpha.go")
	if err := os.Chmod(alphaPath, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, e := range app.curTab().Entries {
		if e.Name == "alpha.go" {
			app.loadFileInspectInfo(e)
			break
		}
	}
	if formatPermSymbolic(app.inspectInfo.Mode) != "rw-r--r--" {
		t.Fatalf("unexpected initial mode: %s", formatPermSymbolic(app.inspectInfo.Mode))
	}
	app.togglePermissionBit(0o100) // toggle owner X
	if formatPermSymbolic(app.inspectInfo.Mode) != "rwxr--r--" {
		t.Fatalf("expected rwxr--r-- after toggle, got %s", formatPermSymbolic(app.inspectInfo.Mode))
	}

	// Editable breadcrumb address bar (Cmd+L -> enter dir path / file path / invalid path / Esc)
	tt.Key(ui.Cmd, ui.KeyL)
	tt.Frame()
	if !app.curTab().PathEditing {
		t.Fatalf("expected PathEditing=true after Cmd+L")
	}
	// Relative subdir navigation
	app.curTab().PathInput = "subdir"
	app.submitPathInput(app.curTab())
	tt.Frame()
	if app.curTab().PathEditing || filepath.Base(app.curTab().Dir) != "subdir" {
		t.Fatalf("expected direct path jump to subdir, got dir=%q editing=%v", app.curTab().Dir, app.curTab().PathEditing)
	}
	// Direct file path jumps to parent and selects that file
	app.startPathEdit(app.curTab())
	app.curTab().PathInput = filepath.Join(tmp, "zeta.md")
	app.submitPathInput(app.curTab())
	tt.Frame()
	if ent, ok := app.selectedEntry(app.curTab()); !ok || ent.Name != "zeta.md" {
		t.Fatalf("expected direct file path to select zeta.md, got %+v ok=%v", ent, ok)
	}
	// Invalid path keeps editing open with error feedback, Esc cancels
	app.startPathEdit(app.curTab())
	app.curTab().PathInput = filepath.Join(tmp, "does-not-exist-xyz")
	app.submitPathInput(app.curTab())
	if !app.curTab().PathEditing || app.curTab().PathErr == "" {
		t.Fatalf("expected invalid path to stay in PathEditing with error")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.curTab().PathEditing {
		t.Fatalf("expected Escape to exit PathEditing")
	}

	// Open Add Remote Host modal (v0.3)
	app.openAddHostModal()
	tt.Frame()
	if !app.addHostOpen || !tt.HasText("Add Remote Host") {
		t.Fatalf("expected Add Remote Host modal to render")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Multi-select (Cmd+A), live directory refresh preserving selection, and batch copy/paste
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	if len(app.selectedEntries(app.curTab())) < 2 {
		t.Fatalf("expected multi-select to select all entries after Cmd+A")
	}
	// Live refresh should pick up an externally created file without losing current selection
	extFile := filepath.Join(tmp, "external_live.txt")
	_ = os.WriteFile(extFile, []byte("from terminal"), 0o644)
	app.refreshLiveLocalTabs()
	tt.Frame()
	if !tt.HasText("external_live.txt") {
		t.Fatalf("expected live refresh to surface external_live.txt")
	}
	// Escape clears multi-select
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(app.curTab().SelectedSet) != 0 {
		t.Fatalf("expected Escape to clear multi-select")
	}

	// Keyboard Shortcuts Cheat Sheet modal via Cmd+/ + live query filtering
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	if !app.shortcutsOpen || !tt.HasText("Keyboard Shortcuts") {
		t.Fatalf("expected Keyboard Shortcuts modal to open via Cmd+/")
	}
	app.shortcutsQuery = "drag"
	tt.Frame()
	if !tt.HasText("Drag & Drop") || tt.HasText("Toggle sidebar") {
		t.Fatalf("expected shortcuts filter 'drag' to show Drag & Drop and hide unrelated shortcuts")
	}
	app.shortcutsQuery = ""
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	if app.shortcutsOpen {
		t.Fatalf("expected second Cmd+/ to close Keyboard Shortcuts modal")
	}
}

func TestMultiSelectDragDropAndExternalImport(t *testing.T) {
	tmp := t.TempDir()
	extDir := t.TempDir()
	targetDir := filepath.Join(tmp, "dest")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(tmp, "a_report.md")
	f2 := filepath.Join(tmp, "b_notes.txt")
	f3 := filepath.Join(tmp, "c_script.go")
	for _, p := range []string{f1, f2, f3} {
		if err := os.WriteFile(p, []byte("sample content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	extFile := filepath.Join(extDir, "from_finder.txt")
	if err := os.WriteFile(extFile, []byte("dropped from OS"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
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
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Filtered order (dirs first, alpha asc): [0]=dest, [1]=a_report.md, [2]=b_notes.txt, [3]=c_script.go
	tab := app.curTab()
	tab.SelectedIdx = 1
	tab.AnchorIdx = 1

	// Keyboard Shift+Down extends multi-selection from index 1 -> 2 -> 3
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got != 2 {
		t.Fatalf("expected 2 selected items after Shift+Down, got %d", got)
	}
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got != 3 {
		t.Fatalf("expected 3 selected items after second Shift+Down, got %d", got)
	}
	// Shift+Up shrinks back to 2 selected items (a_report.md, b_notes.txt)
	tt.Key(ui.Shift, ui.KeyUp)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got != 2 {
		t.Fatalf("expected 2 selected items after Shift+Up, got %d", got)
	}

	// Build DragPayload from one of the selected items -> carries both selected paths
	payload := app.dragPayloadFor(tab, tab.Filtered[1], 1)
	if len(payload.Paths) != 2 {
		t.Fatalf("expected drag payload to carry 2 selected files, got %d", len(payload.Paths))
	}

	// Self-drop guard: dropping dest onto dest is a no-op
	app.handleDropToDir(DragPayload{HostID: provider.LocalHostID, Paths: []string{targetDir}}, provider.LocalHostID, targetDir)
	if _, err := os.Stat(targetDir); err != nil {
		t.Fatalf("self-drop should not disturb dest: %v", err)
	}

	// Drop the 2 selected files into dest/
	app.handleDropToDir(payload, provider.LocalHostID, targetDir)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(targetDir, "a_report.md")); err != nil {
		t.Fatalf("expected a_report.md in dest/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "b_notes.txt")); err != nil {
		t.Fatalf("expected b_notes.txt in dest/: %v", err)
	}

	// Single Cmd+Z undoes the entire multi-file drag-drop move!
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if _, err := os.Stat(f1); err != nil {
		t.Fatalf("expected Undo to restore a_report.md: %v", err)
	}
	if _, err := os.Stat(f2); err != nil {
		t.Fatalf("expected Undo to restore b_notes.txt: %v", err)
	}

	// Drop onto an AI category locks that category for dragged files
	app.handleDropToCategory(DragPayload{HostID: provider.LocalHostID, Paths: []string{f1, f2}}, "finance")
	meta, ok, err := eng.Store.GetFileAIMeta(context.Background(), string(provider.LocalHostID), f1)
	if err != nil || !ok || meta.CategoryID != "finance" || !meta.IsLocked {
		t.Fatalf("expected locked finance category after drop, got meta=%+v ok=%v err=%v", meta, ok, err)
	}

	// External OS file drop imports file into current directory
	app.handleExternalOSDrop(tab, []string{extFile})
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "from_finder.txt")); err != nil {
		t.Fatalf("expected external OS drop to import from_finder.txt: %v", err)
	}
}

func TestLanguageHotSwitchENAndZH(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "readme.md"), []byte("# Hi\n"), 0o644)

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewApp(eng, tmp)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("Favorites") || !tt.HasText("AI Categories") {
		t.Fatalf("expected English sidebar labels initially")
	}

	// Switch to Simplified Chinese at runtime
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if app.Language() != i18n.LangZH {
		t.Fatalf("expected active language %s, got %s", i18n.LangZH, app.Language())
	}
	if !tt.HasText("常用位置") || !tt.HasText("AI 智能分类") || !tt.HasText("代码项目") {
		t.Fatalf("expected Chinese sidebar labels after SetLanguage(zh-CN)")
	}

	// Open Shortcuts modal and filter by Chinese keyword "拖拽"
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	if !tt.HasText("键盘快捷键") {
		t.Fatalf("expected Chinese shortcuts modal title")
	}
	app.shortcutsQuery = "拖拽"
	tt.Frame()
	if !tt.HasText("Drag & Drop") || tt.HasText("显示 / 隐藏侧边栏") {
		t.Fatalf("expected Chinese keyword '拖拽' to filter shortcuts cleanly")
	}
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()

	// Toggle back to English
	app.toggleLanguage()
	tt.Frame()
	if app.Language() != i18n.LangEN || !tt.HasText("Favorites") {
		t.Fatalf("expected toggleLanguage to restore English UI")
	}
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
	cfg.Language = i18n.LangEN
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

	// 1b. Editable Breadcrumb Address Bar state
	app.startPathEdit(app.curTab())
	tt.Frame()
	savePNG("address-edit-dark.png")
	app.cancelPathEdit(app.curTab())
	tt.Frame()

	// 2. Right-click Popover Context Menu on archive.go
	_ = tt.RightClick("archive.go")
	tt.Frame()
	savePNG("context-menu-dark.png")
	tt.CloseMenu()
	tt.Frame()

	// 3. Grid View in dark monochrome (browsing internal/)
	app.navigateTo(app.curTab(), app.curTab().HostID, filepath.Join(rootDir, "internal"), "")
	app.viewMode = ViewGrid
	tt.Frame()
	savePNG("grid-view-dark.png")

	// 4. Quick-Jump Fuzzy Search Modal with matched character highlights ("int/pv")
	app.viewMode = ViewList
	app.navigateTo(app.curTab(), app.curTab().HostID, previewDir, "")
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	app.quickQuery = "int/pv"
	app.runQuickSearch()
	tt.Frame()
	savePNG("quick-jump-dark.png")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 5. v0.2 Organize Folder Diff Modal
	app.openOrganizeModal(app.curTab())
	tt.Frame()
	savePNG("organize-modal-dark.png")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 6. v0.2 AI Settings & Privacy Modal
	app.openAISettingsModal()
	tt.Frame()
	savePNG("ai-settings-dark.png")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 6b. v0.3 Add Remote Host Modal (Daemon / SSH)
	app.openAddHostModal()
	tt.Frame()
	savePNG("add-host-modal-dark.png")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 6c. Multi-Select & Keyboard Shortcuts Cheat Sheet Modal
	app.selectAllInTab(app.curTab())
	tt.Frame()
	savePNG("multiselect-dark.png")
	app.curTab().clearSelection()

	app.shortcutsOpen = true
	tt.Frame()
	savePNG("shortcuts-modal-dark.png")
	app.shortcutsOpen = false
	tt.Frame()

	// 7. Image Gallery Grid View + Right-Pane Native Image Inspector (browsing docs/screenshots/)
	shotsDir := filepath.Join(rootDir, "docs", "screenshots")
	app.navigateTo(app.curTab(), app.curTab().HostID, shotsDir, "")
	app.viewMode = ViewGrid
	tt.Frame()
	savePNG("image-gallery-dark.png")

	// 8. Light Monochrome + Dual-Pane Split
	app.viewMode = ViewList
	app.navigateTo(app.curTab(), app.curTab().HostID, previewDir, "")
	app.toggleTheme()
	app.dualPane = true
	tt.Frame()
	savePNG("main-light-split.png")

	// 9. Simplified Chinese (zh-CN) Dark Mode + Shortcuts Modal
	app.dualPane = false
	app.toggleTheme() // back to dark
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	savePNG("main-zh-dark.png")
	app.shortcutsQuery = ""
	app.shortcutsOpen = true
	tt.Frame()
	savePNG("shortcuts-zh-dark.png")
	app.shortcutsOpen = false
}

package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestHiddenFilesToolbarButtonLayoutAndToggle(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".hidden-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(root, "README.md"),
		filepath.Join(root, ".env"),
		filepath.Join(root, ".hidden-dir", "secret.txt"),
	} {
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, _ := newTestAppForTree(t, root)
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)
	tab := app.curTab()

	tt := ui.NewTester(app.View, 520, 650)
	tt.Frame()

	showLabel := app.hiddenFilesTooltip(tab)
	searchLabel := app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))
	folderLabel := app.t("pane.new_folder_tip")

	hiddenBtn, hiddenOK := tt.Find(showLabel)
	searchBtn, searchOK := tt.Find(searchLabel)
	folderBtn, folderOK := tt.Find(folderLabel)
	if !hiddenOK || !searchOK || !folderOK {
		t.Fatalf("missing toolbar buttons: hidden=%v search=%v folder=%v", hiddenOK, searchOK, folderOK)
	}
	if hiddenBtn.Y != searchBtn.Y || hiddenBtn.Y != folderBtn.Y {
		t.Fatalf("hidden files button should sit on the same row as folder & search: hidden=%+v folder=%+v search=%+v", hiddenBtn, folderBtn, searchBtn)
	}
	if hiddenBtn.X <= folderBtn.X || hiddenBtn.X+hiddenBtn.W > searchBtn.X {
		t.Fatalf("hidden files button should sit to the left of search and right of folder: folder=%+v hidden=%+v search=%+v", folderBtn, hiddenBtn, searchBtn)
	}

	if tab.ShowHidden || tt.HasText(".env") || tt.HasText(".hidden-dir") {
		t.Fatalf("hidden entries should be concealed by default: showHidden=%v filtered=%+v", tab.ShowHidden, tab.Filtered)
	}

	if err := tt.Click(showLabel); err != nil {
		t.Fatal(err)
	}
	if !tab.ShowHidden || !tab.ShowHiddenOverridden {
		t.Fatalf("clicking button should enable per-tab showHidden: showHidden=%v overridden=%v", tab.ShowHidden, tab.ShowHiddenOverridden)
	}
	if app.ShowHiddenDefault() {
		t.Fatal("clicking toolbar button must not overwrite the global default setting")
	}
	if !tt.HasText(".env") || !tt.HasText(".hidden-dir") {
		t.Fatalf("hidden entries should appear after clicking toggle: filtered=%+v", tab.Filtered)
	}

	hideLabel := app.hiddenFilesTooltip(tab)
	if hideLabel == showLabel {
		t.Fatalf("tooltip should switch to hide label when active: %q", hideLabel)
	}
	if err := tt.Click(hideLabel); err != nil {
		t.Fatal(err)
	}
	if tab.ShowHidden || tt.HasText(".env") || tt.HasText(".hidden-dir") {
		t.Fatalf("second click should conceal hidden entries again: showHidden=%v filtered=%+v", tab.ShowHidden, tab.Filtered)
	}

	// Tag / category views hide directory quick actions including hidden files toggle.
	tab.CategoryID = "tag:red"
	tab.CategoryLbl = "#Red"
	tt.Frame()
	if _, ok := tt.Find(app.hiddenFilesTooltip(tab)); ok {
		t.Fatal("hidden files button should not appear in tag category view")
	}
}

func TestHiddenFilesPerTabScopeAndSettingsDefaultSync(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{
		filepath.Join(root, "visible.txt"),
		filepath.Join(root, ".secret"),
	} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, eng := newTestAppForTree(t, root)
	peerApp := NewApp(eng, root)

	tab1 := app.curTab()
	tab2 := app.openNewTabInPane(0)
	peerTab := peerApp.curTab()

	if tab1.ShowHidden || tab2.ShowHidden || peerTab.ShowHidden {
		t.Fatal("all initial tabs should inherit Config.ShowHidden=false")
	}

	// Manually override tab1 only via shortcut helper.
	app.toggleTabShowHidden(tab1)
	if !tab1.ShowHidden || !tab1.ShowHiddenOverridden {
		t.Fatalf("tab1 should be manually enabled: %+v", tab1)
	}
	if tab2.ShowHidden || tab2.ShowHiddenOverridden {
		t.Fatalf("tab2 should remain unaffected by tab1 toggle: showHidden=%v overridden=%v", tab2.ShowHidden, tab2.ShowHiddenOverridden)
	}
	if eng.Config.ShowHidden {
		t.Fatal("manual tab toggle must not mutate Config.ShowHidden")
	}

	// Saving unrelated config (e.g. Vim mode) must not overwrite Config.ShowHidden.
	app.vimMode = !app.vimMode
	app.saveConfigAsync()
	if eng.Config.ShowHidden {
		t.Fatal("saveConfigAsync must not overwrite Config.ShowHidden with per-tab state")
	}

	// Toggle General settings switch via UI modal.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt := ui.NewTester(app.View, 980, 680)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	info, ok := tt.AccessByRole(ui.RoleSwitch, app.t("settings.show_hidden_default"))
	if !ok {
		t.Fatal("expected RoleSwitch for Show Hidden Files by Default")
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if !app.ShowHiddenDefault() || !eng.Config.ShowHidden {
		t.Fatal("settings switch should enable ShowHiddenDefault")
	}
	if !tab2.ShowHidden || tab2.ShowHiddenOverridden {
		t.Fatalf("non-overridden tab2 should follow new default: showHidden=%v overridden=%v", tab2.ShowHidden, tab2.ShowHiddenOverridden)
	}
	if !hasEntryNamed(tab2.Filtered, ".secret") {
		t.Fatalf("tab2 should refresh its listing when following default: %+v", tab2.Filtered)
	}

	// Cross-window SyncFromConfig updates non-overridden peer tabs.
	peerApp.SyncFromConfig()
	if !peerTab.ShowHidden || !hasEntryNamed(peerTab.Filtered, ".secret") {
		t.Fatalf("peer window non-overridden tab should follow synced default: showHidden=%v filtered=%+v", peerTab.ShowHidden, peerTab.Filtered)
	}

	// Newly opened tab inherits the updated default (true).
	tab3 := app.openNewTabInPane(0)
	if !tab3.ShowHidden || tab3.ShowHiddenOverridden || !hasEntryNamed(tab3.Filtered, ".secret") {
		t.Fatalf("new tab3 should inherit updated default=true: showHidden=%v overridden=%v filtered=%+v", tab3.ShowHidden, tab3.ShowHiddenOverridden, tab3.Filtered)
	}

	// Flipping default back to false updates non-overridden tabs (tab2, tab3, peerTab),
	// while preserving tab1's manual override.
	app.SetShowHiddenDefault(false)
	peerApp.SyncFromConfig()
	if !tab1.ShowHidden || !hasEntryNamed(tab1.Filtered, ".secret") {
		t.Fatalf("manually overridden tab1 should keep ShowHidden=true: showHidden=%v filtered=%+v", tab1.ShowHidden, tab1.Filtered)
	}
	for name, tb := range map[string]*Tab{"tab2": tab2, "tab3": tab3, "peerTab": peerTab} {
		if tb.ShowHidden || hasEntryNamed(tb.Filtered, ".secret") {
			t.Fatalf("%s should follow default=false: showHidden=%v filtered=%+v", name, tb.ShowHidden, tb.Filtered)
		}
	}
}

func TestHiddenFilesSyncsTreeSelectionImageAutoGridAndSearch(t *testing.T) {
	root := t.TempDir()
	hiddenDir := filepath.Join(root, ".hidden-dir")
	if err := os.MkdirAll(hiddenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(root, "a.jpg"),
		filepath.Join(root, "b.jpg"),
		filepath.Join(root, "c.jpg"),
		filepath.Join(root, "d.jpg"),
		filepath.Join(root, ".note1.txt"),
		filepath.Join(root, ".note2.txt"),
		filepath.Join(hiddenDir, "inside.txt"),
	} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, _ := newTestAppForTree(t, root)
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	tab := app.curTab()

	// ImageAutoGrid: 4 jpgs with hidden files concealed -> ImagePrimary=true -> ViewGrid.
	if !tab.ImagePrimary || tab.ViewMode != ViewGrid {
		t.Fatalf("expected image-primary grid with hidden concealed: primary=%v mode=%v", tab.ImagePrimary, tab.ViewMode)
	}

	// Directory search still finds hidden files even while ShowHidden=false.
	tab.FilterText = "note1"
	app.applyFilterAndSort(tab)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != ".note1.txt" {
		t.Fatalf("search should still match hidden files when ShowHidden=false: %+v", tab.Filtered)
	}
	tab.FilterText = ""
	app.applyFilterAndSort(tab)

	// Toggle ShowHidden ON -> 4 jpgs + 2 hidden .txt = 66% -> ImagePrimary becomes false -> ViewList.
	app.toggleTabShowHidden(tab)
	if tab.ImagePrimary || tab.ViewMode != ViewList {
		t.Fatalf("expected ImagePrimary=false and ViewList when hidden txt files are shown: primary=%v mode=%v", tab.ImagePrimary, tab.ViewMode)
	}

	// Selecting a hidden file and then hiding it clears selection instead of shifting to another entry.
	hiddenFile := filepath.Join(root, ".note1.txt")
	if !app.selectPathInTab(tab, hiddenFile) {
		t.Fatal("expected .note1.txt to be selectable when ShowHidden=true")
	}
	tab.SelectedSet = map[string]bool{hiddenFile: true}
	app.toggleTabShowHidden(tab)
	if !tab.ImagePrimary || tab.ViewMode != ViewGrid {
		t.Fatalf("expected ImagePrimary=true and ViewGrid when hidden files are concealed again: primary=%v mode=%v", tab.ImagePrimary, tab.ViewMode)
	}
	if tab.SelectedIdx != -1 || len(tab.SelectedSet) != 0 {
		t.Fatalf("selection on newly hidden entry should be cleared: idx=%d set=%+v", tab.SelectedIdx, tab.SelectedSet)
	}

	// Tree mode: expanding a hidden directory, concealing hidden files, then showing them again restores rows.
	app.SetViewMode(ViewTree)
	app.toggleTabShowHidden(tab) // ON
	app.expandTreeDir(tab, hiddenDir)
	if !hasTreeEntryNamed(tab.TreeRows, "inside.txt") {
		t.Fatalf("expected expanded hidden dir child in tree rows: %+v", tab.TreeRows)
	}
	app.toggleTabShowHidden(tab) // OFF
	if hasTreeEntryNamed(tab.TreeRows, ".hidden-dir") || hasTreeEntryNamed(tab.TreeRows, "inside.txt") {
		t.Fatalf("hidden dir and children should disappear from tree rows when concealed: %+v", tab.TreeRows)
	}
	app.toggleTabShowHidden(tab) // ON again
	if !hasTreeEntryNamed(tab.TreeRows, ".hidden-dir") || !hasTreeEntryNamed(tab.TreeRows, "inside.txt") {
		t.Fatalf("expanded hidden dir should reappear in tree rows when shown again: %+v", tab.TreeRows)
	}
}

func TestHiddenEntryDimmedColors(t *testing.T) {
	for _, pal := range []theme.Palette{theme.Dark, theme.Light} {
		app := &App{palette: pal}
		normal := provider.Entry{Name: "README.md", IsHidden: false}
		hidden := provider.Entry{Name: ".env", IsHidden: true}

		if got := app.entryNameColor(normal); got != pal.TextPrimary {
			t.Fatalf("%s normal name color = %+v, want %+v", pal.Name, got, pal.TextPrimary)
		}
		if got := app.entryNameColor(hidden); got.A >= pal.TextPrimary.A {
			t.Fatalf("%s hidden name color should be dimmed: hidden=%+v normal=%+v", pal.Name, got, pal.TextPrimary)
		}
		if got := app.entryMetaColor(hidden); got.A >= pal.TextMuted.A {
			t.Fatalf("%s hidden meta color should be dimmed: hidden=%+v normal=%+v", pal.Name, got, pal.TextMuted)
		}
	}
}

func hasEntryNamed(entries []provider.Entry, name string) bool {
	for _, e := range entries {
		if e.Name == name {
			return true
		}
	}
	return false
}

func hasTreeEntryNamed(rows []TreeRow, name string) bool {
	for _, r := range rows {
		if r.Kind == TreeRowEntry && r.Entry.Name == name {
			return true
		}
	}
	return false
}

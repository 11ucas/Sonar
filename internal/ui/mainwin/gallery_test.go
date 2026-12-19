package mainwin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newGalleryTestApp(t *testing.T, root string, mutate func(*config.Config)) (*App, *engine.Engine) {
	t.Helper()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	if mutate != nil {
		mutate(cfg)
	}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	app := NewApp(eng, root)
	t.Cleanup(func() {
		app.Close()
		_ = eng.Close()
	})
	return app, eng
}

func writeGalleryFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gallerySelectedName(t *testing.T, app *App, tab *Tab) string {
	t.Helper()
	ent, ok := app.selectedEntry(tab)
	if !ok {
		return ""
	}
	return ent.Name
}

func TestGalleryModeFallbackPersistenceAndSplitDemotion(t *testing.T) {
	root := t.TempDir()
	writeGalleryFile(t, filepath.Join(root, "a.txt"), "a")
	writeGalleryFile(t, filepath.Join(root, "b.txt"), "b")

	app, eng := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGrid)
	app.SetViewMode(ViewGallery)
	if app.curViewMode() != ViewGallery || !app.isGalleryActive(tab) {
		t.Fatalf("expected active gallery, got %v", app.curViewMode())
	}
	if app.preferredViewMode != ViewGallery || app.lastNonGalleryViewMode != ViewGrid {
		t.Fatalf("preferred/fallback = %v/%v, want Gallery/Grid", app.preferredViewMode, app.lastNonGalleryViewMode)
	}
	if eng.Config.PreferredViewMode != "gallery" || eng.Config.LastNonGalleryMode != "grid" {
		t.Fatalf("persisted config = %q/%q, want gallery/grid", eng.Config.PreferredViewMode, eng.Config.LastNonGalleryMode)
	}

	// A fresh window reads the persisted preference and lands in gallery.
	root2 := t.TempDir()
	writeGalleryFile(t, filepath.Join(root2, "first.txt"), "1")
	writeGalleryFile(t, filepath.Join(root2, "second.txt"), "2")
	app2, _ := newGalleryTestApp(t, root2, func(cfg *config.Config) {
		cfg.PreferredViewMode = "gallery"
		cfg.LastNonGalleryMode = "grid"
	})
	tab2 := app2.curTab()
	if app2.curViewMode() != ViewGallery || tab2.ViewMode != ViewGallery {
		t.Fatalf("expected restored gallery preference, got mode=%v view=%v", app2.curViewMode(), tab2.ViewMode)
	}
	if got := gallerySelectedName(t, app2, tab2); got != "first.txt" {
		t.Fatalf("expected first item selected on gallery entry, got %q", got)
	}

	// Virtual collections never use gallery and fall back to the last non-gallery view.
	cat := &Tab{CategoryID: recentCategoryID, ViewMode: ViewGallery}
	if got := app2.effectiveViewMode(cat); got != ViewGrid {
		t.Fatalf("category gallery fallback = %v, want Grid", got)
	}
	app2.SetViewModeForTab(cat, ViewGallery)
	if cat.ViewMode != ViewGallery {
		t.Fatalf("SetViewModeForTab on category changed mode to %v", cat.ViewMode)
	}
	if got := app2.effectiveViewMode(cat); got != ViewGrid {
		t.Fatalf("category effective mode = %v, want Grid fallback", got)
	}

	// Splitting demotes gallery tabs to the fallback view and unsplitting does not auto-return.
	split := app2.splitDirTab(app2.activeDirPaneID, 0, SplitHorizontal)
	if split == nil || app2.dirPaneCount() != 2 {
		t.Fatalf("expected 2 panes after split, got %d", app2.dirPaneCount())
	}
	for _, tb := range app2.allTabs() {
		if tb.ViewMode == ViewGallery || app2.isGalleryActive(tb) {
			t.Fatalf("expected split tab demoted, got view=%v active=%v", tb.ViewMode, app2.isGalleryActive(tb))
		}
		if app2.effectiveViewMode(tb) != ViewGrid {
			t.Fatalf("split tab fallback = %v, want Grid", app2.effectiveViewMode(tb))
		}
	}
	if app2.preferredViewMode != ViewGallery {
		t.Fatalf("split demotion must keep preferred Gallery, got %v", app2.preferredViewMode)
	}
	// Closing the split pane restores single-pane layout but keeps the demoted view.
	secondTab := split.activeTab()
	if secondTab == nil {
		t.Fatal("missing second pane tab")
	}
	app2.closeDirTab(split.ID, secondTab.ID)
	if app2.dirPaneCount() != 1 {
		t.Fatalf("expected 1 pane after closing split, got %d", app2.dirPaneCount())
	}
	for _, tb := range app2.allTabs() {
		if tb.ViewMode == ViewGallery {
			t.Fatalf("tab auto-returned to Gallery after unsplitting")
		}
		if app2.effectiveViewMode(tb) != ViewGrid {
			t.Fatalf("post-unsplit effective mode = %v, want Grid", app2.effectiveViewMode(tb))
		}
	}
}

func TestGalleryAutoRulesTakePriorityOverPreferredGallery(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.png", "b.png", "c.png", "d.png"} {
		writeGalleryFile(t, filepath.Join(root, "images", name), "x")
	}
	writeGalleryFile(t, filepath.Join(root, "repo", ".git", "HEAD"), "ref: refs/heads/main\n")
	writeGalleryFile(t, filepath.Join(root, "plain", "note.txt"), "note")

	cases := []struct {
		dir  string
		want ViewMode
	}{
		{"images", ViewGrid},
		{"repo", ViewTree},
		{"plain", ViewGallery},
	}
	for _, tc := range cases {
		t.Run(tc.dir, func(t *testing.T) {
			dir := filepath.Join(root, tc.dir)
			app, _ := newGalleryTestApp(t, dir, func(cfg *config.Config) {
				cfg.PreferredViewMode = "gallery"
				cfg.LastNonGalleryMode = "list"
				cfg.ImageAutoGrid = true
				cfg.GitAutoTree = true
			})
			if got := app.curViewMode(); got != tc.want {
				t.Fatalf("mode in %s = %v, want %v", tc.dir, got, tc.want)
			}
		})
	}
}

func TestGalleryNavigationPreviewSelectionAndMetadata(t *testing.T) {
	root := t.TempDir()
	names := []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"}
	for i, name := range names {
		writeGalleryFile(t, filepath.Join(root, name), "content-"+string(rune('A'+i)))
	}
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	if gallerySelectedName(t, app, tab) != "a.txt" {
		t.Fatalf("expected a.txt auto-selected, got %q", gallerySelectedName(t, app, tab))
	}
	if tab.GalleryPreview == nil || tab.GalleryPreview.Path != filepath.Join(root, "a.txt") {
		t.Fatalf("gallery preview path = %v, want a.txt", tab.GalleryPreview)
	}
	if tab.GalleryPreview.NativeTextBody == "" || !contains(tab.GalleryPreview.NativeTextBody, "content-A") {
		t.Fatalf("expected native text body for a.txt, got %q", tab.GalleryPreview.NativeTextBody)
	}

	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	tt.Frame()
	strip, ok := tt.AccessByRole(ui.RoleGroup, app.t("gallery.strip_label"))
	if !ok || strip.Bounds.W <= 0 || strip.Bounds.H < galleryStripHeight-2 {
		t.Fatalf("gallery filmstrip not rendered at expected size: %+v ok=%v", strip.Bounds, ok)
	}
	if !tt.HasText("content-A") {
		t.Fatalf("expected top preview to render selected file content")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "a.txt"); !ok {
		t.Fatalf("expected filmstrip item accessible as button named a.txt")
	}
	if !tt.HasText(app.t("toolbar.gallery_view")) {
		t.Fatalf("expected gallery view control tooltip in top bar")
	}

	// Right/Down move forward; Left/Up move back; ends do not wrap.
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.SelectedIdx != 1 || gallerySelectedName(t, app, tab) != "b.txt" {
		t.Fatalf("after Right: idx=%d name=%q", tab.SelectedIdx, gallerySelectedName(t, app, tab))
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if tab.SelectedIdx != 2 {
		t.Fatalf("after Down: idx=%d", tab.SelectedIdx)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if tab.SelectedIdx != 1 {
		t.Fatalf("after Left: idx=%d", tab.SelectedIdx)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if tab.SelectedIdx != 0 {
		t.Fatalf("after Up: idx=%d", tab.SelectedIdx)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if tab.SelectedIdx != 0 {
		t.Fatalf("Left at first item wrapped to %d", tab.SelectedIdx)
	}
	for i := 0; i < 8; i++ {
		tt.Key(0, ui.KeyRight)
		tt.Frame()
	}
	if tab.SelectedIdx != len(names)-1 {
		t.Fatalf("Right at end wrapped or stopped early: idx=%d", tab.SelectedIdx)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tab.SelectedIdx != len(names)-1 {
		t.Fatalf("Right at last item wrapped to %d", tab.SelectedIdx)
	}

	// Shift+Left grows the selection range, and metadata switches to the aggregate summary.
	tt.Key(ui.Shift, ui.KeyLeft)
	tt.Frame()
	if len(tab.SelectedSet) != 2 || tab.SelectedIdx != len(names)-2 {
		t.Fatalf("after Shift+Left: set=%v idx=%d", tab.SelectedSet, tab.SelectedIdx)
	}
	if !tt.HasText(app.tf("gallery.selected_count", 2)) {
		t.Fatalf("expected aggregate metadata text, got %v", tt.Texts())
	}

	// Clicking the strip's blank padding clears selection and shows the neutral state.
	tt.ClickAt(strip.Bounds.X+4, strip.Bounds.Y+3)
	tt.Frame()
	tt.Frame()
	if tab.SelectedIdx != -1 || len(tab.SelectedSet) != 0 {
		t.Fatalf("blank click did not clear selection: idx=%d set=%v", tab.SelectedIdx, tab.SelectedSet)
	}
	if !tt.HasText(app.t("gallery.no_selection")) {
		t.Fatalf("expected no-selection metadata state, got %v", tt.Texts())
	}
}

func TestGalleryFilmstripWheelScrollsWithoutChangingSelection(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 30; i++ {
		name := filepath.Join(root, "item-"+twoDigit(i)+".txt")
		writeGalleryFile(t, name, "body")
	}
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	tt := ui.NewTester(app.View, 900, 700)
	tt.Frame()
	tt.Frame()
	strip, ok := tt.AccessByRole(ui.RoleGroup, app.t("gallery.strip_label"))
	if !ok {
		t.Fatal("missing gallery filmstrip")
	}
	if tab.galleryScroll.MaxX <= 0 {
		t.Fatalf("expected overflowing filmstrip, maxX=%v", tab.galleryScroll.MaxX)
	}
	beforeX := tab.galleryScroll.X
	beforeIdx := tab.SelectedIdx
	cx := strip.Bounds.X + strip.Bounds.W/2
	cy := strip.Bounds.Y + strip.Bounds.H/2
	tt.Wheel(cx, cy, 0, 160)
	tt.Frame()
	if tab.galleryScroll.X <= beforeX {
		t.Fatalf("vertical wheel did not scroll filmstrip horizontally: before=%v after=%v", beforeX, tab.galleryScroll.X)
	}
	if tab.SelectedIdx != beforeIdx {
		t.Fatalf("wheel scroll changed selection from %d to %d", beforeIdx, tab.SelectedIdx)
	}

	// Keyboard selection auto-scrolls far-away items into the rendered window.
	for i := 0; i < 20; i++ {
		app.moveGallerySelection(tab, 1)
	}
	tt.Frame()
	tt.Frame()
	if tab.SelectedIdx != 20 {
		t.Fatalf("selection idx=%d, want 20", tab.SelectedIdx)
	}
	if tab.galleryScroll.X <= beforeX {
		t.Fatalf("expected keyboard navigation to auto-scroll, x=%v", tab.galleryScroll.X)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "item-20.txt"); !ok {
		t.Fatalf("selected item was not virtualized into view")
	}
}

func TestGalleryFilterSortDeleteAndRenameState(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha.txt")
	beta := filepath.Join(root, "beta.txt")
	gamma := filepath.Join(root, "gamma.txt")
	writeGalleryFile(t, alpha, "a")
	writeGalleryFile(t, beta, "b")
	writeGalleryFile(t, gamma, "g")
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	if !app.selectPathInTab(tab, beta) {
		t.Fatal("could not select beta")
	}
	app.syncPreviewForTab(tab)

	// Filtering hides beta and selects the first match; clearing restores beta.
	tab.SearchOpen = true
	tab.FilterText = "alpha"
	app.applyFilterAndSort(tab)
	app.syncPreviewForTab(tab)
	if gallerySelectedName(t, app, tab) != "alpha.txt" {
		t.Fatalf("filtered selection = %q, want alpha.txt", gallerySelectedName(t, app, tab))
	}
	app.closeDirectorySearch(tab)
	if gallerySelectedName(t, app, tab) != "beta.txt" {
		t.Fatalf("clearing filter did not restore beta, got %q", gallerySelectedName(t, app, tab))
	}

	// Sorting preserves the selected path and updates its index.
	app.setSortForTab(tab, SortName, true)
	if gallerySelectedName(t, app, tab) != "beta.txt" {
		t.Fatalf("sort changed selection to %q", gallerySelectedName(t, app, tab))
	}
	if len(tab.Filtered) != 3 || tab.Filtered[0].Name != "gamma.txt" {
		t.Fatalf("unexpected descending order: %+v", entryNames(tab.Filtered))
	}

	// Deleting the selected file externally selects the next item at the old position,
	// then the previous item when the selection was last.
	if err := os.Remove(beta); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(tab)
	if gallerySelectedName(t, app, tab) != "alpha.txt" {
		t.Fatalf("after deleting beta selected %q, want alpha.txt", gallerySelectedName(t, app, tab))
	}
	if err := os.Remove(alpha); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(tab)
	if gallerySelectedName(t, app, tab) != "gamma.txt" {
		t.Fatalf("after deleting alpha selected %q, want gamma.txt", gallerySelectedName(t, app, tab))
	}

	// Renaming keeps the renamed entry selected.
	selected, _ := app.selectedEntry(tab)
	app.openRenameDialog(tab, selected)
	app.dialogInput = "delta.txt"
	app.submitDialog()
	if gallerySelectedName(t, app, tab) != "delta.txt" {
		t.Fatalf("after rename selected %q, want delta.txt", gallerySelectedName(t, app, tab))
	}
	if _, err := os.Stat(filepath.Join(root, "delta.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
}

func TestGalleryBackForwardRestoresPerDirectorySelection(t *testing.T) {
	root := t.TempDir()
	dirA := filepath.Join(root, "A")
	dirB := filepath.Join(root, "B")
	for _, n := range []string{"a1.txt", "a2.txt", "a3.txt"} {
		writeGalleryFile(t, filepath.Join(dirA, n), n)
	}
	for _, n := range []string{"b1.txt", "b2.txt", "b3.txt"} {
		writeGalleryFile(t, filepath.Join(dirB, n), n)
	}
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)

	app.navigateTo(tab, provider.LocalHostID, dirA, "")
	if gallerySelectedName(t, app, tab) != "a1.txt" {
		t.Fatalf("dirA initial selection = %q", gallerySelectedName(t, app, tab))
	}
	if !app.selectPathInTab(tab, filepath.Join(dirA, "a2.txt")) {
		t.Fatal("select a2 failed")
	}
	app.syncPreviewForTab(tab)
	app.navigateTo(tab, provider.LocalHostID, dirB, "")
	if gallerySelectedName(t, app, tab) != "b1.txt" {
		t.Fatalf("dirB initial selection = %q", gallerySelectedName(t, app, tab))
	}
	if !app.selectPathInTab(tab, filepath.Join(dirB, "b3.txt")) {
		t.Fatal("select b3 failed")
	}
	app.syncPreviewForTab(tab)

	app.goBack(tab)
	if tab.Dir != dirA || gallerySelectedName(t, app, tab) != "a2.txt" {
		t.Fatalf("back state dir=%q selected=%q, want A/a2.txt", tab.Dir, gallerySelectedName(t, app, tab))
	}
	app.goForward(tab)
	if tab.Dir != dirB || gallerySelectedName(t, app, tab) != "b3.txt" {
		t.Fatalf("forward state dir=%q selected=%q, want B/b3.txt", tab.Dir, gallerySelectedName(t, app, tab))
	}
}

func TestGallerySuspendsAndRestoresPreviewPane(t *testing.T) {
	root := t.TempDir()
	writeGalleryFile(t, filepath.Join(root, "a.txt"), "a")
	writeGalleryFile(t, filepath.Join(root, "b.txt"), "b")
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewList)
	ent := tab.Filtered[0]
	app.openFileInNewPreviewTab(ent)
	if !tab.ShowPreview || tab.PreviewRoot.totalTabCount() != 1 {
		t.Fatalf("expected pinned preview open, show=%v tabs=%d", tab.ShowPreview, tab.PreviewRoot.totalTabCount())
	}
	oldPaneID := tab.ActivePreviewPaneID
	oldTabID := tab.PreviewRoot.findPane(oldPaneID).activeTab().ID

	app.SetViewModeForTab(tab, ViewGallery)
	if !tab.ShowPreview || tab.PreviewRoot.totalTabCount() != 1 {
		t.Fatalf("gallery altered saved preview state: show=%v tabs=%d", tab.ShowPreview, tab.PreviewRoot.totalTabCount())
	}
	if tab.GalleryPreview == nil || tab.GalleryPreview.Path == "" {
		t.Fatal("expected gallery preview tab")
	}
	// Preview toggle/split commands do not change the gallery layout.
	app.togglePreviewOrMultiColumn(tab)
	app.splitPreviewTab(oldPaneID, oldTabID, SplitHorizontal)
	if tab.PreviewRoot.totalTabCount() != 1 || tab.PreviewRoot.leafCount() != 1 {
		t.Fatalf("preview commands mutated suspended preview tree: tabs=%d leaves=%d", tab.PreviewRoot.totalTabCount(), tab.PreviewRoot.leafCount())
	}
	if !tab.ShowPreview {
		t.Fatal("preview toggle changed saved ShowPreview while in gallery")
	}

	app.SetViewModeForTab(tab, ViewList)
	if !tab.ShowPreview || tab.PreviewRoot.totalTabCount() != 1 || tab.PreviewRoot.findPane(oldPaneID).activeTab().ID != oldTabID {
		t.Fatalf("exiting gallery did not restore original preview pane")
	}
	if tab.GalleryPreview != nil && (tab.GalleryPreview.Path != "" || tab.GalleryPreview.WV != nil) {
		t.Fatalf("gallery preview not cleared on exit: path=%q", tab.GalleryPreview.Path)
	}
	// Closing the preview before gallery keeps it closed after exit.
	app.setTabPreviewOpen(tab, false)
	app.SetViewModeForTab(tab, ViewGallery)
	app.SetViewModeForTab(tab, ViewList)
	if tab.ShowPreview {
		t.Fatal("gallery re-opened a previously closed preview pane")
	}
}

func TestGalleryEmptyDirectoryKeepsFrame(t *testing.T) {
	root := t.TempDir()
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	tt := ui.NewTester(app.View, 1000, 740)
	tt.Frame()
	tt.Frame()
	if strip, ok := tt.AccessByRole(ui.RoleGroup, app.t("gallery.strip_label")); !ok || strip.Bounds.H <= 0 {
		t.Fatal("empty directory did not keep gallery filmstrip frame")
	}
	if !tt.HasText(app.t("pane.empty")) {
		t.Fatalf("expected empty directory copy, got %v", tt.Texts())
	}
	if !tt.HasText(app.t("gallery.no_selection")) {
		t.Fatalf("expected empty metadata copy, got %v", tt.Texts())
	}
	if tab.SelectedIdx != -1 {
		t.Fatalf("empty directory selected index = %d", tab.SelectedIdx)
	}
	// Blank context menu remains available in the empty gallery.
	strip, _ := tt.AccessByRole(ui.RoleGroup, app.t("gallery.strip_label"))
	tt.RightClickAt(strip.Bounds.X+strip.Bounds.W/2, strip.Bounds.Y+strip.Bounds.H/2)
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.new_folder")); err != nil {
		t.Fatalf("empty gallery context menu missing New Folder: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !app.dialogOpen || app.dialogKind != DialogNewFolder {
		t.Fatal("New Folder dialog did not open from empty gallery context menu")
	}
	app.dialogOpen = false
}

func TestGalleryDebouncedPreviewCoalescesRapidSelection(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeGalleryFile(t, filepath.Join(root, name), "content "+name)
	}
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	// Force deferred loading even without a live window.
	app.galleryForceDebounce = true
	app.clearGalleryPreview(tab)
	app.syncPreviewForTab(tab)
	if tab.galleryPreviewDue.IsZero() || !tab.galleryPreviewLoading {
		t.Fatalf("expected pending deferred gallery preview")
	}
	app.moveGallerySelection(tab, 1)
	app.moveGallerySelection(tab, 1)
	if tab.galleryPreviewPath != filepath.Join(root, "c.txt") {
		t.Fatalf("pending preview path = %q, want c.txt", tab.galleryPreviewPath)
	}
	// Force the coalescing window to elapse and flush only the final item.
	tab.galleryPreviewDue = tab.galleryPreviewDue.Add(-galleryPreviewDelay - 1)
	app.flushGalleryPreview(tab)
	if tab.galleryPreviewLoading || tab.GalleryPreview.Path != filepath.Join(root, "c.txt") {
		t.Fatalf("flush state loading=%v path=%q", tab.galleryPreviewLoading, tab.GalleryPreview.Path)
	}
	if tab.GalleryPreview.Plan.Entry.Name != "c.txt" {
		t.Fatalf("final loaded entry = %q, want c.txt", tab.GalleryPreview.Plan.Entry.Name)
	}
}

func twoDigit(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func entryNames(entries []provider.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name
	}
	return out
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestGalleryShortcutToolbarEntryAndClickSelection(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeGalleryFile(t, filepath.Join(root, name), "content-"+name)
	}
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	tt := ui.NewTester(app.View, 1000, 740)
	tt.Frame()

	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	tt.Frame()
	if app.curViewMode() != ViewGallery {
		t.Fatalf("Cmd+4 did not enter gallery, mode=%v", app.curViewMode())
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, app.t("gallery.strip_label")); !ok {
		t.Fatal("gallery filmstrip missing after Cmd+4")
	}
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if app.curViewMode() != ViewList {
		t.Fatalf("Cmd+1 did not return to list, mode=%v", app.curViewMode())
	}

	// The topbar icon is an entry point after the tree mode button.
	if err := tt.Click(app.t("toolbar.gallery_view")); err != nil {
		t.Fatalf("clicking gallery toolbar icon failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
	if app.curViewMode() != ViewGallery {
		t.Fatalf("toolbar gallery icon did not enter gallery, mode=%v", app.curViewMode())
	}

	// Plain click selects an item and updates the preview immediately.
	if err := tt.Click("c.txt"); err != nil {
		t.Fatalf("clicking c.txt tile failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if gallerySelectedName(t, app, tab) != "c.txt" {
		t.Fatalf("click selected %q, want c.txt", gallerySelectedName(t, app, tab))
	}
	if !tt.HasText("content-c.txt") {
		t.Fatalf("click did not update preview content, texts=%v", tt.Texts())
	}

	// Gallery is unavailable once the directory area splits.
	app.SetViewModeForTab(tab, ViewGrid)
	split := app.splitDirTab(app.activeDirPaneID, 0, SplitHorizontal)
	if split == nil {
		t.Fatal("split failed")
	}
	tt.Frame()
	active := app.curTab()
	if app.galleryAllowedForTab(active) {
		t.Fatal("gallery should be unavailable in split pane")
	}
}

func TestGallerySplitButtonDisabledState(t *testing.T) {
	root := t.TempDir()
	writeGalleryFile(t, filepath.Join(root, "a.txt"), "a")
	writeGalleryFile(t, filepath.Join(root, "b.txt"), "b")
	app, _ := newGalleryTestApp(t, root, nil)
	app.SetViewMode(ViewGallery)
	split := app.splitDirTab(app.activeDirPaneID, 0, SplitHorizontal)
	if split == nil {
		t.Fatal("split failed")
	}
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()
	tt.Frame()
	active := app.curTab()
	if app.galleryAllowedForTab(active) {
		t.Fatal("gallery should be unavailable after split")
	}
	_ = tt.Click(app.t("toolbar.gallery_off"))
	tt.Frame()
	for _, tb := range app.allTabs() {
		if app.isGalleryActive(tb) || tb.ViewMode == ViewGallery {
			t.Fatal("split pane entered gallery through disabled control")
		}
	}
}

func TestGallerySortSubmenuInMoreMenu(t *testing.T) {
	root := t.TempDir()
	writeGalleryFile(t, filepath.Join(root, "alpha.txt"), "1")
	writeGalleryFile(t, filepath.Join(root, "beta.txt"), "22")
	writeGalleryFile(t, filepath.Join(root, "gamma.txt"), "333")
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	selected, _ := app.selectedEntry(tab)
	tt := ui.NewTester(app.View, 1000, 740)
	tt.Frame()
	tt.Frame()
	if err := tt.Click(app.t("pane.more_actions")); err != nil {
		t.Fatalf("open more menu: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.sort"), app.t("menu.sort_descending")); err != nil {
		t.Fatalf("choose descending sort: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !tab.SortDesc || tab.SortField != SortName {
		t.Fatalf("sort state = %v desc=%v, want Name/desc", tab.SortField, tab.SortDesc)
	}
	if tab.Filtered[0].Name != "gamma.txt" || tab.Filtered[2].Name != "alpha.txt" {
		t.Fatalf("descending order = %v", entryNames(tab.Filtered))
	}
	if got, _ := app.selectedEntry(tab); got.Path != selected.Path {
		t.Fatalf("sort menu changed selection from %s to %s", selected.Path, got.Path)
	}

	if err := tt.Click(app.t("pane.more_actions")); err != nil {
		t.Fatalf("reopen more menu: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.sort"), app.t("pane.col_size")); err != nil {
		t.Fatalf("choose size sort: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if tab.SortField != SortSize || !tab.SortDesc {
		t.Fatalf("size sort state = %v desc=%v, want Size/desc default", tab.SortField, tab.SortDesc)
	}
	if tab.Filtered[0].Name != "gamma.txt" {
		t.Fatalf("size sort first = %q, want gamma.txt", tab.Filtered[0].Name)
	}
}

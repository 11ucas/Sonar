package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newTabMoveTestApp(t *testing.T, startDir string, lang string) (*App, *engine.Engine, string) {
	t.Helper()
	trashDir := filepath.Join(t.TempDir(), "trash")
	trashSeq := 0
	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{startDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
		TrashFn: func(p string) (string, error) {
			if err := os.MkdirAll(trashDir, 0o755); err != nil {
				return "", err
			}
			trashSeq++
			dst := filepath.Join(trashDir, filepath.Base(p))
			if _, err := os.Stat(dst); err == nil {
				dst = filepath.Join(trashDir, filepath.Base(p)+"_"+time.Now().Format("150405.000000"))
			}
			return dst, os.Rename(p, dst)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { eng.Close() })

	app := NewApp(eng, startDir)
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	app.categoryLoadAsyncFn = func(fn func()) { fn() }
	t.Cleanup(func() { app.Close() })
	return app, eng, trashDir
}

func addDirectoryTab(app *App, hostID provider.HostID, dir string) *Tab {
	nt := app.newWorkspaceTab(hostID, dir)
	pane := app.activeDirPane()
	pane.Tabs = append(pane.Tabs, nt)
	app.loadDirInternal(nt, hostID, dir, "")
	return nt
}

func TestTreeAncestorDescendantDeduplication(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	subDir := filepath.Join(srcDir, "pkg")
	deepDir := filepath.Join(subDir, "deep")
	_ = os.MkdirAll(deepDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)

	nestedFile := filepath.Join(deepDir, "a.go")
	topFile := filepath.Join(srcDir, "readme.md")
	_ = os.WriteFile(nestedFile, []byte("package deep"), 0o644)
	_ = os.WriteFile(topFile, []byte("# readme"), 0o644)

	got := dedupeMovePaths(provider.LocalHostID, []string{nestedFile, subDir, deepDir, topFile, subDir})
	if len(got) != 2 || got[0] != subDir || got[1] != topFile {
		t.Fatalf("expected deduped [%s, %s], got %v", subDir, topFile, got)
	}

	// Remote POSIX paths deduplication
	remoteGot := dedupeMovePaths("remote-1", []string{"/srv/app/dir/a.txt", "/srv/app/dir", "/srv/app/dir2/b.txt"})
	if len(remoteGot) != 2 || remoteGot[0] != "/srv/app/dir" || remoteGot[1] != "/srv/app/dir2/b.txt" {
		t.Fatalf("unexpected remote dedupe result: %v", remoteGot)
	}

	// End-to-end Tree View move when both parent folder and child file are selected
	app, _, _ := newTabMoveTestApp(t, srcDir, i18n.LangEN)
	addDirectoryTab(app, provider.LocalHostID, dstDir)
	app.SetViewMode(ViewTree)
	app.expandTreeDir(app.curTab(), subDir)
	app.expandTreeDir(app.curTab(), deepDir)

	app.initiateSameHostMove(provider.LocalHostID, []string{subDir, deepDir, nestedFile, topFile}, dstDir)
	waitLocalJobsForTest(t, app)
	if _, err := os.Stat(filepath.Join(dstDir, "pkg", "deep", "a.go")); err != nil {
		t.Fatalf("expected nested file moved via parent folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "readme.md")); err != nil {
		t.Fatalf("expected topFile moved: %v", err)
	}
	if _, err := os.Stat(subDir); !os.IsNotExist(err) {
		t.Fatalf("expected original subDir moved away")
	}
}

func TestMarqueeSelectionAndBlankClickDeselect(t *testing.T) {
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, "alpha_dir"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "alpha_dir", "inner.txt"), []byte("inner"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "beta.txt"), []byte("beta"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "gamma.txt"), []byte("gamma"), 0o644)

	app, _, _ := newTabMoveTestApp(t, tmp, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. List View marquee: press in blank space below rows, drag up across beta.txt & gamma.txt
	rBeta, ok := tt.Find("beta.txt")
	if !ok {
		t.Fatal("expected beta.txt in list view")
	}
	rGamma, ok := tt.Find("gamma.txt")
	if !ok {
		t.Fatal("expected gamma.txt in list view")
	}

	blankX := rGamma.X + 40
	blankY := rGamma.Y + rGamma.H + 80
	tt.Press(blankX, blankY)
	tt.Frame()
	tt.Move(rBeta.X+10, rBeta.Y+rBeta.H/2)
	tt.Frame()
	tt.Release(rBeta.X+10, rBeta.Y+rBeta.H/2)
	tt.Frame()

	tab := app.curTab()
	if got := len(app.selectedEntries(tab)); got != 2 {
		t.Fatalf("list marquee: expected 2 selected items, got %d (SelectedSet=%v)", got, tab.SelectedSet)
	}
	if !tab.SelectedSet[filepath.Join(tmp, "beta.txt")] || !tab.SelectedSet[filepath.Join(tmp, "gamma.txt")] {
		t.Fatalf("list marquee: expected beta.txt and gamma.txt selected, got %v", tab.SelectedSet)
	}

	// Click blank space clears multi-selection
	tt.ClickAt(blankX, blankY)
	tt.Frame()
	if len(tab.SelectedSet) != 0 {
		t.Fatalf("expected blank click to clear SelectedSet, got %v", tab.SelectedSet)
	}

	// 2. Grid View marquee + corner checkbox badge + blank click deselect
	app.SetViewMode(ViewGrid)
	tt.Frame()
	rGridAlpha, ok := tt.Find("alpha_dir")
	if !ok {
		t.Fatal("expected alpha_dir in grid view")
	}
	rGridBeta, ok := tt.Find("beta.txt")
	if !ok {
		t.Fatal("expected beta.txt in grid view")
	}

	gridBlankX := rGridBeta.X + 20
	gridBlankY := rGridBeta.Y + 180
	tt.Press(gridBlankX, gridBlankY)
	tt.Frame()
	tt.Move(rGridAlpha.X+10, rGridAlpha.Y-20)
	tt.Frame()
	tt.Release(rGridAlpha.X+10, rGridAlpha.Y-20)
	tt.Frame()

	if got := len(app.selectedEntries(tab)); got < 2 {
		t.Fatalf("grid marquee: expected >=2 selected items, got %d (SelectedSet=%v)", got, tab.SelectedSet)
	}
	if !tt.HasText("✓") {
		t.Fatalf("grid multi-select: expected corner checkbox checkmark '✓' to be visible")
	}
	tt.ClickAt(gridBlankX, gridBlankY)
	tt.Frame()
	if len(tab.SelectedSet) != 0 {
		t.Fatalf("grid blank click: expected SelectedSet cleared, got %v", tab.SelectedSet)
	}

	// 3. Tree View marquee
	app.SetViewMode(ViewTree)
	app.expandTreeDir(tab, filepath.Join(tmp, "alpha_dir"))
	tt.Frame()
	rTreeInner, ok := tt.Find("inner.txt")
	if !ok {
		t.Fatal("expected inner.txt in expanded tree view")
	}
	rTreeGamma, ok := tt.Find("gamma.txt")
	if !ok {
		t.Fatal("expected gamma.txt in tree view")
	}
	treeBlankY := rTreeGamma.Y + rTreeGamma.H + 80
	tt.Press(rTreeGamma.X+30, treeBlankY)
	tt.Frame()
	tt.Move(rTreeInner.X+10, rTreeInner.Y+rTreeInner.H/2)
	tt.Frame()
	tt.Release(rTreeInner.X+10, rTreeInner.Y+rTreeInner.H/2)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got < 2 {
		t.Fatalf("tree marquee: expected >=2 selected items, got %d (SelectedSet=%v)", got, tab.SelectedSet)
	}

	// 4. Additive marquee in List view (hold Cmd while marquee-selecting adds to existing selection)
	app.SetViewMode(ViewList)
	tab.clearSelection()
	tab.SelectedIdx = 0 // alpha_dir
	tab.AnchorIdx = 0
	tt.Frame()
	rGamma, _ = tt.Find("gamma.txt")
	tt.HoldModifiers(ui.Cmd)
	tt.Press(rGamma.X+40, rGamma.Y+rGamma.H+80)
	tt.Frame()
	tt.Move(rGamma.X+10, rGamma.Y+rGamma.H/2)
	tt.Frame()
	tt.Release(rGamma.X+10, rGamma.Y+rGamma.H/2)
	tt.HoldModifiers(0)
	tt.Frame()
	if !tab.SelectedSet[filepath.Join(tmp, "alpha_dir")] || !tab.SelectedSet[filepath.Join(tmp, "gamma.txt")] {
		t.Fatalf("additive marquee: expected alpha_dir + gamma.txt both selected, got %v", tab.SelectedSet)
	}
}

func TestMarqueeFromBottomPaddingAfterScrolling(t *testing.T) {
	for _, view := range []struct {
		name string
		mode ViewMode
	}{
		{"list", ViewList},
		{"tree", ViewTree},
		{"grid", ViewGrid},
	} {
		t.Run(view.name, func(t *testing.T) {
			dir := t.TempDir()
			const fileCount = 40
			for i := range fileCount {
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file-%02d.txt", i)), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app, _, _ := newTabMoveTestApp(t, dir, i18n.LangEN)
			app.SetViewMode(view.mode)
			tab := app.curTab()
			handle := &tab.ListState.Handle
			scrollToEnd := tab.ListState.ScrollToEnd
			switch view.mode {
			case ViewTree:
				handle = &tab.TreeState.Handle
				scrollToEnd = tab.TreeState.ScrollToEnd
			case ViewGrid:
				handle = &tab.GridState.Handle
				scrollToEnd = func() { tab.GridState.ScrollTo(fileCount-1, ui.End) }
			}
			var bounds ui.Rect
			tt := ui.NewTester(func(c *ui.Context) {
				app.View(c)
				bounds = handle.Bounds(c)
			}, 1280, 600)
			tt.Frame()
			scrollToEnd()
			tt.Frame()
			last, ok := tt.Find("file-39.txt")
			if !ok {
				t.Fatal("last file missing at scroll end")
			}
			previous, ok := tt.Find("file-38.txt")
			if !ok {
				t.Fatal("second to last file missing at scroll end")
			}

			x, y := last.X+10, bounds.Y+bounds.H-14
			dstX, dstY := previous.X+20, previous.Y+previous.H/2
			tt.Press(x, y)
			tt.Frame()
			if !app.marquee.Tracking {
				t.Fatalf("marquee did not start at (%v, %v) in viewport %v", x, y, bounds)
			}
			tt.Move(dstX, dstY)
			tt.Frame()
			tt.Release(dstX, dstY)
			tt.Frame()
			selected := app.curTab().SelectedSet
			if !selected[filepath.Join(dir, "file-38.txt")] || !selected[filepath.Join(dir, "file-39.txt")] {
				t.Fatalf("expected marquee from below the last item to select both files, got %v", selected)
			}
		})
	}
}

func TestMarqueeAutoScroll(t *testing.T) {
	dir := t.TempDir()
	const fileCount = 120
	fileName := func(i int) string { return fmt.Sprintf("file-%03d.txt", i) }
	for i := range fileCount {
		if err := os.WriteFile(filepath.Join(dir, fileName(i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, view := range []struct {
		name string
		mode ViewMode
	}{
		{"list", ViewList},
		{"tree", ViewTree},
		{"grid", ViewGrid},
	} {
		for _, direction := range []string{"up", "down"} {
			t.Run(view.name+"/"+direction, func(t *testing.T) {
				app, _, _ := newTabMoveTestApp(t, dir, i18n.LangEN)
				app.SetViewMode(view.mode)
				tab := app.curTab()
				handle, scroll, scrollTo := &tab.ListState.Handle, &tab.listScroll, tab.ListState.ScrollTo
				switch view.mode {
				case ViewTree:
					handle, scroll, scrollTo = &tab.TreeState.Handle, &tab.treeScroll, tab.TreeState.ScrollTo
				case ViewGrid:
					handle, scroll, scrollTo = &tab.GridState.Handle, &tab.gridScroll, tab.GridState.ScrollTo
				}
				var bounds ui.Rect
				tt := ui.NewTester(func(c *ui.Context) {
					app.View(c)
					bounds = handle.Bounds(c)
				}, 1280, 600)
				scrollTo(fileCount/2, ui.Center)
				tt.Frame()
				startOffset := scroll.Y

				anchorY := bounds.Y + bounds.H/2
				anchorPath := filepath.Join(dir, fileName(fileCount/2))
				edgeY, step := bounds.Y-2, -1
				if direction == "down" {
					edgeY, step = bounds.Y+bounds.H-1, 1
				}
				offscreenName := fileName(fileCount/2 + step*16)
				offscreenPath := filepath.Join(dir, offscreenName)
				if box, found := tt.Find(offscreenName); found && rectsIntersect(bounds, box) {
					t.Fatalf("%s should start outside the viewport (item %v, viewport %v, offset %v)", offscreenName, box, bounds, startOffset)
				}
				// Start in the right padding, just inside the scrollbar track.
				tt.Press(bounds.X+bounds.W-10, anchorY-float32(step)*20)
				tt.Frame()
				if !app.marquee.Tracking {
					t.Fatal("marquee did not start in right padding")
				}
				tt.Move(bounds.X+1, edgeY)
				tt.Frame()
				initialCount := len(tab.SelectedSet)
				if !tab.SelectedSet[anchorPath] {
					t.Fatalf("file at drag origin missing from initial selection (%d files)", initialCount)
				}
				tt.Advance(time.Second)
				if moved := (scroll.Y - startOffset) * float32(step); moved < bounds.H {
					t.Fatalf("stationary pointer scrolled %.1f DIPs, want at least one viewport (%.1f)", moved, bounds.H)
				}
				if !tab.SelectedSet[offscreenPath] || !tab.SelectedSet[anchorPath] {
					t.Fatalf("scrolling should select %s and retain the anchor file (%d → %d selected)", offscreenName, initialCount, len(tab.SelectedSet))
				}
				tt.Move(bounds.X+1, bounds.Y+bounds.H/2)
				tt.Frame()
				stoppedOffset := scroll.Y
				tt.Advance(200 * time.Millisecond)
				if scroll.Y != stoppedOffset {
					t.Fatal("scrolling continued after leaving the edge")
				}
				tt.Move(bounds.X+1, edgeY)
				tt.Advance(100 * time.Millisecond)
				tt.Release(bounds.X+1, edgeY)
				tt.Frame()
				stoppedOffset = scroll.Y
				tt.Advance(200 * time.Millisecond)
				if scroll.Y != stoppedOffset || app.marquee.Tracking || !tab.SelectedSet[offscreenPath] || !tab.SelectedSet[anchorPath] {
					t.Fatal("releasing at the edge should stop scrolling and preserve the selection")
				}
			})
		}
	}
}

func TestFileContextMenuPreservesSelectionAndPreview(t *testing.T) {
	for _, view := range []struct {
		name string
		mode ViewMode
	}{
		{"list", ViewList},
		{"tree", ViewTree},
		{"grid", ViewGrid},
	} {
		t.Run(view.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt"} {
				if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app, _, _ := newTabMoveTestApp(t, dir, i18n.LangEN)
			app.SetViewMode(view.mode)
			app.setPreviewOpen(true)
			tab := app.curTab()
			alphaPath := filepath.Join(dir, "alpha.txt")
			gammaPath := filepath.Join(dir, "gamma.txt")
			tab.SelectedIdx, tab.AnchorIdx = 0, 2
			tab.SelectedSet = map[string]bool{alphaPath: true, gammaPath: true}
			app.syncPreview()

			tt := ui.NewTester(app.View, 1280, 800)
			tt.Frame()
			checkSelection := func() {
				t.Helper()
				if tab.SelectedIdx != 0 || tab.AnchorIdx != 2 || len(tab.SelectedSet) != 2 || !tab.SelectedSet[alphaPath] || !tab.SelectedSet[gammaPath] {
					t.Fatalf("selection changed: index=%d anchor=%d set=%v", tab.SelectedIdx, tab.AnchorIdx, tab.SelectedSet)
				}
				if pt := app.activePreviewPane().activeTab(); pt == nil || pt.Path != alphaPath {
					t.Fatalf("expected alpha.txt to stay in preview, got %+v", pt)
				}
			}
			openMenu := func() {
				t.Helper()
				if err := tt.RightClick("beta.txt"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if len(tt.Menu()) == 0 {
					t.Fatal("file context menu did not open")
				}
			}
			beta, ok := tt.Find("beta.txt")
			if !ok {
				t.Fatal("beta.txt missing")
			}
			x, y := int(beta.X)-3, int(beta.Y)-3
			background := tt.Image().RGBAAt(x, y)
			openMenu()
			tt.Move(0, 0)
			tt.Advance(time.Second)
			checkSelection()
			if tt.Image().RGBAAt(x, y) == background {
				t.Fatal("expected the menu target to be highlighted")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if len(tt.Menu()) != 0 {
				t.Fatal("file context menu did not close")
			}
			checkSelection()
			tt.Advance(time.Second)
			if tt.Image().RGBAAt(x, y) != background {
				t.Fatal("expected the temporary highlight to disappear")
			}

			openMenu()
			if err := tt.ChooseMenuItem(app.t("menu.copy")); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if cb := app.clipboard; cb == nil || len(cb.Paths) != 1 || cb.Paths[0] != filepath.Join(dir, "beta.txt") {
				t.Fatalf("expected Copy to target beta.txt, got %+v", cb)
			}
			checkSelection()
		})
	}
}

func TestDragMultiSelectToTopTabAndUndo(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "source")
	dstDir := filepath.Join(tmp, "target_tab")
	subFolder := filepath.Join(srcDir, "docs_folder")
	_ = os.MkdirAll(subFolder, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	_ = os.WriteFile(filepath.Join(subFolder, "child.txt"), []byte("child"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "a_file.txt"), []byte("a"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "b_file.txt"), []byte("b"), 0o644)

	app, _, _ := newTabMoveTestApp(t, srcDir, i18n.LangEN)
	dstTab := addDirectoryTab(app, provider.LocalHostID, dstDir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Select docs_folder (idx 0) and a_file.txt (idx 1) via Shift+Down
	srcTab := app.curTab()
	srcTab.SelectedIdx = 0
	srcTab.AnchorIdx = 0
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if got := len(app.selectedEntries(srcTab)); got != 2 {
		t.Fatalf("expected 2 selected items, got %d", got)
	}

	rItem, ok := tt.Find("a_file.txt")
	if !ok {
		t.Fatal("expected a_file.txt in list")
	}
	rTab, ok := tt.Find("target_tab")
	if !ok {
		t.Fatal("expected target_tab in top tab bar")
	}

	// Drag multi-selected items directly onto top tab pill and release immediately (<500ms)
	tt.Press(rItem.X+10, rItem.Y+rItem.H/2)
	tt.Frame()
	tt.Move(rItem.X+25, rItem.Y+rItem.H/2) // cross drag threshold
	tt.Frame()
	tt.Move(rTab.X+rTab.W/2, rTab.Y+rTab.H/2)
	tt.Frame()
	tt.Release(rTab.X+rTab.W/2, rTab.Y+rTab.H/2)
	tt.Frame()

	// Must stay on Tab 0
	if app.activeDirPane().ActiveIdx != 0 {
		t.Fatalf("expected to remain on active tab 0 after direct drop, got %d", app.activeDirPane().ActiveIdx)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "docs_folder", "child.txt")); err != nil {
		t.Fatalf("expected docs_folder moved to target_tab: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "a_file.txt")); err != nil {
		t.Fatalf("expected a_file.txt moved to target_tab: %v", err)
	}
	// Both source tab and inactive target tab must be refreshed
	if len(srcTab.Filtered) != 1 || srcTab.Filtered[0].Name != "b_file.txt" {
		t.Fatalf("expected source tab refreshed with only b_file.txt, got %+v", srcTab.Filtered)
	}
	if len(dstTab.Filtered) != 2 {
		t.Fatalf("expected inactive target tab refreshed with 2 moved items, got %d", len(dstTab.Filtered))
	}
	if !strings.Contains(app.statusNote, "2") || !strings.Contains(app.statusNote, "target_tab") {
		t.Fatalf("expected statusNote to mention moved count and target_tab, got %q", app.statusNote)
	}

	// Single Cmd+Z undoes move and refreshes both tabs
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(srcDir, "docs_folder", "child.txt")); err != nil {
		t.Fatalf("expected Undo to restore docs_folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srcDir, "a_file.txt")); err != nil {
		t.Fatalf("expected Undo to restore a_file.txt: %v", err)
	}
	if len(dstTab.Filtered) != 0 {
		t.Fatalf("expected target tab refreshed empty after Undo, got %d", len(dstTab.Filtered))
	}
}

func TestDragHoverTopTabSpringLoadAutoSwitch(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "origin")
	dstDir := filepath.Join(tmp, "dest_workspace")
	nestedDir := filepath.Join(dstDir, "nested_sub")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(nestedDir, 0o755)
	_ = os.WriteFile(filepath.Join(srcDir, "report.md"), []byte("hello"), 0o644)

	app, _, _ := newTabMoveTestApp(t, srcDir, i18n.LangEN)
	addDirectoryTab(app, provider.LocalHostID, dstDir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	rItem, ok := tt.Find("report.md")
	if !ok {
		t.Fatal("expected report.md")
	}
	rTab, ok := tt.Find("dest_workspace")
	if !ok {
		t.Fatal("expected dest_workspace tab")
	}

	// Start dragging report.md and hover over dest_workspace tab
	tt.Press(rItem.X+10, rItem.Y+rItem.H/2)
	tt.Frame()
	tt.Move(rItem.X+30, rItem.Y+rItem.H/2)
	tt.Frame()
	tt.Move(rTab.X+rTab.W/2, rTab.Y+rTab.H/2)
	tt.Frame()

	// After 300ms (<500ms), must NOT have switched yet
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if app.activeDirPane().ActiveIdx != 0 {
		t.Fatalf("expected not to switch before 500ms, activeTab=%d", app.activeDirPane().ActiveIdx)
	}

	// After another 250ms (>=500ms total), must auto-switch to Tab 1
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if app.activeDirPane().ActiveIdx != 1 {
		t.Fatalf("expected spring-load auto-switch to tab 1 at 500ms, got activeTab=%d", app.activeDirPane().ActiveIdx)
	}

	// Now continue dragging down into nested_sub inside Tab 1 and release
	rNested, ok := tt.Find("nested_sub")
	if !ok {
		t.Fatal("expected nested_sub visible after auto-switching to tab 1")
	}
	tt.Move(rNested.X+15, rNested.Y+rNested.H/2)
	tt.Frame()
	tt.Release(rNested.X+15, rNested.Y+rNested.H/2)
	tt.Frame()

	if _, err := os.Stat(filepath.Join(nestedDir, "report.md")); err != nil {
		t.Fatalf("expected report.md moved into nested_sub after spring-load switch: %v", err)
	}
}

func TestTopTabDropExclusionsAndActiveTabTreeLift(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "tree_root")
	subDir := filepath.Join(srcDir, "sub")
	_ = os.MkdirAll(subDir, 0o755)
	subFile := filepath.Join(subDir, "leaf.txt")
	_ = os.WriteFile(subFile, []byte("leaf"), 0o644)

	app, eng, _ := newTabMoveTestApp(t, srcDir, i18n.LangEN)

	// Add a Finder tag collection tab and a remote host tab
	catTab := app.newWorkspaceTab(provider.LocalHostID, "")
	catTab.CategoryID = "finance"
	catTab.CategoryLbl = "Finance"
	app.activeDirPane().Tabs = append(app.activeDirPane().Tabs, catTab)

	remoteID := provider.HostID("remote-box")
	eng.Registry.Register(&stubRemoteProvider{id: remoteID, name: "remote-box", kind: "ssh", homeDir: "/remote", online: true})
	remoteTab := addDirectoryTab(app, remoteID, "/remote/work")

	// Eligibility checks
	payload := DragPayload{HostID: provider.LocalHostID, Paths: []string{subFile}}
	if app.canMovePayloadToTab(payload, catTab) {
		t.Fatalf("tag collection tab must NOT accept drag-drop move")
	}
	if app.canMovePayloadToTab(payload, remoteTab) {
		t.Fatalf("Cross-host tab must NOT accept drag-drop move")
	}
	if !app.canMovePayloadToTab(payload, app.activeDirPane().Tabs[0]) {
		t.Fatalf("Active tab MUST accept tree subfolder item to lift to root")
	}

	// Verify UI drag onto active tab in Tree view lifts leaf.txt into tree_root
	app.SetViewMode(ViewTree)
	app.expandTreeDir(app.curTab(), subDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	rLeaf, ok := tt.Find("leaf.txt")
	if !ok {
		t.Fatal("expected leaf.txt in tree view")
	}
	rActiveTab, ok := tt.Find("tree_root")
	if !ok {
		t.Fatal("expected tree_root in top tab bar")
	}

	tt.Press(rLeaf.X+10, rLeaf.Y+rLeaf.H/2)
	tt.Frame()
	tt.Move(rLeaf.X+25, rLeaf.Y+rLeaf.H/2)
	tt.Frame()
	tt.Move(rActiveTab.X+rActiveTab.W/2, rActiveTab.Y+rActiveTab.H/2)
	tt.Frame()
	tt.Release(rActiveTab.X+rActiveTab.W/2, rActiveTab.Y+rActiveTab.H/2)
	tt.Frame()

	if _, err := os.Stat(filepath.Join(srcDir, "leaf.txt")); err != nil {
		t.Fatalf("expected leaf.txt lifted into tree_root: %v", err)
	}
}

func TestRightClickMoveToTabSubmenuAndDisambiguation(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "workspace")
	archiveDir := filepath.Join(tmp, "archive")
	sharedA := filepath.Join(tmp, "projA", "shared")
	sharedB := filepath.Join(tmp, "projB", "shared")
	for _, d := range []string{srcDir, archiveDir, sharedA, sharedB} {
		_ = os.MkdirAll(d, 0o755)
	}
	_ = os.MkdirAll(filepath.Join(srcDir, "folder1"), 0o755)
	_ = os.WriteFile(filepath.Join(srcDir, "one.txt"), []byte("1"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "two.txt"), []byte("2"), 0o644)

	app, eng, _ := newTabMoveTestApp(t, srcDir, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Only 1 tab open -> Move to Tab must be hidden
	if err := tt.RightClick("one.txt"); err != nil {
		t.Fatalf("right-click one.txt failed: %v", err)
	}
	tt.Frame()
	for _, item := range tt.Menu() {
		if strings.Contains(item, "Move to Tab") {
			t.Fatalf("expected Move to Tab to be hidden when no other valid directory tab exists, menu=%v", tt.Menu())
		}
	}
	tt.CloseMenu()
	tt.Frame()

	// 2. Open archive, projA/shared, projB/shared, tag collection tab, and remote tab
	archiveTab := addDirectoryTab(app, provider.LocalHostID, archiveDir)
	addDirectoryTab(app, provider.LocalHostID, sharedA)
	sharedBTab := addDirectoryTab(app, provider.LocalHostID, sharedB)

	catTab := app.newWorkspaceTab(provider.LocalHostID, "")
	catTab.CategoryID = "docs"
	catTab.CategoryLbl = "Documents"
	app.activeDirPane().Tabs = append(app.activeDirPane().Tabs, catTab)

	remoteID := provider.HostID("ssh-prod")
	eng.Registry.Register(&stubRemoteProvider{id: remoteID, name: "ssh-prod", kind: "ssh", homeDir: "/srv", online: true})
	addDirectoryTab(app, remoteID, "/srv/prod")
	tt.Frame()

	// Verify disambiguation labels directly
	targets := app.moveToTabTargets(provider.LocalHostID, []string{filepath.Join(srcDir, "one.txt")})
	if len(targets) != 3 {
		t.Fatalf("expected 3 eligible same-host directory tabs (excluding current, tag, remote), got %d: %+v", len(targets), targets)
	}
	if targets[0].Label != "archive" {
		t.Fatalf("expected unique tab label 'archive', got %q", targets[0].Label)
	}
	if !strings.HasPrefix(targets[1].Label, "shared (") || !strings.Contains(targets[1].Label, "projA") {
		t.Fatalf("expected disambiguated projA/shared label, got %q", targets[1].Label)
	}
	if !strings.HasPrefix(targets[2].Label, "shared (") || !strings.Contains(targets[2].Label, "projB") {
		t.Fatalf("expected disambiguated projB/shared label, got %q", targets[2].Label)
	}

	// Single-select right-click -> Move to Tab -> archive
	if err := tt.RightClick("one.txt"); err != nil {
		t.Fatalf("right-click one.txt failed: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Move to Tab", "archive"); err != nil {
		t.Fatalf("ChooseMenuItem Move to Tab -> archive failed: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if app.activeDirPane().ActiveIdx != 0 {
		t.Fatalf("expected to remain on tab 0, got %d", app.activeDirPane().ActiveIdx)
	}
	if _, err := os.Stat(filepath.Join(archiveDir, "one.txt")); err != nil {
		t.Fatalf("expected one.txt moved to archive: %v", err)
	}
	if len(archiveTab.Filtered) != 1 || archiveTab.Filtered[0].Name != "one.txt" {
		t.Fatalf("expected archive tab refreshed, got %+v", archiveTab.Filtered)
	}

	// Multi-select folder1 + two.txt -> right-click -> Move 2 Items to Tab -> shared (projB)
	srcTab := app.curTab()
	srcTab.SelectedIdx = 0
	srcTab.AnchorIdx = 0
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if err := tt.RightClick("two.txt"); err != nil {
		t.Fatalf("right-click two.txt failed: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Move 2 Items to Tab", targets[2].Label); err != nil {
		t.Fatalf("ChooseMenuItem Move 2 Items to Tab failed: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()

	if _, err := os.Stat(filepath.Join(sharedB, "folder1")); err != nil {
		t.Fatalf("expected folder1 moved to projB/shared: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sharedB, "two.txt")); err != nil {
		t.Fatalf("expected two.txt moved to projB/shared: %v", err)
	}
	if len(sharedBTab.Filtered) != 2 {
		t.Fatalf("expected projB/shared tab refreshed with 2 items, got %d", len(sharedBTab.Filtered))
	}

	// Verify ZH menu text after language switch
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	srcTab.SelectedIdx = 0
	srcTab.AnchorIdx = 0
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if err := tt.RightClick("two.txt"); err != nil {
		t.Fatalf("right-click two.txt (ZH) failed: %v", err)
	}
	tt.Frame()
	foundZH := false
	for _, item := range tt.Menu() {
		if item == "移动 2 项到标签页" {
			foundZH = true
		}
	}
	if !foundZH {
		t.Fatalf("expected ZH submenu '移动 2 项到标签页', got menu=%v", tt.Menu())
	}
	tt.CloseMenu()
}

func TestMoveConflictDialogOverwriteRenameSkipApplyAllCancel(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(filepath.Join(srcDir, "folderX"), 0o755)
	_ = os.MkdirAll(filepath.Join(dstDir, "folderX"), 0o755)
	_ = os.WriteFile(filepath.Join(srcDir, "folderX", "from_src.txt"), []byte("new-dir"), 0o644)
	_ = os.WriteFile(filepath.Join(dstDir, "folderX", "from_dst.txt"), []byte("old-dir"), 0o644)

	_ = os.WriteFile(filepath.Join(srcDir, "a.txt"), []byte("new-a"), 0o644)
	_ = os.WriteFile(filepath.Join(dstDir, "a.txt"), []byte("old-a"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "b.txt"), []byte("new-b"), 0o644)
	_ = os.WriteFile(filepath.Join(dstDir, "b.txt"), []byte("old-b"), 0o644)
	_ = os.WriteFile(filepath.Join(srcDir, "clean.txt"), []byte("clean"), 0o644)

	app, _, _ := newTabMoveTestApp(t, srcDir, i18n.LangEN)
	dstTab := addDirectoryTab(app, provider.LocalHostID, dstDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	allSrc := []string{
		filepath.Join(srcDir, "clean.txt"),
		filepath.Join(srcDir, "a.txt"),
		filepath.Join(srcDir, "b.txt"),
		filepath.Join(srcDir, "folderX"),
	}

	// 1. Test Cancel leaves everything untouched (including non-conflicting clean.txt)
	app.initiateSameHostMove(provider.LocalHostID, allSrc, dstDir)
	tt.Frame()
	if !app.moveConflictOpen || !tt.HasText("Name Conflict") {
		t.Fatalf("expected Name Conflict modal to open")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel failed: %v", err)
	}
	tt.Frame()
	if app.moveConflictOpen {
		t.Fatalf("expected conflict modal closed after Cancel")
	}
	if _, err := os.Stat(filepath.Join(dstDir, "clean.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected Cancel to not move clean.txt")
	}

	// 2. Test individual choices: a.txt -> Overwrite, b.txt -> Keep Both (Rename), folderX -> Skip
	app.initiateSameHostMove(provider.LocalHostID, allSrc, dstDir)
	tt.Frame()
	if !tt.HasText("1 of 3 conflicts") {
		t.Fatalf("expected '1 of 3 conflicts' indicator")
	}
	if err := tt.Click("Overwrite"); err != nil {
		t.Fatalf("click Overwrite failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2 of 3 conflicts") {
		t.Fatalf("expected '2 of 3 conflicts' indicator")
	}
	if err := tt.Click("Keep Both (Rename)"); err != nil {
		t.Fatalf("click Keep Both failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("3 of 3 conflicts") {
		t.Fatalf("expected '3 of 3 conflicts' indicator")
	}
	if err := tt.Click("Skip"); err != nil {
		t.Fatalf("click Skip failed: %v", err)
	}
	waitLocalJobsForTest(t, app)
	tt.Frame()

	if app.moveConflictOpen {
		t.Fatalf("expected conflict modal closed after resolving all 3 conflicts")
	}
	// Verify results on disk
	if _, err := os.Stat(filepath.Join(dstDir, "clean.txt")); err != nil {
		t.Fatalf("expected clean.txt moved: %v", err)
	}
	gotA, _ := os.ReadFile(filepath.Join(dstDir, "a.txt"))
	if string(gotA) != "new-a" {
		t.Fatalf("expected a.txt overwritten with 'new-a', got %q", string(gotA))
	}
	gotBOld, _ := os.ReadFile(filepath.Join(dstDir, "b.txt"))
	gotBCopy, _ := os.ReadFile(filepath.Join(dstDir, "b copy.txt"))
	if string(gotBOld) != "old-b" || string(gotBCopy) != "new-b" {
		t.Fatalf("expected b.txt kept ('old-b') and 'b copy.txt' created ('new-b'), got %q / %q", string(gotBOld), string(gotBCopy))
	}
	if _, err := os.Stat(filepath.Join(srcDir, "folderX", "from_src.txt")); err != nil {
		t.Fatalf("expected skipped folderX to remain in srcDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "folderX", "from_dst.txt")); err != nil {
		t.Fatalf("expected dstDir/folderX to remain untouched: %v", err)
	}
	// Single Cmd+Z undoes the entire batch including restoring old a.txt from Trash!
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	gotARestored, _ := os.ReadFile(filepath.Join(dstDir, "a.txt"))
	gotASrc, _ := os.ReadFile(filepath.Join(srcDir, "a.txt"))
	if string(gotARestored) != "old-a" || string(gotASrc) != "new-a" {
		t.Fatalf("expected Undo to restore both old dst a.txt (%q) and src a.txt (%q)", string(gotARestored), string(gotASrc))
	}
	if _, err := os.Stat(filepath.Join(srcDir, "b.txt")); err != nil {
		t.Fatalf("expected Undo to restore b.txt to srcDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "b copy.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected Undo to remove b copy.txt from dstDir")
	}

	// 3. Test Apply to All + Overwrite (resolves file + folder conflicts in one click)
	app.initiateSameHostMove(provider.LocalHostID, []string{
		filepath.Join(srcDir, "a.txt"),
		filepath.Join(srcDir, "folderX"),
	}, dstDir)
	tt.Frame()
	if err := tt.Click("Apply to all remaining conflicts"); err != nil {
		t.Fatalf("click Apply to all failed: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Overwrite"); err != nil {
		t.Fatalf("click Overwrite with Apply to all failed: %v", err)
	}
	waitLocalJobsForTest(t, app)
	tt.Frame()
	if app.moveConflictOpen {
		t.Fatalf("expected modal closed after Apply to all + Overwrite")
	}
	if _, err := os.Stat(filepath.Join(dstDir, "folderX", "from_src.txt")); err != nil {
		t.Fatalf("expected folderX overwritten with from_src.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "folderX", "from_dst.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected old dst folderX contents replaced wholesale")
	}
	_ = dstTab

	// Single Cmd+Z restores replaced folderX too!
	if _, err := app.eng.FileOps.Undo(context.Background()); err != nil {
		t.Fatalf("Undo failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "folderX", "from_dst.txt")); err != nil {
		t.Fatalf("expected Undo to restore old dstDir/folderX from Trash: %v", err)
	}
	if _, err := os.Stat(filepath.Join(srcDir, "folderX", "from_src.txt")); err != nil {
		t.Fatalf("expected Undo to restore srcDir/folderX: %v", err)
	}

	// 4. Unified scope: dragging onto a subfolder row via handleDropToDir also opens conflict dialog
	sub := filepath.Join(srcDir, "sub")
	_ = os.MkdirAll(sub, 0o755)
	_ = os.WriteFile(filepath.Join(sub, "a.txt"), []byte("sub-old"), 0o644)
	app.handleDropToDir(DragPayload{HostID: provider.LocalHostID, Paths: []string{filepath.Join(srcDir, "a.txt")}}, provider.LocalHostID, sub)
	tt.Frame()
	if !app.moveConflictOpen {
		t.Fatalf("expected handleDropToDir on conflicting subfolder to open unified conflict dialog")
	}
	app.cancelMoveConflict()

	// 5. Multi-source same-basename collision (two files named dup.txt from different subfolders moved to dstDir)
	d1 := filepath.Join(srcDir, "d1")
	d2 := filepath.Join(srcDir, "d2")
	_ = os.MkdirAll(d1, 0o755)
	_ = os.MkdirAll(d2, 0o755)
	_ = os.WriteFile(filepath.Join(d1, "dup.txt"), []byte("from-d1"), 0o644)
	_ = os.WriteFile(filepath.Join(d2, "dup.txt"), []byte("from-d2"), 0o644)
	app.initiateSameHostMove(provider.LocalHostID, []string{
		filepath.Join(d1, "dup.txt"),
		filepath.Join(d2, "dup.txt"),
	}, dstDir)
	tt.Frame()
	if !app.moveConflictOpen {
		t.Fatalf("expected second dup.txt to trigger conflict dialog")
	}
	if err := tt.Click("Keep Both (Rename)"); err != nil {
		t.Fatalf("click Keep Both on dup.txt failed: %v", err)
	}
	waitLocalJobsForTest(t, app)
	tt.Frame()
	got1, _ := os.ReadFile(filepath.Join(dstDir, "dup.txt"))
	got2, _ := os.ReadFile(filepath.Join(dstDir, "dup copy.txt"))
	if string(got1) != "from-d1" || string(got2) != "from-d2" {
		t.Fatalf("expected both dup.txt (%q) and dup copy.txt (%q) preserved", string(got1), string(got2))
	}
}

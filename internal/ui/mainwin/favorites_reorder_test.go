package mainwin

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newFavoritesReorderTestApp(t *testing.T) (*App, []string) {
	t.Helper()
	tmp := t.TempDir()
	names := []string{"alpha", "beta", "gamma", "delta"}
	dirs := make([]string, len(names))
	favCfg := make([]config.FavoriteConfig, len(names))
	for i, name := range names {
		d := filepath.Join(tmp, name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		dirs[i] = d
		favCfg[i] = config.FavoriteConfig{Path: d, Label: name}
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	cfg.Favorites = favCfg
	cfg.FavoritesInitialized = true

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, dirs[0])
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	app.categoryLoadAsyncFn = func(fn func()) { fn() }
	app.SetChromePlatform("darwin")
	t.Cleanup(func() { app.Close() })
	return app, dirs
}

func favoritePaths(items []favoriteItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Path
	}
	return out
}

func assertFavoritePaths(t *testing.T, got []favoriteItem, want ...string) {
	t.Helper()
	paths := favoritePaths(got)
	if len(paths) != len(want) {
		t.Fatalf("favorites len = %d, want %d (%v vs %v)", len(paths), len(want), paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("favorites[%d] = %q, want %q (all=%v)", i, paths[i], want[i], paths)
		}
	}
}

func TestFavoriteDragReorderDownAndUpWithSlotClaimAnimation(t *testing.T) {
	app, dirs := newFavoritesReorderTestApp(t)
	dirA, dirB, dirC, dirD := dirs[0], dirs[1], dirs[2], dirs[3]

	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	tt.Frame()

	alphaRect, ok := tt.Find("alpha")
	if !ok {
		t.Fatal("could not locate sidebar favorite alpha")
	}
	betaRect, ok := tt.Find("beta")
	if !ok {
		t.Fatal("could not locate sidebar favorite beta")
	}
	step := betaRect.Y - alphaRect.Y
	if step <= 0 {
		t.Fatalf("expected positive row step, got %.2f", step)
	}

	// Drag alpha (idx 0) down by 2 slots to gamma's slot (idx 2).
	startX := alphaRect.X + alphaRect.W/2
	startY := alphaRect.Y + alphaRect.H/2
	dragY := startY + 2*step

	tt.Press(startX, startY)
	tt.Move(startX, startY+10)
	tt.Move(startX, dragY)
	tt.Frame()

	if !app.favDrag.active || app.favDrag.path != dirA {
		t.Fatalf("expected active drag for alpha (%q), got active=%v path=%q", dirA, app.favDrag.active, app.favDrag.path)
	}
	if app.favDrag.targetIdx != 2 {
		t.Fatalf("expected targetIdx=2 during drag, got %d", app.favDrag.targetIdx)
	}
	if !tt.FramePending() {
		t.Fatal("expected slot-claiming sibling animation frames to be pending during drag")
	}

	// Advance time so beta and gamma finish sliding up to claim the vacated slots.
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	if shiftB := app.favDrag.anim[dirB]; shiftB == nil || shiftB.pos > -step+1 {
		t.Fatalf("expected beta to shift up by ~-%.1f, got %+v", step, shiftB)
	}
	if shiftC := app.favDrag.anim[dirC]; shiftC == nil || shiftC.pos > -step+1 {
		t.Fatalf("expected gamma to shift up by ~-%.1f, got %+v", step, shiftC)
	}
	if shiftD := app.favDrag.anim[dirD]; shiftD != nil && shiftD.pos != 0 {
		t.Fatalf("expected delta to stay unshifted, got %+v", shiftD)
	}

	// Release at target slot -> commits new order and schedules settle animation.
	tt.Release(startX, dragY)
	tt.Frame()

	assertFavoritePaths(t, app.favorites, dirB, dirC, dirA, dirD)
	snap := app.eng.FavoritesSnapshot()
	if len(snap.Items) != 4 || snap.Items[2].Path != dirA {
		t.Fatalf("expected persisted config favorites to reflect reorder, got %+v", snap.Items)
	}

	// Settle post-drop animations cleanly.
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("expected post-drop settle animation to complete within 450ms")
	}

	// Verify visual layout order matches committed order.
	rB, okB := tt.Find("beta")
	rC, okC := tt.Find("gamma")
	rA, okA := tt.Find("alpha")
	rD, okD := tt.Find("delta")
	if !okA || !okB || !okC || !okD {
		t.Fatal("missing favorite labels after reorder")
	}
	if !(rB.Y < rC.Y && rC.Y < rA.Y && rA.Y < rD.Y) {
		t.Fatalf("unexpected visual Y order after drop: beta=%.1f gamma=%.1f alpha=%.1f delta=%.1f", rB.Y, rC.Y, rA.Y, rD.Y)
	}

	// Now drag delta (idx 3) up to the top slot (idx 0).
	dStartX := rD.X + rD.W/2
	dStartY := rD.Y + rD.H/2
	dEndY := dStartY - 3*step
	tt.Press(dStartX, dStartY)
	tt.Move(dStartX, dStartY-10)
	tt.Move(dStartX, dEndY)
	tt.Frame()
	if app.favDrag.targetIdx != 0 {
		t.Fatalf("expected targetIdx=0 when dragging delta to top, got %d", app.favDrag.targetIdx)
	}
	tt.Release(dStartX, dEndY)
	tt.Frame()

	assertFavoritePaths(t, app.favorites, dirD, dirB, dirC, dirA)
}

func TestFavoriteDragReorderPreservesClickNavigation(t *testing.T) {
	app, dirs := newFavoritesReorderTestApp(t)
	dirA, dirB, dirC, dirD := dirs[0], dirs[1], dirs[2], dirs[3]

	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	tt.Frame()

	if err := tt.Click("gamma"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if app.curTab().Dir != dirC {
		t.Fatalf("expected click on gamma to navigate to %q, got %q", dirC, app.curTab().Dir)
	}
	assertFavoritePaths(t, app.favorites, dirA, dirB, dirC, dirD)
}

func TestFavoriteMoveToIndexAndMenuSwap(t *testing.T) {
	app, dirs := newFavoritesReorderTestApp(t)
	dirA, dirB, dirC, dirD := dirs[0], dirs[1], dirs[2], dirs[3]

	if app.moveFavoriteToIndex(dirA, -1) {
		t.Fatal("expected out-of-bounds negative target index to return false")
	}
	if app.moveFavoriteToIndex(dirA, 10) {
		t.Fatal("expected out-of-bounds large target index to return false")
	}
	if app.moveFavoriteToIndex(dirB, 1) {
		t.Fatal("expected same-index move to return false")
	}

	if !app.moveFavoriteToIndex(dirA, 3) {
		t.Fatal("expected moveFavoriteToIndex(dirA, 3) to succeed")
	}
	assertFavoritePaths(t, app.favorites, dirB, dirC, dirD, dirA)

	if !app.moveFavorite(dirD, -1) {
		t.Fatal("expected moveFavorite(dirD, -1) to succeed")
	}
	assertFavoritePaths(t, app.favorites, dirB, dirD, dirC, dirA)
}

func TestTopTabDragReorderWithSlotClaimAnimation(t *testing.T) {
	app, dirA, dirB, dirC := newDirSplitTestApp(t, i18n.LangEN)
	app.setSidebarOpen(false)
	app.setPreviewOpen(false)
	pane := app.activeDirPane()
	app.openInNewTab(provider.Entry{HostID: provider.LocalHostID, Path: dirB, Name: filepath.Base(dirB), IsDir: true})
	app.openInNewTab(provider.Entry{HostID: provider.LocalHostID, Path: dirC, Name: filepath.Base(dirC), IsDir: true})
	app.switchDirTab(pane.ID, 0)

	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()

	if len(pane.Tabs) != 3 {
		t.Fatalf("expected 3 tabs, got %d", len(pane.Tabs))
	}
	tabA, tabB, tabC := pane.Tabs[0], pane.Tabs[1], pane.Tabs[2]

	rA, okA := tt.Find("alpha")
	rB, okB := tt.Find("beta")
	rC, okC := tt.Find("gamma")
	if !okA || !okB || !okC || !(rA.X < rB.X && rB.X < rC.X) {
		t.Fatalf("could not locate tab labels in order: A=%v(%v) B=%v(%v) C=%v(%v)", okA, rA.X, okB, rB.X, okC, rC.X)
	}

	// Drag tabA (idx 0) right past tabC (idx 2).
	startX := rA.X + rA.W/2
	startY := rA.Y + rA.H/2
	endX := rC.X + rC.W*0.75

	tt.Press(startX, startY)
	tt.Move(startX+10, startY)
	tt.Move(endX, startY)
	tt.Frame()

	if !pane.tabDrag.active || pane.tabDrag.tabID != tabA.ID {
		t.Fatalf("expected active tabDrag for tabA (%d), got active=%v id=%d", tabA.ID, pane.tabDrag.active, pane.tabDrag.tabID)
	}
	if pane.tabDrag.targetIdx != 2 {
		t.Fatalf("expected tabDrag targetIdx=2, got %d", pane.tabDrag.targetIdx)
	}
	if !tt.FramePending() {
		t.Fatal("expected sibling tab slot-claiming animation frames to be pending during drag")
	}

	// Advance time so beta and gamma finish sliding left to claim the vacated space.
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	if shB := pane.tabDrag.anim[tabB.ID]; shB == nil || shB.pos >= -10 {
		t.Fatalf("expected tabB to shift left, got %+v", shB)
	}
	if shC := pane.tabDrag.anim[tabC.ID]; shC == nil || shC.pos >= -10 {
		t.Fatalf("expected tabC to shift left, got %+v", shC)
	}

	// Release -> commits [tabB, tabC, tabA] and settles from near the release point.
	tt.Release(endX, startY)
	tt.Frame()
	if st := pane.tabDrag.anim[tabA.ID]; st == nil || math.Abs(float64(st.pos)) > 40 {
		t.Fatalf("expected tabA to settle from near release position, got %+v", st)
	}
	// Advance 1 frame (16ms) and verify alpha renders near its release position (no double-offset jump).
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if rA1, ok := tt.Find("alpha"); !ok || rA1.W <= 0 || rA1.X > 440 {
		t.Fatalf("expected Frame T+1 alpha rect near release slot (<=440), got ok=%v rect=%+v (animA=%+v)", ok, rA1, pane.tabDrag.anim[tabA.ID])
	}

	if pane.Tabs[0].ID != tabB.ID || pane.Tabs[1].ID != tabC.ID || pane.Tabs[2].ID != tabA.ID {
		t.Fatalf("unexpected tab order after drop: [%d, %d, %d]", pane.Tabs[0].ID, pane.Tabs[1].ID, pane.Tabs[2].ID)
	}
	if dirA == "" {
		t.Fatal("unreachable")
	}

	tt.Advance(650 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if st := pane.tabDrag.anim[tabA.ID]; st != nil && (st.pos != 0 || st.vel != 0) {
		t.Fatalf("expected tabA settle spring to reach 0, got %+v", st)
	}
	if tt.FramePending() {
		t.Fatal("expected top tab post-drop settle animation to complete within 650ms")
	}

	// Verify final visual X positions have no overlap or residual gap.
	rB2, okB2 := tt.Find("beta")
	rC2, okC2 := tt.Find("gamma")
	rA2, okA2 := tt.Find("alpha")
	if !okB2 || !okC2 || !okA2 {
		t.Fatalf("missing tab labels after settle: B=%v C=%v A=%v", okB2, okC2, okA2)
	}
	if !(rB2.X+rB2.W < rC2.X && rC2.X+rC2.W < rA2.X) {
		t.Logf("tabDrag active=%v tabID=%d animB=%+v animC=%+v animA=%+v",
			pane.tabDrag.active, pane.tabDrag.tabID,
			pane.tabDrag.anim[tabB.ID], pane.tabDrag.anim[tabC.ID], pane.tabDrag.anim[tabA.ID])
		t.Logf("layoutRects B=%+v C=%+v A=%+v",
			pane.tabDrag.layoutRects[tabB.ID], pane.tabDrag.layoutRects[tabC.ID], pane.tabDrag.layoutRects[tabA.ID])
		t.Logf("rB2=%+v rC2=%+v rA2=%+v", rB2, rC2, rA2)
		t.Fatalf("expected non-overlapping settled tab order [beta, gamma, alpha], got B=[%.1f..%.1f] C=[%.1f..%.1f] A=[%.1f..%.1f]",
			rB2.X, rB2.X+rB2.W, rC2.X, rC2.X+rC2.W, rA2.X, rA2.X+rA2.W)
	}

	// Now drag tabA (idx 2, right) back left to idx 0, releasing slightly right of idx 0.
	cStartX := rA2.X + rA2.W/2
	cStartY := rA2.Y + rA2.H/2
	cEndX := rB2.X + rB2.W*0.25
	tt.Press(cStartX, cStartY)
	tt.Move(cStartX-10, cStartY)
	tt.Move(cEndX, cStartY)
	tt.Frame()
	if pane.tabDrag.targetIdx != 0 {
		t.Fatalf("expected targetIdx=0 dragging tabA left, got %d", pane.tabDrag.targetIdx)
	}
	tt.Release(cEndX, cStartY)
	tt.Frame()
	if st := pane.tabDrag.anim[tabA.ID]; st == nil || math.Abs(float64(st.pos)) > 40 {
		t.Fatalf("expected tabA to settle from near left-drop release position, got %+v", st)
	}
}

func TestDropFolderOntoTopTabBarOpensNewTab(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.setSidebarOpen(false)
	app.setPreviewOpen(false)

	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()

	pane := app.activeDirPane()
	if len(pane.Tabs) != 1 {
		t.Fatalf("expected 1 initial tab, got %d", len(pane.Tabs))
	}

	folderRect, ok := tt.Find("nested_dir")
	if !ok {
		t.Fatal("could not locate folder nested_dir in file list")
	}
	fx, fy := folderRect.X+folderRect.W/2, folderRect.Y+folderRect.H/2
	// Drop onto the empty topBar area to the right of the tabs.
	dropX, dropY := float32(700), float32(22)

	tt.Press(fx, fy)
	tt.Move(fx+20, fy)
	tt.Move(dropX, dropY)
	tt.Frame()
	tt.Release(dropX, dropY)
	tt.Frame()

	wantDir := filepath.Join(dirA, "nested_dir")
	if len(pane.Tabs) != 2 {
		t.Fatalf("expected 2 tabs after dropping folder onto top tab bar, got %d", len(pane.Tabs))
	}
	if pane.activeTab().Dir != wantDir {
		t.Fatalf("expected new active tab dir %q, got %q", wantDir, pane.activeTab().Dir)
	}
}

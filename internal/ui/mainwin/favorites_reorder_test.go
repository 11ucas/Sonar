package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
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

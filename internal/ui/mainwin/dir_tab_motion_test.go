package mainwin

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func motionTestGhosts(pane *DirPane) []*dirTabExitGhost {
	var ghosts []*dirTabExitGhost
	for _, slot := range pane.tabMotion.slots {
		if slot.ghost != nil {
			ghosts = append(ghosts, slot.ghost)
		}
	}
	return ghosts
}

func TestDirTabCapsuleOpenCloseMotion(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()
	pane := app.activeDirPane()
	first := pane.activeTab()
	initialStartW := pane.tabMotion.snaps[first.ID].width
	if initialStartW <= 0 {
		t.Fatalf("expected primed first tab width, got %.2f", initialStartW)
	}
	if tt.FramePending() {
		t.Fatal("initial restored tab must not animate")
	}
	newTabBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("new tab button missing")
	}
	initialPlusX := newTabBtn.Bounds.X

	// 1. Add: width unfolds from zero, content fades in, active glass hands off.
	added := app.openNewTabInPane(pane.ID)
	if added == nil {
		t.Fatal("failed to add tab")
	}
	longDir := filepath.Join(t.TempDir(), "Documents and Downloads")
	if err := os.MkdirAll(longDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.navigateTo(added, provider.LocalHostID, longDir, "")
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("new tab did not schedule animation frames")
	}
	if plus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || math.Abs(float64(plus.Bounds.X-initialPlusX)) > 0.01 {
		t.Fatalf("new tab should open from zero occupied width without moving plus on frame one: plus x %v -> %v", initialPlusX, plus.Bounds.X)
	}
	openSnap := pane.tabMotion.snaps[added.ID]
	if openSnap.width != 0 {
		t.Fatalf("new tab first frame width = %.2f, want 0", openSnap.width)
	}
	if openSnap.targetW < dirTabMinWidth || openSnap.targetW > dirTabMaxWidth {
		t.Fatalf("new tab target width %.2f outside [%.0f,%.0f]", openSnap.targetW, dirTabMinWidth, dirTabMaxWidth)
	}
	if openSnap.contentP != 0 {
		t.Fatalf("new tab content should start hidden, got alpha %.2f", openSnap.contentP)
	}
	if openSnap.activeP != 1 {
		t.Fatalf("fresh active tab should own its active capsule immediately, got %.2f", openSnap.activeP)
	}
	if firstSnap := pane.tabMotion.snaps[first.ID]; firstSnap.active {
		t.Fatalf("previous active tab should no longer be logically active")
	}

	tt.Advance(70 * time.Millisecond)
	tt.Frame()
	if firstSnap := pane.tabMotion.snaps[first.ID]; firstSnap.activeP <= 0 || firstSnap.activeP >= 1 {
		t.Fatalf("previous active capsule should fade out, got progress=%.2f", firstSnap.activeP)
	}
	midOpen := pane.tabMotion.snaps[added.ID]
	if midOpen.width <= 0 || midOpen.width >= openSnap.targetW+2 {
		t.Fatalf("mid-open width = %.2f, want between 0 and target %.2f", midOpen.width, openSnap.targetW)
	}
	if midOpen.contentP <= 0 || midOpen.contentP >= 1 {
		t.Fatalf("mid-open content alpha = %.2f, want partial fade-in", midOpen.contentP)
	}
	midPlus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok || midPlus.Bounds.X <= initialPlusX+1 {
		t.Fatalf("plus did not follow expanding tab: initial %.2f, mid %.2f", initialPlusX, midPlus.Bounds.X)
	}

	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	settled := pane.tabMotion.snaps[added.ID]
	if diff := settled.width - settled.targetW; diff < -0.05 || diff > 0.05 {
		t.Fatalf("settled open width = %.3f, want target %.3f", settled.width, settled.targetW)
	}
	if settled.contentP != 1 || settled.activeP != 1 {
		t.Fatalf("settled open content=%.2f active=%.2f, want 1", settled.contentP, settled.activeP)
	}
	if tt.FramePending() {
		t.Fatal("open animation did not settle")
	}
	settledPlus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok || settledPlus.Bounds.X <= midPlus.Bounds.X {
		t.Fatalf("plus settled x %.2f, want beyond mid %.2f", settledPlus.Bounds.X, midPlus.Bounds.X)
	}
	settledPlusX := settledPlus.Bounds.X

	// 2. Close active: inert ghost folds in place, neighbor hands off active capsule.
	app.closeDirTab(pane.ID, added.ID)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("closing a tab did not schedule animation frames")
	}
	ghosts := motionTestGhosts(pane)
	if len(ghosts) != 1 {
		t.Fatalf("expected one closing ghost, got %d", len(ghosts))
	}
	ghost := ghosts[0]
	if ghost.id != added.ID {
		t.Fatalf("ghost id = %d, want closed tab %d", ghost.id, added.ID)
	}
	if ghost.startWidth != settled.width {
		t.Fatalf("ghost start width = %.2f, want last live width %.2f", ghost.startWidth, settled.width)
	}
	neighbor := pane.tabMotion.snaps[first.ID]
	if !neighbor.active {
		t.Fatal("surviving neighbor did not become active logically")
	}
	if neighbor.activeP >= 1 {
		t.Fatalf("neighbor active capsule should wait for handoff, got %.2f", neighbor.activeP)
	}
	if plus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || math.Abs(float64(plus.Bounds.X-settledPlusX)) > 0.01 {
		t.Fatalf("closing tab jumped plus on frame one: settled %.2f -> now %.2f", settledPlusX, plus.Bounds.X)
	}

	tt.Advance(70 * time.Millisecond)
	tt.Frame()
	ghosts = motionTestGhosts(pane)
	if len(ghosts) != 1 {
		t.Fatalf("ghost left too early, got %d", len(ghosts))
	}
	ghost = ghosts[0]
	if ghost.done {
		t.Fatal("ghost finished before its close spring elapsed")
	}
	if ghost.lastP <= 0 || ghost.lastP >= 1 {
		t.Fatalf("ghost should be mid-collapse at 70ms, got p=%.3f", ghost.lastP)
	}
	if plus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || plus.Bounds.X >= settledPlusX || plus.Bounds.X <= initialPlusX {
		t.Fatalf("plus x %.2f did not move back between settled %.2f and initial %.2f", plus.Bounds.X, settledPlusX, initialPlusX)
	}

	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if ghosts = motionTestGhosts(pane); len(ghosts) != 0 {
		t.Fatalf("closing ghosts were not pruned after settle, got %d", len(ghosts))
	}
	if tt.FramePending() {
		t.Fatal("close animation did not settle")
	}
	finalNeighbor := pane.tabMotion.snaps[first.ID]
	if !finalNeighbor.active || finalNeighbor.activeP != 1 {
		t.Fatalf("neighbor active capsule did not settle, active=%v p=%.2f", finalNeighbor.active, finalNeighbor.activeP)
	}
	if finalNeighbor.targetW >= settled.targetW {
		t.Fatalf("last remaining tab without close button should be narrower: %.2f vs %.2f", finalNeighbor.targetW, settled.targetW)
	}
	if finalPlus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || math.Abs(float64(finalPlus.Bounds.X-initialPlusX)) > 0.1 {
		t.Fatalf("plus did not return to initial x: initial %.2f, final %.2f", initialPlusX, finalPlus.Bounds.X)
	}
}

func TestDirTabCloseInterruptsOpenFromCurrentWidth(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()
	pane := app.activeDirPane()
	added := app.openNewTabInPane(pane.ID)
	tt.Frame()
	tt.Advance(90 * time.Millisecond)
	tt.Frame()
	mid := pane.tabMotion.snaps[added.ID]
	if mid.width <= 1 || mid.width >= mid.targetW {
		t.Fatalf("expected partially open tab, got %.2f / %.2f", mid.width, mid.targetW)
	}
	app.closeDirTab(pane.ID, added.ID)
	tt.Frame()
	ghosts := motionTestGhosts(pane)
	if len(ghosts) != 1 {
		t.Fatalf("expected one ghost after interrupting open, got %d", len(ghosts))
	}
	if ghosts[0].startWidth != mid.width {
		t.Fatalf("ghost jumped to %.2f instead of continuing from %.2f", ghosts[0].startWidth, mid.width)
	}
	tt.Advance(70 * time.Millisecond)
	tt.Frame()
	ghosts = motionTestGhosts(pane)
	if len(ghosts) != 1 || ghosts[0].lastP <= 0 || ghosts[0].lastP >= 1 {
		t.Fatalf("interrupted ghost should fold partially at 70ms, got %+v", ghosts)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if ghosts = motionTestGhosts(pane); len(ghosts) != 0 {
		t.Fatalf("ghost not cleaned up, got %d", len(ghosts))
	}
	if tt.FramePending() {
		t.Fatal("interrupted open/close did not settle")
	}
}

func TestDirTabMotionReduceMotionSkipsWidth(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1100, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	pane := app.activeDirPane()
	added := app.openNewTabInPane(pane.ID)
	tt.Frame()
	snap := pane.tabMotion.snaps[added.ID]
	if snap.width != snap.targetW {
		t.Fatalf("reduce motion open width = %.2f, want immediate %.2f", snap.width, snap.targetW)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	app.closeDirTab(pane.ID, added.ID)
	tt.Frame()
	tt.Frame()
	if ghosts := motionTestGhosts(pane); len(ghosts) != 0 {
		t.Fatalf("reduce motion should skip closing ghosts, got %d", len(ghosts))
	}
}

func TestDirTabBatchCloseStaggersAndClears(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()
	pane := app.activeDirPane()
	initialPlus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("new tab button missing")
	}
	for i := 0; i < 3; i++ {
		app.openNewTabInPane(pane.ID)
	}
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("initial batch of added tabs did not settle")
	}

	app.closeOtherDirTabs(pane.ID, pane.Tabs[0].ID)
	tt.Frame()
	ghosts := motionTestGhosts(pane)
	if len(ghosts) != 3 {
		t.Fatalf("expected 3 closing ghosts for batch close, got %d", len(ghosts))
	}
	for i, want := range []time.Duration{0, 12 * time.Millisecond, 24 * time.Millisecond} {
		if ghosts[i].delay != want {
			t.Fatalf("ghost %d delay = %v, want %v", i, ghosts[i].delay, want)
		}
		if ghosts[i].lastP != 1 {
			t.Fatalf("ghost %d should start at full width, got p=%.3f", i, ghosts[i].lastP)
		}
	}
	if plus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || plus.Bounds.X <= initialPlus.Bounds.X+1 {
		t.Fatalf("plus should still occupy expanded tabs on batch close frame one: initial %.2f, now %.2f", initialPlus.Bounds.X, plus.Bounds.X)
	}

	tt.Advance(45 * time.Millisecond)
	tt.Frame()
	ghosts = motionTestGhosts(pane)
	if len(ghosts) != 3 {
		t.Fatalf("ghosts should still be present mid-batch, got %d", len(ghosts))
	}
	if !(ghosts[0].lastP < ghosts[1].lastP && ghosts[1].lastP < ghosts[2].lastP) {
		t.Fatalf("batch close should stagger progress, got p=[%.3f %.3f %.3f]", ghosts[0].lastP, ghosts[1].lastP, ghosts[2].lastP)
	}

	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if ghosts = motionTestGhosts(pane); len(ghosts) != 0 {
		t.Fatalf("batch ghosts not cleared after settle: %d", len(ghosts))
	}
	if len(pane.Tabs) != 1 {
		t.Fatalf("batch close should keep exactly one tab, got %d", len(pane.Tabs))
	}
	snap := pane.tabMotion.snaps[pane.Tabs[0].ID]
	if !snap.active || snap.activeP != 1 {
		t.Fatalf("kept tab should settle as active, active=%v p=%.2f", snap.active, snap.activeP)
	}
	if plus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || math.Abs(float64(plus.Bounds.X-initialPlus.Bounds.X)) > 0.1 {
		t.Fatalf("plus should return to initial x after batch close: initial %.2f, now %.2f", initialPlus.Bounds.X, plus.Bounds.X)
	}
}

func TestDirTabCloseFirstKeepsNeighborsContinuous(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()
	pane := app.activeDirPane()
	first := pane.Tabs[0]
	second := app.openNewTabInPane(pane.ID)
	app.navigateTo(second, provider.LocalHostID, dirB, "")
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	initialPlus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("new tab button missing")
	}
	firstSnap := pane.tabMotion.snaps[first.ID]
	if tt.FramePending() {
		t.Fatal("two-tab setup did not settle")
	}

	app.closeDirTab(pane.ID, first.ID)
	tt.Frame()
	ghosts := motionTestGhosts(pane)
	if len(ghosts) != 1 || ghosts[0].id != first.ID {
		t.Fatalf("expected first tab ghost at strip start, got %+v", ghosts)
	}
	if plus, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); !ok || math.Abs(float64(plus.Bounds.X-initialPlus.Bounds.X)) > 0.01 {
		t.Fatalf("closing first tab jumped plus on frame one: initial %.2f, now %.2f", initialPlus.Bounds.X, plus.Bounds.X)
	}
	tt.Advance(90 * time.Millisecond)
	tt.Frame()
	if ghosts = motionTestGhosts(pane); len(ghosts) != 1 || ghosts[0].lastP >= 0.95 {
		t.Fatalf("first-tab ghost should still be folding after 90ms, got %+v", ghosts)
	}
	if plus, _ := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab")); plus.Bounds.X >= initialPlus.Bounds.X {
		t.Fatalf("plus did not move left while first tab folded: %.2f -> %.2f", initialPlus.Bounds.X, plus.Bounds.X)
	}
	tt.Advance(800 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if ghosts = motionTestGhosts(pane); len(ghosts) != 0 {
		t.Fatalf("first-tab ghost not cleared: %d", len(ghosts))
	}
	finalPlus, _ := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	wantPlus := initialPlus.Bounds.X - firstSnap.width - dirPaneFeatureGap
	if diff := finalPlus.Bounds.X - wantPlus; diff < -0.6 || diff > 0.6 {
		t.Fatalf("plus after closing first tab = %.2f, want %.2f (initial %.2f, first width %.2f)", finalPlus.Bounds.X, wantPlus, initialPlus.Bounds.X, firstSnap.width)
	}
	if _, ok := tt.AccessByRole(ui.RoleGroup, "beta"); !ok {
		t.Fatal("remaining tab missing")
	}
}

func TestDirTabOpenOverflowScrollsNewTabFullyIntoView(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	pane := app.activeDirPane()
	tmp := filepath.Dir(dirA)
	for i := 1; i <= 12; i++ {
		d := filepath.Join(tmp, fmt.Sprintf("overflow_folder_%02d", i))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		nt := app.newWorkspaceTab(provider.LocalHostID, d)
		pane.Tabs = append(pane.Tabs, nt)
		app.loadTab(nt)
	}
	pane.ActiveIdx = 0
	pane.tabScroll.X = 0
	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	tt.Frame()
	if pane.tabScroll.MaxX <= 0 {
		t.Fatalf("expected overflowing strip, got MaxX=%.2f", pane.tabScroll.MaxX)
	}

	added := app.openNewTabInPane(pane.ID)
	freshDir := filepath.Join(tmp, "fresh-folder-long-name")
	if err := os.MkdirAll(freshDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.navigateTo(added, provider.LocalHostID, freshDir, "")
	tt.Frame()
	if pane.tabScroll.X != 0 {
		t.Fatalf("new tab should not scroll before its motion frame, got X=%.2f", pane.tabScroll.X)
	}
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if pane.tabScroll.X <= 0 {
		t.Fatalf("opening a tab past the right edge did not scroll the strip, X=%.2f MaxX=%.2f", pane.tabScroll.X, pane.tabScroll.MaxX)
	}
	snap := pane.tabMotion.snaps[added.ID]
	info, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(added))
	if !ok {
		t.Fatal("new overflow tab missing from accessibility tree")
	}
	if diff := info.Bounds.W - snap.targetW; diff < -0.75 || diff > 0.75 {
		t.Fatalf("new overflow tab visible width = %.2f, want full target %.2f (bounds=%+v scrollX=%.2f MaxX=%.2f)",
			info.Bounds.W, snap.targetW, info.Bounds, pane.tabScroll.X, pane.tabScroll.MaxX)
	}
	if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > 1000 {
		t.Fatalf("new overflow tab should be fully inside window, bounds=%+v", info.Bounds)
	}
}

package mainwin

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/egoist/mygo/ui"
)

func cloneImage(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func imagesEqual(a, b *image.RGBA) bool {
	if a == nil || b == nil || a.Bounds() != b.Bounds() {
		return false
	}
	return bytes.Equal(a.Pix, b.Pix)
}

func newMotionTestApp(t *testing.T) (*App, *ui.Tester, string) {
	t.Helper()
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "alpha.txt"), []byte("hello sonar"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "beta.go"), []byte("package main\n"), 0o644)

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	cfg.Language = "en"
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(tmp, "test.db"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, tmp)
	t.Cleanup(func() { app.Close() })
	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	return app, tt, tmp
}

func TestModalEnterAndExitAnimations(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)

	closedImg := cloneImage(tt.Image())

	// 1. Standard modal (Settings): enter animates and settles cleanly.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected Settings modal enter transition to schedule animation frames")
	}
	tt.Advance(70 * time.Millisecond)
	midOpenImg := cloneImage(tt.Image())
	if imagesEqual(closedImg, midOpenImg) {
		t.Fatalf("expected Settings modal mid-enter frame to differ from closed window")
	}
	tt.Advance(250 * time.Millisecond)
	settledOpenImg := cloneImage(tt.Image())
	if imagesEqual(midOpenImg, settledOpenImg) {
		t.Fatalf("expected Settings modal settled frame to differ from mid-enter frame")
	}
	if tt.FramePending() {
		t.Fatalf("expected Settings modal enter animation to settle after 320ms")
	}

	// Closing Settings modal via CloseSettingsModal runs exit ghost transition and settles back.
	app.CloseSettingsModal()
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected Settings modal exit transition to schedule animation frames")
	}
	tt.Advance(50 * time.Millisecond)
	midCloseImg := cloneImage(tt.Image())
	if imagesEqual(closedImg, midCloseImg) {
		t.Fatalf("expected Settings modal exit ghost to still be visible mid-exit")
	}
	tt.Advance(200 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected Settings modal exit animation to settle")
	}
	if !imagesEqual(closedImg, tt.Image()) {
		t.Fatalf("expected window to return cleanly to closed appearance after modal exit")
	}

	// 2. Quick-Jump modal (Cmd+K): faster command-palette enter & exit.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("expected Cmd+K to open Quick-Jump modal")
	}
	if !tt.FramePending() {
		t.Fatalf("expected Quick-Jump enter animation to run")
	}
	tt.Advance(55 * time.Millisecond)
	quickMid := cloneImage(tt.Image())
	tt.Advance(200 * time.Millisecond)
	if imagesEqual(quickMid, tt.Image()) {
		t.Fatalf("expected Quick-Jump settled frame to differ from mid-enter frame")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.quickOpen {
		t.Fatalf("expected Escape to close Quick-Jump modal")
	}
	if !tt.FramePending() {
		t.Fatalf("expected Quick-Jump exit animation to run")
	}
	tt.Advance(200 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected Quick-Jump exit animation to settle")
	}
}

func TestSwitchAndSegmentedControlAnimations(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)

	// Open Settings -> General and settle modal animation first.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// Locate and click the Git Repository Tree View Switch by accessibility role.
	info, ok := tt.AccessByRole(ui.RoleSwitch, app.t("settings.git_auto_tree"))
	if !ok {
		t.Fatalf("expected RoleSwitch for Git Repository Tree View")
	}
	beforeSwitch := app.GitAutoTree()
	beforeImg := cloneImage(tt.Image())

	cx := info.Bounds.X + info.Bounds.W/2
	cy := info.Bounds.Y + info.Bounds.H/2
	tt.ClickAt(cx, cy)
	tt.Frame()
	if app.GitAutoTree() == beforeSwitch {
		t.Fatalf("expected clicking Git Repository Tree View switch to toggle state")
	}
	if !tt.FramePending() {
		t.Fatalf("expected Switch toggle to animate knob and track")
	}
	tt.Advance(70 * time.Millisecond)
	midSwitchImg := cloneImage(tt.Image())
	tt.Advance(1000 * time.Millisecond)
	afterSwitchImg := cloneImage(tt.Image())
	if imagesEqual(beforeImg, afterSwitchImg) {
		t.Fatalf("expected Switch visual state to change after toggling")
	}
	if imagesEqual(midSwitchImg, afterSwitchImg) {
		t.Fatalf("expected Switch mid-transition frame to differ from settled frame")
	}
	if tt.FramePending() {
		t.Fatalf("expected Switch animation to settle")
	}

	// Switch to Appearance tab and verify segmented control sliding indicator.
	if err := tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance tab: %v", err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Light"); err != nil {
		t.Fatalf("click Light theme segment: %v", err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected segmented control click to animate sliding indicator")
	}
	tt.Advance(1000 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected segmented control indicator animation to settle")
	}
}

func TestSelectDropdownDevicePopoverAndContextMenuAnimations(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)

	// 1. Settings Language Select dropdown enter & exit.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	if err := tt.Click("English"); err != nil {
		t.Fatalf("click language select trigger: %v", err)
	}
	tt.Frame()
	if !app.settingsLangOpen {
		t.Fatalf("expected language select popup to open")
	}
	if !tt.FramePending() {
		t.Fatalf("expected language select popup enter + chevron rotation to animate")
	}
	tt.Advance(60 * time.Millisecond)
	selMid := cloneImage(tt.Image())
	tt.Advance(220 * time.Millisecond)
	if imagesEqual(selMid, tt.Image()) {
		t.Fatalf("expected language select settled frame to differ from mid-open frame")
	}
	// Close language select via Escape.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsLangOpen {
		t.Fatalf("expected Escape to close language select")
	}
	if !tt.FramePending() {
		t.Fatalf("expected language select exit + chevron reset to animate")
	}
	tt.Advance(250 * time.Millisecond)
	app.CloseSettingsModal()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	// 2. Top-left Device Selector Popover dropdown enter & exit.
	closedDeviceImg := cloneImage(tt.Image())
	app.deviceMenuOpen = true
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected device dropdown enter + chevron rotation to animate")
	}
	tt.Advance(60 * time.Millisecond)
	devMid := cloneImage(tt.Image())
	tt.Advance(220 * time.Millisecond)
	if imagesEqual(devMid, tt.Image()) || imagesEqual(closedDeviceImg, tt.Image()) {
		t.Fatalf("expected device dropdown to animate from mid-frame to settled open state")
	}
	app.deviceMenuOpen = false
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected device dropdown exit animation to run")
	}
	tt.Advance(250 * time.Millisecond)
	if !imagesEqual(closedDeviceImg, tt.Image()) {
		t.Fatalf("expected device dropdown exit to restore closed frame cleanly")
	}

	// 3. Right-click PopoverMenu context menu enter & exit.
	if err := tt.RightClick("alpha.txt"); err != nil {
		t.Fatalf("right-click alpha.txt: %v", err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected context menu PopoverMenu enter animation to run")
	}
	tt.Advance(220 * time.Millisecond)
	tt.CloseMenu()
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected context menu PopoverMenu exit animation to run")
	}
	tt.Advance(200 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected context menu exit animation to settle")
	}
}

func TestMotionRespectsSystemReduceMotion(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("General") {
		t.Fatalf("expected Settings modal to render normally under ReduceMotion")
	}
	app.CloseSettingsModal()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected all animations to settle under ReduceMotion")
	}
}

func TestSidebarAndEntryHoverStyles(t *testing.T) {
	app, tt, tmp := newMotionTestApp(t)
	subDir := filepath.Join(tmp, "docs")
	_ = os.MkdirAll(subDir, 0o755)
	_ = os.WriteFile(filepath.Join(subDir, "guide.md"), []byte("# Guide\n"), 0o644)
	app.loadTab(app.curTab())
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// Park pointer in neutral corner first.
	tt.Move(0, 0)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	restImg := cloneImage(tt.Image())

	// 1. Sidebar item hover (100ms smooth color transition).
	favRect, ok := tt.Find("Home")
	if !ok {
		t.Fatalf("expected sidebar 'Home' item to be rendered")
	}
	tt.Move(favRect.X+favRect.W/2, favRect.Y+favRect.H/2)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected sidebar item hover to run 100ms color transition")
	}
	tt.Advance(180 * time.Millisecond)
	favHoverImg := cloneImage(tt.Image())
	if imagesEqual(restImg, favHoverImg) {
		t.Fatalf("expected sidebar item hover to visually highlight row")
	}
	tt.Move(0, 0)
	tt.Frame()
	tt.Advance(180 * time.Millisecond)
	if !imagesEqual(restImg, tt.Image()) {
		t.Fatalf("expected sidebar item hover to restore resting appearance on leave")
	}

	// 2. List view unselected file row hover (0ms instant, no trailing animation).
	betaRect, ok := tt.Find("beta.go")
	if !ok {
		t.Fatalf("expected 'beta.go' in list view")
	}
	tt.Move(betaRect.X+betaRect.W/2, betaRect.Y+betaRect.H/2)
	tt.Frame()
	if tt.FramePending() {
		t.Fatalf("expected list row hover to be instant (0ms) with no trailing animation")
	}
	listHoverImg := cloneImage(tt.Image())
	if imagesEqual(restImg, listHoverImg) {
		t.Fatalf("expected list row hover to visually change unselected row")
	}
	tt.Move(0, 0)
	tt.Frame()
	if !imagesEqual(restImg, tt.Image()) {
		t.Fatalf("expected list row hover to clear immediately on pointer leave")
	}

	// 3. Tree view unselected row hover (0ms instant).
	app.SetViewMode(ViewTree)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	treeRestImg := cloneImage(tt.Image())
	betaTreeRect, ok := tt.Find("beta.go")
	if !ok {
		t.Fatalf("expected 'beta.go' in tree view")
	}
	tt.Move(betaTreeRect.X+betaTreeRect.W/2, betaTreeRect.Y+betaTreeRect.H/2)
	tt.Frame()
	if tt.FramePending() {
		t.Fatalf("expected tree row hover to be instant (0ms)")
	}
	if imagesEqual(treeRestImg, tt.Image()) {
		t.Fatalf("expected tree row hover to visually change unselected row")
	}
	tt.Move(0, 0)
	tt.Frame()

	// 4. Grid view unselected card hover (100ms smooth transition).
	app.SetViewMode(ViewGrid)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	gridRestImg := cloneImage(tt.Image())
	betaGridRect, ok := tt.Find("beta.go")
	if !ok {
		t.Fatalf("expected 'beta.go' card in grid view")
	}
	tt.Move(betaGridRect.X+betaGridRect.W/2, betaGridRect.Y+betaGridRect.H/2)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected grid card hover to animate over 100ms")
	}
	tt.Advance(180 * time.Millisecond)
	if imagesEqual(gridRestImg, tt.Image()) {
		t.Fatalf("expected grid card hover to visually highlight unselected card")
	}
	tt.Move(0, 0)
	tt.Frame()
	tt.Advance(180 * time.Millisecond)
	if !imagesEqual(gridRestImg, tt.Image()) {
		t.Fatalf("expected grid card hover to restore resting appearance cleanly")
	}

	// 5. Quick-Jump unselected hit hover (0ms instant, does not hijack keyboard selection).
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if len(app.quickHits) >= 2 {
		qjRestImg := cloneImage(tt.Image())
		secondHit := app.quickHits[1]
		if r, found := tt.Find(secondHit.DisplayPath); found {
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			tt.Frame()
			if app.quickSelected != 0 {
				t.Fatalf("expected Quick-Jump mouse hover not to hijack keyboard selection, got %d", app.quickSelected)
			}
			if imagesEqual(qjRestImg, tt.Image()) {
				t.Fatalf("expected Quick-Jump unselected row hover to show highlight")
			}
		}
	}
}

func TestSidebarAndPreviewExpandCollapseAnimations(t *testing.T) {
	for _, platform := range []string{"darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			app, tt, _ := newMotionTestApp(t)
			app.SetChromePlatform(platform)
			app.setPreviewOpen(true)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)

			openImg := cloneImage(tt.Image())

			// 1. Sidebar collapse via Cmd+B.
			app.deviceMenuOpen = true
			app.setSidebarOpen(false)
			if app.deviceMenuOpen {
				t.Fatalf("expected setSidebarOpen(false) to close open device popover")
			}
			app.showSidebar = true
			tt.Frame()

			tt.Key(ui.Cmd, ui.KeyB)
			tt.Frame()
			if app.showSidebar {
				t.Fatalf("expected Cmd+B to set showSidebar=false")
			}
			if !tt.FramePending() {
				t.Fatalf("expected sidebar collapse to schedule transition frames")
			}

			tt.Advance(70 * time.Millisecond)
			midCollapseProgress := app.sidebarOpenProgress
			if midCollapseProgress <= 0 || midCollapseProgress >= 1 {
				t.Fatalf("expected mid-collapse sidebar progress in (0,1), got %v", midCollapseProgress)
			}
			midCollapseImg := cloneImage(tt.Image())
			if imagesEqual(openImg, midCollapseImg) {
				t.Fatalf("expected mid-collapse sidebar frame to differ from open state")
			}

			tt.Advance(250 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("expected sidebar collapse animation to settle (progress=%v span=%v)", app.sidebarOpenProgress, app.sidebarRenderedSpan)
			}
			if app.sidebarOpenProgress != 0 || app.sidebarRenderedSpan != 0 {
				t.Fatalf("expected settled collapsed sidebar progress=0 span=0, got progress=%v span=%v", app.sidebarOpenProgress, app.sidebarRenderedSpan)
			}
			if tt.HasText("Home") {
				t.Fatalf("expected collapsed sidebar content ('Home') to be unmounted after settle")
			}
			closedSidebarImg := cloneImage(tt.Image())
			if imagesEqual(midCollapseImg, closedSidebarImg) {
				t.Fatalf("expected settled collapsed sidebar frame to differ from mid-collapse frame")
			}

			// 2. Sidebar expand via Cmd+B.
			tt.Key(ui.Cmd, ui.KeyB)
			tt.Frame()
			if !app.showSidebar {
				t.Fatalf("expected Cmd+B to set showSidebar=true")
			}
			if !tt.FramePending() {
				t.Fatalf("expected sidebar expand to schedule transition frames")
			}

			tt.Advance(90 * time.Millisecond)
			midExpandProgress := app.sidebarOpenProgress
			if midExpandProgress <= 0 || midExpandProgress >= 1 {
				t.Fatalf("expected mid-expand sidebar progress in (0,1), got %v", midExpandProgress)
			}
			midExpandImg := cloneImage(tt.Image())
			if imagesEqual(closedSidebarImg, midExpandImg) || imagesEqual(openImg, midExpandImg) {
				t.Fatalf("expected mid-expand sidebar frame to differ from both closed and open frames")
			}

			tt.Advance(280 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("expected sidebar expand animation to settle")
			}
			if app.sidebarOpenProgress != 1 {
				t.Fatalf("expected settled expanded sidebar progress=1, got %v", app.sidebarOpenProgress)
			}
			if !imagesEqual(openImg, tt.Image()) {
				t.Fatalf("expected window to return cleanly to open appearance after sidebar expand")
			}

			// 3. Sidebar mid-flight reversal (rapid Cmd+B while collapsing).
			tt.Key(ui.Cmd, ui.KeyB)
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
			revStart := app.sidebarOpenProgress
			if revStart <= 0 || revStart >= 1 {
				t.Fatalf("expected mid-flight sidebar progress in (0,1), got %v", revStart)
			}
			tt.Key(ui.Cmd, ui.KeyB)
			tt.Frame()
			if !tt.FramePending() {
				t.Fatalf("expected reversing sidebar mid-collapse to continue animating")
			}
			tt.Advance(60 * time.Millisecond)
			if app.sidebarOpenProgress <= revStart {
				t.Fatalf("expected reversed sidebar progress to increase past %v, got %v", revStart, app.sidebarOpenProgress)
			}
			tt.Advance(280 * time.Millisecond)
			if tt.FramePending() || !imagesEqual(openImg, tt.Image()) {
				t.Fatalf("expected reversed sidebar animation to settle cleanly back to open state (pending=%v progress=%v span=%v imgEq=%v)",
					tt.FramePending(), app.sidebarOpenProgress, app.sidebarRenderedSpan, imagesEqual(openImg, tt.Image()))
			}

			// 4. Preview collapse via Space and expand via Cmd+P.
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			if app.showPreview {
				t.Fatalf("expected Space to set showPreview=false")
			}
			if !tt.FramePending() {
				t.Fatalf("expected preview collapse to schedule transition frames")
			}
			tt.Advance(70 * time.Millisecond)
			midPrevCloseImg := cloneImage(tt.Image())
			if imagesEqual(openImg, midPrevCloseImg) {
				t.Fatalf("expected mid-collapse preview frame to differ from open state")
			}
			tt.Advance(250 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("expected preview collapse animation to settle")
			}
			closedPrevImg := cloneImage(tt.Image())
			if imagesEqual(midPrevCloseImg, closedPrevImg) {
				t.Fatalf("expected settled collapsed preview frame to differ from mid-collapse frame")
			}

			// Expand preview via Cmd+P.
			tt.Key(ui.Cmd, ui.KeyP)
			tt.Frame()
			if !app.showPreview {
				t.Fatalf("expected Cmd+P to set showPreview=true")
			}
			if !tt.FramePending() {
				t.Fatalf("expected preview expand to schedule transition frames")
			}
			tt.Advance(90 * time.Millisecond)
			midPrevOpenImg := cloneImage(tt.Image())
			if imagesEqual(closedPrevImg, midPrevOpenImg) || imagesEqual(openImg, midPrevOpenImg) {
				t.Fatalf("expected mid-expand preview frame to differ from both closed and open frames")
			}
			tt.Advance(280 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("expected preview expand animation to settle")
			}
			if !imagesEqual(openImg, tt.Image()) {
				t.Fatalf("expected window to return cleanly to open appearance after preview expand")
			}

			// 5. Preview mid-flight reversal + simultaneous sidebar & preview toggle.
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			if !tt.FramePending() {
				t.Fatalf("expected reversing preview mid-collapse to animate back")
			}
			tt.Advance(280 * time.Millisecond)
			if tt.FramePending() || !imagesEqual(openImg, tt.Image()) {
				t.Fatalf("expected reversed preview animation to settle back to open state")
			}

			// Simultaneous collapse & expand of both panels.
			tt.Key(ui.Cmd, ui.KeyB)
			tt.Key(ui.Cmd, ui.KeyP)
			tt.Frame()
			if app.showSidebar || app.showPreview {
				t.Fatalf("expected both panels closed after Cmd+B and Cmd+P")
			}
			tt.Advance(300 * time.Millisecond)
			if tt.FramePending() {
				t.Fatalf("expected simultaneous collapse of sidebar & preview to settle")
			}
			tt.Key(ui.Cmd, ui.KeyB)
			tt.Key(ui.Cmd, ui.KeyP)
			tt.Frame()
			tt.Advance(320 * time.Millisecond)
			if tt.FramePending() || !imagesEqual(openImg, tt.Image()) {
				t.Fatalf("expected simultaneous expand of sidebar & preview to settle back to open state")
			}
		})
	}
}

func TestCollapsibleSplitDividerDragAndReset(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)
	app.setPreviewOpen(true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	drag := func(x1, y1, x2, y2 float32) {
		tt.Press(x1, y1)
		tt.Move(x2, y2)
		tt.Release(x2, y2)
		tt.Frame()
	}

	// 1. Drag sidebar divider right from x=224.5 by +40px -> sidebarWidth becomes ~264, then clamp at 320.
	drag(224.5, 300, 264.5, 300)
	if app.sidebarWidth < 255 || app.sidebarWidth > 275 {
		t.Fatalf("expected dragging sidebar divider +40px to widen sidebarWidth near 264, got %v", app.sidebarWidth)
	}
	drag(app.sidebarWidth+0.5, 300, 500, 300)
	if app.sidebarWidth != 320 {
		t.Fatalf("expected sidebarWidth to clamp at max 320, got %v", app.sidebarWidth)
	}
	// Double-click sidebar divider resets to 224.
	tt.ClickAt(app.sidebarWidth+0.5, 300)
	tt.ClickAt(app.sidebarWidth+0.5, 300)
	tt.Frame()
	if app.sidebarWidth != 224 {
		t.Fatalf("expected double-clicking sidebar divider to reset width to 224, got %v", app.sidebarWidth)
	}

	// 2. Drag preview divider left by -60px -> PreviewWidth increases by ~60px and locks manual mode.
	initialPreviewW := app.curTab().PreviewWidth
	prevDivX := 1200 - initialPreviewW - 0.5
	drag(prevDivX, 300, prevDivX-60, 300)
	wantWidened := initialPreviewW + 60
	if !app.curTab().PreviewWidthManual {
		t.Fatalf("expected dragging preview divider to enable PreviewWidthManual")
	}
	if app.curTab().PreviewWidth < wantWidened-10 || app.curTab().PreviewWidth > wantWidened+10 {
		t.Fatalf("expected dragging preview divider -60px to widen PreviewWidth near %v, got %v", wantWidened, app.curTab().PreviewWidth)
	}
	// Double-click preview divider clears manual lock and resets to the adaptive width.
	resetX := 1200 - app.curTab().PreviewWidth - 0.5
	tt.ClickAt(resetX, 300)
	tt.ClickAt(resetX, 300)
	tt.Frame()
	if app.curTab().PreviewWidthManual {
		t.Fatalf("expected double-clicking preview divider to clear PreviewWidthManual")
	}
	if app.curTab().PreviewWidth != initialPreviewW {
		t.Fatalf("expected double-clicking preview divider to reset PreviewWidth to %v, got %v", initialPreviewW, app.curTab().PreviewWidth)
	}
	tt.Advance(250 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected double-click preview width reset animation to settle")
	}
}

func TestSidebarAndPreviewRespectReduceMotion(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	openImg := cloneImage(tt.Image())

	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if tt.FramePending() {
		t.Fatalf("expected sidebar collapse under ReduceMotion to settle immediately without pending frames")
	}
	if app.sidebarOpenProgress != 0 || tt.HasText("Home") {
		t.Fatalf("expected sidebar to collapse immediately under ReduceMotion, progress=%v", app.sidebarOpenProgress)
	}

	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if tt.FramePending() || app.sidebarOpenProgress != 1 || !imagesEqual(openImg, tt.Image()) {
		t.Fatalf("expected sidebar to expand immediately under ReduceMotion")
	}

	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	if tt.FramePending() || imagesEqual(openImg, tt.Image()) {
		t.Fatalf("expected preview to collapse immediately under ReduceMotion")
	}

	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	if tt.FramePending() || !imagesEqual(openImg, tt.Image()) {
		t.Fatalf("expected preview to expand immediately under ReduceMotion")
	}
}

func TestPreviewSplitHoverShowsGradientHandleLine(t *testing.T) {
	app, tt, _ := newMotionTestApp(t)
	app.setPreviewOpen(true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	idleImg := cloneImage(tt.Image())
	divX := int(1200 - app.curTab().PreviewWidth)
	topYF := float32(dirPaneTabsHeaderHeight + previewCardInset)
	topY := int(topYF)
	bottomY := idleImg.Bounds().Dy() - int(previewCardInset) - 1
	midY := (topY + bottomY) / 2

	// Hover over the preview split handle.
	tt.Move(float32(divX), float32(midY))
	tt.Advance(200 * time.Millisecond)
	hoverImg := cloneImage(tt.Image())

	absDiff := func(img *image.RGBA, y int) int64 {
		r1, g1, b1, _ := idleImg.At(divX, y).RGBA()
		r2, g2, b2, _ := img.At(divX, y).RGBA()
		d := func(u, v uint32) int64 {
			if u > v {
				return int64(u - v)
			}
			return int64(v - u)
		}
		return d(r1, r2) + d(g1, g2) + d(b1, b2)
	}

	midDiff := absDiff(hoverImg, midY)
	topTipDiff := absDiff(hoverImg, topY)
	botTipDiff := absDiff(hoverImg, bottomY)
	topFadeDiff := absDiff(hoverImg, topY+20)
	botFadeDiff := absDiff(hoverImg, bottomY-20)

	if midDiff == 0 {
		t.Fatalf("expected hover over preview split handle at x=%d to draw indicator line at y=%d", divX, midY)
	}
	if topTipDiff >= midDiff/4 || botTipDiff >= midDiff/4 {
		t.Fatalf("expected top/bottom tips to fade to 0 opacity: topTipDiff=%d botTipDiff=%d midDiff=%d", topTipDiff, botTipDiff, midDiff)
	}
	if topFadeDiff <= topTipDiff || topFadeDiff >= midDiff {
		t.Fatalf("expected top gradient fade between tip and middle: topTipDiff=%d topFadeDiff=%d midDiff=%d", topTipDiff, topFadeDiff, midDiff)
	}
	if botFadeDiff <= botTipDiff || botFadeDiff >= midDiff {
		t.Fatalf("expected bottom gradient fade between tip and middle: botTipDiff=%d botFadeDiff=%d midDiff=%d", botTipDiff, botFadeDiff, midDiff)
	}

	// Moving away hides the handle line again.
	tt.Move(100, float32(midY))
	tt.Advance(200 * time.Millisecond)
	if afterDiff := absDiff(tt.Image(), midY); afterDiff != 0 {
		t.Fatalf("expected preview split handle line to fade out when pointer leaves, got diff=%d", afterDiff)
	}
}

func TestGridViewStableDuringPreviewExpandAndCollapse(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"alpha.txt", "beta.txt", "c.txt", "d.txt", "e.txt", "f.txt", "g.txt", "h.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app, _ := newTestAppForTree(t, root)
	app.SetViewMode(ViewGrid)
	app.setPreviewOpen(false)
	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	crop := func(src *image.RGBA, rect image.Rectangle) *image.RGBA {
		dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			for x := rect.Min.X; x < rect.Max.X; x++ {
				dst.SetRGBA(x-rect.Min.X, y-rect.Min.Y, src.RGBAAt(x, y))
			}
		}
		return dst
	}

	// Open preview: the preview pane pushes smoothly while column 0 stays
	// pixel-stable and remaining columns smoothly adjust horizontal spacing
	// monotonically without back-and-forth jitter.
	alphaRest, ok := tt.Find("alpha.txt")
	if !ok {
		t.Fatalf("expected alpha.txt in grid view")
	}
	betaRest, ok := tt.Find("beta.txt")
	if !ok {
		t.Fatalf("expected beta.txt in grid view")
	}
	col0Center := alphaRest.X + alphaRest.W/2
	col0ROI := image.Rect(int(col0Center-gridItemMinWidth/2)+2, 95, int(col0Center+gridItemMinWidth/2)-2, 255)
	closedBetaCenter := betaRest.X + betaRest.W/2

	app.setPreviewOpen(true)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected preview expand animation to run smoothly")
	}
	openFirst := crop(tt.Image(), col0ROI)
	prevBetaCenter := closedBetaCenter
	for step := range 8 {
		tt.Advance(32 * time.Millisecond)
		cur := crop(tt.Image(), col0ROI)
		if !imagesEqual(openFirst, cur) {
			t.Fatalf("expected column 0 to stay pixel-stable during preview expand (step %d)", step)
		}
		betaRect, ok := tt.Find("beta.txt")
		if !ok {
			t.Fatalf("expected beta.txt on step %d of expand", step)
		}
		betaCenter := betaRect.X + betaRect.W/2
		if betaCenter+0.5 < prevBetaCenter {
			t.Fatalf("expected beta.txt to shift monotonically right during expand (step %d: %.2f -> %.2f)", step, prevBetaCenter, betaCenter)
		}
		prevBetaCenter = betaCenter
	}
	if tt.FramePending() {
		t.Fatalf("expected preview expand animation to settle within 256ms")
	}
	openBetaCenter := prevBetaCenter
	if openBetaCenter <= closedBetaCenter {
		t.Fatalf("expected open preview spacing to widen column gap (closed=%.2f open=%.2f)", closedBetaCenter, openBetaCenter)
	}

	// Collapse preview: preview slides out smoothly while column 0 stays
	// pixel-stable and remaining columns smoothly return without oscillation.
	app.setPreviewOpen(false)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected preview collapse animation to run smoothly")
	}
	collapseFirst := crop(tt.Image(), col0ROI)
	prevBetaCenter = openBetaCenter
	for step := range 7 {
		tt.Advance(32 * time.Millisecond)
		cur := crop(tt.Image(), col0ROI)
		if !imagesEqual(collapseFirst, cur) {
			t.Fatalf("expected column 0 to stay pixel-stable during preview collapse (step %d)", step)
		}
		betaRect, ok := tt.Find("beta.txt")
		if !ok {
			t.Fatalf("expected beta.txt on step %d of collapse", step)
		}
		betaCenter := betaRect.X + betaRect.W/2
		if betaCenter-0.5 > prevBetaCenter {
			t.Fatalf("expected beta.txt to shift monotonically left during collapse (step %d: %.2f -> %.2f)", step, prevBetaCenter, betaCenter)
		}
		prevBetaCenter = betaCenter
	}
	if tt.FramePending() {
		t.Fatalf("expected preview collapse animation to settle within 224ms")
	}
	if diff := prevBetaCenter - closedBetaCenter; diff < -1 || diff > 1 {
		t.Fatalf("expected collapse to restore column 1 position: got %.2f, want %.2f", prevBetaCenter, closedBetaCenter)
	}
}

func TestGridSelectionStaysVisibleAfterPreviewExpandAndCollapse(t *testing.T) {
	root := t.TempDir()
	const fileCount = 48
	for i := range fileCount {
		name := fmt.Sprintf("item-%02d.txt", i)
		if err := os.WriteFile(filepath.Join(root, name), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app, _ := newTestAppForTree(t, root)
	app.SetViewMode(ViewGrid)
	app.setPreviewOpen(false)
	tt := ui.NewTester(app.View, 1200, 600)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// Select an item near the middle/bottom and scroll it into view.
	tab := app.curTab()
	const targetIdx = 28
	targetName := fmt.Sprintf("item-%02d.txt", targetIdx)
	tab.SelectedIdx = targetIdx
	tab.AnchorIdx = targetIdx
	tab.GridState.ScrollIntoView(targetIdx)
	tt.Frame()
	if !tt.HasText(targetName) {
		t.Fatalf("expected %s to be visible before expanding preview", targetName)
	}

	// Expand preview and let animation settle: selected item must remain visible.
	app.setPreviewOpen(true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(targetName) {
		t.Fatalf("expected %s to remain visible after expanding preview", targetName)
	}

	// Collapse preview and let animation settle: selected item must remain visible.
	app.setPreviewOpen(false)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(targetName) {
		t.Fatalf("expected %s to remain visible after collapsing preview", targetName)
	}
}

func TestSettingsPageFlipTransition(t *testing.T) {
	app, _, _ := newMotionTestApp(t)
	tt := ui.NewTester(app.View, 1440, 860)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	closedImg := cloneImage(tt.Image())

	// 1. Enter push transition: progress advances monotonically (0 -> 1) and settles cleanly.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected Settings page push transition to schedule frames")
	}
	tt.Advance(70 * time.Millisecond)
	midEnterProg := app.settingsPageProgress
	if midEnterProg <= 0.05 || midEnterProg >= 0.99 {
		t.Fatalf("expected mid-enter settingsPageProgress in (0.05, 0.99), got %v", midEnterProg)
	}
	midEnterImg := cloneImage(tt.Image())
	if imagesEqual(closedImg, midEnterImg) {
		t.Fatal("expected mid-enter page flip frame to differ from closed workspace")
	}

	tt.Advance(260 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected Settings page enter transition to settle within 330ms (progress=%v)", app.settingsPageProgress)
	}
	if app.settingsPageProgress < 0.999 {
		t.Fatalf("expected settled open settingsPageProgress=1, got %v", app.settingsPageProgress)
	}
	settledOpenImg := cloneImage(tt.Image())
	if imagesEqual(midEnterImg, settledOpenImg) {
		t.Fatal("expected settled open Settings page to differ from mid-enter frame")
	}

	// Main workspace content should be hidden once settled so background hits cannot leak.
	if tt.HasText("alpha.txt") {
		t.Fatal("expected background workspace file list to be hidden while Settings page is settled open")
	}

	// 2. Centered MaxWidth layout check on wide 1440px window:
	// Right detail pane spans [224, 1440] (width 1216), so centered 760px column sits around x=452..1212.
	langRect, ok := tt.Find("Language")
	if !ok {
		t.Fatal("expected Language label inside Settings General page")
	}
	if langRect.X < 400 || langRect.X > 600 {
		t.Fatalf("expected centered settings content on 1440px window (Language X in [400,600]), got %.1f", langRect.X)
	}

	// 3. Escape layering: open Language Select -> first Esc closes dropdown only, NOT Settings.
	if err := tt.Click("English"); err != nil {
		t.Fatalf("click English select: %v", err)
	}
	tt.Frame()
	if !app.settingsLangOpen {
		t.Fatal("expected Language select dropdown to open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsLangOpen {
		t.Fatal("expected first Escape to close Language select dropdown")
	}
	if !app.settingsOpen {
		t.Fatal("expected Settings page to stay open when Escape dismissed child dropdown")
	}

	// Open Add Device child modal from Devices tab -> Esc closes child modal only, NOT Settings.
	app.settingsTab = SettingsTabDevices
	app.openAddHostModalFromSettings()
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	if !app.addHostOpen {
		t.Fatal("expected Add Device modal to open above Settings page")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if app.addHostOpen {
		t.Fatal("expected Escape to close Add Device child modal")
	}
	if !app.settingsOpen {
		t.Fatal("expected Settings page to stay open when Escape dismissed Add Device modal")
	}

	// 4. Clicking top-left circular '<' Back button triggers pop exit transition back to workspace.
	backInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.back"))
	if !ok {
		t.Fatal("expected top-left Back button in Settings page")
	}
	tt.ClickAt(backInfo.Bounds.X+backInfo.Bounds.W/2, backInfo.Bounds.Y+backInfo.Bounds.H/2)
	tt.Move(0, 0)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("expected clicking Back button to close Settings page")
	}
	if !tt.FramePending() {
		t.Fatal("expected Settings page exit transition to animate")
	}
	tt.Advance(60 * time.Millisecond)
	midExitProg := app.settingsPageProgress
	if midExitProg <= 0.01 || midExitProg >= 0.99 {
		t.Fatalf("expected mid-exit settingsPageProgress in (0.01, 0.99), got %v", midExitProg)
	}
	tt.Advance(240 * time.Millisecond)
	if tt.FramePending() || app.settingsPageProgress != 0 {
		t.Fatalf("expected Settings page exit transition to settle at 0 (pending=%v prog=%v)", tt.FramePending(), app.settingsPageProgress)
	}
	if !imagesEqual(closedImg, tt.Image()) {
		t.Fatal("expected workspace appearance to restore cleanly after Settings page pop exit")
	}

	// 5. Mid-flight reversal: open halfway then press Cmd+[ (ActionHistoryBack) to reverse smoothly.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(65 * time.Millisecond)
	revStart := app.settingsPageProgress
	if revStart <= 0.05 || revStart >= 0.99 {
		t.Fatalf("expected mid-flight progress before reversal, got %v", revStart)
	}
	tt.Key(ui.Cmd, ui.KeyBracketLeft)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("expected Cmd+[ to dismiss Settings page")
	}
	tt.Advance(45 * time.Millisecond)
	if app.settingsPageProgress >= revStart {
		t.Fatalf("expected reversed exit progress to decrease below %v, got %v", revStart, app.settingsPageProgress)
	}
	tt.Advance(260 * time.Millisecond)
	if tt.FramePending() || app.settingsPageProgress != 0 || !imagesEqual(closedImg, tt.Image()) {
		t.Fatalf("expected mid-flight reversal to settle cleanly back to closed workspace (pending=%v prog=%v)", tt.FramePending(), app.settingsPageProgress)
	}

	// 6. Win/Linux chrome: Settings topbar renders window controls when !isMacChrome().
	app.SetChromePlatform("linux")
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.back")); !ok {
		t.Fatal("expected Back button on Linux chrome")
	}
	// Verify ReduceMotion snaps instantaneously without pending animation frames.
	app.CloseSettingsModal()
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if app.settingsPageProgress != 1 {
		t.Fatalf("expected ReduceMotion open to snap progress to 1 immediately, got %v", app.settingsPageProgress)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen || app.settingsPageProgress != 0 {
		t.Fatalf("expected ReduceMotion Escape close to snap progress to 0 immediately (open=%v prog=%v)", app.settingsOpen, app.settingsPageProgress)
	}
	tt.Advance(200 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("expected all non-motion fades to settle under ReduceMotion")
	}
}

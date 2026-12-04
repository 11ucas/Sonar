package mainwin

import (
	"bytes"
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
	tt.Advance(220 * time.Millisecond)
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

	// Switch to AI tab (verifies tab transition + AI auto-cat Switch).
	if err := tt.Click("AI"); err != nil {
		t.Fatalf("click AI tab: %v", err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected Settings tab switch to animate nav indicator and content")
	}
	tt.Advance(300 * time.Millisecond)

	aiInfo, ok := tt.AccessByRole(ui.RoleSwitch, app.t("settings.ai_auto_cat"))
	if !ok {
		t.Fatalf("expected RoleSwitch for AI Auto-categorization")
	}
	aiBefore := app.aiCfgDraft.Enabled
	tt.ClickAt(aiInfo.Bounds.X+aiInfo.Bounds.W/2, aiInfo.Bounds.Y+aiInfo.Bounds.H/2)
	tt.Frame()
	if app.aiCfgDraft.Enabled == aiBefore {
		t.Fatalf("expected clicking AI Auto-categorization switch to toggle draft state")
	}
	tt.Advance(250 * time.Millisecond)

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
	tt.Advance(300 * time.Millisecond)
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

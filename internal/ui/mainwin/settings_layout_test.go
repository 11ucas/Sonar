package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSettingsLayoutStaysInContentPaneAndKeepsSidebarFixed(t *testing.T) {
	app, _, _ := newMotionTestApp(t)
	app.SetChromePlatform("darwin")
	tt := ui.NewTester(app.View, 1440, 900)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	tabTitle := app.tabDisplayTitle(app.curTab())
	tabInfo, ok := tt.AccessByRole(ui.RoleButton, tabTitle)
	if !ok {
		t.Fatal("expected browser tab row in the app sidebar")
	}
	homeBefore := tabInfo.Bounds

	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()

	tabMid, ok := tt.AccessByRole(ui.RoleButton, tabTitle)
	if !ok {
		t.Fatal("app sidebar disappeared during the settings enter transition")
	}
	if tabMid.Bounds.X != homeBefore.X || tabMid.Bounds.Y != homeBefore.Y {
		t.Fatalf("app sidebar moved during settings enter: tab %+v -> %+v", homeBefore, tabMid.Bounds)
	}

	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if app.settingsPageProgress < 0.999 {
		t.Fatalf("settings transition did not settle, progress=%v", app.settingsPageProgress)
	}

	tabOpen, ok := tt.AccessByRole(ui.RoleButton, tabTitle)
	if !ok {
		t.Fatal("app sidebar should remain visible while Settings is open")
	}
	if tabOpen.Bounds.X != homeBefore.X || tabOpen.Bounds.Y != homeBefore.Y {
		t.Fatalf("app sidebar moved after settings settled: tab %+v -> %+v", homeBefore, tabOpen.Bounds)
	}

	// The settings menu and detail header must both begin to the right of the
	// fixed app sidebar, inside the content pane.
	back, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.back"))
	if !ok {
		t.Fatal("missing Back to app button")
	}
	sidebarRight := float32(0)
	if app.sidebarRenderedSpan > 0 {
		sidebarRight = app.sidebarRenderedSpan - 1
	}
	if back.Bounds.X <= sidebarRight {
		t.Fatalf("settings menu starts inside sidebar: back.X=%v sidebarRight=%v", back.Bounds.X, sidebarRight)
	}
	// The whole two-column settings block is centered in the content pane and
	// capped at settingsLayoutMaxWidth, so it must not hug the app sidebar.
	// The content panel is inset 5px with a 1px border on each side.
	const contentPanelInset = float32(5 + 1)
	contentW := float32(1440) - app.sidebarRenderedSpan
	innerW := contentW - 2*contentPanelInset - 2*settingsOuterGutter
	layoutW := innerW
	if layoutW > settingsLayoutMaxWidth {
		layoutW = settingsLayoutMaxWidth
	}
	expectedLayoutLeft := app.sidebarRenderedSpan + contentPanelInset + settingsOuterGutter + (innerW-layoutW)/2
	expectedBackX := expectedLayoutLeft + 12
	if delta := back.Bounds.X - expectedBackX; delta < -2 || delta > 2 {
		t.Fatalf("settings block is not centered/capped in content: back.X=%v expected~%v (layoutLeft=%v width=%v)",
			back.Bounds.X, expectedBackX, expectedLayoutLeft, layoutW)
	}
	if back.Bounds.X < sidebarRight+settingsOuterGutter {
		t.Fatalf("settings menu hugs the app sidebar: back.X=%v sidebarRight=%v", back.Bounds.X, sidebarRight)
	}
	lang, ok := tt.Find(app.t("settings.language"))
	if !ok {
		t.Fatal("missing Language row in General settings")
	}
	if lang.X <= sidebarRight+settingsMenuColumnWidth {
		t.Fatalf("settings detail is not right of the in-content menu: language.X=%v contentStart=%v menuWidth=%v",
			lang.X, sidebarRight, settingsMenuColumnWidth)
	}
	if !tt.HasText(app.t("settings.cat_general")) {
		t.Fatalf("missing current category title: %q", tt.Texts())
	}
	if tt.HasText("Customize preferences, appearance, and default behavior") {
		t.Fatal("generic subtitle should not repeat on every settings category")
	}
	if tt.HasText("alpha.txt") {
		t.Fatal("workspace files should be hidden once Settings is settled open")
	}

	// Compact category labels belong to the inline menu only when wide.
	if !tt.HasText(app.t("settings.cat_appearance")) {
		t.Fatal("wide layout should show all category rows in the in-content menu")
	}
}

func TestSettingsCompactMenuAndEscapeLayering(t *testing.T) {
	app, _, _ := newMotionTestApp(t)
	app.SetChromePlatform("darwin")
	tt := ui.NewTester(app.View, 920, 700)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()

	if !app.settingsCompactLayout {
		t.Fatalf("expected compact settings layout at 920px with sidebar, contentWidth=%v", app.lastWindowWidth-app.sidebarRenderedSpan)
	}
	if tt.HasText(app.t("settings.cat_appearance")) {
		t.Fatal("compact layout should hide the inline category column until the picker opens")
	}
	if !tt.HasText(app.t("settings.cat_general")) {
		t.Fatalf("compact layout missing current category title: %q", tt.Texts())
	}
	back, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.back"))
	if !ok {
		t.Fatal("compact layout missing Back to app button")
	}
	if back.Bounds.X <= app.sidebarRenderedSpan-1 {
		t.Fatalf("compact Back button must be inside content: back.X=%v sidebar=%v", back.Bounds.X, app.sidebarRenderedSpan)
	}

	sel, ok := tt.AccessByRole(ui.RolePopUpButton, app.t("settings.compact_menu_label"))
	if !ok {
		t.Fatal("compact layout missing category picker")
	}
	tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if !app.settingsCompactMenuOpen {
		t.Fatal("compact category picker did not open")
	}
	if !tt.HasText(app.t("settings.cat_appearance")) || !tt.HasText(app.t("settings.cat_about")) {
		t.Fatalf("compact category picker should list categories: %q", tt.Texts())
	}

	// First Escape closes the picker only; Settings stays open.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if app.settingsCompactMenuOpen || !app.settingsOpen {
		t.Fatalf("first Escape should close only the compact picker: menuOpen=%v settingsOpen=%v", app.settingsCompactMenuOpen, app.settingsOpen)
	}

	// Reopen and choose Appearance from the picker.
	tt.ClickAt(sel.Bounds.X+sel.Bounds.W/2, sel.Bounds.Y+sel.Bounds.H/2)
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	appearance, ok := tt.AccessByRole(ui.RoleOption, app.t("settings.cat_appearance"))
	if !ok {
		// Some MyGo builds expose select options as plain text only; fall back to text click.
		if err := tt.Click(app.t("settings.cat_appearance")); err != nil {
			t.Fatalf("select compact category Appearance: %v", err)
		}
	} else {
		tt.ClickAt(appearance.Bounds.X+appearance.Bounds.W/2, appearance.Bounds.Y+appearance.Bounds.H/2)
	}
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if app.settingsTab != SettingsTabAppearance || app.settingsCompactMenuOpen {
		t.Fatalf("compact picker did not switch category: tab=%q menuOpen=%v", app.settingsTab, app.settingsCompactMenuOpen)
	}
	if !tt.HasText(app.t("settings.theme")) {
		t.Fatalf("Appearance page did not render after compact picker selection: %q", tt.Texts())
	}

	// Second Escape closes the settings page itself.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("Escape should close Settings when no child layer is open")
	}
}

func TestSettingsFixedSidebarNavigationToggleAndCollapse(t *testing.T) {
	app, tt, tmp := newMotionTestApp(t)
	app.SetChromePlatform("darwin")
	docsDir := filepath.Join(tmp, "docs")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.openNewTab()
	tt.Frame()
	secondTab := app.curTab()
	app.navigateTo(secondTab, secondTab.HostID, docsDir, "")
	tt.Frame()
	pane := app.activeDirPane()
	app.switchDirTab(pane.ID, 0)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	baseBack, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.back"))
	if !ok {
		t.Fatal("missing Back to app button")
	}
	spanBefore := app.sidebarRenderedSpan

	// Cmd+B collapses the app sidebar while Settings stays open; the settings
	// page simply becomes wider inside the content slot.
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !app.settingsOpen || app.settingsPageProgress < 0.999 {
		t.Fatalf("toggling sidebar should not close Settings: open=%v progress=%v", app.settingsOpen, app.settingsPageProgress)
	}
	if app.sidebarOpenProgress != 0 || app.sidebarRenderedSpan != 0 {
		t.Fatalf("sidebar did not collapse while Settings was open: progress=%v span=%v", app.sidebarOpenProgress, app.sidebarRenderedSpan)
	}
	if app.lastWindowWidth-app.sidebarRenderedSpan-2*settingsOuterGutter < settingsLayoutMinWidth {
		// Viewport 1200 collapsed leaves the full window for settings.
		t.Fatalf("collapsed settings content width should be wide at 1200px, got %v", app.lastWindowWidth-app.sidebarRenderedSpan)
	}
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	collapsedBack, ok := tt.AccessByRole(ui.RoleButton, app.t("settings.back"))
	if !ok {
		t.Fatal("missing Back to app button after collapsing sidebar")
	}
	if collapsedBack.Bounds.X >= baseBack.Bounds.X-40 {
		t.Fatalf("settings content should expand left after sidebar collapse: before=%v after=%v", baseBack.Bounds, collapsedBack.Bounds)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "docs"); ok {
		t.Fatal("collapsed sidebar tab row docs should be hidden")
	}

	// Expand again via Cmd+B; Settings remains open and sidebar is fixed back.
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !app.settingsOpen || app.sidebarOpenProgress != 1 {
		t.Fatalf("sidebar did not re-expand under Settings: open=%v progress=%v", app.settingsOpen, app.sidebarOpenProgress)
	}
	if app.sidebarRenderedSpan <= spanBefore-1 {
		t.Fatalf("sidebar span did not restore: before=%v after=%v", spanBefore, app.sidebarRenderedSpan)
	}

	// Clicking a fixed-sidebar destination dismisses Settings and navigates.
	if err := tt.Click("docs"); err != nil {
		t.Fatalf("click docs in fixed sidebar: %v", err)
	}
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("clicking a sidebar destination should close Settings")
	}
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if app.settingsPageProgress != 0 || tt.HasText(app.t("settings.back")) {
		t.Fatalf("workspace did not return after sidebar navigation: progress=%v texts=%q", app.settingsPageProgress, tt.Texts())
	}
	if app.curTab() == nil || app.curTab().Dir != docsDir {
		t.Fatalf("sidebar tab navigation did not take effect after closing Settings: tab=%v want dir=%q", app.curTab(), docsDir)
	}
}

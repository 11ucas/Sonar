package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/glassui"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func openFeatureMoreMenu(t *testing.T, tt *ui.Tester, app *App) {
	t.Helper()
	tt.CloseMenu()
	tt.Move(0, 0)
	tt.Frame()
	if err := tt.Click(app.t("pane.more_actions")); err != nil {
		t.Fatalf("open more menu failed: %v", err)
	}
	tt.Frame()
	if len(tt.Menu()) == 0 {
		if rect, ok := tt.Find(app.t("pane.more_actions")); ok {
			tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
			tt.Frame()
		}
	}
}

func chooseFeatureMoreMenu(t *testing.T, tt *ui.Tester, app *App, label string) {
	t.Helper()
	openFeatureMoreMenu(t, tt, app)
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %q from more menu failed: %v (menu=%v)", label, err, tt.Menu())
	}
	tt.Frame()
}

func menuHasItem(menu []string, label string) bool {
	for _, item := range menu {
		if item == label {
			return true
		}
	}
	return false
}

func topbarTestColorsEqual(a, b ui.Color) bool {
	return a.R == b.R && a.G == b.G && a.B == b.B && a.A == b.A
}

func topbarTestRequireColor(t *testing.T, label string, got, want ui.Color) {
	t.Helper()
	if !topbarTestColorsEqual(got, want) {
		t.Fatalf("%s = %#v, want %#v", label, got, want)
	}
}

func topbarTestRequireSurface(t *testing.T, label string, got, want topbarSurface) {
	t.Helper()
	topbarTestRequireColor(t, label+" fill", got.fill, want.fill)
	topbarTestRequireColor(t, label+" border", got.border, want.border)
	topbarTestRequireColor(t, label+" shadow", got.shadow, want.shadow)
}

func TestTopbarControlPalette(t *testing.T) {
	cases := []struct {
		name  string
		p     theme.Palette
		prefs ui.Preferences
		state topbarControlState
		want  topbarControlStyle
	}{
		{
			name:  "dark default",
			p:     theme.Dark,
			state: topbarControlDefault,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(36, 38, 43, 0.78), border: ui.RGBA(255, 255, 255, 0.12), shadow: ui.RGBA(0, 0, 0, 0.32)},
				foreground: theme.Dark.TextSecondary,
			},
		},
		{
			name:  "dark hover",
			p:     theme.Dark,
			state: topbarControlHover,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(52, 55, 63, 0.85), border: ui.RGBA(255, 255, 255, 0.18), shadow: ui.RGBA(0, 0, 0, 0.32)},
				foreground: theme.Dark.TextPrimary,
			},
		},
		{
			name:  "dark accent",
			p:     theme.Dark,
			state: topbarControlAccent,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(56, 74, 110, 0.55), border: theme.Dark.AccentInfo.Alpha(0.50), shadow: ui.RGBA(0, 0, 0, 0.32)},
				foreground: theme.Dark.AccentInfo,
			},
		},
		{
			name:  "dark neutral active",
			p:     theme.Dark,
			state: topbarControlNeutralActive,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(255, 255, 255, 0.16), border: ui.RGBA(255, 255, 255, 0.20), shadow: ui.RGBA(0, 0, 0, 0.32)},
				foreground: theme.Dark.TextPrimary,
			},
		},
		{
			name:  "light default",
			p:     theme.Light,
			state: topbarControlDefault,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(246, 247, 250, 0.86), border: ui.RGBA(15, 23, 42, 0.08), shadow: ui.RGBA(15, 23, 42, 0.07)},
				foreground: theme.Light.TextSecondary,
			},
		},
		{
			name:  "light hover",
			p:     theme.Light,
			state: topbarControlHover,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(255, 255, 255, 0.95), border: ui.RGBA(15, 23, 42, 0.12), shadow: ui.RGBA(15, 23, 42, 0.09)},
				foreground: theme.Light.TextPrimary,
			},
		},
		{
			name:  "light accent",
			p:     theme.Light,
			state: topbarControlAccent,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(255, 255, 255, 0.98), border: theme.Light.AccentInfo.Alpha(0.42), shadow: ui.RGBA(15, 23, 42, 0.11)},
				foreground: theme.Light.AccentInfo,
			},
		},
		{
			name:  "light neutral active",
			p:     theme.Light,
			state: topbarControlNeutralActive,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.RGBA(255, 255, 255, 0.98), border: ui.RGBA(15, 23, 42, 0.13), shadow: ui.RGBA(15, 23, 42, 0.11)},
				foreground: theme.Light.TextPrimary,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := topbarControlStyleFor(tc.p, tc.prefs, tc.state)
			topbarTestRequireSurface(t, "surface", got.surface, tc.want.surface)
			topbarTestRequireColor(t, "foreground", got.foreground, tc.want.foreground)
		})
	}
}

func TestTopbarTabAndIndicatorPalette(t *testing.T) {
	topbarTestRequireSurface(t, "dark indicator", topbarViewIndicatorSurfaceFor(theme.Dark, ui.Preferences{}), topbarSurface{
		fill: ui.RGBA(255, 255, 255, 0.16),
	})
	topbarTestRequireSurface(t, "light indicator", topbarViewIndicatorSurfaceFor(theme.Light, ui.Preferences{}), topbarSurface{
		fill:   ui.RGBA(255, 255, 255, 1.0),
		border: ui.RGBA(15, 23, 42, 0.05),
		shadow: ui.RGBA(15, 23, 42, 0.10),
	})

	topbarTestRequireSurface(t, "dark selected tab", topbarTabSurfaceFor(theme.Dark, ui.Preferences{}, true, false), topbarSurface{
		fill:   ui.RGBA(42, 45, 52, 0.84),
		border: ui.RGBA(255, 255, 255, 0.14),
		shadow: ui.RGBA(0, 0, 0, 0.30),
	})
	topbarTestRequireSurface(t, "dark hovered tab", topbarTabSurfaceFor(theme.Dark, ui.Preferences{}, false, true), topbarSurface{
		fill:   ui.RGBA(34, 36, 42, 0.62),
		border: ui.RGBA(255, 255, 255, 0.08),
	})
	topbarTestRequireSurface(t, "light selected tab", topbarTabSurfaceFor(theme.Light, ui.Preferences{}, true, false), topbarSurface{
		fill:   ui.RGBA(255, 255, 255, 0.96),
		border: ui.RGBA(15, 23, 42, 0.08),
		shadow: ui.RGBA(15, 23, 42, 0.07),
	})
	topbarTestRequireSurface(t, "light hovered tab", topbarTabSurfaceFor(theme.Light, ui.Preferences{}, false, true), topbarSurface{
		fill:   ui.RGBA(246, 247, 250, 0.84),
		border: ui.RGBA(15, 23, 42, 0.06),
	})
	topbarTestRequireSurface(t, "inactive tab", topbarTabSurfaceFor(theme.Dark, ui.Preferences{}, false, false), topbarSurface{})

	topbarTestRequireColor(t, "dark tab hover fill", topbarHoverFill(theme.Dark, ui.Preferences{}), ui.RGBA(255, 255, 255, 0.07))
	topbarTestRequireColor(t, "light tab hover fill", topbarHoverFill(theme.Light, ui.Preferences{}), ui.RGBA(15, 23, 42, 0.05))
}

func TestTopbarAccessibilityAndGeometry(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.openNewTabInPane(app.activeDirPaneID)
	app.navigateTo(app.curTab(), provider.LocalHostID, dirB, "")

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	for _, tip := range []string{
		app.t("toolbar.list_view"),
		app.t("toolbar.grid_view"),
		app.t("toolbar.tree_view"),
	} {
		info, ok := tt.AccessByRole(ui.RoleButton, tip)
		if !ok {
			t.Fatalf("expected %q view button in the top bar", tip)
		}
		if info.Bounds.H != topbarSegmentItemHeight {
			t.Fatalf("%q view button height = %v, want %v", tip, info.Bounds.H, topbarSegmentItemHeight)
		}
		if info.Bounds.W < 33 || info.Bounds.W > 35 {
			t.Fatalf("%q view button width = %v, want 34", tip, info.Bounds.W)
		}
	}

	previewTip := app.t("toolbar.preview_auto_open")
	if app.curTab().AutoPreview {
		previewTip = app.t("toolbar.preview_close")
	}
	for _, tc := range []struct {
		name string
		tip  string
		size float32
		role ui.Role
	}{
		{name: "new tab", tip: app.t("toolbar.new_tab"), size: topbarControlSize, role: ui.RoleButton},
		{name: "more", tip: app.t("pane.more_actions"), size: dirPaneFeatureItemSize, role: ui.RoleMenuButton},
		{name: "search", tip: app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind)), size: dirPaneFeatureItemSize, role: ui.RoleButton},
	} {
		info, ok := tt.AccessByRole(tc.role, tc.tip)
		if !ok {
			t.Fatalf("expected %s button in the top bar", tc.name)
		}
		if info.Bounds.W != tc.size || info.Bounds.H != tc.size {
			t.Fatalf("%s button bounds = %v, want %vx%v", tc.name, info.Bounds, tc.size, tc.size)
		}
		if info.Description != tc.tip {
			t.Fatalf("%s description = %q, want %q", tc.name, info.Description, tc.tip)
		}
	}
	openFeatureMoreMenu(t, tt, app)
	menu := tt.Menu()
	if !menuHasItem(menu, previewTip) {
		t.Fatalf("expected %q in the more menu, got %v", previewTip, menu)
	}
	for _, label := range menu {
		if _, isCheckbox := tt.AccessByRole(ui.RoleMenuItemCheckBox, label); isCheckbox {
			t.Fatalf("more menu item %q should not render as a checkbox item with a checkmark gutter", label)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	tabTitle := app.tabDisplayTitle(app.curTab())
	tab, ok := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if !ok {
		t.Fatalf("expected %q tab", tabTitle)
	}
	if tab.Bounds.H != topbarTabHeight {
		t.Fatalf("tab height = %v, want %v", tab.Bounds.H, topbarTabHeight)
	}
	closeBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("menu.close_tab"))
	if !ok {
		t.Fatal("expected tab close button")
	}
	if closeBtn.Bounds.W != topbarTabCloseSize || closeBtn.Bounds.H != topbarTabCloseSize {
		t.Fatalf("close button bounds = %v, want %vx%v", closeBtn.Bounds, topbarTabCloseSize, topbarTabCloseSize)
	}
}

func TestTopbarTabsStayPutAcrossHoverAndSelection(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.openNewTabInPane(app.activeDirPaneID)
	app.navigateTo(app.curTab(), provider.LocalHostID, dirB, "")

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	first, ok := tt.AccessByRole(ui.RoleGroup, "alpha")
	if !ok {
		t.Fatal("expected first tab")
	}
	newTab, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("expected new tab button")
	}

	tt.Move(first.Bounds.X+first.Bounds.W/2, first.Bounds.Y+first.Bounds.H/2)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	hovered, ok := tt.AccessByRole(ui.RoleGroup, "alpha")
	if !ok {
		t.Fatal("expected hovered first tab")
	}
	afterHover, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("expected new tab button after hover")
	}
	if hovered.Bounds.W != first.Bounds.W || afterHover.Bounds.X != newTab.Bounds.X {
		t.Fatalf("hover changed tab geometry: tab %v -> %v, next control x %v -> %v", first.Bounds.W, hovered.Bounds.W, newTab.Bounds.X, afterHover.Bounds.X)
	}

	tt.ClickAt(first.Bounds.X+first.Bounds.W/2, first.Bounds.Y+first.Bounds.H/2)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	selected, ok := tt.AccessByRole(ui.RoleGroup, "alpha")
	if !ok {
		t.Fatal("expected selected first tab")
	}
	afterSelect, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("expected new tab button after selection")
	}
	if selected.Bounds.W != first.Bounds.W || afterSelect.Bounds.X != newTab.Bounds.X {
		t.Fatalf("selection changed tab geometry: tab %v -> %v, next control x %v -> %v", first.Bounds.W, selected.Bounds.W, newTab.Bounds.X, afterSelect.Bounds.X)
	}
}

func TestTopbarPreferenceFallbacks(t *testing.T) {
	reduced := topbarControlStyleFor(theme.Dark, ui.Preferences{ReduceTransparency: true}, topbarControlDefault)
	topbarTestRequireColor(t, "reduced control fill", reduced.surface.fill, theme.Dark.BgElevated)
	if reduced.surface.fill.A != 255 {
		t.Fatalf("reduced control fill alpha = %d, want opaque", reduced.surface.fill.A)
	}

	high := topbarControlStyleFor(theme.Dark, ui.Preferences{HighContrast: true}, topbarControlDefault)
	topbarTestRequireColor(t, "high contrast control border", high.surface.border, theme.Dark.BorderStrong)
	accent := topbarControlStyleFor(theme.Dark, ui.Preferences{HighContrast: true}, topbarControlAccent)
	topbarTestRequireColor(t, "high contrast accent border", accent.surface.border, theme.Dark.AccentInfo)

	selectedTab := topbarTabSurfaceFor(theme.Dark, ui.Preferences{ReduceTransparency: true}, true, false)
	topbarTestRequireColor(t, "reduced selected tab fill", selectedTab.fill, theme.Dark.BgActive)
	highTab := topbarTabSurfaceFor(theme.Dark, ui.Preferences{HighContrast: true}, false, true)
	topbarTestRequireColor(t, "high contrast tab border", highTab.border, theme.Dark.BorderStrong)

	reducedIndicator := topbarViewIndicatorSurfaceFor(theme.Dark, ui.Preferences{ReduceTransparency: true})
	topbarTestRequireColor(t, "reduced indicator fill", reducedIndicator.fill, theme.Dark.BgActive)

	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	normal := cloneImage(tt.Image())
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if imagesEqual(normal, tt.Image()) {
		t.Fatal("Reduce Transparency should change the rendered top bar")
	}
	tt.SetPreferences(ui.Preferences{HighContrast: true})
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if imagesEqual(normal, tt.Image()) {
		t.Fatal("High Contrast should change the rendered top bar")
	}
}

func TestDirSplitMinimumWidthCoversTopbarControls(t *testing.T) {
	if dirSplitMinWidth != 280 {
		t.Fatalf("dirSplitMinWidth = %v, want 280", dirSplitMinWidth)
	}
}

func TestFeatureExpandedRectBounds(t *testing.T) {
	area := ui.Rect{X: 100, Y: 0, W: 600, H: 30}
	cases := []struct {
		name     string
		tab      ui.Rect
		progress float32
		want     ui.Rect
	}{
		{
			name:     "middle tab extends both left and right to fill full area",
			tab:      ui.Rect{X: 300, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 100, Y: 0, W: 600, H: 30},
		},
		{
			name:     "left-anchored tab extends right to fill full area",
			tab:      ui.Rect{X: 100, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 100, Y: 0, W: 600, H: 30},
		},
		{
			name:     "right-anchored tab extends left to fill full area",
			tab:      ui.Rect{X: 580, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 100, Y: 0, W: 600, H: 30},
		},
		{
			name:     "halfway progress moves both left and right edges simultaneously",
			tab:      ui.Rect{X: 300, Y: 0, W: 120, H: 30},
			progress: 0.5,
			want:     ui.Rect{X: 200, Y: 0, W: 360, H: 30},
		},
		{
			name:     "rest progress returns exact original tab rect",
			tab:      ui.Rect{X: 300, Y: 0, W: 120, H: 30},
			progress: 0,
			want:     ui.Rect{X: 300, Y: 0, W: 120, H: 30},
		},
		{
			name:     "expand overshoot adds smooth bounded puff on expanding edges",
			tab:      ui.Rect{X: 300, Y: 0, W: 120, H: 30},
			progress: 1.05,
			want:     ui.Rect{X: 100 - dirPaneFeatureExpandOvershootScale*0.05, Y: 0, W: 600 + 2*dirPaneFeatureExpandOvershootScale*0.05, H: 30},
		},
		{
			name:     "left-anchored tab overshoot only extends right edge",
			tab:      ui.Rect{X: 100, Y: 0, W: 120, H: 30},
			progress: 1.05,
			want:     ui.Rect{X: 100, Y: 0, W: 600 + dirPaneFeatureExpandOvershootScale*0.05, H: 30},
		},
		{
			name:     "collapse undershoot gently compresses left-anchored tab",
			tab:      ui.Rect{X: 100, Y: 0, W: 120, H: 30},
			progress: -0.05,
			want:     ui.Rect{X: 100, Y: 0, W: 120 - dirPaneFeatureCollapseOvershootScale*0.05, H: 30},
		},
		{
			name:     "collapse undershoot stays bounded by max compression",
			tab:      ui.Rect{X: 100, Y: 0, W: 120, H: 30},
			progress: -0.12,
			want:     ui.Rect{X: 100, Y: 0, W: 120 - dirPaneFeatureCollapseUndershoot, H: 30},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := featureExpandedRect(tc.tab, area, tc.progress)
			if got != tc.want {
				t.Fatalf("expanded rect = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestFeatureBarSelectedTabExpandsAndDoubleClickEdits(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	pane := app.activeDirPane()
	tab := pane.activeTab()
	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	tt.Frame()

	info, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(tab))
	if !ok {
		t.Fatalf("expected %q tab", app.tabDisplayTitle(tab))
	}
	centerX := info.Bounds.X + info.Bounds.W/2
	centerY := info.Bounds.Y + info.Bounds.H/2
	areaSpan := pane.featureExpandRight - pane.featureExpandLeft
	if areaSpan < info.Bounds.W+dirPaneFeatureExpandMax {
		t.Fatalf("feature tab expansion space = %v, want free area beyond %v tab", areaSpan, info.Bounds.W)
	}

	tt.ClickAt(centerX, centerY)
	tt.Frame()
	if pane.featureExpandedTabID != tab.ID {
		t.Fatalf("selected tab click did not expand: got %d, want %d", pane.featureExpandedTabID, tab.ID)
	}
	tt.Advance(650 * time.Millisecond)
	tt.Frame()

	expanded, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(tab))
	if !ok {
		t.Fatalf("expected expanded %q tab", app.tabDisplayTitle(tab))
	}
	if diff := expanded.Bounds.X - pane.featureExpandLeft; diff < -0.5 || diff > 0.5 {
		t.Fatalf("expanded tab left = %.2f, want %.2f", expanded.Bounds.X, pane.featureExpandLeft)
	}
	if diff := expanded.Bounds.W - areaSpan; diff < -0.5 || diff > 0.5 {
		t.Fatalf("expanded tab width = %.2f, want full area %.2f", expanded.Bounds.W, areaSpan)
	}

	// A press outside the expanded pill collapses it.
	tt.ClickAt(centerX, 3)
	tt.Frame()
	if pane.featureExpandedTabID != 0 {
		t.Fatalf("outside press did not collapse the expanded tab")
	}

	// Double click: the first click expands, the second hits the expansion
	// shield and turns the pill into a path input.
	tt.ClickAt(centerX, centerY)
	tt.Frame()
	tt.ClickAt(centerX, centerY)
	tt.Frame()
	if pane.featureExpandedTabID != tab.ID {
		t.Fatalf("double click did not expand the tab")
	}
	if !tab.PathEditing {
		t.Fatal("double click did not enter path editing")
	}
}

func TestFeatureBarExpandedMiddleTabFillsAreaAndLocksScroll(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 920, 700)
	tt.Frame()
	tt.Frame()

	// Create enough uniquely named tabs to overflow and scroll the tab strip.
	baseTmp := t.TempDir()
	for i := 1; i <= 6; i++ {
		dir := filepath.Join(baseTmp, fmt.Sprintf("folder-%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		app.openNewTab()
		app.navigateTo(app.curTab(), app.curTab().HostID, dir, "")
	}
	pane := app.activeDirPane()
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.Frame()

	// Scroll to the middle and select a tab sitting in the middle of the strip.
	pane.tabScroll.X = pane.tabScroll.MaxX / 2
	app.switchDirTab(pane.ID, 3)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	lockedScrollX := pane.tabScroll.X
	targetTab := pane.Tabs[3]
	startBounds := targetTab.featureTabBounds
	if startBounds.W <= 0 {
		t.Fatalf("expected valid resting bounds for middle tab, got %+v", startBounds)
	}
	areaLeft := pane.featureExpandLeft
	areaRight := pane.featureExpandRight
	if startBounds.X <= areaLeft+10 || startBounds.X+startBounds.W >= areaRight-10 {
		t.Fatalf("expected middle tab strictly inside expansion area [%.1f..%.1f], got %+v", areaLeft, areaRight, startBounds)
	}

	// Click middle tab to expand both left and right across the full area.
	tt.ClickAt(startBounds.X+startBounds.W/2, startBounds.Y+startBounds.H/2)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	midExpand, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(targetTab))
	if !ok {
		t.Fatal("expanded morph pill missing mid-expand")
	}
	if midExpand.Bounds.X >= startBounds.X || midExpand.Bounds.X+midExpand.Bounds.W <= startBounds.X+startBounds.W {
		t.Fatalf("expected expansion to extend both left and right from %+v, got %+v", startBounds, midExpand.Bounds)
	}

	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	fullExpanded, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(targetTab))
	if !ok {
		t.Fatal("expanded morph pill missing at rest")
	}
	if diff := fullExpanded.Bounds.X - areaLeft; diff < -0.5 || diff > 0.5 {
		t.Fatalf("expanded left = %.2f, want area left %.2f", fullExpanded.Bounds.X, areaLeft)
	}
	if diff := (fullExpanded.Bounds.X + fullExpanded.Bounds.W) - areaRight; diff < -0.5 || diff > 0.5 {
		t.Fatalf("expanded right = %.2f, want area right %.2f", fullExpanded.Bounds.X+fullExpanded.Bounds.W, areaRight)
	}

	// Attempting to scroll while expanded must not move the tab strip.
	tt.Wheel(fullExpanded.Bounds.X+fullExpanded.Bounds.W/2, fullExpanded.Bounds.Y+fullExpanded.Bounds.H/2, 120, 0)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if diff := pane.tabScroll.X - lockedScrollX; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tab strip scrolled while expanded: %.2f -> %.2f", lockedScrollX, pane.tabScroll.X)
	}

	// Clicking outside collapses back smoothly to the exact original middle position.
	tt.ClickAt(fullExpanded.Bounds.X+fullExpanded.Bounds.W/2, 3)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	midCollapse, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(targetTab))
	if !ok {
		t.Fatal("morph pill missing mid-collapse")
	}
	if midCollapse.Bounds.X <= areaLeft || midCollapse.Bounds.X >= startBounds.X ||
		midCollapse.Bounds.X+midCollapse.Bounds.W >= areaRight || midCollapse.Bounds.X+midCollapse.Bounds.W <= startBounds.X+startBounds.W {
		t.Fatalf("expected collapse to retract smoothly from both sides toward %+v, got %+v", startBounds, midCollapse.Bounds)
	}

	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if pane.featureMorphTabID != 0 {
		t.Fatalf("expected morph overlay to clear once settled, got %d", pane.featureMorphTabID)
	}
	if diff := pane.tabScroll.X - lockedScrollX; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tab strip scroll drifted across expand/collapse: %.2f -> %.2f", lockedScrollX, pane.tabScroll.X)
	}
	if diff := targetTab.featureTabBounds.X - startBounds.X; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tab did not return to original X: %.2f vs %.2f", targetTab.featureTabBounds.X, startBounds.X)
	}
	if diff := targetTab.featureTabBounds.W - startBounds.W; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tab did not return to original W: %.2f vs %.2f", targetTab.featureTabBounds.W, startBounds.W)
	}
}

func TestFeatureBarExpandAndCollapseSpringMotion(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	pane := app.activeDirPane()
	tab := pane.activeTab()
	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	tt.Frame()

	tabTitle := app.tabDisplayTitle(tab)
	restTab, ok := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if !ok {
		t.Fatalf("expected %q tab", tabTitle)
	}
	centerX := restTab.Bounds.X + restTab.Bounds.W/2
	centerY := restTab.Bounds.Y + restTab.Bounds.H/2

	// 1. Expand: brisk spring to fill full area with subtle overshoot and clean settle.
	tt.ClickAt(centerX, centerY)
	tt.Frame()
	if pane.featureExpandedTabID != tab.ID {
		t.Fatalf("click did not expand tab")
	}
	if !tt.FramePending() {
		t.Fatalf("expected expand spring animation to schedule frames")
	}

	var peakExpandW float32
	var midExpandW float32
	for elapsed := 20 * time.Millisecond; elapsed <= 640*time.Millisecond; elapsed += 20 * time.Millisecond {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
		cur, ok := tt.AccessByRole(ui.RoleGroup, tabTitle)
		if !ok {
			t.Fatalf("tab missing at expand t=%v", elapsed)
		}
		if elapsed == 60*time.Millisecond {
			midExpandW = cur.Bounds.W
		}
		if cur.Bounds.W > peakExpandW {
			peakExpandW = cur.Bounds.W
		}
	}
	settledExpanded, _ := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if midExpandW <= restTab.Bounds.W || midExpandW >= settledExpanded.Bounds.W {
		t.Fatalf("expected smooth mid-expand width between %v and %v, got %v", restTab.Bounds.W, settledExpanded.Bounds.W, midExpandW)
	}
	overshoot := peakExpandW - settledExpanded.Bounds.W
	if overshoot < 1.5 || overshoot > dirPaneFeatureExpandOvershootMax*2+0.5 {
		t.Fatalf("expected Apple-style expand overshoot in [1.5, %.1f]px, got %.2fpx (peak=%.2f settled=%.2f)",
			dirPaneFeatureExpandOvershootMax*2, overshoot, peakExpandW, settledExpanded.Bounds.W)
	}
	if tt.FramePending() {
		t.Fatalf("expected expand animation to settle within 640ms")
	}
	t.Logf("expand: rest=%.1f mid(60ms)=%.1f peak=%.1f settled=%.1f overshoot=+%.2fpx",
		restTab.Bounds.W, midExpandW, peakExpandW, settledExpanded.Bounds.W, overshoot)

	// 2. Collapse: smooth spring contraction back to original position with subtle elastic rebound.
	tt.ClickAt(centerX, 3)
	tt.Frame()
	if pane.featureExpandedTabID != 0 {
		t.Fatalf("outside click did not clear expanded tab state")
	}
	if !tt.FramePending() {
		t.Fatalf("expected collapse spring animation to schedule frames")
	}

	var minCollapseW = settledExpanded.Bounds.W
	var midCollapseW float32
	for elapsed := 20 * time.Millisecond; elapsed <= 600*time.Millisecond; elapsed += 20 * time.Millisecond {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
		cur, ok := tt.AccessByRole(ui.RoleGroup, tabTitle)
		if !ok {
			t.Fatalf("tab missing at collapse t=%v", elapsed)
		}
		if elapsed == 60*time.Millisecond {
			midCollapseW = cur.Bounds.W
		}
		if cur.Bounds.W < minCollapseW {
			minCollapseW = cur.Bounds.W
		}
	}
	settledCollapsed, _ := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if midCollapseW <= restTab.Bounds.W || midCollapseW >= settledExpanded.Bounds.W {
		t.Fatalf("expected smooth mid-collapse width between %v and %v, got %v", restTab.Bounds.W, settledExpanded.Bounds.W, midCollapseW)
	}
	undershoot := restTab.Bounds.W - minCollapseW
	if undershoot < 2 || undershoot > dirPaneFeatureCollapseUndershoot+0.5 {
		t.Fatalf("expected subtle collapse elastic rebound in [2, %.1f]px, got %.2fpx (min=%.2f rest=%.2f)",
			dirPaneFeatureCollapseUndershoot, undershoot, minCollapseW, restTab.Bounds.W)
	}
	if diff := settledCollapsed.Bounds.X - restTab.Bounds.X; diff < -0.5 || diff > 0.5 {
		t.Fatalf("collapsed tab X settled at %.2f, want %.2f", settledCollapsed.Bounds.X, restTab.Bounds.X)
	}
	if diff := settledCollapsed.Bounds.W - restTab.Bounds.W; diff < -0.5 || diff > 0.5 {
		t.Fatalf("collapsed tab width settled at %.2f, want %.2f", settledCollapsed.Bounds.W, restTab.Bounds.W)
	}
	if tt.FramePending() {
		t.Fatalf("expected collapse animation to settle within 600ms")
	}
	t.Logf("collapse: start=%.1f mid(60ms)=%.1f min=%.1f settled=%.1f undershoot=-%.2fpx",
		settledExpanded.Bounds.W, midCollapseW, minCollapseW, settledCollapsed.Bounds.W, undershoot)

	// 3. Mid-flight interruption: collapsing midway through expand reverses smoothly without snapping.
	tt.ClickAt(centerX, centerY)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	interrupted, _ := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if interrupted.Bounds.W <= restTab.Bounds.W+10 {
		t.Fatalf("expected tab to be expanding at 80ms, got %.2f vs rest %.2f", interrupted.Bounds.W, restTab.Bounds.W)
	}
	tt.ClickAt(centerX, 3)
	tt.Frame()
	rightAfterCancel, _ := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if rightAfterCancel.Bounds.W <= restTab.Bounds.W+5 {
		t.Fatalf("interrupted collapse snapped instead of continuing from current width %.2f (got %.2f)",
			interrupted.Bounds.W, rightAfterCancel.Bounds.W)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	afterInterrupt, _ := tt.AccessByRole(ui.RoleGroup, tabTitle)
	if diff := afterInterrupt.Bounds.W - restTab.Bounds.W; diff < -0.5 || diff > 0.5 {
		t.Fatalf("interrupted collapse settled at %.2f, want %.2f", afterInterrupt.Bounds.W, restTab.Bounds.W)
	}

	// 4. Switching tabs programmatically smoothly collapses the previously expanded tab.
	app.openNewTab()
	app.navigateTo(app.curTab(), app.curTab().HostID, dirB, "")
	app.switchDirTab(pane.ID, 0)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	tab0Rest, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[0]))
	tt.ClickAt(tab0Rest.Bounds.X+tab0Rest.Bounds.W/2, tab0Rest.Bounds.Y+tab0Rest.Bounds.H/2)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tab0Expanded, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[0]))
	app.switchDirTab(pane.ID, 1)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	tab0MidSwitch, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[0]))
	if tab0MidSwitch.Bounds.W <= tab0Rest.Bounds.W || tab0MidSwitch.Bounds.W >= tab0Expanded.Bounds.W {
		t.Fatalf("switching tabs did not smoothly collapse previous tab: rest=%.2f mid=%.2f expanded=%.2f",
			tab0Rest.Bounds.W, tab0MidSwitch.Bounds.W, tab0Expanded.Bounds.W)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	tab0Final, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[0]))
	if diff := tab0Final.Bounds.W - tab0Rest.Bounds.W; diff < -0.5 || diff > 0.5 {
		t.Fatalf("tab 0 did not settle back to rest width: got %.2f, want %.2f", tab0Final.Bounds.W, tab0Rest.Bounds.W)
	}

	// 5. ReduceMotion skips spring motion and snaps width immediately.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tab1Cur, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[1]))
	tt.ClickAt(tab1Cur.Bounds.X+tab1Cur.Bounds.W/2, tab1Cur.Bounds.Y+tab1Cur.Bounds.H/2)
	tt.Frame()
	tab1ReducedExp, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[1]))
	if diff := tab1ReducedExp.Bounds.W - (pane.featureExpandRight - pane.featureExpandLeft); diff < -0.5 || diff > 0.5 {
		t.Fatalf("ReduceMotion expand did not reach full area immediately: got %.2f, want %.2f",
			tab1ReducedExp.Bounds.W, pane.featureExpandRight-pane.featureExpandLeft)
	}
	tt.ClickAt(tab1Cur.Bounds.X, 3)
	tt.Frame()
	tab1ReducedCol, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[1]))
	if diff := tab1ReducedCol.Bounds.W - tab1Cur.Bounds.W; diff < -0.5 || diff > 0.5 {
		t.Fatalf("ReduceMotion collapse did not return immediately: got %.2f, want %.2f",
			tab1ReducedCol.Bounds.W, tab1Cur.Bounds.W)
	}
}

func TestTopbarProgressiveBlurShowsScrolledContent(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	for i := 0; i < 40; i++ {
		name := filepath.Join(dirA, fmt.Sprintf("preview-item-%02d.png", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app.refreshTabPreserveSelection(app.curTab())
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)
	app.SetViewMode(ViewGrid)

	const winW, winH = 920, 620
	tt := ui.NewTester(app.View, winW, winH)
	tt.SetDark(true)
	tt.Frame()
	tt.Frame()

	// Sample the topbar band before scrolling vs after scrolling grid items behind it.
	sampleTopBand := func() []uint8 {
		img := tt.Image()
		b := img.Bounds()
		headerH := dirPaneTabsHeaderHeight
		h := min(int(headerH), b.Dy())
		out := make([]uint8, 0, b.Dx()*h*4)
		for y := 0; y < h; y++ {
			off := img.PixOffset(0, y)
			out = append(out, img.Pix[off:off+b.Dx()*4]...)
		}
		return out
	}

	before := sampleTopBand()
	app.curTab().gridScroll.Y = 90
	tt.Frame()
	tt.Frame()
	after := sampleTopBand()

	changed := 0
	for i := 0; i+3 < len(before) && i+3 < len(after); i += 4 {
		dr := int(before[i]) - int(after[i])
		dg := int(before[i+1]) - int(after[i+1])
		db := int(before[i+2]) - int(after[i+2])
		if dr*dr+dg*dg+db*db > 16 {
			changed++
		}
	}
	if changed < 200 {
		t.Fatalf("expected scrolled grid content to show progressively blurred through the topbar, only %d pixels changed", changed)
	}
}

func TestTopbarReferenceMetricsAndGlassMaterial(t *testing.T) {
	if topbarControlSize != 30 || topbarSegmentItemHeight != 26 ||
		dirPaneFeatureItemSize != 26 || dirPaneFeatureGroupPad != 2 {
		t.Fatalf("topbar metrics = control %.0f, segment %.0f, item %.0f, pad %.0f; want 30/26/26/2",
			topbarControlSize, topbarSegmentItemHeight, dirPaneFeatureItemSize, dirPaneFeatureGroupPad)
	}
	for _, pal := range []theme.Palette{theme.Dark, theme.Light} {
		th := glassui.Scope(pal, ui.Preferences{}).Theme
		mat := topbarControlGlassMaterialFor(pal, topbarControlDefault, true)
		if mat.Style != glass.Regular || !mat.Interactive {
			t.Fatalf("default topbar material = %+v, want interactive Regular glass", mat)
		}
		if !topbarTestColorsEqual(mat.Tint, th.SurfaceTint) {
			t.Fatalf("default topbar tint = %+v, want scope SurfaceTint %+v", mat.Tint, th.SurfaceTint)
		}
		active, ok := topbarTabGlassMaterialFor(pal, true, false)
		if !ok || active.Style != glass.Regular || !active.Interactive || !topbarTestColorsEqual(active.Tint, th.ClearTint) {
			t.Fatalf("active tab material = (%+v, %v), want interactive ClearTint glass", active, ok)
		}
		lens := glassLensIndicatorMaterial(pal)
		if lens.Style != glass.Clear || !topbarTestColorsEqual(lens.Tint, th.ClearTint) {
			t.Fatalf("lens material = %+v, want ClearTint Clear glass", lens)
		}
	}
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.SetChromePlatform("darwin")
	app.setSidebarOpen(true)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	for _, label := range []string{app.t("sidebar.toggle_hide"), app.t("sidebar.quick_jump")} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing sidebar topbar button %q", label)
		}
		if info.Bounds.W != topbarControlSize || info.Bounds.H != topbarControlSize {
			t.Fatalf("%q bounds = %+v, want %vx%v", label, info.Bounds, topbarControlSize, topbarControlSize)
		}
	}
}

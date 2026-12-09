package mainwin

import (
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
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
	for _, label := range []string{app.t("toolbar.vim"), previewTip} {
		if !menuHasItem(menu, label) {
			t.Fatalf("expected %q in the more menu, got %v", label, menu)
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
	strip := ui.Rect{X: 0, Y: 0, W: 600, H: 36}
	cases := []struct {
		name     string
		tab      ui.Rect
		progress float32
		want     ui.Rect
	}{
		{
			name:     "both sides extend up to 70",
			tab:      ui.Rect{X: 200, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 130, Y: 0, W: 260, H: 30},
		},
		{
			name:     "left shortage compensates on the right",
			tab:      ui.Rect{X: 10, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 0, Y: 0, W: 260, H: 30},
		},
		{
			name:     "right shortage compensates on the left",
			tab:      ui.Rect{X: 470, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 340, Y: 0, W: 260, H: 30},
		},
		{
			name:     "left edge expands into free space",
			tab:      ui.Rect{X: 60, Y: 0, W: 120, H: 30},
			progress: 1,
			want:     ui.Rect{X: 0, Y: 0, W: 260, H: 30},
		},
		{
			name:     "spring progress moves both sides",
			tab:      ui.Rect{X: 200, Y: 0, W: 120, H: 30},
			progress: 0.5,
			want:     ui.Rect{X: 165, Y: 0, W: 190, H: 30},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := featureExpandedRect(tc.tab, strip, tc.progress)
			if got != tc.want {
				t.Fatalf("expanded rect = %+v, want %+v", got, tc.want)
			}
		})
	}

	narrow := ui.Rect{X: 0, Y: 0, W: 200, H: 36}
	if got := featureExpandedRect(ui.Rect{X: 60, Y: 0, W: 120, H: 30}, narrow, 1); got.X < 0 || got.X+got.W > 200 {
		t.Fatalf("expanded rect %+v escaped the strip", got)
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
	newTab, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatalf("expected %q button", app.t("toolbar.new_tab"))
	}
	centerX := info.Bounds.X + info.Bounds.W/2
	centerY := info.Bounds.Y + info.Bounds.H/2
	if span := pane.featureExpandRight - pane.featureExpandLeft; span < info.Bounds.W+dirPaneFeatureExpandMax {
		t.Fatalf("feature tab expansion space = %v, want the free bar area beyond the %v tab", span, info.Bounds.W)
	}

	tt.ClickAt(centerX, centerY)
	tt.Frame()
	if pane.featureExpandedTabID != tab.ID {
		t.Fatalf("selected tab click did not expand: got %d, want %d", pane.featureExpandedTabID, tab.ID)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	expanded, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(tab))
	if !ok {
		t.Fatalf("expected expanded %q tab", app.tabDisplayTitle(tab))
	}
	if expanded.Bounds.W < info.Bounds.W+dirPaneFeatureExpandMax {
		t.Fatalf("expanded tab width = %v, want at least %v", expanded.Bounds.W, info.Bounds.W+dirPaneFeatureExpandMax)
	}
	movedNewTab, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatalf("expected %q button after expansion", app.t("toolbar.new_tab"))
	}
	if movedNewTab.Bounds.X <= newTab.Bounds.X {
		t.Fatalf("new tab did not move right: %v -> %v", newTab.Bounds, movedNewTab.Bounds)
	}
	if movedNewTab.Bounds.X < expanded.Bounds.X+expanded.Bounds.W {
		t.Fatalf("new tab %v overlaps expanded tab %v", movedNewTab.Bounds, expanded.Bounds)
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

func TestFeatureBarExpandedTabPushesFollowingTabs(t *testing.T) {
	app, _, dirB, dirC := newDirSplitTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	tt.Frame()

	app.openNewTab()
	app.navigateTo(app.curTab(), app.curTab().HostID, dirB, "")
	app.openNewTab()
	app.navigateTo(app.curTab(), app.curTab().HostID, dirC, "")
	tt.Frame()

	pane := app.activeDirPane()
	app.switchDirTab(pane.ID, 1)
	tt.Frame()
	tt.Frame()

	first, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[0]))
	if !ok {
		t.Fatal("first tab is missing")
	}
	middle, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[1]))
	if !ok {
		t.Fatal("middle tab is missing")
	}
	last, ok := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[2]))
	if !ok {
		t.Fatal("last tab is missing")
	}
	newTab, ok := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if !ok {
		t.Fatal("new tab button is missing")
	}

	tt.ClickAt(middle.Bounds.X+middle.Bounds.W/2, middle.Bounds.Y+middle.Bounds.H/2)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()

	firstAfter, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[0]))
	middleAfter, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[1]))
	lastAfter, _ := tt.AccessByRole(ui.RoleGroup, app.tabDisplayTitle(pane.Tabs[2]))
	newTabAfter, _ := tt.AccessByRole(ui.RoleButton, app.t("toolbar.new_tab"))
	if firstAfter.Bounds != first.Bounds {
		t.Fatalf("first tab moved: %v -> %v", first.Bounds, firstAfter.Bounds)
	}
	if middleAfter.Bounds.W < middle.Bounds.W+dirPaneFeatureExpandMax {
		t.Fatalf("middle tab width = %v, want at least %v", middleAfter.Bounds.W, middle.Bounds.W+dirPaneFeatureExpandMax)
	}
	if lastAfter.Bounds.X <= last.Bounds.X {
		t.Fatalf("following tab did not move right: %v -> %v", last.Bounds, lastAfter.Bounds)
	}
	if newTabAfter.Bounds.X <= newTab.Bounds.X {
		t.Fatalf("new tab did not move right: %v -> %v", newTab.Bounds, newTabAfter.Bounds)
	}
	if middleAfter.Bounds.X < firstAfter.Bounds.X+firstAfter.Bounds.W ||
		lastAfter.Bounds.X < middleAfter.Bounds.X+middleAfter.Bounds.W ||
		newTabAfter.Bounds.X < lastAfter.Bounds.X+lastAfter.Bounds.W {
		t.Fatalf("expanded tab overlaps its neighbors: first=%v middle=%v last=%v new=%v",
			firstAfter.Bounds, middleAfter.Bounds, lastAfter.Bounds, newTabAfter.Bounds)
	}
}

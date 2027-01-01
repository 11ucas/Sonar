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
				surface:    topbarSurface{fill: ui.Transparent},
				foreground: theme.Dark.TextSecondary,
			},
		},
		{
			name:  "dark hover",
			p:     theme.Dark,
			state: topbarControlHover,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: theme.Dark.BgHover},
				foreground: theme.Dark.TextPrimary,
			},
		},
		{
			name:  "dark accent",
			p:     theme.Dark,
			state: topbarControlAccent,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: theme.Dark.AccentInfoBg},
				foreground: theme.Dark.AccentInfo,
			},
		},
		{
			name:  "dark neutral active",
			p:     theme.Dark,
			state: topbarControlNeutralActive,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: theme.Dark.BgActive},
				foreground: theme.Dark.TextPrimary,
			},
		},
		{
			name:  "light default",
			p:     theme.Light,
			state: topbarControlDefault,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: ui.Transparent},
				foreground: theme.Light.TextSecondary,
			},
		},
		{
			name:  "light hover",
			p:     theme.Light,
			state: topbarControlHover,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: theme.Light.BgHover},
				foreground: theme.Light.TextPrimary,
			},
		},
		{
			name:  "light accent",
			p:     theme.Light,
			state: topbarControlAccent,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: theme.Light.AccentInfoBg},
				foreground: theme.Light.AccentInfo,
			},
		},
		{
			name:  "light neutral active",
			p:     theme.Light,
			state: topbarControlNeutralActive,
			want: topbarControlStyle{
				surface:    topbarSurface{fill: theme.Light.BgActive},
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
		fill: theme.Dark.BgActive,
	})
	topbarTestRequireSurface(t, "light indicator", topbarViewIndicatorSurfaceFor(theme.Light, ui.Preferences{}), topbarSurface{
		fill: theme.Light.BgActive,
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
		{name: "more", tip: app.t("pane.more_actions"), size: dirPaneFeatureItemSize, role: ui.RoleMenuButton},
		{name: "search", tip: app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind)), size: dirPaneFeatureItemSize, role: ui.RoleButton},
		{name: "back", tip: app.t("pane.back"), size: 28, role: ui.RoleButton},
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
	newTab, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.new_tab"))
	if !ok {
		t.Fatal("expected new tab button in the sidebar")
	}
	if newTab.Bounds.H != 34 {
		t.Fatalf("sidebar new tab height = %v, want 34", newTab.Bounds.H)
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
	tab, ok := tt.AccessByRole(ui.RoleButton, tabTitle)
	if !ok {
		t.Fatalf("expected %q tab row in sidebar", tabTitle)
	}
	if tab.Bounds.H != 34 {
		t.Fatalf("sidebar tab row height = %v, want 34", tab.Bounds.H)
	}
	closeRect, ok := tt.Find(app.t("menu.close_tab"))
	if !ok {
		t.Fatal("expected sidebar tab close button")
	}
	if closeRect.W != topbarTabCloseSize || closeRect.H != topbarTabCloseSize {
		t.Fatalf("close button bounds = %v, want %vx%v", closeRect, topbarTabCloseSize, topbarTabCloseSize)
	}
}

func TestTopbarTabsStayPutAcrossHoverAndSelection(t *testing.T) {
	app, _, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.openNewTabInPane(app.activeDirPaneID)
	app.navigateTo(app.curTab(), provider.LocalHostID, dirB, "")

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	first, ok := tt.AccessByRole(ui.RoleButton, "alpha")
	if !ok {
		t.Fatal("expected first tab row in sidebar")
	}
	newTab, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.new_tab"))
	if !ok {
		t.Fatal("expected sidebar new tab button")
	}

	tt.Move(first.Bounds.X+first.Bounds.W/2, first.Bounds.Y+first.Bounds.H/2)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	hovered, ok := tt.AccessByRole(ui.RoleButton, "alpha")
	if !ok {
		t.Fatal("expected hovered first tab row")
	}
	afterHover, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.new_tab"))
	if !ok {
		t.Fatal("expected new tab button after hover")
	}
	if hovered.Bounds != first.Bounds || afterHover.Bounds != newTab.Bounds {
		t.Fatalf("hover changed sidebar layout: tab %v -> %v, new tab %v -> %v", first.Bounds, hovered.Bounds, newTab.Bounds, afterHover.Bounds)
	}

	tt.ClickAt(first.Bounds.X+first.Bounds.W/2, first.Bounds.Y+first.Bounds.H/2)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	selected, ok := tt.AccessByRole(ui.RoleButton, "alpha")
	if !ok {
		t.Fatal("expected selected first tab row")
	}
	afterSelect, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.new_tab"))
	if !ok {
		t.Fatal("expected new tab button after selection")
	}
	if selected.Bounds != first.Bounds || afterSelect.Bounds != newTab.Bounds {
		t.Fatalf("selection changed sidebar layout: tab %v -> %v, new tab %v -> %v", first.Bounds, selected.Bounds, newTab.Bounds, afterSelect.Bounds)
	}
}

func TestTopbarPreferenceFallbacks(t *testing.T) {
	// Flat topbar controls stay transparent at rest regardless of transparency preferences.
	reduced := topbarControlStyleFor(theme.Dark, ui.Preferences{ReduceTransparency: true}, topbarControlDefault)
	topbarTestRequireSurface(t, "reduced default control", reduced.surface, topbarSurface{})
	flat := topbarControlStyleFor(theme.Dark, ui.Preferences{ReduceTransparency: true}, topbarControlHover)
	topbarTestRequireSurface(t, "reduced hover control", flat.surface, topbarSurface{fill: theme.Dark.BgHover})

	// High contrast adds a flat border to non-default control states only.
	highDefault := topbarControlStyleFor(theme.Dark, ui.Preferences{HighContrast: true}, topbarControlDefault)
	topbarTestRequireSurface(t, "high contrast default control", highDefault.surface, topbarSurface{})
	highHover := topbarControlStyleFor(theme.Dark, ui.Preferences{HighContrast: true}, topbarControlHover)
	topbarTestRequireSurface(t, "high contrast hover control", highHover.surface, topbarSurface{
		fill:   theme.Dark.BgHover,
		border: theme.Dark.BorderDefault,
	})
	accent := topbarControlStyleFor(theme.Dark, ui.Preferences{HighContrast: true}, topbarControlAccent)
	topbarTestRequireSurface(t, "high contrast accent control", accent.surface, topbarSurface{
		fill:   theme.Dark.AccentInfoBg,
		border: theme.Dark.BorderDefault,
	})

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
		t.Fatal("Reduce Transparency should change the rendered window")
	}
	tt.SetPreferences(ui.Preferences{HighContrast: true})
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if imagesEqual(normal, tt.Image()) {
		t.Fatal("High Contrast should change the rendered window")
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

func TestBrowserTopBarBreadcrumbClickEditsPath(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.setSidebarOpen(false)
	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	tt.Frame()

	crumb, ok := tt.Find("alpha")
	if !ok {
		t.Fatal("expected active directory breadcrumb in the top bar")
	}
	tt.ClickAt(crumb.X+crumb.W/2, crumb.Y+crumb.H/2)
	tt.Frame()
	if !app.curTab().PathEditing {
		t.Fatal("clicking the active breadcrumb did not enter path editing")
	}
	if app.curTab().PathInput != dirA && !filepath.IsAbs(app.curTab().PathInput) {
		t.Fatalf("path input = %q, want current directory %q", app.curTab().PathInput, dirA)
	}
	app.cancelPathEdit(app.curTab())
	tt.Frame()
	if _, ok := tt.Find("alpha"); !ok {
		t.Fatal("expected breadcrumb to return after cancelling path edit")
	}
}

func TestSidebarTabRowsSwitchTabsAndNewTabOpensOnboarding(t *testing.T) {
	app, dirA, dirB, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.setSidebarOpen(true)
	second := app.openNewTabInPane(app.activeDirPaneID)
	app.navigateTo(second, provider.LocalHostID, dirB, "")

	tt := ui.NewTester(app.View, 1100, 700)
	tt.Frame()
	alpha, ok := tt.AccessByRole(ui.RoleButton, "alpha")
	if !ok {
		t.Fatal("expected alpha tab row in sidebar")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "beta"); !ok {
		t.Fatal("expected beta tab row in sidebar")
	}
	tt.ClickAt(alpha.Bounds.X+alpha.Bounds.W/2, alpha.Bounds.Y+alpha.Bounds.H/2)
	tt.Frame()
	if app.activeDirPane().ActiveIdx != 0 || app.curTab().Dir != dirA {
		t.Fatalf("clicking alpha sidebar row did not activate first tab, idx=%d dir=%q", app.activeDirPane().ActiveIdx, app.curTab().Dir)
	}

	newTabBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.new_tab"))
	if !ok {
		t.Fatal("expected New Tab button in sidebar")
	}
	tt.ClickAt(newTabBtn.Bounds.X+newTabBtn.Bounds.W/2, newTabBtn.Bounds.Y+newTabBtn.Bounds.H/2)
	tt.Frame()
	if tab := app.curTab(); tab == nil || !tab.Onboarding {
		t.Fatalf("clicking sidebar New Tab did not open Onboarding, got %+v", tab)
	}
}

func TestTopbarStaysOpaqueOverScrolledContent(t *testing.T) {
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

	// Sample the flat opaque topbar band before scrolling vs after scrolling grid items beneath it.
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
	if changed > 40 {
		t.Fatalf("flat opaque topbar should not reveal scrolled content, %d pixels changed in header band", changed)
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
	for _, label := range []string{app.t("sidebar.toggle_hide")} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing sidebar topbar button %q", label)
		}
		if info.Bounds.W != topbarControlSize || info.Bounds.H != topbarControlSize {
			t.Fatalf("%q bounds = %+v, want %vx%v", label, info.Bounds, topbarControlSize, topbarControlSize)
		}
	}
}

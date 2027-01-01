package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

// The feature bar's outer edges sit filePaneEdgeInset inside the pane,
// the same line the file rows start and end on, and its top/bottom
// padding is that same inset on top, with the bottom a third smaller.
func TestFeatureBarInsetsAlignWithFilePane(t *testing.T) {
	app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	app.SetChromePlatform("linux")
	app.setPreviewOpen(false)
	app.setSidebarOpen(true)

	const winW, winH = 1100, 720
	tt := ui.NewTester(app.View, winW, winH)
	tt.SetDark(false)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()

	list, ok := fileListBounds(tt)
	if !ok {
		t.Fatal("file list not found")
	}
	back, ok := tt.AccessByRole(ui.RoleButton, app.t("pane.back"))
	if !ok {
		t.Fatal("back button not found")
	}
	searchTip := app.tf("pane.find_directory_tip", app.ShortcutDisplay(shortcut.ActionFind))
	search, ok := tt.AccessByRole(ui.RoleButton, searchTip)
	if !ok {
		t.Fatal("search button not found")
	}

	// On Linux/Windows the trailing window controls (divider +
	// minimize/maximize/close) are the feature bar's rightmost
	// elements. They are plain boxes with a tooltip only, so they
	// do not appear in the access tree; derive the close button's
	// right edge from the search pill instead: bar gap, then the
	// divider's left margin + width + right margin, then three
	// 28 DIP buttons. The window-controls row gaps all three
	// children pairs (divider-to-minimize, then between buttons)
	// by 2, inside the bar's own gap of 6.
	const (
		winBtn         = 28.0
		winRowGap      = 2.0
		dividerW       = 1.0
		dividerMarginL = 2.0
		dividerMarginR = 6.0
	)
	winControlsW := float32(dividerMarginL + dividerW + dividerMarginR + 3*winBtn + 3*winRowGap)

	navLeft := back.Bounds.X
	searchRight := search.Bounds.X + search.Bounds.W + dirPaneFeatureGroupPad
	paneTop := list.Y
	pillTop := back.Bounds.Y - paneTop
	pillBottomPad := paneTop + dirPaneTabsHeaderHeight - (back.Bounds.Y + back.Bounds.H)
	const topbarGap = float32(2)
	closeRight := searchRight + topbarGap + winControlsW
	t.Logf("list=%+v navLeft=%.1f searchRight=%.1f closeRight=%.1f pillTop=%.1f pillBottomPad=%.1f",
		list, navLeft, searchRight, closeRight, pillTop, pillBottomPad)

	// The file-pane content column pads the list by filePaneEdgeInset
	// on the left, so list.X is already one inset inside the pane and
	// a row's outer left edge is list.X; rows end one inset before the
	// list's right edge. The pane spans to the window's right edge in
	// this scenario, so the bar's right edge mirrors that.
	const tol = 1.5
	if d := navLeft - list.X; d < -tol || d > tol {
		t.Fatalf("left edge: nav pill left %.1f, want %.1f (list left, one inset inside the pane)", navLeft, list.X)
	}
	// Rows end one inset before the list's right edge; the pane spans
	// from the window's left + sidebar to its right edge, so the
	// close button's right edge must sit one inset inside that.
	wantRight := list.X + list.W - filePaneEdgeInset
	if d := closeRight - wantRight; d < -tol || d > tol {
		t.Fatalf("right edge: close right %.1f, want %.1f (list right minus inset)", closeRight, wantRight)
	}
	// Flat nav buttons sit centered in the top bar's 30 DIP control row.
	centering := (topbarControlSize - back.Bounds.H) / 2
	if d := pillTop - (dirPaneFeatureInset + centering); d < -tol || d > tol {
		t.Fatalf("top pad: nav top %.1f, want %.1f", pillTop, dirPaneFeatureInset+centering)
	}
	if d := pillBottomPad - (dirPaneFeatureBottomPad + centering); d < -tol || d > tol {
		t.Fatalf("bottom pad: %.1f, want %.1f (header %.1f)", pillBottomPad, dirPaneFeatureBottomPad+centering, dirPaneTabsHeaderHeight)
	}
	// Bottom is a third smaller than the other sides: 14 * 2/3.
	if want := filePaneEdgeInset * 2 / 3; dirPaneFeatureBottomPad != want {
		t.Fatalf("bottom pad constant %.2f, want %.2f (inset * 2/3)", dirPaneFeatureBottomPad, want)
	}
	if dirPaneFeatureInset != filePaneEdgeInset {
		t.Fatalf("feature inset %.1f != file pane edge inset %.1f", dirPaneFeatureInset, filePaneEdgeInset)
	}
}

func TestTopbarLeadingControlsCenterAlignWithFeatureBar(t *testing.T) {
	centerY := func(b ui.Rect) float32 { return b.Y + b.H/2 }
	const tol = 1.0

	checkAligned := func(t *testing.T, label string, a, b ui.Rect) {
		t.Helper()
		ca, cb := centerY(a), centerY(b)
		if d := ca - cb; d < -tol || d > tol {
			t.Fatalf("%s center Y %.2f != feature bar center Y %.2f (bounds %+v vs %+v)", label, ca, cb, a, b)
		}
	}

	t.Run("sidebar_open", func(t *testing.T) {
		app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
		app.SetChromePlatform("darwin")
		app.setPreviewOpen(false)
		app.setSidebarOpen(true)

		tt := ui.NewTester(app.View, 1100, 720)
		tt.SetDark(false)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()

		back, ok := tt.AccessByRole(ui.RoleButton, app.t("pane.back"))
		if !ok {
			t.Fatal("back button not found")
		}
		if app.trafficLightsBounds.W <= 0 || app.sidebarToggleBounds.W <= 0 {
			t.Fatalf("expected non-empty leading bounds, got traffic=%+v toggle=%+v",
				app.trafficLightsBounds, app.sidebarToggleBounds)
		}

		// Sidebar chrome sits in the outer shell while the feature bar lives
		// inside the inset content panel; leading sidebar controls share one
		// center line with each other.
		checkAligned(t, "sidebar toggle", app.sidebarToggleBounds, app.trafficLightsBounds)
		if back.Bounds.Y <= app.sidebarToggleBounds.Y {
			t.Fatalf("content topbar (%+v) should sit below the inset content panel edge, sidebar toggle %+v",
				back.Bounds, app.sidebarToggleBounds)
		}
	})

	t.Run("sidebar_collapsed", func(t *testing.T) {
		app, _, _, _ := newDirSplitTestApp(t, i18n.LangEN)
		app.SetChromePlatform("darwin")
		app.setPreviewOpen(false)
		app.setSidebarOpen(false)
		app.sidebarOpenProgress = 0

		tt := ui.NewTester(app.View, 1100, 720)
		tt.SetDark(false)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()

		back, ok := tt.AccessByRole(ui.RoleButton, app.t("pane.back"))
		if !ok {
			t.Fatal("back button not found")
		}
		if app.trafficLightsBounds.W <= 0 || app.sidebarToggleBounds.W <= 0 {
			t.Fatalf("expected non-empty collapsed leading bounds, got traffic=%+v toggle=%+v",
				app.trafficLightsBounds, app.sidebarToggleBounds)
		}

		checkAligned(t, "traffic lights", app.trafficLightsBounds, back.Bounds)
		checkAligned(t, "sidebar show", app.sidebarToggleBounds, back.Bounds)
	})
}

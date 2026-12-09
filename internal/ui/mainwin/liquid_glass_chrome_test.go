package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func TestDirectoryHeaderInsetStates(t *testing.T) {
	a := &App{}
	base := dirTopBarHeight + dirBreadcrumbTopInset + dirBreadcrumbHeight
	filter := dirHeaderGap + dirFilterHeight
	column := dirHeaderGap + dirColumnHeaderHeight
	recentTabs := dirHeaderGap + dirRecentTabsHeight

	cases := []struct {
		name string
		tab  Tab
		want float32
	}{
		{name: "list", tab: Tab{ViewMode: ViewList}, want: base + column},
		{name: "tree", tab: Tab{ViewMode: ViewTree}, want: base + column},
		{name: "grid", tab: Tab{ViewMode: ViewGrid}, want: base},
		{name: "search", tab: Tab{ViewMode: ViewList, SearchOpen: true}, want: base + filter + column},
		{name: "category", tab: Tab{ViewMode: ViewList, CategoryID: "tag:work"}, want: base + filter + column},
		{name: "recent", tab: Tab{ViewMode: ViewList, CategoryID: recentCategoryID}, want: base + filter + recentTabs + column},
		{name: "recent grid", tab: Tab{ViewMode: ViewGrid, CategoryID: recentCategoryID}, want: base + filter + recentTabs},
		{name: "permission", tab: Tab{ViewMode: ViewList, DirAccess: &dirAccessIssue{}}, want: base},
		{name: "error", tab: Tab{ViewMode: ViewList, ErrMsg: "boom"}, want: base},
	}
	for _, tc := range cases {
		if got := a.directoryHeaderInset(&tc.tab); got != tc.want {
			t.Fatalf("%s: header inset %v, want %v", tc.name, got, tc.want)
		}
	}
	if a.showsDirectoryColumnHeader(&Tab{ViewMode: ViewGrid}) {
		t.Fatal("grid mode must not show a column header")
	}
	if a.showsDirectoryColumnHeader(&Tab{ViewMode: ViewList, ErrMsg: "boom"}) {
		t.Fatal("error state must not show a column header")
	}
}

func TestFileContentScrollsUnderFloatingHeader(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()
	for i := 0; i < 60; i++ {
		name := filepath.Join(root, fmt.Sprintf("scroll-%02d.txt", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, root, "")

	tt := ui.NewTester(app.View, 1200, 720)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)

	for _, mode := range []ViewMode{ViewList, ViewGrid, ViewTree} {
		app.SetViewMode(mode)
		tt.Frame()
		tt.Advance(160 * time.Millisecond)
		inset := app.directoryHeaderInset(app.curTab())
		if inset <= dirTopBarHeight {
			t.Fatalf("%v: expected content inset below the floating header, got %v", mode, inset)
		}
		content, ok := fileContentBounds(tt)
		if !ok {
			t.Fatalf("%v: file content is not in the accessibility tree", mode)
		}
		firstY, ok := entryTextY(tt, "scroll-")
		if !ok {
			t.Fatalf("%v: no entry text found", mode)
		}
		if firstY < inset-1 {
			t.Fatalf("%v: first entry starts at %.1f, inside the %.1f header inset", mode, firstY, inset)
		}
		tt.Scroll(content.X+content.W/2, content.Y+content.H*0.7, 0, 500)
		tt.Frame()
		if y, ok := entryTextY(tt, "scroll-"); !ok || y >= inset {
			t.Fatalf("%v: scrolled entries should pass under the floating header, first y=%.1f inset=%.1f", mode, y, inset)
		}
	}
}

func TestLiquidGlassChromeAccessibilityPreferences(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.setSidebarOpen(true)

	const winW, winH = 1100, 720
	tt := ui.NewTester(app.View, winW, winH)
	tt.Frame()
	normal := cloneImage(tt.Image())

	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Frame()
	opaque := cloneImage(tt.Image())
	if imagesEqual(normal, opaque) {
		t.Fatal("Reduce Transparency should replace glass surfaces")
	}
	// Sample the card's empty left gutter. Platform-specific sidebar content
	// (traffic lights, iCloud/tag sections) otherwise shifts rows into any
	// fixed interior point.
	got := pixelAt(tt, winW, sidebarCardInset+3, 300)
	want := app.palette.BgSidebar
	if got.R != want.R || got.G != want.G || got.B != want.B {
		t.Fatalf("sidebar should be the opaque theme surface with Reduce Transparency: got %v want %v", got, want)
	}

	tt.SetPreferences(ui.Preferences{HighContrast: true})
	tt.Frame()
	high := cloneImage(tt.Image())
	if imagesEqual(normal, high) {
		t.Fatal("Increase Contrast should make the glass rims more prominent")
	}
}

func TestFloatingHeaderInsetWithPreviewAndSplit(t *testing.T) {
	app, root, cleanup := newTestAppForPreview(t)
	defer cleanup()
	if err := os.WriteFile(filepath.Join(root, "header-inset-only.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, root, "")
	app.setPreviewOpen(true)

	tt := ui.NewTester(app.View, 1320, 760)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	check := func(label string) {
		t.Helper()
		inset := app.directoryHeaderInset(app.curTab())
		if _, ok := fileContentBounds(tt); !ok {
			t.Fatalf("%s: file content is not in the accessibility tree", label)
		}
		if y, ok := entryTextY(tt, "header-inset-only"); !ok || y < inset-1 {
			t.Fatalf("%s: first entry y=%.1f, want at or below the %.1f header inset", label, y, inset)
		}
	}
	check("preview")

	app.splitDirTab(app.activeDirPaneID, 0, SplitHorizontal)
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	check("split")
}

func fileContentBounds(tt *ui.Tester) (ui.Rect, bool) {
	var found ui.Rect
	ok := false
	for _, info := range tt.AccessAll() {
		switch info.Role {
		case ui.RoleList, ui.RoleGrid, ui.RoleTree:
		default:
			continue
		}
		if info.Bounds.W < 200 || info.Bounds.H < 80 {
			continue
		}
		if !ok || info.Bounds.W*info.Bounds.H > found.W*found.H {
			found = info.Bounds
			ok = true
		}
	}
	return found, ok
}

func entryTextY(tt *ui.Tester, prefix string) (float32, bool) {
	y := float32(-1)
	ok := false
	for _, info := range tt.AccessAll() {
		if !strings.HasPrefix(info.Name, prefix) || info.Bounds.H <= 0 {
			continue
		}
		if !ok || info.Bounds.Y < y {
			y = info.Bounds.Y
			ok = true
		}
	}
	return y, ok
}

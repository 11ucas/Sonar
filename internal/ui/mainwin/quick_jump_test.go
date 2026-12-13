package mainwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/egoist/mygo/ui"
)

func TestQuickJumpScopeTabAndCopy(t *testing.T) {
	app, dir, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatal("expected Quick Jump to open")
	}

	tt.Type("a")
	tt.Frame()
	if app.quickScanDir != "" {
		t.Fatalf("expected global search by default, got %q", app.quickScanDir)
	}
	if !tt.HasText(app.t("quick.tab_scope_subdir")) {
		t.Fatal("expected the subdirectory Tab hint")
	}
	if !tt.HasText(app.tf("quick.hits", len(app.quickHits))) {
		t.Fatal("expected the result count to remain visible")
	}
	for _, old := range []string{
		"BEST MATCHES · FRECENCY",
		"Some results may be missing. Narrow the search to try again.",
		"Search this folder and subfolders",
	} {
		if tt.HasText(old) {
			t.Fatalf("retired Quick Jump copy is still visible: %q", old)
		}
	}

	app.quickStatus = search.Partial
	tt.Frame()
	if tt.HasText("Some results may be missing. Narrow the search to try again.") {
		t.Fatal("partial search status must not render warning copy")
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if app.quickScanDir != dir {
		t.Fatalf("expected Tab to search %q, got %q", dir, app.quickScanDir)
	}
	if !tt.HasText(app.t("quick.tab_scope_global")) {
		t.Fatal("expected the global Tab hint after switching scope")
	}

	tt.Type("b")
	tt.Frame()
	if app.quickScanDir != dir {
		t.Fatalf("typing reset the directory scope to %q", app.quickScanDir)
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if app.quickScanDir != "" {
		t.Fatalf("expected Tab to return to global search, got %q", app.quickScanDir)
	}
	if !tt.HasText(app.t("quick.tab_scope_subdir")) {
		t.Fatal("expected the subdirectory Tab hint after returning to global search")
	}
}

func TestQuickJumpScopeTabHiddenForNonDirectoryModes(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.quickOpen = true
	app.quickQuery = "#Work"
	app.quickPendingQ = "#Work"
	tt.Frame()

	if tt.HasText(app.t("quick.tab_scope_subdir")) || tt.HasText(app.t("quick.tab_scope_global")) {
		t.Fatal("tag searches must not show the directory scope Tab hint")
	}
	if app.quickScanDir != "" {
		t.Fatalf("tag searches must stay global, got scope %q", app.quickScanDir)
	}
}

func TestSidebarFooterLiquidGlassIconPlacementAndClick(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	quickBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.quick_jump"))
	if !ok {
		t.Fatal("expected Quick Jump icon button in sidebar footer")
	}
	settingsBtn, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.settings"))
	if !ok {
		t.Fatal("expected Settings icon button in sidebar footer")
	}
	// Both icons must sit at the bottom of the sidebar, with Quick Jump on the left and Settings on the right.
	if quickBtn.Bounds.Y < 700 || settingsBtn.Bounds.Y < 700 {
		t.Fatalf("expected both footer buttons near bottom of 800px window, got quick=%v settings=%v", quickBtn.Bounds, settingsBtn.Bounds)
	}
	if quickBtn.Bounds.X >= settingsBtn.Bounds.X {
		t.Fatalf("expected Quick Jump button to the left of Settings button, got quick.X=%.1f settings.X=%.1f", quickBtn.Bounds.X, settingsBtn.Bounds.X)
	}
	if settingsBtn.Bounds.X+settingsBtn.Bounds.W > app.sidebarWidth+2 {
		t.Fatalf("expected Settings button inside sidebar width %.1f, got %v", app.sidebarWidth, settingsBtn.Bounds)
	}

	// Clicking bottom-left Quick Jump icon opens the Global Search modal.
	if err := tt.Click(app.t("sidebar.quick_jump")); err != nil {
		t.Fatalf("click Quick Jump icon: %v", err)
	}
	tt.Frame()
	if !app.quickOpen {
		t.Fatal("expected clicking bottom-left Quick Jump icon to open Global Search")
	}
}

func TestQuickJumpStructuredSections2DNavigationAndActivation(t *testing.T) {
	app, dir, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.chromePlatform = "darwin"

	// Create real local media, app bundle, and regular files so stat & activation succeed.
	img1 := filepath.Join(dir, "sunset.png")
	vid1 := filepath.Join(dir, "demo.mp4")
	app1 := filepath.Join(dir, "Safari.app")
	app2 := filepath.Join(dir, "Slack.app")
	doc1 := filepath.Join(dir, "notes.txt")
	doc2 := filepath.Join(dir, "readme.md")

	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.RGBA{R: 255, G: 120, B: 40, A: 255})
	_ = png.Encode(&pngBuf, img)

	for _, f := range []string{img1, vid1, doc1, doc2} {
		data := []byte("content")
		if f == img1 {
			data = pngBuf.Bytes()
		}
		if err := os.WriteFile(f, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, aDir := range []string{app1, app2} {
		if err := os.MkdirAll(filepath.Join(aDir, "Contents"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Inject deterministic video thumbnail loader and verify it decodes & caches.
	videoLoaded := 0
	app.thumbs.SetVideoThumbLoader(func(path string, maxSide int) ([]byte, error) {
		videoLoaded++
		return pngBuf.Bytes(), nil
	})

	var launched []string
	app.openPathFn = func(p string) error {
		launched = append(launched, p)
		return nil
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	app.quickOpen = true
	app.quickQuery = "s"
	app.quickResultsQ = "s"
	app.quickPendingQ = "s"
	app.quickResultsValid = true
	app.applyCategorizedQuickHits(
		[]search.Hit{
			{HostID: provider.LocalHostID, Path: img1, DisplayPath: img1, Name: "sunset.png", Category: search.CategoryMedia, MediaKind: search.MediaImage},
			{HostID: provider.LocalHostID, Path: vid1, DisplayPath: vid1, Name: "demo.mp4", Category: search.CategoryMedia, MediaKind: search.MediaVideo},
		},
		[]search.Hit{
			{HostID: provider.LocalHostID, Path: app1, DisplayPath: app1, Name: "Safari.app", DisplayName: "Safari", IsDir: true, Category: search.CategoryApp},
			{HostID: provider.LocalHostID, Path: app2, DisplayPath: app2, Name: "Slack.app", DisplayName: "Slack", IsDir: true, Category: search.CategoryApp},
		},
		[]search.Hit{
			{HostID: provider.LocalHostID, Path: doc1, DisplayPath: doc1, Name: "notes.txt", Category: search.CategoryOther},
			{HostID: provider.LocalHostID, Path: doc2, DisplayPath: doc2, Name: "readme.md", Category: search.CategoryOther},
		},
	)
	app.resetQuickSelection()
	tt.Frame()

	// All 3 section headers and video thumbnail loader should be active.
	for _, hdr := range []string{app.t("quick.section_media"), app.t("quick.section_apps"), app.t("quick.section_other")} {
		if !tt.HasText(hdr) {
			t.Fatalf("expected section header %q to be visible", hdr)
		}
	}
	if videoLoaded == 0 {
		t.Fatal("expected video thumbnail loader to be invoked for video card")
	}

	// Initially Media[0] is selected -> footer shows Media preview hint.
	if app.quickSection != quickSectionMedia || app.quickMediaSel != 0 {
		t.Fatalf("expected Media[0] selected initially, got sec=%v idx=%d", app.quickSection, app.quickMediaSel)
	}
	if !tt.HasText(app.t("quick.hint_preview")) {
		t.Fatalf("expected dynamic Media footer hint %q", app.t("quick.hint_preview"))
	}

	// KeyRight moves horizontally to Media[1].
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if app.quickSection != quickSectionMedia || app.quickMediaSel != 1 {
		t.Fatalf("expected Right arrow to select Media[1], got sec=%v idx=%d", app.quickSection, app.quickMediaSel)
	}

	// KeyDown moves from Media row to Apps row -> footer switches to Launch App hint.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if app.quickSection != quickSectionApps || app.quickAppSel != 0 {
		t.Fatalf("expected Down arrow to move to Apps[0], got sec=%v idx=%d", app.quickSection, app.quickAppSel)
	}
	if !tt.HasText(app.t("quick.hint_launch")) {
		t.Fatalf("expected dynamic App footer hint %q", app.t("quick.hint_launch"))
	}

	// KeyRight moves horizontally to Apps[1] ("Slack").
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if app.quickSection != quickSectionApps || app.quickAppSel != 1 {
		t.Fatalf("expected Right arrow to select Apps[1], got sec=%v idx=%d", app.quickSection, app.quickAppSel)
	}

	// KeyDown moves from Apps row to Other list [0], then [1].
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if app.quickSection != quickSectionOther || app.quickOtherSel != 0 {
		t.Fatalf("expected Down arrow to move to Other[0], got sec=%v idx=%d", app.quickSection, app.quickOtherSel)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if app.quickSection != quickSectionOther || app.quickOtherSel != 1 {
		t.Fatalf("expected second Down arrow to move to Other[1], got sec=%v idx=%d", app.quickSection, app.quickOtherSel)
	}

	// Navigate back up to Apps[1] ("Slack") and press Enter -> directly launches app!
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if app.quickSection != quickSectionApps || app.quickAppSel != 1 {
		t.Fatalf("expected Up arrows to return to Apps[1], got sec=%v idx=%d", app.quickSection, app.quickAppSel)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.quickOpen {
		t.Fatal("expected Enter on App card to close Quick Jump")
	}
	if len(launched) != 1 || launched[0] != app2 {
		t.Fatalf("expected Enter on App card to launch %q directly, got launched=%v", app2, launched)
	}

	// Re-open with Media[0] selected and press Enter -> navigates & opens Preview pane!
	app.quickOpen = true
	app.quickQuery = "s"
	app.quickResultsQ = "s"
	app.quickPendingQ = "s"
	app.quickResultsValid = true
	app.selectQuickItem(quickSectionMedia, 0)
	app.curTab().ShowPreview = false
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.quickOpen {
		t.Fatal("expected Enter on Media card to close Quick Jump")
	}
	if !app.curTab().ShowPreview {
		t.Fatal("expected Enter on Media card to open Preview pane automatically")
	}

	// Empty-section auto-collapse: only Other hits -> Media & Apps headers must not appear.
	app.quickOpen = true
	app.quickQuery = "notes"
	app.quickResultsQ = "notes"
	app.quickPendingQ = "notes"
	app.quickResultsValid = true
	app.applyCategorizedQuickHits(nil, nil, []search.Hit{
		{HostID: provider.LocalHostID, Path: doc1, DisplayPath: doc1, Name: "notes.txt", Category: search.CategoryOther},
	})
	app.resetQuickSelection()
	tt.Frame()
	if tt.HasText(app.t("quick.section_media")) || tt.HasText(app.t("quick.section_apps")) {
		t.Fatal("expected empty Media and Apps sections to collapse automatically")
	}
	if !tt.HasText(app.t("quick.section_other")) {
		t.Fatal("expected non-empty Other section header to remain visible")
	}
}

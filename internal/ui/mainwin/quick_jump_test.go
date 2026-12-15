package mainwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestQuickJumpStructuredSections2DNavigationAndActivation(t *testing.T) {
	app, dir, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.chromePlatform = "darwin"

	// Create real local media, app bundle, and regular files so stat & activation succeed.
	// Keep app bundles in a separate temp dir so they don't appear in the workspace file list behind the modal.
	appDir := t.TempDir()
	img1 := filepath.Join(dir, "sunset.png")
	vid1 := filepath.Join(dir, "demo.mp4")
	app1 := filepath.Join(appDir, "Safari.app")
	app2 := filepath.Join(appDir, "Slack.app")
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
	mediaHits := []search.Hit{
		{HostID: provider.LocalHostID, Path: img1, DisplayPath: img1, Name: "sunset.png", Category: search.CategoryMedia, MediaKind: search.MediaImage},
		{HostID: provider.LocalHostID, Path: vid1, DisplayPath: vid1, Name: "demo.mp4", Category: search.CategoryMedia, MediaKind: search.MediaVideo},
	}
	appHits := []search.Hit{
		{HostID: provider.LocalHostID, Path: app1, DisplayPath: app1, Name: "Safari.app", DisplayName: "Safari", IsDir: true, Category: search.CategoryApp},
		{HostID: provider.LocalHostID, Path: app2, DisplayPath: app2, Name: "Slack.app", DisplayName: "Slack", IsDir: true, Category: search.CategoryApp},
	}
	otherHits := []search.Hit{
		{HostID: provider.LocalHostID, Path: doc1, DisplayPath: doc1, Name: "notes.txt", Category: search.CategoryOther},
		{HostID: provider.LocalHostID, Path: doc2, DisplayPath: doc2, Name: "readme.md", Category: search.CategoryOther},
	}
	app.applyCategorizedQuickHits(mediaHits, appHits, otherHits)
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
	app.applyCategorizedQuickHits(mediaHits, appHits, otherHits)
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

	// Empty-section auto-collapse: only Other hits -> Media & Apps sections must not render.
	// Collapse the sidebar and settle its animation so macOS's "Applications" favorite
	// doesn't produce a false positive against the modal's "Applications" section title.
	app.setSidebarOpen(false)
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
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tt.HasText(app.t("quick.section_media")) || tt.HasText(app.t("quick.section_apps")) || tt.HasText("Safari") || tt.HasText("Slack") {
		t.Fatalf("expected empty Media and Apps sections to collapse automatically (media=%v apps=%v safari=%v slack=%v)",
			tt.HasText(app.t("quick.section_media")), tt.HasText(app.t("quick.section_apps")), tt.HasText("Safari"), tt.HasText("Slack"))
	}
	if !tt.HasText(app.t("quick.section_other")) {
		t.Fatal("expected non-empty Other section header to remain visible")
	}
}

func TestRenderQuickJumpRedesignSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_QUICKJUMP_SHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_QUICKJUMP_SHOT_DIR to render Quick Jump redesign screenshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	app, dir, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.chromePlatform = "darwin"
	app.SetLanguage("zh-CN")
	app.SetThemeMode("dark")

	// Prepare realistic media, apps, and regular files for visual inspection.
	rootDir, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	shotsDir := filepath.Join(rootDir, "docs", "screenshots")
	sampleImgs := []struct {
		name string
		src  string
	}{
		{"main-dark.png", filepath.Join(shotsDir, "main-dark.png")},
		{"image-gallery.png", filepath.Join(shotsDir, "image-gallery-dark.png")},
		{"grid-view.png", filepath.Join(shotsDir, "grid-view-dark.png")},
		{"tree-mode.png", filepath.Join(shotsDir, "tree-mode-dark.png")},
		{"light-split.png", filepath.Join(shotsDir, "main-light-split.png")},
	}

	makeColoredIconPNG := func(c1, c2 color.RGBA) []byte {
		const sz = 96
		im := image.NewRGBA(image.Rect(0, 0, sz, sz))
		for y := 0; y < sz; y++ {
			for x := 0; x < sz; x++ {
				dx := float64(x - sz/2)
				dy := float64(y - sz/2)
				// Rounded squircle icon look
				ax, ay := dx, dy
				if ax < 0 {
					ax = -ax
				}
				if ay < 0 {
					ay = -ay
				}
				r := 44.0
				corner := 16.0
				in := true
				if ax > r || ay > r {
					in = false
				} else if ax > r-corner && ay > r-corner {
					cx := ax - (r - corner)
					cy := ay - (r - corner)
					if cx*cx+cy*cy > corner*corner {
						in = false
					}
				}
				if !in {
					continue
				}
				tVal := float64(y) / float64(sz)
				rr := uint8(float64(c1.R)*(1-tVal) + float64(c2.R)*tVal)
				gg := uint8(float64(c1.G)*(1-tVal) + float64(c2.G)*tVal)
				bb := uint8(float64(c1.B)*(1-tVal) + float64(c2.B)*tVal)
				// Inner subtle glyph bar
				if ax < 22 && ay < 22 && (ax+ay < 26) {
					rr = uint8(min(255, int(rr)+48))
					gg = uint8(min(255, int(gg)+48))
					bb = uint8(min(255, int(bb)+48))
				}
				im.Set(x, y, color.RGBA{R: rr, G: gg, B: bb, A: 255})
			}
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, im)
		return buf.Bytes()
	}

	appDefs := []struct {
		file, title string
		c1, c2      color.RGBA
	}{
		{"Safari.app", "Safari", color.RGBA{56, 189, 248, 255}, color.RGBA{37, 99, 235, 255}},
		{"Figma.app", "Figma", color.RGBA{168, 85, 247, 255}, color.RGBA{236, 72, 153, 255}},
		{"Visual Studio Code.app", "VS Code", color.RGBA{14, 165, 233, 255}, color.RGBA{29, 78, 216, 255}},
		{"Slack.app", "Slack", color.RGBA{74, 21, 75, 255}, color.RGBA{224, 30, 90, 255}},
		{"Terminal.app", "终端", color.RGBA{51, 65, 85, 255}, color.RGBA{15, 23, 42, 255}},
		{"Notes.app", "备忘录", color.RGBA{250, 204, 21, 255}, color.RGBA{234, 179, 8, 255}},
		{"Music.app", "音乐", color.RGBA{251, 113, 133, 255}, color.RGBA{225, 29, 72, 255}},
		{"Calendar.app", "日历", color.RGBA{248, 113, 113, 255}, color.RGBA{185, 28, 28, 255}},
	}
	iconBytes := make(map[string][]byte, len(appDefs))
	var appHits []search.Hit
	for _, ad := range appDefs {
		p := filepath.Join(dir, ad.file)
		_ = os.MkdirAll(filepath.Join(p, "Contents"), 0o755)
		iconBytes[p] = makeColoredIconPNG(ad.c1, ad.c2)
		appHits = append(appHits, search.Hit{
			HostID:      provider.LocalHostID,
			Path:        p,
			DisplayPath: "/Applications/" + ad.file,
			Name:        ad.file,
			DisplayName: ad.title,
			IsDir:       true,
			Category:    search.CategoryApp,
		})
	}
	app.thumbs.SetFileIconLoader(func(path string, size int) ([]byte, error) {
		if b, ok := iconBytes[path]; ok {
			return b, nil
		}
		return nil, os.ErrNotExist
	})

	// Build media hits (images + videos with thumbnails).
	var mediaHits []search.Hit
	videoFrameBytes := makeColoredIconPNG(color.RGBA{30, 41, 59, 255}, color.RGBA{99, 102, 241, 255})
	if raw, err := os.ReadFile(filepath.Join(shotsDir, "preview-split", "split-right-dark.png")); err == nil {
		videoFrameBytes = raw
	}
	app.thumbs.SetVideoThumbLoader(func(path string, maxSide int) ([]byte, error) {
		return videoFrameBytes, nil
	})

	for idx, si := range sampleImgs {
		p := si.src
		if _, err := os.Stat(p); err != nil {
			p = filepath.Join(dir, si.name)
			_ = os.WriteFile(p, makeColoredIconPNG(color.RGBA{59, 130, 246, 255}, color.RGBA{16, 185, 129, 255}), 0o644)
		}
		mediaHits = append(mediaHits, search.Hit{
			HostID:      provider.LocalHostID,
			Path:        p,
			DisplayPath: "~/Pictures/Sonar/" + si.name,
			Name:        si.name,
			Category:    search.CategoryMedia,
			MediaKind:   search.MediaImage,
		})
		if idx == 1 || idx == 3 {
			vp := filepath.Join(dir, "demo-walkthrough-"+si.name+".mp4")
			_ = os.WriteFile(vp, []byte("video"), 0o644)
			mediaHits = append(mediaHits, search.Hit{
				HostID:      provider.LocalHostID,
				Path:        vp,
				DisplayPath: "~/Movies/Sonar/demo-walkthrough.mp4",
				Name:        "demo-walkthrough.mp4",
				Category:    search.CategoryMedia,
				MediaKind:   search.MediaVideo,
			})
		}
	}

	otherHits := []search.Hit{
		{
			HostID:       provider.LocalHostID,
			Path:         filepath.Join(rootDir, "internal/ui/mainwin/quick_jump.go"),
			DisplayPath:  "~/projects/Sonar/internal/ui/mainwin/quick_jump.go",
			Name:         "quick_jump.go",
			Category:     search.CategoryOther,
			NativeTags:   []provider.NativeTag{{Name: "Liquid Glass", Color: 4}},
			MatchIndices: []int{37, 38, 39, 40, 41},
		},
		{
			HostID:       provider.LocalHostID,
			Path:         filepath.Join(rootDir, "internal/search/apps.go"),
			DisplayPath:  "~/projects/Sonar/internal/search/apps.go",
			Name:         "apps.go",
			Category:     search.CategoryOther,
			NativeTags:   []provider.NativeTag{{Name: "Search", Color: 2}},
			MatchIndices: []int{26, 27, 28, 29, 30, 31},
		},
		{
			HostID:       provider.LocalHostID,
			Path:         filepath.Join(rootDir, "docs/ui-design.md"),
			DisplayPath:  "~/projects/Sonar/docs/ui-design.md",
			Name:         "ui-design.md",
			Category:     search.CategoryOther,
			MatchIndices: []int{22, 23, 25, 26, 27, 28, 29, 30},
		},
		{
			HostID:      provider.LocalHostID,
			Path:        filepath.Join(rootDir, "internal/ui/mainwin"),
			DisplayPath: "~/projects/Sonar/internal/ui/mainwin",
			Name:        "mainwin",
			IsDir:       true,
			Category:    search.CategoryOther,
		},
	}

	// Navigate to a realistic directory behind the modal so Liquid Glass refraction shows real workspace content!
	app.navigateTo(app.curTab(), provider.LocalHostID, filepath.Join(rootDir, "internal", "ui", "mainwin"), "")
	tt := ui.NewTester(app.View, 1280, 800)
	save := func(name string) {
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Global Search 3-section Liquid Glass modal (dark, zh-CN, Media selected, no blue underline)
	app.quickOpen = true
	app.quickQuery = "quick"
	app.quickResultsQ = "quick"
	app.quickPendingQ = "quick"
	app.quickResultsValid = true
	app.applyCategorizedQuickHits(mediaHits, appHits, otherHits)
	app.resetQuickSelection()
	save("01-global-search-dark-media.png")

	// 2. Global Search with App card selected (dark, zh-CN, dynamic footer hints for App Launch)
	app.selectQuickItem(quickSectionApps, 1)
	save("02-global-search-dark-app.png")

	// 3. Global Search 3-section Liquid Glass modal (light, zh-CN)
	app.SetThemeMode("light")
	app.selectQuickItem(quickSectionMedia, 0)
	save("03-global-search-light.png")
}

func TestQuickJumpClearsStateOnHide(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	docPath := filepath.Join(tmp, "alpha_note.txt")
	if err := os.WriteFile(docPath, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(app.View, 1080, 760)
	tt.Frame()

	populateAndDirtyQuickJump := func() {
		tt.Key(ui.Cmd, ui.KeyK)
		tt.Frame()
		if !app.quickOpen {
			t.Fatal("expected Cmd+K to open Quick-Jump")
		}
		app.quickQuery = "alpha"
		app.quickPendingQ = "alpha"
		app.quickResultsQ = "alpha"
		app.quickResultsValid = true
		app.quickScanDir = tmp
		app.quickStatus = search.Partial
		app.quickInputEditing = true
		app.quickBodyScroll.Y = 48
		app.applyCategorizedQuickHits(nil, nil, []search.Hit{
			{HostID: provider.LocalHostID, Path: docPath, DisplayPath: docPath, Name: "alpha_note.txt", Category: search.CategoryOther},
		})
		app.selectQuickItem(quickSectionOther, 0)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
	}

	assertQuickJumpReset := func(how string) {
		t.Helper()
		if app.quickOpen {
			t.Fatalf("%s: expected quickOpen to be false", how)
		}
		if app.quickQuery != "" || app.quickPendingQ != "" || app.quickResultsQ != "" || app.quickResultsValid {
			t.Fatalf("%s: expected query/results cleared, got query=%q pending=%q resultsQ=%q valid=%v",
				how, app.quickQuery, app.quickPendingQ, app.quickResultsQ, app.quickResultsValid)
		}
		if len(app.quickHits) != 0 || len(app.quickMediaHits) != 0 || len(app.quickAppHits) != 0 || len(app.quickOtherHits) != 0 {
			t.Fatalf("%s: expected hits cleared, got hits=%d media=%d apps=%d other=%d",
				how, len(app.quickHits), len(app.quickMediaHits), len(app.quickAppHits), len(app.quickOtherHits))
		}
		if app.quickScanDir != "" || app.quickStatus != "" || app.quickInputEditing || app.quickBodyScroll.Y != 0 {
			t.Fatalf("%s: expected scope/status/scroll reset, got scanDir=%q status=%q editing=%v scrollY=%v",
				how, app.quickScanDir, app.quickStatus, app.quickInputEditing, app.quickBodyScroll.Y)
		}
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
	}

	// 1. Escape key
	populateAndDirtyQuickJump()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	assertQuickJumpReset("Escape")

	// 2. Backdrop click (top-left corner outside centered modal)
	populateAndDirtyQuickJump()
	tt.ClickAt(8, 8)
	tt.Frame()
	assertQuickJumpReset("Backdrop click")

	// 3. Cmd+K toggle close
	populateAndDirtyQuickJump()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	assertQuickJumpReset("Cmd+K toggle")

	// 4. Re-opening starts in initial empty state
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen || app.quickQuery != "" || app.quickScanDir != "" || app.quickSelected != 0 {
		t.Fatalf("expected reopened Quick-Jump in initial state, open=%v query=%q scanDir=%q sel=%d",
			app.quickOpen, app.quickQuery, app.quickScanDir, app.quickSelected)
	}
}

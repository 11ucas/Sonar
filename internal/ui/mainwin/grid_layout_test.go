package mainwin

import (
	"context"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/egoist/mygo/ui"
)

func waitGridCount(t *testing.T, app *App, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, ok := app.gridCounts.Lookup(path); ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("grid count for %q did not become available", path)
}

func TestGridBareIconMetadataAndSelection(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.MkdirAll(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(alpha, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	beta := filepath.Join(root, "beta.txt")
	if err := os.WriteFile(beta, make([]byte, 1536), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	app.SetViewMode(ViewGrid)
	app.syncDirSizeScopes()
	waitGridCount(t, app, alpha)

	tt := ui.NewTester(app.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("2 items") {
		t.Fatalf("expected local folder count in grid, got %q", tt.Texts())
	}
	if !tt.HasText("1.5 KB") {
		t.Fatalf("expected file size in grid, got %q", tt.Texts())
	}

	tab := app.curTab()
	tab.clearSelection()
	tt.Frame()
	rest := cloneImage(tt.Image())
	app.selectPathInTab(tab, alpha)
	tt.Frame()
	if imagesEqual(rest, tt.Image()) {
		t.Fatal("expected selected grid tile to change appearance")
	}
	if !hasColorNear(tt.Image(), color.RGBA{R: 0x1e, G: 0x88, B: 0xff, A: 0xff}, 10) {
		t.Fatal("expected selected grid tile to use TechBlue filename highlight")
	}
}

func TestGridEntryMetaTextProviderScope(t *testing.T) {
	app := &App{}
	if got := app.gridEntryMetaText(provider.Entry{IsDir: true, HostID: "ssh", Path: "/remote/dir"}); got != "" {
		t.Fatalf("remote directory metadata = %q, want empty", got)
	}
	if got := app.gridEntryMetaText(provider.Entry{HostID: "ssh", Size: 1536}); got != "1.5 KB" {
		t.Fatalf("remote file metadata = %q, want 1.5 KB", got)
	}
}

func TestGridPermissionTagReplacesFolderCount(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(root, "secret")
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secret, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	tab := app.curTab()
	tab.ensureChildDirAccess()[cleanPathForHost(provider.LocalHostID, secret)] = &dirAccessIssue{Path: secret}
	app.SetViewMode(ViewGrid)
	app.syncDirSizeScopes()
	waitGridCount(t, app, secret)

	tt := ui.NewTester(app.View, 900, 600)
	tt.Frame()
	if !tt.HasText(app.t("dir_perm.tag_required")) {
		t.Fatalf("expected permission tag in grid metadata line, got %q", tt.Texts())
	}
	if tt.HasText("1 items") {
		t.Fatal("expected permission tag to replace the folder item count")
	}
}

func TestGridColumnLayoutFillsHorizontalSpace(t *testing.T) {
	if cols, gap := gridColumnLayout(100); cols != 1 || gap != gridColMinGap {
		t.Fatalf("narrow layout: cols=%d gap=%.2f, want cols=1 gap=%.2f", cols, gap, gridColMinGap)
	}
	if cols, gap := gridColumnLayout(297); cols != 1 || gap != gridColMinGap {
		t.Fatalf("just below 2 cols: cols=%d gap=%.2f, want cols=1 gap=%.2f", cols, gap, gridColMinGap)
	}
	if cols, gap := gridColumnLayout(298); cols != 2 || gap != gridColMinGap {
		t.Fatalf("exact 2 cols: cols=%d gap=%.2f, want cols=2 gap=%.2f", cols, gap, gridColMinGap)
	}

	for w := 100; w <= 1500; w++ {
		availW := float32(w)
		cols, gap := gridColumnLayout(availW)
		if gap < gridColMinGap {
			t.Fatalf("availW=%d: gap=%.4f < min %.4f", w, gap, gridColMinGap)
		}
		if cols == 1 {
			if gap != gridColMinGap {
				t.Fatalf("availW=%d: single-col gap=%.4f, want %.4f", w, gap, gridColMinGap)
			}
			continue
		}
		used := float32(cols)*gridItemMinWidth + float32(cols-1)*gap
		if math.Abs(float64(used-availW)) > 0.01 {
			t.Fatalf("availW=%d cols=%d gap=%.4f: used=%.4f != availW", w, cols, gap, used)
		}
		nextUsed := float32(cols+1)*gridItemMinWidth + float32(cols)*gridColMinGap
		if nextUsed <= availW {
			t.Fatalf("availW=%d cols=%d: next column (%v) still fits", w, cols, nextUsed)
		}
	}
}

func TestGridViewFillsHorizontalSpaceAndAlignsPartialRow(t *testing.T) {
	root := t.TempDir()
	names := []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	app.SetViewMode(ViewGrid)
	app.setPreviewOpen(false)

	// Content panel frame+padding+1px border insets the workspace by 6px per side.
	const contentInset = 6
	// 728 - 2*6 - 2*14 = 688 available width -> 4 columns with gap = (688 - 4*144)/3 = 37.333...
	const winW = 728
	tt := ui.NewTester(app.View, winW, 600)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	centers := make([]float32, len(names))
	ys := make([]float32, len(names))
	for i, name := range names {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("expected %s in grid view", name)
		}
		centers[i] = r.X + r.W/2
		ys[i] = r.Y
	}

	wantCols, wantGap := gridColumnLayout(winW - 2*contentInset - filePaneEdgeInset*2)
	if wantCols != 4 || wantGap <= gridColMinGap {
		t.Fatalf("unexpected layout for test width: cols=%d gap=%.2f", wantCols, wantGap)
	}
	wantCol0Center := contentInset + filePaneEdgeInset + gridItemMinWidth/2
	wantCol3Center := float32(winW) - contentInset - filePaneEdgeInset - gridItemMinWidth/2
	if math.Abs(float64(centers[0]-wantCol0Center)) > 1.0 {
		t.Fatalf("col 0 center=%.2f, want %.2f", centers[0], wantCol0Center)
	}
	if math.Abs(float64(centers[3]-wantCol3Center)) > 1.0 {
		t.Fatalf("col 3 center=%.2f, want %.2f (rightmost item should fill to right inset)", centers[3], wantCol3Center)
	}
	wantPitch := gridItemMinWidth + wantGap
	for c := 1; c < 4; c++ {
		if math.Abs(float64(ys[c]-ys[0])) > 1.0 {
			t.Fatalf("expected first 4 items on row 0: y[%d]=%.2f y[0]=%.2f", c, ys[c], ys[0])
		}
		pitch := centers[c] - centers[c-1]
		if math.Abs(float64(pitch-wantPitch)) > 1.0 {
			t.Fatalf("pitch[%d]=%.2f, want %.2f", c, pitch, wantPitch)
		}
	}
	if ys[4] <= ys[0]+gridItemHeight/2 {
		t.Fatalf("expected 5th item on row 1: y[4]=%.2f y[0]=%.2f", ys[4], ys[0])
	}
	if math.Abs(float64(centers[4]-centers[0])) > 1.0 {
		t.Fatalf("expected partial row item to align with col 0: c4=%.2f c0=%.2f", centers[4], centers[0])
	}

	// Open preview pane: remaining columns recompute gap to fill the narrower pane.
	app.setPreviewOpen(true)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	tab := app.curTab()
	openCols, openGap := gridColumnLayout(tab.curMainPaneWidth - filePaneEdgeInset*2)
	if openCols < 2 || openCols >= wantCols {
		t.Fatalf("expected fewer columns with preview open, got openCols=%d wantCols=%d", openCols, wantCols)
	}
	lastRow0, ok := tt.Find(names[openCols-1])
	if !ok {
		t.Fatalf("expected %s on row 0 with preview open", names[openCols-1])
	}
	wantLastCenter := contentInset + tab.curMainPaneWidth - filePaneEdgeInset - gridItemMinWidth/2
	if math.Abs(float64(lastRow0.X+lastRow0.W/2-wantLastCenter)) > 1.0 {
		t.Fatalf("preview open rightmost col center=%.2f, want %.2f (gap=%.2f)", lastRow0.X+lastRow0.W/2, wantLastCenter, openGap)
	}

	// Fewer items than a single row still follow the grid column pitch instead of stretching across the row.
	tab.Filtered = tab.Filtered[:2]
	app.setPreviewOpen(false)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	r0, ok0 := tt.Find("a.txt")
	r1, ok1 := tt.Find("b.txt")
	if !ok0 || !ok1 {
		t.Fatalf("expected a.txt and b.txt in sparse grid")
	}
	if math.Abs(float64((r1.X+r1.W/2)-(r0.X+r0.W/2)-wantPitch)) > 1.0 {
		t.Fatalf("sparse grid pitch=%.2f, want %.2f", (r1.X+r1.W/2)-(r0.X+r0.W/2), wantPitch)
	}
}

func TestRecentGridViewFillsHorizontalSpace(t *testing.T) {
	app, home, now := newRecentTestApp(t)
	app.showSidebar = false
	ctx := context.Background()
	for i, name := range []string{"r1.txt", "r2.txt", "r3.txt", "r4.txt"} {
		p := filepath.Join(home, name)
		if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := app.eng.Recent.RecordOpen(ctx, provider.LocalHostID, p, now.Add(-time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	tab := app.curTab()
	app.navigateRecent(tab, recent.TabOpened, false)
	app.SetViewModeForTab(tab, ViewGrid)
	app.setPreviewOpen(false)

	const contentInset = 6
	const winW = 728
	tt := ui.NewTester(app.View, winW, 600)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	r0, ok := tt.Find("r1.txt")
	if !ok {
		t.Fatalf("expected r1.txt in recent grid")
	}
	r3, ok := tt.Find("r4.txt")
	if !ok {
		t.Fatalf("expected r4.txt in recent grid")
	}
	c0 := r0.X + r0.W/2
	c3 := r3.X + r3.W/2
	wantCol0Center := contentInset + filePaneEdgeInset + gridItemMinWidth/2
	wantCol3Center := float32(winW) - contentInset - filePaneEdgeInset - gridItemMinWidth/2
	if math.Abs(float64(c0-wantCol0Center)) > 1.0 {
		t.Fatalf("recent grid col 0 center=%.2f, want %.2f", c0, wantCol0Center)
	}
	if math.Abs(float64(c3-wantCol3Center)) > 1.0 {
		t.Fatalf("recent grid col 3 center=%.2f, want %.2f", c3, wantCol3Center)
	}
}

package mainwin

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestFilePaneContentInsetsAndScrollbar(t *testing.T) {
	tmp := t.TempDir()
	longDir := filepath.Join(tmp, "long")
	if err := os.Mkdir(longDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		name := filepath.Join(longDir, "entry-"+string(rune('a'+i%26))+string(rune('a'+i/26))+".txt")
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.Theme = config.ThemeLight
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	const winW, winH = 1100, 720
	for _, scenario := range []struct {
		name     string
		dir      string
		preview  bool
		overflow bool
	}{
		{name: "short directory", dir: tmp},
		{name: "long directory", dir: longDir, overflow: true},
		{name: "long directory with preview", dir: longDir, preview: true, overflow: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			app := NewApp(eng, scenario.dir)
			app.setPreviewOpen(scenario.preview)
			tt := ui.NewTester(app.View, winW, winH)
			tt.SetDark(false)

			for _, mode := range []ViewMode{ViewTree, ViewList} {
				app.SetViewMode(mode)
				app.curTab().SelectedIdx = 0
				tt.Frame()
				tt.Advance(300 * time.Millisecond)
				list, ok := fileListBounds(tt)
				if !ok {
					t.Fatalf("%v: file list is not in the accessibility tree", mode)
				}
				right := list.X + list.W
				const contentInset = 6 // 5px content frame padding + 1px panel border.
				wantRight := float32(winW - contentInset)
				if scenario.preview {
					wantRight -= app.curTab().PreviewWidth
				}
				if right < wantRight-1 || right > wantRight+1 {
					t.Fatalf("%v: file list ends at %.1f, want pane edge %.1f", mode, right, wantRight)
				}
				tt.Move(list.X+list.W/2, list.Y+list.H/2)
				tt.Frame()

				// Compare pixels across the selected row's right edge, and
				// between the row's left edge and the pane's left gutter.
				const inset = 14
				headerTop := list.Y + dirPaneTabsHeaderHeight + filePaneTopInset
				y := headerTop + fileListHeaderHeight + 16
				selected := pixelAt(tt, winW, list.X+3, y)
				leftGutter := pixelAt(tt, winW, list.X-3, y)
				rightGutter := pixelAt(tt, winW, right-inset+2, y)
				rightRow := pixelAt(tt, winW, right-inset-2, y)
				if selected == leftGutter || rightGutter != leftGutter || rightRow != selected {
					t.Fatalf("%v: unequal row insets: left gutter %v, left row %v, right row %v, right gutter %v",
						mode, leftGutter, selected, rightRow, rightGutter)
				}

				headerY := headerTop + fileListHeaderHeight - 1
				headerRule := pixelAt(tt, winW, right-inset-2, headerY)
				headerGutter := pixelAt(tt, winW, right-inset+2, headerY)
				if headerRule == headerGutter || headerGutter != leftGutter {
					t.Fatalf("%v: header divider does not end at the row inset: divider %v gutter %v",
						mode, headerRule, headerGutter)
				}

				edge := pixelAt(tt, winW, right-2, y)
				if scenario.overflow && lum(edge) >= lum(rightGutter)-8 {
					t.Fatalf("%v: scrollbar is not flush on the pane edge: edge %v gutter %v", mode, edge, rightGutter)
				}
				if !scenario.overflow && edge != rightGutter {
					t.Fatalf("%v: short list has an unexpected scrollbar: edge %v gutter %v", mode, edge, rightGutter)
				}
			}
		})
	}
}

func TestFileListHeaderStaysStickyWhileScrolling(t *testing.T) {
	app, dirA, _, _ := newDirSplitTestApp(t, i18n.LangEN)
	for i := 0; i < 40; i++ {
		name := filepath.Join(dirA, fmt.Sprintf("sticky-file-%02d.txt", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 900, 620)
	tt.Frame()
	tt.Frame()
	list, ok := fileListBounds(tt)
	if !ok {
		t.Fatal("file list is not in the accessibility tree")
	}
	headerLabel := app.t("pane.col_name") + " ↑"
	header, ok := tt.Find(headerLabel)
	if !ok {
		t.Fatal("file list header is missing")
	}
	wantHeaderTop := list.Y + dirPaneTabsHeaderHeight + filePaneTopInset
	if header.Y < wantHeaderTop-1 || header.Y+header.H > wantHeaderTop+fileListHeaderHeight+1 {
		t.Fatalf("header %+v should sit below the topbar at %.1f (list %+v)", header, wantHeaderTop, list)
	}

	tt.Move(list.X+list.W/2, list.Y+list.H/2)
	tt.Wheel(list.X+list.W/2, list.Y+list.H/2, 0, 500)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if app.curTab().listScroll.Y <= 0 {
		t.Fatalf("list did not scroll, scrollY=%v", app.curTab().listScroll.Y)
	}
	after, ok := tt.Find(headerLabel)
	if !ok {
		t.Fatal("file list header disappeared after scrolling")
	}
	if after.Y != header.Y || after.X != header.X {
		t.Fatalf("header moved while scrolling: %+v -> %+v", header, after)
	}
}

func fileListBounds(tt *ui.Tester) (ui.Rect, bool) {
	var found ui.Rect
	ok := false
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleList || info.Bounds.W < 200 || info.Bounds.H < 80 {
			continue
		}
		if !ok || info.Bounds.X+info.Bounds.W > found.X+found.W {
			found = info.Bounds
			ok = true
		}
	}
	return found, ok
}

func pixelAt(tt *ui.Tester, winW int, x, y float32) color.RGBA {
	img := tt.Image()
	b := img.Bounds()
	s := float32(b.Dx()) / float32(winW)
	if s <= 0 {
		s = 1
	}
	px, py := int(x*s), int(y*s)
	if px < b.Min.X {
		px = b.Min.X
	}
	if py < b.Min.Y {
		py = b.Min.Y
	}
	if px >= b.Max.X {
		px = b.Max.X - 1
	}
	if py >= b.Max.Y {
		py = b.Max.Y - 1
	}
	return img.RGBAAt(px, py)
}

func lum(c color.RGBA) int {
	return int(c.R) + int(c.G) + int(c.B)
}

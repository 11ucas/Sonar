package mainwin

import (
	"context"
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

func TestFileTreeScrollbarSitsOnPaneEdge(t *testing.T) {
	tmp := t.TempDir()
	for i := 0; i < 40; i++ {
		name := filepath.Join(tmp, "entry-"+string(rune('a'+i%26))+string(rune('a'+i/26))+".txt")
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
	app := NewApp(eng, tmp)
	app.setPreviewOpen(false)
	app.SetViewMode(ViewTree)
	tt := ui.NewTester(app.View, winW, winH)
	tt.SetDark(false)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	for _, mode := range []ViewMode{ViewTree, ViewList} {
		app.SetViewMode(mode)
		tt.Frame()
		list, ok := fileListBounds(tt)
		if !ok {
			t.Fatalf("%v: file list is not in the accessibility tree", mode)
		}
		if right := list.X + list.W; right < float32(winW)-1 {
			t.Fatalf("%v: file list ends at %.1f, want the window edge %d", mode, right, winW)
		}
		// The thumb is the rightmost 6 DIPs of a list scrolled to the top.
		tt.Move(list.X+list.W/2, list.Y+list.H/2)
		tt.Frame()
		edge := pixelAt(tt, winW, list.X+list.W-2, list.Y+10)
		inset := pixelAt(tt, winW, list.X+list.W-20, list.Y+10)
		if lum(edge) >= lum(inset)-8 {
			t.Fatalf("%v: scrollbar is not flush on the pane edge: edge %v inset %v", mode, edge, inset)
		}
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

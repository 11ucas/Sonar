//go:build e2e

package e2e_test

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func e2eNativePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*img.Stride + x*4
			img.Pix[i] = uint8(x * 255 / max(w, 1))
			img.Pix[i+1] = uint8(y * 255 / max(h, 1))
			img.Pix[i+2] = 160
			img.Pix[i+3] = 255
			if x < w/3 {
				img.Pix[i+3] = 128
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func e2eAnimatedGIF(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	frame := func(white bool) *image.Paletted {
		img := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
		if white {
			for i := range img.Pix {
				img.Pix[i] = 1
			}
		}
		return img
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{frame(false), frame(true)}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestE2ENativeImagePreview exercises the built-in native image preview path
// end to end: supported raster images render with native zoom/rotate controls
// and unsupported formats show the native status card instead of a WebView.
func TestE2ENativeImagePreview(t *testing.T) {
	root := t.TempDir()
	pngPath := filepath.Join(root, "photo.png")
	gifPath := filepath.Join(root, "anim.gif")
	if err := os.WriteFile(pngPath, e2eNativePNG(t, 320, 200), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gifPath, e2eAnimatedGIF(t), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Supported PNG: native viewer with the floating top image controls.
	app.OpenLocalPath(pngPath)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	for _, label := range []string{"Zoom out", "Zoom in", "Rotate 90°", "View"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("native image preview missing %q control: %v", label, tt.Texts())
		}
	}
	if err := tt.Click("Zoom in"); err != nil {
		t.Fatalf("click native zoom in: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Rotate 90°"); err != nil {
		t.Fatalf("click native rotate: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Zoom in"); !ok {
		t.Fatalf("native image controls disappeared after interactions: %v", tt.Texts())
	}

	// Animated GIF: strict-native status card, no WebView toolbar actions.
	app.OpenLocalPath(gifPath)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if !tt.HasText("Preview isn't supported for this image") {
		t.Fatalf("expected native unsupported image card, got texts: %v", tt.Texts())
	}
	if !tt.HasText("Animated GIF files aren't supported by native preview yet") {
		t.Fatalf("expected animated GIF reason, got texts: %v", tt.Texts())
	}
	if _, ok := tt.Find("Zoom in"); ok {
		t.Fatal("status card must not show top image controls")
	}
}

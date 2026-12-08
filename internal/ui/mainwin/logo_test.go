package mainwin

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestBrandLogosAreMyGoCompatible(t *testing.T) {
	if unsup := theme.AppLogo.Unsupported(); len(unsup) > 0 {
		t.Fatalf("AppLogo uses SVG features unsupported by MyGo: %v", unsup)
	}
	if unsup := theme.IconLogo.Unsupported(); len(unsup) > 0 {
		t.Fatalf("IconLogo uses SVG features unsupported by MyGo: %v", unsup)
	}
	if unsup := theme.BrandLogoLight.Unsupported(); len(unsup) > 0 {
		t.Fatalf("BrandLogoLight uses SVG features unsupported by MyGo: %v", unsup)
	}
	if unsup := theme.BrandLogoDark.Unsupported(); len(unsup) > 0 {
		t.Fatalf("BrandLogoDark uses SVG features unsupported by MyGo: %v", unsup)
	}
	if img := theme.AppLogo.Image(128, 128, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("AppLogo failed to rasterize")
	}
	if img := theme.IconLogo.Image(32, 32, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("IconLogo failed to rasterize for tray")
	}
	if img := theme.BrandLogoLight.Image(230, 56, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("BrandLogoLight failed to rasterize")
	}
	if img := theme.BrandLogoDark.Image(230, 56, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("BrandLogoDark failed to rasterize")
	}
}

func TestAboutPageRendersFullColorAppLogo(t *testing.T) {
	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	app.OpenSettingsModal(SettingsTabAbout)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.SetScale(2)
	tt.Frame()
	img := tt.Image()

	// Verify the macOS blue backdrop, vibrant fox orange fur, and teal/violet multi-source cards render in color.
	if !hasColorNear(img, color.RGBA{R: 0x17, G: 0x74, B: 0xf4, A: 0xff}, 32) {
		t.Fatal("expected About page to render AppLogo primary blue backdrop")
	}
	if !hasColorNear(img, color.RGBA{R: 0xf9, G: 0x69, B: 0x2c, A: 0xff}, 32) {
		t.Fatal("expected About page to render AppLogo fox orange fur")
	}
	if !hasColorNear(img, color.RGBA{R: 0x3d, G: 0xc1, B: 0xa4, A: 0xff}, 42) {
		t.Fatal("expected About page to render AppLogo emerald-teal multi-source card")
	}
	if !hasColorNear(img, color.RGBA{R: 0x9d, G: 0x78, B: 0xf5, A: 0xff}, 42) {
		t.Fatal("expected About page to render AppLogo violet multi-source card")
	}
}

func TestWebsiteFaviconMatchesPackagingIcon(t *testing.T) {
	pkgSVG, err := os.ReadFile(filepath.Join("..", "..", "..", "packaging", "icon.svg"))
	if err != nil {
		t.Fatalf("read packaging/icon.svg: %v", err)
	}
	favSVG, err := os.ReadFile(filepath.Join("..", "..", "..", "website", "public", "favicon.svg"))
	if err != nil {
		t.Fatalf("read website/public/favicon.svg: %v", err)
	}
	if string(pkgSVG) != string(favSVG) {
		t.Fatal("website/public/favicon.svg is out of sync with packaging/icon.svg; run `go run ./packaging/render-icon.go`")
	}
}

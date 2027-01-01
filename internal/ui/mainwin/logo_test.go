package mainwin

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/engine"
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
	if unsup := theme.ConnectLogoDark.Unsupported(); len(unsup) > 0 {
		t.Fatalf("ConnectLogoDark uses SVG features unsupported by MyGo: %v", unsup)
	}
	if unsup := theme.ConnectLogoLight.Unsupported(); len(unsup) > 0 {
		t.Fatalf("ConnectLogoLight uses SVG features unsupported by MyGo: %v", unsup)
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
	if img := theme.ConnectLogoDark.Image(272, 62, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("ConnectLogoDark failed to rasterize")
	}
	if img := theme.ConnectLogoLight.Image(272, 62, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("ConnectLogoLight failed to rasterize")
	}
}

func TestConnectOnboardingRendersDarkPixelHeroAndGreenEnableButton(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.connectStatus = engine.ConnectStatus{}
	tt := ui.NewTesterWith(func(c *ui.Context) { app.viewSettingsConnect(c) }, 560, 430, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true, TextScale: 1},
	})
	tt.SetScale(2)
	tt.Frame()
	img := tt.Image()
	if !hasColorNear(img, color.RGBA{R: 0x05, G: 0x12, B: 0x0c, A: 0xff}, 28) {
		t.Fatal("expected dark pixel-geek hero background")
	}
	if !hasColorNear(img, color.RGBA{R: 0x5c, G: 0xf2, B: 0xa5, A: 0xff}, 36) {
		t.Fatal("expected Connect green pixels (background accents / enable button)")
	}
	// The hero is now a bounded, centered panel (width - 56, 2:1 ratio) rather
	// than a full-canvas backdrop: outside its corners the widget canvas shows,
	// while just inside the panel the glow blends into the dark settings card.
	r, g, b, _ := img.At(4, 4).RGBA()
	if r>>8 < 40 && g>>8 < 40 && b>>8 < 40 {
		t.Fatalf("expected hero panel not to stretch to widget edge, got rgb(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
	for _, pt := range [][2]int{{120, 100}, {1000, 100}, {120, 430}, {1000, 430}} {
		r, g, b, _ = img.At(pt[0], pt[1]).RGBA()
		if r>>8 < 20 || g>>8 < 20 || b>>8 < 20 || (r>>8 > 70 && g>>8 > 70 && b>>8 > 70) {
			t.Fatalf("expected inside-panel pixel %v to blend into the dark settings surface, got rgb(%d,%d,%d)", pt, r>>8, g>>8, b>>8)
		}
	}
}

func TestConnectOnboardingUsesLightSurfaceInLightTheme(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	originalEngine := app.eng
	app.eng = nil
	t.Cleanup(func() { app.eng = originalEngine })
	app.palette = theme.Light
	app.connectStatus = engine.ConnectStatus{}
	tt := ui.NewTesterWith(func(c *ui.Context) { app.viewSettingsConnect(c) }, 560, 430, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true, TextScale: 1},
	})
	tt.SetScale(2)
	tt.Frame()
	img := tt.Image()
	for _, pt := range [][2]int{{4, 4}, {8, 8}, {4, 850}, {1110, 4}} {
		r, g, b, _ := img.At(pt[0], pt[1]).RGBA()
		if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
			t.Fatalf("expected light theme hero edge at %v to be light, got rgb(%d,%d,%d)", pt, r>>8, g>>8, b>>8)
		}
	}
	if !hasColorNear(img, color.RGBA{R: 0x0e, G: 0x9e, B: 0x68, A: 0xff}, 36) {
		t.Fatal("expected light-theme Connect green branding/button")
	}
	for _, pt := range [][2]int{{120, 100}, {1000, 100}, {120, 430}, {1000, 430}} {
		r, g, b, _ := img.At(pt[0], pt[1]).RGBA()
		if r>>8 < 210 || g>>8 < 210 || b>>8 < 210 {
			t.Fatalf("expected light theme hero background at %v, got rgb(%d,%d,%d)", pt, r>>8, g>>8, b>>8)
		}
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

	// Verify the Sonar blue backdrop, vibrant fox orange fur, crisp cream cheek mask, and dark wink/nose ink render in color.
	if !hasColorNear(img, color.RGBA{R: 0x19, G: 0x73, B: 0xf2, A: 0xff}, 32) {
		t.Fatal("expected About page to render AppLogo primary blue backdrop")
	}
	if !hasColorNear(img, color.RGBA{R: 0xff, G: 0x68, B: 0x26, A: 0xff}, 32) {
		t.Fatal("expected About page to render AppLogo fox orange fur")
	}
	if !hasColorNear(img, color.RGBA{R: 0xff, G: 0xf4, B: 0xea, A: 0xff}, 24) {
		t.Fatal("expected About page to render AppLogo cream-white fox cheeks")
	}
	if !hasColorNear(img, color.RGBA{R: 0x1b, G: 0x18, B: 0x29, A: 0xff}, 24) {
		t.Fatal("expected About page to render AppLogo dark wink eye and nose")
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

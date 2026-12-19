package mainwin

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

type stubIconRemoteProvider struct {
	stubRemoteProvider
	hostOS   string
	iconData []byte
	calls    []struct {
		path string
		size int
	}
}

func (s *stubIconRemoteProvider) HostOS() string { return s.hostOS }

func (s *stubIconRemoteProvider) FileIconPNG(_ context.Context, path string, size int) ([]byte, error) {
	s.calls = append(s.calls, struct {
		path string
		size int
	}{path: path, size: size})
	return s.iconData, nil
}

func testIconPNG(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 0x0e, G: 0x9e, B: 0x68, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUsesRemoteAppIconAndLoadsThroughProvider(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	mac := &stubIconRemoteProvider{
		stubRemoteProvider: stubRemoteProvider{id: "remote-mac", name: "MacBook", kind: "daemon", homeDir: "/Users/alice", online: true},
		hostOS:             "darwin",
		iconData:           testIconPNG(t, 32),
	}
	win := &stubIconRemoteProvider{
		stubRemoteProvider: stubRemoteProvider{id: "remote-win", name: "Windows PC", kind: "daemon", homeDir: "C:\\Users\\alice", online: true},
		hostOS:             "windows",
		iconData:           testIconPNG(t, 32),
	}
	eng.Registry.Register(mac)
	eng.Registry.Register(win)
	app.thumbs.SetRemoteFileIconLoader(app.loadRemoteFileIcon)

	macApp := provider.Entry{HostID: "remote-mac", Path: "/Applications/Safari.app", Name: "Safari.app", IsDir: true}
	if !app.usesRemoteAppIcon(macApp) {
		t.Fatal("expected remote macOS .app bundle to use native app icons")
	}
	if app.usesRemoteAppIcon(provider.Entry{HostID: "remote-mac", Path: "/Users/alice/notes.txt", Name: "notes.txt"}) {
		t.Fatal("regular remote files should keep vector icons")
	}
	winExe := provider.Entry{HostID: "remote-win", Path: "C:\\Program Files\\Demo\\demo.exe", Name: "demo.exe"}
	if !app.usesRemoteAppIcon(winExe) {
		t.Fatal("expected remote Windows executable to use native app icons")
	}
	if app.usesRemoteAppIcon(provider.Entry{HostID: "remote-win", Path: "C:\\Users\\alice\\Safari.app", Name: "Safari.app", IsDir: true}) {
		t.Fatal("Windows host should not request macOS app bundle icons")
	}

	asset := app.thumbs.GetRemoteFileIcon("remote-mac", macApp.Path, 1, 64, true)
	if asset == nil || asset.Bitmap == nil {
		t.Fatalf("expected decoded remote app icon, got %+v", asset)
	}
	if len(mac.calls) != 1 || mac.calls[0].path != macApp.Path || mac.calls[0].size != 64 {
		t.Fatalf("unexpected remote icon requests: %+v", mac.calls)
	}
	// The second lookup is served from the cache.
	again := app.thumbs.GetRemoteFileIcon("remote-mac", macApp.Path, 1, 64, true)
	if again == nil || again.Bitmap == nil || len(mac.calls) != 1 {
		t.Fatalf("expected cached remote icon without a new request, calls=%+v", mac.calls)
	}
}

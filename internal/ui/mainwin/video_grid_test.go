package mainwin

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func makeSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGridVideoThumbnailAndPlayBadge(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "clip.mp4")
	if err := os.WriteFile(videoPath, []byte("fake-mp4"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Distinct orange-red frame so we can confirm the decoded thumbnail actually renders.
	frameColor := color.RGBA{R: 230, G: 90, B: 30, A: 255}
	framePNG := makeSolidPNG(t, 160, 120, frameColor)

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	app.SetViewMode(ViewGrid)

	var calledPaths []string
	var loadErr error
	app.thumbs.SetVideoThumbLoader(func(path string, maxSide int) ([]byte, error) {
		calledPaths = append(calledPaths, path)
		if loadErr != nil {
			return nil, loadErr
		}
		return framePNG, nil
	})

	tt := ui.NewTester(app.View, 800, 500)
	tt.Frame()

	if len(calledPaths) != 1 || calledPaths[0] != videoPath {
		t.Fatalf("video thumb loader called with %v, want [%q]", calledPaths, videoPath)
	}
	rendered := tt.Image()
	if !hasColorNear(rendered, frameColor, 12) {
		t.Fatal("expected grid video tile to render first-frame thumbnail color")
	}

	// When thumbnail extraction fails, tile should gracefully fall back to the file icon
	// without showing the video frame color.
	loadErr = errors.New("unsupported codec")
	app.thumbs = NewThumbCache(16, nil)
	app.thumbs.SetVideoThumbLoader(func(path string, maxSide int) ([]byte, error) {
		return nil, loadErr
	})
	tt.Frame()
	if hasColorNear(tt.Image(), frameColor, 12) {
		t.Fatal("expected fallback icon without video frame color when thumbnail fails")
	}
}

func TestGridVideoThumbnailSkippedForCloudAndRemote(t *testing.T) {
	root := t.TempDir()
	cloudVideo := filepath.Join(root, "cloud.mp4")
	if err := os.WriteFile(cloudVideo, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	app.SetViewMode(ViewGrid)

	called := 0
	app.thumbs.SetVideoThumbLoader(func(path string, maxSide int) ([]byte, error) {
		called++
		return makeSolidPNG(t, 64, 48, color.RGBA{R: 20, G: 200, B: 80, A: 255}), nil
	})

	tab := app.curTab()
	tab.Entries = []provider.Entry{
		{
			HostID: provider.LocalHostID,
			Path:   cloudVideo,
			Name:   "cloud.mp4",
			Ext:    ".mp4",
			Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly}),
		},
		{
			HostID: "ssh-remote",
			Path:   "/remote/movie.mp4",
			Name:   "movie.mp4",
			Ext:    ".mp4",
		},
	}
	tab.Filtered = append([]provider.Entry(nil), tab.Entries...)

	tt := ui.NewTester(app.View, 800, 500)
	tt.Frame()

	if called != 0 {
		t.Fatalf("expected video thumb loader not to be called for cloud/remote videos, got %d", called)
	}
}

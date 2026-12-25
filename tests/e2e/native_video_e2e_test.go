//go:build e2e

package e2e_test

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

// TestE2ENativeVideoPreviewRoutingAndStream verifies that video files resolve
// to the built-in native preview (never the media WebView), that its
// authenticated loopback stream serves byte ranges, and that the main window
// opens the native preview shell without mounting a WebView.
func TestE2ENativeVideoPreviewRoutingAndStream(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "clip.mp4")
	payload := []byte("0123456789abcdef")
	if err := os.WriteFile(videoPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(root, "photo.png")
	if err := os.WriteFile(imagePath, []byte{0x89, 'P', 'N', 'G', 0, 1}, 0o644); err != nil {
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
	eng.Indexer.ScanAll(context.Background())

	videoEnt, err := eng.Registry.Local().Stat(context.Background(), videoPath)
	if err != nil {
		t.Fatal(err)
	}
	plan := eng.Preview.Resolve(videoEnt)
	if plan.Kind != preview.KindNativeVideo || plan.StreamURL == "" {
		t.Fatalf("video plan = %+v, want KindNativeVideo with stream URL", plan)
	}
	req, _ := http.NewRequest(http.MethodGet, plan.StreamURL, nil)
	req.Header.Set("Range", "bytes=4-7")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "4567" {
		t.Fatalf("video range stream = status %d body %q", resp.StatusCode, body)
	}

	imageEnt, err := eng.Registry.Local().Stat(context.Background(), imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if imgPlan := eng.Preview.Resolve(imageEnt); imgPlan.Kind != preview.KindNative {
		t.Fatalf("image plan = %+v, want KindNative (native image upgrade)", imgPlan)
	}

	app := mainwin.NewApp(eng, root)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.OpenLocalPath(videoPath)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Loading video…") {
		t.Fatalf("expected native video loading shell in preview, texts=%v", tt.Texts())
	}
	if tt.HasText("Video preview requires") {
		t.Fatalf("video preview unexpectedly fell back to WebView: %v", tt.Texts())
	}
}

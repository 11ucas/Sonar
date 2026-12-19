//go:build darwin

package mainwin

import (
	"bytes"
	"image"
	"testing"
)

func TestImageIOThumbnailDownsamples(t *testing.T) {
	path := writeThumbTestPNG(t, t.TempDir(), "large.png", 400, 300)
	data, err := imageIOThumbnailPNG(path, 100)
	if err != nil {
		t.Fatalf("ImageIO thumbnail failed: %v", err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode ImageIO PNG config: %v", err)
	}
	if format != "png" || cfg.Width != 100 || cfg.Height != 75 {
		t.Fatalf("ImageIO thumbnail = %dx%d %q, want 100x75 png", cfg.Width, cfg.Height, format)
	}
}

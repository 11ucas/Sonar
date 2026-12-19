package mainwin

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeThumbTestPNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestThumbCacheHonorsByteBudgetAndReleasesOnClose(t *testing.T) {
	dir := t.TempDir()
	paths := []string{
		writeThumbTestPNG(t, dir, "a.png", 64, 64),
		writeThumbTestPNG(t, dir, "b.png", 64, 64),
		writeThumbTestPNG(t, dir, "c.png", 64, 64),
	}
	itemBytes := int64(64*64*12) + thumbEntryOverheadBytes
	tc := newThumbCache(10, 2*itemBytes+1, 1, nil)
	for _, path := range paths {
		asset := tc.Get(path, 0, 64, true)
		if asset == nil || asset.Bitmap == nil {
			t.Fatalf("decode %q failed: %+v", path, asset)
		}
	}
	tc.mu.Lock()
	count := len(tc.items)
	used := tc.usedBytes
	_, oldestPresent := tc.items[thumbKey{kind: thumbKindImage, path: paths[0], maxSide: 64}]
	tc.mu.Unlock()
	if count != 2 || used > tc.maxBytes {
		t.Fatalf("cache count=%d used=%d max=%d, want 2 entries within budget", count, used, tc.maxBytes)
	}
	if oldestPresent {
		t.Fatal("oldest thumbnail was not evicted by the byte budget")
	}

	tc.Close()
	tc.mu.Lock()
	closed := tc.closed
	afterCount := len(tc.items)
	afterUsed := tc.usedBytes
	tc.mu.Unlock()
	if !closed || afterCount != 0 || afterUsed != 0 {
		t.Fatalf("Close did not clear cache: closed=%v count=%d used=%d", closed, afterCount, afterUsed)
	}
	if got := tc.Get(paths[2], 0, 64, true); got != nil {
		t.Fatalf("closed cache returned asset %+v", got)
	}
}

func TestDecodeImageFileScaledMetadata(t *testing.T) {
	dir := t.TempDir()
	path := writeThumbTestPNG(t, dir, "photo.png", 400, 300)
	asset := decodeImageFile(path, 128)
	if asset.Err != nil {
		t.Fatalf("decode image: %v", asset.Err)
	}
	if asset.OrigWidth != 400 || asset.OrigHeight != 300 || asset.Format != "PNG" {
		t.Fatalf("metadata = %dx%d %q, want 400x300 PNG", asset.OrigWidth, asset.OrigHeight, asset.Format)
	}
	if asset.Bitmap == nil {
		t.Fatal("missing bitmap")
	}
	if w, h := asset.Bitmap.Size(); w != 128 || h != 96 {
		t.Fatalf("scaled bitmap = %dx%d, want 128x96", w, h)
	}
}

func TestGenericThumbnailRejectsOversizedPixels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.png")
	if err := decodeGenericThumbnailFileErr(path, 128, 10000, 10000); err == nil {
		t.Fatal("expected oversized image to be rejected before reading")
	}
}

func decodeGenericThumbnailFileErr(path string, maxSide, origW, origH int) error {
	_, err := decodeGenericThumbnailFile(path, maxSide, origW, origH)
	return err
}

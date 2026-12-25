//go:build darwin

package mainwin

import "github.com/egoist/mygo/ui"

// decodeNativeImageDownscaled uses macOS ImageIO to decode and downsample
// image bytes (applying EXIF orientation) without materializing the full
// resolution bitmap. ok is false when ImageIO is unavailable or declines the
// bytes, in which case the pure-Go decoder takes over.
func decodeNativeImageDownscaled(data []byte, targetSide int) (*ui.Bitmap, bool) {
	if targetSide <= 0 || len(data) == 0 {
		return nil, false
	}
	pngData, err := imageIOThumbnailPNGData(data, targetSide)
	if err != nil || len(pngData) == 0 {
		return nil, false
	}
	bm, err := ui.DecodeBitmapScaled(pngData, targetSide)
	if err != nil || bm == nil {
		return nil, false
	}
	return bm, true
}

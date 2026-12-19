package mainwin

import (
	"fmt"
	"os"

	"github.com/egoist/mygo/ui"
)

// maxGenericThumbnailPixels bounds full-resolution decodes on platforms where
// we cannot downsample while decoding. Larger images show an icon placeholder
// instead of risking a multi-hundred-megabyte temporary allocation.
const maxGenericThumbnailPixels = 48_000_000

// decodeGenericThumbnailFile reads and decodes the full image before shrinking.
// It is used on platforms without a native downsampling decoder and as a
// fallback when native decoding is unavailable or fails.
func decodeGenericThumbnailFile(path string, maxSide, origW, origH int) (*ui.Bitmap, error) {
	if origW > 0 && origH > 0 && int64(origW)*int64(origH) > maxGenericThumbnailPixels {
		return nil, fmt.Errorf("image dimensions too large for thumbnail")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmapScaled(data, maxSide)
}

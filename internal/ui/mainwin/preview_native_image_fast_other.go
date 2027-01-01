//go:build !darwin

package mainwin

import "github.com/egoist/mygo/ui"

// decodeNativeImageDownscaled is only accelerated on macOS with ImageIO; other
// platforms decode with the pure-Go path.
func decodeNativeImageDownscaled(_ []byte, _ int) (*ui.Bitmap, bool) {
	return nil, false
}

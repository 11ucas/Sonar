//go:build !darwin

package mainwin

import "github.com/egoist/mygo/ui"

func decodeThumbnailFile(path string, maxSide, origW, origH int) (*ui.Bitmap, error) {
	return decodeGenericThumbnailFile(path, maxSide, origW, origH)
}

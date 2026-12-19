//go:build !darwin || ios

package nativeicon

import "errors"

// FileIcon is unavailable on this platform (Windows/Linux GUI hosts inject
// their own loader through Engine.SetConnectFileIcon).
func FileIcon(string, int) ([]byte, error) {
	return nil, errors.New("native file icons are unavailable on this platform")
}

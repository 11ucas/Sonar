package appresources

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DecodeDatImage decrypts a WeChat `.dat` image (legacy AES/XOR container or
// WXGF) into a cached, viewable image and returns the cache path plus its
// extension. It is a non-breaking helper for consumers that need a decoded
// image without running the full resource scan.
func DecodeDatImage(ctx context.Context, opts Options, sourcePath, accountID string, size int64, mod time.Time) (string, string, error) {
	if strings.TrimSpace(sourcePath) == "" {
		return "", "", fmt.Errorf("empty source path")
	}
	if path, ext, ok := CachedFullImagePath(opts, sourcePath, size, mod); ok {
		return path, ext, nil
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return "", "", err
	}
	dec := newWechatDecryptor(opts)
	payload, format, ok := decryptWeChatDat(data, accountID, dec)
	if !ok {
		return "", "", fmt.Errorf("source is not a decodable WeChat image")
	}
	if format == "wxgf" {
		// WXGF (HEVC-backed) images need the full-resolution decoder.
		return DecodeWXGFFullImage(ctx, opts, sourcePath, accountID, size, mod)
	}
	if !isViewableImageFormat(format) || len(payload) == 0 {
		return "", "", fmt.Errorf("decoded WeChat image has unsupported format %q", format)
	}
	stem := strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
	displayName := stem + "." + format
	contentPath, err := writeCachedDecoded(opts, sourcePath, displayName, format, "full", size, mod, payload)
	if err != nil {
		return "", "", err
	}
	return contentPath, format, nil
}

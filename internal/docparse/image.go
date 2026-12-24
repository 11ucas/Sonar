package docparse

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"

	"github.com/gen2brain/webp"
	"github.com/nfnt/resize"
	"golang.org/x/image/bmp"
	xwebp "golang.org/x/image/webp"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/provider"
)

const (
	imageLowMaxSide   = 768
	imageLowMaxBytes  = 80 * 1024
	imageHighMaxSide  = 1536
	imageHighMaxBytes = 280 * 1024
)

type imageBudget struct {
	maxSide  int
	maxBytes int
	quality  int
}

func budgetFor(detail string) imageBudget {
	if strings.EqualFold(detail, "high") {
		return imageBudget{maxSide: imageHighMaxSide, maxBytes: imageHighMaxBytes, quality: 82}
	}
	return imageBudget{maxSide: imageLowMaxSide, maxBytes: imageLowMaxBytes, quality: 75}
}

// decodeImageBytes decodes common raster formats into an image.Image. WebP is
// handled first by the pure-Go libwebp binding; a stdlib fallback keeps formats
// like PNG/JPEG/GIF/BMP/TIFF importable through image.Decode.
func decodeImageBytes(data []byte) (image.Image, string, error) {
	r := bytes.NewReader(data)
	if img, err := webp.Decode(r); err == nil {
		return img, "webp", nil
	}
	r.Reset(data)
	if img, err := xwebp.Decode(r); err == nil {
		return img, "webp", nil
	}
	r.Reset(data)
	if img, err := jpeg.Decode(r); err == nil {
		return img, "jpeg", nil
	}
	r.Reset(data)
	if img, err := png.Decode(r); err == nil {
		return img, "png", nil
	}
	r.Reset(data)
	if img, err := gif.Decode(r); err == nil {
		return img, "gif", nil
	}
	r.Reset(data)
	if img, err := bmp.Decode(r); err == nil {
		return img, "bmp", nil
	}
	r.Reset(data)
	if img, format, err := image.Decode(r); err == nil {
		return img, format, nil
	}
	return nil, "", errors.New("unsupported or corrupt image data")
}

// toRGBA flattens any image onto an opaque/transparent NRGBA canvas.
func toRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

// flattenForJPEG composites alpha over white and returns an RGBA image safe to
// encode as JPEG.
func flattenForJPEG(src *image.NRGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, b, src, b.Min, draw.Over)
	return dst
}

// downscaleImage rescales img so its longest edge is at most maxSide and
// encodes it as JPEG, adjusting quality down until it fits under maxBytes.
func downscaleImage(img image.Image, budget imageBudget) ([]byte, image.Image, error) {
	origW, origH := img.Bounds().Dx(), img.Bounds().Dy()
	if origW <= 0 || origH <= 0 {
		return nil, nil, errors.New("image has no pixels")
	}
	scaled := img
	w, h := origW, origH
	if longest := maxInt(w, h); longest > budget.maxSide {
		scale := float64(budget.maxSide) / float64(longest)
		newW := maxInt(1, int(float64(w)*scale+0.5))
		newH := maxInt(1, int(float64(h)*scale+0.5))
		scaled = resize.Resize(uint(newW), uint(newH), img, resize.Lanczos3)
		w, h = newW, newH
	}

	nrgba := toRGBA(scaled)
	flat := flattenForJPEG(nrgba)

	quality := budget.quality
	for quality >= 30 {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: quality}); err != nil {
			return nil, nil, err
		}
		if buf.Len() <= budget.maxBytes {
			return buf.Bytes(), flat, nil
		}
		quality -= 8
	}

	// Still too large: progressively shrink dimensions.
	for budget.maxSide > 128 {
		budget.maxSide = int(float64(budget.maxSide) * 0.75)
		ratio := float64(budget.maxSide) / float64(maxInt(w, h))
		newW := maxInt(1, int(float64(w)*ratio+0.5))
		newH := maxInt(1, int(float64(h)*ratio+0.5))
		resized := resize.Resize(uint(newW), uint(newH), flat, resize.Lanczos3)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: 60}); err != nil {
			return nil, nil, err
		}
		if buf.Len() <= budget.maxBytes {
			return buf.Bytes(), resized, nil
		}
		w, h = newW, newH
		flat = flattenForJPEG(resizeToNRGBA(resized))
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 40}); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), flat, nil
}

func resizeToNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	return toRGBA(img)
}

// imageResult reads raw image bytes from the provider (or an already decoded
// cache file) and returns a downscaled JPEG ReadResult.
func (r *Reader) imageResult(data []byte, totalBytes int64, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	img, format, err := decodeImageBytes(data)
	if err != nil {
		return ReadResult{}, err
	}
	budget := budgetFor(opts.ImageDetail)
	out, scaled, err := downscaleImage(img, budget)
	if err != nil {
		return ReadResult{}, err
	}
	sw, sh := scaled.Bounds().Dx(), scaled.Bounds().Dy()
	origW, origH := img.Bounds().Dx(), img.Bounds().Dy()
	meta["source_image_format"] = format
	meta["image_detail"] = strings.TrimSpace(strings.ToLower(opts.ImageDetail))
	return ReadResult{
		Kind:       "image",
		MimeType:   "image/jpeg",
		TotalBytes: totalBytes,
		ImageData:  out,
		ImageMime:  "image/jpeg",
		Width:      sw,
		Height:     sh,
		OrigWidth:  origW,
		OrigHeight: origH,
		Truncated:  sw != origW || sh != origH,
		Metadata:   meta,
	}, nil
}

// readImage reads an image path (local or remote) and returns a downscaled
// JPEG payload.
func (r *Reader) readImage(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	data, err := r.readBinaryCapped(ctx, p, entry, maxImageSourceBytes)
	if err != nil {
		return ReadResult{}, err
	}
	return r.imageResult(data, entry.Size, opts, meta)
}

// readWeChatImage decrypts a WeChat .dat (or reads a decoded ContentPath) and
// returns the resulting image downscaled to the requested budget.
func (r *Reader) readWeChatImage(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	meta["wechat_encrypted"] = true
	meta["image_detail"] = strings.TrimSpace(strings.ToLower(opts.ImageDetail))
	if entry.HostID != "" && entry.HostID != provider.LocalHostID {
		// WeChat decryption only supports local WeChat storage.
		meta["wechat_remote"] = true
		data, _, err := readRawCapped(ctx, p, entry.Path, maxImageSourceBytes)
		if err != nil {
			return ReadResult{}, err
		}
		return r.imageResult(data, entry.Size, opts, meta)
	}
	contentPath, ext, err := appresources.DecodeDatImage(ctx, r.appOpts, entry.Path, "", entry.Size, entry.ModTime)
	if err != nil {
		meta["wechat_decode_error"] = err.Error()
		return r.readImage(ctx, p, entry, opts, meta)
	}
	data, truncated, err := readLocalFileCapped(contentPath, maxImageSourceBytes)
	if err != nil {
		return ReadResult{}, err
	}
	if truncated {
		return ReadResult{}, fmt.Errorf("decoded WeChat image exceeds %d MB limit", maxImageSourceBytes/(1024*1024))
	}
	meta["decoded_format"] = ext
	meta["decoded_cache_path"] = contentPath
	res, err := r.imageResult(data, entry.Size, opts, meta)
	if err != nil {
		return ReadResult{}, err
	}
	return res, nil
}

// readBinaryCapped reads at most limit bytes.
func (r *Reader) readBinaryCapped(ctx context.Context, p provider.FileProvider, entry provider.Entry, limit int64) ([]byte, error) {
	if entry.Size > limit {
		return nil, fmt.Errorf("file too large to read as image (%d MB > %d MB limit)", entry.Size/(1024*1024), limit/(1024*1024))
	}
	data, _, err := readRawCapped(ctx, p, entry.Path, limit)
	return data, err
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

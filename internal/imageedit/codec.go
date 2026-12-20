package imageedit

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"strings"

	"github.com/gen2brain/webp"
	"golang.org/x/image/bmp"
	xwebp "golang.org/x/image/webp"
)

// Document is a fully decoded, orientation-normalized source image together
// with its parsed metadata.
type Document struct {
	Info Info
	Meta Metadata
	Base *image.NRGBA
}

// ExportOptions configures final encoding.
type ExportOptions struct {
	Format       string
	Quality      int
	KeepMetadata bool
	Background   color.NRGBA
}

// NormalizeExportOptions fills defaults and validates options.
func NormalizeExportOptions(opts ExportOptions) (ExportOptions, error) {
	opts.Format = strings.ToLower(strings.TrimSpace(opts.Format))
	if !IsExportFormat(opts.Format) {
		return opts, fmt.Errorf("%w: unsupported export format %q", ErrInvalidOperation, opts.Format)
	}
	if opts.Quality <= 0 {
		opts.Quality = DefaultQuality
	}
	if opts.Quality > 100 {
		opts.Quality = 100
	}
	if opts.Background.A == 0 {
		opts.Background = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	} else {
		opts.Background.A = 255
	}
	return opts, nil
}

func decodeConfigModel(format string, data []byte) (image.Config, bool, error) {
	switch format {
	case FormatJPEG:
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		return cfg, false, err
	case FormatPNG:
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		return cfg, true, err
	case FormatGIF:
		cfg, err := gif.DecodeConfig(bytes.NewReader(data))
		return cfg, true, err
	case FormatWebP:
		cfg, err := xwebp.DecodeConfig(bytes.NewReader(data))
		return cfg, true, err
	case FormatBMP:
		cfg, err := bmp.DecodeConfig(bytes.NewReader(data))
		return cfg, false, err
	}
	return image.Config{}, false, ErrUnsupportedFormat
}

func decodeModel(format string, data []byte) (image.Image, error) {
	r := bytes.NewReader(data)
	switch format {
	case FormatJPEG:
		return jpeg.Decode(r)
	case FormatPNG:
		return png.Decode(r)
	case FormatGIF:
		return gif.Decode(r)
	case FormatWebP:
		return xwebp.Decode(r)
	case FormatBMP:
		return bmp.Decode(r)
	}
	return nil, ErrUnsupportedFormat
}

// Decode decodes image bytes into a full-resolution Document. It enforces the
// editor limits and returns ErrAnimated / ErrTooLarge / ErrUnsupportedFormat
// for files the editor cannot edit.
func Decode(data []byte) (*Document, error) {
	info := Inspect(data)
	if !info.Editable {
		if info.Reason == ReasonAnimated {
			return nil, ErrAnimated
		}
		if info.Reason == ReasonTooLarge {
			return nil, ErrTooLarge
		}
		return nil, ErrUnsupportedFormat
	}
	img, err := decodeModel(info.Format, data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	meta, orientation, _ := ParseMetadata(info.Format, data)
	oriented := ApplyOrientation(img, orientation)
	b := oriented.Bounds()
	if b.Dx() != info.Width || b.Dy() != info.Height {
		info.Width, info.Height = b.Dx(), b.Dy()
	}
	info.HasAlpha = hasAlphaPixels(oriented)
	return &Document{Info: info, Meta: meta, Base: oriented}, nil
}

func hasAlphaPixels(img *image.NRGBA) bool {
	if img == nil {
		return false
	}
	for y := 0; y < img.Rect.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+img.Rect.Dx()*4]
		for i := 3; i < len(row); i += 4 {
			if row[i] != 0xFF {
				return true
			}
		}
	}
	return false
}

// MakeProxy returns an interactive preview scaled so its longest side is at
// most maxSide pixels.
func MakeProxy(doc *Document, maxSide int) (*image.NRGBA, error) {
	if doc == nil || doc.Base == nil {
		return nil, ErrInvalidImage
	}
	if maxSide <= 0 {
		maxSide = ProxyMaxSide
	}
	w, h := doc.Base.Rect.Dx(), doc.Base.Rect.Dy()
	if w <= maxSide && h <= maxSide {
		return doc.Base, nil
	}
	scale := math.Min(float64(maxSide)/float64(w), float64(maxSide)/float64(h))
	nw := int(math.Round(float64(w) * scale))
	nh := int(math.Round(float64(h) * scale))
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	return Resize(doc.Base, nw, nh)
}

// EncodeProxyPNG encodes a proxy image with its ICC profile for the WebView.
func EncodeProxyPNG(img *image.NRGBA, icc []byte) ([]byte, error) {
	var buf bytes.Buffer
	var w io.Writer = &buf
	if len(icc) > 0 {
		w = &insertAfterIHDRWriter{w: &buf, chunks: [][]byte{makePNGiCCP(icc)}}
	}
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(w, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Encode writes img in the configured export format.
func Encode(w io.Writer, img *image.NRGBA, meta Metadata, opts ExportOptions) error {
	opts, err := NormalizeExportOptions(opts)
	if err != nil {
		return err
	}
	if img == nil {
		return ErrInvalidImage
	}
	width, height := img.Rect.Dx(), img.Rect.Dy()
	switch opts.Format {
	case FormatJPEG:
		flat := Flatten(img, opts.Background)
		var prefix []byte
		if opts.KeepMetadata {
			if len(meta.EXIF) > 0 {
				prefix = append(prefix, jpegExifSegment(NormalizeEXIF(meta.EXIF, width, height))...)
			}
			if len(meta.XMP) > 0 {
				prefix = append(prefix, jpegXMPSegment(meta.XMP)...)
			}
			if len(meta.IPTC) > 0 {
				prefix = append(prefix, jpegIPTCSegment(meta.IPTC)...)
			}
		}
		if len(meta.ICC) > 0 {
			prefix = append(prefix, jpegICCSegments(meta.ICC)...)
		}
		out := w
		if len(prefix) > 0 {
			out = &insertAfterSOIWriter{w: w, prefix: prefix}
		}
		return jpeg.Encode(out, flat, &jpeg.Options{Quality: opts.Quality})
	case FormatPNG:
		chunks := pngMetadataChunks(meta, opts.KeepMetadata, width, height)
		out := w
		if len(chunks) > 0 {
			out = &insertAfterIHDRWriter{w: w, chunks: chunks}
		}
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		return enc.Encode(out, img)
	case FormatWebP:
		needMeta := len(meta.ICC) > 0 || (opts.KeepMetadata && (len(meta.EXIF) > 0 || len(meta.XMP) > 0))
		alpha := hasAlphaPixels(img)
		if !needMeta {
			return webp.Encode(w, img, webp.Options{Quality: opts.Quality, Method: 4})
		}
		var buf bytes.Buffer
		if err := webp.Encode(&buf, img, webp.Options{Quality: opts.Quality, Method: 4}); err != nil {
			return err
		}
		return webpWithMetadata(w, buf.Bytes(), meta, opts.KeepMetadata, width, height, alpha)
	}
	return ErrUnsupportedFormat
}

// EncodeBytes encodes img into memory.
func EncodeBytes(img *image.NRGBA, meta Metadata, opts ExportOptions) ([]byte, error) {
	var buf bytes.Buffer
	if err := Encode(&buf, img, meta, opts); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Render decodes source bytes, applies ops and encodes the result.
func Render(data []byte, ops []Op, opts ExportOptions) ([]byte, error) {
	doc, err := Decode(data)
	if err != nil {
		return nil, err
	}
	img, err := ApplyOps(doc.Base, ops)
	if err != nil {
		return nil, err
	}
	return EncodeBytes(img, doc.Meta, opts)
}

// RenderToWriter streams the rendered image to w.
func RenderToWriter(data []byte, ops []Op, w io.Writer, opts ExportOptions) error {
	doc, err := Decode(data)
	if err != nil {
		return err
	}
	img, err := ApplyOps(doc.Base, ops)
	if err != nil {
		return err
	}
	return Encode(w, img, doc.Meta, opts)
}

func encodeWithoutMetadata(w io.Writer, img *image.NRGBA, opts ExportOptions) error {
	switch opts.Format {
	case FormatJPEG:
		flat := Flatten(img, opts.Background)
		return jpeg.Encode(w, flat, &jpeg.Options{Quality: opts.Quality})
	case FormatPNG:
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		return enc.Encode(w, img)
	case FormatWebP:
		return webp.Encode(w, img, webp.Options{Quality: opts.Quality, Method: 4})
	}
	return ErrUnsupportedFormat
}

// EstimateDocumentBytes estimates the encoded size including metadata
// overhead, given the proxy image, its scale relative to the full source and
// the source metadata.
func EstimateDocumentBytes(proxy *image.NRGBA, proxyScale float64, doc *Document, ops []Op, opts ExportOptions) (int64, error) {
	opts, err := NormalizeExportOptions(opts)
	if err != nil {
		return 0, err
	}
	outW, outH, err := ApplyDimensions(doc.Info.Width, doc.Info.Height, ops)
	if err != nil {
		return 0, err
	}
	if proxyScale <= 0 {
		proxyScale = 1
	}
	scaled, err := applyOpsScaled(proxy, ops, proxyScale)
	if err != nil {
		return 0, err
	}
	noMeta := opts
	noMeta.KeepMetadata = false
	var buf bytes.Buffer
	if err := encodeWithoutMetadata(&buf, scaled, noMeta); err != nil {
		return 0, err
	}
	pw, ph := scaled.Rect.Dx(), scaled.Rect.Dy()
	ratio := float64(outW*outH) / float64(maxInt(1, pw*ph))
	est := int64(float64(buf.Len()) * ratio)
	meta := doc.Meta
	metaOverhead := 0
	switch opts.Format {
	case FormatJPEG:
		if opts.KeepMetadata {
			if len(meta.EXIF) > 0 {
				metaOverhead += len(meta.EXIF) + 10
			}
			if len(meta.XMP) > 0 {
				metaOverhead += len(meta.XMP) + 40
			}
			if len(meta.IPTC) > 0 {
				metaOverhead += len(meta.IPTC) + 6
			}
		}
		if len(meta.ICC) > 0 {
			metaOverhead += len(meta.ICC) + 20 + (len(meta.ICC)/65519+1)*4
		}
	case FormatPNG:
		for _, c := range pngMetadataChunks(meta, opts.KeepMetadata, outW, outH) {
			metaOverhead += len(c)
		}
	case FormatWebP:
		if len(meta.ICC) > 0 {
			metaOverhead += len(meta.ICC) + 8
		}
		if opts.KeepMetadata {
			if len(meta.EXIF) > 0 {
				metaOverhead += len(meta.EXIF) + 16
			}
			if len(meta.XMP) > 0 {
				metaOverhead += len(meta.XMP) + 8
			}
		}
	}
	est += int64(metaOverhead)
	if est < 64 {
		est = 64
	}
	return est, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// insertAfterSOIWriter injects bytes right after the JPEG SOI marker.
type insertAfterSOIWriter struct {
	w      io.Writer
	prefix []byte
	buf    []byte
	done   bool
}

func (s *insertAfterSOIWriter) Write(p []byte) (int, error) {
	if s.done {
		return s.w.Write(p)
	}
	s.buf = append(s.buf, p...)
	if len(s.buf) < 2 {
		return len(p), nil
	}
	head := s.buf[:2]
	rest := s.buf[2:]
	s.buf = nil
	s.done = true
	if _, err := s.w.Write(head); err != nil {
		return 0, err
	}
	if _, err := s.w.Write(s.prefix); err != nil {
		return 0, err
	}
	if len(rest) > 0 {
		if _, err := s.w.Write(rest); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// insertAfterIHDRWriter injects PNG chunks right after the IHDR chunk.
type insertAfterIHDRWriter struct {
	w      io.Writer
	chunks [][]byte
	buf    []byte
	done   bool
}

func (s *insertAfterIHDRWriter) Write(p []byte) (int, error) {
	if s.done {
		return s.w.Write(p)
	}
	s.buf = append(s.buf, p...)
	const headerLen = 8 + 8 + 13 + 4 // signature + IHDR length/type + data + crc
	if len(s.buf) < headerLen {
		return len(p), nil
	}
	header := s.buf[:headerLen]
	rest := s.buf[headerLen:]
	s.buf = nil
	s.done = true
	if _, err := s.w.Write(header); err != nil {
		return 0, err
	}
	for _, c := range s.chunks {
		if len(c) == 0 {
			continue
		}
		if _, err := s.w.Write(c); err != nil {
			return 0, err
		}
	}
	if len(rest) > 0 {
		if _, err := s.w.Write(rest); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

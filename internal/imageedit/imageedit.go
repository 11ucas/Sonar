// Package imageedit implements the non-destructive raster image editing
// pipeline used by Sonar's local image editor: inspection, EXIF orientation,
// geometric operations, metadata preservation, encoding and size estimation.
package imageedit

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	// MaxPixels caps the decoded pixel count the editor will accept.
	MaxPixels = 100_000_000
	// MaxSide caps either image dimension.
	MaxSide = 32768
	// ProxyMaxSide is the longest side of the interactive WebView proxy.
	ProxyMaxSide = 4096
	// DefaultQuality is the default JPEG / WebP export quality.
	DefaultQuality = 92
	// MaxHistorySteps is the maximum undo depth kept by the editor page.
	MaxHistorySteps = 50
)

const (
	FormatJPEG = "jpeg"
	FormatPNG  = "png"
	FormatGIF  = "gif"
	FormatWebP = "webp"
	FormatBMP  = "bmp"
)

const (
	ReasonUnsupported = "unsupported_format"
	ReasonAnimated    = "animated"
	ReasonTooLarge    = "too_large"
	ReasonLocalOnly   = "local_only"
	ReasonReadOnly    = "read_only"
	ReasonUnreadable  = "unreadable"
)

var (
	ErrUnsupportedFormat = errors.New("imageedit: unsupported image format")
	ErrAnimated          = errors.New("imageedit: animated images are not supported")
	ErrTooLarge          = errors.New("imageedit: image is too large")
	ErrInvalidOperation  = errors.New("imageedit: invalid operation")
	ErrInvalidImage      = errors.New("imageedit: invalid image")
)

// Info describes an inspected image file.
type Info struct {
	Format      string `json:"format"`
	Mime        string `json:"mime"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	RawWidth    int    `json:"rawWidth"`
	RawHeight   int    `json:"rawHeight"`
	Orientation int    `json:"orientation"`
	Animated    bool   `json:"animated"`
	Frames      int    `json:"frames"`
	HasAlpha    bool   `json:"hasAlpha"`
	Editable    bool   `json:"editable"`
	Reason      string `json:"reason,omitempty"`
	Size        int64  `json:"size"`
}

// IsExportFormat reports whether format can be produced by the encoder.
func IsExportFormat(format string) bool {
	switch strings.ToLower(format) {
	case FormatJPEG, FormatPNG, FormatWebP:
		return true
	}
	return false
}

// FormatForExt maps a file extension to a canonical format name.
func FormatForExt(ext string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "jpg", "jpeg":
		return FormatJPEG
	case "png":
		return FormatPNG
	case "gif":
		return FormatGIF
	case "webp":
		return FormatWebP
	case "bmp":
		return FormatBMP
	}
	return ""
}

// ExtForFormat returns the preferred extension (without dot) for an export format.
func ExtForFormat(format string) string {
	switch strings.ToLower(format) {
	case FormatJPEG:
		return "jpg"
	case FormatPNG:
		return "png"
	case FormatWebP:
		return "webp"
	}
	return ""
}

// MimeForFormat returns the MIME type for an export format.
func MimeForFormat(format string) string {
	switch strings.ToLower(format) {
	case FormatJPEG:
		return "image/jpeg"
	case FormatPNG:
		return "image/png"
	case FormatWebP:
		return "image/webp"
	}
	return "application/octet-stream"
}

// MimeForFormatString returns the MIME type for a source format.
func MimeForFormatString(format string) string {
	switch strings.ToLower(format) {
	case FormatJPEG:
		return "image/jpeg"
	case FormatPNG:
		return "image/png"
	case FormatGIF:
		return "image/gif"
	case FormatWebP:
		return "image/webp"
	case FormatBMP:
		return "image/bmp"
	}
	return "application/octet-stream"
}

// DetectFormat sniffs the container format from magic bytes.
func DetectFormat(data []byte) string {
	switch {
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return FormatJPEG
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}):
		return FormatPNG
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return FormatGIF
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return FormatWebP
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return FormatBMP
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		brand := string(data[8:12])
		switch brand {
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1":
			return "heic"
		case "avif", "avis":
			return "avif"
		}
		return "isobmff"
	case len(data) >= 4 && (string(data[:4]) == "II*\x00" || string(data[:4]) == "MM\x00*"):
		return "tiff"
	case len(data) >= 4 && data[0] == 0 && data[1] == 0 && (data[2] == 1 || data[2] == 2) && data[3] == 0:
		return "ico"
	case looksLikeSVG(data):
		return "svg"
	}
	return ""
}

func looksLikeSVG(data []byte) bool {
	limit := len(data)
	if limit > 512 {
		limit = 512
	}
	head := bytes.ToLower(bytes.TrimSpace(data[:limit]))
	if len(head) > 5 && head[0] == '<' {
		if bytes.HasPrefix(head, []byte("<svg")) || bytes.HasPrefix(head, []byte("<?xml")) && bytes.Contains(head, []byte("<svg")) {
			return true
		}
	}
	return false
}

// Inspect cheaply inspects image bytes without decoding pixel data.
func Inspect(data []byte) Info {
	info := Info{Size: int64(len(data))}
	if len(data) == 0 {
		info.Reason = ReasonUnreadable
		return info
	}
	format := DetectFormat(data)
	info.Format = format
	info.Mime = MimeForFormatString(format)
	if format == "" {
		info.Reason = ReasonUnsupported
		return info
	}
	if format == "heic" || format == "avif" || format == "svg" || format == "tiff" || format == "ico" || format == "isobmff" {
		info.Reason = ReasonUnsupported
		return info
	}

	meta, _, _ := ParseMetadata(format, data)
	info.HasAlpha = detectAlpha(format, data)
	info.Orientation = meta.Orientation
	if info.Orientation == 0 {
		info.Orientation = 1
	}
	if format == FormatGIF {
		frames, transparent := inspectGIF(data)
		info.Frames = frames
		info.Animated = frames > 1
		if transparent {
			info.HasAlpha = true
		}
	}
	if format == FormatWebP {
		frames, animated, w, h, alpha := inspectWebP(data)
		info.Frames = frames
		info.Animated = animated
		if alpha {
			info.HasAlpha = true
		}
		if w > 0 && h > 0 && (info.Width == 0 || info.Height == 0) {
			info.Width, info.Height = w, h
			info.RawWidth, info.RawHeight = w, h
		}
	}
	if format == FormatPNG {
		frames, animated := inspectPNGAnimation(data)
		if frames > 0 {
			info.Frames = frames
		}
		if animated {
			info.Frames = frames
			info.Animated = true
		}
	}
	if info.Width == 0 || info.Height == 0 {
		w, h, err := decodeConfig(format, data)
		if err != nil {
			info.Reason = ReasonUnreadable
			return info
		}
		info.RawWidth, info.RawHeight = w, h
		info.Width, info.Height = w, h
		if info.Orientation >= 5 && info.Orientation <= 8 {
			info.Width, info.Height = h, w
		}
	}
	if info.Frames <= 0 && !info.Animated {
		info.Frames = 1
	}
	if format != FormatJPEG && format != FormatPNG && format != FormatGIF && format != FormatWebP && format != FormatBMP {
		info.Reason = ReasonUnsupported
		return info
	}
	if info.Width <= 0 || info.Height <= 0 {
		info.Reason = ReasonUnreadable
		return info
	}
	if int64(info.Width)*int64(info.Height) > MaxPixels || info.Width > MaxSide || info.Height > MaxSide {
		info.Reason = ReasonTooLarge
		return info
	}
	if info.Animated {
		info.Reason = ReasonAnimated
		return info
	}
	info.Editable = true
	return info
}

func decodeConfig(format string, data []byte) (int, int, error) {
	cfg, _, err := decodeConfigModel(format, data)
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

func detectAlpha(format string, data []byte) bool {
	switch format {
	case FormatJPEG:
		return false
	case FormatPNG:
		if len(data) >= 26 && string(data[12:16]) == "IHDR" {
			colorType := data[25]
			if colorType == 4 || colorType == 6 {
				return true
			}
		}
		// Indexed PNGs can carry transparency in a tRNS chunk.
		pos := 8
		for pos+8 <= len(data) {
			n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
			typ := string(data[pos+4 : pos+8])
			if typ == "tRNS" {
				return true
			}
			if typ == "IDAT" || typ == "IEND" {
				break
			}
			pos += 12 + n
		}
		return false
	case FormatBMP:
		if len(data) >= 30 {
			bpp := binary.LittleEndian.Uint16(data[28:30])
			return bpp == 32
		}
	}
	return false
}

func inspectGIF(data []byte) (frames int, transparent bool) {
	if len(data) < 13 {
		return 0, false
	}
	pos := 13
	flags := data[10]
	if flags&0x80 != 0 {
		pos += 3 * (1 << ((flags & 0x07) + 1))
	}
	for pos < len(data) {
		block := data[pos]
		pos++
		switch block {
		case 0x3B: // trailer
			return frames, transparent
		case 0x21: // extension
			if pos >= len(data) {
				return frames, transparent
			}
			label := data[pos]
			pos++
			if label == 0xF9 && pos+5 <= len(data) && data[pos] >= 4 {
				if data[pos+1]&0x01 != 0 {
					transparent = true
				}
			}
			pos = skipGIFSubBlocks(data, pos)
		case 0x2C: // image descriptor
			if pos+9 > len(data) {
				return frames, transparent
			}
			localFlags := data[pos+8]
			pos += 9
			if localFlags&0x80 != 0 {
				pos += 3 * (1 << ((localFlags & 0x07) + 1))
			}
			if pos >= len(data) {
				return frames, transparent
			}
			pos++ // LZW min code size
			pos = skipGIFSubBlocks(data, pos)
			frames++
		default:
			return frames, transparent
		}
	}
	return frames, transparent
}

func skipGIFSubBlocks(data []byte, pos int) int {
	for pos < len(data) {
		n := int(data[pos])
		pos++
		if n == 0 {
			return pos
		}
		pos += n
	}
	return pos
}

func inspectPNGAnimation(data []byte) (frames int, animated bool) {
	pos := 8
	for pos+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		typ := string(data[pos+4 : pos+8])
		if typ == "acTL" && pos+8+8 <= len(data) && n >= 8 {
			frames = int(binary.BigEndian.Uint32(data[pos+8 : pos+12]))
			if frames > 1 {
				animated = true
			}
			return frames, animated
		}
		if typ == "IDAT" || typ == "IEND" {
			break
		}
		pos += 12 + n
	}
	return frames, animated
}

func inspectWebP(data []byte) (frames int, animated bool, width, height int, alpha bool) {
	if len(data) < 12 {
		return 0, false, 0, 0, false
	}
	pos := 12
	for pos+8 <= len(data) {
		fourcc := string(data[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		start := pos + 8
		end := start + n
		if end > len(data) {
			end = len(data)
		}
		chunk := data[start:end]
		switch fourcc {
		case "VP8X":
			if len(chunk) >= 10 {
				flags := chunk[0]
				animated = flags&0x02 != 0
				if flags&0x10 != 0 {
					alpha = true
				}
				width = 1 + (int(chunk[4]) | int(chunk[5])<<8 | int(chunk[6])<<16)
				height = 1 + (int(chunk[7]) | int(chunk[8])<<8 | int(chunk[9])<<16)
			}
		case "VP8 ":
			if width == 0 && len(chunk) >= 10 && chunk[3] == 0x9D && chunk[4] == 0x01 && chunk[5] == 0x2A {
				width = int(binary.LittleEndian.Uint16(chunk[6:8]) & 0x3FFF)
				height = int(binary.LittleEndian.Uint16(chunk[8:10]) & 0x3FFF)
			}
		case "VP8L":
			if width == 0 && len(chunk) >= 5 && chunk[0] == 0x2F {
				bits := binary.LittleEndian.Uint32(chunk[1:5])
				width = int(bits&0x3FFF) + 1
				height = int((bits>>14)&0x3FFF) + 1
				if (bits>>28)&1 != 0 {
					alpha = true
				}
			}
		case "ANIM":
			animated = true
		case "ANMF":
			frames++
		}
		pos = start + n
		if n%2 == 1 {
			pos++
		}
	}
	if animated && frames == 0 {
		frames = 1
	}
	return frames, animated, width, height, alpha
}

// ValidateFormatReason translates a non-editable reason into a stable code.
func EditableReason(info Info) string {
	if info.Editable {
		return ""
	}
	if info.Reason != "" {
		return info.Reason
	}
	return ReasonUnsupported
}

// DescribeError explains why an image cannot be edited.
func DescribeError(reason string) error {
	switch reason {
	case ReasonAnimated:
		return ErrAnimated
	case ReasonTooLarge:
		return ErrTooLarge
	case ReasonUnsupported:
		return ErrUnsupportedFormat
	case "":
		return nil
	}
	return fmt.Errorf("imageedit: %s", reason)
}

// CheckEditability applies permission and limit checks to an inspected image.
func CheckEditability(info Info, writable bool) (bool, string) {
	if info.Reason != "" {
		return false, info.Reason
	}
	if !info.Editable {
		return false, ReasonUnsupported
	}
	if !writable {
		return false, ReasonReadOnly
	}
	return true, ""
}

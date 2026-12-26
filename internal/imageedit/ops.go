package imageedit

import (
	"fmt"
	"image"
	"image/color"
	"math"

	xdraw "golang.org/x/image/draw"
)

// Op is one non-destructive geometric edit step. Coordinates and sizes are in
// the pixel dimensions of the image after all preceding operations.
type Op struct {
	Type    string `json:"type"`
	Degrees int    `json:"degrees,omitempty"`
	Axis    string `json:"axis,omitempty"`
	X       int    `json:"x,omitempty"`
	Y       int    `json:"y,omitempty"`
	W       int    `json:"w,omitempty"`
	H       int    `json:"h,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
}

const maxOps = 500

// ApplyDimensions computes the output dimensions of ops starting from w x h
// without touching pixels.
func ApplyDimensions(w, h int, ops []Op) (int, int, error) {
	if len(ops) > maxOps {
		return 0, 0, fmt.Errorf("%w: too many operations", ErrInvalidOperation)
	}
	cw, ch := w, h
	for i, op := range ops {
		switch op.Type {
		case "rotate":
			switch normDegrees(op.Degrees) {
			case 0, 180:
			case 90, 270:
				cw, ch = ch, cw
			default:
				return 0, 0, fmt.Errorf("%w: unsupported rotation %d", ErrInvalidOperation, op.Degrees)
			}
		case "flip":
			if op.Axis != "h" && op.Axis != "v" {
				return 0, 0, fmt.Errorf("%w: unsupported flip axis %q", ErrInvalidOperation, op.Axis)
			}
		case "crop":
			if op.W <= 0 || op.H <= 0 || op.X < 0 || op.Y < 0 || op.X+op.W > cw || op.Y+op.H > ch {
				return 0, 0, fmt.Errorf("%w: crop %d,%d %dx%d outside %dx%d", ErrInvalidOperation, op.X, op.Y, op.W, op.H, cw, ch)
			}
			cw, ch = op.W, op.H
		case "resize":
			if op.Width <= 0 || op.Height <= 0 {
				return 0, 0, fmt.Errorf("%w: resize dimensions must be positive", ErrInvalidOperation)
			}
			cw, ch = op.Width, op.Height
		default:
			return 0, 0, fmt.Errorf("%w: unknown operation %q", ErrInvalidOperation, op.Type)
		}
		if cw <= 0 || ch <= 0 || int64(cw)*int64(ch) > MaxPixels || cw > MaxSide || ch > MaxSide {
			return 0, 0, fmt.Errorf("%w: step %d result %dx%d exceeds limits", ErrInvalidOperation, i+1, cw, ch)
		}
	}
	return cw, ch, nil
}

func normDegrees(d int) int {
	d %= 360
	if d < 0 {
		d += 360
	}
	// Snap awkward values instead of silently accepting them.
	if d%90 != 0 {
		return -1
	}
	return d
}

// ToNRGBA converts any image to a straight-alpha *image.NRGBA.
func ToNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(dst, dst.Bounds(), src, b.Min, xdraw.Src)
	return dst
}

// ApplyOrientation applies an EXIF orientation tag (1-8) to img.
func ApplyOrientation(img image.Image, orientation int) *image.NRGBA {
	n := ToNRGBA(img)
	switch orientation {
	case 2:
		return FlipH(n)
	case 3:
		return RotateDegrees(n, 180)
	case 4:
		return FlipV(n)
	case 5:
		return FlipH(RotateDegrees(n, 90))
	case 6:
		return RotateDegrees(n, 90)
	case 7:
		return FlipH(RotateDegrees(n, 270))
	case 8:
		return RotateDegrees(n, 270)
	default:
		return n
	}
}

// RotateDegrees rotates clockwise by 90, 180 or 270 degrees.
func RotateDegrees(src *image.NRGBA, degrees int) *image.NRGBA {
	degrees = normDegrees(degrees)
	if degrees < 0 || degrees == 0 {
		return src
	}
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	var dw, dh int
	if degrees == 180 {
		dw, dh = sw, sh
	} else {
		dw, dh = sh, sw
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			si := y*src.Stride + x*4
			var dx, dy int
			switch degrees {
			case 90:
				dx = sh - 1 - y
				dy = x
			case 180:
				dx = sw - 1 - x
				dy = sh - 1 - y
			case 270:
				dx = y
				dy = sw - 1 - x
			}
			di := dy*dst.Stride + dx*4
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

// FlipH mirrors the image horizontally.
func FlipH(src *image.NRGBA) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			si := y*src.Stride + x*4
			di := y*dst.Stride + (sw-1-x)*4
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

// FlipV mirrors the image vertically.
func FlipV(src *image.NRGBA) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	for y := 0; y < sh; y++ {
		copy(dst.Pix[y*dst.Stride:(y+1)*dst.Stride], src.Pix[(sh-1-y)*src.Stride:(sh-y)*src.Stride])
	}
	return dst
}

// Crop extracts rect from src.
func Crop(src *image.NRGBA, x, y, w, h int) (*image.NRGBA, error) {
	b := src.Bounds()
	if w <= 0 || h <= 0 || x < 0 || y < 0 || x+w > b.Dx() || y+h > b.Dy() {
		return nil, fmt.Errorf("%w: invalid crop", ErrInvalidOperation)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for row := 0; row < h; row++ {
		si := (y+row)*src.Stride + x*4
		di := row * dst.Stride
		copy(dst.Pix[di:di+w*4], src.Pix[si:si+w*4])
	}
	return dst, nil
}

// Resize rescales src to width x height using Catmull-Rom filtering.
func Resize(src *image.NRGBA, width, height int) (*image.NRGBA, error) {
	if width <= 0 || height <= 0 || int64(width)*int64(height) > MaxPixels || width > MaxSide || height > MaxSide {
		return nil, fmt.Errorf("%w: invalid resize %dx%d", ErrInvalidOperation, width, height)
	}
	if width == src.Bounds().Dx() && height == src.Bounds().Dy() {
		return src, nil
	}
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst, nil
}

// ApplyOps runs ops sequentially on a full-resolution image.
func ApplyOps(base image.Image, ops []Op) (*image.NRGBA, error) {
	n := ToNRGBA(base)
	if _, _, err := ApplyDimensions(n.Rect.Dx(), n.Rect.Dy(), ops); err != nil {
		return nil, err
	}
	return applyOpsScaled(n, ops, 1)
}

func applyOpsScaled(cur *image.NRGBA, ops []Op, scale float64) (*image.NRGBA, error) {
	if scale <= 0 {
		scale = 1
	}
	if len(ops) > maxOps {
		return nil, fmt.Errorf("%w: too many operations", ErrInvalidOperation)
	}
	var err error
	for i, op := range ops {
		switch op.Type {
		case "rotate":
			switch normDegrees(op.Degrees) {
			case 0:
			case 90, 180, 270:
				cur = RotateDegrees(cur, op.Degrees)
			default:
				return nil, fmt.Errorf("%w: unsupported rotation %d", ErrInvalidOperation, op.Degrees)
			}
		case "flip":
			if op.Axis == "h" {
				cur = FlipH(cur)
			} else if op.Axis == "v" {
				cur = FlipV(cur)
			} else {
				return nil, fmt.Errorf("%w: unsupported flip axis %q", ErrInvalidOperation, op.Axis)
			}
		case "crop":
			x := int(math.Round(float64(op.X) * scale))
			y := int(math.Round(float64(op.Y) * scale))
			w := int(math.Round(float64(op.W) * scale))
			h := int(math.Round(float64(op.H) * scale))
			bw, bh := cur.Bounds().Dx(), cur.Bounds().Dy()
			if x < 0 {
				x = 0
			}
			if y < 0 {
				y = 0
			}
			if x > bw-1 {
				x = bw - 1
			}
			if y > bh-1 {
				y = bh - 1
			}
			if w < 1 {
				w = 1
			}
			if h < 1 {
				h = 1
			}
			if x+w > bw {
				w = bw - x
			}
			if y+h > bh {
				h = bh - y
			}
			cur, err = Crop(cur, x, y, w, h)
			if err != nil {
				return nil, err
			}
		case "resize":
			if op.Width <= 0 || op.Height <= 0 {
				return nil, fmt.Errorf("%w: resize dimensions must be positive", ErrInvalidOperation)
			}
			w := int(math.Round(float64(op.Width) * scale))
			h := int(math.Round(float64(op.Height) * scale))
			if w < 1 {
				w = 1
			}
			if h < 1 {
				h = 1
			}
			cur, err = Resize(cur, w, h)
			if err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%w: unknown operation %q", ErrInvalidOperation, op.Type)
		}
		if cur == nil {
			return nil, fmt.Errorf("%w: operation %d produced no image", ErrInvalidOperation, i+1)
		}
	}
	return cur, nil
}

// ApplyOpsPreview applies ops to a proxy image at proxyScale (preview pixels
// per full-resolution pixel) without letting any intermediate or final preview
// exceed ProxyMaxSide on its longest side. It returns the rendered preview and
// its effective scale relative to the full-resolution dimensions.
func ApplyOpsPreview(proxy *image.NRGBA, proxyScale float64, baseW, baseH int, ops []Op) (*image.NRGBA, float64, error) {
	if proxy == nil || proxy.Rect.Dx() <= 0 || proxy.Rect.Dy() <= 0 {
		return nil, 0, ErrInvalidImage
	}
	if baseW <= 0 || baseH <= 0 {
		return nil, 0, fmt.Errorf("%w: invalid base dimensions %dx%d", ErrInvalidOperation, baseW, baseH)
	}
	if proxyScale <= 0 {
		proxyScale = float64(proxy.Rect.Dx()) / float64(baseW)
	}
	if _, _, err := ApplyDimensions(baseW, baseH, ops); err != nil {
		return nil, 0, err
	}
	cur := proxy
	logicalW, logicalH := baseW, baseH
	scale := proxyScale
	for i, op := range ops {
		switch op.Type {
		case "rotate":
			deg := normDegrees(op.Degrees)
			if deg < 0 {
				return nil, 0, fmt.Errorf("%w: unsupported rotation %d", ErrInvalidOperation, op.Degrees)
			}
			cur = RotateDegrees(cur, deg)
			if deg == 90 || deg == 270 {
				logicalW, logicalH = logicalH, logicalW
			}
		case "flip":
			switch op.Axis {
			case "h":
				cur = FlipH(cur)
			case "v":
				cur = FlipV(cur)
			default:
				return nil, 0, fmt.Errorf("%w: unsupported flip axis %q", ErrInvalidOperation, op.Axis)
			}
		case "crop":
			sx := float64(cur.Rect.Dx()) / float64(logicalW)
			sy := float64(cur.Rect.Dy()) / float64(logicalH)
			x := int(math.Round(float64(op.X) * sx))
			y := int(math.Round(float64(op.Y) * sy))
			w := int(math.Round(float64(op.W) * sx))
			h := int(math.Round(float64(op.H) * sy))
			bw, bh := cur.Rect.Dx(), cur.Rect.Dy()
			if x < 0 {
				x = 0
			}
			if y < 0 {
				y = 0
			}
			if x > bw-1 {
				x = bw - 1
			}
			if y > bh-1 {
				y = bh - 1
			}
			if w < 1 {
				w = 1
			}
			if h < 1 {
				h = 1
			}
			if x+w > bw {
				w = bw - x
			}
			if y+h > bh {
				h = bh - y
			}
			var err error
			cur, err = Crop(cur, x, y, w, h)
			if err != nil {
				return nil, 0, err
			}
			logicalW, logicalH = op.W, op.H
			scale = float64(cur.Rect.Dx()) / float64(logicalW)
		case "resize":
			if op.Width <= 0 || op.Height <= 0 {
				return nil, 0, fmt.Errorf("%w: resize dimensions must be positive", ErrInvalidOperation)
			}
			maxSide := max(op.Width, op.Height)
			targetScale := scale
			if capScale := float64(ProxyMaxSide) / float64(maxSide); targetScale > capScale {
				targetScale = capScale
			}
			w := int(math.Round(float64(op.Width) * targetScale))
			h := int(math.Round(float64(op.Height) * targetScale))
			if w < 1 {
				w = 1
			}
			if h < 1 {
				h = 1
			}
			if w > ProxyMaxSide {
				w = ProxyMaxSide
			}
			if h > ProxyMaxSide {
				h = ProxyMaxSide
			}
			var err error
			cur, err = Resize(cur, w, h)
			if err != nil {
				return nil, 0, err
			}
			logicalW, logicalH = op.Width, op.Height
			scale = float64(w) / float64(logicalW)
		default:
			return nil, 0, fmt.Errorf("%w: unknown operation %q (step %d)", ErrInvalidOperation, op.Type, i+1)
		}
		if cur == nil {
			return nil, 0, fmt.Errorf("%w: operation %d produced no image", ErrInvalidOperation, i+1)
		}
	}
	return cur, scale, nil
}

// Flatten composites img over bg into an opaque *image.NRGBA.
func Flatten(img *image.NRGBA, bg color.NRGBA) *image.NRGBA {
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			si := y*img.Stride + x*4
			a := uint32(img.Pix[si+3])
			inv := 255 - a
			di := y*dst.Stride + x*4
			dst.Pix[di+0] = uint8((uint32(img.Pix[si+0])*a + uint32(bg.R)*inv + 127) / 255)
			dst.Pix[di+1] = uint8((uint32(img.Pix[si+1])*a + uint32(bg.G)*inv + 127) / 255)
			dst.Pix[di+2] = uint8((uint32(img.Pix[si+2])*a + uint32(bg.B)*inv + 127) / 255)
			dst.Pix[di+3] = 255
		}
	}
	return dst
}

// ParseHexColor parses "#RRGGBB" (or "#RGB" / "RRGGBB") into an opaque color.
func ParseHexColor(s string) (color.NRGBA, bool) {
	s = trimHexPrefix(s)
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	var r, g, b uint8
	if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: r, G: g, B: b, A: 255}, true
}

func trimHexPrefix(s string) string {
	s = trimSpaces(s)
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	return s
}

func trimSpaces(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

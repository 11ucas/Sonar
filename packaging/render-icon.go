//go:build ignore

// Deterministic macOS app icon renderer: rasterizes packaging/icon.svg into
// packaging/icon-1024.png using Apple HIG proportions (824x824 squircle centered
// inside a 1024x1024 canvas with a soft outer drop shadow) and syncs
// website/public/favicon.svg.
//
// Usage:
//
//	CGO_ENABLED=0 go run ./packaging/render-icon.go
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
)

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatalf("getwd: %v", err)
	}

	svgPath := filepath.Join(root, "packaging", "icon.svg")
	svgBytes, err := os.ReadFile(svgPath)
	if err != nil {
		fatalf("read %s: %v", svgPath, err)
	}

	parsed, err := ui.ParseSVG(svgBytes)
	if err != nil {
		fatalf("parse %s: %v", svgPath, err)
	}
	if unsup := parsed.Unsupported(); len(unsup) > 0 {
		fatalf("%s contains SVG features unsupported by MyGo: %v", svgPath, unsup)
	}

	const outSize = 1024
	// packaging/icon.svg squircle occupies 464/512 of its viewBox.
	// Scale so the squircle fills Apple HIG's 824/1024 proportion in the 1024px canvas.
	svgDrawSize := int(math.Round(float64(outSize) * (824.0 / 1024.0) / (464.0 / 512.0)))
	hi := parsed.Image(svgDrawSize*2, svgDrawSize*2, color.Black)
	icon := image.NewRGBA(image.Rect(0, 0, svgDrawSize, svgDrawSize))
	xdraw.CatmullRom.Scale(icon, icon.Bounds(), hi, hi.Bounds(), draw.Over, nil)

	canvas := image.NewRGBA(image.Rect(0, 0, outSize, outSize))
	offX := (outSize - svgDrawSize) / 2
	offY := (outSize - svgDrawSize) / 2

	shadow := image.NewRGBA(image.Rect(0, 0, outSize, outSize))
	shiftY := int(math.Round(float64(outSize) * 0.015))
	for y := 0; y < svgDrawSize; y++ {
		for x := 0; x < svgDrawSize; x++ {
			a := icon.RGBAAt(x, y).A
			if a == 0 {
				continue
			}
			dx := offX + x
			dy := offY + y + shiftY
			if dx >= 0 && dx < outSize && dy >= 0 && dy < outSize {
				shadow.SetRGBA(dx, dy, color.RGBA{0, 0, 0, uint8(float64(a) * 0.25)})
			}
		}
	}
	radius := max(2, int(math.Round(float64(outSize)*0.020)))
	blurAlpha(shadow, radius)
	blurAlpha(shadow, radius)
	blurAlpha(shadow, radius)

	draw.Draw(canvas, canvas.Bounds(), shadow, image.Point{}, draw.Over)
	draw.Draw(canvas, image.Rect(offX, offY, offX+svgDrawSize, offY+svgDrawSize), icon, image.Point{}, draw.Over)

	pngPath := filepath.Join(root, "packaging", "icon-1024.png")
	f, err := os.Create(pngPath)
	if err != nil {
		fatalf("create %s: %v", pngPath, err)
	}
	if err := png.Encode(f, canvas); err != nil {
		f.Close()
		fatalf("encode %s: %v", pngPath, err)
	}
	if err := f.Close(); err != nil {
		fatalf("close %s: %v", pngPath, err)
	}

	faviconPath := filepath.Join(root, "website", "public", "favicon.svg")
	if err := os.WriteFile(faviconPath, svgBytes, 0o644); err != nil {
		fatalf("write %s: %v", faviconPath, err)
	}

	fmt.Printf("Rendered %s (%dx%d) and synced %s\n", pngPath, outSize, outSize, faviconPath)
}

func blurAlpha(img *image.RGBA, radius int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	tmp := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		sum, count := 0, 0
		for x := 0; x <= radius && x < w; x++ {
			sum += int(img.Pix[y*img.Stride+x*4+3])
			count++
		}
		for x := 0; x < w; x++ {
			tmp[y*w+x] = uint8(sum / count)
			if x-radius >= 0 {
				sum -= int(img.Pix[y*img.Stride+(x-radius)*4+3])
				count--
			}
			if x+radius+1 < w {
				sum += int(img.Pix[y*img.Stride+(x+radius+1)*4+3])
				count++
			}
		}
	}
	for x := 0; x < w; x++ {
		sum, count := 0, 0
		for y := 0; y <= radius && y < h; y++ {
			sum += int(tmp[y*w+x])
			count++
		}
		for y := 0; y < h; y++ {
			a := uint8(sum / count)
			p := y*img.Stride + x*4
			img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = 0, 0, 0, a
			if y-radius >= 0 {
				sum -= int(tmp[(y-radius)*w+x])
				count--
			}
			if y+radius+1 < h {
				sum += int(tmp[(y+radius+1)*w+x])
				count++
			}
		}
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "render-icon: "+format+"\n", args...)
	os.Exit(1)
}

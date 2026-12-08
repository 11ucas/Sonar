//go:build ignore

// Deterministic brand logo renderer: rasterizes packaging/logo-light.svg and
// packaging/logo-dark.svg into high-resolution transparent PNGs
// (packaging/logo-light.png and packaging/logo-dark.png, 1380x336 @3x).
//
// Usage:
//
//	CGO_ENABLED=0 go run ./packaging/render-logo.go
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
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

	const (
		outW = 1380
		outH = 336
	)

	variants := []string{"logo-light", "logo-dark"}
	for _, name := range variants {
		svgPath := filepath.Join(root, "packaging", name+".svg")
		pngPath := filepath.Join(root, "packaging", name+".png")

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

		hi := parsed.Image(outW*2, outH*2, color.Black)
		dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), hi, hi.Bounds(), draw.Over, nil)

		f, err := os.Create(pngPath)
		if err != nil {
			fatalf("create %s: %v", pngPath, err)
		}
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(f, dst); err != nil {
			f.Close()
			fatalf("encode %s: %v", pngPath, err)
		}
		if err := f.Close(); err != nil {
			fatalf("close %s: %v", pngPath, err)
		}

		fmt.Printf("Rendered %s (%dx%d)\n", pngPath, outW, outH)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "render-logo: "+format+"\n", args...)
	os.Exit(1)
}

//go:build ignore

// Renders packaging/icon-1024.png into a multi-resolution Windows packaging/icon.ico
// used by the NSIS installer, shortcuts, and Add/Remove Programs entry.
//
// Usage:
//
//	CGO_ENABLED=0 go run ./packaging/render-ico.go
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

type icoEntry struct {
	size int
	data []byte
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatalf("getwd: %v", err)
	}
	srcPath := filepath.Join(root, "packaging", "icon-1024.png")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		fatalf("read %s: %v", srcPath, err)
	}
	base, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		fatalf("decode %s: %v", srcPath, err)
	}

	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	entries := make([]icoEntry, 0, len(sizes))
	for _, size := range sizes {
		img := resize(base, size)
		var data []byte
		if size >= 256 {
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				fatalf("encode png %d: %v", size, err)
			}
			data = buf.Bytes()
		} else {
			data = encodeDIB(img)
		}
		entries = append(entries, icoEntry{size: size, data: data})
	}

	var out bytes.Buffer
	// ICONDIR
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1)) // type: icon
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(entries)))
	offset := 6 + 16*len(entries)
	for _, entry := range entries {
		dim := byte(entry.size)
		if entry.size >= 256 {
			dim = 0
		}
		out.WriteByte(dim)                                      // width
		out.WriteByte(dim)                                      // height
		out.WriteByte(0)                                        // color count
		out.WriteByte(0)                                        // reserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))  // planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32)) // bit count
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(entry.data)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(entry.data)
	}
	for _, entry := range entries {
		out.Write(entry.data)
	}

	outPath := filepath.Join(root, "packaging", "icon.ico")
	if err := os.WriteFile(outPath, out.Bytes(), 0o644); err != nil {
		fatalf("write %s: %v", outPath, err)
	}
	fmt.Printf("Rendered %s (%d bytes, sizes %v)\n", outPath, out.Len(), sizes)
}

func resize(src image.Image, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return dst
}

// encodeDIB writes a 32-bit bottom-up DIB with an all-zero AND mask, matching
// the classic Windows icon pixel format expected by NSIS and older shells.
func encodeDIB(img *image.NRGBA) []byte {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	maskRow := ((w + 31) / 32) * 4
	xorSize := w * h * 4
	andSize := maskRow * h
	var buf bytes.Buffer
	// BITMAPINFOHEADER
	_ = binary.Write(&buf, binary.LittleEndian, uint32(40))
	_ = binary.Write(&buf, binary.LittleEndian, int32(w))
	_ = binary.Write(&buf, binary.LittleEndian, int32(h*2)) // XOR + AND masks
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))  // planes
	_ = binary.Write(&buf, binary.LittleEndian, uint16(32)) // bit count
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))  // BI_RGB
	_ = binary.Write(&buf, binary.LittleEndian, uint32(xorSize+andSize))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	// XOR mask, bottom-up BGRA
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	// AND mask, bottom-up, zeroed for 32-bit alpha icons
	zeros := make([]byte, maskRow)
	for y := 0; y < h; y++ {
		buf.Write(zeros)
	}
	return buf.Bytes()
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "render-ico: "+format+"\n", args...)
	os.Exit(1)
}

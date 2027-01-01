package imageedit

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	xwebp "golang.org/x/image/webp"
)

func testNRGBA(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 20), G: uint8(y * 20), B: 80, A: 255})
		}
	}
	return img
}

func makeTestTIFFExif(orientation int, width, height int) []byte {
	bo := binary.LittleEndian
	buf := bytes.NewBuffer(nil)
	buf.WriteString("II")
	_ = binary.Write(buf, bo, uint16(42))
	_ = binary.Write(buf, bo, uint32(8))
	// IFD0: orientation + ExifIFD pointer
	_ = binary.Write(buf, bo, uint16(2))
	// Orientation entry
	_ = binary.Write(buf, bo, uint16(0x0112))
	_ = binary.Write(buf, bo, uint16(3))
	_ = binary.Write(buf, bo, uint32(1))
	_ = binary.Write(buf, bo, uint16(orientation))
	_ = binary.Write(buf, bo, uint16(0))
	// ExifIFD pointer at offset 8 + 2 + 24 + 4 = 38
	exifOff := uint32(38)
	_ = binary.Write(buf, bo, uint16(0x8769))
	_ = binary.Write(buf, bo, uint16(4))
	_ = binary.Write(buf, bo, uint32(1))
	_ = binary.Write(buf, bo, exifOff)
	// next IFD (thumbnail) pointer - non-zero to verify removal
	_ = binary.Write(buf, bo, uint32(1000))
	// Exif IFD
	_ = binary.Write(buf, bo, uint16(2))
	_ = binary.Write(buf, bo, uint16(0xA002))
	_ = binary.Write(buf, bo, uint16(4))
	_ = binary.Write(buf, bo, uint32(1))
	_ = binary.Write(buf, bo, uint32(width))
	_ = binary.Write(buf, bo, uint16(0xA003))
	_ = binary.Write(buf, bo, uint16(4))
	_ = binary.Write(buf, bo, uint32(1))
	_ = binary.Write(buf, bo, uint32(height))
	_ = binary.Write(buf, bo, uint32(0))
	return buf.Bytes()
}

func injectJPEGMetadata(plain []byte, segments ...[]byte) []byte {
	var out bytes.Buffer
	out.Write(plain[:2])
	for _, s := range segments {
		out.Write(s)
	}
	out.Write(plain[2:])
	return out.Bytes()
}

func makeJPEGWithMeta(t *testing.T, img image.Image, meta Metadata, orientation int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var segs [][]byte
	if orientation != 0 && orientation != 1 {
		exif := NormalizeEXIF(makeTestTIFFExif(1, w, h), w, h)
		// set orientation back after Normalize
		setTIFFOrientation(exif, orientation)
		segs = append(segs, jpegExifSegment(exif))
	}
	if len(meta.XMP) > 0 {
		segs = append(segs, jpegXMPSegment(meta.XMP))
	}
	if len(meta.IPTC) > 0 {
		segs = append(segs, jpegIPTCSegment(meta.IPTC))
	}
	if len(meta.ICC) > 0 {
		segs = append(segs, jpegICCSegments(meta.ICC))
	}
	return injectJPEGMetadata(buf.Bytes(), segs...)
}

func setTIFFOrientation(tiff []byte, orientation int) {
	if len(tiff) < 8 {
		return
	}
	var bo binary.ByteOrder = binary.LittleEndian
	if string(tiff[:2]) == "MM" {
		bo = binary.BigEndian
	}
	off := int(bo.Uint32(tiff[4:8]))
	count := int(bo.Uint16(tiff[off : off+2]))
	for i := 0; i < count; i++ {
		e := off + 2 + i*12
		if bo.Uint16(tiff[e:e+2]) == 0x0112 {
			bo.PutUint16(tiff[e+8:e+10], uint16(orientation))
			return
		}
	}
}

func TestInspectFormatsAndAnimation(t *testing.T) {
	img := testNRGBA(8, 6)
	var jpg, pngBuf bytes.Buffer
	if err := jpeg.Encode(&jpg, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if info := Inspect(jpg.Bytes()); !info.Editable || info.Format != FormatJPEG || info.Width != 8 || info.Height != 6 {
		t.Fatalf("unexpected jpeg info: %+v", info)
	}
	if info := Inspect(pngBuf.Bytes()); !info.Editable || info.Format != FormatPNG {
		t.Fatalf("unexpected png info: %+v", info)
	}
	// Unsupported formats
	for _, tc := range []struct {
		data   []byte
		format string
	}{
		{[]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00"), "heic"},
		{[]byte("\x00\x00\x00\x1cftypavif\x00\x00\x00\x00"), "avif"},
		{[]byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>"), "svg"},
		{[]byte("II*\x00\x08\x00\x00\x00"), "tiff"},
	} {
		info := Inspect(tc.data)
		if info.Format != tc.format || info.Editable || info.Reason != ReasonUnsupported {
			t.Fatalf("expected unsupported %s, got %+v", tc.format, info)
		}
	}
	// Animated GIF
	pal := color.Palette{color.Black, color.White}
	g := &gif.GIF{}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f1.SetColorIndex(0, 0, 1)
	g.Image = []*image.Paletted{f1, f2}
	g.Delay = []int{10, 10}
	var anim bytes.Buffer
	if err := gif.EncodeAll(&anim, g); err != nil {
		t.Fatal(err)
	}
	gi := Inspect(anim.Bytes())
	if !gi.Animated || gi.Editable || gi.Reason != ReasonAnimated || gi.Frames != 2 {
		t.Fatalf("expected animated gif rejected, got %+v", gi)
	}
	// Static GIF editable
	g1 := &gif.GIF{Image: []*image.Paletted{f1}, Delay: []int{0}}
	var single bytes.Buffer
	if err := gif.EncodeAll(&single, g1); err != nil {
		t.Fatal(err)
	}
	if si := Inspect(single.Bytes()); !si.Editable || si.Format != FormatGIF || si.Animated {
		t.Fatalf("expected static gif editable, got %+v", si)
	}
}

func TestAnimatedWebPDetection(t *testing.T) {
	// Build a minimal VP8X webp container with the animation flag.
	vp8x := make([]byte, 10)
	vp8x[0] = 0x12 // animation + alpha
	vp8x[4] = 3
	vp8x[7] = 2
	payload := append(makeRIFFChunk("VP8X", vp8x), makeRIFFChunk("ANIM", make([]byte, 6))...)
	data := make([]byte, 12)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(4+len(payload)))
	copy(data[8:], "WEBP")
	data = append(data, payload...)
	info := Inspect(data)
	if !info.Animated || info.Reason != ReasonAnimated || info.Width != 4 || info.Height != 3 || !info.HasAlpha {
		t.Fatalf("unexpected animated webp info: %+v", info)
	}
}

func TestTooLargeRejectedFromHeader(t *testing.T) {
	// Craft a valid PNG header with 20000 x 6000 = 120 MP.
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], 20000)
	binary.BigEndian.PutUint32(ihdr[4:8], 6000)
	ihdr[8] = 8
	ihdr[9] = 6
	buf.Write(makePNGChunk("IHDR", ihdr))
	info := Inspect(buf.Bytes())
	if info.Editable || info.Reason != ReasonTooLarge {
		t.Fatalf("expected too_large, got %+v", info)
	}
}

func TestOrientationNormalizedAndMetadataUpdated(t *testing.T) {
	img := testNRGBA(6, 4)
	// Make a distinguishing corner: top-left red.
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	meta := Metadata{
		XMP:  []byte("<x:xmpmeta>hello</x:xmpmeta>"),
		IPTC: []byte("Photoshop 3.0\x00iptcdata"),
		ICC:  []byte("fake-icc-profile-bytes-1234567890"),
	}
	jpgData := makeJPEGWithMeta(t, img, meta, 6) // 90 CW on decode
	info := Inspect(jpgData)
	if info.Width != 4 || info.Height != 6 || info.Orientation != 6 {
		t.Fatalf("expected oriented 4x6 from tag 6, got %+v", info)
	}
	doc, err := Decode(jpgData)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Base.Rect.Dx() != 4 || doc.Base.Rect.Dy() != 6 {
		t.Fatalf("decoded dims %v", doc.Base.Rect)
	}
	// The old top-left pixel should move to top-right after 90 CW rotation.
	got := doc.Base.NRGBAAt(3, 0)
	if got.R > 200 || got.G > 100 {
		t.Fatalf("expected red corner at (3,0), got %+v", got)
	}
	// Encode as JPEG keeping metadata and inspect it.
	out, err := EncodeBytes(doc.Base, doc.Meta, ExportOptions{Format: FormatJPEG, Quality: 90, KeepMetadata: true})
	if err != nil {
		t.Fatal(err)
	}
	outInfo := Inspect(out)
	if outInfo.Orientation != 1 || outInfo.Width != 4 || outInfo.Height != 6 {
		t.Fatalf("expected orientation reset after save, got %+v", outInfo)
	}
	outMeta, _, _ := ParseMetadata(FormatJPEG, out)
	if len(outMeta.ICC) == 0 || string(outMeta.ICC) != string(meta.ICC) {
		t.Fatalf("expected ICC preserved, got %v", outMeta.ICC)
	}
	if string(outMeta.XMP) != string(meta.XMP) || len(outMeta.IPTC) == 0 {
		t.Fatalf("expected XMP/IPTC preserved: xmp=%q iptc=%q", outMeta.XMP, outMeta.IPTC)
	}
	if exifOrientation(outMeta.EXIF) != 1 {
		t.Fatalf("expected EXIF orientation tag 1, got %d", exifOrientation(outMeta.EXIF))
	}
	// IFD1 thumbnail pointer must be cleared.
	nextOff := binary.LittleEndian.Uint32(outMeta.EXIF[34:38])
	if nextOff != 0 {
		t.Fatalf("expected thumbnail IFD removed, got %d", nextOff)
	}
	// Dimensions updated in ExifIFD
	if w, h := extractTIFFDims(outMeta.EXIF); w != 4 || h != 6 {
		t.Fatalf("expected EXIF dims 4x6, got %dx%d", w, h)
	}
	// KeepMetadata false strips metadata but retains ICC.
	out2, err := EncodeBytes(doc.Base, doc.Meta, ExportOptions{Format: FormatJPEG, Quality: 85, KeepMetadata: false})
	if err != nil {
		t.Fatal(err)
	}
	m2, _, _ := ParseMetadata(FormatJPEG, out2)
	if len(m2.EXIF) != 0 || len(m2.XMP) != 0 || len(m2.IPTC) != 0 {
		t.Fatalf("expected metadata stripped: %+v", m2)
	}
	if string(m2.ICC) != string(meta.ICC) {
		t.Fatalf("expected ICC kept even when metadata disabled")
	}
}

func extractTIFFDims(tiff []byte) (int, int) {
	if len(tiff) < 8 {
		return 0, 0
	}
	bo := binary.LittleEndian
	off0 := int(bo.Uint32(tiff[4:8]))
	count := int(bo.Uint16(tiff[off0 : off0+2]))
	exifOff := 0
	for i := 0; i < count; i++ {
		e := off0 + 2 + i*12
		if bo.Uint16(tiff[e:e+2]) == 0x8769 {
			exifOff = int(bo.Uint32(tiff[e+8 : e+12]))
		}
	}
	if exifOff == 0 {
		return 0, 0
	}
	c := int(bo.Uint16(tiff[exifOff : exifOff+2]))
	var w, h int
	for i := 0; i < c; i++ {
		e := exifOff + 2 + i*12
		tag := bo.Uint16(tiff[e : e+2])
		if tag == 0xA002 {
			w = int(bo.Uint32(tiff[e+8 : e+12]))
		}
		if tag == 0xA003 {
			h = int(bo.Uint32(tiff[e+8 : e+12]))
		}
	}
	return w, h
}

func TestOpsAndAlphaFlatten(t *testing.T) {
	img := testNRGBA(4, 3)
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 0})
	ops := []Op{
		{Type: "rotate", Degrees: 90},
		{Type: "flip", Axis: "h"},
		{Type: "crop", X: 0, Y: 0, W: 2, H: 2},
		{Type: "resize", Width: 4, Height: 5},
	}
	w, h, err := ApplyDimensions(4, 3, ops)
	if err != nil || w != 4 || h != 5 {
		t.Fatalf("dims %dx%d err %v", w, h, err)
	}
	out, err := ApplyOps(img, ops)
	if err != nil {
		t.Fatal(err)
	}
	if out.Rect.Dx() != 4 || out.Rect.Dy() != 5 {
		t.Fatalf("unexpected result rect %v", out.Rect)
	}
	// Invalid crop rejected
	if _, err := ApplyOps(img, []Op{{Type: "crop", X: 3, Y: 0, W: 4, H: 1}}); err == nil {
		t.Fatal("expected invalid crop error")
	}
	if _, _, err := ApplyDimensions(4, 3, []Op{{Type: "resize", Width: MaxSide + 1, Height: 1}}); err == nil {
		t.Fatal("expected resize limit error")
	}
	// Alpha flatten to JPEG background white
	alpha := image.NewNRGBA(image.Rect(0, 0, 8, 1))
	for x := 0; x < 6; x++ {
		alpha.SetNRGBA(x, 0, color.NRGBA{R: 255, A: 0})
	}
	alpha.SetNRGBA(6, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
	flat := Flatten(alpha, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	if p := flat.NRGBAAt(0, 0); p.R != 255 || p.G != 255 || p.B != 255 || p.A != 255 {
		t.Fatalf("transparent pixel should flatten to white: %+v", p)
	}
	if p := flat.NRGBAAt(6, 0); p.R != 255 || p.G != 127 || p.B != 127 || p.A != 255 {
		t.Fatalf("semi-transparent red over white unexpected: %+v", p)
	}
	var jpg bytes.Buffer
	if err := Encode(&jpg, alpha, Metadata{}, ExportOptions{Format: FormatJPEG, Quality: 95}); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(jpg.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := dec.At(2, 0).RGBA()
	if r>>8 < 230 || g>>8 < 230 || b>>8 < 230 {
		t.Fatalf("expected white background in jpeg, got %d,%d,%d", r>>8, g>>8, b>>8)
	}
}

func TestPNGAndWebPRoundTripMetadata(t *testing.T) {
	img := testNRGBA(5, 4)
	icc := []byte("test-icc-profile-data-0123456789")
	xmp := []byte("<xmp>hello</xmp>")
	exif := makeTestTIFFExif(1, 5, 4)
	// PNG with iCCP, eXIf, tEXt
	var pbuf bytes.Buffer
	chunks := [][]byte{makePNGiCCP(icc), makePNGChunk("eXIf", exif), makePNGChunk("tEXt", []byte("Comment\x00kept"))}
	if err := (&png.Encoder{}).Encode(&insertAfterIHDRWriter{w: &pbuf, chunks: chunks}, img); err != nil {
		t.Fatal(err)
	}
	doc, err := Decode(pbuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if string(doc.Meta.ICC) != string(icc) || len(doc.Meta.EXIF) == 0 || len(doc.Meta.PNGText) != 1 {
		t.Fatalf("png metadata parse failed: %+v", doc.Meta)
	}
	outPNG, err := EncodeBytes(doc.Base, doc.Meta, ExportOptions{Format: FormatPNG, KeepMetadata: true})
	if err != nil {
		t.Fatal(err)
	}
	mdoc, err := Decode(outPNG)
	if err != nil {
		t.Fatalf("encoded png invalid: %v", err)
	}
	if string(mdoc.Meta.ICC) != string(icc) || len(mdoc.Meta.EXIF) == 0 || len(mdoc.Meta.PNGText) != 1 {
		t.Fatalf("png metadata not preserved: %+v", mdoc.Meta)
	}
	// Roundtrip through WebP with metadata.
	meta := Metadata{ICC: icc, EXIF: exif, XMP: xmp}
	outWebP, err := EncodeBytes(img, meta, ExportOptions{Format: FormatWebP, Quality: 80, KeepMetadata: true})
	if err != nil {
		t.Fatalf("webp encode: %v", err)
	}
	if format := DetectFormat(outWebP); format != FormatWebP {
		t.Fatalf("expected webp output, got %s", format)
	}
	webpInfo := Inspect(outWebP)
	if !webpInfo.Editable || webpInfo.Width != 5 || webpInfo.Height != 4 {
		t.Fatalf("encoded webp not editable: %+v", webpInfo)
	}
	wmeta, _, _ := ParseMetadata(FormatWebP, outWebP)
	if string(wmeta.ICC) != string(icc) || string(wmeta.XMP) != string(xmp) || len(wmeta.EXIF) == 0 {
		t.Fatalf("webp metadata not preserved: %+v", wmeta)
	}
	// Metadata stripped but ICC kept
	outStripped, err := EncodeBytes(img, meta, ExportOptions{Format: FormatWebP, Quality: 80, KeepMetadata: false})
	if err != nil {
		t.Fatal(err)
	}
	smeta, _, _ := ParseMetadata(FormatWebP, outStripped)
	if len(smeta.EXIF) != 0 || len(smeta.XMP) != 0 || string(smeta.ICC) != string(icc) {
		t.Fatalf("expected stripped webp metadata with ICC kept: %+v", smeta)
	}
}

func TestProxyAndEstimate(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 800, 400))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	doc, err := Decode(jpg.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := MakeProxy(doc, 200)
	if err != nil {
		t.Fatal(err)
	}
	if proxy.Rect.Dx() != 200 || proxy.Rect.Dy() != 100 {
		t.Fatalf("unexpected proxy dims %v", proxy.Rect)
	}
	scale := float64(proxy.Rect.Dx()) / float64(doc.Info.Width)
	ops := []Op{{Type: "rotate", Degrees: 90}, {Type: "crop", X: 100, Y: 100, W: 300, H: 200}}
	preview, pscale, err := ApplyOpsPreview(proxy, scale, doc.Info.Width, doc.Info.Height, ops)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Rect.Dx() != 75 || preview.Rect.Dy() != 50 || pscale != 0.25 {
		t.Fatalf("unexpected preview %v scale %v", preview.Rect, pscale)
	}
	est, err := EstimateDocumentBytes(proxy, scale, doc, ops, ExportOptions{Format: FormatJPEG, Quality: 80, KeepMetadata: true})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := Render(jpg.Bytes(), ops, ExportOptions{Format: FormatJPEG, Quality: 80, KeepMetadata: true})
	if err != nil {
		t.Fatal(err)
	}
	if est <= 0 || est > int64(len(actual))*4 || est < int64(len(actual))/4 {
		t.Fatalf("estimate %d wildly differs from actual %d", est, len(actual))
	}
	if got := Inspect(actual); got.Width != 300 || got.Height != 200 {
		t.Fatalf("render dims unexpected: %+v", got)
	}
}

func TestApplyOpsPreviewBoundsLargeResize(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 400, 50))
	for i := range base.Pix {
		base.Pix[i] = byte(i * 13)
	}
	if same, scale, err := ApplyOpsPreview(base, 1, 400, 50, nil); err != nil || same != base || scale != 1 {
		t.Fatalf("empty ops preview = %p scale=%v err=%v", same, scale, err)
	}
	ops := []Op{{Type: "resize", Width: 8000, Height: 1000}}
	preview, scale, err := ApplyOpsPreview(base, 1, 400, 50, ops)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Rect.Dx() != ProxyMaxSide || preview.Rect.Dy() != 512 {
		t.Fatalf("bounded preview dims = %v, want 4096x512", preview.Rect)
	}
	if math.Abs(scale-float64(ProxyMaxSide)/8000) > 1e-6 {
		t.Fatalf("bounded preview scale = %v", scale)
	}
	chain := append(ops, Op{Type: "crop", X: 4000, Y: 0, W: 4000, H: 500})
	cropped, cscale, err := ApplyOpsPreview(base, 1, 400, 50, chain)
	if err != nil {
		t.Fatal(err)
	}
	if cropped.Rect.Dx() != 2048 || cropped.Rect.Dy() != 256 || math.Abs(cscale-0.512) > 1e-6 {
		t.Fatalf("chained crop preview = %v scale=%v", cropped.Rect, cscale)
	}
	if _, _, err := ApplyOpsPreview(base, 1, 400, 50, []Op{{Type: "resize", Width: 20000, Height: 20000}}); !errors.Is(err, ErrInvalidOperation) {
		t.Fatalf("expected invalid operation for over-budget resize, got %v", err)
	}
	// Estimating the same resize must stay bounded and return a positive size.
	doc := &Document{Info: Info{Width: 400, Height: 50, Format: FormatPNG}, Meta: Metadata{}}
	est, err := EstimateDocumentBytes(base, 1, doc, ops, ExportOptions{Format: FormatPNG})
	if err != nil || est <= 0 {
		t.Fatalf("bounded estimate = %d err=%v", est, err)
	}
}

func TestNormalizeEXIFBigEndian(t *testing.T) {
	bo := binary.BigEndian
	var b bytes.Buffer
	b.WriteString("MM")
	_ = binary.Write(&b, bo, uint16(42))
	_ = binary.Write(&b, bo, uint32(8))
	_ = binary.Write(&b, bo, uint16(1))
	_ = binary.Write(&b, bo, uint16(0x0112))
	_ = binary.Write(&b, bo, uint16(3))
	_ = binary.Write(&b, bo, uint32(1))
	_ = binary.Write(&b, bo, uint16(8))
	_ = binary.Write(&b, bo, uint16(0))
	_ = binary.Write(&b, bo, uint32(0))
	tiff := b.Bytes()
	if exifOrientation(tiff) != 8 {
		t.Fatalf("expected orientation 8, got %d", exifOrientation(tiff))
	}
	out := NormalizeEXIF(tiff, 10, 20)
	if exifOrientation(out) != 1 {
		t.Fatalf("expected normalized orientation 1, got %d", exifOrientation(out))
	}
}

func TestEncodeToFileLeavesNoTempFiles(t *testing.T) {
	// Ensure Encode does not leave temporary files when writing to a file.
	dir := t.TempDir()
	path := filepath.Join(dir, "out.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Encode(f, testNRGBA(3, 3), Metadata{}, ExportOptions{Format: FormatPNG}); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("unexpected extra files: %v", entries)
	}
}

func TestEXIFOrientation5And7(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	o5 := ApplyOrientation(src, 5) // transpose: top red, bottom blue
	if o5.Rect.Dx() != 1 || o5.Rect.Dy() != 2 || o5.NRGBAAt(0, 0).R < 200 || o5.NRGBAAt(0, 1).B < 200 {
		t.Fatalf("orientation 5 transpose failed: rect=%v top=%+v bottom=%+v", o5.Rect, o5.NRGBAAt(0, 0), o5.NRGBAAt(0, 1))
	}
	o7 := ApplyOrientation(src, 7) // transverse: top blue, bottom red
	if o7.Rect.Dx() != 1 || o7.Rect.Dy() != 2 || o7.NRGBAAt(0, 0).B < 200 || o7.NRGBAAt(0, 1).R < 200 {
		t.Fatalf("orientation 7 transverse failed: rect=%v top=%+v bottom=%+v", o7.Rect, o7.NRGBAAt(0, 0), o7.NRGBAAt(0, 1))
	}
}

func TestWebPAlphaPreserved(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 40, A: uint8(40 + x*60)})
		}
	}
	out, err := EncodeBytes(img, Metadata{ICC: []byte("icc-profile")}, ExportOptions{Format: FormatWebP, Quality: 80, KeepMetadata: true})
	if err != nil {
		t.Fatalf("encode alpha webp: %v", err)
	}
	info := Inspect(out)
	if !info.Editable || !info.HasAlpha || info.Width != 4 {
		t.Fatalf("expected alpha webp editable, got %+v", info)
	}
	dec, err := xwebp.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode alpha webp: %v", err)
	}
	_, _, _, a := dec.At(3, 3).RGBA()
	if a>>8 < 180 || a>>8 > 255 {
		t.Fatalf("expected opaque corner alpha, got %d", a>>8)
	}
	_, _, _, a0 := dec.At(0, 0).RGBA()
	if a0>>8 > 100 {
		t.Fatalf("expected transparent corner alpha, got %d", a0>>8)
	}
	meta, _, _ := ParseMetadata(FormatWebP, out)
	if string(meta.ICC) != "icc-profile" {
		t.Fatalf("expected ICC preserved in alpha webp, got %q", meta.ICC)
	}
}

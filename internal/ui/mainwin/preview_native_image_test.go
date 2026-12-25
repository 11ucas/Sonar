package mainwin

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
	"mime"
)

func nativeTestPNGBytes(t *testing.T, w, h int, alpha bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*img.Stride + x*4
			img.Pix[i] = uint8(x * 255 / max(w, 1))
			img.Pix[i+1] = uint8(y * 255 / max(h, 1))
			img.Pix[i+2] = 128
			img.Pix[i+3] = 255
			if alpha && x < w/3 {
				img.Pix[i+3] = 96
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeNativeTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	if err := os.WriteFile(path, nativeTestPNGBytes(t, w, h, true), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeNativeTestSolidPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 40, 120, 200, 255
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func nativeTestJPEGBytes(t *testing.T, w, h, orientation int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= w/2 && y < h/2 {
				c = color.RGBA{G: 255, A: 255}
			} else if x < w/2 && y >= h/2 {
				c = color.RGBA{B: 255, A: 255}
			} else if x >= w/2 && y >= h/2 {
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if orientation > 1 {
		tiff := []byte{
			'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00,
			0x01, 0x00,
			0x12, 0x01, 0x03, 0x00,
			0x01, 0x00, 0x00, 0x00,
			byte(orientation), 0x00, 0x00, 0x00,
			0x00, 0x00, 0x00, 0x00,
		}
		payload := append([]byte("Exif\x00\x00"), tiff...)
		seg := []byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
		seg = append(seg, payload...)
		out := append([]byte{0xFF, 0xD8}, seg...)
		out = append(out, data[2:]...)
		data = out
	}
	return data
}

func nativeTestGIFBytes(t *testing.T, frames int) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	rect := image.Rect(0, 0, 4, 4)
	mk := func(dark bool) *image.Paletted {
		img := image.NewPaletted(rect, pal)
		if dark {
			for i := range img.Pix {
				img.Pix[i] = 1
			}
		}
		return img
	}
	if frames <= 1 {
		var buf bytes.Buffer
		if err := gif.Encode(&buf, mk(false), nil); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	var buf bytes.Buffer
	g := &gif.GIF{Image: []*image.Paletted{mk(false), mk(true)}, Delay: []int{10, 10}}
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeHugePNGHeader(t *testing.T, path string, w, h uint32) {
	t.Helper()
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 8
	ihdr[9] = 2
	writeChunk := func(buf *bytes.Buffer, typ string, data []byte) {
		_ = binary.Write(buf, binary.BigEndian, uint32(len(data)))
		buf.WriteString(typ)
		buf.Write(data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(data)
		_ = binary.Write(buf, binary.BigEndian, crc.Sum32())
	}
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	writeChunk(&buf, "IHDR", ihdr)
	writeChunk(&buf, "IDAT", nil)
	writeChunk(&buf, "IEND", nil)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nativeImageStubProvider reports image MIME types for the stub files so the
// preview plan resolves them like real providers do.
type nativeImageStubProvider struct {
	*nativeCodeStubProvider
}

func newNativeImageStubProvider(id provider.HostID, kind string, files map[string][]byte) *nativeImageStubProvider {
	return &nativeImageStubProvider{nativeCodeStubProvider: newNativeCodeStubProvider(id, kind, files)}
}

func (p *nativeImageStubProvider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	ent, err := p.nativeCodeStubProvider.Stat(ctx, path)
	if err != nil {
		return ent, err
	}
	if mt := mime.TypeByExtension(strings.ToLower(ent.Ext)); mt != "" {
		ent.MimeType = mt
	}
	return ent, nil
}

type failingOpenProvider struct {
	*nativeImageStubProvider
	openErr error
}

func (p *failingOpenProvider) OpenRead(context.Context, string, provider.ReadRange) (io.ReadCloser, int64, error) {
	return nil, 0, p.openErr
}

func TestNativeImagePlanClassificationAndStrictNative(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	pngPath := filepath.Join(tmp, "pic.png")
	writeNativeTestPNG(t, pngPath, 24, 16)
	entPNG, _ := app.statEntryForPreview(provider.LocalHostID, pngPath)
	plan := app.previewPlanForEntry(entPNG, app.eng.Preview.Resolve(entPNG))
	if plan.Kind != preview.KindNativeImage || plan.PluginID != "" || plan.Entry.Path != pngPath {
		t.Fatalf("png plan = %+v, want KindNativeImage", plan)
	}
	if resolved := app.eng.Preview.Resolve(entPNG); resolved.Kind == preview.KindWebView || resolved.PluginID == "sonar.media" {
		t.Fatalf("media plugin must no longer claim images, got %+v", resolved)
	}

	// Third-party plugins and explicit CLI adapters keep priority; sonar.media
	// WebView is never chosen for images.
	third := preview.Plan{Kind: preview.KindWebView, PluginID: "third.party", Entry: entPNG}
	if next, ok := nativeImagePlanForEntry(entPNG, third); ok || next.Kind != preview.KindWebView {
		t.Fatalf("third-party plugin plan must stay untouched: %+v ok=%v", next, ok)
	}
	mediaPlan := preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.media", Entry: entPNG}
	if next, ok := nativeImagePlanForEntry(entPNG, mediaPlan); !ok || next.Kind != preview.KindNativeImage {
		t.Fatalf("legacy sonar.media image plan must upgrade: %+v ok=%v", next, ok)
	}
	videoEnt := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(tmp, "clip.mp4"), Name: "clip.mp4", Ext: ".mp4", MimeType: "video/mp4"}
	if isImagePreviewEntry(videoEnt) {
		t.Fatal("video must not be treated as an image")
	}
	if got := app.previewPlanForEntry(videoEnt, app.eng.Preview.Resolve(videoEnt)); got.Kind != preview.KindWebView || got.PluginID != "sonar.media" {
		t.Fatalf("video plan = %+v, want sonar.media WebView", got)
	}

	// Direct fuzzy checks for classification boundaries.
	cases := []struct {
		info     imageedit.Info
		want     nativeImageStatus
		label    string
		animated bool
	}{
		{imageedit.Info{Format: imageedit.FormatPNG, Width: 10, Height: 10}, nativeImageReady, "", false},
		{imageedit.Info{Format: imageedit.FormatJPEG, Width: 10, Height: 10}, nativeImageReady, "", false},
		{imageedit.Info{Format: imageedit.FormatWebP, Width: 10, Height: 10}, nativeImageReady, "", false},
		{imageedit.Info{Format: imageedit.FormatBMP, Width: 10, Height: 10}, nativeImageReady, "", false},
		{imageedit.Info{Format: imageedit.FormatGIF, Width: 4, Height: 4}, nativeImageUnsupported, "GIF", false},
		{imageedit.Info{Format: imageedit.FormatGIF, Width: 4, Height: 4, Animated: true}, nativeImageUnsupported, "GIF", true},
		{imageedit.Info{Format: imageedit.FormatPNG, Width: 4, Height: 4, Animated: true}, nativeImageUnsupported, "APNG", true},
		{imageedit.Info{Format: imageedit.FormatWebP, Width: 4, Height: 4, Animated: true}, nativeImageUnsupported, "WebP", true},
		{imageedit.Info{Format: "svg"}, nativeImageUnsupported, "SVG", false},
		{imageedit.Info{Format: "ico"}, nativeImageUnsupported, "ICO", false},
		{imageedit.Info{Format: "heic", Width: 10, Height: 10}, nativeImageUnsupported, "HEIC", false},
		{imageedit.Info{Format: imageedit.FormatPNG, Width: 20000, Height: 20000}, nativeImageTooLarge, "", false},
		{imageedit.Info{Format: imageedit.FormatPNG, Width: 40000, Height: 10}, nativeImageTooLarge, "", false},
		{imageedit.Info{Format: ""}, nativeImageDecodeFailed, "", false},
	}
	for _, tc := range cases {
		got, label, animated := classifyNativeImage(tc.info, "")
		if got != tc.want || (tc.label != "" && label != tc.label) || animated != tc.animated {
			t.Errorf("classify(%+v) = %v %q animated=%v, want %v %q animated=%v", tc.info, got, label, animated, tc.want, tc.label, tc.animated)
		}
	}

	// Full otf preview paths for each local format.
	openAndCheck := func(name string, content []byte) *PreviewTab {
		t.Helper()
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
		ent, ok := app.statEntryForPreview(provider.LocalHostID, p)
		if !ok {
			t.Fatalf("stat %s failed", name)
		}
		app.openFileInNewPreviewTab(ent)
		pt := app.activePreviewTab()
		if pt == nil || pt.Plan.Kind != preview.KindNativeImage {
			t.Fatalf("%s: expected native image tab, got %+v", name, pt)
		}
		if pt.needsWebView() || pt.WV != nil {
			t.Fatalf("%s: native image preview must not create a WebView", name)
		}
		return pt
	}

	ptPNG := openAndCheck("ready.png", nativeTestPNGBytes(t, 24, 16, true))
	if ptPNG.nativeImage == nil || ptPNG.nativeImage.status != nativeImageReady {
		t.Fatalf("png should be ready, got %+v", ptPNG.nativeImage)
	}
	if ptPNG.nativeImage.width != 24 || ptPNG.nativeImage.height != 16 {
		t.Fatalf("png dims = %dx%d, want 24x16", ptPNG.nativeImage.width, ptPNG.nativeImage.height)
	}
	if !app.previewUsesTopImageControls(ptPNG) || !app.previewUsesFloatingActions(ptPNG) {
		t.Fatal("ready native image should use floating FAB and top image controls")
	}

	ptGIF := openAndCheck("static.gif", nativeTestGIFBytes(t, 1))
	if d := ptGIF.nativeImage; d == nil || d.status != nativeImageUnsupported || d.label != "GIF" || d.animated {
		t.Fatalf("static gif = %+v, want unsupported GIF", d)
	}
	if app.previewUsesTopImageControls(ptGIF) {
		t.Fatal("unsupported card must hide top image controls")
	}
	if !app.previewUsesFloatingActions(ptGIF) {
		t.Fatal("unsupported image card should keep the bottom action group")
	}

	ptAnim := openAndCheck("anim.gif", nativeTestGIFBytes(t, 2))
	if d := ptAnim.nativeImage; d == nil || d.status != nativeImageUnsupported || !d.animated || d.label != "GIF" {
		t.Fatalf("animated gif = %+v, want unsupported animated GIF", d)
	}

	ptSVG := openAndCheck("logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`))
	if d := ptSVG.nativeImage; d == nil || d.status != nativeImageUnsupported || d.label != "SVG" {
		t.Fatalf("svg = %+v, want unsupported SVG", d)
	}

	ptICO := openAndCheck("favicon.ico", []byte{0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x18, 0x00, 0x00, 0x00, 0x00, 0x00, 0x0E, 0x00, 0x00, 0x00})
	if d := ptICO.nativeImage; d == nil || d.status != nativeImageUnsupported || d.label != "ICO" {
		t.Fatalf("ico = %+v, want unsupported ICO", d)
	}

	ptBad := openAndCheck("broken.png", []byte("this is not an image"))
	if d := ptBad.nativeImage; d == nil || d.status != nativeImageDecodeFailed {
		t.Fatalf("broken png = %+v, want decode failed", d)
	}

	hugePath := filepath.Join(tmp, "huge.png")
	writeHugePNGHeader(t, hugePath, 40000, 100)
	entHuge, _ := app.statEntryForPreview(provider.LocalHostID, hugePath)
	app.openFileInNewPreviewTab(entHuge)
	ptHuge := app.activePreviewTab()
	if d := ptHuge.nativeImage; d == nil || d.status != nativeImageTooLarge || d.width != 40000 || d.height != 100 {
		t.Fatalf("huge png = %+v, want too large 40000x100", d)
	}
	if res, decided := earlyNativeImageDecision(readFileBytes(t, hugePath), ".png"); !decided || res.status != nativeImageTooLarge {
		t.Fatalf("early decision for huge png = %+v decided=%v", res, decided)
	}
	if res, decided := earlyNativeImageDecision(nativeTestGIFBytes(t, 2), ".gif"); !decided || res.status != nativeImageUnsupported || !res.animated {
		t.Fatalf("early decision for animated gif = %+v decided=%v", res, decided)
	}
	if _, decided := earlyNativeImageDecision(nativeTestPNGBytes(t, 24, 16, false), ".png"); decided {
		t.Fatal("valid png probe must not short-circuit before the full read")
	}
}

func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNativeImageEXIFOrientationAndDecodeTargets(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// 8x4 landscape JPEG tagged Orientation=6 (rotate 90 CW) displays as 4x8.
	jpegData := nativeTestJPEGBytes(t, 8, 4, 6)
	info := imageedit.Inspect(jpegData)
	if !info.Editable || info.Orientation != 6 {
		t.Fatalf("jpeg inspect = %+v, expected editable orientation 6", info)
	}
	if info.Width != 4 || info.Height != 8 {
		t.Fatalf("oriented jpeg dims = %dx%d, want 4x8", info.Width, info.Height)
	}
	path := filepath.Join(tmp, "rotated.jpg")
	if err := os.WriteFile(path, jpegData, 0o644); err != nil {
		t.Fatal(err)
	}
	ent, _ := app.statEntryForPreview(provider.LocalHostID, path)
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	d := pt.nativeImage
	if d == nil || d.status != nativeImageReady || d.width != 4 || d.height != 8 || d.format != imageedit.FormatJPEG {
		t.Fatalf("rotated jpeg doc = %+v, want ready 4x8 JPEG", d)
	}
	if d.fitBitmap == nil {
		t.Fatal("expected fit bitmap")
	}
	if bw, bh := d.fitBitmap.Size(); bw != 4 || bh != 8 {
		t.Fatalf("bitmap size = %dx%d, want upright 4x8", bw, bh)
	}

	// Downscaled decode targets: 64x32 image at max side 16 stays in budget
	// and is marked not full; a large target returns the full bitmap.
	data := nativeTestPNGBytes(t, 64, 32, false)
	bm, side, full, err := decodeNativeImageBitmap(context.Background(), data, 64, 32, 16)
	if err != nil || bm == nil {
		t.Fatalf("decode downscaled: %v", err)
	}
	w0, h0 := bm.Size()
	if side != 16 || max(w0, h0) != 16 || w0 != 16 || h0 != 8 || full {
		t.Fatalf("downscaled bitmap = %dx%d side=%d full=%v, want 16x8 side 16 full=false", w0, h0, side, full)
	}
	bm2, side2, full2, err := decodeNativeImageBitmap(context.Background(), data, 64, 32, 100)
	if err != nil || bm2 == nil || side2 != 64 || !full2 {
		t.Fatalf("full decode side=%d full=%v err=%v, want 64 full", side2, full2, err)
	}
	if tw, th := bm2.Size(); tw != 64 || th != 32 {
		t.Fatalf("full bitmap = %dx%d, want 64x32", tw, th)
	}
}

func TestNativeImageTwoStageLoadingCacheAndBudget(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// 3000x2000 exceeds the default fit-stage target (2048), so the high-res
	// stage is decoded on demand.
	bigPath := filepath.Join(tmp, "big.png")
	writeNativeTestSolidPNG(t, bigPath, 3000, 2000)
	entBig, _ := app.statEntryForPreview(provider.LocalHostID, bigPath)
	app.openFileInNewPreviewTab(entBig)
	pt := app.activePreviewTab()
	d := pt.nativeImage
	if d == nil || d.status != nativeImageReady || d.fitBitmap == nil {
		t.Fatalf("big image not ready: %+v", d)
	}
	if d.fitMaxSide != 2048 || d.highBitmap != nil || d.highComplete {
		t.Fatalf("fit stage = side %d high=%v complete=%v, want 2048 without high bitmap", d.fitMaxSide, d.highBitmap, d.highComplete)
	}
	// Fit layout: 3000x2000 in an 600x400 viewport -> base scale 0.2.
	d.viewW, d.viewH, d.viewDPR = 600, 400, 1
	d.ensureFit()
	if d.scale < 0.199 || d.scale > 0.201 || !d.fit {
		t.Fatalf("fit scale = %v fit=%v, want ~0.2", d.scale, d.fit)
	}
	if d.currentBitmap() != d.fitBitmap {
		t.Fatal("fit view should draw the fit-stage bitmap")
	}
	// 1:1 needs 3000px > 2048 -> on-demand high-res decode inside the safe
	// budget (3000x2000 = 6 MP < 50 MP, side < 8192 -> true full resolution).
	app.dispatchNativeImageToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "actual-size"})
	if d.fit || d.scale != 1 {
		t.Fatalf("actual size scale=%v fit=%v", d.scale, d.fit)
	}
	if d.highBitmap == nil || !d.highComplete {
		t.Fatalf("expected on-demand full-res bitmap, high=%v complete=%v", d.highBitmap, d.highComplete)
	}
	if hw, hh := d.highBitmap.Size(); hw != 3000 || hh != 2000 {
		t.Fatalf("high bitmap = %dx%d, want 3000x2000", hw, hh)
	}
	if d.currentBitmap() != d.highBitmap {
		t.Fatal("1:1 view should draw the high-resolution bitmap")
	}
	if d.bitmapForScale(0.2, 1) != d.fitBitmap {
		t.Fatal("fit scale should keep using the fit-stage bitmap even after high-res is cached on the doc")
	}
	if got := app.nativeImages().len(); got < 2 {
		t.Fatalf("image cache entries = %d, want fit + high entries", got)
	}

	// Fit-stage cache hit: a fresh preview tab for the same file starts ready
	// synchronously with the cached bitmap and without decoding high-res.
	cachedBitmap := d.fitBitmap
	ptAgain := app.newPreviewTab(false)
	ptAgain.LoadGen = 7
	entBigAgain, _ := app.statEntryForPreview(provider.LocalHostID, bigPath)
	app.startNativeImageLoad(ptAgain, entBigAgain, ptAgain.LoadGen)
	again := ptAgain.nativeImage
	if again == nil || again == d || again.status != nativeImageReady || again.fitBitmap != cachedBitmap {
		t.Fatal("expected a fresh tab to reuse the cached fit-stage bitmap")
	}
	if again.highBitmap != nil || again.highComplete {
		t.Fatal("cached fit-stage preview should only fetch high-res on demand")
	}

	// High-res target stays inside the safe budget between the budget and the
	// hard editor limits.
	if got := nativeImageHighTarget(9000, 7000); got > nativeImageHighMaxSide {
		t.Fatalf("high target %d exceeds %d", got, nativeImageHighMaxSide)
	}
	if got := nativeImageHighTarget(10000, 10000); int64(got)*int64(got) > nativeImageHighMaxPixels+1_000_000 {
		t.Fatalf("high target %d exceeds the 50 MP budget", got)
	}
	if got := nativeImageHighTarget(4000, 3000); got != 4000 {
		t.Fatalf("in-budget high target = %d, want 4000", got)
	}
}

func TestNativeImageCacheLRUEviction(t *testing.T) {
	c := newNativeImageCache(900)
	mk := func(seed uint8) *ui.Bitmap {
		img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
		for i := range img.Pix {
			img.Pix[i] = seed
		}
		return ui.NewBitmap(img)
	}
	key := func(i int) nativeImageCacheKey {
		return nativeImageCacheKey{hostID: "local", path: string(rune('a' + i)), stage: "fit"}
	}
	for i := 0; i < 3; i++ {
		bm := mk(uint8(i))
		c.put(&nativeImageCacheValue{key: key(i), bitmap: bm, maxSide: 10, width: 10, height: 10, format: "png", bytes: bitmapByteSize(bm)})
	}
	// Three 400-byte entries exceed 900 -> the least recent (a) is evicted.
	if c.len() != 2 {
		t.Fatalf("cache len = %d, want 2", c.len())
	}
	if c.get(key(0)) != nil {
		t.Fatal("oldest cache entry should be evicted")
	}
	// Touching b makes c the least recent; adding d evicts c.
	if c.get(key(1)) == nil {
		t.Fatal("expected entry b in cache")
	}
	bm := mk(9)
	c.put(&nativeImageCacheValue{key: key(3), bitmap: bm, maxSide: 10, width: 10, height: 10, format: "png", bytes: bitmapByteSize(bm)})
	if c.get(key(2)) != nil || c.get(key(1)) == nil || c.get(key(3)) == nil {
		t.Fatal("expected LRU order to evict c and keep b, d")
	}
	// Items bigger than the whole budget are not cached.
	big := mk(4)
	c.put(&nativeImageCacheValue{key: nativeImageCacheKey{path: "big"}, bitmap: big, maxSide: 10, bytes: 5000})
	if c.get(nativeImageCacheKey{path: "big"}) != nil {
		t.Fatal("oversized cache value must not be stored")
	}
}

func TestNativeImageViewMathAndInput(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "photo.png")
	writeNativeTestPNG(t, path, 1000, 500)
	ent, _ := app.statEntryForPreview(provider.LocalHostID, path)
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	d := pt.nativeImage
	if d == nil || d.status != nativeImageReady {
		t.Fatalf("photo not ready: %+v", d)
	}
	d.viewW, d.viewH, d.viewDPR = 600, 400, 1
	d.ensureFit()
	if !d.fit || d.scale < 0.599 || d.scale > 0.601 {
		t.Fatalf("initial fit scale=%v fit=%v, want 0.6", d.scale, d.fit)
	}
	if d.pannable() {
		t.Fatal("fit view of 1000x500 in 600x400 should not be pannable")
	}

	// Wheel without modifiers zooms at the pointer, keeping that point fixed.
	before := d.scale
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputScroll, Precise: true, DY: -10, X: 450, Y: 200}) {
		t.Fatal("wheel event not handled")
	}
	if !(d.scale > before) || d.fit {
		t.Fatalf("wheel zoom scale=%v fit=%v, want > %v", d.scale, d.fit, before)
	}
	// Content point under (450,200) stays at the same screen position:
	// screen = center + T + (cursor-center) * ratio
	ratio := d.scale / before
	wantTX := 150 - 150*ratio
	if diff := d.tx - wantTX; diff > 0.05 || diff < -0.05 {
		t.Fatalf("zoom anchor tx = %v, want ~%v", d.tx, wantTX)
	}
	if d.ty > 0.05 || d.ty < -0.05 {
		t.Fatalf("zoom anchor ty = %v, want ~0", d.ty)
	}

	// Ctrl+wheel zooms by exp(-DY*0.01).
	prev := d.scale
	app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Ctrl, DY: -100, X: 300, Y: 200})
	if d.scale <= prev*2 {
		t.Fatalf("ctrl+wheel scale = %v, want > %v (e^1)", d.scale, prev*2)
	}

	// Pinch zooms by the gesture scale around the pointer.
	prev = d.scale
	app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputZoom, Scale: 2, X: 0, Y: 0})
	if diff := d.scale - prev*2; diff > 0.01 || diff < -0.01 {
		t.Fatalf("pinch scale = %v, want %v", d.scale, prev*2)
	}

	// Drag pans only while pannable.
	prevTX := d.tx
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputPointerDown, X: 300, Y: 200}) || !d.dragging {
		t.Fatal("pointer down should start dragging when pannable")
	}
	app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputPointerMove, X: 340, Y: 210})
	if d.tx <= prevTX {
		t.Fatalf("drag tx = %v, want > %v", d.tx, prevTX)
	}
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputPointerUp, X: 340, Y: 210}) || d.dragging {
		t.Fatal("pointer up should end dragging")
	}

	// Zoom out clamps to the minimum (0.2x the base scale) and centers.
	for i := 0; i < 40; i++ {
		app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputScroll, Precise: true, Mods: ui.Ctrl, DY: 200, X: 300, Y: 200})
	}

	if d.scale < d.minScale()-0.001 {
		t.Fatalf("zoomed-out scale = %v below min %v", d.scale, d.minScale())
	}
	if d.tx != 0 || d.ty != 0 {
		t.Fatalf("zoomed-out pan = (%v,%v), want centered", d.tx, d.ty)
	}

	// Toolbar actions: fit, rotate (refits rotated dims), actual size.
	app.dispatchNativeImageToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "fit"})
	if !d.fit || d.scale < 0.599 || d.scale > 0.601 {
		t.Fatalf("fit action scale=%v fit=%v, want 0.6", d.scale, d.fit)
	}
	app.dispatchNativeImageToolbarAction(pt, "zoom-in", nil)
	if diff := d.scale - 0.6*1.25; diff > 0.001 || diff < -0.001 {
		t.Fatalf("zoom-in scale = %v, want 0.75", d.scale)
	}
	app.dispatchNativeImageToolbarAction(pt, "zoom-out", nil)
	if diff := d.scale - 0.6; diff > 0.001 || diff < -0.001 {
		t.Fatalf("zoom-out scale = %v, want 0.6", d.scale)
	}
	app.dispatchNativeImageToolbarAction(pt, "fit", map[string]any{"option": "fit"})
	app.dispatchNativeImageToolbarAction(pt, "rotate", map[string]any{"type": "click"})
	if d.rot%360 != 90 {
		t.Fatalf("rot = %d, want 90", d.rot)
	}
	// Rotated 500x1000 in 600x400 fits at 0.4.
	if !d.fit || d.scale < 0.399 || d.scale > 0.401 || d.tx != 0 || d.ty != 0 {
		t.Fatalf("rotated fit scale=%v fit=%v pan=(%v,%v), want 0.4 centered", d.scale, d.fit, d.tx, d.ty)
	}
	prev = d.scale
	app.dispatchNativeImageToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "actual-size"})
	if d.fit || d.scale != 1 || d.tx != 0 || d.ty != 0 {
		t.Fatalf("actual size scale=%v fit=%v pan=(%v,%v), want 1 centered", d.scale, d.fit, d.tx, d.ty)
	}
	if d.currentBitmap() == nil {
		t.Fatal("expected a bitmap to draw at actual size")
	}

	// Double click toggles fit <-> 1:1.
	app.nativeImageSetFit(pt, d)
	app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputPointerDown, Clicks: 2, X: 300, Y: 200})
	if d.fit || d.scale != 1 {
		t.Fatalf("double click from fit: scale=%v fit=%v, want 1 non-fit", d.scale, d.fit)
	}
	app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputPointerDown, Clicks: 2, X: 300, Y: 200})
	if !d.fit || d.scale < 0.399 || d.scale > 0.401 {
		t.Fatalf("double click back: scale=%v fit=%v, want 0.4 fit", d.scale, d.fit)
	}

	// Keyboard shortcuts work without modifiers, and ignore Cmd/Ctrl chords.
	app.nativeImageSetFit(pt, d)
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEqual}) || d.scale <= 0.4 {
		t.Fatalf("key '=' should zoom in, scale=%v", d.scale)
	}
	if app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEqual, Mods: ui.Cmd}) {
		t.Fatal("Cmd+= must not be swallowed by the viewer")
	}
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyMinus}) {
		t.Fatal("key '-' should zoom out")
	}
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.Key0}) || !d.fit {
		t.Fatal("key '0' should fit")
	}
	rotBefore := d.rot
	if !app.nativeImageInput(pt, d, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyR}) || d.rot != rotBefore+90 {
		t.Fatalf("key 'r' should rotate 90, rot=%d", d.rot)
	}
}

func TestNativeImageStatusCardsAndActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Unsupported local GIF: state card with open-in-default-app button, no
	// top image controls, FAB still present.
	gifPath := filepath.Join(tmp, "anim.gif")
	if err := os.WriteFile(gifPath, nativeTestGIFBytes(t, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	ent, _ := app.statEntryForPreview(provider.LocalHostID, gifPath)
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !tt.HasText(app.t("preview.image_unsupported_title")) {
		t.Fatal("expected unsupported title on the native card")
	}
	if !tt.HasText(app.tf("preview.image_animated_desc", "GIF")) {
		t.Fatal("expected animated GIF description on the card")
	}
	openLabel := app.previewOpenExternalLabel(pt.Plan.Entry)
	if _, ok := tt.Find(openLabel); !ok {
		t.Fatalf("expected local open button %q on the card", openLabel)
	}
	if _, ok := tt.Find(app.t("preview.fab_zoom_in")); ok {
		t.Fatal("top image controls must be hidden on status cards")
	}
	if _, ok := tt.Find(app.t("preview.fab_meta_info")); !ok {
		t.Fatal("bottom FAB must stay visible on status cards")
	}

	// Decode failure card for a corrupt PNG.
	badPath := filepath.Join(tmp, "broken.png")
	if err := os.WriteFile(badPath, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	entBad, _ := app.statEntryForPreview(provider.LocalHostID, badPath)
	app.openFileInNewPreviewTab(entBad)
	ptBad := app.activePreviewTab()
	if d := ptBad.nativeImage; d == nil || d.status != nativeImageDecodeFailed {
		t.Fatalf("broken png status = %+v, want decode failed", d)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.image_decode_failed_title")) {
		t.Fatal("expected decode failed title")
	}

	// Too-large card shows the detected dimensions.
	hugePath := filepath.Join(tmp, "huge.png")
	writeHugePNGHeader(t, hugePath, 40000, 100)
	entHuge, _ := app.statEntryForPreview(provider.LocalHostID, hugePath)
	app.openFileInNewPreviewTab(entHuge)
	tt.Frame()
	if !tt.HasText(app.t("preview.image_too_large_title")) {
		t.Fatal("expected too-large title")
	}
	if !tt.HasText(app.tf("preview.image_too_large_desc", 40000, 100)) {
		t.Fatal("expected too-large description with dimensions")
	}

	// Remote unsupported image: card without the local open button.
	remote := newNativeImageStubProvider("ssh-img", "ssh", map[string][]byte{
		"/home/ops/clip.gif": nativeTestGIFBytes(t, 2),
	})
	app.eng.Registry.Register(remote)
	ptRemote := openStubPreview(t, app, remote.id, "/home/ops/clip.gif")
	if ptRemote.Plan.Kind != preview.KindNativeImage {
		t.Fatalf("remote gif plan = %+v, want native image", ptRemote.Plan)
	}
	if d := ptRemote.nativeImage; d == nil || d.status != nativeImageUnsupported || !d.animated {
		t.Fatalf("remote gif doc = %+v, want unsupported animated", d)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.image_unsupported_title")) {
		t.Fatal("expected unsupported title for remote gif")
	}
	if _, ok := tt.Find(openLabel); ok {
		t.Fatal("remote card must not show the local open-in-default-app button")
	}

	// Remote read failure: card with retry button; retry triggers a fresh load.
	failing := &failingOpenProvider{
		nativeImageStubProvider: newNativeImageStubProvider("ssh-fail", "ssh", map[string][]byte{
			"/home/ops/photo.png": nativeTestPNGBytes(t, 8, 8, false),
		}),
		openErr: errors.New("connection lost"),
	}
	app.eng.Registry.Register(failing)
	ptFail := openStubPreview(t, app, failing.id, "/home/ops/photo.png")
	if d := ptFail.nativeImage; d == nil || d.status != nativeImageReadFailed {
		t.Fatalf("failing open doc = %+v, want read failed", d)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.image_read_failed_title")) {
		t.Fatal("expected read failed title")
	}
	oldDoc := ptFail.nativeImage
	if err := tt.Click(app.t("preview.image_retry")); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	tt.Frame()
	if ptFail.nativeImage == oldDoc || ptFail.nativeImage == nil || ptFail.nativeImage.status != nativeImageReadFailed {
		t.Fatalf("retry should start a fresh load that fails again, doc=%+v", ptFail.nativeImage)
	}
	if !tt.HasText(app.t("preview.image_read_failed_title")) {
		t.Fatal("expected read failed title after retry")
	}
}

func TestNativeImageRemoteProviderAndGalleryPreview(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	remote := newNativeImageStubProvider("ssh-images", "ssh", map[string][]byte{
		"/home/ops/pic.png": nativeTestPNGBytes(t, 40, 20, true),
	})
	app.eng.Registry.Register(remote)
	pt := openStubPreview(t, app, remote.id, "/home/ops/pic.png")
	if pt.Plan.Kind != preview.KindNativeImage || pt.needsWebView() || pt.WV != nil {
		t.Fatalf("remote png plan = %+v, want native image without WebView", pt.Plan)
	}
	d := pt.nativeImage
	if d == nil || d.status != nativeImageReady || d.width != 40 || d.height != 20 || d.fitBitmap == nil {
		t.Fatalf("remote png doc = %+v, want ready 40x20", d)
	}
	if enabled, reason := app.previewImageEditAvailability(pt); enabled || reason != imageedit.ReasonLocalOnly {
		t.Fatalf("remote image edit availability = enabled:%v reason:%q, want local only", enabled, reason)
	}

	// Gallery preview renders the same native image content and metadata.
	root := t.TempDir()
	writeNativeTestPNG(t, filepath.Join(root, "a.png"), 32, 24)
	app2, _ := newGalleryTestApp(t, root, nil)
	tab := app2.curTab()
	app2.SetViewMode(ViewGallery)
	if tab.GalleryPreview == nil || tab.GalleryPreview.Plan.Kind != preview.KindNativeImage {
		t.Fatalf("gallery preview plan = %+v, want native image", tab.GalleryPreview)
	}
	gd := tab.GalleryPreview.nativeImage
	if gd == nil || gd.status != nativeImageReady || gd.fitBitmap == nil || tab.GalleryPreview.needsWebView() {
		t.Fatalf("gallery native image doc = %+v, want ready without WebView", gd)
	}
	tt := ui.NewTester(app2.View, 1000, 760)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleImage, "a.png"); !ok {
		t.Fatal("expected gallery preview to render the selected image as a native image element")
	}
}

func TestNativeImageViewerRendersAndAcceptsTesterInput(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "photo.png")
	writeNativeTestPNG(t, path, 1000, 500)
	ent, _ := app.statEntryForPreview(provider.LocalHostID, path)
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	d := pt.nativeImage
	if d == nil || d.status != nativeImageReady {
		t.Fatalf("photo not ready: %+v", d)
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Frame()
	zoomOut, ok := tt.Find(app.t("preview.fab_zoom_out"))
	if !ok {
		t.Fatal("expected zoom-out control over the native viewer")
	}
	fitBtn, ok := tt.Find(app.t("preview.fab_view_mode"))
	if !ok {
		t.Fatal("expected view-mode control over the native viewer")
	}
	previewBtn, ok := tt.Find(app.t("preview.tab_preview"))
	if !ok {
		t.Fatal("expected bottom floating action group")
	}
	// The top icon group floats 20px below the content top (pill padding 3px)
	// and the bottom action group floats 20px above the content bottom; the
	// native viewer itself covers the full content area behind both groups.
	viewerTop := zoomOut.Y - 23
	viewerBottom := previewBtn.Y + 51
	cx := (zoomOut.X + fitBtn.X + fitBtn.W) / 2
	cy := (viewerTop + viewerBottom) / 2
	if cx <= 0 || cy <= 0 || viewerBottom <= viewerTop {
		t.Fatalf("unexpected viewer geometry: cx=%v cy=%v top=%v bottom=%v", cx, cy, viewerTop, viewerBottom)
	}
	img := tt.Image()
	pr, pg, pb, pa := compositeOverColor(img, int(cx), int(cy), app.palette.BgCanvas)
	if pa != 255 || pr < 60 || pr > 200 || pg < 60 || pg > 200 || pb < 90 || pb > 170 {
		t.Fatalf("center pixel = (%d,%d,%d,%d), expected drawn gradient image", pr, pg, pb, pa)
	}
	// Wheel over the fitted viewer zooms (once content overflows the viewport
	// the wheel pans instead, matching the previous WebView behavior).
	fitScale := d.scale
	if d.fit != true {
		t.Fatal("expected the viewer to start fitted")
	}
	tt.Wheel(cx, cy, 0, -40)
	tt.Frame()
	if !(d.scale > fitScale) || d.fit {
		t.Fatalf("wheel over fitted viewer: scale=%v fit=%v (fit was %v)", d.scale, d.fit, fitScale)
	}
	// Key 0 refits through the focused viewer, then '=' zooms in.
	tt.Key(0, ui.Key0)
	tt.Frame()
	if !d.fit {
		t.Fatalf("key '0' via focused viewer should refit, scale=%v", d.scale)
	}
	tt.Key(0, ui.KeyEqual)
	tt.Frame()
	if !(d.scale > fitScale) || d.fit {
		t.Fatalf("key '=' via focused viewer: scale=%v fit=%v (fit was %v)", d.scale, d.fit, fitScale)
	}
	// Pinch zoom.
	prev := d.scale
	tt.Pinch(cx, cy, 1.5)
	tt.Frame()
	if !(d.scale > prev*1.2) {
		t.Fatalf("pinch over viewer: scale=%v, want ~1.5x %v", d.scale, prev)
	}
	// Drag pan while zoomed.
	beforeTX, beforeTY := d.tx, d.ty
	tt.Press(cx, cy)
	tt.Move(cx+30, cy+15)
	tt.Release(cx+30, cy+15)
	tt.Frame()
	if d.dragging {
		t.Fatal("drag should end on pointer release")
	}
	if d.tx == beforeTX && d.ty == beforeTY {
		t.Fatalf("drag did not pan: tx=%v ty=%v (was %v,%v, scale=%v)", d.tx, d.ty, beforeTX, beforeTY, d.scale)
	}
	// Key 0 refits, R rotates.
	tt.Key(0, ui.Key0)
	tt.Frame()
	if !d.fit {
		t.Fatalf("key '0' should fit via Tester, scale=%v", d.scale)
	}
	rotBefore := d.rot
	tt.Key(0, ui.KeyR)
	tt.Frame()
	if d.rot != rotBefore+90 {
		t.Fatalf("key 'r' rot=%d, want %d", d.rot, rotBefore+90)
	}
}

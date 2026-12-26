package pdfnative

import (
	"bytes"
	"context"
	"errors"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium/requests"
)

func newTestEngine(t *testing.T, cfg Config) *Engine {
	t.Helper()
	e, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Errorf("Engine.Close: %v", err)
		}
	})
	return e
}

func writeTempPDF(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func countInk(img *image.RGBA) (nonWhite, dark int) {
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			o := img.PixOffset(x, y)
			r, g, b, a := img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]
			if a != 0xff {
				panic("non-opaque pixel")
			}
			if r != 0xff || g != 0xff || b != 0xff {
				nonWhite++
			}
			if r < 128 && g < 128 && b < 128 {
				dark++
			}
		}
	}
	return nonWhite, dark
}

func assertOpaque(t *testing.T, img *image.RGBA) {
	t.Helper()
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0xff {
			t.Fatalf("image has non-opaque pixel at byte %d: alpha=%d", i, img.Pix[i])
		}
	}
}

func pixelAt(img *image.RGBA, x, y int) (r, g, b, a uint8) {
	o := img.PixOffset(x, y)
	return img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]
}

func isRed(r, g, b uint8) bool {
	return r >= 200 && g <= 60 && b <= 60
}

func isWhite(r, g, b uint8) bool {
	return r == 0xff && g == 0xff && b == 0xff
}

func TestRenderAndGeometry(t *testing.T) {
	e := newTestEngine(t, Config{})
	pdfPath := writeTempPDF(t, "multi.pdf", testMultiPagePDF())
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatalf("Open local: %v", err)
	}
	defer doc.Close()

	if got := doc.PageCount(); got != 5 {
		t.Fatalf("PageCount = %d, want 5", got)
	}
	wantSizes := [][2]float64{{300, 400}, {612, 792}, {400, 200}, {200, 300}, {300, 200}}
	for i, want := range wantSizes {
		w, h := doc.PageSize(i)
		if w != want[0] || h != want[1] {
			t.Errorf("PageSize(%d) = %vx%v, want %vx%v", i, w, h, want[0], want[1])
		}
	}
	if w, h := doc.PageSize(-1); w != 0 || h != 0 {
		t.Errorf("PageSize(-1) = %vx%v, want 0x0", w, h)
	}

	// DPI rounding and opaque rendering.
	img0, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 96})
	if err != nil {
		t.Fatalf("RenderPage page0: %v", err)
	}
	if img0.Bounds().Dx() != 400 || img0.Bounds().Dy() != 534 {
		t.Errorf("page0 @96DPI bounds = %v, want 400x534", img0.Bounds().Size())
	}
	assertOpaque(t, img0)
	if nw, dark := countInk(img0); dark < 100 || nw < dark {
		t.Errorf("page0 ink: nonWhite=%d dark=%d, expected text ink", nw, dark)
	}

	// Page 1 second page.
	img1, err := doc.RenderPage(ctx, 1, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage page1: %v", err)
	}
	if img1.Bounds().Dx() != 612 || img1.Bounds().Dy() != 792 {
		t.Errorf("page1 @72DPI bounds = %v", img1.Bounds().Size())
	}
	if _, dark := countInk(img1); dark < 100 {
		t.Errorf("page1 has no text ink: dark=%d", dark)
	}

	// Rotation checks: red marker rectangle positions after /Rotate.
	img2, err := doc.RenderPage(ctx, 2, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage page2: %v", err)
	}
	if img2.Bounds().Dx() != 400 || img2.Bounds().Dy() != 200 {
		t.Errorf("page2 bounds = %v, want 400x200", img2.Bounds().Size())
	}
	if r, g, b, _ := pixelAt(img2, 25, 35); !isRed(r, g, b) {
		t.Errorf("page2 (90deg) pixel(25,35) = (%d,%d,%d), want red", r, g, b)
	}
	if r, g, b, _ := pixelAt(img2, 350, 180); !isWhite(r, g, b) {
		t.Errorf("page2 (90deg) pixel(350,180) = (%d,%d,%d), want white", r, g, b)
	}

	img3, err := doc.RenderPage(ctx, 3, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage page3: %v", err)
	}
	if img3.Bounds().Dx() != 200 || img3.Bounds().Dy() != 300 {
		t.Errorf("page3 bounds = %v, want 200x300", img3.Bounds().Size())
	}
	if r, g, b, _ := pixelAt(img3, 165, 25); !isRed(r, g, b) {
		t.Errorf("page3 (180deg) pixel(165,25) = (%d,%d,%d), want red", r, g, b)
	}
	if r, g, b, _ := pixelAt(img3, 20, 20); !isWhite(r, g, b) {
		t.Errorf("page3 (180deg) pixel(20,20) = (%d,%d,%d), want white", r, g, b)
	}

	img4, err := doc.RenderPage(ctx, 4, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage page4: %v", err)
	}
	if img4.Bounds().Dx() != 300 || img4.Bounds().Dy() != 200 {
		t.Errorf("page4 bounds = %v, want 300x200", img4.Bounds().Size())
	}
	if r, g, b, _ := pixelAt(img4, 275, 165); !isRed(r, g, b) {
		t.Errorf("page4 (270deg) pixel(275,165) = (%d,%d,%d), want red", r, g, b)
	}

	// Crop must match the corresponding region of the full render.
	full, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage page0 @72: %v", err)
	}
	crop := Rect{X: 30, Y: 60, W: 100, H: 60}
	cropped, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 72, Crop: &crop})
	if err != nil {
		t.Fatalf("RenderPage cropped: %v", err)
	}
	if cropped.Bounds().Dx() != 100 || cropped.Bounds().Dy() != 60 {
		t.Fatalf("cropped bounds = %v, want 100x60", cropped.Bounds().Size())
	}
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			co := cropped.PixOffset(x, y)
			fo := full.PixOffset(30+x, 60+y)
			if !bytes.Equal(cropped.Pix[co:co+4], full.Pix[fo:fo+4]) {
				t.Fatalf("crop mismatch at (%d,%d): crop=%v full=%v", x, y, cropped.Pix[co:co+4], full.Pix[fo:fo+4])
			}
		}
	}

	// Invalid inputs return errors, never panic.
	if _, err := doc.RenderPage(ctx, 5, RenderOptions{DPI: 96}); err == nil {
		t.Error("RenderPage invalid index returned nil error")
	}
	if _, err := doc.RenderPage(ctx, -1, RenderOptions{DPI: 96}); err == nil {
		t.Error("RenderPage negative index returned nil error")
	}
	if _, err := doc.RenderPage(ctx, 0, RenderOptions{}); err == nil {
		t.Error("RenderPage zero DPI returned nil error")
	}
	if _, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 96, Crop: &Rect{X: 0, Y: 0, W: 0, H: 10}}); err == nil {
		t.Error("RenderPage empty crop returned nil error")
	}
	// Cancellation.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := doc.RenderPage(cctx, 0, RenderOptions{DPI: 96}); !errors.Is(err, context.Canceled) {
		t.Errorf("RenderPage canceled ctx err = %v, want context.Canceled", err)
	}
}

func TestTransparencyOnWhite(t *testing.T) {
	e := newTestEngine(t, Config{})
	ctx := context.Background()
	pdfPath := writeTempPDF(t, "alpha.pdf", testTransparentPDF())
	doc, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	img, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage transparent: %v", err)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 100 {
		t.Fatalf("transparent bounds = %v", img.Bounds().Size())
	}
	assertOpaque(t, img)
	r, g, b, a := pixelAt(img, 70, 50)
	if a != 0xff {
		t.Fatalf("center alpha = %d, want opaque", a)
	}
	if r < 230 || g < 100 || g > 160 || b < 100 || b > 160 {
		t.Errorf("half-transparent red over white = (%d,%d,%d), want ~ (255,128,128)", r, g, b)
	}
	if r, g, b, _ := pixelAt(img, 5, 5); !isWhite(r, g, b) {
		t.Errorf("transparent page background pixel = (%d,%d,%d), want white", r, g, b)
	}
}

func TestTextCharsFind(t *testing.T) {
	e := newTestEngine(t, Config{})
	pdfPath := writeTempPDF(t, "multi.pdf", testMultiPagePDF())
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()

	text, err := doc.PageText(ctx, 0)
	if err != nil {
		t.Fatalf("PageText: %v", err)
	}
	if text != "Hello World\nHello Again" {
		t.Errorf("PageText(0) = %q, want %q", text, "Hello World\nHello Again")
	}

	chars, err := doc.PageChars(ctx, 0)
	if err != nil {
		t.Fatalf("PageChars: %v", err)
	}
	var assembled strings.Builder
	for _, ch := range chars {
		if ch.R > 0 && ch.R < 128 {
			assembled.WriteRune(ch.R)
		}
	}
	if assembled.String() != "Hello WorldHello Again" {
		t.Errorf("PageChars(0) text = %q, want %q", assembled.String(), "Hello WorldHello Again")
	}
	if len(chars) == 0 || chars[0].R != 'H' || chars[0].Index != 0 {
		t.Fatalf("first char = %+v, want H index 0", chars)
	}
	if chars[0].X < 25 || chars[0].X > 40 || chars[0].Y < 55 || chars[0].Y > 90 {
		t.Errorf("first char box = %+v, expected near top-left (x~31,y~70) in 300x400 page", chars[0])
	}
	prevIndex := -1
	for _, ch := range chars {
		if ch.Index <= prevIndex {
			t.Errorf("char indices not increasing: %d after %d", ch.Index, prevIndex)
			break
		}
		prevIndex = ch.Index
		if ch.W < 0 || ch.H < 0 {
			t.Errorf("negative char size: %+v", ch)
		}
		if ch.X < 0 || ch.Y < 0 || ch.X+ch.W > 300.5 || ch.Y+ch.H > 400.5 {
			t.Errorf("char %q outside displayed page bounds: %+v", ch.R, ch)
		}
	}

	// Rotated page 2: text starts at PDF (20,300) on a 200x400 page with
	// /Rotate 90, so displayed X~300 and Y~20.
	rchars, err := doc.PageChars(ctx, 2)
	if err != nil {
		t.Fatalf("PageChars page2: %v", err)
	}
	var rtext strings.Builder
	var firstR *TextChar
	for i := range rchars {
		rtext.WriteRune(rchars[i].R)
		if rchars[i].R == 'R' && firstR == nil {
			firstR = &rchars[i]
		}
		if rchars[i].X < -0.01 || rchars[i].Y < -0.01 || rchars[i].X+rchars[i].W > 400.5 || rchars[i].Y+rchars[i].H > 200.5 {
			t.Errorf("rotated char %q outside 400x200 display bounds: %+v", rchars[i].R, rchars[i])
		}
	}
	if !strings.Contains(rtext.String(), "Rotated90") {
		t.Errorf("PageChars page2 text = %q, want Rotated90", rtext.String())
	}
	if firstR == nil {
		t.Fatal("no R in page2 text")
	}
	if firstR.X < 290 || firstR.X > 320 || firstR.Y < 15 || firstR.Y > 40 {
		t.Errorf("rotated 'R' box = %+v, expected X~300 Y~20", *firstR)
	}

	// FindText: non-overlapping matches, case-insensitive.
	matches, err := doc.FindText(ctx, 0, "Hello")
	if err != nil {
		t.Fatalf("FindText Hello: %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("FindText(Hello) got %d matches, want 2: %+v", len(matches), matches)
	}
	for _, m := range matches {
		if m.Count != 5 || len(m.Rects) == 0 {
			t.Errorf("unexpected match: %+v", m)
		}
		for _, r := range m.Rects {
			if r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > 300.5 || r.Y+r.H > 400.5 {
				t.Errorf("match rect out of page: %+v", r)
			}
		}
	}
	if matches[0].Start != 0 {
		t.Errorf("first match start = %d, want 0", matches[0].Start)
	}
	fit := false
	for _, ch := range chars {
		if ch.Index == matches[1].Start && ch.R == 'H' {
			fit = true
		}
	}
	if !fit {
		t.Errorf("second match start %d not aligned with PageChars Index", matches[1].Start)
	}
	lower, err := doc.FindText(ctx, 0, "hello")
	if err != nil || len(lower) != 2 {
		t.Errorf("FindText(hello) = %v, %v; want 2 matches", lower, err)
	}
	world, err := doc.FindText(ctx, 0, "WORLD")
	if err != nil || len(world) != 1 || world[0].Count != 5 {
		t.Errorf("FindText(WORLD) = %+v, %v; want 1 match count 5", world, err)
	}
	if none, err := doc.FindText(ctx, 0, "zzz-nope"); err != nil || len(none) != 0 {
		t.Errorf("FindText(missing) = %v, %v; want none", none, err)
	}
	if none, err := doc.FindText(ctx, 0, ""); err != nil || len(none) != 0 {
		t.Errorf("FindText(empty) = %v, %v; want none", none, err)
	}

	// FindText on rotated page: highlight rects are in displayed coordinates.
	rmatches, err := doc.FindText(ctx, 2, "Rotated90")
	if err != nil {
		t.Fatalf("FindText Rotated90: %v", err)
	}
	if len(rmatches) != 1 || len(rmatches[0].Rects) == 0 {
		t.Fatalf("FindText Rotated90 = %+v, want 1 match with rects", rmatches)
	}
	for _, r := range rmatches[0].Rects {
		if r.X < 285 || r.X > 325 || r.Y < 10 || r.Y > 130 || r.W <= 0 || r.H <= 0 {
			t.Errorf("rotated match rect unexpected: %+v", r)
		}
	}

	// Cap and termination on many matches.
	manyPath := writeTempPDF(t, "many.pdf", testManyMatchesPDF(260))
	manyDoc, err := e.Open(ctx, DocumentSource{LocalPath: manyPath}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer manyDoc.Close()
	mm, err := manyDoc.FindText(ctx, 0, "ab")
	if err != nil {
		t.Fatalf("many FindText: %v", err)
	}
	if len(mm) != maxFindMatchesPerPage {
		t.Errorf("many matches = %d, want cap %d", len(mm), maxFindMatchesPerPage)
	}
}

func hostLikelyHasCJKFont() bool {
	seen := map[string]struct{}{}
	for _, raw := range defaultFontDirs() {
		dir := expandFontDir(raw)
		if dir == "" {
			continue
		}
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := strings.ToLower(ent.Name())
			switch {
			case strings.Contains(name, "song"),
				strings.Contains(name, "hei"),
				strings.Contains(name, "kai"),
				strings.Contains(name, "ming"),
				strings.Contains(name, "cjk"),
				strings.Contains(name, "unicode"),
				strings.Contains(name, "han"),
				strings.Contains(name, "uming"),
				strings.Contains(name, "ukai"),
				strings.Contains(name, "wqy"),
				strings.Contains(name, "wenquanyi"),
				strings.Contains(name, "simsun"),
				strings.Contains(name, "msyh"),
				strings.Contains(name, "yahei"):
				return true
			}
		}
	}
	return false
}

func TestChineseNonEmbeddedFont(t *testing.T) {
	e := newTestEngine(t, Config{})
	pdfPath := writeTempPDF(t, "cn.pdf", testChinesePDF())
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatalf("Open chinese: %v", err)
	}
	defer doc.Close()

	text, err := doc.PageText(ctx, 0)
	if err != nil {
		t.Fatalf("PageText chinese: %v", err)
	}
	if text != "中文测试" {
		t.Errorf("PageText = %q, want 中文测试", text)
	}
	chars, err := doc.PageChars(ctx, 0)
	if err != nil {
		t.Fatalf("PageChars chinese: %v", err)
	}
	var got []rune
	for _, ch := range chars {
		got = append(got, ch.R)
	}
	if string(got) != "中文测试" {
		t.Fatalf("PageChars = %q, want 中文测试", string(got))
	}
	for _, ch := range chars {
		if ch.W <= 0 || ch.H <= 0 {
			t.Errorf("char %q has non-positive size: %+v", ch.R, ch)
		}
	}

	matches, err := doc.FindText(ctx, 0, "中文")
	if err != nil || len(matches) != 1 {
		t.Fatalf("FindText(中文) = %+v, %v; want 1 match", matches, err)
	}
	if matches[0].Count != 2 || len(matches[0].Rects) == 0 {
		t.Errorf("FindText(中文) match = %+v", matches[0])
	}

	img, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 96})
	if err != nil {
		t.Fatalf("RenderPage chinese: %v", err)
	}
	assertOpaque(t, img)
	if img.Bounds().Dx() != 794 || img.Bounds().Dy() != 1123 {
		t.Errorf("chinese page bounds = %v, want 794x1123", img.Bounds().Size())
	}
	nw, dark := countInk(img)
	t.Logf("chinese render 794x1123: nonWhite=%d dark=%d", nw, dark)
	if !hostLikelyHasCJKFont() {
		t.Log("no likely CJK system font found on host; skipping real-glyph ink assertion")
		return
	}
	if dark < 100 {
		logNativePDFFontDiagnostics(t, e)
		t.Errorf("chinese render has essentially no ink (%d dark, %d nonWhite): CJK font was not loaded", dark, nw)
	}
	// Text is at PDF x=50,y=700 (top-ish left); ink should exist in that area.
	// rendered x ~ 50*96/72 = 67, y ~ (842-700-32)*96/72 = ~147.
	regionDark := 0
	for y := 100; y < 260 && y < img.Bounds().Dy(); y++ {
		for x := 40; x < 400 && x < img.Bounds().Dx(); x++ {
			r, g, b, _ := pixelAt(img, x, y)
			if r < 128 && g < 128 && b < 128 {
				regionDark++
			}
		}
	}
	if regionDark < 100 {
		t.Errorf("no CJK glyph ink in expected text region: regionDark=%d", regionDark)
	}
}

func TestOutline(t *testing.T) {
	e := newTestEngine(t, Config{})
	pdfPath := writeTempPDF(t, "outline.pdf", testOutlinePDF())
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	outline, err := doc.Outline(ctx)
	if err != nil {
		t.Fatalf("Outline: %v", err)
	}
	if len(outline) != 3 {
		t.Fatalf("outline top-level count = %d, want 3: %+v", len(outline), outline)
	}
	if outline[0].Title != "Chapter 1" || outline[0].Page != 0 {
		t.Errorf("outline[0] = %+v", outline[0])
	}
	if len(outline[0].Children) != 1 || outline[0].Children[0].Title != "Section 1.1" || outline[0].Children[0].Page != 0 {
		t.Errorf("outline[0].Children = %+v", outline[0].Children)
	}
	if outline[1].Title != "第二章" || outline[1].Page != 1 {
		t.Errorf("outline[1] = %+v, want 第二章 page 1", outline[1])
	}
	if outline[2].Title != "Appendix" || outline[2].Page != -1 {
		t.Errorf("outline[2] = %+v, want Appendix page -1", outline[2])
	}
}

type countingResponseWriter struct {
	http.ResponseWriter
	bytes *atomic.Int64
}

func (c *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.bytes.Add(int64(n))
	return n, err
}

func servePDFWithCount(t *testing.T, data []byte) (*httptest.Server, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var bytesServed atomic.Int64
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		cw := &countingResponseWriter{ResponseWriter: w, bytes: &bytesServed}
		http.ServeContent(cw, r, "doc.pdf", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv, &bytesServed, &requests
}

func TestStreamingRange(t *testing.T) {
	e := newTestEngine(t, Config{})
	pdfData := testPaddedPDF(20, 8<<20)
	total := int64(len(pdfData))
	if total < 8<<20 {
		t.Fatalf("padded pdf unexpectedly small: %d", total)
	}
	srv, bytesServed, requests := servePDFWithCount(t, pdfData)
	ctx := context.Background()

	doc, err := e.Open(ctx, DocumentSource{StreamURL: srv.URL + "/doc.pdf", Size: total}, "")
	if err != nil {
		t.Fatalf("Open stream: %v", err)
	}
	if doc.PageCount() != 20 {
		t.Fatalf("PageCount = %d, want 20", doc.PageCount())
	}
	afterOpen := bytesServed.Load()
	if afterOpen >= total/2 {
		t.Errorf("Open fetched %d of %d bytes, expected streaming progress", afterOpen, total)
	}
	img, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage streamed page0: %v", err)
	}
	if _, dark := countInk(img); dark < 500 {
		t.Errorf("streamed page0 has too little ink: %d", dark)
	}
	afterRender := bytesServed.Load()
	readerBytes := doc.reader.bytesFetchedCount()
	reqCount := doc.reader.requestCountValue()
	t.Logf("streaming pdf total=%d afterOpen=%d afterPage0=%d readerFetched=%d rangeRequests=%d httpRequests=%d",
		total, afterOpen, afterRender, readerBytes, reqCount, requests.Load())
	if afterRender >= total/2 {
		t.Errorf("first page render fetched %d of %d bytes, expected less than half", afterRender, total)
	}
	if readerBytes != afterRender {
		t.Errorf("reader fetched %d != server wrote %d", readerBytes, afterRender)
	}
	// Text works on streamed document too.
	pageText, err := doc.PageText(ctx, 0)
	if err != nil || !strings.Contains(pageText, "Page 1") {
		t.Errorf("streamed PageText(0) = %q, %v; want Page 1", pageText, err)
	}
	if err := doc.Close(); err != nil {
		t.Errorf("stream doc Close: %v", err)
	}
	if err := doc.Close(); err != nil {
		t.Errorf("second stream doc Close: %v", err)
	}

	// Same document from a local file should render identical pixels.
	localPath := writeTempPDF(t, "padded.pdf", pdfData)
	localDoc, err := e.Open(ctx, DocumentSource{LocalPath: localPath}, "")
	if err != nil {
		t.Fatalf("Open local padded: %v", err)
	}
	defer localDoc.Close()
	localImg, err := localDoc.RenderPage(ctx, 0, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != localImg.Bounds() || !bytes.Equal(img.Pix, localImg.Pix) {
		t.Error("streamed render differs from local render")
	}
}

func TestStreamingScatteredObjects(t *testing.T) {
	e := newTestEngine(t, Config{})
	pad := 1 << 20
	pdfData := testScatteredOutlinePDF(pad)
	total := int64(len(pdfData))
	srv, bytesServed, requests := servePDFWithCount(t, pdfData)
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{StreamURL: srv.URL, Size: total}, "")
	if err != nil {
		t.Fatalf("Open scattered stream: %v", err)
	}
	defer doc.Close()
	if doc.PageCount() != 1 {
		t.Fatalf("PageCount = %d, want 1", doc.PageCount())
	}
	outline, err := doc.Outline(ctx)
	if err != nil {
		t.Fatalf("Outline streamed: %v", err)
	}
	if len(outline) != 1 || outline[0].Title != "Middle Outline" || outline[0].Page != 0 {
		t.Fatalf("Outline = %+v, want Middle Outline page 0", outline)
	}
	w, h := doc.PageSize(0)
	if w != 200 || h != 100 {
		t.Errorf("PageSize = %vx%v, want 200x100", w, h)
	}
	img, err := doc.RenderPage(ctx, 0, RenderOptions{DPI: 72})
	if err != nil {
		t.Fatalf("RenderPage scattered: %v", err)
	}
	if nonWhite, _ := countInk(img); nonWhite < 100 {
		t.Errorf("scattered page ink too small: %d", nonWhite)
	}
	used := bytesServed.Load()
	t.Logf("scattered stream total=%d fetched=%d requests=%d", total, used, requests.Load())
	if used >= total/2 {
		t.Errorf("scattered stream fetched %d of %d bytes, expected incremental loading", used, total)
	}
}

func TestStreamingErrorsAndCancel(t *testing.T) {
	e := newTestEngine(t, Config{})
	ctx := context.Background()

	// Server that does not support Range requests.
	noRangePDF := testPaddedPDF(4, 1<<20)
	noRange := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(noRangePDF)
	}))
	defer noRange.Close()
	if _, err := e.Open(ctx, DocumentSource{StreamURL: noRange.URL, Size: int64(len(noRangePDF))}, ""); err == nil {
		t.Error("Open against server ignoring Range returned nil error")
	}

	// HTTP error.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer errSrv.Close()
	if _, err := e.Open(ctx, DocumentSource{StreamURL: errSrv.URL, Size: 12345}, ""); err == nil {
		t.Error("Open against 403 server returned nil error")
	}

	// Invalid PDF data over valid Range server.
	bad := []byte("this is not a pdf file at all")
	badSrv, _, _ := servePDFWithCount(t, bad)
	if _, err := e.Open(ctx, DocumentSource{StreamURL: badSrv.URL, Size: int64(len(bad))}, ""); err == nil {
		t.Error("Open invalid PDF stream returned nil error")
	}

	// A network error while fetching data for a page must surface as an error,
	// not as a silently blank render.
	pad := 256 << 10
	failPDF := buildPDF([][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Contents 5 0 R >>"),
		pdfStream(make([]byte, pad), ""),
		pdfStringStream("0 0 1 rg 10 10 50 50 re f"),
		pdfStream(make([]byte, pad), ""),
	}, 1, "")
	var failRequests atomic.Int64
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failRequests.Add(1) > 2 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, "fail.pdf", time.Time{}, bytes.NewReader(failPDF))
	}))
	defer failSrv.Close()
	failDoc, err := e.Open(ctx, DocumentSource{StreamURL: failSrv.URL, Size: int64(len(failPDF))}, "")
	if err != nil {
		t.Fatalf("Open before range failure: %v", err)
	}
	if img, err := failDoc.RenderPage(ctx, 0, RenderOptions{DPI: 72}); err == nil {
		t.Errorf("RenderPage after range 500 returned nil error (img=%v)", img != nil)
	}
	failDoc.Close()

	// Context cancellation while waiting for a slow Range response.
	unblock := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-unblock:
		}
	}))
	defer slow.Close()
	defer close(unblock)
	cctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = e.Open(cctx, DocumentSource{StreamURL: slow.URL, Size: 100000}, "")
	if err == nil {
		t.Fatal("Open slow server returned nil error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Open slow server err = %v, want context.DeadlineExceeded", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("canceled Open took too long: %v", time.Since(start))
	}
}

func TestPasswordSentinels(t *testing.T) {
	e := newTestEngine(t, Config{})
	pdfData := testEncryptedPDF()
	localPath := writeTempPDF(t, "enc.pdf", pdfData)
	ctx := context.Background()

	if _, err := e.Open(ctx, DocumentSource{LocalPath: localPath}, ""); !errors.Is(err, ErrPasswordRequired) {
		t.Errorf("empty password local err = %v, want ErrPasswordRequired", err)
	}
	if _, err := e.Open(ctx, DocumentSource{LocalPath: localPath}, "wrong"); !errors.Is(err, ErrInvalidPassword) {
		t.Errorf("wrong password local err = %v, want ErrInvalidPassword", err)
	}
	doc, err := e.Open(ctx, DocumentSource{LocalPath: localPath}, "secret")
	if err != nil {
		t.Fatalf("correct password local: %v", err)
	}
	text, err := doc.PageText(ctx, 0)
	if err != nil || text != "Secret" {
		t.Errorf("encrypted local PageText = %q, %v; want Secret", text, err)
	}
	if err := doc.Close(); err != nil {
		t.Fatal(err)
	}

	srv, bytesServed, _ := servePDFWithCount(t, pdfData)
	size := int64(len(pdfData))
	if _, err := e.Open(ctx, DocumentSource{StreamURL: srv.URL, Size: size}, ""); !errors.Is(err, ErrPasswordRequired) {
		t.Errorf("empty password stream err = %v, want ErrPasswordRequired", err)
	}
	if _, err := e.Open(ctx, DocumentSource{StreamURL: srv.URL, Size: size}, "wrong"); !errors.Is(err, ErrInvalidPassword) {
		t.Errorf("wrong password stream err = %v, want ErrInvalidPassword", err)
	}
	sdoc, err := e.Open(ctx, DocumentSource{StreamURL: srv.URL, Size: size}, "secret")
	if err != nil {
		t.Fatalf("correct password stream: %v", err)
	}
	text, err = sdoc.PageText(ctx, 0)
	if err != nil || text != "Secret" {
		t.Errorf("encrypted stream PageText = %q, %v; want Secret", text, err)
	}
	if sdoc.PageCount() != 1 {
		t.Errorf("encrypted stream PageCount = %d, want 1", sdoc.PageCount())
	}
	if err := sdoc.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("encrypted stream cumulative bytes served over 3 opens: %d (file size %d)", bytesServed.Load(), size)
}

func TestErrorsLifecycleAndConcurrency(t *testing.T) {
	if _, err := New(Config{MaxWorkers: -1}); err == nil {
		t.Error("New negative MaxWorkers returned nil error")
	}
	if _, err := New(Config{RangeBlockSize: -1}); err == nil {
		t.Error("New negative RangeBlockSize returned nil error")
	}
	e, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	badPath := writeTempPDF(t, "bad.pdf", []byte("not a pdf"))
	if _, err := e.Open(ctx, DocumentSource{LocalPath: badPath}, ""); err == nil {
		t.Error("Open invalid local PDF returned nil error")
	}
	if _, err := e.Open(ctx, DocumentSource{}, ""); err == nil {
		t.Error("Open empty source returned nil error")
	}
	if _, err := e.Open(ctx, DocumentSource{StreamURL: "http://127.0.0.1:1/x", Size: 0}, ""); err == nil {
		t.Error("Open stream with zero size returned nil error")
	}
	if _, err := e.Open(ctx, DocumentSource{LocalPath: filepath.Join(t.TempDir(), "missing.pdf")}, ""); err == nil {
		t.Error("Open missing file returned nil error")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.Open(canceled, DocumentSource{LocalPath: badPath}, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("Open canceled ctx err = %v, want context.Canceled", err)
	}

	// Multiple open documents sharing the single worker, used concurrently.
	pdfPath := writeTempPDF(t, "multi.pdf", testMultiPagePDF())
	docA, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatal(err)
	}
	docB, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, "")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			d := docA
			if i%2 == 1 {
				d = docB
			}
			if _, err := d.RenderPage(ctx, i%5, RenderOptions{DPI: 36}); err != nil {
				errCh <- err
			}
			if _, err := d.PageText(ctx, 0); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("concurrent doc operation: %v", err)
	}

	if err := docA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := docA.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := docA.PageText(ctx, 0); !errors.Is(err, errDocumentClosed) {
		t.Errorf("PageText after Close err = %v, want errDocumentClosed", err)
	}
	if _, err := docA.RenderPage(ctx, 0, RenderOptions{DPI: 72}); !errors.Is(err, errDocumentClosed) {
		t.Errorf("RenderPage after Close err = %v, want errDocumentClosed", err)
	}
	if _, err := docA.FindText(ctx, 0, "Hello"); !errors.Is(err, errDocumentClosed) {
		t.Errorf("FindText after Close err = %v, want errDocumentClosed", err)
	}
	if _, err := docA.Outline(ctx); !errors.Is(err, errDocumentClosed) {
		t.Errorf("Outline after Close err = %v, want errDocumentClosed", err)
	}
	if w, h := docA.PageSize(0); w != 0 || h != 0 {
		t.Errorf("PageSize after Close = %vx%v, want 0x0", w, h)
	}

	// Engine.Close closes remaining documents and is idempotent.
	if err := e.Close(); err != nil {
		t.Fatalf("Engine.Close: %v", err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("second Engine.Close: %v", err)
	}
	if _, err := e.Open(ctx, DocumentSource{LocalPath: pdfPath}, ""); !errors.Is(err, errEngineClosed) {
		t.Errorf("Open after Engine.Close err = %v, want errEngineClosed", err)
	}
	if _, err := docB.PageText(ctx, 0); !errors.Is(err, errDocumentClosed) {
		t.Errorf("docB PageText after Engine.Close err = %v, want errDocumentClosed", err)
	}
}

func logNativePDFFontDiagnostics(t *testing.T, e *Engine) {
	t.Helper()
	for _, dir := range defaultFontDirs() {
		dir = expandFontDir(dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Logf("font dir %q: %v", dir, err)
			continue
		}
		var sample []string
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := strings.ToLower(ent.Name())
			for _, key := range []string{"song", "hei", "kai", "ming", "cjk", "unicode", "han", "uming", "ukai", "wqy", "wenquanyi", "simsun", "msyh", "yahei"} {
				if strings.Contains(name, key) {
					sample = append(sample, ent.Name())
					break
				}
			}
		}
		t.Logf("font dir %q: %d entries, cjk-like=%v", dir, len(entries), sample)
	}
	if e == nil || e.stageRoot == "" {
		t.Log("font stage: empty")
		return
	}
	root := filepath.Join(e.stageRoot, "share", "fonts")
	count := 0
	var files []string
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		count++
		if len(files) < 12 {
			files = append(files, strings.TrimPrefix(path, root+string(os.PathSeparator)))
		}
		return nil
	})
	t.Logf("font stage root=%q files=%d sample=%v", root, count, files)
	if len(e.workers) > 0 && e.workers[0].inst != nil {
		diagHost := filepath.Join(root, "diag.pdf")
		if err := os.WriteFile(diagHost, testSingleTextPDF("mounted-fs"), 0o644); err == nil {
			diagGuest := "/usr/share/fonts/diag.pdf"
			resp, err := e.workers[0].inst.FPDF_LoadDocument(&requests.FPDF_LoadDocument{Path: &diagGuest})
			if err != nil {
				t.Logf("mounted FS diagnostic: PDFium FPDF_LoadDocument failed: %v", err)
			} else {
				t.Logf("mounted FS diagnostic: PDFium FPDF_LoadDocument OK (%s)", resp.Document)
				p := requests.Page{ByIndex: &requests.PageByIndex{Document: resp.Document, Index: 0}}
				if rp, rerr := e.workers[0].inst.RenderPageInPixels(&requests.RenderPageInPixels{Page: p, Width: 300}); rerr != nil {
					t.Logf("mounted FS diagnostic: render via path failed: %v", rerr)
				} else {
					nw, dk := countInk(rp.Result.Image)
					t.Logf("mounted FS diagnostic: render via path nonWhite=%d dark=%d", nw, dk)
				}
				_, _ = e.workers[0].inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: resp.Document})
			}
		}
	}
	for _, base := range []string{"SimSun", "MicrosoftYaHei", "NSimSun", "MingLiU"} {
		pth := writeTempPDF(t, "diag-"+base+".pdf", testChineseNamedFontPDF(base))
		d, err := e.Open(context.Background(), DocumentSource{LocalPath: pth}, "")
		if err != nil {
			t.Logf("named font diagnostic %s: open failed: %v", base, err)
			continue
		}
		img, err := d.RenderPage(context.Background(), 0, RenderOptions{DPI: 96})
		if err != nil {
			t.Logf("named font diagnostic %s: render failed: %v", base, err)
			_ = d.Close()
			continue
		}
		nw, dk := countInk(img)
		t.Logf("named font diagnostic %s: nonWhite=%d dark=%d", base, nw, dk)
		_ = d.Close()
	}
	for _, name := range []string{"000-simsun.ttc", "000-msyh.ttc", "000-simhei.ttf", "000-mingliu.ttc", "000-msyhbd.ttc"} {
		st, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			t.Logf("staged font %s: %v", name, err)
		} else {
			t.Logf("staged font %s: %d bytes", name, st.Size())
		}
	}
}

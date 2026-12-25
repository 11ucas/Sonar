package docparse

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// ---------------------------------------------------------------------------
// PDF fixture: FlateDecode content streams + ToUnicode CMap for CJK text.
// ---------------------------------------------------------------------------

type pdfFixturePage struct {
	lines []string // ASCII lines rendered with Helvetica (WinAnsi)
	cjk   []rune   // CJK text rendered with a CID font through a ToUnicode CMap
}

// buildFlateCJKPDF builds a valid PDF 1.4 file with:
//   - FlateDecode-compressed page content streams
//   - a Type0/Identity-H font whose ToUnicode CMap maps 1-byte codes to CJK runes
//   - a ToUnicode CMap stream, itself FlateDecode-compressed
func buildFlateCJKPDF(t *testing.T, pages []pdfFixturePage) []byte {
	t.Helper()
	if len(pages) == 0 {
		t.Fatal("buildFlateCJKPDF requires at least one page")
	}
	var buf bytes.Buffer
	offsets := map[int]int{}
	writef := func(format string, args ...any) {
		fmt.Fprintf(&buf, format, args...)
	}

	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")

	writeObj := func(num int, body func()) {
		offsets[num] = buf.Len()
		writef("%d 0 obj\n", num)
		body()
		writef("\nendobj\n")
	}

	firstPageObj := 3
	pageObjs := make([]int, len(pages))
	contentObjs := make([]int, len(pages))
	for i := range pages {
		pageObjs[i] = firstPageObj + i*2
		contentObjs[i] = firstPageObj + i*2 + 1
	}
	fontObj := firstPageObj + len(pages)*2
	toUnicodeObj := fontObj + 1
	fontDescriptorObj := fontObj + 2
	helvObj := fontObj + 3

	// Build a ToUnicode CMap mapping every distinct CJK rune to a 1-byte code
	// starting at 0x01. Real PDFs use 2-byte CIDs; the CMap code-space and
	// lookup logic are width-agnostic, so this exercises the same path.
	codeForRune := map[rune]byte{}
	var cmapRunes []rune
	nextCode := 1
	for _, pg := range pages {
		for _, r := range pg.cjk {
			if _, seen := codeForRune[r]; seen {
				continue
			}
			codeForRune[r] = byte(nextCode)
			cmapRunes = append(cmapRunes, r)
			nextCode++
		}
	}

	var cmapBuf bytes.Buffer
	cmapBuf.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	cmapBuf.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	cmapBuf.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	cmapBuf.WriteString("1 begincodespacerange\n<00> <ff>\nendcodespacerange\n")
	if len(cmapRunes) > 0 {
		cmapBuf.WriteString(fmt.Sprintf("%d beginbfchar\n", len(cmapRunes)))
		for _, r := range cmapRunes {
			units := utf16.Encode([]rune{r})
			var dst bytes.Buffer
			for _, u := range units {
				_ = binary.Write(&dst, binary.BigEndian, u)
			}
			cmapBuf.WriteString(fmt.Sprintf("<%02X> <%X>\n", codeForRune[r], dst.Bytes()))
		}
		cmapBuf.WriteString("endbfchar\n")
	}
	cmapBuf.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	cmapFlate := zlibCompress(t, cmapBuf.Bytes())

	contents := make([][]byte, len(pages))
	for i, pg := range pages {
		var cs bytes.Buffer
		cs.WriteString("BT\n")
		y := 720
		for _, line := range pg.lines {
			cs.WriteString(fmt.Sprintf("/F1 18 Tf\n72 %d Td\n", y))
			cs.WriteString("(" + pdfEscapeLiteral(line) + ") Tj\n")
			y -= 24
		}
		if len(pg.cjk) > 0 {
			var codes []byte
			for _, r := range pg.cjk {
				codes = append(codes, codeForRune[r])
			}
			cs.WriteString(fmt.Sprintf("/F2 16 Tf\n72 %d Td\n", y))
			cs.WriteString(fmt.Sprintf("<%X> Tj\n", codes))
			y -= 24
		}
		cs.WriteString("ET\n")
		contents[i] = zlibCompress(t, cs.Bytes())
	}

	writeObj(1, func() { writef("<< /Type /Catalog /Pages 2 0 R >>") })
	writeObj(2, func() {
		kids := ""
		for i, num := range pageObjs {
			if i > 0 {
				kids += " "
			}
			kids += fmt.Sprintf("%d 0 R", num)
		}
		writef("<< /Type /Pages /Count %d /Kids [ %s ] >>", len(pages), kids)
	})
	for i := range pages {
		pageNum, contentNum := pageObjs[i], contentObjs[i]
		writeObj(pageNum, func() {
			writef("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] "+
				"/Resources << /Font << /F1 %d 0 R /F2 %d 0 R >> >> /Contents %d 0 R >>",
				helvObj, fontObj, contentNum)
		})
		data := contents[i]
		writeObj(contentNum, func() {
			writef("<< /Length %d /Filter /FlateDecode >>\nstream\n", len(data))
			buf.Write(data)
			writef("\nendstream")
		})
	}
	writeObj(helvObj, func() {
		writef("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	})
	writeObj(fontObj, func() {
		writef("<< /Type /Font /Subtype /Type0 /BaseFont /CJKTest /Encoding /Identity-H "+
			"/DescendantFonts [ << /Type /Font /Subtype /CIDFontType2 /BaseFont /CJKTest "+
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
			"/FontDescriptor %d 0 R >> ] /ToUnicode %d 0 R >>", fontDescriptorObj, toUnicodeObj)
	})
	writeObj(toUnicodeObj, func() {
		writef("<< /Length %d /Filter /FlateDecode >>\nstream\n", len(cmapFlate))
		buf.Write(cmapFlate)
		writef("\nendstream")
	})
	writeObj(fontDescriptorObj, func() {
		writef("<< /Type /FontDescriptor /FontName /CJKTest /Flags 4 >>")
	})

	maxObj := helvObj
	xrefStart := buf.Len()
	writef("xref\n0 %d\n", maxObj+1)
	writef("0000000000 65535 f \n")
	for n := 1; n <= maxObj; n++ {
		off, ok := offsets[n]
		if !ok {
			writef("0000000000 00000 f \n")
			continue
		}
		writef("%010d 00000 n \n", off)
	}
	writef("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxObj+1, xrefStart)
	return buf.Bytes()
}

func pdfEscapeLiteral(s string) string {
	var out bytes.Buffer
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '(', ')', '\\':
			out.WriteByte('\\')
			out.WriteByte(c)
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// buildXrefStreamPDF builds a PDF 1.5 file with a compressed cross-reference
// stream instead of a traditional xref table. It has one page whose content
// stream is FlateDecode-compressed.
func buildXrefStreamPDF(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	offsets := map[int]int{}
	writef := func(format string, args ...any) {
		fmt.Fprintf(&buf, format, args...)
	}
	writeObj := func(num int, body func()) {
		offsets[num] = buf.Len()
		writef("%d 0 obj\n", num)
		body()
		writef("\nendobj\n")
	}

	buf.WriteString("%PDF-1.5\n%\xe2\xe3\xcf\xd3\n")

	content := zlibCompress(t, []byte("BT\n/F1 18 Tf\n72 720 Td\n("+pdfEscapeLiteral(text)+") Tj\nET\n"))

	writeObj(1, func() { writef("<< /Type /Catalog /Pages 2 0 R >>") })
	writeObj(2, func() { writef("<< /Type /Pages /Count 1 /Kids [ 3 0 R ] >>") })
	writeObj(3, func() {
		writef("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] " +
			"/Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
	})
	writeObj(4, func() {
		writef("<< /Length %d /Filter /FlateDecode >>\nstream\n", len(content))
		buf.Write(content)
		writef("\nendstream")
	})
	writeObj(5, func() {
		writef("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	})

	// Xref stream object 6. Trailer keys live in the stream dict.
	xrefOffset := buf.Len()
	const xrefNum = 6
	offsets[xrefNum] = xrefOffset

	// W = [1, 4, 2]: type, offset/streamobj, gen/index.
	rowLen := 7
	xrefData := make([]byte, 0, rowLen*(xrefNum+1))
	appendRow := func(typ byte, f2 uint32, f3 uint16) {
		var row [7]byte
		row[0] = typ
		binary.BigEndian.PutUint32(row[1:5], f2)
		binary.BigEndian.PutUint16(row[5:7], f3)
		xrefData = append(xrefData, row[:]...)
	}
	appendRow(0, 0, 65535) // object 0 (free)
	for n := 1; n <= xrefNum; n++ {
		appendRow(1, uint32(offsets[n]), 0)
	}
	xrefFlate := zlibCompress(t, xrefData)

	writef("%d 0 obj\n", xrefNum)
	writef("<< /Type /XRef /Size %d /W [1 4 2] /Root 1 0 R /Length %d /Filter /FlateDecode >>\nstream\n",
		xrefNum+1, len(xrefFlate))
	buf.Write(xrefFlate)
	writef("\nendstream\nendobj\n")
	writef("startxref\n%d\n%%%%EOF\n", xrefOffset)
	return buf.Bytes()
}

// buildRawContentPDF builds a one-page PDF whose content stream is exactly
// rawContent, so tests can drive specific text operators.
func buildRawContentPDF(t *testing.T, rawContent string) []byte {
	t.Helper()
	var buf bytes.Buffer
	offsets := map[int]int{}
	writef := func(format string, args ...any) {
		fmt.Fprintf(&buf, format, args...)
	}
	writeObj := func(num int, body func()) {
		offsets[num] = buf.Len()
		writef("%d 0 obj\n", num)
		body()
		writef("\nendobj\n")
	}

	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	content := zlibCompress(t, []byte(rawContent))
	writeObj(1, func() { writef("<< /Type /Catalog /Pages 2 0 R >>") })
	writeObj(2, func() { writef("<< /Type /Pages /Count 1 /Kids [ 3 0 R ] >>") })
	writeObj(3, func() {
		writef("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] " +
			"/Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
	})
	writeObj(4, func() {
		writef("<< /Length %d /Filter /FlateDecode >>\nstream\n", len(content))
		buf.Write(content)
		writef("\nendstream")
	})
	writeObj(5, func() {
		writef("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	})
	xrefStart := buf.Len()
	writef("xref\n0 6\n")
	writef("0000000000 65535 f \n")
	for n := 1; n <= 5; n++ {
		writef("%010d 00000 n \n", offsets[n])
	}
	writef("trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefStart)
	return buf.Bytes()
}

func zlibCompress(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ---------------------------------------------------------------------------
// DOCX fixture
// ---------------------------------------------------------------------------

func writeFixtureDocx(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	files := map[string]string{
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Introduction</w:t></w:r></w:p>
  <w:p><w:r><w:t>This is the introduction paragraph.</w:t></w:r></w:p>
  <w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Details</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>First bullet</w:t></w:r></w:p>
  <w:tbl><w:tr><w:tc><w:p><w:r><w:t>Key</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Value</w:t></w:r></w:p></w:tc></w:tr>
  <w:tr><w:tc><w:p><w:r><w:t>alpha</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>1</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body></w:document>`,
		"word/styles.xml": `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style>
  <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:pPr><w:outlineLvl w:val="1"/></w:pPr></w:style>
</w:styles>`,
		"word/numbering.xml": `<?xml version="1.0"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/></w:lvl></w:abstractNum>
  <w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
</w:numbering>`,
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// ---------------------------------------------------------------------------
// Image fixtures
// ---------------------------------------------------------------------------

func writeLargeJPEG(t *testing.T, path string, width, height int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8(x % 256),
				G: uint8(y % 256),
				B: uint8((x * y) % 256),
				A: 255,
			})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
}

func writePNG(t *testing.T, path string, width, height int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.NRGBA{R: 20, G: 120, B: 200, A: 200})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// writeGBK encodes s as GBK bytes.
func writeGBK(t *testing.T, s string) []byte {
	t.Helper()
	out, _, err := transform.Bytes(simplifiedchinese.GBK.NewEncoder(), []byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

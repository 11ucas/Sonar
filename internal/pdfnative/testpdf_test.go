package pdfnative

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"encoding/hex"
	"fmt"
	"strings"
)

func buildPDF(objects [][]byte, root int, trailerExtra string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(obj)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(objects)+1)
	b.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %d 0 R", len(objects)+1, root)
	if trailerExtra != "" {
		b.WriteString(" ")
		b.WriteString(trailerExtra)
	}
	fmt.Fprintf(&b, " >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return b.Bytes()
}

func pdfStream(content []byte, extraDict string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "<< /Length %d", len(content))
	if extraDict != "" {
		b.WriteString(" ")
		b.WriteString(extraDict)
	}
	b.WriteString(" >>\nstream\n")
	b.Write(content)
	b.WriteString("\nendstream")
	return b.Bytes()
}

func pdfStringStream(content string) []byte {
	return pdfStream([]byte(content), "")
}

func pdfObj(s string) []byte { return []byte(s) }

// testMultiPagePDF returns a 5-page document:
//
//	0: 300x400 portrait, two lines of Helvetica text
//	1: 612x792, "Second Page"
//	2: 200x400 /Rotate 90, red marker + text
//	3: 200x300 /Rotate 180, red marker
//	4: 200x300 /Rotate 270, red marker
func testMultiPagePDF() []byte {
	type pageSpec struct {
		content string
		page    string
	}
	specs := []pageSpec{
		{
			content: "BT /F1 20 Tf 30 320 Td (Hello World) Tj 0 -30 Td (Hello Again) Tj ET",
			page:    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 3 0 R >> >> /Contents 4 0 R >>",
		},
		{
			content: "BT /F1 24 Tf 50 700 Td (Second Page) Tj ET",
			page:    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents 6 0 R >>",
		},
		{
			content: "1 0 0 rg 10 10 50 30 re f BT /F1 16 Tf 20 300 Td (Rotated90) Tj ET",
			page:    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 400] /Rotate 90 /Resources << /Font << /F1 3 0 R >> >> /Contents 8 0 R >>",
		},
		{
			content: "1 0 0 rg 10 10 50 30 re f",
			page:    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Rotate 180 /Resources << /Font << /F1 3 0 R >> >> /Contents 10 0 R >>",
		},
		{
			content: "1 0 0 rg 10 10 50 30 re f",
			page:    "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 300] /Rotate 270 /Resources << /Font << /F1 3 0 R >> >> /Contents 12 0 R >>",
		},
	}
	objects := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [5 0 R 7 0 R 9 0 R 11 0 R 13 0 R] /Count 5 >>"),
		pdfObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
	}
	for i, spec := range specs {
		contentObj := 4 + 2*i
		pageObj := 5 + 2*i
		if len(objects) != contentObj-1 {
			panic("bad object numbering")
		}
		objects = append(objects, pdfStringStream(spec.content))
		if len(objects) != pageObj-1 {
			panic("bad page numbering")
		}
		objects = append(objects, pdfObj(spec.page))
	}
	return buildPDF(objects, 1, "")
}

func testTransparentPDF() []byte {
	content := "/GS1 gs 1 0 0 rg 20 20 100 60 re f"
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /ExtGState << /GS1 4 0 R >> >> /Contents 5 0 R >>"),
		pdfObj("<< /Type /ExtGState /ca 0.5 /CA 0.5 >>"),
		pdfStringStream(content),
	}
	return buildPDF(objs, 1, "")
}

func testSingleTextPDF(text string) []byte {
	content := fmt.Sprintf("BT /F1 24 Tf 40 700 Td (%s) Tj ET", text)
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 500 750] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>"),
		pdfObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
		pdfStringStream(content),
	}
	return buildPDF(objs, 1, "")
}

func testManyMatchesPDF(repeats int) []byte {
	var b strings.Builder
	b.WriteString("BT /F1 10 Tf 20 700 Td ")
	for i := 0; i < repeats; i++ {
		if i > 0 {
			b.WriteString("( ) Tj ")
		}
		b.WriteString("(ab) Tj ")
	}
	b.WriteString("ET")
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 1000 750] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>"),
		pdfObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
		pdfStringStream(b.String()),
	}
	return buildPDF(objs, 1, "")
}

// testChinesePDF creates a non-embedded STSong-Light + UniGB-UCS2-H PDF whose
// text is 中文测试 (UTF-16BE bytes 4E2D 6587 6D4B 8BD5).
func testChinesePDF() []byte {
	content := "BT /F1 32 Tf 50 700 Td <4E2D65876D4B8BD5> Tj ET"
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 6 0 R >>"),
		pdfObj("<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light /Encoding /UniGB-UCS2-H /DescendantFonts [5 0 R] >>"),
		pdfObj("<< /Type /Font /Subtype /CIDFontType0 /BaseFont /STSong-Light /CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 2 >> /FontDescriptor 7 0 R /DW 1000 >>"),
		pdfStringStream(content),
		pdfObj("<< /Type /FontDescriptor /FontName /STSong-Light /Flags 4 /FontBBox [-250 -250 1000 1000] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 700 /StemV 80 >>"),
	}
	return buildPDF(objs, 1, "")
}

func testOutlinePDF() []byte {
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R /Outlines 7 0 R /PageMode /UseOutlines >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents 5 0 R >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents 6 0 R >>"),
		pdfStringStream("0 0 1 rg 10 10 50 50 re f"),
		pdfStringStream("1 0 0 rg 10 10 50 50 re f"),
		pdfObj("<< /Type /Outlines /First 8 0 R /Last 11 0 R /Count 3 >>"),
		pdfObj("<< /Title (Chapter 1) /Parent 7 0 R /Next 9 0 R /First 10 0 R /Last 10 0 R /Count 1 /Dest [3 0 R /Fit] >>"),
		pdfObj("<< /Title <FEFF7B2C4E8C7AE0> /Parent 7 0 R /Prev 8 0 R /Next 11 0 R /A << /S /GoTo /D [4 0 R /Fit] >> >>"),
		pdfObj("<< /Title (Section 1.1) /Parent 8 0 R /Dest [3 0 R /XYZ 0 400 null] >>"),
		pdfObj("<< /Title (Appendix) /Parent 7 0 R /Prev 9 0 R >>"),
	}
	return buildPDF(objs, 1, "")
}

// testScatteredOutlinePDF puts the page tree and outline objects between large
// padding streams so they land in blocks that Open does not fetch up front.
func testScatteredOutlinePDF(padding int) []byte {
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 3 0 R /Outlines 7 0 R >>"),
		pdfStream(make([]byte, padding), ""),
		pdfObj("<< /Type /Pages /Kids [4 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 3 0 R /MediaBox [0 0 200 100] /Contents 5 0 R >>"),
		pdfStringStream("0 0 1 rg 10 10 50 50 re f"),
		pdfStream(make([]byte, padding), ""),
		pdfObj("<< /Type /Outlines /First 8 0 R /Last 8 0 R /Count 1 >>"),
		pdfObj("<< /Title (Middle Outline) /Parent 7 0 R /Dest [4 0 R /Fit] >>"),
		pdfStream(make([]byte, padding), ""),
	}
	return buildPDF(objs, 1, "")
}

// testPaddedPDF builds a multi-page PDF with an unreferenced padding stream.
// Page objects and content stay near the beginning; the padding stream sits
// between them and the xref table at the end.
func testPaddedPDF(pages int, paddingBytes int) []byte {
	objects := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		nil, // pages placeholder
		pdfObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
	}
	kids := make([]string, 0, pages)
	for i := 0; i < pages; i++ {
		contentObj := 4 + 2*i
		pageObj := 5 + 2*i
		if len(objects) != contentObj-1 {
			panic("bad object numbering")
		}
		content := fmt.Sprintf("0 0 0 rg 20 20 60 60 re f BT /F1 14 Tf 20 680 Td (Page %d) Tj ET", i+1)
		objects = append(objects, pdfStringStream(content))
		if len(objects) != pageObj-1 {
			panic("bad page numbering")
		}
		objects = append(objects, pdfObj(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>",
			contentObj)))
		kids = append(kids, fmt.Sprintf("%d 0 R", pageObj))
	}
	objects[1] = pdfObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages))
	if paddingBytes > 0 {
		objects = append(objects, pdfStream(bytes.Repeat([]byte("A"), paddingBytes), ""))
	}
	return buildPDF(objects, 1, "")
}

var rc4PasswordPadding = []byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41,
	0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80,
	0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

func padPassword(pw string) []byte {
	out := make([]byte, 32)
	n := copy(out, []byte(pw))
	copy(out[n:], rc4PasswordPadding[:32-n])
	return out
}

func rc4Crypt(key, data []byte) []byte {
	c, err := rc4.NewCipher(key)
	if err != nil {
		panic(err)
	}
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out
}

func objectKey(fileKey []byte, objNum int) []byte {
	h := md5.New()
	h.Write(fileKey)
	h.Write([]byte{byte(objNum), byte(objNum >> 8), byte(objNum >> 16), 0, 0})
	sum := h.Sum(nil)
	return sum[:10]
}

// testEncryptedPDF returns a standard security handler RC4-40 PDF with user
// password "secret" and owner password "owner".
func testEncryptedPDF() []byte {
	const userPW = "secret"
	const ownerPW = "owner"
	pPerm := int32(-4)
	fileID := []byte("0123456789abcdef")
	idHex := hex.EncodeToString(fileID)

	ownerKey := md5.Sum(padPassword(ownerPW))
	oVal := rc4Crypt(ownerKey[:5], padPassword(userPW))

	h := md5.New()
	h.Write(padPassword(userPW))
	h.Write(oVal)
	h.Write([]byte{byte(pPerm), byte(pPerm >> 8), byte(pPerm >> 16), byte(pPerm >> 24)})
	h.Write(fileID)
	fileKey := h.Sum(nil)[:5]
	uVal := rc4Crypt(fileKey, rc4PasswordPadding)

	plainContent := []byte("BT /F1 18 Tf 20 50 Td (Secret) Tj ET")
	encContent := rc4Crypt(objectKey(fileKey, 6), plainContent)

	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /Font << /F1 4 0 R >> >> /Contents 6 0 R >>"),
		pdfObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
		pdfObj(fmt.Sprintf("<< /Filter /Standard /V 1 /R 2 /Length 40 /O <%s> /U <%s> /P %d >>", hex.EncodeToString(oVal), hex.EncodeToString(uVal), pPerm)),
		pdfStream(encContent, ""),
	}
	trailer := fmt.Sprintf("/Encrypt 5 0 R /ID [<%s> <%s>]", idHex, idHex)
	return buildPDF(objs, 1, trailer)
}

// testChineseNamedFontPDF builds a non-embedded CJK PDF using baseFont as the
// Type0/CIDFontType2 font name, for font-mapping diagnostics.
func testChineseNamedFontPDF(baseFont string) []byte {
	content := "BT /F1 32 Tf 50 700 Td <4E2D65876D4B8BD5> Tj ET"
	objs := [][]byte{
		pdfObj("<< /Type /Catalog /Pages 2 0 R >>"),
		pdfObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		pdfObj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 6 0 R >>"),
		pdfObj("<< /Type /Font /Subtype /Type0 /BaseFont /" + baseFont + " /Encoding /UniGB-UCS2-H /DescendantFonts [5 0 R] >>"),
		pdfObj("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /" + baseFont + " /CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 2 >> /FontDescriptor 7 0 R /DW 1000 >>"),
		pdfStringStream(content),
		pdfObj("<< /Type /FontDescriptor /FontName /" + baseFont + " /Flags 4 /FontBBox [-250 -250 1000 1000] /ItalicAngle 0 /Ascent 880 /Descent -120 /CapHeight 700 /StemV 80 >>"),
	}
	return buildPDF(objs, 1, "")
}

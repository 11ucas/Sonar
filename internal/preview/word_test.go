package preview

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func writeTestDocx(t *testing.T, dir, name string, files map[string][]byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, b := range files {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func wordTestFixtureFiles() map[string][]byte {
	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
<w:body>
  <w:p>
    <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
    <w:bookmarkStart w:id="0" w:name="intro"/>
    <w:r><w:t>Introduction</w:t></w:r>
  </w:p>
  <w:p>
    <w:pPr><w:jc w:val="center"/><w:spacing w:before="120" w:after="240" w:line="360" w:lineRule="auto"/><w:ind w:left="360" w:firstLine="180"/></w:pPr>
    <w:r><w:rPr><w:b/><w:i/><w:u w:val="single"/><w:color w:val="FF0000"/><w:sz w:val="28"/><w:rFonts w:ascii="Calibri" w:eastAsia="Microsoft YaHei"/></w:rPr><w:t xml:space="preserve">Hello </w:t></w:r>
    <w:r><w:rPr><w:strike/><w:highlight w:val="yellow"/><w:vertAlign w:val="superscript"/></w:rPr><w:t>World</w:t></w:r>
    <w:r><w:rPr><w:rStyle w:val="Emph"/></w:rPr><w:t xml:space="preserve"> styled</w:t></w:r>
    <w:hyperlink r:id="rIdLink"><w:r><w:t>Example</w:t></w:r></w:hyperlink>
    <w:hyperlink w:anchor="intro"><w:r><w:t>Back</w:t></w:r></w:hyperlink>
    <w:hyperlink r:id="rIdBad"><w:r><w:t>Bad</w:t></w:r></w:hyperlink>
    <w:ins w:id="1"><w:r><w:t xml:space="preserve"> Added</w:t></w:r></w:ins>
    <w:del w:id="2"><w:r><w:delText>Removed</w:delText></w:r></w:del>
    <w:r><w:br/><w:t>NextLine</w:t></w:r>
  </w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>First item</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>Second item</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>Bullet</w:t></w:r></w:p>
  <w:tbl>
    <w:tblPr/>
    <w:tblGrid><w:gridCol w:w="2400"/><w:gridCol w:w="2400"/><w:gridCol w:w="2400"/></w:tblGrid>
    <w:tr><w:trPr><w:tblHeader/></w:trPr>
      <w:tc><w:tcPr><w:gridSpan w:val="2"/><w:shd w:fill="D9EAF7"/><w:tcW w:w="5000" w:type="pct"/></w:tcPr><w:p><w:r><w:t>Merged Header</w:t></w:r></w:p></w:tc>
      <w:tc><w:tcPr><w:vMerge w:val="restart"/><w:vAlign w:val="center"/></w:tcPr><w:p><w:r><w:t>Tall</w:t></w:r></w:p></w:tc>
    </w:tr>
    <w:tr>
      <w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc>
      <w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc>
      <w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p/></w:tc>
    </w:tr>
    <w:tr><w:trPr><w:del/></w:trPr><w:tc><w:p><w:r><w:t>Gone row</w:t></w:r></w:p></w:tc></w:tr>
  </w:tbl>
  <w:p><w:r><w:br w:type="page"/></w:r></w:p>
  <w:sdt><w:sdtPr/><w:sdtContent><w:p><w:pPr><w:pageBreakBefore/></w:pPr><w:r><w:t>After forced break</w:t></w:r></w:p></w:sdtContent></w:sdt>
  <w:p><w:r><w:drawing><wp:inline><wp:extent cx="1905000" cy="952500"/><wp:docPr id="1" name="Picture 1" descr="Logo"/><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rIdImg"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>
  <w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Second Section</w:t></w:r></w:p>
  <w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1800" w:bottom="1440" w:left="1800"/></w:sectPr>
</w:body>
</w:document>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr><w:rFonts w:ascii="Aptos" w:hAnsi="Aptos"/><w:sz w:val="22"/></w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/><w:color w:val="1F4E79"/></w:rPr></w:style>
  <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:pPr><w:outlineLvl w:val="1"/></w:pPr><w:rPr><w:b/><w:sz w:val="26"/></w:rPr></w:style>
  <w:style w:type="character" w:styleId="Emph"><w:name w:val="Emphasis"/><w:rPr><w:i/></w:rPr></w:style>
</w:styles>`
	numbering := `<?xml version="1.0" encoding="UTF-8"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/><w:pPr><w:ind w:left="720" w:hanging="360"/></w:pPr></w:lvl></w:abstractNum>
  <w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/></w:lvl></w:abstractNum>
  <w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
  <w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num>
</w:numbering>`
	rels := `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdLink" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/docs" TargetMode="External"/>
  <Relationship Id="rIdBad" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="javascript:alert(1)" TargetMode="External"/>
  <Relationship Id="rIdImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
  <Relationship Id="rIdEvil" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../secret.png"/>
</Relationships>`
	core := `<?xml version="1.0" encoding="UTF-8"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Test Doc</dc:title><dc:creator>Tester</dc:creator></cp:coreProperties>`
	return map[string][]byte{
		"word/document.xml":            []byte(document),
		"word/styles.xml":              []byte(styles),
		"word/numbering.xml":           []byte(numbering),
		"word/_rels/document.xml.rels": []byte(rels),
		"docProps/core.xml":            []byte(core),
		"word/media/image1.png":        []byte("PNGDATA"),
	}
}

func newWordTestManager(t *testing.T) (*Manager, *provider.Registry) {
	t.Helper()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr, reg
}

func wordTestResolve(t *testing.T, mgr *Manager, reg *provider.Registry, p string) Plan {
	t.Helper()
	ent, err := reg.Local().Stat(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return mgr.Resolve(ent)
}

func TestWordPreviewTypedOpenParseAndImage(t *testing.T) {
	tmp := t.TempDir()
	files := wordTestFixtureFiles()
	files["word/media/image2.tif"] = []byte("TIFFDATA")
	files["word/_rels/document.xml.rels"] = []byte(strings.Replace(string(files["word/_rels/document.xml.rels"]),
		"</Relationships>",
		`  <Relationship Id="rIdTiff" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image2.tif"/>
</Relationships>`, 1))
	docx := writeTestDocx(t, tmp, "report.docx", files)
	mgr, reg := newWordTestManager(t)
	plan := wordTestResolve(t, mgr, reg, docx)
	if plan.Kind != KindWebView || plan.PluginID != "sonar.word" || plan.Editable || plan.Token == "" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if !IsReadonlyDataPlugin("sonar.word") {
		t.Fatal("sonar.word should remain a readonly data plugin")
	}

	// The retired HTTP endpoints and plugin page are gone.
	if resp, err := http.Get(mgr.BaseURL() + "/api/word/meta?nonce=" + mgr.sessionNonce + "&file=" + plan.Token); err != nil {
		t.Fatal(err)
	} else {
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("removed /api/word/meta status = %d, want 404", resp.StatusCode)
		}
	}

	res, err := mgr.OpenWord(plan.Token, false)
	if err != nil {
		t.Fatal(err)
	}
	meta := res.Meta
	blocks := res.Blocks
	if meta.Title != "Test Doc" || meta.Author != "Tester" || meta.Format != "DOCX" {
		t.Fatalf("unexpected meta metadata: %+v", meta)
	}
	if meta.BlockCount != 10 || meta.Truncated || len(blocks) != meta.BlockCount {
		t.Fatalf("unexpected block count/truncated: %+v len=%d", meta, len(blocks))
	}
	if meta.Page.Width != 794 || meta.Page.Height != 1123 || meta.Page.MarginLeft != 120 || meta.Page.MarginTop != 96 {
		t.Fatalf("unexpected page setup: %+v", meta.Page)
	}
	if len(meta.Outline) != 2 || meta.Outline[0].Level != 1 || meta.Outline[0].Text != "Introduction" || meta.Outline[0].Block != 0 || meta.Outline[1].Level != 2 || meta.Outline[1].Text != "Second Section" {
		t.Fatalf("unexpected outline: %+v", meta.Outline)
	}
	if meta.Bookmarks["intro"] != 0 {
		t.Fatalf("unexpected bookmarks: %+v", meta.Bookmarks)
	}
	if meta.ParagraphCount == 0 || meta.CharCount == 0 {
		t.Fatalf("unexpected stats: %+v", meta)
	}

	// Heading paragraph.
	p0 := blocks[0].Paragraph
	if p0 == nil || p0.Heading != 1 || len(p0.Runs) == 0 || p0.Runs[0].Text != "Introduction" || !p0.Runs[0].Bold || p0.Runs[0].FontSize != 16 || p0.Runs[0].Color != "#1F4E79" {
		t.Fatalf("unexpected heading paragraph: %+v", p0)
	}
	if p0.MarginBottom != 11 || p0.LineHeight != 1.08 {
		t.Fatalf("heading should inherit Normal/docDefaults spacing: margin=%d line=%v", p0.MarginBottom, p0.LineHeight)
	}
	if len(p0.Bookmarks) != 1 || p0.Bookmarks[0] != "intro" {
		t.Fatalf("unexpected bookmarks on paragraph: %+v", p0)
	}

	// Styled, linked, tracked-change and line-break paragraph.
	p1 := blocks[1].Paragraph
	if p1 == nil || p1.Align != "center" || p1.MarginLeft != 24 || p1.TextIndent != 12 || p1.MarginTop != 8 || p1.MarginBottom != 16 || p1.LineHeight != 1.5 {
		t.Fatalf("unexpected paragraph layout: %+v", p1)
	}
	byText := map[string]WordRun{}
	var p1Text strings.Builder
	for _, r := range p1.Runs {
		byText[r.Text] = r
		p1Text.WriteString(r.Text)
	}
	if r, ok := byText["Hello "]; !ok || !r.Bold || !r.Italic || !r.Underline || r.Color != "#FF0000" || r.FontSize != 14 || r.FontFamily != "Calibri" || r.FontEastAsia != "Microsoft YaHei" {
		t.Fatalf("unexpected Hello run: %+v (present=%v)", r, ok)
	}
	if r, ok := byText["World"]; !ok || !r.Strike || !r.Superscript || r.Background != "#FFFF00" {
		t.Fatalf("unexpected World run: %+v (present=%v)", r, ok)
	}
	if r, ok := byText[" styled"]; !ok || !r.Italic {
		t.Fatalf("character style Emph not applied: %+v (present=%v)", r, ok)
	}
	if r, ok := byText["Example"]; !ok || r.Link != "https://example.com/docs" || r.LinkKind != "external" {
		t.Fatalf("unexpected external link: %+v (present=%v)", r, ok)
	}
	if r, ok := byText["Back"]; !ok || r.Link != "#intro" || r.LinkKind != "anchor" {
		t.Fatalf("unexpected anchor link: %+v (present=%v)", r, ok)
	}
	foundBad := false
	for _, r := range p1.Runs {
		if strings.Contains(r.Text, "Bad") {
			foundBad = true
			if r.Link != "" {
				t.Fatalf("unsafe javascript link should be stripped: %+v", r)
			}
		}
	}
	if !foundBad {
		t.Fatalf("Bad link text missing from runs: %+v", p1.Runs)
	}
	if !strings.Contains(p1Text.String(), " Added") || strings.Contains(p1Text.String(), "Removed") {
		t.Fatalf("track changes not respected: %q", p1Text.String())
	}
	if !strings.Contains(p1Text.String(), "\nNextLine") {
		t.Fatalf("line break missing: %q", p1Text.String())
	}

	// Numbered and bulleted lists.
	if p := blocks[2].Paragraph; p == nil || p.List == nil || p.List.Marker != "1." || !p.List.Ordered || p.MarginLeft != 48 || p.TextIndent != -24 {
		t.Fatalf("unexpected list item 1: %+v", p)
	}
	if p := blocks[3].Paragraph; p == nil || p.List == nil || p.List.Marker != "2." {
		t.Fatalf("unexpected list item 2: %+v", p)
	}
	if p := blocks[4].Paragraph; p == nil || p.List == nil || p.List.Marker != "•" || p.List.Ordered {
		t.Fatalf("unexpected bullet item: %+v", p)
	}

	// Table with colspan/rowspan, shading, header row and deleted row removal.
	tbl := blocks[5].Table
	if tbl == nil || len(tbl.Rows) != 2 || !tbl.Rows[0].Header {
		t.Fatalf("unexpected table: %+v", tbl)
	}
	if len(tbl.ColWidths) != 3 || tbl.ColWidths[0] != 160 {
		t.Fatalf("unexpected column widths: %+v", tbl.ColWidths)
	}
	r0c0 := tbl.Rows[0].Cells[0]
	if len(tbl.Rows[0].Cells) != 2 || r0c0.ColSpan != 2 || r0c0.Background != "#D9EAF7" || r0c0.WidthPct != 100 || len(r0c0.Blocks) == 0 {
		t.Fatalf("unexpected merged header cell: %+v", r0c0)
	}
	if r0c1 := tbl.Rows[0].Cells[1]; r0c1.RowSpan != 2 || r0c1.VAlign != "middle" {
		t.Fatalf("unexpected vMerge cell: %+v", r0c1)
	}
	if len(tbl.Rows[1].Cells) != 2 || tbl.Rows[1].Cells[0].Blocks[0].Paragraph.Runs[0].Text != "A1" {
		t.Fatalf("unexpected second row: %+v", tbl.Rows[1])
	}

	// Page break, wrapped sdt content with pageBreakBefore (deduped with prior break), image and second heading.
	if blocks[6].Type != "pageBreak" {
		t.Fatalf("expected explicit page break at block 6, got %q", blocks[6].Type)
	}
	if p := blocks[7].Paragraph; p == nil || len(p.Runs) != 1 || p.Runs[0].Text != "After forced break" {
		t.Fatalf("unexpected paragraph after forced break: %+v", p)
	}
	imageBlock := blocks[8].Paragraph
	if imageBlock == nil || len(imageBlock.Runs) != 1 || imageBlock.Runs[0].Image == nil {
		t.Fatalf("unexpected image paragraph: %+v", imageBlock)
	}
	img := *imageBlock.Runs[0].Image
	if img.RelationID != "rIdImg" || img.Width != 200 || img.Height != 100 || img.Alt != "Logo" {
		t.Fatalf("unexpected image run: %+v", img)
	}
	lastHeading := blocks[9].Paragraph
	if lastHeading == nil || lastHeading.Heading != 2 || lastHeading.Runs[0].Text != "Second Section" {
		t.Fatalf("unexpected last heading: %+v", lastHeading)
	}

	// Typed image reads and error classification.
	imgData, err := mgr.ReadWordImage(plan.Token, "rIdImg")
	if err != nil || string(imgData.Data) != "PNGDATA" || imgData.Mime != "image/png" {
		t.Fatalf("image read: data=%q mime=%q err=%v", imgData.Data, imgData.Mime, err)
	}
	for _, badID := range []string{"rIdEvil", "missing", "../secret.png", ""} {
		if _, err := mgr.ReadWordImage(plan.Token, badID); !errors.Is(err, ErrWordImageNotFound) {
			t.Fatalf("image id %q err = %v, want ErrWordImageNotFound", badID, err)
		}
	}
	if _, err := mgr.ReadWordImage(plan.Token, "rIdTiff"); !errors.Is(err, ErrWordImageUnsupported) {
		t.Fatalf("unsupported image err = %v, want ErrWordImageUnsupported", err)
	}
	if _, err := mgr.OpenWord("missing-token", false); !errors.Is(err, ErrWordInvalidToken) {
		t.Fatalf("invalid token open err = %v, want ErrWordInvalidToken", err)
	}
	if _, err := mgr.ReadWordImage("missing-token", "rIdImg"); !errors.Is(err, ErrWordInvalidToken) {
		t.Fatalf("invalid token image err = %v, want ErrWordInvalidToken", err)
	}
	if got := WordErrorCode(fmt.Errorf("wrapped: %w", &WordError{Code: "corrupt"})); got != "corrupt" {
		t.Fatalf("WordErrorCode(wrapped) = %q", got)
	}
}

func TestWordPreviewErrorCodesAndTruncation(t *testing.T) {
	tmp := t.TempDir()
	mgr, reg := newWordTestManager(t)

	// Corrupt file that is not a zip.
	corrupt := filepath.Join(tmp, "broken.docx")
	_ = os.WriteFile(corrupt, []byte("not a zip"), 0o644)
	plan := wordTestResolve(t, mgr, reg, corrupt)
	_, err := mgr.OpenWord(plan.Token, false)
	if WordErrorCode(err) != "corrupt" || !errors.Is(err, ErrWordCorrupt) {
		t.Fatalf("corrupt docx code = %q err=%v, want corrupt", WordErrorCode(err), err)
	}

	// OLE compound signature (encrypted OOXML or legacy .doc renamed).
	ole := filepath.Join(tmp, "encrypted.docx")
	_ = os.WriteFile(ole, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1, 0, 0, 0, 0}, 0o644)
	plan = wordTestResolve(t, mgr, reg, ole)
	_, err = mgr.OpenWord(plan.Token, false)
	if WordErrorCode(err) != "encrypted" || !errors.Is(err, ErrWordEncrypted) {
		t.Fatalf("encrypted docx code = %q err=%v, want encrypted", WordErrorCode(err), err)
	}

	// Zip without word/document.xml.
	missing := writeTestDocx(t, tmp, "empty.docx", map[string][]byte{"word/styles.xml": []byte("<w:styles/>")})
	plan = wordTestResolve(t, mgr, reg, missing)
	_, err = mgr.OpenWord(plan.Token, false)
	if WordErrorCode(err) != "corrupt" {
		t.Fatalf("missing document.xml code = %q err=%v, want corrupt", WordErrorCode(err), err)
	}

	// Invalid XML.
	badXML := writeTestDocx(t, tmp, "badxml.docx", map[string][]byte{"word/document.xml": []byte("<w:document><w:body><w:p></w:body></w:document>")})
	plan = wordTestResolve(t, mgr, reg, badXML)
	_, err = mgr.OpenWord(plan.Token, false)
	if WordErrorCode(err) != "corrupt" {
		t.Fatalf("bad XML code = %q err=%v, want corrupt", WordErrorCode(err), err)
	}

	// Oversized document file is rejected before parsing.
	huge := filepath.Join(tmp, "huge.docx")
	f, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxWordFileBytes + 1); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	plan = wordTestResolve(t, mgr, reg, huge)
	_, err = mgr.OpenWord(plan.Token, false)
	if WordErrorCode(err) != "too_large" || !errors.Is(err, ErrWordTooLarge) {
		t.Fatalf("oversized docx code = %q err=%v, want too_large", WordErrorCode(err), err)
	}

	// Truncation cap for very long documents.
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for i := 0; i < maxWordBlocks+50; i++ {
		sb.WriteString(`<w:p><w:r><w:t>x</w:t></w:r></w:p>`)
	}
	sb.WriteString(`</w:body></w:document>`)
	longDoc := writeTestDocx(t, tmp, "long.docx", map[string][]byte{"word/document.xml": []byte(sb.String())})
	plan = wordTestResolve(t, mgr, reg, longDoc)
	res, err := mgr.OpenWord(plan.Token, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Meta.Truncated || res.Meta.BlockCount != maxWordBlocks || len(res.Blocks) != maxWordBlocks {
		t.Fatalf("expected truncated document at %d blocks, got count=%d len=%d truncated=%v", maxWordBlocks, res.Meta.BlockCount, len(res.Blocks), res.Meta.Truncated)
	}
}

func TestWordRemoteConfirmGate(t *testing.T) {
	tmp := t.TempDir()
	docx := writeTestDocx(t, tmp, "remote.docx", wordTestFixtureFiles())
	data, err := os.ReadFile(docx)
	if err != nil {
		t.Fatal(err)
	}
	rem := &mockRemoteProvider{
		hostID: "ssh-word",
		files:  map[string][]byte{"/docs/report.docx": data},
		sizes:  map[string]int64{"/docs/report.docx": RemoteAutoCacheLimit + 1024},
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	reg.Register(rem)
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	ent, err := rem.Stat(context.Background(), "/docs/report.docx")
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Kind != KindWebView || plan.PluginID != "sonar.word" {
		t.Fatalf("unexpected remote word plan: %+v", plan)
	}
	if _, err := mgr.OpenWord(plan.Token, false); !errors.Is(err, ErrRemoteConfirmRequired) {
		t.Fatalf("unconfirmed remote word err = %v, want ErrRemoteConfirmRequired", err)
	}
	if _, err := mgr.ReadWordImage(plan.Token, "rIdImg"); !errors.Is(err, ErrRemoteConfirmRequired) {
		t.Fatalf("unconfirmed remote word image err = %v, want ErrRemoteConfirmRequired", err)
	}
	res, err := mgr.OpenWord(plan.Token, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Meta.Title != "Test Doc" || len(res.Blocks) != 10 {
		t.Fatalf("confirmed remote word result: meta=%+v blocks=%d", res.Meta, len(res.Blocks))
	}
	// Once confirmed, a 2-argument image read reuses the confirmation.
	img, err := mgr.ReadWordImage(plan.Token, "rIdImg")
	if err != nil || string(img.Data) != "PNGDATA" || img.Mime != "image/png" {
		t.Fatalf("confirmed remote image read: data=%q mime=%q err=%v", img.Data, img.Mime, err)
	}
}

func TestWordLegacyDocAndTemplateRouting(t *testing.T) {
	tmp := t.TempDir()
	mgr, reg := newWordTestManager(t)
	cases := []struct {
		name   string
		data   []byte
		kind   Kind
		plugin string
	}{
		{"modern.docx", []byte("PK\x03\x04dummy"), KindWebView, "sonar.word"},
		{"macro.docm", []byte("PK\x03\x04dummy"), KindWebView, "sonar.word"},
		{"template.dotx", []byte("PK\x03\x04dummy"), KindWebView, "sonar.word"},
		{"legacy.doc", []byte{0xD0, 0xCF, 0x11, 0xE0}, KindNative, ""},
	}
	for _, tc := range cases {
		p := filepath.Join(tmp, tc.name)
		if err := os.WriteFile(p, tc.data, 0o644); err != nil {
			t.Fatal(err)
		}
		plan := wordTestResolve(t, mgr, reg, p)
		if plan.Kind != tc.kind || plan.PluginID != tc.plugin {
			t.Fatalf("%s: got kind=%v plugin=%q, want kind=%v plugin=%q", tc.name, plan.Kind, plan.PluginID, tc.kind, tc.plugin)
		}
	}
}

func TestWordBlockTextSanitization(t *testing.T) {
	// Ensure hostile markup inside text is carried as plain data, never as HTML.
	tmp := t.TempDir()
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
  <w:p><w:r><w:t>&lt;img src=x onerror=alert(1)&gt;&lt;script&gt;alert(1)&lt;/script&gt;</w:t></w:r></w:p>
</w:body></w:document>`
	p := writeTestDocx(t, tmp, "xss.docx", map[string][]byte{"word/document.xml": []byte(doc)})
	parsed, err := parseWordFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.blocks) != 1 || parsed.blocks[0].Paragraph == nil || len(parsed.blocks[0].Paragraph.Runs) != 1 {
		t.Fatalf("unexpected parsed blocks: %+v", parsed.blocks)
	}
	text := parsed.blocks[0].Paragraph.Runs[0].Text
	if !strings.Contains(text, "<script>") {
		t.Fatalf("expected literal markup text, got %q", text)
	}
	raw, _ := json.Marshal(parsed.metaResponse())
	if bytes.Contains(raw, []byte("<script>")) {
		t.Fatalf("meta unexpectedly contains raw script tag")
	}
}

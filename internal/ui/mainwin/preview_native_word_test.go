package mainwin

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func nativeWordImageHasColor(img *image.RGBA, r, g, b uint8) bool {
	if img == nil {
		return false
	}
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if absDiffU8(c.R, r) <= 6 && absDiffU8(c.G, g) <= 6 && absDiffU8(c.B, b) <= 6 {
				return true
			}
		}
	}
	return false
}

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func nativeWordTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 220, G: 40, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeNativeWordTestDocx(t *testing.T, dir, name string, files map[string][]byte) string {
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

func nativeWordTestFixtureFiles(t *testing.T) map[string][]byte {
	t.Helper()
	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
<w:body>
  <w:p>
    <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
    <w:bookmarkStart w:id="0" w:name="intro"/>
    <w:r><w:t>Native Word Title</w:t></w:r>
  </w:p>
  <w:p>
    <w:pPr><w:spacing w:after="120" w:line="360" w:lineRule="auto"/><w:ind w:left="240" w:firstLine="180"/></w:pPr>
    <w:r><w:rPr><w:b/><w:color w:val="FF0000"/><w:sz w:val="28"/><w:rFonts w:ascii="Calibri" w:eastAsia="Microsoft YaHei"/></w:rPr><w:t>Hello </w:t></w:r>
    <w:r><w:rPr><w:i/><w:u w:val="single"/><w:strike/><w:highlight w:val="yellow"/></w:rPr><w:t>World</w:t></w:r>
    <w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:t>Sup</w:t></w:r>
    <w:hyperlink r:id="rIdLink"><w:r><w:t>Example</w:t></w:r></w:hyperlink>
    <w:hyperlink w:anchor="intro"><w:r><w:t>Back</w:t></w:r></w:hyperlink>
    <w:r><w:br/><w:t>Next line</w:t></w:r>
  </w:p>
  <w:p><w:r><w:t>Searchable text alpha beta.</w:t></w:r></w:p>
  <w:p><w:r><w:t>Second paragraph beta.</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>First item</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>Second item</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>Bullet item</w:t></w:r></w:p>
  <w:tbl>
    <w:tblPr/>
    <w:tblGrid><w:gridCol w:w="2400"/><w:gridCol w:w="2400"/><w:gridCol w:w="2400"/></w:tblGrid>
    <w:tr><w:trPr><w:tblHeader/></w:trPr>
      <w:tc><w:tcPr><w:gridSpan w:val="2"/><w:shd w:fill="D9EAF7"/></w:tcPr><w:p><w:r><w:t>Merged Header</w:t></w:r></w:p></w:tc>
      <w:tc><w:tcPr><w:vMerge w:val="restart"/><w:vAlign w:val="center"/></w:tcPr><w:p><w:r><w:t>Tall</w:t></w:r></w:p></w:tc>
    </w:tr>
    <w:tr>
      <w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc>
      <w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc>
      <w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p/></w:tc>
    </w:tr>
    <w:tr>
      <w:tc><w:p><w:r><w:t>Nested cell</w:t></w:r></w:p>
        <w:tbl><w:tblPr/><w:tblGrid><w:gridCol w:w="2000"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>Nested table</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
      </w:tc>
      <w:tc><w:p><w:r><w:t>Second col</w:t></w:r></w:p></w:tc>
      <w:tc><w:p><w:r><w:t>Third col</w:t></w:r></w:p></w:tc>
    </w:tr>
  </w:tbl>
  <w:p><w:r><w:br w:type="page"/></w:r></w:p>
  <w:p><w:r><w:t>After page break</w:t></w:r></w:p>
  <w:p><w:r><w:drawing><wp:inline><wp:extent cx="1905000" cy="952500"/><wp:docPr id="1" name="Picture 1" descr="Logo"/><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rIdImg"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>
  <w:p><w:r><w:drawing><wp:inline><wp:extent cx="952500" cy="476250"/><wp:docPr id="2" name="Picture 2" descr="Broken"/><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rIdBadImg"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>
  <w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>
</w:body>
</w:document>`
	styles := `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Microsoft YaHei"/><w:sz w:val="22"/></w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/><w:color w:val="1F4E79"/></w:rPr></w:style>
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
  <Relationship Id="rIdImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
  <Relationship Id="rIdBadImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image2.png"/>
</Relationships>`
	core := `<?xml version="1.0" encoding="UTF-8"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Native Test Doc</dc:title><dc:creator>Tester</dc:creator></cp:coreProperties>`
	return map[string][]byte{
		"word/document.xml":            []byte(document),
		"word/styles.xml":              []byte(styles),
		"word/numbering.xml":           []byte(numbering),
		"word/_rels/document.xml.rels": []byte(rels),
		"docProps/core.xml":            []byte(core),
		"word/media/image1.png":        nativeWordTestPNG(t),
		"word/media/image2.png":        []byte("not-a-valid-png"),
	}
}

func openNativeWordFixture(t *testing.T, app *App, tmp, name string) *PreviewTab {
	t.Helper()
	path := writeNativeWordTestDocx(t, tmp, name, nativeWordTestFixtureFiles(t))
	return openPreviewForTestFile(t, app, path)
}

func TestNativeWordPreviewRendersNativelyWithoutWebView(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	pt := openNativeWordFixture(t, app, tmp, "report.docx")
	if pt.Plan.Kind != preview.KindNativeWord || pt.Plan.PluginID != "sonar.word" || pt.Plan.Editable || pt.Plan.URL != "" || pt.Plan.Token == "" {
		t.Fatalf("unexpected native word plan: %+v", pt.Plan)
	}
	if !preview.IsReadonlyDataPlugin("sonar.word") {
		t.Fatal("sonar.word should stay a readonly data plugin")
	}
	if pt.needsWebView() || pt.WV != nil {
		t.Fatal("native Word preview must not require or mount a WebView")
	}
	doc := pt.nativeWord
	if doc == nil || !doc.loaded || doc.loading || doc.errCode != "" || len(doc.blocks) == 0 {
		t.Fatalf("native word doc not loaded: %+v", doc)
	}
	if doc.meta.Title != "Native Test Doc" || doc.meta.Format != "DOCX" || len(doc.meta.Outline) != 1 || doc.meta.Outline[0].Text != "Native Word Title" {
		t.Fatalf("unexpected word meta: %+v", doc.meta)
	}
	if !app.previewUsesFloatingActions(pt) {
		t.Fatal("native Word should keep the readonly floating action group")
	}

	tt := ui.NewTester(app.View, 1320, 900)
	tt.Frame()
	tt.Frame()
	for _, want := range []string{
		"Native Word Title", "Hello", "World", "Sup", "Example", "Back", "Next line",
		"Searchable text alpha beta.", "Second paragraph beta.",
		"First item", "Second item", "Bullet item", "•", "1.", "2.",
		"Merged Header", "Tall", "A1", "B1", "Nested cell", "Nested table",
		"After page break", "Image unavailable",
	} {
		if !tt.HasText(want) {
			t.Fatalf("native Word preview missing text %q; texts=%v", want, tt.Texts())
		}
	}
	if doc.images["rIdImg"] == nil || doc.images["rIdImg"].bmp == nil {
		t.Fatalf("valid embedded image was not decoded: %+v", doc.images["rIdImg"])
	}
	if doc.images["rIdBadImg"] == nil || !doc.images["rIdBadImg"].missing {
		t.Fatalf("broken embedded image should be marked missing: %+v", doc.images["rIdBadImg"])
	}
	// The decoded bitmap is actually painted by DrawObjects using the inline
	// object box (the fixture PNG is solid #DC283C).
	if !nativeWordImageHasColor(tt.Image(), 220, 40, 60) {
		t.Fatal("embedded Word image bitmap was not painted into its inline object box")
	}
	// Table columns are laid out left to right (merged header spans the first two).
	rA1, okA := tt.Find("A1")
	rB1, okB := tt.Find("B1")
	if !okA || !okB || rA1.X >= rB1.X {
		t.Fatalf("table cells not laid out in columns: A1=%+v (%v) B1=%+v (%v)", rA1, okA, rB1, okB)
	}
	if rNested, ok := tt.Find("Nested table"); !ok || rNested.X <= rA1.X {
		t.Fatalf("nested table not rendered inside cell: nested=%+v ok=%v A1=%+v", rNested, ok, rA1)
	}
	// The top native toolbar plus the readonly floating group are both reachable.
	if _, ok := tt.Find(app.t("preview.tab_preview")); !ok {
		t.Fatal("floating Preview button missing for native Word")
	}
	if _, ok := tt.Find(app.t("preview.fab_metadata")); !ok {
		t.Fatal("floating Metadata button missing for native Word")
	}
	if _, ok := tt.Find(app.t("preview.word_find")); !ok {
		// The search toolbar item renders as an icon button with tooltip as label.
		t.Fatalf("native Word search toolbar item missing: %v", tt.Texts())
	}
	// Metadata switches to the native inspector via the existing FAB.
	if err := tt.Click(app.t("preview.fab_metadata")); err != nil {
		t.Fatalf("click metadata: %v", err)
	}
	tt.Frame()
	if !pt.ShowInspector {
		t.Fatal("Metadata should switch to the inspector")
	}
	if _, ok := tt.Find(app.t("inspector.general")); !ok {
		t.Fatal("inspector content missing")
	}
	if err := tt.Click(app.t("preview.tab_preview")); err != nil {
		t.Fatalf("click preview back: %v", err)
	}
	tt.Frame()
	if pt.ShowInspector {
		t.Fatal("Preview should return from the inspector")
	}
}

func TestNativeWordToolbarSearchZoomOutlineLinksAndSelection(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	pt := openNativeWordFixture(t, app, tmp, "report.docx")
	doc := pt.nativeWord
	tt := ui.NewTester(app.View, 1320, 900)
	tt.Frame()
	tt.Frame()

	spec := app.nativeWordToolbarSpec(pt)
	ids := map[string]preview.ToolbarItem{}
	for _, it := range spec.Primary {
		ids[it.ID] = it
	}
	for _, id := range []string{"find", "outline", "zoomOut", "zoomIn", "fit"} {
		if _, ok := ids[id]; !ok {
			t.Fatalf("toolbar missing %q: %+v", id, spec.Primary)
		}
	}
	if ids["find"].Kind != "search" || ids["outline"].Kind != "toggle" || ids["fit"].Active != true {
		t.Fatalf("unexpected toolbar items: %+v", spec.Primary)
	}
	metaJoined := strings.Join(spec.Meta, "|")
	for _, want := range []string{"DOCX", app.tf("preview.word_para_count", doc.meta.ParagraphCount), app.tf("preview.word_char_count", doc.meta.CharCount), "%"} {
		if !strings.Contains(metaJoined, want) {
			t.Fatalf("toolbar meta missing %q: %q", want, metaJoined)
		}
	}

	// Fit-width zoom is applied from the measured viewport, zoom buttons leave fit mode.
	fitZoom := doc.zoom
	if fitZoom < 0.35 || fitZoom > 3 || !doc.fitMode {
		t.Fatalf("fit zoom = %v fit=%v viewportW=%v outline=%v", fitZoom, doc.fitMode, doc.viewportW, doc.outlineOpen)
	}
	app.dispatchNativeWordToolbarAction(pt, "zoomIn", map[string]any{"type": "click"})
	if doc.fitMode || doc.zoom <= fitZoom {
		t.Fatalf("zoomIn did not leave fit mode/increase zoom: zoom=%v fit=%v (fit %v)", doc.zoom, doc.fitMode, fitZoom)
	}
	app.dispatchNativeWordToolbarAction(pt, "zoomOut", map[string]any{"type": "click"})
	if doc.zoom != fitZoom {
		t.Fatalf("zoomOut = %v, want %v", doc.zoom, fitZoom)
	}
	app.dispatchNativeWordToolbarAction(pt, "zoomIn", map[string]any{"type": "click"})
	app.dispatchNativeWordToolbarAction(pt, "fit", map[string]any{"type": "click"})
	if !doc.fitMode || doc.zoom != fitZoom {
		t.Fatalf("fit did not restore fit mode: zoom=%v fit=%v want=%v", doc.zoom, doc.fitMode, fitZoom)
	}

	// Outline starts collapsed so the document uses the full preview width.
	if doc.outlineOpen {
		t.Fatal("outline should default collapsed")
	}
	if spec := app.nativeWordToolbarSpec(pt); spec.Primary[1].Active {
		t.Fatal("outline toolbar item active while collapsed")
	}
	tt.Frame()

	// The toolbar toggle expands the outline and keeps jump-to-block working.
	app.dispatchNativeWordToolbarAction(pt, "outline", map[string]any{"type": "click"})
	if !doc.outlineOpen {
		t.Fatal("outline did not open")
	}
	if spec := app.nativeWordToolbarSpec(pt); !spec.Primary[1].Active {
		t.Fatal("outline toolbar item not active after open")
	}
	tt.Frame()
	app.jumpNativeWordToBlock(pt, doc, len(doc.blocks)-1)
	tt.Frame()
	if doc.pendingScrollBlock != -1 {
		t.Fatalf("scroll request not consumed: %d", doc.pendingScrollBlock)
	}
	app.dispatchNativeWordToolbarAction(pt, "outline", map[string]any{"type": "click"})
	if doc.outlineOpen {
		t.Fatal("outline did not close")
	}
	if spec := app.nativeWordToolbarSpec(pt); spec.Primary[1].Active {
		t.Fatal("outline toolbar item still active")
	}
	tt.Frame()
	app.dispatchNativeWordToolbarAction(pt, "outline", map[string]any{"type": "click"})
	if !doc.outlineOpen {
		t.Fatal("outline did not reopen")
	}
	app.dispatchNativeWordToolbarAction(pt, "outline", map[string]any{"type": "click"})
	if doc.outlineOpen {
		t.Fatal("outline did not close again")
	}
	tt.Frame()

	// Search: query, highlight state, next/prev, no-match, close.
	app.dispatchNativeWordToolbarAction(pt, "find", map[string]any{"type": "query", "query": "beta"})
	if doc.searchQuery != "beta" || len(doc.searchMatches) != 2 || doc.searchIndex != 0 {
		t.Fatalf("search beta state: query=%q matches=%d index=%d", doc.searchQuery, len(doc.searchMatches), doc.searchIndex)
	}
	if len(doc.searchByPara) != 2 {
		t.Fatalf("search paragraph highlights = %d, want 2", len(doc.searchByPara))
	}
	tt.Frame()
	if !nativeWordImageHasColor(tt.Image(), 255, 229, 143) {
		t.Fatal("search match background highlight was not painted")
	}
	find := app.nativeWordToolbarSpec(pt).Primary[0]
	if find.Total != 2 || find.Value != 1 {
		t.Fatalf("find toolbar state = %+v", find)
	}
	if !strings.Contains(strings.Join(app.nativeWordToolbarSpec(pt).Meta, "|"), "1/2") {
		t.Fatalf("search meta missing 1/2: %v", app.nativeWordToolbarSpec(pt).Meta)
	}
	firstBlock := doc.searchMatches[0].block
	app.dispatchNativeWordToolbarAction(pt, "find", map[string]any{"type": "next"})
	if doc.searchIndex != 1 || doc.pendingScrollBlock != doc.searchMatches[1].block {
		t.Fatalf("search next: index=%d pending=%d", doc.searchIndex, doc.pendingScrollBlock)
	}
	app.dispatchNativeWordToolbarAction(pt, "find", map[string]any{"type": "prev"})
	if doc.searchIndex != 0 || doc.pendingScrollBlock != firstBlock {
		t.Fatalf("search prev: index=%d pending=%d", doc.searchIndex, doc.pendingScrollBlock)
	}
	tt.Frame()
	app.dispatchNativeWordToolbarAction(pt, "find", map[string]any{"type": "query", "query": "does-not-exist"})
	if len(doc.searchMatches) != 0 || doc.searchIndex != -1 || doc.searchQuery != "does-not-exist" {
		t.Fatalf("no-match search state: %+v", doc.searchQuery)
	}
	if find := app.nativeWordToolbarSpec(pt).Primary[0]; find.Total != 0 || find.Value != 0 {
		t.Fatalf("no-match find toolbar = %+v", find)
	}
	if !strings.Contains(strings.Join(app.nativeWordToolbarSpec(pt).Meta, "|"), "0/0") {
		t.Fatalf("no-match search meta: %v", app.nativeWordToolbarSpec(pt).Meta)
	}
	app.dispatchNativeWordToolbarAction(pt, "find", map[string]any{"type": "close"})
	if doc.searchQuery != "" || len(doc.searchMatches) != 0 || doc.searchByPara != nil || doc.searchIndex != -1 {
		t.Fatalf("close search did not clear: %+v", doc)
	}

	// External link click invokes the app's external URL handler; anchors scroll inside.
	var opened []string
	app.openExternalURLFn = func(rawURL string) error {
		opened = append(opened, rawURL)
		return nil
	}
	if err := tt.Click("Example"); err != nil {
		t.Fatalf("click external link: %v", err)
	}
	if len(opened) != 1 || opened[0] != "https://example.com/docs" {
		t.Fatalf("external link opened %v", opened)
	}
	app.handleNativeWordLink(pt, doc, "#intro", "anchor")
	if doc.pendingScrollBlock != 0 {
		t.Fatalf("anchor jump pending = %d, want 0", doc.pendingScrollBlock)
	}
	app.handleNativeWordLink(pt, doc, "javascript:alert(1)", "external")
	if len(opened) != 1 {
		t.Fatalf("unsafe link was opened: %v", opened)
	}

	// Text selection/copy works across paragraphs in the full native render.
	tt.Frame()
	titleRect, ok1 := tt.Find("Native Word Title")
	secondRect, ok2 := tt.Find("Searchable text alpha beta.")
	if !ok1 || !ok2 {
		t.Fatalf("missing selectable text rects: title=%v second=%v texts=%v", ok1, ok2, tt.Texts())
	}
	tt.Press(titleRect.X+1, titleRect.Y+titleRect.H/2)
	tt.Move(secondRect.X+secondRect.W-1, secondRect.Y+secondRect.H/2)
	tt.Release(secondRect.X+secondRect.W-1, secondRect.Y+secondRect.H/2)
	tt.Key(ui.Cmd, ui.KeyC)
	clip := tt.Clipboard()
	if !strings.Contains(clip, "Native Word Title") || !strings.Contains(clip, "Searchable text alpha beta.") {
		t.Fatalf("drag selection did not copy cross-paragraph text: %q", clip)
	}
}

func TestNativeWordErrorConfirmEmptyAndTruncatedStates(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Corrupt file.
	corrupt := filepath.Join(tmp, "broken.docx")
	if err := os.WriteFile(corrupt, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, corrupt)
	if pt.Plan.Kind != preview.KindNativeWord || pt.nativeWord == nil || pt.nativeWord.loaded || pt.nativeWord.errCode != "corrupt" {
		t.Fatalf("corrupt doc state: plan=%+v doc=%+v", pt.Plan, pt.nativeWord)
	}
	if pt.needsWebView() {
		t.Fatal("corrupt Word preview must not create a WebView")
	}
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()
	if !tt.HasText(app.t("preview.word_preview_error")) || !tt.HasText(app.t("preview.word_corrupt")) || !tt.HasText(app.t("preview.word_open_hint")) {
		t.Fatalf("corrupt error card missing: %v", tt.Texts())
	}

	// Encrypted / legacy OLE file.
	enc := filepath.Join(tmp, "encrypted.docx")
	if err := os.WriteFile(enc, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1, 0, 0, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	app.openFileInNewPreviewTab(mustStatEntry(t, app, enc))
	pt = app.activePreviewTab()
	if pt.nativeWord == nil || pt.nativeWord.errCode != "encrypted" {
		t.Fatalf("encrypted doc state: %+v", pt.nativeWord)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.word_encrypted")) {
		t.Fatalf("encrypted error card missing: %v", tt.Texts())
	}

	// Too large sparse file.
	huge := filepath.Join(tmp, "huge.docx")
	f, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(129 << 20); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	app.openFileInNewPreviewTab(mustStatEntry(t, app, huge))
	pt = app.activePreviewTab()
	if pt.nativeWord == nil || pt.nativeWord.errCode != "too_large" {
		t.Fatalf("too large doc state: %+v", pt.nativeWord)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.word_too_large")) {
		t.Fatalf("too large error card missing: %v", tt.Texts())
	}

	// Empty document.
	emptyPath := writeNativeWordTestDocx(t, tmp, "empty.docx", map[string][]byte{
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:sectPr/></w:body></w:document>`),
	})
	app.openFileInNewPreviewTab(mustStatEntry(t, app, emptyPath))
	pt = app.activePreviewTab()
	if pt.nativeWord == nil || !pt.nativeWord.loaded || pt.nativeWord.meta.BlockCount != 0 {
		t.Fatalf("empty doc state: %+v", pt.nativeWord)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.word_empty")) {
		t.Fatalf("empty state missing: %v", tt.Texts())
	}

	// Truncated notice + meta (parser-level truncation is covered in preview tests).
	pt = openNativeWordFixture(t, app, tmp, "long.docx")
	pt.nativeWord.meta.Truncated = true
	tt.Frame()
	if !tt.HasText(app.t("preview.word_truncated")) {
		t.Fatalf("truncated notice missing: %v", tt.Texts())
	}
	if spec := app.nativeWordToolbarSpec(pt); !strings.Contains(strings.Join(spec.Meta, "|"), app.t("preview.word_truncated_meta")) {
		t.Fatalf("truncated toolbar meta missing: %v", spec.Meta)
	}

	// Remote large document confirmation: card shows, download loads natively.
	docxBytes, err := os.ReadFile(writeNativeWordTestDocx(t, tmp, "remote-source.docx", nativeWordTestFixtureFiles(t)))
	if err != nil {
		t.Fatal(err)
	}
	rem := &nativeWordMockRemoteProvider{
		hostID: "ssh-word-test",
		files:  map[string][]byte{"/docs/report.docx": docxBytes},
		sizes:  map[string]int64{"/docs/report.docx": preview.RemoteAutoCacheLimit + 1024},
	}
	app.eng.Registry.Register(rem)
	ent, err := rem.Stat(context.Background(), "/docs/report.docx")
	if err != nil {
		t.Fatal(err)
	}
	app.openFileInNewPreviewTab(ent)
	pt = app.activePreviewTab()
	if pt.Plan.Kind != preview.KindNativeWord || pt.nativeWord == nil || !pt.nativeWord.confirmPending {
		t.Fatalf("remote large doc should await confirmation: plan=%+v doc=%+v", pt.Plan, pt.nativeWord)
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.word_remote_title")) || !tt.HasText(app.tf("preview.word_remote_desc", formatSize(preview.RemoteAutoCacheLimit+1024))) {
		t.Fatalf("remote confirm card missing: %v", tt.Texts())
	}
	if err := tt.Click(app.t("preview.word_remote_download")); err != nil {
		t.Fatalf("click remote download: %v", err)
	}
	tt.Frame()
	if pt.nativeWord == nil || !pt.nativeWord.loaded || pt.nativeWord.errCode != "" {
		t.Fatalf("confirmed remote document did not load: %+v", pt.nativeWord)
	}
	if !tt.HasText("Native Word Title") {
		t.Fatalf("confirmed remote document content missing: %v", tt.Texts())
	}
}

func TestNativeWordGalleryPreviewUsesNativeRender(t *testing.T) {
	root := t.TempDir()
	writeNativeWordTestDocx(t, root, "report.docx", nativeWordTestFixtureFiles(t))
	app, _ := newGalleryTestApp(t, root, nil)
	app.SetViewMode(ViewGallery)
	tab := app.curTab()
	pt := tab.GalleryPreview
	if pt == nil || pt.Plan.Kind != preview.KindNativeWord || pt.needsWebView() || pt.WV != nil {
		t.Fatalf("gallery Word preview should be native without WebView: %+v", pt)
	}
	if pt.nativeWord == nil || !pt.nativeWord.loaded {
		t.Fatalf("gallery Word preview not loaded: %+v", pt.nativeWord)
	}
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Native Word Title") {
		t.Fatalf("gallery native Word content missing: %v", tt.Texts())
	}
}

func TestNativeWordLargeDocumentUsesVirtualListAndScrolls(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for i := 0; i < 320; i++ {
		sb.WriteString("<w:p><w:r><w:t>Paragraph ")
		sb.WriteString(strconv.Itoa(i))
		sb.WriteString("</w:t></w:r></w:p>")
	}
	sb.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr></w:body></w:document>`)
	path := writeNativeWordTestDocx(t, tmp, "large.docx", map[string][]byte{"word/document.xml": []byte(sb.String())})
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeWord
	if doc == nil || !doc.loaded || !doc.useList || len(doc.blocks) != 320 {
		t.Fatalf("large doc state: %+v", doc)
	}
	tt := ui.NewTester(app.View, 1320, 900)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Paragraph 0") {
		t.Fatalf("large doc did not render first block: %v", tt.Texts())
	}
	if tt.HasText("Paragraph 319") {
		t.Fatalf("virtual list built offscreen rows: %v", tt.Texts())
	}
	// Jump through the outline/search path to the last block.
	app.jumpNativeWordToBlock(pt, doc, 319)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Paragraph 319") {
		t.Fatalf("virtual list did not scroll to last block: %v", tt.Texts())
	}
	// Selection in the virtualized list works across built (visible) rows; rows
	// scrolled away are not built, so Select All is limited to the built window.
	app.jumpNativeWordToBlock(pt, doc, 0)
	tt.Frame()
	tt.Frame()
	r0, ok0 := tt.Find("Paragraph 0")
	r1, ok1 := tt.Find("Paragraph 1")
	if !ok0 || !ok1 {
		t.Fatalf("missing virtual list rows: p0=%v p1=%v texts=%v", ok0, ok1, tt.Texts())
	}
	tt.Press(r0.X+1, r0.Y+r0.H/2)
	tt.Move(r1.X+r1.W-1, r1.Y+r1.H/2)
	tt.Release(r1.X+r1.W-1, r1.Y+r1.H/2)
	tt.Key(ui.Cmd, ui.KeyC)
	clip := tt.Clipboard()
	if !strings.Contains(clip, "Paragraph 0") || !strings.Contains(clip, "Paragraph 1") {
		t.Fatalf("virtual list drag selection copied %q", clip)
	}
	// Search inside the virtualized document also jumps to its block.
	app.dispatchNativeWordToolbarAction(pt, "find", map[string]any{"type": "query", "query": "Paragraph 10"})
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Paragraph 10") {
		t.Fatalf("search did not reveal matching block in list mode: %v", tt.Texts())
	}
}

func mustStatEntry(t *testing.T, app *App, path string) provider.Entry {
	t.Helper()
	ent, ok := app.statEntryForPreview(provider.LocalHostID, path)
	if !ok {
		t.Fatalf("failed to stat %s", path)
	}
	return ent
}

type nativeWordMockRemoteProvider struct {
	hostID provider.HostID
	files  map[string][]byte
	sizes  map[string]int64
}

func (m *nativeWordMockRemoteProvider) HostID() provider.HostID { return m.hostID }
func (m *nativeWordMockRemoteProvider) DisplayName() string     { return "WordMockRemote" }
func (m *nativeWordMockRemoteProvider) Kind() string            { return "ssh" }
func (m *nativeWordMockRemoteProvider) HomeDir() string         { return "/docs" }
func (m *nativeWordMockRemoteProvider) Online() bool            { return true }
func (m *nativeWordMockRemoteProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (m *nativeWordMockRemoteProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return nil, nil
}
func (m *nativeWordMockRemoteProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	sz := m.sizes[p]
	if sz == 0 {
		sz = int64(len(m.files[p]))
	}
	return provider.Entry{HostID: m.hostID, Path: p, Name: filepath.Base(p), Ext: filepath.Ext(p), Size: sz, ModTime: time.Unix(1700000000, 0)}, nil
}
func (m *nativeWordMockRemoteProvider) OpenRead(_ context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	data, ok := m.files[p]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	sz := int64(len(data))
	start := r.Offset
	if start > sz {
		start = sz
	}
	end := sz
	if r.Length > 0 && start+r.Length < end {
		end = start + r.Length
	}
	return io.NopCloser(bytes.NewReader(data[start:end])), sz, nil
}
func (m *nativeWordMockRemoteProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return nil
}
func (m *nativeWordMockRemoteProvider) Mkdir(context.Context, string) error          { return nil }
func (m *nativeWordMockRemoteProvider) Rename(context.Context, string, string) error { return nil }
func (m *nativeWordMockRemoteProvider) Copy(context.Context, string, string) error   { return nil }
func (m *nativeWordMockRemoteProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", nil
}
func (m *nativeWordMockRemoteProvider) DeletePermanent(context.Context, string) error { return nil }

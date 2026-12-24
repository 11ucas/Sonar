package preview

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func writeExportDocx(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "export.docx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Alpha</w:t></w:r></w:p>
  <w:p><w:r><w:t>First paragraph.</w:t></w:r></w:p>
  <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>Bullet one</w:t></w:r></w:p>
  <w:tbl><w:tr><w:tc><w:p><w:r><w:t>H1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>H2</w:t></w:r></w:p></w:tc></w:tr>
  <w:tr><w:tc><w:p><w:r><w:t>a</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>b</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
  <w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Beta</w:t></w:r></w:p>
  <w:p><w:r><w:t>Closing paragraph.</w:t></w:r></w:p>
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
	return p
}

func TestExtractWordOutlineAndMarkdown(t *testing.T) {
	dir := t.TempDir()
	docx := writeExportDocx(t, dir)

	meta, err := ExtractWordOutline(docx)
	if err != nil {
		t.Fatalf("ExtractWordOutline: %v", err)
	}
	if len(meta.Outline) != 2 {
		t.Fatalf("outline length = %d, want 2 (%+v)", len(meta.Outline), meta.Outline)
	}
	if meta.Outline[0].Text != "Alpha" || meta.Outline[0].Level != 1 {
		t.Fatalf("first outline = %+v", meta.Outline[0])
	}
	if meta.Outline[1].Text != "Beta" || meta.Outline[1].Level != 2 {
		t.Fatalf("second outline = %+v", meta.Outline[1])
	}

	first, err := ExtractWordMarkdown(docx, 0, 2)
	if err != nil {
		t.Fatalf("ExtractWordMarkdown: %v", err)
	}
	if !strings.HasPrefix(first.Markdown, "# Alpha") {
		t.Fatalf("first page markdown = %q", first.Markdown)
	}
	if first.TotalBlocks != meta.BlockCount {
		t.Fatalf("totalBlocks = %d, meta.BlockCount = %d", first.TotalBlocks, meta.BlockCount)
	}
	if !first.HasMore {
		t.Fatal("expected HasMore for a partial first page")
	}
	if first.StartBlock != 0 || first.ReturnedBlocks != 2 {
		t.Fatalf("pagination = %+v", first)
	}

	all, err := ExtractWordMarkdown(docx, 0, 100)
	if err != nil {
		t.Fatalf("ExtractWordMarkdown(all): %v", err)
	}
	if all.HasMore {
		t.Fatal("expected HasMore=false for a full document")
	}
	for _, want := range []string{"# Alpha", "First paragraph.", "- Bullet one", "| H1 | H2 |", "## Beta", "Closing paragraph."} {
		if !strings.Contains(all.Markdown, want) {
			t.Errorf("markdown missing %q:\n%s", want, all.Markdown)
		}
	}
}

func writeExportXLSX(t *testing.T, path string) {
	t.Helper()
	f := excelize.NewFile()
	if err := f.SetSheetName("Sheet1", "Sheet1"); err != nil {
		t.Fatal(err)
	}
	for row, cells := range [][]any{
		{"Name", "Qty", "Price", "Extra"},
		{"Apple", 20, 3.5, "x"},
		{"Banana", 5, 1.2, "y"},
		{"Cherry", 8, 2.5, "z"},
	} {
		for col, v := range cells {
			addr, err := excelize.CoordinatesToCellName(col+1, row+1)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.SetCellValue("Sheet1", addr, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestExtractExcelSliceAndMeta(t *testing.T) {
	dir := t.TempDir()
	xlsx := filepath.Join(dir, "book.xlsx")
	writeExportXLSX(t, xlsx)

	meta, err := InspectExcelWorkbook(xlsx)
	if err != nil {
		t.Fatalf("InspectExcelWorkbook: %v", err)
	}
	if len(meta.Sheets) == 0 || meta.Sheets[0].Name != "Sheet1" {
		t.Fatalf("sheets = %+v", meta.Sheets)
	}

	page, err := ExtractExcelSlice(xlsx, "", 0, 2, 3)
	if err != nil {
		t.Fatalf("ExtractExcelSlice: %v", err)
	}
	if page.Sheet != "Sheet1" {
		t.Errorf("default sheet = %q", page.Sheet)
	}
	if len(page.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(page.Rows))
	}
	if len(page.Rows[0]) > 3 {
		t.Fatalf("maxCols not honored: %v", page.Rows[0])
	}
	if !page.HasMore {
		t.Error("expected HasMore with a 2-row page over a larger sheet")
	}
}

func TestListArchiveAndReadMember(t *testing.T) {
	dir := t.TempDir()
	zpath := filepath.Join(dir, "test.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("notes/hello.md")
	_, _ = w.Write([]byte("# Hello\n\nWorld\n"))
	w2, _ := zw.Create("data.bin")
	_, _ = w2.Write([]byte{0x00, 0x01, 0x02, 0x03})
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zpath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	listing, err := ListArchivePath(zpath)
	if err != nil {
		t.Fatalf("ListArchivePath: %v", err)
	}
	if listing.TotalFiles != 2 {
		t.Fatalf("totalFiles = %d, want 2", listing.TotalFiles)
	}

	inner, err := ReadArchiveMemberPath(zpath, "notes/hello.md")
	if err != nil {
		t.Fatalf("ReadArchiveMemberPath: %v", err)
	}
	if inner.Kind != "markdown" {
		t.Errorf("kind = %q, want markdown", inner.Kind)
	}
	if !strings.Contains(inner.Text, "World") {
		t.Errorf("text = %q", inner.Text)
	}
}

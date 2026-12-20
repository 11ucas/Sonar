//go:build e2e

package e2e_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func writeWordPreviewDocx(t *testing.T, p string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	files := map[string]string{
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
<w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Word Preview E2E</w:t></w:r></w:p>
  <w:p><w:r><w:rPr><w:b/></w:rPr><w:t>Hello cross-platform Word preview</w:t></w:r></w:p>
  <w:tbl><w:tr><w:tc><w:p><w:r><w:t>Cell A</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Cell B</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
  <w:p><w:r><w:drawing><wp:inline><wp:extent cx="952500" cy="476250"/><wp:docPr id="1" name="Logo" descr="Logo"/><a:graphic><a:blip r:embed="rIdImg"/></a:graphic></wp:inline></w:drawing></w:r></w:p>
  <w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440"/></w:sectPr>
</w:body></w:document>`,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/></w:rPr></w:style>
</w:styles>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdImg" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/>
</Relationships>`,
		"word/media/image1.png": "PNGDATA",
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
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestE2EWordPreviewBridge(t *testing.T) {
	tmp := t.TempDir()
	docPath := filepath.Join(tmp, "report.docx")
	writeWordPreviewDocx(t, docPath)

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := preview.NewManager(reg, "", nil, "light")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	ent, err := reg.Local().Stat(context.Background(), docPath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Kind != preview.KindWebView || plan.PluginID != "sonar.word" {
		t.Fatalf("unexpected preview plan: %+v", plan)
	}
	u, err := url.Parse(plan.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	base := "http://" + u.Host
	api := func(p string) string {
		return base + p + "?nonce=" + url.QueryEscape(q.Get("nonce")) + "&file=" + url.QueryEscape(q.Get("file"))
	}

	resp, err := http.Get(plan.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("plugin entry status = %d", resp.StatusCode)
	}

	resp, err = http.Get(api("/api/word/meta"))
	if err != nil {
		t.Fatal(err)
	}
	var meta preview.WordMetaResponse
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(meta.Outline) != 1 || meta.Outline[0].Text != "Word Preview E2E" || meta.BlockCount != 4 {
		t.Fatalf("unexpected word meta: %+v", meta)
	}

	resp, err = http.Get(base + "/api/word/blocks?nonce=" + url.QueryEscape(q.Get("nonce")) + "&file=" + url.QueryEscape(q.Get("file")) + "&offset=0&limit=50")
	if err != nil {
		t.Fatal(err)
	}
	var blocks preview.WordBlocksResponse
	if err := json.NewDecoder(resp.Body).Decode(&blocks); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(blocks.Blocks) != 4 || blocks.Blocks[1].Paragraph == nil {
		t.Fatalf("unexpected word blocks: %+v", blocks)
	}
	if !strings.Contains(blocks.Blocks[1].Paragraph.Runs[0].Text, "Hello cross-platform") {
		t.Fatalf("unexpected paragraph text: %+v", blocks.Blocks[1].Paragraph.Runs)
	}
	if blocks.Blocks[2].Table == nil || len(blocks.Blocks[2].Table.Rows) != 1 {
		t.Fatalf("unexpected table block: %+v", blocks.Blocks[2])
	}

	resp, err = http.Get(base + "/api/word/image?nonce=" + url.QueryEscape(q.Get("nonce")) + "&file=" + url.QueryEscape(q.Get("file")) + "&id=rIdImg")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("word image status=%d type=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

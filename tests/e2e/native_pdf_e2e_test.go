//go:build e2e

package e2e_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

// e2eMinimalPDF builds a small valid PDF with one text page per content stream.
func e2eMinimalPDF(contents ...string) []byte {
	objCount := 4 + len(contents)*2 // catalog, pages, font, then page+content pairs
	objs := make([][]byte, 0, objCount)
	objs = append(objs, []byte("<< /Type /Catalog /Pages 2 0 R >>"))
	kids := ""
	for i := range contents {
		if i > 0 {
			kids += " "
		}
		kids += fmt.Sprintf("%d 0 R", 4+i*2)
	}
	objs = append(objs, []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(contents))))
	objs = append(objs, []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"))
	for i, content := range contents {
		objs = append(objs, []byte(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+i*2)))
		stream := append([]byte(fmt.Sprintf("<< /Length %d >>\nstream\n", len(content))), content...)
		stream = append(stream, []byte("\nendstream")...)
		objs = append(objs, stream)
	}

	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objs)+1)
	for i, o := range objs {
		offsets[i+1] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(o)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(objs)+1)
	b.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// TestE2ENativePDFPreview exercises the native PDF preview path end to end:
// opening a local PDF without any WebView, toolbar controls, sidebar tabs,
// page navigation, search and zoom/fit actions.
func TestE2ENativePDFPreview(t *testing.T) {
	root := t.TempDir()
	pdfPath := filepath.Join(root, "sample.pdf")
	pdf := e2eMinimalPDF(
		"BT /F1 24 Tf 72 720 Td (Hello Sonar PDF) Tj ET",
		"BT /F1 24 Tf 72 720 Td (Second Page) Tj ET",
	)
	if err := os.WriteFile(pdfPath, pdf, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	app.OpenLocalPath(pdfPath)
	tt.Frame()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	for _, label := range []string{"Sidebar", "Page · Previous", "Page · Next", "Zoom out", "View mode", "Zoom in", "Find"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("native PDF toolbar missing %q: %v", label, tt.Texts())
		}
	}
	if !tt.HasText("/ 2") {
		t.Fatalf("page count missing: %v", tt.Texts())
	}

	// Sidebar: thumbnails and outline tabs.
	if err := tt.Click("Sidebar"); err != nil {
		t.Fatalf("open sidebar: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Pages"); !ok {
		t.Fatalf("sidebar missing Pages tab: %v", tt.Texts())
	}
	if _, ok := tt.Find("Outline"); !ok {
		t.Fatalf("sidebar missing Outline tab: %v", tt.Texts())
	}
	if err := tt.Click("Sidebar"); err != nil {
		t.Fatalf("close sidebar: %v", err)
	}
	tt.Frame()

	// Page navigation resolves page 2.
	if err := tt.Click("Page · Next"); err != nil {
		t.Fatalf("page next: %v", err)
	}
	tt.Frame()
	if !tt.HasText("/ 2") {
		t.Fatalf("page nav lost total: %v", tt.Texts())
	}

	// Search finds the text on page 1 and exposes a match count.
	if err := tt.Click("Find"); err != nil {
		t.Fatalf("open find: %v", err)
	}
	tt.Frame()
	tt.Type("Hello")
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("1/1") {
		t.Fatalf("search should report 1/1 match: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("1/1"); ok {
		t.Fatalf("Escape should close preview search: %v", tt.Texts())
	}

	// Zoom in switches to custom scale; fit menu returns to fit width.
	if err := tt.Click("Zoom in"); err != nil {
		t.Fatalf("zoom in: %v", err)
	}
	tt.Frame()
	if err := tt.Click("View mode"); err != nil {
		t.Fatalf("open view mode menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	foundFit := false
	for _, item := range menu {
		if item == "Fit Width" {
			foundFit = true
		}
	}
	if !foundFit {
		t.Fatalf("view mode menu missing Fit Width: %v", menu)
	}
}

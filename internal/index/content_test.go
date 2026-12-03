package index

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/store"
)

func TestExtractTextDocxHTMLAndIncrementalFTS(t *testing.T) {
	tmp := t.TempDir()

	// 1. Plain Markdown file
	mdPath := filepath.Join(tmp, "design.md")
	if err := os.WriteFile(mdPath, []byte("# Sonar Architecture\nPure Go SQLite FTS5 indexing.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. HTML file
	htmlPath := filepath.Join(tmp, "notes.html")
	if err := os.WriteFile(htmlPath, []byte("<html><body><h1>Quarterly Roadmap</h1><p>Milestone v0.2</p></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Minimal real .docx (ZIP with word/document.xml)
	docxPath := filepath.Join(tmp, "contract.docx")
	f, err := os.Create(docxPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Master Services Agreement</w:t></w:r></w:p><w:p><w:r><w:t>Confidential Clause 42</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()
	_ = f.Close()

	// Direct extraction assertions
	docxTxt, err := ExtractText(docxPath, 8192)
	if err != nil || !strings.Contains(docxTxt, "Master Services Agreement") || !strings.Contains(docxTxt, "Confidential Clause 42") {
		t.Fatalf("unexpected docx text: %q err=%v", docxTxt, err)
	}
	htmlTxt, err := ExtractText(htmlPath, 8192)
	if err != nil || !strings.Contains(htmlTxt, "Quarterly Roadmap") {
		t.Fatalf("unexpected html text: %q err=%v", htmlTxt, err)
	}

	// Incremental ScanContentRoots into SQLite FTS5
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	idx := New(st, []string{tmp}, nil, nil)
	idx.ScanAll(context.Background())

	stats1 := ScanContentRoots(context.Background(), st, []string{tmp}, 64*1024, true)
	if stats1.Extracted != 3 || stats1.Enqueued != 3 {
		t.Fatalf("expected 3 extracted and 3 enqueued on first scan, got %+v", stats1)
	}

	// FTS5 query must immediately hit content inside .docx and .md
	hits, err := st.SearchContent(context.Background(), "Confidential", 10)
	if err != nil || len(hits) != 1 || hits[0].Path != docxPath {
		t.Fatalf("expected FTS hit for docx content, got %+v err=%v", hits, err)
	}

	// Second scan with no file changes must skip all 3 files incrementally!
	stats2 := ScanContentRoots(context.Background(), st, []string{tmp}, 64*1024, true)
	if stats2.Skipped != 3 || stats2.Extracted != 0 {
		t.Fatalf("expected 3 skipped on unchanged second scan, got %+v", stats2)
	}
	_ = time.Now()
}

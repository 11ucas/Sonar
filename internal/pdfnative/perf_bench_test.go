package pdfnative

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func perfPDFFile(b *testing.B, name string, data []byte) string {
	b.Helper()
	p := filepath.Join(b.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		b.Fatal(err)
	}
	return p
}

func perfPDFEngine(b *testing.B) *Engine {
	b.Helper()
	e, err := New(Config{})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = e.Close() })
	return e
}

func BenchmarkPDFEngineInit(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e, err := New(Config{})
		if err != nil {
			b.Fatal(err)
		}
		_ = e.Close()
	}
}

func BenchmarkPDFRenderPage(b *testing.B) {
	e := perfPDFEngine(b)
	path := perfPDFFile(b, "multi.pdf", testMultiPagePDF())
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: path}, "")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = doc.Close() })
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := doc.RenderPage(ctx, 1, RenderOptions{DPI: 144}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPDFPageText(b *testing.B) {
	e := perfPDFEngine(b)
	path := perfPDFFile(b, "multi.pdf", testMultiPagePDF())
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: path}, "")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = doc.Close() })
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := doc.PageText(ctx, 0); err != nil {
			b.Fatal(err)
		}
	}
}

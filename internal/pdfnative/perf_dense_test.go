package pdfnative

import (
	"context"
	"testing"
)

func BenchmarkPDFPageTextDense(b *testing.B) {
	e := perfPDFEngine(b)
	path := perfPDFFile(b, "dense.pdf", testManyMatchesPDF(600))
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: path}, "")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = doc.Close() })
	if _, err := doc.PageText(ctx, 0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := doc.PageText(ctx, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPDFPageCharsDense(b *testing.B) {
	e := perfPDFEngine(b)
	path := perfPDFFile(b, "dense.pdf", testManyMatchesPDF(600))
	ctx := context.Background()
	doc, err := e.Open(ctx, DocumentSource{LocalPath: path}, "")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = doc.Close() })
	if _, err := doc.PageChars(ctx, 0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := doc.PageChars(ctx, 0); err != nil {
			b.Fatal(err)
		}
	}
}

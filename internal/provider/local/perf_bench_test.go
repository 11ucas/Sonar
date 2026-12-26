package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func makeBenchDir(b *testing.B, count int) string {
	b.Helper()
	dir := b.TempDir()
	names := []string{".txt", ".md", ".go", ".json", ".png", ".pdf"}
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("file_%05d%s", i, names[i%len(names)])
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return dir
}

func benchmarkListDir(b *testing.B, count int) {
	dir := makeBenchDir(b, count)
	p := New(nil)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ents, err := p.ListDir(ctx, dir)
		if err != nil {
			b.Fatal(err)
		}
		if len(ents) != count {
			b.Fatalf("entries=%d want %d", len(ents), count)
		}
	}
}

func BenchmarkListDir1k(b *testing.B)  { benchmarkListDir(b, 1000) }
func BenchmarkListDir10k(b *testing.B) { benchmarkListDir(b, 10000) }

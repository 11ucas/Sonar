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

func makeMixedCaseBenchDir(b *testing.B, count int) string {
	b.Helper()
	dir := b.TempDir()
	exts := []string{".txt", ".md", ".go", ".json", ".png", ".pdf"}
	for i := 0; i < count; i++ {
		prefix := "File_"
		if i%2 == 1 {
			// Raw directory order puts every FILE_ entry before every File_
			// entry, while case-insensitive order interleaves them by index.
			prefix = "FILE_"
		}
		name := fmt.Sprintf("%s%06d%s", prefix, i, exts[i%len(exts)])
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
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

// BenchmarkListDir100k guards ListDir scan and sort overhead on a
// 100,000-entry directory. Every name contains uppercase letters and raw
// directory order differs from case-insensitive order, so a comparator that
// calls strings.ToLower on each comparison allocates millions of times;
// precomputing lowercase names keeps sorting allocations at one per entry.
func BenchmarkListDir100k(b *testing.B) {
	if testing.Short() {
		b.Skip("creates 100k files")
	}
	dir := makeMixedCaseBenchDir(b, 100_000)
	p := New(nil)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, err := p.ListDir(ctx, dir)
		if err != nil {
			b.Fatal(err)
		}
		if len(entries) != 100_000 {
			b.Fatalf("entries=%d want 100000", len(entries))
		}
	}
}

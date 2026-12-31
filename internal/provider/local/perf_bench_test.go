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

// BenchmarkListDir100k guards ListDir sorting overhead on large directories:
// 100k empty files, directory creation excluded from timing.
func BenchmarkListDir100k(b *testing.B) {
	if testing.Short() {
		b.Skip("creates 100k files")
	}
	dir := b.TempDir()
	exts := []string{".txt", ".md", ".go", ".json", ".png", ".pdf"}
	for i := 0; i < 100000; i++ {
		name := fmt.Sprintf("file_%05d%s", i, exts[i%len(exts)])
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	p := New(nil)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ents, err := p.ListDir(ctx, dir)
		if err != nil {
			b.Fatal(err)
		}
		if len(ents) != 100000 {
			b.Fatalf("entries=%d want 100000", len(ents))
		}
	}
}

// BenchmarkCopy20kFiles guards directory copy overhead on many small files:
// 20,011 files of 8 KiB each, copied into a fresh destination every iteration.
func BenchmarkCopy20kFiles(b *testing.B) {
	if testing.Short() {
		b.Skip("creates 20k files")
	}
	src := b.TempDir()
	payload := make([]byte, 8<<10)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	const fileCount = 20011
	for i := 0; i < fileCount; i++ {
		name := fmt.Sprintf("file_%05d.bin", i)
		if err := os.WriteFile(filepath.Join(src, name), payload, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	dst := filepath.Join(b.TempDir(), "copy-dst")
	p := New(nil)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.Copy(ctx, src, dst); err != nil {
			b.Fatal(err)
		}
		if err := os.RemoveAll(dst); err != nil {
			b.Fatal(err)
		}
	}
}

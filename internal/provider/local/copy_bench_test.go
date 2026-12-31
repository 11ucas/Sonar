package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func benchmarkCopySmallFiles(b *testing.B, count, fileSize int) {
	b.Helper()
	root := b.TempDir()
	src := filepath.Join(root, "source")
	if err := os.MkdirAll(src, 0o755); err != nil {
		b.Fatal(err)
	}
	payload := make([]byte, fileSize)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	names := []string{".txt", ".md", ".go", ".json", ".png", ".pdf"}
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("file_%05d%s", i, names[i%len(names)])
		if err := os.WriteFile(filepath.Join(src, name), payload, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	p := New(nil)
	ctx := context.Background()
	totalBytes := int64(count) * int64(fileSize)
	b.SetBytes(totalBytes)
	b.ReportAllocs()
	b.ResetTimer()
	dst := filepath.Join(root, "copy")
	for i := 0; i < b.N; i++ {
		if i > 0 {
			b.StopTimer()
			if err := os.RemoveAll(dst); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
		if err := p.Copy(ctx, src, dst); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	if err := os.RemoveAll(dst); err != nil {
		b.Fatal(err)
	}
}

// BenchmarkLocalCopy20kSmallFiles mirrors the 20,011 files / 156 MiB workload
// used to compare local copy performance across macOS, Linux and Windows.
func BenchmarkLocalCopy20kSmallFiles(b *testing.B) {
	benchmarkCopySmallFiles(b, 20_000, 8<<10)
}

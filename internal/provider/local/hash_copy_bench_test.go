package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func perfLocalFile(b *testing.B, size int64) (string, string) {
	b.Helper()
	dir := b.TempDir()
	src := filepath.Join(dir, "source.bin")
	f, err := os.Create(src)
	if err != nil {
		b.Fatal(err)
	}
	chunk := make([]byte, 1<<20)
	for written := int64(0); written < size; {
		n := int64(len(chunk))
		if size-written < n {
			n = size - written
		}
		for i := range chunk[:n] {
			chunk[i] = byte((int(written) + i) % 251)
		}
		if _, err := f.Write(chunk[:n]); err != nil {
			b.Fatal(err)
		}
		written += n
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	return src, dir
}

func perfLocalBatchDir(b *testing.B, fileCount, fileSize int) (string, int64) {
	b.Helper()
	src := filepath.Join(b.TempDir(), "source")
	if err := os.MkdirAll(src, 0o755); err != nil {
		b.Fatal(err)
	}
	payload := make([]byte, fileSize)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	for i := 0; i < fileCount; i++ {
		name := fmt.Sprintf("file_%05d.bin", i)
		if err := os.WriteFile(filepath.Join(src, name), payload, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return src, int64(fileCount) * int64(fileSize)
}

func BenchmarkLocalHash32MB(b *testing.B) {
	src, _ := perfLocalFile(b, 32<<20)
	p := New(nil)
	ctx := context.Background()
	b.SetBytes(32 << 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Hash(ctx, src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLocalOpenRead32MB(b *testing.B) {
	src, _ := perfLocalFile(b, 32<<20)
	p := New(nil)
	ctx := context.Background()
	b.SetBytes(32 << 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rc, _, err := p.OpenRead(ctx, src, provider.ReadRange{})
		if err != nil {
			b.Fatal(err)
		}
		buf := make([]byte, 256<<10)
		total := int64(0)
		for {
			n, rerr := rc.Read(buf)
			total += int64(n)
			if rerr != nil {
				break
			}
		}
		rc.Close()
		if total != 32<<20 {
			b.Fatalf("total=%d", total)
		}
	}
}

func BenchmarkLocalCopy8MB(b *testing.B) {
	src, dir := perfLocalFile(b, 8<<20)
	p := New(nil)
	ctx := context.Background()
	b.SetBytes(8 << 20)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst := filepath.Join(dir, fmt.Sprintf("copy-%d.bin", i))
		if err := p.Copy(ctx, src, dst); err != nil {
			b.Fatal(err)
		}
		_ = os.Remove(dst)
	}
}

// BenchmarkCopy20kFiles guards many-small-file directory copy performance
// using the 20,011-file / 156 MiB fixture from the v1.0 hot-path measurement.
func BenchmarkCopy20kFiles(b *testing.B) {
	if testing.Short() {
		b.Skip("creates 20k files")
	}
	const (
		fileCount = 20_011
		fileSize  = 8 << 10
	)
	src, totalBytes := perfLocalBatchDir(b, fileCount, fileSize)
	p := New(nil)
	ctx := context.Background()
	b.SetBytes(totalBytes)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst := filepath.Join(filepath.Dir(src), fmt.Sprintf("copy-%d", i))
		if err := p.Copy(ctx, src, dst); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := os.RemoveAll(dst); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

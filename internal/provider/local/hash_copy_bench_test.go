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

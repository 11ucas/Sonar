//go:build windows

package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkWindowsCopyTuning(b *testing.B) {
	const (
		fileCount = 20_000
		fileSize  = 8 << 10
	)
	root := b.TempDir()
	src := filepath.Join(root, "source")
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

	p := New(nil)
	ctx := context.Background()
	configs := []struct {
		name    string
		workers int
		copyFn  func(src, dst string) error
	}{
		{"copy2-w1", 1, copyFile2Exclusive},
		{"copy2-w4", 4, copyFile2Exclusive},
		{"copy2-w8", 8, copyFile2Exclusive},
		{"copy2-w12", 12, copyFile2Exclusive},
		{"copyex-w1", 1, copyFileExclusive},
		{"copyex-w4", 4, copyFileExclusive},
		{"copyex-w8", 8, copyFileExclusive},
		{"copyex-w12", 12, copyFileExclusive},
	}
	for _, cfg := range configs {
		b.Run(cfg.name, func(b *testing.B) {
			origLimit := copyWorkerLimitFn
			origFast := copyFileFastFn
			defer func() {
				copyWorkerLimitFn = origLimit
				copyFileFastFn = origFast
			}()
			copyWorkerLimitFn = func() int { return cfg.workers }
			copyFileFastFn = cfg.copyFn

			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				dst := filepath.Join(root, fmt.Sprintf("dst-%s-%d", cfg.name, i))
				if err := p.Copy(ctx, src, dst); err != nil {
					b.Fatal(err)
				}
				b.StopTimer()
				if err := os.RemoveAll(dst); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}

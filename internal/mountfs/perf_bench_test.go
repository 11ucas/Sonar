package mountfs

import (
	"context"
	"io"
	"testing"
	"time"
)

func perfMountFS(b *testing.B, files map[string]string, mutate func(*Config)) *FS {
	b.Helper()
	fp := newFakeProvider("daemon", files)
	cfg := DefaultConfig()
	cfg.MetaTTL = time.Minute
	cfg.ReadAheadChunks = 0
	cfg.RetryBackoff = time.Millisecond
	if mutate != nil {
		mutate(&cfg)
	}
	fs, err := New(Options{Provider: fp, Root: "", Config: cfg})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = fs.Close() })
	return fs
}

func BenchmarkMountFSStatCached(b *testing.B) {
	fs := perfMountFS(b, map[string]string{"/docs/data.txt": "alpha"}, nil)
	ctx := context.Background()
	if _, err := fs.Stat(ctx, "/docs/data.txt"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := fs.Stat(ctx, "/docs/data.txt"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMountFSListDirCached1000(b *testing.B) {
	files := make(map[string]string, 1000)
	for i := 0; i < 1000; i++ {
		files["/dir/file-"+itoaBench(i)+".txt"] = "x"
	}
	fs := perfMountFS(b, files, nil)
	ctx := context.Background()
	if entries, err := fs.ListDir(ctx, "/dir"); err != nil || len(entries) != 1000 {
		b.Fatalf("entries=%d err=%v", len(entries), err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if entries, err := fs.ListDir(ctx, "/dir"); err != nil || len(entries) != 1000 {
			b.Fatalf("entries=%d err=%v", len(entries), err)
		}
	}
}

func BenchmarkMountFSCachedRead8MB(b *testing.B) {
	payload := string(make([]byte, 8<<20))
	fs := perfMountFS(b, map[string]string{"/data.bin": payload}, nil)
	ctx := context.Background()
	f, err := fs.Open(ctx, "/data.bin")
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	// Warm the chunk cache.
	for off := int64(0); off < int64(len(payload)); off += int64(len(buf)) {
		if _, err := f.ReadAt(ctx, buf, off); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for off := int64(0); off < int64(len(payload)); off += int64(len(buf)) {
			if n, err := f.ReadAt(ctx, buf, off); err != nil || n == 0 {
				b.Fatalf("n=%d err=%v", n, err)
			}
		}
	}
}

func BenchmarkMountFSColdRead8MB(b *testing.B) {
	payload := string(make([]byte, 8<<20))
	fs := perfMountFS(b, map[string]string{"/data.bin": payload}, func(c *Config) {
		c.MaxChunkBytes = 0
		c.ChunkSize = 256 << 10
	})
	ctx := context.Background()
	f, err := fs.Open(ctx, "/data.bin")
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	buf := make([]byte, 256<<10)
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for off := int64(0); off < int64(len(payload)); off += int64(len(buf)) {
			if n, err := f.ReadAt(ctx, buf, off); err != nil || n == 0 {
				b.Fatalf("n=%d err=%v", n, err)
			}
		}
	}
}

type mountReadAllAdapter struct {
	ctx context.Context
	f   *File
	off int64
}

func (r *mountReadAllAdapter) Read(p []byte) (int, error) {
	n, err := r.f.ReadAt(r.ctx, p, r.off)
	r.off += int64(n)
	if err == nil && n == 0 {
		return 0, io.EOF
	}
	return n, err
}

func itoaBench(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

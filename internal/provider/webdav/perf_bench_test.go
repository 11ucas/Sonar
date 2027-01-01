package webdav

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func perfWebDAVSetup(b *testing.B, files int, payload []byte) (*Provider, string) {
	b.Helper()
	ts, dir := newTestDAVServer(b, "/dav/root", nil)
	for i := 0; i < files; i++ {
		name := filepath.Join(dir, fmt.Sprintf("file-%04d.txt", i))
		if err := os.WriteFile(name, []byte("webdav-bench"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "bench.bin"), payload, 0o644); err != nil {
		b.Fatal(err)
	}
	p := newTestProvider(b, ts, "/root/")
	return p, dir
}

func BenchmarkWebDAVListDir200(b *testing.B) {
	p, _ := perfWebDAVSetup(b, 200, []byte("x"))
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, err := p.ListDir(ctx, "/")
		if err != nil || len(entries) < 200 {
			b.Fatalf("entries=%d err=%v", len(entries), err)
		}
	}
}

func BenchmarkWebDAVRead1MB(b *testing.B) {
	payload := make([]byte, 1<<20)
	p, _ := perfWebDAVSetup(b, 0, payload)
	ctx := context.Background()
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rc, _, err := p.OpenRead(ctx, "/bench.bin", provider.ReadRange{})
		if err != nil {
			b.Fatal(err)
		}
		n, err := io.Copy(io.Discard, rc)
		rc.Close()
		if err != nil || n != int64(len(payload)) {
			b.Fatalf("n=%d err=%v", n, err)
		}
	}
}
